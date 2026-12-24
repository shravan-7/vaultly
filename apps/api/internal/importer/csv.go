package importer

import (
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/shravan-7/vaultly/internal/service"
)

// csvTable is a CSV's header and rows, with each row's line number.
type csvTable struct {
	headers []string
	rows    [][]string
	lines   []int
}

func readCSV(content string) (csvTable, error) {
	r := csv.NewReader(strings.NewReader(content))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var t csvTable
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var perr *csv.ParseError
		if errors.As(err, &perr) {
			return csvTable{}, fail("the CSV can't be read at line %d", perr.StartLine)
		}
		if err != nil {
			return csvTable{}, fail("the CSV can't be read")
		}
		if len(rec) > MaxColumns {
			return csvTable{}, fail("the CSV has more than %d columns", MaxColumns)
		}
		if len(t.rows) > service.MaxImportRows {
			return csvTable{}, tooMany()
		}
		line, _ := r.FieldPos(0)
		if t.headers == nil {
			for i := range rec {
				rec[i] = strings.TrimSpace(rec[i])
			}
			t.headers = rec
			continue
		}
		if slices.IndexFunc(rec, func(v string) bool { return strings.TrimSpace(v) != "" }) < 0 {
			continue // a blank line
		}
		t.rows = append(t.rows, rec)
		t.lines = append(t.lines, line)
	}
	if len(t.headers) == 0 {
		return csvTable{}, fail("the CSV has no header row")
	}
	return t, nil
}

// cell is a row's value in the column at i, or "".
func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return row[i]
}

// column finds a header, ignoring case and spaces at either end.
func (t *csvTable) column(names ...string) int {
	for _, n := range names {
		if i := slices.IndexFunc(t.headers, func(h string) bool { return strings.EqualFold(h, n) }); i >= 0 {
			return i
		}
	}
	return -1
}

// 1Password's CSV export (1Password 8: Title, Url, Username, Password,
// OTPAuth, Favorite, Archived, Tags, Notes). A row with a username or
// password is a password; one with only notes is a secure note. Other
// columns with a value become custom fields.
func parseOnePassword(content string) (Result, error) {
	t, err := readCSV(content)
	if err != nil {
		return Result{}, err
	}
	title := t.column("title", "name")
	if title < 0 {
		return Result{}, fail("this isn't a 1Password CSV: it has no Title column")
	}
	url := t.column("url", "website", "login url", "urls")
	user := t.column("username", "login username")
	pass := t.column("password", "login password")
	notes := t.column("notes", "notesplain")
	otp := t.column("otpauth", "one-time password", "otp")
	tagCol := t.column("tags")
	ignored := []int{title, url, user, pass, notes, otp, tagCol, t.column("favorite"), t.column("archived"), t.column("type")}
	res := Result{Headers: t.headers}
	for n, row := range t.rows {
		in := service.SecretInput{Label: oneLine(cell(row, title), 128), Tags: tags(cell(row, tagCol))}
		if cell(row, user) == "" && cell(row, pass) == "" {
			in.Type = service.SecretTypeSecureNote
			in.Fields = service.SecretFields{fieldContent: cell(row, notes)}
		} else {
			in.Type = service.SecretTypePassword
			in.Fields = service.SecretFields{
				"username": cell(row, user), "password": cell(row, pass), "url": cell(row, url), "notes": cell(row, notes),
			}
		}
		custom := newCustomFields(in.Type)
		if in.Type == service.SecretTypeSecureNote {
			custom.add("URL", cell(row, url), false)
		}
		oneTimeKey(&in, custom, "One-time password", cell(row, otp))
		for i, h := range t.headers {
			if !slices.Contains(ignored, i) {
				custom.add(h, cell(row, i), false)
			}
		}
		in.CustomFields = custom.list
		res.Rows = append(res.Rows, service.ImportRow{Row: t.lines[n], Input: in})
	}
	return res, nil
}

// parseMappedCSV reads any CSV through a mapping. Without one it returns
// only the headers, for the client to map.
func parseMappedCSV(content string, m *Mapping) (Result, error) {
	t, err := readCSV(content)
	if err != nil {
		return Result{}, err
	}
	res := Result{Headers: t.headers}
	if m == nil {
		return res, nil
	}
	c, err := t.resolve(m)
	if err != nil {
		return Result{}, err
	}
	for n, row := range t.rows {
		in := service.SecretInput{
			Type: m.Type, Label: oneLine(cell(row, c.label), 128),
			Description: cell(row, c.description), Tags: tags(cell(row, c.tags)), Fields: service.SecretFields{},
		}
		for field, i := range c.fields {
			in.Fields[field] = cell(row, i)
		}
		if m.Rest {
			custom := newCustomFields(m.Type)
			for i, h := range t.headers {
				if !slices.Contains(c.used, i) {
					custom.add(h, cell(row, i), false)
				}
			}
			in.CustomFields = custom.list
		}
		res.Rows = append(res.Rows, service.ImportRow{Row: t.lines[n], Input: in})
	}
	return res, nil
}

// mappedColumns is a mapping as column indexes; -1 is none.
type mappedColumns struct {
	label, description, tags int
	fields                   map[string]int
	used                     []int
}

// resolve checks a mapping against the file's columns.
func (t *csvTable) resolve(m *Mapping) (mappedColumns, error) {
	fields := service.SecretTypeFields(m.Type)
	if fields == nil {
		return mappedColumns{}, fail("mapping: pick a secret type")
	}
	col := func(name, what string) (int, error) {
		if name == "" {
			return -1, nil
		}
		if i := t.column(name); i >= 0 {
			return i, nil
		}
		return -1, fail("mapping: %s column %q isn't in the file", what, name)
	}
	c := mappedColumns{fields: map[string]int{}}
	var err error
	if c.label, err = col(m.Label, "the label"); err != nil {
		return mappedColumns{}, err
	}
	if c.label < 0 {
		return mappedColumns{}, fail("mapping: pick the column that holds the label")
	}
	if c.description, err = col(m.Description, "the description"); err != nil {
		return mappedColumns{}, err
	}
	if c.tags, err = col(m.Tags, "the tags"); err != nil {
		return mappedColumns{}, err
	}
	c.used = []int{c.label, c.description, c.tags}
	for field, name := range m.Fields {
		if !slices.Contains(fields, field) {
			return mappedColumns{}, fail("mapping: %s has no field %q", m.Type, field)
		}
		i, colErr := col(name, field)
		if colErr != nil {
			return mappedColumns{}, colErr
		}
		if i >= 0 {
			c.fields[field] = i
			c.used = append(c.used, i)
		}
	}
	return c, nil
}
