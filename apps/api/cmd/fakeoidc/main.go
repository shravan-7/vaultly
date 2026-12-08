// Command fakeoidc serves the test OpenID Connect provider for the E2E
// suite (Slice 4.6): the API's GOOGLE_ISSUER_URL points at it, and specs
// sign in on its form. Never run it anywhere real: it signs in whoever is
// typed into the form.
//
// Environment: FAKE_OIDC_ADDR (listen address, default 127.0.0.1:18090),
// FAKE_OIDC_ISSUER (its own base URL, default http://localhost:18090),
// GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET (the one client it accepts).
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/shravan-7/vaultly/internal/testutil/fakeoidc"
)

func main() {
	addr := envOr("FAKE_OIDC_ADDR", "127.0.0.1:18090")
	issuer := envOr("FAKE_OIDC_ISSUER", "http://localhost:18090")
	clientID, secret := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET")
	if clientID == "" || secret == "" {
		log.Fatal("fakeoidc: GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are required")
	}
	provider, err := fakeoidc.New(issuer, clientID, secret)
	if err != nil {
		log.Fatalf("fakeoidc: %v", err)
	}
	srv := &http.Server{Addr: addr, Handler: provider, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("fakeoidc: serving %s on %s", issuer, addr)
	log.Fatal(srv.ListenAndServe())
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
