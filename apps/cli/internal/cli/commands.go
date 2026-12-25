package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/shravan-7/vaultly/apps/cli/internal/client"
	"github.com/shravan-7/vaultly/apps/cli/internal/dotenv"
	"github.com/shravan-7/vaultly/apps/cli/internal/store"
)

// login signs a person in through the browser: the device flow (ADR-066).
func (a *App) login(ctx context.Context, args []string) error {
	var o options
	var noBrowser bool
	fs := a.flags("login", "[--server URL] [--no-browser]", &o)
	fs.BoolVar(&noBrowser, "no-browser", false, "print the link instead of opening it")
	if rest, err := parse(fs, args); err != nil || len(rest) > 0 {
		fs.Usage()
		return errUsage
	}
	if a.Getenv("VAULTLY_TOKEN") != "" {
		return errors.New("VAULTLY_TOKEN is set: a service account token needs no login (unset it to sign in as yourself)")
	}
	cfg, err := a.Store.Config()
	if err != nil {
		return err
	}
	server, err := a.loginServer(&o, cfg)
	if err != nil {
		return err
	}
	previous, err := a.Store.Session()
	if err != nil {
		return err
	}
	sess, err := a.deviceLogin(ctx, server, !noBrowser)
	if err != nil {
		return err
	}
	a.endReplaced(ctx, previous)
	where, err := a.Store.SaveSession(&store.Session{
		Server: server, Email: sess.User.Email, RefreshToken: sess.RefreshToken, AccessToken: sess.AccessToken,
	})
	if err != nil {
		return fmt.Errorf("signed in, but the session couldn't be saved: %w", err)
	}
	// Another server's default workspace means nothing on this one.
	if cfg.Server != server {
		cfg.Workspace = ""
	}
	cfg.Server = server
	if err := a.Store.SaveConfig(cfg); err != nil {
		return err
	}
	if o.json {
		return a.printJSON(identity{Server: server, Email: sess.User.Email, Stored: where})
	}
	fmt.Fprintf(a.Stdout, "Signed in to %s as %s.\nThe session is in %s; vaultly logout ends it.\n", server, clean(sess.User.Email, false), where)
	return nil
}

// loginServer is the server to sign in to, with a warning if the way
// there isn't encrypted.
func (a *App) loginServer(o *options, cfg store.Config) (string, error) {
	server := firstNonEmpty(o.server, a.Getenv("VAULTLY_SERVER"), cfg.Server)
	if server == "" {
		return "", errors.New("which server? pass --server https://vault.example.com")
	}
	if insecure(server) {
		fmt.Fprintf(a.Stderr, "vaultly: warning: %s isn't https; your session and secrets would cross the network unencrypted\n", server)
	}
	return server, nil
}

// endReplaced ends, on its server, a session a new login replaces, so it
// isn't left valid and forgotten.
func (a *App) endReplaced(ctx context.Context, previous *store.Session) {
	if previous == nil {
		return
	}
	if err := a.endOnServer(ctx, previous); err != nil {
		fmt.Fprintf(a.Stderr, "vaultly: warning: the previous session on %s wasn't ended (%s); "+
			"sign it out under Settings → Active sessions\n", previous.Server, clean(err.Error(), false))
	}
}

