package service

import (
	"context"
	"crypto/sha256"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// SecretHealthMax bounds how many secrets one check opens.
	SecretHealthMax = 5000
	// secretHealthBatch is how many are read at a time, since each can be large.
	secretHealthBatch = 200
	// SecretReusedInMax is how many others a reused secret names.
	SecretReusedInMax = 20
	// secretOldAfter is when a value without an interval of its own counts as
	// old.
	secretOldAfter = 365 * 24 * time.Hour
	// weakPasswordBits is what a password needs to outlast guessing offline.
	weakPasswordBits = 60
	// weakPasswordLength is the shortest that isn't called weak.
	weakPasswordLength = 12
)

// SealedSecret is a secret with its current values, still encrypted.
type SealedSecret struct {
	Secret
	VaultName string
	VersionID uuid.UUID
	FieldsEnc string
}

// SecretHealth is what's wrong with one secret's values (ADR-089).
type SecretHealth struct {
	Secret
	VaultName string
	// Overdue: older than its interval. Old: over a year, without one.
	Overdue bool
	Old     bool
	// Weak: a password that's short or easy to guess.
	Weak bool
	// ReusedIn are other secrets with a value of this one, SecretReusedInMax at
	// most. ReusedCount is how many have the value it shares the most.
	ReusedIn    []uuid.UUID
	ReusedCount int
}

func (h *SecretHealth) unwell() bool { return h.Overdue || h.Old || h.Weak || h.ReusedCount > 0 }

// SecretHealthReport is a check of the vaults the caller can open.
type SecretHealthReport struct {
	Secrets []SecretHealth // those with something wrong, longest unchanged first
	Checked int            // how many were opened
	Total   int            // how many there are; more than Checked past SecretHealthMax
}

// Health checks the values of every secret the caller could reveal: which are
// overdue to change, old, weak or used twice. Nothing decrypted leaves it, and
// nothing about the values is stored; that it was asked is on record.
func (s *SecretService) Health(ctx context.Context, workspaceID uuid.UUID) (SecretHealthReport, error) {
	a, err := requirePermission(ctx, workspaceID, PermRevealSecrets)
	if err != nil {
		return SecretHealthReport{}, err
	}
	all, total, err := s.checkAll(ctx, workspaceID, a.UserID)
	if err != nil {
		return SecretHealthReport{}, err
	}
	report := SecretHealthReport{Checked: len(all), Total: total}
	for i := range all {
		if all[i].unwell() {
			report.Secrets = append(report.Secrets, all[i])
		}
	}
	return report, s.audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(a.UserID), Action: AuditSecretHealthChecked,
		ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID),
		Metadata: map[string]any{"checked": report.Checked, "found": len(report.Secrets)},
	})
}

// checkAll checks up to SecretHealthMax of the secrets the viewer can open, a
// batch at a time, and says how many there are.
func (s *SecretService) checkAll(ctx context.Context, workspaceID, viewerID uuid.UUID) (all []SecretHealth, total int, err error) {
	users := map[[sha256.Size]byte][]int{} // which secrets have a value
	var last *Secret
	for len(all) < SecretHealthMax {
		sealed, left, err := s.store.ListForHealth(ctx, workspaceID, viewerID, last, secretHealthBatch)
		if err != nil {
			return nil, 0, err
		}
		if last == nil {
			total = left
		}
		for i := range sealed {
			h, values, err := s.checkHealth(&sealed[i])
			if err != nil {
				return nil, 0, err
			}
			for _, v := range values {
				key := sha256.Sum256([]byte(v))
				// One secret's values come together, so it would be the last.
				if at := users[key]; len(at) == 0 || at[len(at)-1] != len(all) {
					users[key] = append(at, len(all))
				}
			}
			all = append(all, h)
		}
		if len(sealed) < secretHealthBatch {
			break
		}
		last = &sealed[len(sealed)-1].Secret
	}
	for _, same := range users {
		linkReused(all, same)
	}
	return all, total, nil
}

