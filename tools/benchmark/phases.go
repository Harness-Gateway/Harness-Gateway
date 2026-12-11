package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type installedPhaseConfig struct {
	log      string
	launched time.Time
}

func waitInstalledHealth(ctx context.Context, client *http.Client, address string, launched time.Time) (time.Duration, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	started := time.Now()
	retry := time.NewTicker(10 * time.Millisecond)
	defer retry.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/health", nil)
		if err != nil {
			return 0, 0, err
		}
		if res, err := client.Do(req); err == nil {
			var health struct{ Status string }
			err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&health)
			res.Body.Close()
			if err == nil && res.StatusCode == http.StatusOK && health.Status == "ok" {
				now := time.Now()
				return now.Sub(started), now.Sub(launched), nil
			}
		}
		select {
		case <-ctx.Done():
			return 0, 0, fmt.Errorf("gateway health did not report ok: %w", ctx.Err())
		case <-retry.C:
		}
	}
}

type phaseLogRecord struct {
	Message   string                   `json:"msg"`
	RequestID string                   `json:"request_id"`
	Build     string                   `json:"build"`
	Versions  map[string]string        `json:"harness_versions"`
	Phases    map[string]time.Duration `json:"phases_ns"`
}

func saveInstalledPhases(ctx context.Context, path, output string, samples []sample) error {
	// SSE [DONE] can reach the client just before the server writes the final
	// log record. Give the logger a bounded period to publish those records.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	retry := time.NewTicker(25 * time.Millisecond)
	defer retry.Stop()
	wanted := make(map[string]bool)
	for _, s := range samples {
		if s.RequestID != "" {
			wanted[s.RequestID] = true
		}
	}
	for {
		startup, records, err := readPhaseLog(path, wanted)
		if err != nil {
			return err
		}
		if startup.Build != "" && len(records) == len(wanted) {
			return writeInstalledPhases(output, startup, records, samples)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timing log missing startup record or request records (%d of %d found): %w", len(records), len(wanted), ctx.Err())
		case <-retry.C:
		}
	}
}

func readPhaseLog(path string, wanted map[string]bool) (phaseLogRecord, map[string]phaseLogRecord, error) {
	var startup phaseLogRecord
	info, err := os.Stat(path)
	if err != nil {
		return startup, nil, err
	}
	if !info.Mode().IsRegular() {
		return startup, nil, fmt.Errorf("phase log must be a regular file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return startup, nil, err
	}
	defer f.Close()
	records := make(map[string]phaseLogRecord)
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 4096), 1<<20)
	for lines.Scan() {
		var record phaseLogRecord
		if json.Unmarshal(lines.Bytes(), &record) != nil {
			continue
		}
		switch {
		case record.Message == "Harness-Gateway listening":
			startup = record
		case record.Message == "completion finished" && wanted[record.RequestID]:
			records[record.RequestID] = record
		}
	}
	return startup, records, lines.Err()
}

func writeInstalledPhases(output string, startup phaseLogRecord, records map[string]phaseLogRecord, samples []sample) error {
	type requestPhases struct {
		RequestID string                   `json:"request_id"`
		Provider  string                   `json:"provider"`
		Warmup    bool                     `json:"warmup"`
		Phases    map[string]time.Duration `json:"phases_ns"`
	}
	timings := make([]requestPhases, 0, len(records))
	values := make(map[string]map[string][]float64)
	for _, sample := range samples {
		record := records[sample.RequestID]
		if sample.Error == "" {
			for _, name := range []string{"cli_handshake", "session_creation", "submission_to_first_text", "cleanup"} {
				if duration, ok := record.Phases[name]; !ok || duration < 0 {
					return fmt.Errorf("successful %s request %q lacks a valid %s timing; start the gateway with --phase-timing", sample.Provider, sample.RequestID, name)
				}
			}
		}
		if len(record.Phases) == 0 {
			continue
		}
		timings = append(timings, requestPhases{sample.RequestID, sample.Provider, sample.Warmup, record.Phases})
		if sample.Error == "" && !sample.Warmup {
			if values[sample.Provider] == nil {
				values[sample.Provider] = make(map[string][]float64)
			}
			for key, duration := range record.Phases {
				values[sample.Provider][key] = append(values[sample.Provider][key], duration.Seconds())
			}
		}
	}
	distributions := make(map[string]map[string]distribution)
	for provider, phases := range values {
		distributions[provider] = make(map[string]distribution)
		for key, values := range phases {
			distributions[provider][key] = describe(values)
		}
	}
	return saveJSON(filepath.Join(output, "phases.json"), map[string]any{
		"gateway_build": startup.Build, "cli_versions": startup.Versions, "samples": timings,
		"distributions_seconds": distributions,
	})
}
