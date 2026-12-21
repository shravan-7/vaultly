package main

import (
	"context"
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

// makeAdmin runs `migrate make-admin -email ...` (Slice 9.3, ADR-071): as
// the database owner, make the account an instance admin and record it in
// the instance audit log. It's the way back when no admin is left (the
// last one deleted their account). It asks the operator to type the
// address back unless -yes.
//
// Environment: DATABASE_URL (the owner's).
func makeAdmin(args []string) error {
	fs := flag.NewFlagSet("make-admin", flag.ContinueOnError)
	email := fs.String("email", "", "the account's email address")
	yes := fs.Bool("yes", false, "don't ask for confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" {
		return errNoEmailFlag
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
	// The operator's entry in the instance audit log is an INSERT, the
	// owner's to make (ADR-064).
	if ownerErr := checkOwnerPool(ctx, pool); ownerErr != nil {
		return ownerErr
	}
	grant := &service.OperatorGrant{
		Users: postgres.NewUserStore(pool), Store: postgres.NewInstanceAdminStore(pool), Tx: postgres.NewTransactor(pool),
	}
	return operator.MakeAdmin(ctx, grant, *email, *yes, os.Stdin, os.Stdout)
}
