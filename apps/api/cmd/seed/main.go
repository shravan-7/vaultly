// Command seed fills a local database with a demo workspace (Slice 7.6), for
// contributors and screenshots:
//
//	make seed            (from the repository root)
//
// It creates four accounts, one per role (owner, admin, member, viewer),
// all with the password demoPassword and a verified email; the owner and
// the admin use email codes as their second factor, delivered to Mailpit by
// the worker. Their workspace "Acme Demo" holds three vaults with a secret
// of every type (one expiring this week), grants for the member and the
// viewer, an active share link and the member's pending access request.
//
// It goes through the services, so secrets are sealed under the instance's
// master key and every step is in the audit log, as if done in the app. It
// reads the API's configuration (apps/api/.env). It refuses to run with
// APP_ENV=production, does nothing if the demo is already there, and says
// to recreate the database if an earlier run stopped partway.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/ratelimit"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/shareunlock"
)

// demoPassword signs every demo account in. It's printed, and only ever
// used on a development database.
const demoPassword = "VaultlyDemo123!"

const demoDomain = "demo.vaultly.test"

// The demo vaults, by name, and the secret field the types share.
const (
	vaultProduction  = "Production"
	vaultStaging     = "Staging"
	vaultDevelopment = "Development"
	fieldUsername    = "username"
)

var (
	errProduction = errors.New("refusing to seed with APP_ENV=production")
	errIncomplete = errors.New("an earlier seed stopped partway (its audit entries can't be deleted): " +
		"recreate your local database, run make migrate-up, then make seed")
)

