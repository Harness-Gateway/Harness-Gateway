package application

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harness-gateway/harness-gateway/internal/domain"
)

const (
	modelCacheTTL    = 30 * time.Second
	modelSnapshotTTL = 5 * time.Minute
)

// ModelDiscoveryTimeout bounds a shared refresh independently of its callers.
const ModelDiscoveryTimeout = 20 * time.Second

type modelCache struct {
	mu      sync.Mutex
	entries map[string]catalogEntry
	refresh *modelRefresh
}

type catalogEntry struct {
	models  []Model
	expires time.Time
}

// ModelDiscoveryError identifies the provider whose catalog could not be refreshed.
type ModelDiscoveryError struct {
	Provider string
	Cause    error
}

func (e *ModelDiscoveryError) Error() string {
	return fmt.Sprintf("list %s models: %v", e.Provider, e.Cause)
}
func (e *ModelDiscoveryError) Unwrap() error { return e.Cause }

type modelWaiter struct{ ctx context.Context }

type modelRefresh struct {
	ctx     context.Context
	cancel  context.CancelCauseFunc
	done    chan struct{}
	waiters map[*modelWaiter]struct{}
	models  []Model
	err     error
}

// CatalogState describes the age of a provider's last successful catalog.
type CatalogState struct {
	Provider string
	State    string
}

// CachedModels returns aliases and bounded snapshots without starting or waiting
// for discovery. A failed refresh leaves the previous successful snapshot intact.
func (g *Gateway) CachedModels() ([]Model, []CatalogState) {
	g.catalog.mu.Lock()
	defer g.catalog.mu.Unlock()
	now := time.Now()
	models := make([]Model, 0, len(g.backends))
	states := make([]CatalogState, 0, len(g.backends))
	for _, id := range slices.Sorted(maps.Keys(g.backends)) {
		entry := g.catalog.entries[id]
		state := "unavailable"
		switch {
		case now.Before(entry.expires):
			state = "fresh"
		case now.Before(entry.expires.Add(modelSnapshotTTL - modelCacheTTL)):
			state = "stale"
		}
		if state == "unavailable" {
			models = append(models, g.backends[id].Model)
		} else {
			models = append(models, entry.models...)
		}
		states = append(states, CatalogState{Provider: id, State: state})
	}
	slices.SortFunc(models, compareModel)
	return models, states
}

// Models caches successful catalogs per provider and may return usable models with
// errors for the providers that failed. Concurrent misses share one
// refresh and one CLI capacity slot. Each caller owns its cancellation; the last
// caller to leave cancels the refresh and waits for backend cleanup.
func (g *Gateway) Models(ctx context.Context) ([]Model, error) {
	for {
		g.catalog.mu.Lock()
		if err := ctx.Err(); err != nil {
			g.catalog.mu.Unlock()
			return nil, err
		}
		if len(g.catalog.entries) == len(g.backends) {
			cached := make([]Model, 0, len(g.backends))
			now := time.Now()
			for _, entry := range g.catalog.entries {
				if !now.Before(entry.expires) {
					cached = nil
					break
				}
				cached = append(cached, entry.models...)
			}
			if cached != nil {
				g.catalog.mu.Unlock()
				slices.SortFunc(cached, compareModel)
				return cached, nil
			}
		}
		refresh := g.catalog.refresh
		if refresh != nil && len(refresh.waiters) == 0 {
			// The previous refresh is stopping. Never join cancelled work or
			// start a replacement before its CLI resources have been released.
			g.catalog.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-refresh.done:
				continue
			}
		}
		if refresh == nil {
			select {
			case g.slots <- struct{}{}:
			default:
				g.catalog.mu.Unlock()
				return nil, ErrBusy
			}
			shared, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
			refresh = &modelRefresh{ctx: shared, cancel: cancel, done: make(chan struct{}), waiters: make(map[*modelWaiter]struct{})}
			g.catalog.refresh = refresh
			go g.refreshModels(refresh)
		}
		waiter := &modelWaiter{ctx: ctx}
		refresh.waiters[waiter] = struct{}{}
		g.catalog.mu.Unlock()
		return g.awaitModels(refresh, waiter)
	}
}

