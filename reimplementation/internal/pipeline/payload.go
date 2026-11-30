package pipeline

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type PayloadDefinition struct {
	Version int           `json:"version"`
	Steps   []PayloadStep `json:"steps"`
}

type PayloadStep struct {
	Type  string `json:"type"`
	Bytes int    `json:"bytes,omitempty"`
	Hex   string `json:"hex,omitempty"`
}

func ParsePayload(raw json.RawMessage) (PayloadDefinition, error) {
	var definition PayloadDefinition
	if err := json.Unmarshal(raw, &definition); err != nil || definition.Version != 2 || len(definition.Steps) > 16 {
		return PayloadDefinition{}, errors.New("payload pipeline must use version 2 and contain at most 16 steps")
	}
	total := 0
	for index, step := range definition.Steps {
		switch step.Type {
		case "append-random":
			if step.Bytes < 1 || step.Bytes > 1<<20 {
				return PayloadDefinition{}, fmt.Errorf("step %d padding exceeds policy", index+1)
			}
			total += step.Bytes
		case "append-hex":
			value, err := hex.DecodeString(step.Hex)
			if err != nil || len(value) == 0 || len(value) > 64<<10 {
				return PayloadDefinition{}, fmt.Errorf("step %d has invalid hex trailer", index+1)
			}
			total += len(value)
		default:
			return PayloadDefinition{}, fmt.Errorf("step %d uses unsupported payload operation %q", index+1, step.Type)
		}
	}
	if total > 1<<20 {
		return PayloadDefinition{}, errors.New("payload pipeline adds more than 1 MiB")
	}
	return definition, nil
}

func ApplyPayload(definition PayloadDefinition, input []byte) ([]byte, error) {
	if len(input) == 0 || len(input) > 128<<20 {
		return nil, errors.New("payload input exceeds policy")
	}
	output := append([]byte(nil), input...)
	for _, step := range definition.Steps {
		switch step.Type {
		case "append-random":
			padding := make([]byte, step.Bytes)
			if _, err := rand.Read(padding); err != nil {
				return nil, err
			}
			output = append(output, padding...)
		case "append-hex":
			trailer, _ := hex.DecodeString(step.Hex)
			output = append(output, trailer...)
		}
	}
	return output, nil
}
