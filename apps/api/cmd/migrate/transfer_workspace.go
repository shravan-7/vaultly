package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

var errNoToFlag = errors.New("give the new owner's email with -to")

// transferWorkspace runs `migrate transfer-workspace -workspace ... -to ...`
// (ADR-100): hands a workspace whose owner is gone to one of its members. It's
// recorded in the workspace's audit log. It asks the operator to type the
// address back unless -yes.
//
// Environment: DATABASE_URL (the owner's).
func transferWorkspace(args []string) error {
	fs := flag.NewFlagSet("transfer-workspace", flag.ContinueOnError)
	slug := fs.String("workspace", "", "the workspace's address, as its settings show it")
	to := fs.String("to", "", "the email of the member who will own it")
	yes := fs.Bool("yes", false, "don't ask for confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *slug == "" {
		return errNoWorkspaceFlag
	}
	if *to == "" {
		return errNoToFlag
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errNoDatabaseURL
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := database.NewPool(ctx, databaseURL, 2, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()
	return operator.TransferWorkspace(ctx, newTakeover(pool), *slug, *to, *yes, os.Stdin, os.Stdout)
}

// newTakeover wires the takeover over the owner's pool.
func newTakeover(pool *database.Pool) *service.TakeoverService {
	audit, tx, members := postgres.NewAuditStore(pool), postgres.NewTransactor(pool), postgres.NewMembershipStore(pool)
	return service.NewTakeoverService(service.NewMemberService(&service.MemberDeps{
		Workspaces: service.NewWorkspaceService(postgres.NewWorkspaceStore(pool), members, audit, tx),
		Members:    members, Links: postgres.NewShareLinkStore(pool), Invites: postgres.NewInviteStore(pool),
		Grants: postgres.NewVaultGrantStore(pool), Audit: audit, Tx: tx,
		Notifications: service.NewNotificationService(postgres.NewNotificationStore(pool), nil),
	}), postgres.NewUserStore(pool))
}