// insecure reports a plain-http server that isn't this machine.
func insecure(server string) bool {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

// deviceLogin shows the code, opens the page and waits for the person.
func (a *App) deviceLogin(ctx context.Context, server string, browser bool) (client.Session, error) {
	c, err := a.newClient(server)
	if err != nil {
		return client.Session{}, err
	}
	start, err := c.StartDeviceLogin(ctx)
	if err != nil {
		return client.Session{}, err
	}
	fmt.Fprintf(a.Stderr, "Open %s and enter this code:\n\n    %s\n\n", clean(start.VerificationURI, false), clean(start.UserCode, false))
	if browser && a.OpenBrowser != nil && a.OpenBrowser(start.VerificationURI) == nil {
		fmt.Fprintln(a.Stderr, "(Opened it in your browser.)")
	}
	fmt.Fprintln(a.Stderr, "Waiting for approval…")
	return a.awaitApproval(ctx, c, start)
}

// awaitApproval polls until the person decides or the codes expire.
func (a *App) awaitApproval(ctx context.Context, c *client.Client, start client.DeviceStart) (client.Session, error) {
	interval := time.Duration(max(start.Interval, 1)) * time.Second
	deadline := a.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for {
		if err := a.Sleep(ctx, interval); err != nil {
			return client.Session{}, err
		}
		sess, err := c.PollDeviceLogin(ctx, start.DeviceCode)
		switch {
		case err == nil:
			return sess, nil
		case client.IsCode(err, "authorization_pending"):
		case client.IsCode(err, "slow_down"):
			interval += 5 * time.Second
		case client.IsCode(err, "access_denied"):
			return client.Session{}, errors.New("the sign-in was denied in the browser")
		case client.IsCode(err, "expired_token"):
			return client.Session{}, errors.New("the code expired before it was approved: run vaultly login again")
		default:
			return client.Session{}, err
		}
		if a.Now().After(deadline) {
			return client.Session{}, errors.New("the code expired before it was approved: run vaultly login again")
		}
	}
}

// logout ends the person's session on the server and forgets it here.
// VAULTLY_TOKEN plays no part: it's the stored sign-in that's ended.
func (a *App) logout(ctx context.Context, args []string) error {
	var o options
	fs := a.flags("logout", "", &o)
	if rest, err := parse(fs, args); err != nil || len(rest) > 0 {
		fs.Usage()
		return errUsage
	}
	sess, err := a.Store.Session()
	if err != nil {
		return err
	}
	if sess == nil {
		fmt.Fprintln(a.Stdout, "Not signed in.")
		return nil
	}
	server := sess.Server
	if err := a.endOnServer(ctx, sess); err != nil {
		fmt.Fprintf(a.Stderr, "vaultly: warning: the server didn't end the session (%s); "+
			"sign it out under Settings → Active sessions\n", clean(err.Error(), false))
	}
	if err := a.Store.DeleteSession(); err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "Signed out of %s.\n", server)
	return nil
}

// endOnServer revokes the stored session on its server. A session that
// had already ended is no error.
func (a *App) endOnServer(ctx context.Context, sess *store.Session) error {
	c, err := a.newClient(sess.Server)
	if err != nil {
		return err
	}
	c.Bearer = a.personBearer(c, sess)
	err = c.Logout(ctx)
	if err != nil && errors.Is(err, errSessionEnded) {
		return nil
	}
	return err
}

// identity is login's and whoami's --json output.
type identity struct {
	Server              string `json:"server"`
	Email               string `json:"email,omitempty"`
	Name                string `json:"name,omitempty"`
	ServiceAccountToken bool   `json:"serviceAccountToken,omitempty"`
	Stored              string `json:"stored,omitempty"`
}

// whoami says who the CLI acts as.
func (a *App) whoami(ctx context.Context, args []string) error {
	var o options
	fs := a.flags("whoami", "", &o)
	if rest, err := parse(fs, args); err != nil || len(rest) > 0 {
		fs.Usage()
		return errUsage
	}
	s, err := a.authed(ctx, &o, false)
	if err != nil {
		return err
	}
	if s.token {
		if o.json {
			return a.printJSON(identity{Server: s.server, ServiceAccountToken: true})
		}
		fmt.Fprintf(a.Stdout, "A service account token (VAULTLY_TOKEN) on %s.\n", s.server)
		return nil
	}
	me, err := s.Me(ctx)
	if err != nil {
		return err
	}
	if o.json {
		return a.printJSON(identity{Server: s.server, Email: me.Email, Name: me.FullName})
	}
	fmt.Fprintf(a.Stdout, "%s on %s.\n", clean(me.Email, false), s.server)
	return nil
}