// checkHealth is what one secret shows by itself, and the values to look for in
// the others.
func (s *SecretService) checkHealth(sec *SealedSecret) (SecretHealth, []string, error) {
	fields, err := s.open(sec.ID, sec.VersionID, sec.FieldsEnc)
	if err != nil {
		return SecretHealth{}, nil, err
	}
	now := s.now()
	return SecretHealth{
		Secret: sec.Secret, VaultName: sec.VaultName, Overdue: sec.RotationOverdue(now),
		// A note isn't a credential, so it doesn't get old.
		Old: sec.RotateEveryDays == nil && sec.Type != SecretTypeSecureNote &&
			sec.RotatedAt.Before(now.Add(-secretOldAfter)),
		Weak: hasWeakPassword(sec.Type, fields, sec.Label),
	}, reusableValues(sec.Type, fields), nil
}

// linkReused notes on each of the secrets that the others have its value. It
// names only a few, so thousands sharing one don't take millions of steps.
func linkReused(all []SecretHealth, same []int) {
	for _, i := range same {
		h := &all[i]
		h.ReusedCount = max(h.ReusedCount, len(same)-1)
		for _, j := range same[:min(len(same), SecretReusedInMax+1)] {
			if i != j && len(h.ReusedIn) < SecretReusedInMax && !slices.Contains(h.ReusedIn, all[j].ID) {
				h.ReusedIn = append(h.ReusedIn, all[j].ID)
			}
		}
		h.ReusedCount = max(h.ReusedCount, len(h.ReusedIn))
	}
}

// reusableValues are the values that shouldn't be in two secrets. An env
// file's and a note's lines hold too much that isn't secret, such as ports.
func reusableValues(t SecretType, fields SecretFields) []string {
	if t == SecretTypeEnvFile || t == SecretTypeSecureNote {
		return nil
	}
	return secretValues(t, fields)
}

func hasWeakPassword(t SecretType, fields SecretFields, label string) bool {
	if t != SecretTypePassword && t != SecretTypeDBCredential {
		return false
	}
	return weakPassword(fields[fieldPassword], label, fields[fieldUsername])
}

// guessableWords are what most guessed passwords are built on.
var guessableWords = func() map[string]bool {
	words := map[string]bool{}
	for w := range strings.FieldsSeq(`password passw passwd pass welcome admin administrator root qwerty qwertyuiop
		letmein changeme changeit secret default login test testing guest master database postgres mysql oracle
		server iloveyou monkey dragon summer winter spring autumn`) {
		words[w] = true
	}
	return words
}()

// leet undoes the usual swaps, so "P@ssw0rd" reads as the word it is.
var leet = strings.NewReplacer("@", "a", "4", "a", "0", "o", "3", "e", "$", "s", "5", "s", "1", "i", "!", "i", "7", "t")

// weakPassword is a rough check, not a proof of strength: short, few different
// characters, or one known word with digits and symbols around it.
func weakPassword(p string, known ...string) bool {
	if p == "" {
		return false
	}
	if utf8.RuneCountInString(p) < weakPasswordLength || guessBits(p) < weakPasswordBits {
		return true
	}
	for _, w := range []string{letters(p), letters(leet.Replace(strings.TrimRight(p, "0123456789!?.#*$@")))} {
		if guessableWords[w] || slices.ContainsFunc(known, func(k string) bool {
			k = letters(k)
			return len(k) >= 4 && w == k
		}) {
			return true
		}
	}
	return false
}

// guessBits is the size, in bits, of the space p could have been picked from.
func guessBits(p string) float64 {
	distinct := map[rune]bool{}
	kinds := map[string]float64{}
	for _, r := range p {
		distinct[r] = true
		switch {
		case unicode.IsLower(r):
			kinds["lower"] = 26
		case unicode.IsUpper(r):
			kinds["upper"] = 26
		case unicode.IsDigit(r):
			kinds["digit"] = 10
		default:
			kinds["other"] = 33
		}
	}
	var pool float64
	for _, n := range kinds {
		pool += n
	}
	// Repeats add little: "aaaaaaaaaaaa" is as good as its one character.
	length := min(float64(utf8.RuneCountInString(p)), 2*float64(len(distinct)))
	return length * math.Log2(pool)
}

// letters are s's letters, lowercased.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
