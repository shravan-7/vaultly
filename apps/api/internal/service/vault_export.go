package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/export"
)

// Vault export (Slice 6.6, ADR-060): someone who can reveal a vault's
// secrets asks for an export; the worker builds it (an AES-256 encrypted
// ZIP, or a .env file), stores it and emails them. They download it through
// a link valid for an hour, from the app; the file is deleted after 7 days.

// Export formats.
const (
	ExportFormatZip = "zip"
	ExportFormatEnv = "env"
)

// Export statuses.
const (
	ExportPending = "pending"
	ExportReady   = "ready"
	ExportFailed  = "failed"
)

// Export lifetimes (ADR-060).
const (
	ExportLinkTTL   = time.Hour
	ExportRetention = 7 * 24 * time.Hour
)

// exportLinkKeyInfo names the derived key that signs local download links.
const exportLinkKeyInfo = "vaultly/export-link/v1"

var (
	// ErrInvalidExportFormat: not zip or env.
	ErrInvalidExportFormat = errors.New("export format must be zip or env")
	// ErrExportInProgress: the person already has an export of this vault
	// being built.
	ErrExportInProgress = errors.New("an export of this vault is already being prepared")
	// ErrExportNotFound: no such export of yours, or it has expired.
	ErrExportNotFound = errors.New("export not found")
	// ErrExportNotReady: still being built, or failed.
	ErrExportNotReady = errors.New("export isn't ready")
	// ErrExportLinkInvalid: a download link that's forged, altered or
	// expired.
	ErrExportLinkInvalid = errors.New("download link is invalid or has expired")
)

// VaultExport is one export request.
type VaultExport struct {
	ID, WorkspaceID, VaultID, RequestedBy uuid.UUID
	Format, Status                        string
	FileName                              string
	SizeBytes                             int64
	SecretCount                           int
	CreatedAt, ExpiresAt                  time.Time
	ReadyAt                               *time.Time
	StorageKey                            string
}

// ExportContext is what the export's emails name.
type ExportContext struct {
	RequesterEmail, VaultName, WorkspaceName string
}

// SealedExportSecret is a secret with its current version's ciphertext.
type SealedExportSecret struct {
	ID, VersionID  uuid.UUID
	Type, Label    string
	Description    string
	Tags           []string
	EnvironmentTag string
	Status         string
	ExpiresAt      *time.Time
	VersionNumber  int
	FieldsEnc      string
}

// ExpiredExport is an export due for deletion, with the key its file has if
// one was stored.
type ExpiredExport struct {
	ID         uuid.UUID
	StorageKey string
}

// VaultExportStore keeps export requests.
type VaultExportStore interface {
	// Create returns ErrExportInProgress if one is pending for the person
	// and vault.
	Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, format string) (VaultExport, error)
	Get(ctx context.Context, id uuid.UUID) (VaultExport, error)
	List(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) ([]VaultExport, error)
	MarkReady(ctx context.Context, e *VaultExport) (bool, error)
	MarkFailed(ctx context.Context, id uuid.UUID) (bool, error)
	// RevertReady fails a ready export whose emails couldn't be queued.
	RevertReady(ctx context.Context, id uuid.UUID) (bool, error)
	ListExpired(ctx context.Context, limit int) ([]ExpiredExport, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Context(ctx context.Context, id uuid.UUID) (ExportContext, error)
	ExportableSecrets(ctx context.Context, workspaceID, vaultID uuid.UUID) ([]SealedExportSecret, error)
}

// ExportEnqueuer queues the worker's job for an export.
type ExportEnqueuer interface {
	EnqueueVaultExport(ctx context.Context, exportID uuid.UUID) error
}

// ExportReadyEmail tells the requester the file is ready, with a link to
// the app (not to the file).
type ExportReadyEmail struct {
	To, VaultName, WorkspaceName, Link string
	Format                             string
	ExpiresAt                          time.Time
}

// ExportPasswordEmail carries a ZIP's password, apart from its link.
type ExportPasswordEmail struct {
	To, VaultName, Password string
}