// workspaces lists the person's workspaces, or with "use NAME" makes one
// the default.
func (a *App) workspaces(ctx context.Context, args []string) error {
	var o options
	fs := a.flags("workspaces", "[use NAME]", &o)
	rest, err := parse(fs, args)
	if err != nil || (len(rest) != 0 && (len(rest) != 2 || rest[0] != "use")) {
		fs.Usage()
		return errUsage
	}
	s, err := a.authed(ctx, &o, false)
	if err != nil {
		return err
	}
	if s.token {
		return errors.New("a service account token belongs to one workspace; there's none to choose")
	}
	all, err := s.Workspaces(ctx)
	if err != nil {
		return err
	}
	cfg, err := a.Store.Config()
	if err != nil {
		return err
	}
	if len(rest) == 2 {
		return a.useWorkspace(all, &cfg, rest[1])
	}
	if o.json {
		return a.printJSON(all)
	}
	return a.printWorkspaces(all, cfg.Workspace)
}

func (a *App) printWorkspaces(all []client.Workspace, current string) error {
	tw := tabwriter.NewWriter(a.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tROLE\tDEFAULT")
	for i := range all {
		mark := ""
		if all[i].ID == current {
			mark = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", clean(all[i].Name, false), clean(all[i].Role, false), mark)
	}
	return tw.Flush()
}

// useWorkspace makes the named workspace the default.
func (a *App) useWorkspace(all []client.Workspace, cfg *store.Config, name string) error {
	w, err := matchWorkspace(all, name)
	if err != nil {
		return err
	}
	cfg.Workspace = w.ID
	if err := a.Store.SaveConfig(*cfg); err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "Using %s.\n", clean(w.Name, false))
	return nil
}

// list lists the vaults, or a vault's secrets (metadata only).
func (a *App) list(ctx context.Context, args []string) error {
	var o options
	fs := a.flags("list", "[VAULT]", &o)
	rest, err := parse(fs, args)
	if err != nil || len(rest) > 1 {
		fs.Usage()
		return errUsage
	}
	s, err := a.authed(ctx, &o, true)
	if err != nil {
		return err
	}
	vaults, err := s.Vaults(ctx)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return a.printVaults(vaults, o.json)
	}
	v, err := matchVault(vaults, rest[0])
	if err != nil {
		return err
	}
	secrets, err := s.Secrets(ctx, v.ID)
	if err != nil {
		return err
	}
	if o.json {
		return a.printJSON(secrets)
	}
	tw := tabwriter.NewWriter(a.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SECRET\tTYPE\tENVIRONMENT\tUPDATED")
	for i := range secrets {
		sec := &secrets[i]
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", clean(sec.Label, false), clean(sec.Type, false), clean(sec.EnvironmentTag, false), clean(sec.UpdatedAt, false))
	}
	return tw.Flush()
}

func (a *App) printVaults(vaults []client.Vault, asJSON bool) error {
	if asJSON {
		return a.printJSON(vaults)
	}
	tw := tabwriter.NewWriter(a.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "VAULT\tSECRETS\tACCESS")
	for i := range vaults {
		v := &vaults[i]
		count := "-"
		if v.SecretCount != nil {
			count = fmt.Sprint(*v.SecretCount)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", clean(v.Name, false), count, clean(v.Access, false))
	}
	return tw.Flush()
}

// get prints a secret's values, or one field's.
func (a *App) get(ctx context.Context, args []string) error {
	var o options
	fs := a.flags("get", "VAULT/SECRET [FIELD]", &o)
	rest, err := parse(fs, args)
	if err != nil || len(rest) < 1 || len(rest) > 2 {
		fs.Usage()
		return errUsage
	}
	vaultName, secretName, ok := splitSecret(rest[0])
	if !ok {
		fs.Usage()
		return errUsage
	}
	field := ""
	if len(rest) == 2 {
		field = rest[1]
	}
	s, err := a.authed(ctx, &o, true)
	if err != nil {
		return err
	}
	v, sec, err := a.findSecret(ctx, s, vaultName, secretName)
	if err != nil {
		return err
	}
	revealed, err := s.Reveal(ctx, v.ID, sec.ID, field)
	if err != nil {
		return err
	}
	return a.printSecret(&v, &revealed, field, o.json)
}

// revealedJSON is get's --json output for a whole secret.
type revealedJSON struct {
	Vault        string               `json:"vault"`
	Secret       string               `json:"secret"`
	Type         string               `json:"type"`
	Fields       map[string]string    `json:"fields"`
	CustomFields []client.CustomField `json:"customFields"`
}

// printSecret prints a revealed secret's fields, or the one asked for
// (bare, so it pipes).
func (a *App) printSecret(v *client.Vault, sec *client.Secret, field string, asJSON bool) error {
	switch {
	case field != "" && asJSON:
		return a.printJSON(map[string]string{"field": field, "value": sec.Fields[field]})
	case field != "":
		// Bare and exact: one value asked for by name, usually for a pipe.
		fmt.Fprintln(a.Stdout, sec.Fields[field])
		return nil
	case asJSON:
		custom := sec.CustomFields
		if custom == nil {
			custom = []client.CustomField{}
		}
		return a.printJSON(revealedJSON{Vault: v.Name, Secret: sec.Label, Type: sec.Type, Fields: sec.Fields, CustomFields: custom})
	}
	names := make([]string, 0, len(sec.Fields))
	for k := range sec.Fields {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(a.Stdout, "%s: %s\n", clean(k, false), clean(sec.Fields[k], true))
	}
	// Then the custom fields, in their order.
	for i := range sec.CustomFields {
		c := &sec.CustomFields[i]
		fmt.Fprintf(a.Stdout, "%s: %s\n", clean(c.Name, false), clean(c.Value, true))
	}
	return nil
}

// env prints a vault's secrets as .env lines.
func (a *App) env(ctx context.Context, args []string) error {
	var o options
	var allowUnsafe bool
	fs := a.flags("env", "VAULT [--allow-unsafe-env]", &o)
	fs.BoolVar(&allowUnsafe, "allow-unsafe-env", false, "allow variables that make programs run other code (PATH, LD_PRELOAD, …)")
	rest, err := parse(fs, args)
	if err != nil || len(rest) != 1 {
		fs.Usage()
		return errUsage
	}
	s, err := a.authed(ctx, &o, true)
	if err != nil {
		return err
	}
	vars, err := a.vaultVars(ctx, s, []string{rest[0]}, allowUnsafe)
	if err != nil {
		return err
	}
	if o.json {
		return a.printJSON(vars)
	}
	fmt.Fprint(a.Stdout, dotenv.Format(vars))
	return nil
}

// run runs a command with the vaults' secrets added to its environment.
// They are passed to it directly, never written to disk.
func (a *App) run(ctx context.Context, args []string) error {
	var o options
	var vaults multiFlag
	var allowUnsafe bool
	fs := a.flags("run", "--vault VAULT [--vault VAULT...] [--allow-unsafe-env] -- COMMAND [ARGS...]", &o)
	fs.Var(&vaults, "vault", "a vault whose secrets to add (repeatable)")
	fs.BoolVar(&allowUnsafe, "allow-unsafe-env", false, "allow variables that make programs run other code (PATH, LD_PRELOAD, …)")
	rest, err := parse(fs, args)
	if err != nil || len(vaults) == 0 || len(rest) < 2 || rest[0] != "--" {
		fs.Usage()
		return errUsage
	}
	argv := rest[1:]
	s, err := a.authed(ctx, &o, true)
	if err != nil {
		return err
	}
	vars, err := a.vaultVars(ctx, s, vaults, allowUnsafe)
	if err != nil {
		return err
	}
	env := mergeEnv(os.Environ(), vars)
	code, err := a.Exec(argv, env)
	if err != nil {
		return err
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

// mergeEnv adds vars to base, replacing variables of the same name; the
// token stays out of the command's environment.
func mergeEnv(base []string, vars map[string]string) []string {
	out := make([]string, 0, len(base)+len(vars))
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if _, replaced := vars[name]; replaced || name == "VAULTLY_TOKEN" {
			continue
		}
		out = append(out, kv)
	}
	names := make([]string, 0, len(vars))
	for k := range vars {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		out = append(out, k+"="+vars[k])
	}
	return out
}

// vaultVars reveals every live secret in the vaults and maps them to
// variables; a later vault can't silently override an earlier one, and
// without allowUnsafe no vault may set a variable that makes a program
// run other code (dotenv.Unsafe).
func (a *App) vaultVars(ctx context.Context, s *session, names []string, allowUnsafe bool) (map[string]string, error) {
	vaults, err := s.Vaults(ctx)
	if err != nil {
		return nil, err
	}
	var all []dotenv.Secret
	for _, name := range names {
		v, err := matchVault(vaults, name)
		if err != nil {
			return nil, err
		}
		list, err := s.Secrets(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		for i := range list {
			revealed, err := s.Reveal(ctx, v.ID, list[i].ID, "")
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", v.Name, list[i].Label, err)
			}
			ds := dotenv.Secret{Label: revealed.Label, Type: revealed.Type, Fields: revealed.Fields}
			for j := range revealed.CustomFields {
				c := &revealed.CustomFields[j]
				ds.Custom = append(ds.Custom, dotenv.Field{Name: c.Name, Value: c.Value})
			}
			all = append(all, ds)
		}
	}
	vars, skipped, checkErr := checkedVars(all, allowUnsafe)
	for _, s := range skipped {
		fmt.Fprintf(a.Stderr, "vaultly: skipping custom field %s: it gives no usable variable name\n", clean(s, false))
	}
	return vars, checkErr
}

// checkedVars maps secrets to variables, refusing unsafe names unless
// allowed.
func checkedVars(all []dotenv.Secret, allowUnsafe bool) (vars map[string]string, skipped []string, err error) {
	vars, skipped, err = dotenv.Vars(all)
	if err != nil {
		return nil, nil, err
	}
	if unsafe := dotenv.Unsafe(vars); len(unsafe) > 0 && !allowUnsafe {
		return nil, nil, fmt.Errorf("refusing to set %s from a vault: such variables make programs load or run other code. "+
			"If you trust everyone who can edit these vaults, pass --allow-unsafe-env", clean(strings.Join(unsafe, ", "), false))
	}
	return vars, skipped, nil
}

// errNoSecret: the vault, which findSecret still returns, has no such secret.
var errNoSecret = errors.New("no secret")

func (a *App) findSecret(ctx context.Context, s *session, vaultName, secretName string) (client.Vault, client.Secret, error) {
	vaults, err := s.Vaults(ctx)
	if err != nil {
		return client.Vault{}, client.Secret{}, err
	}
	v, err := matchVault(vaults, vaultName)
	if err != nil {
		return client.Vault{}, client.Secret{}, err
	}
	secrets, err := s.Secrets(ctx, v.ID)
	if err != nil {
		return client.Vault{}, client.Secret{}, err
	}
	var found []client.Secret
	for i := range secrets {
		if secrets[i].ID == secretName || strings.EqualFold(secrets[i].Label, secretName) {
			found = append(found, secrets[i])
		}
	}
	switch len(found) {
	case 0:
		return v, client.Secret{}, fmt.Errorf("%w %q in %s: vaultly list %q shows them", errNoSecret, secretName, v.Name, v.Name)
	case 1:
		return v, found[0], nil
	default:
		return client.Vault{}, client.Secret{}, fmt.Errorf("%d secrets in %s are called %q: use its id", len(found), v.Name, secretName)
	}
}

func matchVault(all []client.Vault, choice string) (client.Vault, error) {
	var found []client.Vault
	for i := range all {
		if all[i].ID == choice || strings.EqualFold(all[i].Name, choice) {
			found = append(found, all[i])
		}
	}
	switch len(found) {
	case 0:
		return client.Vault{}, fmt.Errorf("no vault %q: vaultly list shows the ones you can see", choice)
	case 1:
		return found[0], nil
	default:
		return client.Vault{}, fmt.Errorf("%d vaults are called %q: use its id", len(found), choice)
	}
}

// multiFlag collects a repeated flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }
