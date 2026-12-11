package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/harness-gateway/harness-gateway/internal/application"
	"github.com/harness-gateway/harness-gateway/internal/domain"
)

func TestModelDiscoveryErrorClassification(t *testing.T) {
	for _, test := range []struct {
		name        string
		cause       error
		failure     error
		lateSuccess bool
		panics      bool
		timeout     bool
		status      int
		code, level string
		event       string
	}{
		{name: "shutdown", cause: ErrShuttingDown, status: 503, code: "gateway_shutting_down", level: "INFO", event: "model discovery interrupted"},
		{name: "shutdown-transport-error", cause: ErrShuttingDown, failure: errors.New("client stopped"), status: 503, code: "gateway_shutting_down", level: "INFO", event: "model discovery interrupted"},
		{name: "success-racing-shutdown", cause: ErrShuttingDown, lateSuccess: true, status: 503, code: "gateway_shutting_down", level: "INFO", event: "model discovery interrupted"},
		{name: "client-disconnect", cause: context.Canceled},
		{name: "client-disconnect-transport-error", cause: context.Canceled, failure: errors.New("client stopped")},
		{name: "busy", failure: application.ErrBusy, status: 429, code: "gateway_busy", level: "INFO", event: "model discovery rejected"},
		{name: "cli-failure", failure: errors.New("private CLI detail"), status: 502, code: "model_discovery_failed", level: "ERROR", event: "model discovery failed"},
		{name: "backend-panic", panics: true, status: 502, code: "model_discovery_failed", level: "ERROR", event: "model discovery failed"},
		{name: "timeout", timeout: true, status: 504, code: "model_discovery_failed", level: "ERROR", event: "model discovery failed"},
		{name: "timeout-transport-error", timeout: true, failure: errors.New("connection closed"), status: 504, code: "model_discovery_failed", level: "ERROR", event: "model discovery failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(context.Canceled)
			backend := catalogBackend{list: func(ctx context.Context) ([]string, error) {
				if test.panics {
					panic("private CLI detail")
				}
				if test.timeout {
					<-ctx.Done()
				}
				if test.cause != nil {
					cancel(test.cause)
				}
				if test.failure != nil {
					return nil, test.failure
				}
				if test.lateSuccess {
					return []string{"native"}, nil
				}
				return nil, ctx.Err()
			}}
			gateway := application.New([]application.Backend{{Model: application.Model{ID: "codex"}, Harness: backend}}, 1)
			var logs bytes.Buffer
			timeout := time.Second
			if test.timeout {
				timeout = 10 * time.Millisecond
			}
			h := New(gateway, timeout, slog.New(slog.NewJSONHandler(&logs, nil)))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, localRequest(http.MethodGet, "/v1/models", nil).WithContext(ctx))
			if test.status == 0 {
				records := readRequestLogs(t, &logs)
				if w.Body.Len() != 0 || len(records) != 1 || records[0]["outcome"] != "canceled" {
					t.Fatalf("client cancellation wrote a response or logged a failure: body=%s logs=%s", w.Body.String(), logs.String())
				}
				return
			}
			var response ErrorResponse
			if w.Code != test.status || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Error.Code == nil || *response.Error.Code != test.code || response.Error.Type != "server_error" {
				t.Fatalf("expected HTTP %d %s, got %d %s", test.status, test.code, w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "private CLI detail") {
				t.Fatal("discovery exposed private CLI diagnostics to the client")
			}
			records := readRequestLogs(t, &logs)
			last := records[len(records)-1]
			if last["request_id"] != w.Header().Get("X-Request-ID") || last["code"] != test.code || last["http_status"] != float64(test.status) {
				t.Fatalf("discovery summary lost correlation or status: %s", &logs)
			}
			var record struct {
				Level string `json:"level"`
				Msg   string `json:"msg"`
				Code  string `json:"code"`
			}
			first, _, _ := bytes.Cut(logs.Bytes(), []byte("\n"))
			if err := json.Unmarshal(first, &record); err != nil || record.Level != test.level || record.Msg != test.event || record.Code != test.code {
				t.Fatalf("wrong discovery log classification: %v %s", err, logs.String())
			}
		})
	}
}

func TestModelDiscoveryDegradedProvider(t *testing.T) {
	gateway := application.New([]application.Backend{
		{Model: application.Model{ID: "codex"}, Harness: catalogBackend{list: func(context.Context) ([]string, error) {
			return []string{"native"}, nil
		}}},
		{Model: application.Model{ID: "copilot"}, Harness: catalogBackend{list: func(context.Context) ([]string, error) {
			return nil, errors.New("private CLI detail")
		}}},
	}, 1)
	handler := New(gateway, time.Second, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, localRequest(http.MethodGet, "/v1/models", nil))
	if response.Code != http.StatusOK || response.Header().Get("X-Harness-Gateway-Degraded-Providers") != "copilot" {
		t.Fatalf("unexpected response: %d %v %s", response.Code, response.Header(), response.Body.String())
	}
	if body := response.Body.String(); !strings.Contains(body, "codex/native") || strings.Contains(body, "private CLI detail") {
		t.Fatalf("unexpected models: %s", body)
	}
}

func TestCacheOnlyModelsWhileCompletionUsesLastSlot(t *testing.T) {
	backend := catalogBackend{list: func(context.Context) ([]string, error) {
		t.Error("cache-only request started model discovery")
		return nil, nil
	}}
	gateway := application.New([]application.Backend{{
		Model: application.Model{ID: "codex", Provider: "codex"}, Harness: backend,
	}}, 1)
	handler := New(gateway, time.Second, nil)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, err := gateway.Complete(t.Context(), "codex", domain.Request{}, nil, func() error {
			close(started)
			<-release
			return context.Canceled
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("unexpected completion error: %v", err)
		}
	}()
	defer func() { close(release); <-done }()
	<-started
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, localRequest(method, "/v1/models?discovery=cache", nil))
		if w.Code != http.StatusOK || w.Header().Get(CatalogStateHeader) != "codex=unavailable" ||
			w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: wrong cache-only response: %d %v", method, w.Code, w.Header())
		}
		if method == http.MethodGet {
			var models ModelList
			if err := json.Unmarshal(w.Body.Bytes(), &models); err != nil || len(models.Data) != 1 || models.Data[0].Id != "codex" {
				t.Fatalf("wrong cache-only catalog: %s (%v)", w.Body, err)
			}
		}
	}
}
