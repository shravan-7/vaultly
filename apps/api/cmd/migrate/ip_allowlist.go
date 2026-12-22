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

var errNoWorkspaceFlag = errors.New("give the workspace's address with -workspace")

// clearIPAllowlist runs `migrate clear-ip-allowlist -workspace ...` (Slice
// 12.3, ADR-083): the way back for an owner whose own address changed. It's
// recorded in the workspace's audit log. It asks the operator to type the
// address back unless -yes.
//
// Environment: DATABASE_URL (the owner's).
func clearIPAllowlist(args []string) error {
	fs := flag.NewFlagSet("clear-ip-allowlist", flag.ContinueOnError)
	slug := fs.String("workspace", "", "the workspace's address, as its settings show it")
	yes := fs.Bool("yes", false, "don't ask for confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *slug == "" {
		return errNoWorkspaceFlag
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errNoDatabaseURL
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := database.NewPool(ctx, databaseURL, 2, 1, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()
	workspaces := service.NewWorkspaceService(postgres.NewWorkspaceStore(pool), postgres.NewMembershipStore(pool),
		postgres.NewAuditStore(pool), postgres.NewTransactor(pool))
	return operator.ClearIPAllowlist(ctx, workspaces, *slug, *yes, os.Stdin, os.Stdout)
}
