// Package password hashes and verifies user passwords with Argon2id.
//
// Argon2id is the OWASP-recommended password-hash (PHC winner): memory-hard and,
// unlike bcrypt, it does not silently truncate input at 72 bytes. Parameters are
// config-driven with OWASP defaults; see ADR-018.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// ErrInvalidHash is returned when a stored hash is not a recognizable encoding.
var ErrInvalidHash = errors.New("invalid password hash encoding")

// Params are the Argon2id cost parameters. The defaults follow the OWASP
// Password Storage Cheat Sheet (m = 19 MiB, t = 2, p = 1) and are safe to
// override via config.
type Params struct {
	Memory      uint32 // memory in KiB
	Iterations  uint32 // number of passes over the memory
	Parallelism uint8  // number of threads
	SaltLength  uint32 // salt length in bytes
	KeyLength   uint32 // derived key length in bytes
}

// DefaultParams returns the OWASP-recommended Argon2id parameters.
func DefaultParams() Params {
	return Params{
		Memory:      19456, // 19 MiB
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

// Hasher hashes and verifies passwords with a fixed set of Argon2id parameters.
// Construct one with NewHasher and keep it for the process lifetime; inject it
// into the service that owns password handling. Holding the parameters on a
// struct (rather than a package global) keeps hashing deterministic and
// testable and lets config drive the cost.
type Hasher struct {
	params Params
	slots  chan struct{} // one for each hash being made
}

// maxHashes bounds the hashes made at once. Each takes its memory (19 MiB by
// default), so without a bound a busy moment took more than a container has.
// More at once isn't faster (ADR-105), and eight fit in the Helm chart's limit
// however many cores the machine has.
const maxHashes = 8

// NewHasher builds a Hasher. A zero-value Params falls back to DefaultParams so
// callers that don't tune the cost still get a safe configuration.
func NewHasher(p Params) *Hasher {
	if p.Memory == 0 || p.Iterations == 0 || p.Parallelism == 0 || p.SaltLength == 0 || p.KeyLength == 0 {
		p = DefaultParams()
	}
	return &Hasher{params: p, slots: make(chan struct{}, min(runtime.GOMAXPROCS(0), maxHashes))}
}

// key derives a key, once there's a slot for it.
func (h *Hasher) key(plain string, salt []byte, p Params, length uint32) []byte {
	h.slots <- struct{}{}
	defer func() { <-h.slots }()
	return argon2.IDKey([]byte(plain), salt, p.Iterations, p.Memory, p.Parallelism, length)
}

// Hash returns a PHC-encoded Argon2id hash of plain, suitable for storage.
func (h *Hasher) Hash(plain string) (string, error) {
	salt := make([]byte, h.params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return encode(h.params, salt, h.key(plain, salt, h.params, h.params.KeyLength)), nil
}

// Check reports whether plain matches hash. Only Argon2id hashes verify;
// anything else fails closed (returns false), reading the same as a wrong
// password — no encoding oracle.
func (h *Hasher) Check(plain, hash string) bool {
	if !isArgon2id(hash) {
		return false
	}
	p, salt, key, err := decode(hash)
	if err != nil {
		return false
	}
	// argon2.IDKey requires a uint32 key length; len(key) is the decoded hash
	// byte count (≤ KeyLength, default 32) and cannot overflow uint32. The
	// conversion is inherent to argon2's signature — unlike the config-driven
	// conversions (which unsigned config types eliminate), there is no clean
	// restructure here, so G115 is suppressed with a scoped, specific nolint.
	//nolint:gosec // G115: len(key) is the decoded hash size; bounded, cannot overflow uint32.
	other := h.key(plain, salt, p, uint32(len(key)))
	return subtle.ConstantTimeCompare(key, other) == 1
}

// encode produces the PHC-style string: $argon2id$v=19$m=M,t=T,p=P$<salt>$<key>.
// Base64 is raw (no padding) so the $ delimiters split cleanly.
func encode(p Params, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Iterations, p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

// decode parses a PHC-style Argon2id string back into parameters, salt, and key.
func decode(hash string) (p Params, salt, key []byte, err error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return Params{}, nil, nil, fmt.Errorf("%w: missing argon2id marker", ErrInvalidHash)
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil {
		return Params{}, nil, nil, fmt.Errorf("%w: bad version segment", ErrInvalidHash)
	}
	if version != argon2.Version {
		return Params{}, nil, nil, fmt.Errorf("%w: unsupported version %d", ErrInvalidHash, version)
	}
	if p, err = decodeParams(parts[3]); err != nil {
		return Params{}, nil, nil, err
	}
	if salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		return Params{}, nil, nil, fmt.Errorf("%w: bad salt", ErrInvalidHash)
	}
	if key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil {
		return Params{}, nil, nil, fmt.Errorf("%w: bad key", ErrInvalidHash)
	}
	return p, salt, key, nil
}

// decodeParams parses the "m=M,t=T,p=P" parameter segment.
func decodeParams(segment string) (Params, error) {
	var p Params
	for _, field := range strings.Split(segment, ",") {
		k, v, found := strings.Cut(field, "=")
		if !found {
			return Params{}, fmt.Errorf("%w: bad param %q", ErrInvalidHash, field)
		}
		switch k {
		case "m":
			m, err := parseUint32(v)
			if err != nil {
				return Params{}, err
			}
			p.Memory = m
		case "t":
			t, err := parseUint32(v)
			if err != nil {
				return Params{}, err
			}
			p.Iterations = t
		case "p":
			// ParseUint with bitSize 8 rejects anything > 255 before the uint8
			// conversion, so gosec does not flag the narrowing.
			parallel, err := strconv.ParseUint(v, 10, 8)
			if err != nil {
				return Params{}, fmt.Errorf("%w: bad parallelism", ErrInvalidHash)
			}
			p.Parallelism = uint8(parallel)
		default:
			return Params{}, fmt.Errorf("%w: unknown param %q", ErrInvalidHash, k)
		}
	}
	// All three cost params must be present: a hash missing any of m/t/p (e.g.
	// "$argon2id$v=19$m=19456$salt$key") leaves them zero, which makes
	// argon2.IDKey divide by parallelism 0 / run with no iterations. Reject it
	// here so a malformed stored hash fails closed on verify instead of panicking.
	if p.Memory == 0 || p.Iterations == 0 || p.Parallelism == 0 {
		return Params{}, fmt.Errorf("%w: missing m/t/p parameter", ErrInvalidHash)
	}
	return p, nil
}

// parseUint32 parses a non-negative decimal value into uint32.
func parseUint32(s string) (uint32, error) {
	v, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: bad numeric value", ErrInvalidHash)
	}
	return uint32(v), nil
}

func isArgon2id(hash string) bool { return strings.HasPrefix(hash, "$argon2id$") }
