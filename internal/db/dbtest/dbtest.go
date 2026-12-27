// SPDX-License-Identifier: Elastic-2.0

// Package dbtest gives tests a real PostgreSQL. It comes from the first of
// these that is there:
//
//   - the server at SOLOBILL_TEST_DATABASE_URL, whose user needs CREATEDB,
//   - Compose, when the program named first in COMPOSE (default podman) is on
//     the PATH,
//   - a private server, started with initdb and pg_ctl from the PATH in a
//     temporary directory and removed afterwards.
//
// A package with many database tests calls Run from TestMain: it starts one
// PostgreSQL for the whole test binary, migrates a template database once and
// hands every test its own copy of it through NewMigrated. A test that needs
// an empty database, or a package without TestMain, uses New.
//
// A PostgreSQL that this package starts lives no longer than its test binary,
// so its durability is off: a commit does not wait for the disk. It also allows
// more connections than the default, for the parallel tests of a host with many
// cores. compose.yaml keeps the defaults, because `task dev` and `task up` use
// it too. A server from outside keeps its settings.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/db"
)

const (
	startTimeout = 90 * time.Second
	stopTimeout  = 60 * time.Second

	projectPrefix  = "solobill-test-"
	templatePrefix = "solobill_template_"

	// urlVariable names a server from outside.
	urlVariable = "SOLOBILL_TEST_DATABASE_URL"

	// maxConnections is the connection limit of a server this package starts. The
	// default of 100 is too low for the parallel tests of a host with many cores.
	maxConnections = "500"
)

// source says where the PostgreSQL of the tests comes from.
type source int

const (
	sourceOutside source = iota
	sourceCompose
	sourcePrivate
)

// instance is a PostgreSQL the tests can create databases on.
type instance struct {
	// admin is the URL of the database to connect to for creating others.
	admin *url.URL
	// template is the name of the template database, empty until
	// createTemplate made it.
	template string
	stopper  func(context.Context)
}

// shared is the PostgreSQL of Run. It is set before the tests start and read
// by them, never changed while they run.
var shared *instance

// Run starts one PostgreSQL for the tests of a package, migrates the template
// database and runs the tests. Use it as `os.Exit(dbtest.Run(m))` in TestMain.
func Run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	inst, err := start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: start postgres:", err)
		return 1
	}
	defer inst.stop(ctx)

	if err := inst.createTemplate(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: prepare the template database:", err)
		return 1
	}
	shared = inst
	return m.Run()
}

// Database is one database of a test with the three ways to connect to it.
type Database struct {
	// Admin is the superuser of the server.
	Admin string
	// Owner owns the schema and bypasses row-level security, as the one who runs `solobill migrate`.
	Owner string
	// App is the role solobill_app, as `solobill serve` uses it.
	App string
}

// ownerRole owns the schema of the test databases. Like the owner of an installation it is no
// superuser and has BYPASSRLS.
const ownerRole = "solobill_owner"

func (i *instance) database(name string) Database {
	as := func(role string) string {
		u, err := url.Parse(i.url(name))
		if err != nil {
			// The URL was just built from a parsed one.
			panic(err)
		}
		u.User = url.UserPassword(role, role)
		return u.String()
	}
	return Database{Admin: i.url(name), Owner: as(ownerRole), App: as("solobill_app")}
}

// roles creates the two roles on the server. Test binaries can share a server, so a role another
// one has just made is no error.
func (i *instance) roles(ctx context.Context) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	app, err := os.ReadFile(filepath.Join(root, "build", "postgres", "roles.sql")) //nolint:gosec // A file of the repository.
	if err != nil {
		return fmt.Errorf("read roles.sql: %w", err)
	}
	owner := "DO $$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '" + ownerRole + "') THEN " +
		"CREATE ROLE " + ownerRole + " LOGIN PASSWORD '" + ownerRole + "' NOSUPERUSER BYPASSRLS; END IF; END $$"
	conn, err := pgx.Connect(ctx, i.admin.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, stmt := range []string{string(app), owner} {
		for attempt := 0; ; attempt++ {
			_, err = conn.Exec(ctx, stmt)
			if err == nil {
				break
			}
			if attempt == 3 {
				return fmt.Errorf("create the roles: %w", err)
			}
		}
	}
	return nil
}

