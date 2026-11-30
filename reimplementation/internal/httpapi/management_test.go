package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidatePayloadPipeline(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/pipelines/validate", strings.NewReader(
		`{"definition":{"version":2,"steps":[{"type":"append-random","bytes":4096}]}}`,
	))
	response := httptest.NewRecorder()
	(&Server{}).validatePipeline(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"kind":"payload"`) {
		t.Fatalf("unexpected response: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestValidatePayloadPipelineRejectsUnknownOperation(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/pipelines/validate", strings.NewReader(
		`{"definition":{"version":2,"steps":[{"type":"execute","bytes":1}]}}`,
	))
	response := httptest.NewRecorder()
	(&Server{}).validatePipeline(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("unexpected response: status=%d body=%s", response.Code, response.Body.String())
	}
}
