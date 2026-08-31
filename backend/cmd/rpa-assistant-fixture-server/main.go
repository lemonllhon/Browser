package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"trace-browser/backend/internal/rpaassistant/fixture"
)

func main() {
	address := flag.String("listen", "127.0.0.1:5280", "fixture server listen address")
	flag.Parse()
	server := &http.Server{Addr: *address, Handler: fixture.Handler(), ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("Trace RPA fixture %s listening on http://%s\n", fixture.Version, *address)
	log.Fatal(server.ListenAndServe())
}
