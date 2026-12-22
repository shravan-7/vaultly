package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Importing secrets (Slice 9.1, ADR-070). A file is parsed elsewhere
// (internal/importer) into rows; here each row is checked exactly as
// Create checks one secret, and the ones that pass are created together.
// Nothing about the file is kept: the preview and the import each get the
// rows again.

// MaxImportRows is the most rows one import takes.
const MaxImportRows = 1000

// ImportRow is one secret an importer read, with where it came from.
type ImportRow struct {
	// Row is the 1-based row, line or item number in the file.
	Row   int
	Input SecretInput
}

// ImportProblem is a row that can't be imported, and why.
type ImportProblem struct {
	Row    int
	Label  string
	Reason string
}

// ImportPlanned is a row that would be created: what it is, never its
// values.
type ImportPlanned struct {
	Row          int
	Label        string
	Type         SecretType
	Fields       []string // the type's fields that have a value
	CustomFields []string // custom field names
	Tags         []string
}

// ImportPlan is what an import would do.
type ImportPlan struct {
	Planned  []ImportPlanned
	Problems []ImportProblem
}

// ErrImportEmpty: nothing in the file can be imported.
var ErrImportEmpty = errors.New("nothing to import")

// CanImport reports whether the caller may import into the vault: checked
// before a file is parsed, so parsing costs nothing to someone who can't.
func (s *SecretService) CanImport(ctx context.Context, workspaceID, vaultID uuid.UUID) error {
	return openVault(ctx, s.vaults, workspaceID, vaultID, PermEditSecrets)
}

// PreviewImport checks rows without writing anything. problems are the
// rows the importer already refused; they're listed with the rest.
func (s *SecretService) PreviewImport(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, rows []ImportRow, problems []ImportProblem) (ImportPlan, error) {
	plan, _, err := s.planImport(ctx, workspaceID, vaultID, userID, rows, problems)
	return plan, err
}

// Import creates every row that passes, in one transaction, audited once.
// It's the preview's plan, made again from the same file: rows that fail
// are skipped, as the preview said they would be.
func (s *SecretService) Import(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, vaultName, format string, rows []ImportRow, problems []ImportProblem) (ImportPlan, error) {
	plan, records, err := s.planImport(ctx, workspaceID, vaultID, userID, rows, problems)
	if err != nil {
		return ImportPlan{}, err
	}
	if len(records) == 0 {
		return ImportPlan{}, ErrImportEmpty
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		for _, rec := range records {
			if _, createErr := s.store.Create(ctx, rec); createErr != nil {
				return createErr
			}
		}
		return s.audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditVaultImported,
			ResourceType: ResourceVault, ResourceID: &vaultID, ResourceLabel: vaultName,
			Metadata: map[string]any{metaFormat: format, "created": len(records), "skipped": len(plan.Problems)},
		})
	})
	if err != nil {
		return ImportPlan{}, err
	}
	return plan, nil
}

func (s *SecretService) planImport(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, rows []ImportRow, problems []ImportProblem) (ImportPlan, []*NewSecretRecord, error) {
	if err := openVault(ctx, s.vaults, workspaceID, vaultID, PermEditSecrets); err != nil {
		return ImportPlan{}, nil, err
	}
	if len(rows)+len(problems) > MaxImportRows {
		return ImportPlan{}, nil, invalidField("content", "can hold at most %d secrets; split the file", MaxImportRows)
	}
	plan := ImportPlan{Problems: slices.Clone(problems)}
	records := make([]*NewSecretRecord, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		rec, err := s.prepare(workspaceID, vaultID, userID, &row.Input)
		var verr *SecretValidationError
		switch {
		case errors.As(err, &verr):
			plan.Problems = append(plan.Problems, ImportProblem{Row: row.Row, Label: row.Input.Label, Reason: verr.Error()})
			continue
		case err != nil:
			return ImportPlan{}, nil, err
		}
		records = append(records, rec)
		plan.Planned = append(plan.Planned, planned(row.Row, rec, &row.Input))
	}
	slices.SortStableFunc(plan.Problems, func(a, b ImportProblem) int { return a.Row - b.Row })
	return plan, records, nil
}

// planned describes a row by its checked record and its input's names.
func planned(row int, rec *NewSecretRecord, in *SecretInput) ImportPlanned {
	p := ImportPlanned{Row: row, Label: rec.Label, Type: rec.Type, Tags: rec.Tags, Fields: []string{}, CustomFields: []string{}}
	for _, name := range secretSchemas[rec.Type].fields {
		if in.Fields[name] != "" {
			p.Fields = append(p.Fields, name)
		}
	}
	for i := range in.CustomFields {
		p.CustomFields = append(p.CustomFields, strings.TrimSpace(in.CustomFields[i].Name))
	}
	return p
}
