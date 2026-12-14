package crypto

import (
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// KeyID names a master key (Slice 6.4, ADR-058). Values sealed before key
// ids existed carry none and are read as LegacyKeyID.
type KeyID uint16

// LegacyKeyID is the key a value with no key id was sealed with: the only
// key there was, VAULT_MASTER_KEY.
const LegacyKeyID KeyID = 1

// maxKeyID bounds ids so the prefix stays short and parsing is unambiguous.
const maxKeyID = 9999

var (
	// ErrUnknownKey means a value was sealed with a key the ring doesn't
	// hold. Decryption fails: there is no fallback to another key.
	ErrUnknownKey = errors.New("sealed with a master key that isn't configured")
	// ErrInvalidKeyRing means the key settings are inconsistent. Its
	// messages name settings and ids, never key material.
	ErrInvalidKeyRing = errors.New("invalid master key settings")
)

// KeyRing seals with one active master key and opens values sealed with any
// key it holds. A sealed value is "k<id>:" followed by the Cipher's
// base64(nonce || ciphertext): the id says which key opens it. Base64 has no
// ':', so a legacy value (no prefix) can't be mistaken for one with an id.
// Safe for concurrent use.
type KeyRing struct {
	ciphers map[KeyID]*Cipher
	keys    map[KeyID][]byte
	active  KeyID
}

// NewKeyRing returns a ring over raw 32-byte keys, sealing with active.
func NewKeyRing(keys map[KeyID][]byte, active KeyID) (*KeyRing, error) {
	if _, ok := keys[active]; !ok {
		return nil, fmt.Errorf("%w: the active key %d isn't among the keys", ErrInvalidKeyRing, active)
	}
	r := &KeyRing{ciphers: make(map[KeyID]*Cipher, len(keys)), keys: make(map[KeyID][]byte, len(keys)), active: active}
	for id, key := range keys {
		if id == 0 || id > maxKeyID {
			return nil, fmt.Errorf("%w: key id %d is outside 1-%d", ErrInvalidKeyRing, id, maxKeyID)
		}
		for other, k := range keys {
			if other != id && subtle.ConstantTimeCompare(k, key) == 1 {
				return nil, fmt.Errorf("%w: keys %d and %d are the same key", ErrInvalidKeyRing, min(id, other), max(id, other))
			}
		}
		c, err := NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("key %d: %w", id, err)
		}
		r.ciphers[id] = c
		r.keys[id] = append([]byte(nil), key...)
	}
	return r, nil
}

// NewKeyRingFromHex returns a ring holding one hex key as key 1, the
// VAULT_MASTER_KEY-only setup.
func NewKeyRingFromHex(hexKey string) (*KeyRing, error) {
	key, err := ParseKey(hexKey)
	if err != nil {
		return nil, err
	}
	return NewKeyRing(map[KeyID][]byte{LegacyKeyID: key}, LegacyKeyID)
}

// ParseKeyRing builds the ring from the settings (ENV_VARS.md §3.5):
//
//   - single is VAULT_MASTER_KEY, key 1;
//   - multi is VAULT_MASTER_KEYS, "id:hex" pairs separated by commas;
//   - activeID is VAULT_MASTER_KEY_ID, 0 when unset.
//
// VAULT_MASTER_KEY alone seals with key 1. With VAULT_MASTER_KEYS,
// VAULT_MASTER_KEY_ID is required, so which key seals is never a guess.
func ParseKeyRing(single, multi string, activeID int) (*KeyRing, error) {
	keys := map[KeyID][]byte{}
	if single != "" {
		key, err := ParseKey(single)
		if err != nil {
			return nil, fmt.Errorf("VAULT_MASTER_KEY: %w", err)
		}
		keys[LegacyKeyID] = key
	}
	if err := parseKeyList(multi, keys); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: set VAULT_MASTER_KEY or VAULT_MASTER_KEYS", ErrInvalidKeyRing)
	}
	active := KeyID(0)
	switch {
	case activeID < 0 || activeID > maxKeyID:
		return nil, fmt.Errorf("%w: VAULT_MASTER_KEY_ID must be 1-%d", ErrInvalidKeyRing, maxKeyID)
	case activeID > 0:
		active = KeyID(activeID)
	case strings.TrimSpace(multi) != "":
		return nil, fmt.Errorf("%w: VAULT_MASTER_KEY_ID is required with VAULT_MASTER_KEYS", ErrInvalidKeyRing)
	default:
		active = LegacyKeyID
	}
	return NewKeyRing(keys, active)
}

