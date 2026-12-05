//go:build e2e_fixture

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const managementURL = "http://server:8080"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	password := os.Getenv("SPECTER_ADMIN_PASSWORD")
	if password == "" {
		panic("SPECTER_ADMIN_PASSWORD is required")
	}
	waitReady(ctx)
	token := authenticate(ctx, password)
	ensureServerListener(ctx, token)
	enrollmentToken := createEnrollment(ctx, token)
	directory, err := os.MkdirTemp("", "specter-e2e-beacon-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(directory)
	statePath := filepath.Join(directory, "beacon-state.json")
	command := exec.CommandContext(ctx, "/out/specter-beacon",
		"-endpoint", "https://server:8443", "-ca-bundle", "/certs/ca.pem",
		"-enrollment-token", enrollmentToken, "-agent-id", "e2e-agent-"+fmt.Sprint(time.Now().UnixNano()),
		"-name", "playwright-beacon", "-state", statePath, "-interval", "500ms", "-jitter", "10ms",
	)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err = command.Start(); err != nil {
		panic(err)
	}
	waitEnrolled(ctx, statePath)
	assertEnrollmentTokenIsSingleUse(enrollmentToken, directory)
	<-ctx.Done()
	if command.Process != nil {
		_ = command.Process.Signal(os.Interrupt)
	}
	if err = command.Wait(); err != nil && !errors.Is(ctx.Err(), context.Canceled) {
		panic(err)
	}
}

func ensureServerListener(ctx context.Context, token string) {
	const prefix = "https://server:8443/"
	body, _ := json.Marshal(map[string]string{"prefix": prefix, "certificateName": "runtime-default"})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, managementURL+"/api/Listeners", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		panic(err)
	}
	content, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusCreated && response.StatusCode != http.StatusOK && response.StatusCode != http.StatusConflict {
		panic(fmt.Sprintf("listener setup failed: %d %s", response.StatusCode, content))
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		listReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, managementURL+"/api/Listeners", nil)
		listReq.Header.Set("Authorization", "Bearer "+token)
		listResp, listErr := http.DefaultClient.Do(listReq)
		if listErr == nil {
			var listeners []struct {
				Prefix  string `json:"prefix"`
				Enabled bool   `json:"enabled"`
				Runtime bool   `json:"runtime"`
				Status  string `json:"status"`
			}
			decodeErr := json.NewDecoder(listResp.Body).Decode(&listeners)
			listResp.Body.Close()
			if decodeErr == nil {
				for _, listener := range listeners {
					if listener.Prefix == prefix && listener.Enabled && listener.Runtime && listener.Status == "online" {
						return
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			panic(ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	panic("server listener did not come online")
}

func createEnrollment(ctx context.Context, token string) string {
	body, _ := json.Marshal(map[string]any{"ttlSeconds": 600})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, managementURL+"/api/gateway/sessions/enrollment-tokens", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		panic(err)
	}
	defer response.Body.Close()
	var result struct {
		Token string `json:"token"`
	}
	if response.StatusCode != http.StatusCreated || json.NewDecoder(response.Body).Decode(&result) != nil || result.Token == "" {
		content, _ := io.ReadAll(response.Body)
		panic(fmt.Sprintf("enrollment creation failed: %d %s", response.StatusCode, content))
	}
	return result.Token
}

func waitEnrolled(ctx context.Context, statePath string) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		content, err := os.ReadFile(statePath)
		var state struct {
			Identity string `json:"identity"`
		}
		if err == nil && json.Unmarshal(content, &state) == nil && state.Identity != "" {
			return
		}
		select {
		case <-ctx.Done():
			panic(ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	panic("beacon did not persist enrolled identity")
}

func assertEnrollmentTokenIsSingleUse(token, directory string) {
	reuseContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(reuseContext, "/out/specter-beacon",
		"-endpoint", "https://server:8443", "-ca-bundle", "/certs/ca.pem",
		"-enrollment-token", token, "-agent-id", "reused-token-agent",
		"-state", filepath.Join(directory, "reused-token-state.json"), "-interval", "500ms", "-jitter", "10ms",
	)
	output, err := command.CombinedOutput()
	if err == nil || reuseContext.Err() != nil {
		panic(fmt.Sprintf("enrollment token reuse was not rejected: token_length=%d output=%s", len(token), output))
	}
}

func waitReady(ctx context.Context) {
	for {
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, managementURL+"/readyz", nil)
		response, err := http.DefaultClient.Do(request)
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		select {
		case <-ctx.Done():
			panic(ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func authenticate(ctx context.Context, password string) string {
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": password})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, managementURL+"/api/Accounts/authenticate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		panic(err)
	}
	defer response.Body.Close()
	var result struct {
		JWTToken string `json:"jwtToken"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&result) != nil || result.JWTToken == "" {
		panic("fixture authentication failed")
	}
	return result.JWTToken
}