// alreadySeeded reports whether a complete demo is there. Its last step is
// the member's access request, so the owner without that request means an
// earlier run failed partway; the audit log is append-only, so that can't
// be cleaned up from here.
func alreadySeeded(ctx context.Context, db *database.Pool) (bool, error) {
	_, err := sqlc.New(db).GetUserByEmail(ctx, demoEmail("owner"))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for the demo owner: %w", err)
	}
	var complete bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM access_requests r JOIN users u ON u.id = r.requester_id
		WHERE u.email = $1)`, demoEmail("member")).Scan(&complete); err != nil {
		return false, fmt.Errorf("check the demo: %w", err)
	}
	if !complete {
		return false, errIncomplete
	}
	fmt.Printf("The demo workspace is already there: sign in as %s (password %s).\n", demoEmail("owner"), demoPassword)
	return true, nil
}

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load() //nolint:contextcheck // bounded by itself; the API and worker load it the same way
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if cfg.IsProduction() {
		return errProduction
	}
	db, err := database.NewPool(ctx, cfg.DatabaseURL, 4, 1, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer db.Close()
	rdb, err := database.NewRedis(ctx, cfg.RedisURL, cfg.RedisMaxRetries, cfg.RedisPoolSize)
	if err != nil {
		return fmt.Errorf("connect to redis: %w", err)
	}
	defer closeOrWarn("redis", rdb)
	redisOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	queue := asynq.NewClient(redisOpt)
	defer closeOrWarn("the job queue", queue)

	done, err := alreadySeeded(ctx, db)
	if err != nil || done {
		return err
	}

	s, err := newSeeder(db, rdb, queue, cfg)
	if err != nil {
		return err
	}
	if err := s.seed(ctx); err != nil {
		return err
	}
	s.report()
	return nil
}

func closeOrWarn(what string, c interface{ Close() error }) {
	if err := c.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "seed: close %s: %v\n", what, err)
	}
}

func demoEmail(role string) string { return role + "@" + demoDomain }

// seeder holds the services the demo is made through, and what it made.
type seeder struct {
	db        *database.Pool
	hasher    *password.Hasher
	workspace *service.WorkspaceService
	vaults    *service.VaultService
	secrets   *service.SecretService
	access    *service.VaultAccessService
	requests  *service.AccessRequestService
	shares    *service.ShareService

	users       map[service.WorkspaceRole]uuid.UUID
	workspaceID uuid.UUID
	vaultIDs    map[string]uuid.UUID
	secretIDs   map[string]uuid.UUID // by label
	shareURL    string
}

func newSeeder(db *database.Pool, rdb *database.Redis, queue mail.Enqueuer, cfg *config.Config) (*seeder, error) {
	cipher, err := cfg.MasterKeyRing()
	if err != nil {
		return nil, fmt.Errorf("load the master key: %w", err)
	}
	log := zap.NewNop()
	tx := postgres.NewTransactor(db)
	audit := postgres.NewAuditStore(db)
	vaultStore := postgres.NewVaultStore(db)
	secretStore := postgres.NewSecretStore(db)
	members := postgres.NewMembershipStore(db)
	links := postgres.NewShareLinkStore(db)
	outbox := mail.NewOutbox(queue, cipher, cfg.AppWebURL)
	workspaces := service.NewWorkspaceService(postgres.NewWorkspaceStore(db), members, audit, tx)
	access := service.NewVaultAccessService(&service.VaultAccessDeps{
		Vaults: vaultStore, Members: members, Grants: postgres.NewVaultGrantStore(db), Links: links, Audit: audit, Tx: tx,
	})
	notifications := service.NewNotificationService(postgres.NewNotificationStore(db), log)
	defaults := password.DefaultParams()
	return &seeder{
		db: db,
		hasher: password.NewHasher(password.Params{
			Memory: cfg.Argon2MemoryKiB, Iterations: cfg.Argon2Iterations, Parallelism: cfg.Argon2Parallelism,
			SaltLength: defaults.SaltLength, KeyLength: defaults.KeyLength,
		}),
		workspace: workspaces,
		vaults:    service.NewVaultService(vaultStore, audit, tx, notifications),
		secrets:   service.NewSecretService(secretStore, vaultStore, cipher, tx, audit),
		access:    access,
		requests: service.NewAccessRequestService(&service.AccessRequestDeps{
			Requests: postgres.NewAccessRequestStore(db), Access: access, Workspaces: workspaces,
			Mailer: outbox, Audit: audit, Tx: tx, Log: log, Notifications: notifications,
		}),
		shares: service.NewShareService(&service.ShareDeps{
			Links: links, Secrets: secretStore, Vaults: vaultStore, Cipher: cipher,
			Unlocks: shareunlock.NewRedisStore(rdb.Client), Throttle: ratelimit.NewRedisLoginThrottle(rdb.Client),
			Audit: audit, Tx: tx, Mailer: outbox, Log: log,
		}),
		users:     map[service.WorkspaceRole]uuid.UUID{},
		vaultIDs:  map[string]uuid.UUID{},
		secretIDs: map[string]uuid.UUID{},
		shareURL:  cfg.AppWebURL,
	}, nil
}

func (s *seeder) seed(ctx context.Context) error {
	steps := []struct {
		what string
		run  func(context.Context) error
	}{
		{"create the accounts", s.createUsers},
		{"create the workspace", s.createWorkspace},
		{"create the vaults", s.createVaults},
		{"create the secrets", s.createSecrets},
		{"grant vault access", s.grantAccess},
		{"create a share link", s.createShareLink},
		{"ask for access", s.requestAccess},
	}
	for _, step := range steps {
		if err := step.run(ctx); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return nil
}

var demoPeople = []struct {
	role service.WorkspaceRole
	name string
}{
	{service.RoleOwner, "Olivia Owner"},
	{service.RoleAdmin, "Adam Admin"},
	{service.RoleMember, "Maya Member"},
	{service.RoleViewer, "Victor Viewer"},
}

// createUsers adds the accounts directly: verified, and the owner and the
// admin with email codes on, as owners and admins need a second factor.
func (s *seeder) createUsers(ctx context.Context) error {
	hash, err := s.hasher.Hash(demoPassword)
	if err != nil {
		return err
	}
	q := sqlc.New(s.db)
	for i := range demoPeople {
		p := &demoPeople[i]
		u, err := q.CreateUser(ctx, sqlc.CreateUserParams{
			Email: demoEmail(string(p.role)), PasswordHash: pgtype.Text{String: hash, Valid: true}, FullName: p.name,
		})
		if err != nil {
			return err
		}
		if _, err := q.VerifyUserEmail(ctx, u.ID); err != nil {
			return err
		}
		if p.role == service.RoleOwner || p.role == service.RoleAdmin {
			if err := q.SetEmailOTPEnabled(ctx, sqlc.SetEmailOTPEnabledParams{ID: u.ID, Enabled: true}); err != nil {
				return err
			}
		}
		s.users[p.role] = uuid.UUID(u.ID.Bytes)
	}
	return nil
}

// as returns ctx acting as role in the demo workspace, as the workspace
// middleware would after checking the membership.
func (s *seeder) as(ctx context.Context, role service.WorkspaceRole) context.Context {
	return service.WithActor(ctx, service.Actor{UserID: s.users[role], WorkspaceID: s.workspaceID, Role: role})
}

func (s *seeder) createWorkspace(ctx context.Context) error {
	owner := s.users[service.RoleOwner]
	ws, err := s.workspace.Create(ctx, owner, "Acme Demo", "")
	if err != nil {
		return err
	}
	s.workspaceID = ws.ID
	q := sqlc.New(s.db)
	for _, role := range []service.WorkspaceRole{service.RoleAdmin, service.RoleMember, service.RoleViewer} {
		if _, err := q.AddWorkspaceMembership(ctx, sqlc.AddWorkspaceMembershipParams{
			UserID: pgUUID(s.users[role]), Role: sqlc.WorkspaceRole(role),
			InvitedBy: pgUUID(owner), WorkspaceID: pgUUID(ws.ID),
		}); err != nil {
			return err
		}
	}
	return nil
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

var demoVaults = []service.VaultInput{
	{Name: vaultProduction, Description: "Live systems. Ask before you touch.", Color: "#e0a3a3"},
	{Name: vaultStaging, Description: "Mirrors production with test data.", Color: "#a3c4e0"},
	{Name: vaultDevelopment, Description: "Local and shared dev services.", Color: "#a8d5b5"},
}

func (s *seeder) createVaults(ctx context.Context) error {
	ctx = s.as(ctx, service.RoleOwner)
	for i := range demoVaults {
		v, err := s.vaults.Create(ctx, s.workspaceID, s.users[service.RoleOwner], demoVaults[i])
		if err != nil {
			return err
		}
		s.vaultIDs[demoVaults[i].Name] = v.ID
	}
	return nil
}

// demoSecrets: every type at least once. The values are made up.
func demoSecrets(now time.Time) map[string][]service.SecretInput {
	soon := now.Add(5 * 24 * time.Hour)
	return map[string][]service.SecretInput{
		vaultProduction: {
			{
				Type: service.SecretTypeDBCredential, Label: "Orders database", EnvironmentTag: service.EnvProduction,
				Tags: []string{"postgres", "orders"}, Fields: service.SecretFields{
					"host": "orders-db.internal", "port": "5432", "database": "orders", fieldUsername: "orders_app",
					"password": "demo-not-a-real-password-1", "sslMode": "require",
				},
			},
			{
				Type: service.SecretTypeAPIKey, Label: "Payments API key", EnvironmentTag: service.EnvProduction,
				Tags: []string{"payments"}, ExpiresAt: &soon, Description: "Rotate before it expires.",
				Fields: service.SecretFields{"service": "Payments", "key": "pk_demo_0000000000000000"},
			},
		},
		vaultStaging: {
			{
				Type: service.SecretTypeEnvFile, Label: "Web app .env", EnvironmentTag: service.EnvStaging,
				Tags: []string{"web"}, Fields: service.SecretFields{
					"environment": "staging", "content": "API_URL=https://staging.example.test\nFEATURE_FLAGS=beta\n",
				},
			},
			{
				Type: service.SecretTypeAPIKey, Label: "Email provider key", EnvironmentTag: service.EnvStaging,
				Tags: []string{"email"}, Fields: service.SecretFields{"service": "Email", "key": "re_demo_staging_000000"},
			},
		},
		vaultDevelopment: {
			{
				Type: service.SecretTypePassword, Label: "Shared admin login", EnvironmentTag: service.EnvDevelopment,
				Fields: service.SecretFields{
					fieldUsername: "admin", "password": "demo-not-a-real-password-2", "url": "https://admin.dev.example.test",
				},
			},
			{
				Type: service.SecretTypeSSHKey, Label: "Build server deploy key", EnvironmentTag: service.EnvDevelopment,
				Tags: []string{"ci"}, Fields: service.SecretFields{
					"privateKey": "-----BEGIN OPENSSH PRIVATE KEY-----\n(demo, not a real key)\n-----END OPENSSH PRIVATE KEY-----",
					"host":       "build.dev.example.test", fieldUsername: "deploy",
				},
			},
		},
	}
}

func (s *seeder) createSecrets(ctx context.Context) error {
	ctx = s.as(ctx, service.RoleOwner)
	for vault, list := range demoSecrets(time.Now()) {
		for i := range list {
			secret, err := s.secrets.Create(ctx, s.workspaceID, s.vaultIDs[vault], s.users[service.RoleOwner], &list[i])
			if err != nil {
				return fmt.Errorf("%s: %w", list[i].Label, err)
			}
			s.secretIDs[list[i].Label] = secret.ID
		}
	}
	return nil
}

// grantAccess: the member works in Staging and Development, the viewer
// reads Staging. Neither can open Production.
func (s *seeder) grantAccess(ctx context.Context) error {
	ctx = s.as(ctx, service.RoleOwner)
	grants := []struct {
		role  service.WorkspaceRole
		vault string
	}{
		{service.RoleMember, vaultStaging}, {service.RoleMember, vaultDevelopment}, {service.RoleViewer, vaultStaging},
	}
	for i := range grants {
		g := &grants[i]
		if _, err := s.access.Grant(ctx, s.workspaceID, s.vaultIDs[g.vault], s.users[g.role], nil); err != nil {
			return err
		}
	}
	return nil
}

// createShareLink: the member shares the staging email key for a week.
func (s *seeder) createShareLink(ctx context.Context) error {
	ctx = s.as(ctx, service.RoleMember)
	member := s.users[service.RoleMember]
	ref := service.SecretRef{WorkspaceID: s.workspaceID, VaultID: s.vaultIDs[vaultStaging], SecretID: s.secretIDs["Email provider key"]}
	link, err := s.shares.Create(ctx, ref, member, service.ShareInput{TTL: "7d"})
	if err != nil {
		return err
	}
	s.shareURL = s.shareURL + "/share/" + link.Token
	return nil
}

// requestAccess: the member asks for Production, waiting on the owner and
// the admin.
func (s *seeder) requestAccess(ctx context.Context) error {
	_, err := s.requests.Create(s.as(ctx, service.RoleMember), s.workspaceID, s.vaultIDs[vaultProduction],
		"Debugging a failed order export.")
	return err
}

func (s *seeder) report() {
	fmt.Println("Seeded the demo workspace \"Acme Demo\". Sign in with any of these, password " + demoPassword + ":")
	for i := range demoPeople {
		p := &demoPeople[i]
		note := ""
		if p.role == service.RoleOwner || p.role == service.RoleAdmin {
			note = "  (sign-in code by email: run the worker, read it in Mailpit at http://localhost:8025)"
		}
		fmt.Printf("  %-7s %s%s\n", p.role, demoEmail(string(p.role)), note)
	}
	fmt.Println("The member's share link: " + s.shareURL)
}
