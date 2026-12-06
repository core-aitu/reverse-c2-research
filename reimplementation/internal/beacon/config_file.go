package beacon

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"
)

const maxLaunchConfigSize = 64 << 10

// LaunchConfig is the secret-bearing configuration loaded from a sidecar file
// or personalized executable. Personalized builds use an embedded, provisioned
// identity and keep their runtime state in memory, matching SpecterInsight's
// single-file launch model.
type LaunchConfig struct {
	Endpoint        string     `json:"endpoint"`
	EnrollmentToken string     `json:"enrollmentToken"`
	IdentityToken   string     `json:"identityToken,omitempty"`
	AgentID         string     `json:"agentId,omitempty"`
	Name            string     `json:"name,omitempty"`
	StatePath       string     `json:"statePath,omitempty"`
	MemoryState     bool       `json:"memoryState,omitempty"`
	CABundle        string     `json:"caBundle,omitempty"`
	CABundlePEM     string     `json:"caBundlePEM,omitempty"`
	Interval        string     `json:"interval,omitempty"`
	Jitter          string     `json:"jitter,omitempty"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
}

func LoadLaunchConfig(path string) (LaunchConfig, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return LaunchConfig{}, err
	}
	defer clear(content)
	if len(content) == 0 || len(content) > maxLaunchConfigSize {
		return LaunchConfig{}, errors.New("launch config exceeds policy")
	}
	return decodeLaunchConfig(content)
}

func decodeLaunchConfig(content []byte) (LaunchConfig, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var value LaunchConfig
	if err := decoder.Decode(&value); err != nil {
		return LaunchConfig{}, errors.New("launch config is invalid")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return LaunchConfig{}, errors.New("launch config must contain one JSON value")
	}
	if value.Interval != "" {
		interval, parseErr := time.ParseDuration(value.Interval)
		if parseErr != nil || interval < 100*time.Millisecond || interval > 24*time.Hour {
			return LaunchConfig{}, errors.New("launch config interval is invalid")
		}
	}
	if value.Jitter != "" {
		jitter, parseErr := time.ParseDuration(value.Jitter)
		if parseErr != nil || jitter < 0 {
			return LaunchConfig{}, errors.New("launch config jitter is invalid")
		}
		if value.Interval != "" {
			interval, _ := time.ParseDuration(value.Interval)
			if jitter > interval/2 {
				return LaunchConfig{}, errors.New("launch config jitter exceeds interval policy")
			}
		}
	}
	if len(value.CABundlePEM) > 4<<20 {
		return LaunchConfig{}, errors.New("embedded CA bundle exceeds policy")
	}
	return value, nil
}