// parseKeyList adds VAULT_MASTER_KEYS's "id:hex" pairs to keys. Key 1 may
// repeat VAULT_MASTER_KEY's value, but not contradict it.
func parseKeyList(multi string, keys map[KeyID][]byte) error {
	seen := map[KeyID]bool{}
	for entry := range strings.SplitSeq(multi, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		idText, hexKey, ok := strings.Cut(entry, ":")
		n, err := strconv.Atoi(strings.TrimSpace(idText))
		if !ok || err != nil || n < 1 || n > maxKeyID {
			return fmt.Errorf("%w: VAULT_MASTER_KEYS entries are id:hex with an id of 1-%d", ErrInvalidKeyRing, maxKeyID)
		}
		id := KeyID(n)
		if seen[id] {
			return fmt.Errorf("%w: VAULT_MASTER_KEYS lists key %d twice", ErrInvalidKeyRing, id)
		}
		seen[id] = true
		key, err := ParseKey(strings.TrimSpace(hexKey))
		if err != nil {
			return fmt.Errorf("VAULT_MASTER_KEYS key %d: %w", id, err)
		}
		if prev, ok := keys[id]; ok && subtle.ConstantTimeCompare(prev, key) != 1 {
			return fmt.Errorf("%w: VAULT_MASTER_KEYS key %d differs from VAULT_MASTER_KEY, which is key 1", ErrInvalidKeyRing, id)
		}
		keys[id] = key
	}
	return nil
}

// DeriveKey derives a 32-byte key for one purpose (info) from the active
// master key with HKDF-SHA256, so the master key itself only ever seals.
// Rotating the master key changes it.
func (r *KeyRing) DeriveKey(info string) ([]byte, error) {
	key, err := hkdf.Key(sha256.New, r.keys[r.active], nil, info, KeySize)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	return key, nil
}

// Active is the id of the key that seals.
func (r *KeyRing) Active() KeyID { return r.active }

// IDs lists the ids the ring holds, in ascending order.
func (r *KeyRing) IDs() []KeyID {
	ids := make([]KeyID, 0, len(r.ciphers))
	for id := range KeyID(maxKeyID) + 1 {
		if _, ok := r.ciphers[id]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// Prefix is what every value sealed with key id starts with.
func Prefix(id KeyID) string { return "k" + strconv.Itoa(int(id)) + ":" }

// Seal encrypts plaintext bound to associatedData with the active key.
func (r *KeyRing) Seal(plaintext, associatedData []byte) (string, error) {
	sealed, err := r.ciphers[r.active].Seal(plaintext, associatedData)
	if err != nil {
		return "", err
	}
	return Prefix(r.active) + sealed, nil
}

// Open reverses Seal, with the key the value names. A value whose key the
// ring doesn't hold is ErrUnknownKey; one that doesn't authenticate is
// ErrDecrypt. Neither falls back to another key.
func (r *KeyRing) Open(encoded string, associatedData []byte) ([]byte, error) {
	id, body := SplitKeyID(encoded)
	c, ok := r.ciphers[id]
	if !ok {
		return nil, fmt.Errorf("%w: key %d", ErrUnknownKey, id)
	}
	return c.Open(body, associatedData)
}

// Reseal re-encrypts a value with the active key, bound to the same
// associated data, and reports whether it changed: a value already sealed
// with the active key is returned as it is.
func (r *KeyRing) Reseal(encoded string, associatedData []byte) (sealed string, changed bool, err error) {
	if id, _ := SplitKeyID(encoded); id == r.active {
		return encoded, false, nil
	}
	plaintext, err := r.Open(encoded, associatedData)
	if err != nil {
		return "", false, err
	}
	sealed, err = r.Seal(plaintext, associatedData)
	if err != nil {
		return "", false, err
	}
	return sealed, true, nil
}

// SplitKeyID returns the key id a sealed value names, and the rest. A value
// with no id is LegacyKeyID's. Unambiguous: base64 has no ':', so a legacy
// value that happens to start with 'k' never parses as an id.
func SplitKeyID(encoded string) (id KeyID, body string) {
	idText, rest, ok := strings.Cut(strings.TrimPrefix(encoded, "k"), ":")
	if !ok || !strings.HasPrefix(encoded, "k") {
		return LegacyKeyID, encoded
	}
	n, err := strconv.Atoi(idText)
	if err != nil || n < 1 || n > maxKeyID || strconv.Itoa(n) != idText {
		// Not a value this package sealed; Open fails it as ErrUnknownKey.
		return 0, rest
	}
	return KeyID(n), rest
}
