package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const syntheticExportFixture = `{"schema":"lab-telemetry/v1","events":[{"id":"PRIVATE_EVENT","session":"PRIVATE_SESSION","at":"2026-01-01T03:00:00.123456789+03:00","kind":"opened"},{"id":"event_two","session":"PRIVATE_SESSION","at":"2026-01-01T00:00:00.123456789Z","kind":"observed"}]}`

func TestExportAndReimportSyntheticFile(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "original.json")
	target := filepath.Join(dir, "export.json")
	diag := filepath.Join(dir, "diag.json")
	if err := os.WriteFile(input, []byte(syntheticExportFixture), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--input", input, "--export-events", target, "--diagnostics-out", diag}, nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	original, err := parseEvents(strings.NewReader(syntheticExportFixture))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyEventExport(original, payload); err != nil {
		t.Fatal(err)
	}
	d := readOfflineDiagnostics(t, diag)
	if d.Parse.Succeeded != 1 || d.Export.Succeeded != 1 || d.Export.Failed != 0 {
		t.Fatalf("wrong import or export counters: %+v", d)
	}
}

func TestExportPreservesExistingFileAndReportsOnlyCode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "PRIVATE_FILE.json")
	diag := filepath.Join(dir, "diag.json")
	before := []byte("PRIVATE_PAYLOAD")
	if err := os.WriteFile(target, before, 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"--export-events", target, "--diagnostics-out", diag}, strings.NewReader(syntheticExportFixture), io.Discard, io.Discard)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected no-overwrite error, got %v", err)
	}
	after, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing export changed")
	}
	d := readOfflineDiagnostics(t, diag)
	if d.Export.Failed != 1 || d.Export.Errors["export_write_failed"] != 1 {
		t.Fatalf("wrong export failure counter: %+v", d.Export)
	}
}

func TestRoundTripRejectsContentLossAndAcceptsEmpty(t *testing.T) {
	original, err := parseEvents(strings.NewReader(syntheticExportFixture))
	if err != nil {
		t.Fatal(err)
	}
	short := eventFile{Schema: original.Schema, Events: original.Events[:1]}
	data, err := json.Marshal(short)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(verifyEventExport(original, data), errRoundTripMismatch) {
		t.Fatal("loss of an event was not detected")
	}
	empty := eventFile{Schema: original.Schema, Events: []event{}}
	target := filepath.Join(t.TempDir(), "empty.json")
	if _, err := exportEvents(target, empty); err != nil {
		t.Fatal(err)
	}
}
