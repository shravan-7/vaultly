package keyprovider

import (
	"context"
	"fmt"
	"hash/crc32"
	"net/http"
	"regexp"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/shravan-7/vaultly/internal/crypto"
)

const (
	googleKMSURL   = "https://cloudkms.googleapis.com"
	googleKMSScope = "https://www.googleapis.com/auth/cloudkms"
)

var googleKeyName = regexp.MustCompile(`^projects/[a-z0-9.:-]+/locations/[a-z0-9-]+/keyRings/[A-Za-z0-9_-]+/cryptoKeys/[A-Za-z0-9_-]+$`)

// googleKMS calls Cloud KMS's REST API: two methods don't need its gRPC client.
type googleKMS struct {
	url    string
	client *http.Client
	tokens oauth2.TokenSource
}

// newGoogle signs in with Application Default Credentials: the file
// GOOGLE_APPLICATION_CREDENTIALS names, or the machine's or pod's identity.
func newGoogle(ctx context.Context) (*googleKMS, error) {
	creds, err := within(ctx, func() (*google.Credentials, error) {
		return google.FindDefaultCredentials(ctx, googleKMSScope)
	})
	if err != nil {
		return nil, fmt.Errorf("%w: Google credentials: %w", ErrProvider, err)
	}
	return &googleKMS{url: googleKMSURL, client: newClient(nil), tokens: creds.TokenSource}, nil
}

// within returns when f does, or ctx ends. On a Google machine the library
// asks the metadata server without a context, and takes a minute to give up.
func within[T any](ctx context.Context, f func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := f()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}

// checksum is what Cloud KMS uses to catch bytes damaged on the way.
func checksum(b []byte) int64 { return int64(crc32.Checksum(b, crc32.MakeTable(crc32.Castagnoli))) }

type googleSealRequest struct {
	Plaintext       []byte `json:"plaintext"`
	PlaintextCRC32C int64  `json:"plaintextCrc32c,string"`
	AAD             []byte `json:"additionalAuthenticatedData"`
	AADCRC32C       int64  `json:"additionalAuthenticatedDataCrc32c,string"`
}

type googleSealResponse struct {
	Ciphertext       []byte `json:"ciphertext"`
	CiphertextCRC32C int64  `json:"ciphertextCrc32c,string"`
	VerifiedKey      bool   `json:"verifiedPlaintextCrc32c"`
	VerifiedAAD      bool   `json:"verifiedAdditionalAuthenticatedDataCrc32c"`
}

type googleOpenRequest struct {
	Ciphertext       []byte `json:"ciphertext"`
	CiphertextCRC32C int64  `json:"ciphertextCrc32c,string"`
	AAD              []byte `json:"additionalAuthenticatedData"`
	AADCRC32C        int64  `json:"additionalAuthenticatedDataCrc32c,string"`
}

type googleOpenResponse struct {
	Plaintext       []byte `json:"plaintext"`
	PlaintextCRC32C int64  `json:"plaintextCrc32c,string"`
}

func (g *googleKMS) Seal(ctx context.Context, name string, dataKey []byte, id crypto.KeyID) (sealed []byte, canonical string, err error) {
	aad := []byte(binding(id))
	var out googleSealResponse
	err = g.call(ctx, name, "encrypt", googleSealRequest{
		Plaintext: dataKey, PlaintextCRC32C: checksum(dataKey), AAD: aad, AADCRC32C: checksum(aad),
	}, &out)
	if err != nil {
		return nil, "", err
	}
	if !out.VerifiedKey || !out.VerifiedAAD || out.CiphertextCRC32C != checksum(out.Ciphertext) {
		return nil, "", fmt.Errorf("%w: Cloud KMS's answer was damaged on the way; try again", ErrProvider)
	}
	return out.Ciphertext, name, nil
}

func (g *googleKMS) Open(ctx context.Context, name string, sealed []byte, id crypto.KeyID) ([]byte, error) {
	aad := []byte(binding(id))
	var out googleOpenResponse
	err := g.call(ctx, name, "decrypt", googleOpenRequest{
		Ciphertext: sealed, CiphertextCRC32C: checksum(sealed), AAD: aad, AADCRC32C: checksum(aad),
	}, &out)
	if err != nil {
		return nil, err
	}
	if out.PlaintextCRC32C != checksum(out.Plaintext) {
		return nil, fmt.Errorf("%w: Cloud KMS's answer was damaged on the way; try again", ErrProvider)
	}
	return out.Plaintext, nil
}

func (g *googleKMS) call(ctx context.Context, name, method string, in, out any) error {
	if !googleKeyName.MatchString(name) {
		return fmt.Errorf("%w: the Google key must be projects/P/locations/L/keyRings/R/cryptoKeys/K", ErrEntry)
	}
	token, err := within(ctx, g.tokens.Token)
	if err != nil {
		return fmt.Errorf("%w: Google credentials: %w", ErrProvider, err)
	}
	header := http.Header{"Authorization": {"Bearer " + token.AccessToken}}
	return postJSON(ctx, g.client, g.url+"/v1/"+name+":"+method, header, in, out)
}
