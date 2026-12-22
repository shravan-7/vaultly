package backup

import (
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
)

// MinPassphraseLength is the shortest backup passphrase accepted.
const MinPassphraseLength = 16

var (
	// ErrNoKey means nothing says how to encrypt or open a backup.
	ErrNoKey = errors.New("no backup key")
	// ErrTwoKeys means both a passphrase and a public key are set for backups.
	ErrTwoKeys = errors.New("set BACKUP_PASSPHRASE or BACKUP_RECIPIENT, not both")
	// ErrWeakPassphrase means the passphrase is too short.
	ErrWeakPassphrase = fmt.Errorf("BACKUP_PASSPHRASE must be at least %d characters", MinPassphraseLength)
	// ErrReusedSecret means the passphrase is one of the instance's own
	// secrets: whoever had it would have both halves.
	ErrReusedSecret = errors.New("BACKUP_PASSPHRASE must be a secret of its own, not a master key or a database password")
)

// Recipients is who a new backup is encrypted for: a passphrase, or age
// public keys (separated by commas), with which this host can write backups
// it can't read. The keys are age's post-quantum ones: a backup may be kept,
// or stolen and kept, for longer than the others are safe. inUse are the instance's other secrets, which the
// passphrase mustn't repeat.
func Recipients(passphrase, publicKeys string, inUse ...string) ([]age.Recipient, error) {
	switch {
	case passphrase != "" && publicKeys != "":
		return nil, ErrTwoKeys
	case publicKeys != "":
		rs, err := age.ParsePostQuantumRecipients(lines(publicKeys))
		if err != nil {
			return nil, fmt.Errorf("BACKUP_RECIPIENT: %w", err)
		}
		return rs, nil
	case passphrase == "":
		return nil, fmt.Errorf("%w: set BACKUP_PASSPHRASE or BACKUP_RECIPIENT", ErrNoKey)
	case len(passphrase) < MinPassphraseLength:
		return nil, ErrWeakPassphrase
	}
	for _, s := range inUse {
		if s != "" && strings.EqualFold(s, passphrase) {
			return nil, ErrReusedSecret
		}
	}
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, fmt.Errorf("BACKUP_PASSPHRASE: %w", err)
	}
	return []age.Recipient{r}, nil
}

// Identities is what opens a backup: the passphrase, the private keys, or
// both, each tried in turn.
func Identities(passphrase, privateKeys string) ([]age.Identity, error) {
	var ids []age.Identity
	if privateKeys != "" {
		parsed, err := age.ParseIdentities(lines(privateKeys))
		if err != nil {
			// The parser's error can quote the line: a private key.
			return nil, errIdentity
		}
		ids = parsed
	}
	if passphrase != "" {
		id, err := age.NewScryptIdentity(passphrase)
		if err != nil {
			return nil, fmt.Errorf("BACKUP_PASSPHRASE: %w", err)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: set BACKUP_PASSPHRASE or BACKUP_IDENTITY, whichever the backup was made for", ErrNoKey)
	}
	return ids, nil
}

var errIdentity = errors.New("BACKUP_IDENTITY isn't an age private key (AGE-SECRET-KEY-PQ-1...)")

// lines reads a comma-separated setting as age reads its key files.
func lines(v string) *strings.Reader {
	return strings.NewReader(strings.ReplaceAll(strings.ReplaceAll(v, " ", ""), ",", "\n"))
}
