// Command fakegithub serves the test GitHub for the E2E suite (Slice 4.7):
// the API's GITHUB_URL and GITHUB_API_URL point at it, and specs sign in on
// its form. Never run it anywhere real: it signs in whoever is typed into
// the form.
//
// Environment: FAKE_GITHUB_ADDR (listen address, default 127.0.0.1:18091),
// FAKE_GITHUB_URL (its own base URL, default http://localhost:18091),
// GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET (the one app it accepts).
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/shravan-7/vaultly/internal/testutil/fakegithub"
)

func main() {
	addr := envOr("FAKE_GITHUB_ADDR", "127.0.0.1:18091")
	base := envOr("FAKE_GITHUB_URL", "http://localhost:18091")
	clientID, secret := os.Getenv("GITHUB_CLIENT_ID"), os.Getenv("GITHUB_CLIENT_SECRET")
	if clientID == "" || secret == "" {
		log.Fatal("fakegithub: GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET are required")
	}
	srv := &http.Server{Addr: addr, Handler: fakegithub.New(base, clientID, secret), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("fakegithub: serving %s on %s", base, addr)
	log.Fatal(srv.ListenAndServe())
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