// ExportFailedEmail says an export couldn't be built.
type ExportFailedEmail struct {
	To, VaultName string
}

// ExportMailer queues the export's emails (the sealing outbox, ADR-040).
type ExportMailer interface {
	SendExportReadyEmail(ctx context.Context, e *ExportReadyEmail) error
	SendExportPasswordEmail(ctx context.Context, e *ExportPasswordEmail) error
	SendExportFailedEmail(ctx context.Context, e *ExportFailedEmail) error
}

// KeyDeriver derives a purpose key from the master key ring.
type KeyDeriver interface {
	DeriveKey(info string) ([]byte, error)
}

// VaultExportDeps wires the export service. The API needs Vaults, Audit,
// Tx, Queue and Storage; the worker needs Cipher, Mailer and Storage.
type VaultExportDeps struct {
	Store  VaultExportStore
	Vaults VaultGate
	// IPs checks the address a download link is opened from (ADR-083). The
	// worker needs none.
	IPs     ExportIPCheck
	Audit   AuditRecorder
	Tx      Transactor
	Queue   ExportEnqueuer
	Storage export.Storage
	Cipher  SecretCipher
	Keys    KeyDeriver
	Mailer  ExportMailer
	WebURL  string
	Log     *zap.Logger
}

// ExportIPCheck is what VaultExportDeps.IPs needs; *WorkspaceService has it.
type ExportIPCheck interface {
	CheckIP(ctx context.Context, workspaceID uuid.UUID) error
}

// VaultExportService handles exports on both sides.
type VaultExportService struct {
	d   VaultExportDeps
	now func() time.Time
}

// NewVaultExportService returns the export service.
func NewVaultExportService(d *VaultExportDeps) *VaultExportService {
	if d.Log == nil {
		d.Log = zap.NewNop()
	}
	return &VaultExportService{d: *d, now: time.Now}
}

// Request asks for an export of a vault. The caller must be able to reveal
// its secrets (and has re-verified: the route requires it). Audited as
// vault.exported; the worker builds the file.
func (s *VaultExportService) Request(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, format string) (VaultExport, error) {
	if format != ExportFormatZip && format != ExportFormatEnv {
		return VaultExport{}, ErrInvalidExportFormat
	}
	if err := openVault(ctx, s.d.Vaults, workspaceID, vaultID, PermRevealSecrets); err != nil {
		return VaultExport{}, err
	}
	var e VaultExport
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if e, err = s.d.Store.Create(ctx, workspaceID, vaultID, userID, format); err != nil {
			return err
		}
		info, err := s.d.Store.Context(ctx, e.ID)
		if err != nil {
			return err
		}
		return s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditVaultExported,
			ResourceType: ResourceVault, ResourceID: &vaultID, ResourceLabel: info.VaultName,
			Metadata: map[string]any{metaFormat: format, "exportId": e.ID.String()},
		})
	})
	if err != nil {
		return VaultExport{}, err
	}
	if err = s.d.Queue.EnqueueVaultExport(ctx, e.ID); err != nil {
		// Not queued: fail it now, so the person can ask again.
		if _, markErr := s.d.Store.MarkFailed(ctx, e.ID); markErr != nil {
			s.d.Log.Error("mark unqueued export failed", zap.Error(markErr))
		}
		return VaultExport{}, fmt.Errorf("queue export: %w", err)
	}
	return e, nil
}

// List is the caller's unexpired exports of a vault.
func (s *VaultExportService) List(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) ([]VaultExport, error) {
	if err := openVault(ctx, s.d.Vaults, workspaceID, vaultID, PermRevealSecrets); err != nil {
		return nil, err
	}
	return s.d.Store.List(ctx, workspaceID, vaultID, userID)
}

// ExportLink is where to download a ready export from, until ExpiresAt.
// Path is set for local storage: the API path to append to the API's base
// URL. URL is set for S3: a presigned URL.
type ExportLink struct {
	URL, Path string
	ExpiresAt time.Time
	FileName  string
}

