package notifier

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

type Delivery struct {
	RunID   string `json:"run_id"`
	Message string `json:"message"`
}

func Handler() http.Handler {
	var mu sync.Mutex
	var receipts []Delivery
	mux := http.NewServeMux()
	mux.HandleFunc("POST /notify", func(w http.ResponseWriter, r *http.Request) {
		var d Delivery
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&d); err != nil || d.RunID == "" || strings.TrimSpace(d.Message) == "" {
			http.Error(w, "invalid delivery", 400)
			return
		}
		mu.Lock()
		receipts = append(receipts, d)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(d)
	})
	mux.HandleFunc("GET /deliveries", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("run_id")
		list := []Delivery{}
		mu.Lock()
		for _, d := range receipts {
			if id == "" || id == d.RunID {
				list = append(list, d)
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	})
	return mux
}
