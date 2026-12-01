package researchtransport

import (
	"encoding/json"
	"net/http"
)

func HealthHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"mode":   "research",
		})
	})

	return mux
}