// Link gives the requester a download link valid for an hour. Only they can
// get one, and only while they can still reveal the vault's secrets.
func (s *VaultExportService) Link(ctx context.Context, workspaceID, vaultID, exportID, userID uuid.UUID) (ExportLink, error) {
	e, err := s.ownExport(ctx, workspaceID, vaultID, exportID, userID)
	if err != nil {
		return ExportLink{}, err
	}
	if e.Status != ExportReady {
		return ExportLink{}, ErrExportNotReady
	}
	expires := s.now().Add(ExportLinkTTL).Truncate(time.Second)
	url, err := s.d.Storage.PresignedURL(ctx, e.StorageKey, e.FileName, ExportLinkTTL)
	if err != nil {
		return ExportLink{}, err
	}
	link := ExportLink{URL: url, ExpiresAt: expires, FileName: e.FileName}
	if url == "" {
		sig, err := s.sign(e.ID, expires)
		if err != nil {
			return ExportLink{}, err
		}
		link.Path = "/exports/" + e.ID.String() + "/file?expires=" + strconv.FormatInt(expires.Unix(), 10) + "&sig=" + sig
	}
	return link, nil
}

// ownExport is the caller's unexpired export of the vault, while they can
// still reveal its secrets; anyone else's is ErrExportNotFound.
func (s *VaultExportService) ownExport(ctx context.Context, workspaceID, vaultID, exportID, userID uuid.UUID) (VaultExport, error) {
	if err := openVault(ctx, s.d.Vaults, workspaceID, vaultID, PermRevealSecrets); err != nil {
		return VaultExport{}, err
	}
	e, err := s.d.Store.Get(ctx, exportID)
	if err != nil {
		return VaultExport{}, err
	}
	if e.WorkspaceID != workspaceID || e.VaultID != vaultID || e.RequestedBy != userID || !e.ExpiresAt.After(s.now()) {
		return VaultExport{}, ErrExportNotFound
	}
	return e, nil
}

func (s *VaultExportService) sign(id uuid.UUID, expires time.Time) (string, error) {
	key, err := s.d.Keys.DeriveKey(exportLinkKeyInfo)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id.String() + "|" + strconv.FormatInt(expires.Unix(), 10)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// OpenLink checks a local download link and returns the export it serves.
// Anyone holding a valid link may download, for its hour: like a presigned
// URL. The file is still the encrypted ZIP, or the .env the requester
// chose.
func (s *VaultExportService) OpenLink(ctx context.Context, exportID uuid.UUID, expiresUnix, sig string) (VaultExport, error) {
	unix, err := strconv.ParseInt(expiresUnix, 10, 64)
	if err != nil {
		return VaultExport{}, ErrExportLinkInvalid
	}
	expires := time.Unix(unix, 0)
	want, err := s.sign(exportID, expires)
	if err != nil {
		return VaultExport{}, err
	}
	if !hmac.Equal([]byte(want), []byte(sig)) || !expires.After(s.now()) || expires.After(s.now().Add(ExportLinkTTL+time.Minute)) {
		return VaultExport{}, ErrExportLinkInvalid
	}
	e, err := s.d.Store.Get(ctx, exportID)
	if errors.Is(err, ErrExportNotFound) || (err == nil && (e.Status != ExportReady || !e.ExpiresAt.After(s.now()))) {
		return VaultExport{}, ErrExportLinkInvalid
	}
	if err != nil {
		return VaultExport{}, err
	}
	if ipErr := s.d.IPs.CheckIP(ctx, e.WorkspaceID); ipErr != nil {
		return VaultExport{}, ipErr
	}
	return e, nil
}

// Build runs in the worker: it decrypts the vault's secrets, builds the
// file, stores it and emails the requester (a ZIP's password separately).
// An export no longer pending is left alone, so a retried task is safe.
func (s *VaultExportService) Build(ctx context.Context, exportID uuid.UUID) error {
	e, err := s.d.Store.Get(ctx, exportID)
	if errors.Is(err, ErrExportNotFound) {
		return nil // deleted meanwhile (its vault or workspace went)
	}
	if err != nil {
		return err
	}
	if e.Status != ExportPending {
		return nil
	}
	info, err := s.d.Store.Context(ctx, e.ID)
	if err != nil {
		return err
	}
	now := s.now()
	data, password, count, err := s.buildFile(ctx, &e, &info, now)
	if err != nil {
		return err
	}
	e.StorageKey = export.Key(e.ID.String(), e.Format)
	e.FileName = export.FileName(info.VaultName, e.Format, now)
	e.SizeBytes, e.SecretCount = int64(len(data)), count
	if putErr := s.d.Storage.Put(ctx, e.StorageKey, data); putErr != nil {
		return putErr
	}
	ok, err := s.markBuilt(ctx, &e, &info)
	if err != nil {
		return err
	}
	if !ok {
		// Not pending any more (failed meanwhile): don't leave the file.
		return s.d.Storage.Delete(ctx, e.StorageKey)
	}
	if notifyErr := s.notifyReady(ctx, &e, &info, password); notifyErr != nil {
		// A retry wouldn't resend (the export is no longer pending), and a
		// ZIP's password lives only in that email: undo, and say it failed.
		s.d.Log.Error("export emails failed; reverting", zap.String("export_id", e.ID.String()), zap.Error(notifyErr))
		return s.revertReady(ctx, &e, &info)
	}
	return nil
}

// markBuilt marks the export ready and records when: the file holds the
// secrets as they were by now, not as they were when it was asked for
// (ADR-087). False when it wasn't pending any more.
func (s *VaultExportService) markBuilt(ctx context.Context, e *VaultExport, info *ExportContext) (ok bool, err error) {
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if ok, err = s.d.Store.MarkReady(ctx, e); err != nil || !ok {
			return err
		}
		return s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: e.WorkspaceID, Action: AuditVaultExportBuilt,
			ResourceType: ResourceVault, ResourceID: &e.VaultID, ResourceLabel: info.VaultName,
			Metadata: map[string]any{metaFormat: e.Format, "exportId": e.ID.String(), metaSecretCount: e.SecretCount},
		})
	})
	return ok, err
}

