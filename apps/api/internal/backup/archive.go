// Package backup writes the instance's database and export files to one
// encrypted file, and restores that on an empty database (Slice 11.2,
// ADR-079). The migrate command runs it as the database owner.
//
// The file is a gzipped tar, encrypted with age, so age and tar open it
// without Vaultly:
//
//	manifest.json            what it is: release, schema, tables, master key ids
//	tables/<name>/000001     the table's rows as COPY text, in parts
//	files/exports/<file>     an export file, sealed with a master key
//	end.json                 how many rows and files there were
//
// It's written and read as a stream: nothing touches the disk unencrypted.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"filippo.io/age"
)

// format is the archive's layout. A restore refuses any other.
const format = 1

const (
	manifestName = "manifest.json"
	endName      = "end.json"
	tablePrefix  = "tables/"
	filePrefix   = "files/"

	// partSize bounds what's held in memory: a table's length isn't known
	// ahead, and tar wants each entry's.
	partSize = 4 << 20
	// maxJSON bounds the two JSON entries.
	maxJSON = 16 << 20
)

var (
	// ErrWrongKey means the passphrase or private key doesn't open the file.
	ErrWrongKey = errors.New("this passphrase or key doesn't open the backup")
	// ErrDamaged means the file isn't a whole backup.
	ErrDamaged = errors.New("the backup is damaged or cut short")
	// ErrFormat means another version of Vaultly wrote it differently.
	ErrFormat = errors.New("this backup's format isn't known to this release")
)

// Manifest says what a backup holds.
type Manifest struct {
	Format    int       `json:"format"`
	Release   string    `json:"release"`
	Schema    uint      `json:"schema"`
	CreatedAt time.Time `json:"createdAt"`
	// MasterKeys are the ids (never the keys) of the master keys its values
	// are sealed with: what a restore needs configured.
	MasterKeys []int      `json:"masterKeys"`
	Tables     []Table    `json:"tables"`
	Sequences  []Sequence `json:"sequences"`
}

// Table is a table and the columns its rows are written in.
type Table struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
}

// Sequence is where a sequence had got to.
type Sequence struct {
	Name   string `json:"name"`
	Value  int64  `json:"value"`
	Called bool   `json:"called"`
}

// Totals is what was written, or read back.
type Totals struct {
	Rows  map[string]int64 `json:"rows"`
	Files int              `json:"files"`
}

// AllRows is the rows of every table.
func (t Totals) AllRows() int64 {
	var n int64
	for _, rows := range t.Rows {
		n += rows
	}
	return n
}

type archiveWriter struct {
	enc io.WriteCloser
	gz  *gzip.Writer
	tar *tar.Writer
	at  time.Time
}

func newArchiveWriter(w io.Writer, to []age.Recipient, at time.Time) (*archiveWriter, error) {
	enc, err := age.Encrypt(w, to...)
	if err != nil {
		return nil, fmt.Errorf("encrypt the backup: %w", err)
	}
	gz := gzip.NewWriter(enc)
	return &archiveWriter{enc: enc, gz: gz, tar: tar.NewWriter(gz), at: at}, nil
}

// Close finishes the file. One that wasn't closed doesn't open.
func (a *archiveWriter) Close() error {
	for _, c := range []io.Closer{a.tar, a.gz, a.enc} {
		if err := c.Close(); err != nil {
			return fmt.Errorf("finish the backup: %w", err)
		}
	}
	return nil
}

func (a *archiveWriter) header(name string, size int64) error {
	err := a.tar.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0o600, ModTime: a.at, Format: tar.FormatPAX})
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

