package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

var errRoundTripMismatch = errors.New("export changed the imported event data")

func verifyEventExport(original eventFile, data []byte) error {
	reloaded, err := parseEvents(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if original.Schema != reloaded.Schema || !slices.Equal(original.Events, reloaded.Events) {
		return errRoundTripMismatch
	}
	return nil
}

// publishEventExport writes a private file beside the destination, then
// publishes it atomically without replacing any existing path.
func publishEventExport(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lab-event-export-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Link(name, path)
}

func exportEvents(path string, file eventFile) (string, error) {
	data, err := json.Marshal(file)
	if err != nil {
		return "export_encode_failed", err
	}
	if err := verifyEventExport(file, data); err != nil {
		return "export_round_trip_failed", err
	}
	if err := publishEventExport(path, data); err != nil {
		return "export_write_failed", err
	}
	return "", nil
}