// revertReady fails a ready export and deletes its file, then tells the
// requester (best effort: if that email fails too, the export page says it
// failed).
func (s *VaultExportService) revertReady(ctx context.Context, e *VaultExport, info *ExportContext) error {
	if _, err := s.d.Store.RevertReady(ctx, e.ID); err != nil {
		return err
	}
	if err := s.d.Storage.Delete(ctx, e.StorageKey); err != nil {
		s.d.Log.Error("delete reverted export file", zap.String("export_id", e.ID.String()), zap.Error(err))
	}
	if err := s.d.Mailer.SendExportFailedEmail(ctx, &ExportFailedEmail{To: info.RequesterEmail, VaultName: info.VaultName}); err != nil {
		s.d.Log.Error("export failed email", zap.String("export_id", e.ID.String()), zap.Error(err))
	}
	return nil
}

func (s *VaultExportService) buildFile(ctx context.Context, e *VaultExport, info *ExportContext, now time.Time) (data []byte, password string, count int, err error) {
	sealed, err := s.d.Store.ExportableSecrets(ctx, e.WorkspaceID, e.VaultID)
	if err != nil {
		return nil, "", 0, err
	}
	secrets := make([]export.Secret, 0, len(sealed))
	for i := range sealed {
		sec := &sealed[i]
		fields, openErr := openSecretFields(s.d.Cipher, sec.ID, sec.VersionID, sec.FieldsEnc)
		if openErr != nil {
			return nil, "", 0, openErr
		}
		standard, custom, splitErr := SplitSecretFields(fields)
		if splitErr != nil {
			return nil, "", 0, splitErr
		}
		out := export.Secret{
			Label: sec.Label, Type: sec.Type, Description: sec.Description, Tags: sec.Tags,
			EnvironmentTag: sec.EnvironmentTag, Status: sec.Status, ExpiresAt: sec.ExpiresAt,
			Version: sec.VersionNumber, Fields: standard,
		}
		for i := range custom {
			out.CustomFields = append(out.CustomFields, export.CustomField(custom[i]))
		}
		secrets = append(secrets, out)
	}
	if e.Format == ExportFormatEnv {
		return export.BuildEnv(info.VaultName, secrets, now), "", len(secrets), nil
	}
	entries, err := export.BuildZipEntries(&export.Document{
		Format: "vaultly-export/v1", Vault: info.VaultName, Workspace: info.WorkspaceName, ExportedAt: now, Secrets: secrets,
	})
	if err != nil {
		return nil, "", 0, err
	}
	if password, err = export.NewPassword(); err != nil {
		return nil, "", 0, err
	}
	var buf bytesBuffer
	if zipErr := export.WriteEncryptedZip(&buf, password, entries, now); zipErr != nil {
		return nil, "", 0, zipErr
	}
	return buf.b, password, len(secrets), nil
}

