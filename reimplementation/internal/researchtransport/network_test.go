package researchtransport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPTransport(t *testing.T) {
	server := httptest.NewServer(HealthHandler())
	defer server.Close()

	checkHealth(t, server)
}

func TestHTTPSTransport(t *testing.T) {
	server := httptest.NewTLSServer(HealthHandler())
	defer server.Close()

	checkHealth(t, server)
}

func checkHealth(t *testing.T, server *httptest.Server) {
	t.Helper()

	resp, err := server.Client().Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	var result map[string]string

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if result["status"] != "ok" || result["mode"] != "research" {
		t.Fatalf("unexpected response: %v", result)
	}
}
