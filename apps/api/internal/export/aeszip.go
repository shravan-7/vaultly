// Package export builds vault export files (Slice 6.6, ADR-060): an
// AES-256 encrypted ZIP, or a .env file, and stores them.
package export

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // WinZip AE-2 mandates PBKDF2-HMAC-SHA1 and HMAC-SHA1
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// WinZip AES (AE-2), the encrypted ZIP format 7-Zip, WinZip, WinRAR, Keka
// and most archive tools open: each entry is deflated, then encrypted with
// AES-256 in CTR mode and authenticated with HMAC-SHA1, under keys derived
// from the password by PBKDF2-HMAC-SHA1 (1000 rounds) with a random salt per
// entry. AE-2 stores no CRC, so nothing about the plaintext leaks. The
// format is fixed by the spec (https://www.winzip.com/en/support/aes-encryption/).
const (
	aesMethod      = 99 // the compression method value marking an AES entry
	aesExtraID     = 0x9901
	aesStrength256 = 3
	aeVersion2     = 2
	aesKeyLen      = 32
	aesSaltLen     = 16
	aesVerifierLen = 2
	aesMACLen      = 10
	aesKDFRounds   = 1000
	flagEncrypted  = 0x1
)

// ZipEntry is one file in the archive.
type ZipEntry struct {
	Name string
	Data []byte
}

// WriteEncryptedZip writes entries to w as an AES-256 encrypted ZIP that
// opens with password.
func WriteEncryptedZip(w io.Writer, password string, entries []ZipEntry, modified time.Time) error {
	zw := zip.NewWriter(w)
	for i := range entries {
		if err := writeEncryptedEntry(zw, password, &entries[i], modified); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeEncryptedEntry(zw *zip.Writer, password string, e *ZipEntry, modified time.Time) error {
	var deflated bytes.Buffer
	fw, err := flate.NewWriter(&deflated, flate.BestCompression)
	if err != nil {
		return fmt.Errorf("deflate: %w", err)
	}
	if _, err = fw.Write(e.Data); err != nil {
		return fmt.Errorf("deflate %s: %w", e.Name, err)
	}
	if err = fw.Close(); err != nil {
		return fmt.Errorf("deflate %s: %w", e.Name, err)
	}

	salt := make([]byte, aesSaltLen)
	if _, err = rand.Read(salt); err != nil {
		return fmt.Errorf("salt: %w", err)
	}
	encKey, macKey, verifier, err := aesKeys(password, salt)
	if err != nil {
		return err
	}
	ciphertext, err := aeCTR(encKey, deflated.Bytes())
	if err != nil {
		return err
	}
	mac := hmac.New(sha1.New, macKey)
	mac.Write(ciphertext)

	payload := make([]byte, 0, aesSaltLen+aesVerifierLen+len(ciphertext)+aesMACLen)
	payload = append(payload, salt...)
	payload = append(payload, verifier...)
	payload = append(payload, ciphertext...)
	payload = append(payload, mac.Sum(nil)[:aesMACLen]...)

	extra := make([]byte, 0, 11)
	extra = binary.LittleEndian.AppendUint16(extra, aesExtraID)
	extra = binary.LittleEndian.AppendUint16(extra, 7)
	extra = binary.LittleEndian.AppendUint16(extra, aeVersion2)
	extra = append(extra, 'A', 'E', aesStrength256)
	extra = binary.LittleEndian.AppendUint16(extra, zip.Deflate)

	h := &zip.FileHeader{
		Name:               e.Name,
		Method:             aesMethod,
		Flags:              flagEncrypted,
		Modified:           modified,
		CRC32:              0, // AE-2: no CRC; the HMAC authenticates the data
		CompressedSize64:   uint64(len(payload)),
		UncompressedSize64: uint64(len(e.Data)),
		Extra:              extra,
	}
	raw, err := zw.CreateRaw(h)
	if err != nil {
		return fmt.Errorf("zip entry %s: %w", e.Name, err)
	}
	if _, err = raw.Write(payload); err != nil {
		return fmt.Errorf("zip entry %s: %w", e.Name, err)
	}
	return nil
}

// aesKeys derives the AES key, the HMAC key and the 2-byte password
// verifier.
func aesKeys(password string, salt []byte) (encKey, macKey, verifier []byte, err error) {
	derived, err := pbkdf2.Key(sha1.New, password, salt, aesKDFRounds, 2*aesKeyLen+aesVerifierLen)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("derive keys: %w", err)
	}
	return derived[:aesKeyLen], derived[aesKeyLen : 2*aesKeyLen], derived[2*aesKeyLen:], nil
}

// aeCTR is AES in WinZip's CTR mode: a 16-byte little-endian counter that
// starts at 1. Encryption and decryption are the same operation.
func aeCTR(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	out := make([]byte, len(data))
	var counter, stream [aes.BlockSize]byte
	var n uint64
	for off := 0; off < len(data); off += aes.BlockSize {
		n++
		binary.LittleEndian.PutUint64(counter[:8], n)
		block.Encrypt(stream[:], counter[:])
		end := min(off+aes.BlockSize, len(data))
		subtle.XORBytes(out[off:end], data[off:end], stream[:end-off])
	}
	return out, nil
}

// ErrWrongPassword means the password doesn't open the archive.
var ErrWrongPassword = errors.New("wrong password, or the archive was altered")

// ReadEncryptedZip opens an archive WriteEncryptedZip made, checking every
// entry's password verifier and MAC. For tests and tooling.
func ReadEncryptedZip(data []byte, password string) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	out := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if f.Method != aesMethod {
			return nil, fmt.Errorf("%w: %s isn't AES-encrypted", ErrWrongPassword, f.Name)
		}
		r, err := f.OpenRaw()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		raw, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		if len(raw) < aesSaltLen+aesVerifierLen+aesMACLen {
			return nil, ErrWrongPassword
		}
		salt, verifier := raw[:aesSaltLen], raw[aesSaltLen:aesSaltLen+aesVerifierLen]
		body, tag := raw[aesSaltLen+aesVerifierLen:len(raw)-aesMACLen], raw[len(raw)-aesMACLen:]
		encKey, macKey, want, err := aesKeys(password, salt)
		if err != nil {
			return nil, err
		}
		mac := hmac.New(sha1.New, macKey)
		mac.Write(body)
		if subtle.ConstantTimeCompare(verifier, want) != 1 || !hmac.Equal(mac.Sum(nil)[:aesMACLen], tag) {
			return nil, ErrWrongPassword
		}
		deflated, err := aeCTR(encKey, body)
		if err != nil {
			return nil, err
		}
		plain, err := io.ReadAll(flate.NewReader(bytes.NewReader(deflated)))
		if err != nil {
			return nil, fmt.Errorf("%s: inflate: %w", f.Name, err)
		}
		out[f.Name] = plain
	}
	return out, nil
}
