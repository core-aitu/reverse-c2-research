package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"time"
)

type offlineOperation struct {
	Succeeded uint64            `json:"succeeded"`
	Failed    uint64            `json:"failed"`
	Errors    map[string]uint64 `json:"errors"`
	Durations map[string]uint64 `json:"durationBuckets"`
}

type offlineDiagnostics struct {
	Schema       string           `json:"schema"`
	BuildID      string           `json:"buildId"`
	Parse        offlineOperation `json:"parse"`
	Export       offlineOperation `json:"export"`
	Report       offlineOperation `json:"report"`
	InputOpenErr uint64           `json:"inputOpenFailed"`
}

func newOfflineDiagnostics() *offlineDiagnostics {
	op := func() offlineOperation {
		return offlineOperation{Errors: map[string]uint64{}, Durations: map[string]uint64{}}
	}
	return &offlineDiagnostics{
		Schema: "offline-audit-diagnostics/v1", BuildID: artifactID(), Parse: op(), Export: op(), Report: op(),
	}
}

func artifactID() string {
	path, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	f, err := os.Open(path)
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (o *offlineOperation) add(elapsed time.Duration, failure string) {
	var bucket string
	switch {
	case elapsed < 10*time.Millisecond:
		bucket = "lt_10_ms"
	case elapsed < 100*time.Millisecond:
		bucket = "10_to_99_ms"
	case elapsed < time.Second:
		bucket = "100_to_999_ms"
	default:
		bucket = "gte_1000_ms"
	}
	o.Durations[bucket]++
	if failure != "" {
		o.Failed++
		o.Errors[failure]++
	} else {
		o.Succeeded++
	}
}

func (d *offlineDiagnostics) write(w io.Writer) error {
	return json.NewEncoder(w).Encode(d)
}