func (s *VaultExportService) notifyReady(ctx context.Context, e *VaultExport, info *ExportContext, password string) error {
	link := s.d.WebURL + "/vaults/" + e.VaultID.String() + "/exports/" + e.ID.String() + "?workspace=" + e.WorkspaceID.String()
	err := s.d.Mailer.SendExportReadyEmail(ctx, &ExportReadyEmail{
		To: info.RequesterEmail, VaultName: info.VaultName, WorkspaceName: info.WorkspaceName,
		Link: link, Format: e.Format, ExpiresAt: e.ExpiresAt,
	})
	if err != nil {
		return err
	}
	if password != "" {
		// A separate email: the link alone doesn't open the archive.
		if mailErr := s.d.Mailer.SendExportPasswordEmail(ctx, &ExportPasswordEmail{
			To: info.RequesterEmail, VaultName: info.VaultName, Password: password,
		}); mailErr != nil {
			return mailErr
		}
	}
	s.d.Log.Info("vault export ready", zap.String("export_id", e.ID.String()), zap.String("format", e.Format),
		zap.Int("secrets", e.SecretCount), zap.Int64("bytes", e.SizeBytes))
	return nil
}

// Fail marks an export failed after the worker gave up, and tells the
// requester.
func (s *VaultExportService) Fail(ctx context.Context, exportID uuid.UUID) error {
	e, err := s.d.Store.Get(ctx, exportID)
	if err != nil {
		return err
	}
	ok, err := s.d.Store.MarkFailed(ctx, exportID)
	if err != nil || !ok {
		return err
	}
	// A file may have been stored before the status update failed.
	if delErr := s.d.Storage.Delete(ctx, export.Key(e.ID.String(), e.Format)); delErr != nil {
		s.d.Log.Error("delete failed export file", zap.String("export_id", e.ID.String()), zap.Error(delErr))
	}
	info, err := s.d.Store.Context(ctx, exportID)
	if err != nil {
		return err
	}
	return s.d.Mailer.SendExportFailedEmail(ctx, &ExportFailedEmail{To: info.RequesterEmail, VaultName: info.VaultName})
}

// PurgeExpired deletes exports, and their files, 7 days after the request
// (ExportRetention). A file that won't delete keeps its row, to try again.
func (s *VaultExportService) PurgeExpired(ctx context.Context) error {
	total := 0
	for {
		due, err := s.d.Store.ListExpired(ctx, 100)
		if err != nil {
			return err
		}
		deleted := 0
		for i := range due {
			x := &due[i]
			if err := s.d.Storage.Delete(ctx, x.StorageKey); err != nil {
				s.d.Log.Error("delete export file", zap.String("export_id", x.ID.String()), zap.Error(err))
				continue
			}
			if err := s.d.Store.Delete(ctx, x.ID); err != nil {
				return err
			}
			deleted++
		}
		total += deleted
		if len(due) < 100 || deleted == 0 {
			break
		}
	}
	s.d.Log.Info("purged expired vault exports", zap.Int("exports", total))
	return nil
}

// bytesBuffer is a minimal io.Writer collecting bytes.
type bytesBuffer struct{ b []byte }

func (w *bytesBuffer) Write(p []byte) (int, error) {
	w.b = append(w.b, p...)
	return len(p), nil
}
