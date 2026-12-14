package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Storage keeps export files until they're deleted (7 days, ADR-060).
type Storage interface {
	Put(ctx context.Context, key string, data []byte) error
	Delete(ctx context.Context, key string) error
	// PresignedURL is a URL the browser can download the file from for
	// ttl, or "" when the API serves the file itself (local storage).
	PresignedURL(ctx context.Context, key, fileName string, ttl time.Duration) (string, error)
}

// ErrBadKey means a storage key outside the export area.
var ErrBadKey = errors.New("invalid export storage key")

// validKey accepts only the keys this package makes: "exports/<uuid>.<ext>".
func validKey(key string) bool {
	rest, ok := strings.CutPrefix(key, "exports/")
	return ok && rest != "" && !strings.ContainsAny(rest, `/\`) && !strings.Contains(rest, "..")
}

// Key is the storage key for an export file.
func Key(exportID, format string) string {
	ext := ".zip"
	if format == "env" {
		ext = envFileName
	}
	return "exports/" + exportID + ext
}

// LocalStorage keeps files in a directory: the Compose stack's exports
// volume, shared by the worker (which writes) and the API (which serves).
type LocalStorage struct {
	dir string
}

// NewLocalStorage returns storage in dir, creating it (0700) if needed.
func NewLocalStorage(dir string) (*LocalStorage, error) {
	if err := os.MkdirAll(filepath.Join(dir, "exports"), 0o700); err != nil {
		return nil, fmt.Errorf("export dir: %w", err)
	}
	return &LocalStorage{dir: dir}, nil
}

func (l *LocalStorage) path(key string) (string, error) {
	if !validKey(key) {
		return "", ErrBadKey
	}
	return filepath.Join(l.dir, filepath.FromSlash(key)), nil
}

// Put writes the file (0600) through a temporary file, so a reader never
// sees half of it.
func (l *LocalStorage) Put(_ context.Context, key string, data []byte) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".export-*")
	if err != nil {
		return fmt.Errorf("export file: %w", err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close() //nolint:errcheck // already failing
		return fmt.Errorf("write export file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("write export file: %w", err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("store export file: %w", err)
	}
	return nil
}

// Delete removes the file; a missing one is fine.
func (l *LocalStorage) Delete(_ context.Context, key string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete export file: %w", err)
	}
	return nil
}

// PresignedURL is "": the API serves local files through its own signed
// link.
func (l *LocalStorage) PresignedURL(context.Context, string, string, time.Duration) (string, error) {
	return "", nil
}

// Open opens a stored file for the API to serve.
func (l *LocalStorage) Open(key string) (*os.File, error) {
	path, err := l.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path) //nolint:gosec // the key is validated; it never comes from a request
	if err != nil {
		return nil, fmt.Errorf("open export file: %w", err)
	}
	return f, nil
}

// S3Config is an S3-compatible bucket: AWS S3, MinIO, R2, B2, and others.
type S3Config struct {
	Bucket, Region, Endpoint string
	AccessKeyID, SecretKey   string
	UsePathStyle             bool
}

// S3Storage keeps files in a bucket and hands out presigned GET URLs.
type S3Storage struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
}

// NewS3Storage returns storage in cfg's bucket.
func NewS3Storage(cfg *S3Config) *S3Storage {
	opts := s3.Options{
		Region:       cfg.Region,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretKey, ""),
		UsePathStyle: cfg.UsePathStyle,
	}
	if cfg.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
	}
	client := s3.New(opts)
	return &S3Storage{client: client, presign: s3.NewPresignClient(client), bucket: cfg.Bucket}
}

// Put uploads the file. Encryption at rest is the bucket's default
// encryption (SSE-S3 on AWS), where the service offers it: set it on the
// bucket (ADR-060).
func (s *S3Storage) Put(ctx context.Context, key string, data []byte) error {
	if !validKey(key) {
		return ErrBadKey
	}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), Body: bytes.NewReader(data),
		ContentLength: aws.Int64(int64(len(data))), ContentType: aws.String("application/octet-stream"),
	})
	if err != nil {
		return fmt.Errorf("upload export: %w", err)
	}
	return nil
}

// Delete removes the object; S3 treats a missing one as deleted.
func (s *S3Storage) Delete(ctx context.Context, key string) error {
	if !validKey(key) {
		return ErrBadKey
	}
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
		return fmt.Errorf("delete export: %w", err)
	}
	return nil
}

// PresignedURL is a GET URL valid for ttl that downloads the file under
// fileName.
func (s *S3Storage) PresignedURL(ctx context.Context, key, fileName string, ttl time.Duration) (string, error) {
	if !validKey(key) {
		return "", ErrBadKey
	}
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
		ResponseContentDisposition: aws.String(ContentDisposition(fileName)),
		ResponseCacheControl:       aws.String("no-store"),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("presign export: %w", err)
	}
	return req.URL, nil
}

// ContentDisposition is the attachment header for fileName.
func ContentDisposition(fileName string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": fileName})
}

// Read fetches an object, for tests and checks.
func (s *S3Storage) Read(ctx context.Context, key string) ([]byte, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("read export: %w", err)
	}
	defer out.Body.Close() //nolint:errcheck // read fully below
	return io.ReadAll(out.Body)
}

// Storage drivers (EXPORT_STORAGE).
const (
	DriverLocal = "local"
	DriverS3    = "s3"
)

// NewStorage returns the configured storage. local is set with local
// storage, for the API to serve files from.
func NewStorage(driver, dir string, s3cfg *S3Config) (storage Storage, local *LocalStorage, err error) {
	if driver == DriverS3 {
		return NewS3Storage(s3cfg), nil, nil
	}
	local, err = NewLocalStorage(dir)
	if err != nil {
		return nil, nil, err
	}
	return local, local, nil
}