func (g *Gateway) awaitModels(refresh *modelRefresh, waiter *modelWaiter) ([]Model, error) {
	defer func() {
		g.catalog.mu.Lock()
		delete(refresh.waiters, waiter)
		last := g.catalog.refresh == refresh && len(refresh.waiters) == 0
		if last {
			refresh.cancel(context.Cause(waiter.ctx))
		}
		g.catalog.mu.Unlock()
		if last {
			<-refresh.done
		}
	}()
	select {
	case <-waiter.ctx.Done():
		return nil, waiter.ctx.Err()
	case <-refresh.done:
		if err := waiter.ctx.Err(); err != nil {
			return nil, err
		}
		return slices.Clone(refresh.models), refresh.err
	}
}

func (g *Gateway) refreshModels(refresh *modelRefresh) {
	ctx, cancel := context.WithTimeout(refresh.ctx, ModelDiscoveryTimeout)
	defer cancel()
	defer refresh.cancel(nil)
	var models []Model
	var entries map[string]catalogEntry
	err := errors.New("model discovery exited without a result")
	// This worker is outside net/http's recovery boundary. Always release
	// callers and capacity, including when a backend panics or calls Goexit.
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("model discovery panicked: %v\n%s", failure, debug.Stack())
		}
		if contextErr := ctx.Err(); contextErr != nil {
			err = contextErr
		}
		g.catalog.mu.Lock()
		defer g.catalog.mu.Unlock()
		refresh.models = models
		for waiter := range refresh.waiters {
			if waiter.ctx.Err() == nil && ctx.Err() == nil {
				g.catalog.entries = entries
				break
			}
		}
		refresh.err = err
		<-g.slots
		g.catalog.refresh = nil
		close(refresh.done)
	}()
	models, entries, err = g.discoverModels(ctx)
}

func compareModel(a, b Model) int { return strings.Compare(a.ID, b.ID) }

func (g *Gateway) discoverModels(ctx context.Context) ([]Model, map[string]catalogEntry, error) {
	g.catalog.mu.Lock()
	previous := g.catalog.entries
	g.catalog.mu.Unlock()
	entries := make(map[string]catalogEntry, len(g.backends))
	var models []Model
	var failures []error
	for _, id := range slices.Sorted(maps.Keys(g.backends)) {
		backend := g.backends[id]
		entry := previous[id]
		if !time.Now().Before(entry.expires) {
			providerCtx, cancel := context.WithTimeout(ctx, ModelDiscoveryTimeout/time.Duration(len(g.backends)))
			discovered, err := discoverBackend(providerCtx, backend)
			cancel()
			if err != nil {
				failures = append(failures, &ModelDiscoveryError{Provider: id, Cause: err})
				if !entry.expires.IsZero() {
					entries[id] = entry
				}
				continue
			}
			entry = catalogEntry{models: discovered, expires: time.Now().Add(modelCacheTTL)}
		}
		entries[id] = entry
		models = append(models, entry.models...)
	}
	slices.SortFunc(models, compareModel)
	return models, entries, errors.Join(failures...)
}

func discoverBackend(ctx context.Context, backend Backend) (models []Model, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			models = nil
			err = fmt.Errorf("model discovery panicked: %v\n%s", failure, debug.Stack())
		}
	}()
	models = []Model{backend.Model}
	if catalog, ok := backend.Harness.(domain.ModelCatalog); ok {
		native, err := catalog.Models(ctx)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, id := range native {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			models = append(models, Model{ID: backend.Model.ID + "/" + id, Provider: backend.Model.Provider})
		}
	}
	return models, nil
}
