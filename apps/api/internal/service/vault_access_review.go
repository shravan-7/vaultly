package service

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Access review (Slice 3.4): who can open what, across the workspace. The
// overview reads grants, not requests: a grant made directly and one made
// by approving a request look the same, with the request linked.

// GrantExportMaxRows caps a CSV export of the grants.
const GrantExportMaxRows = 10000

// grantExportPage is how many grants an export reads at a time.
const grantExportPage = 500

// GrantFilter narrows the overview. Nil fields don't filter.
type GrantFilter struct {
	VaultID *uuid.UUID
	UserID  *uuid.UUID
	// ExpiringBefore keeps only time-limited grants ending by then.
	ExpiringBefore *time.Time
	// ByPerson orders by person, then vault, not the other way around.
	ByPerson bool
}

// GrantOverview is one live grant as the overview shows it.
type GrantOverview struct {
	VaultGrantView
	VaultName string
}

// GrantPage is one page of the overview, with everyone who opens every
// vault by role, so the picture is complete.
type GrantPage struct {
	FullAccess []Member
	Grants     []GrantOverview
	Total      int
}

// MyAccess is what the caller can open: every vault (an owner or admin),
// or their live grants.
type MyAccess struct {
	FullAccess bool
	Grants     []GrantOverview
}

// Overview returns a page of the workspace's live grants (owners and
// admins).
func (s *VaultAccessService) Overview(ctx context.Context, workspaceID uuid.UUID, f *GrantFilter, limit, offset int) (GrantPage, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaultAccess); err != nil {
		return GrantPage{}, err
	}
	full, err := s.d.Grants.ListFullAccess(ctx, workspaceID)
	if err != nil {
		return GrantPage{}, err
	}
	grants, total, err := s.d.Grants.ListWorkspace(ctx, workspaceID, f, limit, offset)
	if err != nil {
		return GrantPage{}, err
	}
	return GrantPage{FullAccess: full, Grants: grants, Total: total}, nil
}

// Mine returns the caller's own access. Anyone in the workspace may ask;
// nobody sees anyone else's.
func (s *VaultAccessService) Mine(ctx context.Context, workspaceID uuid.UUID) (MyAccess, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return MyAccess{}, err
	}
	if opensEveryVault(a.Role) {
		return MyAccess{FullAccess: true, Grants: []GrantOverview{}}, nil
	}
	grants, _, err := s.d.Grants.ListWorkspace(ctx, workspaceID, &GrantFilter{UserID: &a.UserID}, GrantExportMaxRows, 0)
	if err != nil {
		return MyAccess{}, err
	}
	return MyAccess{Grants: grants}, nil
}

// ExportGrants hands the filtered grants to write, a page at a time, up to
// GrantExportMaxRows, and records vault.access_exported. The first page is
// read, and the export recorded, before write is first called, so a
// failure up to then leaves nothing half-written.
func (s *VaultAccessService) ExportGrants(ctx context.Context, workspaceID uuid.UUID, f *GrantFilter, write func([]GrantOverview) error) error {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return err
	}
	page, total, err := s.d.Grants.ListWorkspace(ctx, workspaceID, f, grantExportPage, 0)
	if err != nil {
		return err
	}
	meta := map[string]any{"rows": min(total, GrantExportMaxRows)}
	if f.VaultID != nil {
		meta[metaVaultID] = f.VaultID.String()
	}
	if f.UserID != nil {
		meta[metaUserID] = f.UserID.String()
	}
	if f.ExpiringBefore != nil {
		meta["expiringBefore"] = f.ExpiringBefore.UTC().Format(time.RFC3339)
	}
	if recErr := s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(a.UserID), Action: AuditVaultAccessExported,
		ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID), Metadata: meta,
	}); recErr != nil {
		return recErr
	}
	for offset := 0; ; {
		if writeErr := write(page); writeErr != nil {
			return writeErr
		}
		offset += len(page)
		if len(page) < grantExportPage || offset >= GrantExportMaxRows {
			return nil
		}
		if page, _, err = s.d.Grants.ListWorkspace(ctx, workspaceID, f, min(grantExportPage, GrantExportMaxRows-offset), offset); err != nil {
			return err
		}
	}
}
