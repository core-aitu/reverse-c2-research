package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readOfflineDiagnostics(t *testing.T, path string) offlineDiagnostics {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"PRIVATE_FILE", "PRIVATE_PAYLOAD", "PRIVATE_EVENT", "PRIVATE_SESSION", "invalid event file"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatalf("diagnostics contains private input: %q", private)
		}
	}
	var report offlineDiagnostics
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != "offline-audit-diagnostics/v1" || len(report.BuildID) != 64 {
		t.Fatalf("unexpected metadata: %+v", report)
	}
	return report
}

func TestOfflineDiagnosticsSuccessfulStages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagnostics.json")
	content := `{"schema":"lab-telemetry/v1","events":[{"id":"PRIVATE_EVENT","session":"PRIVATE_SESSION","at":"2026-01-01T00:00:00Z","kind":"opened"}]}`
	var stdout bytes.Buffer
	if err := run([]string{"--diagnostics-out", path}, strings.NewReader(content), &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	d := readOfflineDiagnostics(t, path)
	if d.Parse.Succeeded != 1 || d.Report.Succeeded != 1 || !strings.Contains(stdout.String(), "lab-telemetry-audit/v1") {
		t.Fatalf("unexpected report or counters: %+v", d)
	}
	for _, stage := range []offlineOperation{d.Parse, d.Report} {
		sum := uint64(0)
		for _, n := range stage.Durations {
			sum += n
		}
		if sum != 1 {
			t.Fatalf("expected one duration bucket sample, got %+v", stage.Durations)
		}
	}
}

func TestOfflineDiagnosticsFailureAndExistingDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagnostics.json")
	if err := run([]string{"--diagnostics-out", path}, strings.NewReader("PRIVATE_PAYLOAD"), io.Discard, io.Discard); err == nil {
		t.Fatal("expected parse error")
	}
	d := readOfflineDiagnostics(t, path)
	if d.Parse.Errors["parse_failed"] != 1 || d.Report.Succeeded+d.Report.Failed != 0 {
		t.Fatalf("unexpected counters: %+v", d)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--diagnostics-out", path, "--input", "PRIVATE_FILE"}, strings.NewReader(""), io.Discard, io.Discard); err == nil {
		t.Fatal("must not overwrite an existing file")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing report changed")
	}
}

func TestOfflineDiagnosticsBuckets(t *testing.T) {
	op := offlineOperation{Errors: map[string]uint64{}, Durations: map[string]uint64{}}
	for _, d := range []time.Duration{9 * time.Millisecond, 10 * time.Millisecond, 100 * time.Millisecond, time.Second} {
		op.add(d, "")
	}
	for _, bucket := range []string{"lt_10_ms", "10_to_99_ms", "100_to_999_ms", "gte_1000_ms"} {
		if op.Durations[bucket] != 1 {
			t.Fatalf("wrong bucket counts: %+v", op.Durations)
		}
	}
}
