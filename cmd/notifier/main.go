package main

import (
	"log"
	"net/http"
	"relay-agent-engine/internal/notifier"
	"time"
)

func main() {
	s := http.Server{Addr: ":8090", Handler: notifier.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(s.ListenAndServe())
}