// NewEmpty returns an empty database of the owner of the schema. It needs Run in TestMain.
func NewEmpty(t *testing.T) Database {
	t.Helper()
	if shared == nil {
		t.Fatal("NewEmpty needs TestMain to call dbtest.Run")
	}
	return shared.database(shared.newName(t, ""))
}

// New returns the URL of an empty database. It uses the PostgreSQL of Run when
// there is one, and starts its own for this test otherwise.
func New(t *testing.T) string {
	t.Helper()
	if shared != nil {
		return shared.newDatabase(t, "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	inst, err := start(ctx)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	// Registered first, so it runs after the database is dropped.
	t.Cleanup(func() { inst.stop(t.Context()) })
	return inst.newDatabase(t, "")
}

// NewMigrated returns a database with every migration applied. It
// needs Run in TestMain.
func NewMigrated(t *testing.T) Database {
	t.Helper()
	if shared == nil {
		t.Fatal("NewMigrated needs TestMain to call dbtest.Run")
	}
	return shared.database(shared.newName(t, shared.template))
}

// chooseSource picks where PostgreSQL comes from and returns the Compose
// command. COMPOSE alone says nothing, because the Taskfile always sets it.
func chooseSource(getenv func(string) string, lookPath func(string) (string, error)) (source, []string) {
	compose := strings.Fields(getenv("COMPOSE"))
	if len(compose) == 0 {
		compose = []string{"podman", "compose"}
	}
	if getenv(urlVariable) != "" {
		return sourceOutside, compose
	}
	if _, err := lookPath(compose[0]); err == nil {
		return sourceCompose, compose
	}
	return sourcePrivate, compose
}

func start(ctx context.Context) (*instance, error) {
	from, compose := chooseSource(os.Getenv, exec.LookPath)
	switch from {
	case sourceOutside:
		return startOutside(os.Getenv(urlVariable))
	case sourceCompose:
		return startCompose(ctx, compose)
	case sourcePrivate:
		return startPrivate(ctx, compose[0])
	}
	return nil, fmt.Errorf("unknown source %d", from)
}

// startOutside uses a running server. Stopping it removes the template this
// test binary created, never the server.
func startOutside(raw string) (*instance, error) {
	// The errors of the parsers are dropped: they can hold the password.
	admin, err := url.Parse(raw)
	if err != nil || (admin.Scheme != "postgres" && admin.Scheme != "postgresql") {
		return nil, errors.New(urlVariable + " is not a postgres:// or postgresql:// URL")
	}
	if _, err := pgx.ParseConfig(raw); err != nil {
		return nil, errors.New(urlVariable + " is not a valid PostgreSQL URL")
	}
	inst := &instance{admin: admin}
	inst.stopper = inst.dropTemplate
	return inst, nil
}

// composeProject is a PostgreSQL started through Compose.
type composeProject struct {
	compose []string
	root    string
	project string
}

func startCompose(ctx context.Context, compose []string) (*instance, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	suffix, err := randomHex(4)
	if err != nil {
		return nil, fmt.Errorf("make project name: %w", err)
	}
	p := &composeProject{compose: compose, root: root, project: projectPrefix + suffix}
	removeStale(ctx, p)

	if out, err := p.run(ctx, "up", "--detach", "postgres"); err != nil {
		p.down(ctx)
		return nil, fmt.Errorf("start postgres with %q: %w\n%s", strings.Join(compose, " "), err, out)
	}
	// Compose picks a free port, so two test binaries cannot race for one.
	out, err := p.run(ctx, "port", "postgres", "5432")
	if err != nil {
		p.down(ctx)
		return nil, fmt.Errorf("read the port of postgres: %w\n%s", err, out)
	}
	port, err := parsePort(string(out))
	if err != nil {
		p.down(ctx)
		return nil, err
	}
	inst := &instance{
		admin: &url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword("solobill", "solobill"),
			Host:     "127.0.0.1:" + strconv.Itoa(port),
			Path:     "/solobill",
			RawQuery: "sslmode=disable",
		},
		stopper: p.down,
	}
	if err := waitReady(ctx, inst.admin.String()); err != nil {
		p.down(ctx)
		return nil, err
	}
	if err := inst.dropDurability(ctx); err != nil {
		inst.stop(ctx)
		return nil, err
	}
	return inst, nil
}

// dropDurability turns off what only protects the data against a crash, on a
// server that runs already. All three settings take effect on a reload. It is
// for the server of Compose only: one from outside keeps its settings.
func (i *instance) dropDurability(ctx context.Context) error {
	admin, err := pgx.Connect(ctx, i.admin.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	// ALTER SYSTEM refuses a transaction block, so each statement goes alone.
	for _, stmt := range []string{
		"ALTER SYSTEM SET fsync = off",
		"ALTER SYSTEM SET synchronous_commit = off",
		"ALTER SYSTEM SET full_page_writes = off",
		"SELECT pg_reload_conf()",
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return nil
}

func (p *composeProject) run(ctx context.Context, args ...string) ([]byte, error) {
	full := append([]string{}, p.compose[1:]...)
	full = append(full, "--project-name", p.project, "--file", filepath.Join(p.root, "compose.yaml"))
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, p.compose[0], full...) //nolint:gosec // The command is the developer's own COMPOSE setting.
	cmd.Dir = p.root
	// An empty POSTGRES_PORT publishes the port on a free host port.
	cmd.Env = append(os.Environ(), "POSTGRES_PORT=", "POSTGRES_MAX_CONNECTIONS="+maxConnections)
	return cmd.CombinedOutput()
}

func (p *composeProject) down(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if out, err := p.run(ctx, "down", "--volumes"); err != nil {
		fmt.Fprintf(os.Stderr, "dbtest: stop postgres: %v\n%s", err, out)
	}
}

func (i *instance) stop(ctx context.Context) {
	i.stopper(ctx)
}

// url returns the URL of another database on the same server.
func (i *instance) url(database string) string {
	u := *i.admin
	u.Path, u.RawPath = "/"+database, ""
	u.RawQuery = withoutDatabase(u.RawQuery)
	return u.String()
}

// withoutDatabase removes a database named in a query, which would win over the
// one in the path. The other parameters stay as they are written, because
// net/url and pgx do not read "+" the same way.
func withoutDatabase(query string) string {
	var kept []string
	for part := range strings.SplitSeq(query, "&") {
		name, _, _ := strings.Cut(part, "=")
		if name, err := url.QueryUnescape(name); err == nil && (name == "dbname" || name == "database") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "&")
}

func (i *instance) dropTemplate(ctx context.Context) {
	if i.template == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if err := i.drop(ctx, i.template); err != nil {
		fmt.Fprintf(os.Stderr, "dbtest: drop %s: %v\n", i.template, err)
	}
}

func (i *instance) drop(ctx context.Context, name string) error {
	conn, err := pgx.Connect(ctx, i.admin.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	return err
}

// createTemplate migrates a database that later tests copy. Its name is random,
// because test binaries share a server from outside.
func (i *instance) createTemplate(ctx context.Context) error {
	if err := i.roles(ctx); err != nil {
		return err
	}
	suffix, err := randomHex(6)
	if err != nil {
		return fmt.Errorf("make template name: %w", err)
	}
	name := templatePrefix + suffix

	admin, err := pgx.Connect(ctx, i.admin.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" OWNER "+ownerRole); err != nil {
		return fmt.Errorf("create template database: %w", err)
	}
	i.template = name
	logger := slog.New(slog.DiscardHandler)
	if err := db.Migrate(ctx, i.database(name).Owner, logger); err != nil {
		return fmt.Errorf("migrate template database: %w", err)
	}
	return nil
}

// newDatabase creates a database for one test, optionally as a copy of the
// template, and drops it when the test ends.
func (i *instance) newDatabase(t *testing.T, from string) string {
	t.Helper()
	return i.url(i.newName(t, from))
}

func (i *instance) newName(t *testing.T, from string) string {
	t.Helper()
	ctx := t.Context()
	suffix, err := randomHex(6)
	if err != nil {
		t.Fatalf("make database name: %v", err)
	}
	name := "t_" + suffix

	admin, err := pgx.Connect(ctx, i.admin.String())
	if err != nil {
		t.Fatalf("connect to postgres: %v", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	stmt := "CREATE DATABASE " + name
	if shared == i {
		stmt += " OWNER " + ownerRole
	}
	if from != "" {
		stmt += " TEMPLATE " + from
	}
	if _, err := admin.Exec(ctx, stmt); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
		defer cancel()
		if err := i.drop(cleanCtx, name); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})
	return name
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func waitReady(ctx context.Context, url string) error {
	var last error
	for ctx.Err() == nil {
		conn, err := pgx.Connect(ctx, url)
		if err == nil {
			err = conn.Ping(ctx)
			_ = conn.Close(ctx)
			if err == nil {
				return nil
			}
		}
		last = err
		select {
		case <-ctx.Done():
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("postgres did not become ready: %w", errors.Join(ctx.Err(), last))
}

// parsePort reads the host port from the answer of `compose port`, which is
// "127.0.0.1:49153" for one engine and "49153" for another.
func parsePort(out string) (int, error) {
	text := strings.TrimSpace(out)
	if i := strings.LastIndex(text, ":"); i >= 0 {
		text = text[i+1:]
	}
	port, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("cannot read a port from %q", strings.TrimSpace(out))
	}
	return port, nil
}

// staleAfter is how old a left-over test project must be before it is removed:
// younger ones may belong to a test binary that runs right now.
const staleAfter = 30 * time.Minute

var projectOfContainer = regexp.MustCompile(`^(` + projectPrefix + `[0-9a-f]{8})[_-]`)

// removeStale stops the test projects an interrupted run left behind. It is
// best effort: a failure is not a failure of the test.
func removeStale(ctx context.Context, self *composeProject) {
	engine := self.compose[0]
	out, err := exec.CommandContext(ctx, engine, "ps", "-a", "--filter", "name="+projectPrefix, "--format", "{{.Names}}").Output() //nolint:gosec // The engine is the developer's own COMPOSE setting.
	if err != nil {
		return
	}
	done := map[string]bool{}
	for name := range strings.SplitSeq(string(out), "\n") {
		m := projectOfContainer.FindStringSubmatch(strings.TrimSpace(name))
		if m == nil || done[m[1]] || m[1] == self.project {
			continue
		}
		created, err := exec.CommandContext(ctx, engine, "inspect", "--format", "{{.Created}}", strings.TrimSpace(name)).Output() //nolint:gosec // See above.
		if err != nil {
			continue
		}
		if at, ok := parseTime(strings.TrimSpace(string(created))); ok && time.Since(at) > staleAfter {
			done[m[1]] = true
			old := *self
			old.project = m[1]
			old.down(ctx)
		}
	}
}

func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	// "... -0700 MST m=+0.1" keeps a monotonic suffix in some engines.
	if i := strings.Index(s, " m="); i > 0 {
		return parseTime(s[:i])
	}
	return time.Time{}, false
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("go.mod not found above the test directory")
		}
		dir = parent
	}
}
