package pipeline

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPayloadPipelinePreservesPrefixAndAddsPadding(t *testing.T) {
	definition, err := ParsePayload(json.RawMessage(`{"version":2,"steps":[{"type":"append-random","bytes":4096}]}`))
	if err != nil {
		t.Fatal(err)
	}
	input := []byte("MZ-test-pe")
	output, err := ApplyPayload(definition, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(output)-len(input) != 4096 || !bytes.Equal(output[:len(input)], input) {
		t.Fatal("payload prefix or padding length changed")
	}
}

func TestPayloadPipelineRejectsExecutableTransforms(t *testing.T) {
	if _, err := ParsePayload(json.RawMessage(`{"version":2,"steps":[{"type":"shell","bytes":1}]}`)); err == nil {
		t.Fatal("expected unsupported transform rejection")
	}
}