func (a *archiveWriter) bytes(name string, data []byte) error {
	if err := a.header(name, int64(len(data))); err != nil {
		return err
	}
	if _, err := a.tar.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

func (a *archiveWriter) json(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return a.bytes(name, data)
}

// partWriter writes a stream of any length as numbered entries.
type partWriter struct {
	a    *archiveWriter
	name string
	n    int
	buf  []byte
}

func (p *partWriter) Write(b []byte) (int, error) {
	p.buf = append(p.buf, b...)
	if len(p.buf) >= partSize {
		if err := p.Close(); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}

// Close writes what's left.
func (p *partWriter) Close() error {
	if len(p.buf) == 0 {
		return nil
	}
	p.n++
	err := p.a.bytes(fmt.Sprintf("%s%s/%06d", tablePrefix, p.name, p.n), p.buf)
	p.buf = p.buf[:0]
	return err
}

type archiveReader struct {
	gz   *gzip.Reader
	tar  *tar.Reader
	head *tar.Header // the entry the reader is at, nil after the last
}

// openArchive decrypts r and reads up to the manifest.
func openArchive(r io.Reader, ids []age.Identity) (*archiveReader, *Manifest, error) {
	dec, err := age.Decrypt(r, ids...)
	if err != nil {
		var noMatch *age.NoIdentityMatchError
		if errors.As(err, &noMatch) {
			return nil, nil, ErrWrongKey
		}
		return nil, nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	gz, err := gzip.NewReader(dec)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	a := &archiveReader{gz: gz, tar: tar.NewReader(gz)}
	err = a.next()
	if err != nil {
		return nil, nil, err
	}
	var m Manifest
	err = a.json(manifestName, &m)
	if err != nil {
		return nil, nil, err
	}
	if m.Format != format {
		return nil, nil, fmt.Errorf("%w (format %d, from release %s)", ErrFormat, m.Format, m.Release)
	}
	return a, &m, nil
}

func (a *archiveReader) next() error {
	h, err := a.tar.Next()
	if errors.Is(err, io.EOF) {
		a.head = nil
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	a.head = h
	return nil
}

// json reads the current entry, which must be name, and moves on.
func (a *archiveReader) json(name string, v any) error {
	if a.head == nil || a.head.Name != name {
		return fmt.Errorf("%w: no %s where it should be", ErrDamaged, name)
	}
	data, err := io.ReadAll(io.LimitReader(a.tar, maxJSON))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDamaged, name, err)
	}
	return a.next()
}

// atTable is the table the current entry belongs to.
func (a *archiveReader) atTable() (string, bool) {
	if a.head == nil {
		return "", false
	}
	rest, ok := strings.CutPrefix(a.head.Name, tablePrefix)
	if !ok {
		return "", false
	}
	name, _, ok := strings.Cut(rest, "/")
	return name, ok
}

// atFile is the storage key of the current entry's file.
func (a *archiveReader) atFile() (string, bool) {
	if a.head == nil {
		return "", false
	}
	return strings.CutPrefix(a.head.Name, filePrefix)
}

// table reads one table's parts as one stream, leaving the reader at the
// entry after them.
func (a *archiveReader) table(name string) *partReader { return &partReader{a: a, name: name} }

type partReader struct {
	a    *archiveReader
	name string
	// err is what went wrong reading the archive. Postgres is given it as a
	// message, and answers with an error of its own.
	err error
}

func (p *partReader) Read(b []byte) (int, error) {
	n, err := p.read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		p.err = err
	}
	return n, err
}

func (p *partReader) read(b []byte) (int, error) {
	for {
		if name, ok := p.a.atTable(); !ok || name != p.name {
			return 0, io.EOF
		}
		n, err := p.a.tar.Read(b)
		if err != nil && !errors.Is(err, io.EOF) {
			return n, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		if err != nil {
			if err := p.a.next(); err != nil {
				return n, err
			}
		}
		if n > 0 {
			return n, nil
		}
	}
}

// finish reads the totals, and on to the file's very end: age authenticates
// the last piece, so a file cut short is noticed here.
func (a *archiveReader) finish() (Totals, error) {
	var t Totals
	if err := a.json(endName, &t); err != nil {
		return Totals{}, err
	}
	if a.head != nil {
		return Totals{}, fmt.Errorf("%w: entries after %s", ErrDamaged, endName)
	}
	if _, err := io.Copy(io.Discard, a.gz); err != nil {
		return Totals{}, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return t, nil
}

// Inspect reads a whole backup without a database: that it opens and is
// complete, and what it holds.
func Inspect(r io.Reader, ids []age.Identity) (*Manifest, Totals, error) {
	a, m, err := openArchive(r, ids)
	if err != nil {
		return nil, Totals{}, err
	}
	files := 0
	for a.head != nil && a.head.Name != endName {
		if _, ok := a.atFile(); ok {
			files++
		}
		err = a.next()
		if err != nil {
			return nil, Totals{}, err
		}
	}
	t, err := a.finish()
	if err != nil {
		return nil, Totals{}, err
	}
	if files != t.Files {
		return nil, Totals{}, fmt.Errorf("%w: %d files, not %d", ErrDamaged, files, t.Files)
	}
	return m, t, nil
}
