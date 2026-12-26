// Package store reads DORA records from a SQLite database.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ianflanagan1/dora-mcp/internal/dora"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// schema is the SQL that creates the database's tables.
//
//go:embed schema.sql
var schema string

// sentinelError is the type of the errors this package's callers test for.
// Its errors are constants, so no code can assign one, and match by their
// text, so each has a text of its own.
type sentinelError string

// Error returns the error's text.
func (e sentinelError) Error() string { return string(e) }

const (
	// ErrNotFound is returned by Open when there is no database at the path.
	ErrNotFound = sentinelError("database not found")

	// ErrExists is returned by Create when there is already a file at the
	// path.
	ErrExists = sentinelError("database already exists")
)

// Store reads DORA records from a SQLite database opened read-only.
type Store struct {
	db *sql.DB
}

// Open opens the database at path read-only. Nothing done through the Store
// can change the data.
func Open(ctx context.Context, path string) (*Store, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
	}
	db, err := sql.Open("sqlite", dsn(path, "mode=ro&_pragma=query_only(1)"))
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("opening %s: %w", path, err), db.Close())
	}
	return &Store{db: db}, nil
}

// Create creates a database at path holding exactly r. The path must not
// already exist. If r is inconsistent, such as a change of a deployment it
// does not contain, Create returns an error and leaves no file behind.
func Create(ctx context.Context, path string, r dora.Records) (err error) {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%w: %s", ErrExists, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", dsn(path, "_pragma=foreign_keys(1)"))
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, db.Close())
		if err != nil {
			err = errors.Join(err, removeIfThere(path))
		}
	}()
	return write(ctx, db, r)
}

// removeIfThere removes the file at path, which SQLite makes only once
// something is written.
func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func write(ctx context.Context, db *sql.DB, r dora.Records) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		// ErrTxDone means that the transaction was committed, or already
		// rolled back because ctx ended.
		if rollbackErr := tx.Rollback(); !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()

	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("creating schema: %w", err)
	}
	serviceIDs, err := writeServices(ctx, tx, r.Services)
	if err != nil {
		return err
	}
	if err := writeDeployments(ctx, tx, serviceIDs, r.Deployments); err != nil {
		return err
	}
	if err := writeChanges(ctx, tx, r.Changes); err != nil {
		return err
	}
	if err := writeIncidents(ctx, tx, serviceIDs, r.Incidents); err != nil {
		return err
	}
	return tx.Commit()
}

// writeServices writes the services and returns the id of each, by name.
func writeServices(ctx context.Context, tx *sql.Tx, services []dora.Service) (map[string]int64, error) {
	ids := map[string]int64{}
	for i, s := range services {
		id := int64(i + 1)
		ids[s.Name] = id
		if _, err := tx.ExecContext(ctx, `INSERT INTO services (id, name, team) VALUES (?, ?, ?)`, id, s.Name, s.Team); err != nil {
			return nil, fmt.Errorf("service %q: %w", s.Name, err)
		}
	}
	return ids, nil
}

func writeDeployments(ctx context.Context, tx *sql.Tx, serviceIDs map[string]int64, deployments []dora.Deployment) error {
	for _, d := range deployments {
		sid, ok := serviceIDs[d.Service]
		if !ok {
			return fmt.Errorf("deployment %d: unknown service %q", d.ID, d.Service)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO deployments (id, service_id, deployed_at, remediation) VALUES (?, ?, ?, ?)`,
			d.ID, sid, formatTime(d.DeployedAt), d.Remediation); err != nil {
			return fmt.Errorf("deployment %d: %w", d.ID, err)
		}
	}
	return nil
}

func writeChanges(ctx context.Context, tx *sql.Tx, changes []dora.Change) error {
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO changes (id, deployment_id, sha, committed_at) VALUES (?, ?, ?, ?)`,
			c.ID, c.DeploymentID, c.SHA, formatTime(c.CommittedAt)); err != nil {
			return fmt.Errorf("change %d: %w", c.ID, err)
		}
	}
	return nil
}

func writeIncidents(ctx context.Context, tx *sql.Tx, serviceIDs map[string]int64, incidents []dora.Incident) error {
	for _, i := range incidents {
		sid, ok := serviceIDs[i.Service]
		if !ok {
			return fmt.Errorf("incident %d: unknown service %q", i.ID, i.Service)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO incidents (id, service_id, caused_by_deployment_id, severity, title, started_at, resolved_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			i.ID, sid, i.CausedByDeploymentID, i.Severity, i.Title, formatTime(i.StartedAt), formatNullTime(i.ResolvedAt)); err != nil {
			return fmt.Errorf("incident %d: %w", i.ID, err)
		}
	}
	return nil
}

// formatNullTime formats the time, or returns nil, for NULL, when there is
// none.
func formatNullTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

func dsn(path string, query string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{
		Scheme:      "file",
		Opaque:      "",
		User:        nil,
		Host:        "",
		Path:        filepath.ToSlash(abs),
		RawPath:     "",
		OmitHost:    false,
		ForceQuery:  false,
		RawQuery:    query,
		Fragment:    "",
		RawFragment: "",
	}).String()
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Services returns every service, ordered by name.
func (s *Store) Services(ctx context.Context) ([]dora.Service, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, team FROM services ORDER BY name`)
	if err != nil {
		return nil, err
	}
	services, err := collect(rows, scanService)
	if err != nil {
		return nil, err
	}
	return services, nil
}

func scanService(r *sql.Rows) (dora.Service, error) {
	var name, team string
	if err := r.Scan(&name, &team); err != nil {
		return dora.Service{}, err
	}
	return dora.Service{Name: name, Team: team}, nil
}

// DataRange returns the times of the first and last deployments, or two zero
// times when there are none.
func (s *Store) DataRange(ctx context.Context) (time.Time, time.Time, error) {
	var firstAt, lastAt sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT MIN(deployed_at), MAX(deployed_at) FROM deployments`).Scan(&firstAt, &lastAt)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !firstAt.Valid {
		return time.Time{}, time.Time{}, nil
	}
	first, err := parseTime(firstAt.String)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	last, err := parseTime(lastAt.String)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return first, last, nil
}

// Filter selects records for a window, optionally for one service or one
// team. An empty Service or Team does not narrow the selection.
type Filter struct {
	Service string
	Team    string
	Window  dora.Window
}

func (f Filter) args() []any {
	return []any{formatTime(f.Window.From), formatTime(f.Window.To), f.Service, f.Service, f.Team, f.Team}
}

// Deployments returns the deployments made in the window, oldest first.
func (s *Store) Deployments(ctx context.Context, f Filter) ([]dora.Deployment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, s.name, d.deployed_at, d.remediation
		FROM deployments d JOIN services s ON s.id = d.service_id
		WHERE d.deployed_at >= ? AND d.deployed_at < ? AND (? = '' OR s.name = ?) AND (? = '' OR s.team = ?)
		ORDER BY d.deployed_at, d.id`, f.args()...)
	if err != nil {
		return nil, err
	}
	deployments, err := collect(rows, scanDeployment)
	if err != nil {
		return nil, err
	}
	return deployments, nil
}

// Deployment returns the deployment with the id, and whether there is one.
func (s *Store) Deployment(ctx context.Context, id int64) (dora.Deployment, bool, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, s.name, d.deployed_at, d.remediation
		FROM deployments d JOIN services s ON s.id = d.service_id
		WHERE d.id = ?`, id)
	if err != nil {
		return dora.Deployment{}, false, err
	}
	found, err := collect(rows, scanDeployment)
	if err != nil {
		return dora.Deployment{}, false, err
	}
	if len(found) == 0 {
		return dora.Deployment{}, false, nil
	}
	return found[0], true, nil
}

func scanDeployment(r *sql.Rows) (dora.Deployment, error) {
	var id int64
	var service, deployedAt string
	var remediation bool
	if err := r.Scan(&id, &service, &deployedAt, &remediation); err != nil {
		return dora.Deployment{}, err
	}
	at, err := parseTime(deployedAt)
	if err != nil {
		return dora.Deployment{}, err
	}
	return dora.Deployment{ID: id, Service: service, DeployedAt: at, Remediation: remediation}, nil
}

// Changes returns the changes shipped by deployments made in the window.
func (s *Store) Changes(ctx context.Context, f Filter) ([]dora.Change, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.deployment_id, c.sha, c.committed_at
		FROM changes c
		JOIN deployments d ON d.id = c.deployment_id
		JOIN services s ON s.id = d.service_id
		WHERE d.deployed_at >= ? AND d.deployed_at < ? AND (? = '' OR s.name = ?) AND (? = '' OR s.team = ?)
		ORDER BY c.committed_at, c.id`, f.args()...)
	if err != nil {
		return nil, err
	}
	changes, err := collect(rows, scanChange)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// ChangesShippedBy returns the changes the deployment shipped, oldest first.
func (s *Store) ChangesShippedBy(ctx context.Context, deploymentID int64) ([]dora.Change, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, deployment_id, sha, committed_at FROM changes
		WHERE deployment_id = ?
		ORDER BY committed_at, id`, deploymentID)
	if err != nil {
		return nil, err
	}
	changes, err := collect(rows, scanChange)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// FindChanges returns at most limit changes whose SHA starts with prefix,
// oldest first. The prefix is compared as it is, with no wildcards.
func (s *Store) FindChanges(ctx context.Context, prefix string, limit int) ([]dora.Change, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, deployment_id, sha, committed_at FROM changes
		WHERE substr(sha, 1, ?) = ?
		ORDER BY committed_at, id
		LIMIT ?`, len(prefix), prefix, limit)
	if err != nil {
		return nil, err
	}
	changes, err := collect(rows, scanChange)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func scanChange(r *sql.Rows) (dora.Change, error) {
	var id, deploymentID int64
	var sha, committedAt string
	if err := r.Scan(&id, &deploymentID, &sha, &committedAt); err != nil {
		return dora.Change{}, err
	}
	at, err := parseTime(committedAt)
	if err != nil {
		return dora.Change{}, err
	}
	return dora.Change{ID: id, DeploymentID: deploymentID, SHA: sha, CommittedAt: at}, nil
}

// Incidents returns the incidents that started in the window, oldest first.
func (s *Store) Incidents(ctx context.Context, f Filter) ([]dora.Incident, error) {
	incidents, err := s.incidents(ctx, `i.started_at >= ? AND i.started_at < ?
		AND (? = '' OR s.name = ?) AND (? = '' OR s.team = ?)`, f.args()...)
	if err != nil {
		return nil, err
	}
	return incidents, nil
}

// IncidentsCausedByDeployments returns the incidents caused by deployments
// made in the window, whenever the incidents started.
func (s *Store) IncidentsCausedByDeployments(ctx context.Context, f Filter) ([]dora.Incident, error) {
	incidents, err := s.incidents(ctx, `i.caused_by_deployment_id IN (
			SELECT id FROM deployments WHERE deployed_at >= ? AND deployed_at < ?)
		AND (? = '' OR s.name = ?) AND (? = '' OR s.team = ?)`, f.args()...)
	if err != nil {
		return nil, err
	}
	return incidents, nil
}

// IncidentsCausedBy returns the incidents the deployment caused, oldest first.
func (s *Store) IncidentsCausedBy(ctx context.Context, deploymentID int64) ([]dora.Incident, error) {
	incidents, err := s.incidents(ctx, `i.caused_by_deployment_id = ?`, deploymentID)
	if err != nil {
		return nil, err
	}
	return incidents, nil
}

// incidents selects the incidents that meet condition, which takes args as
// its parameters. The condition is always a constant from this file.
func (s *Store) incidents(ctx context.Context, condition string, args ...any) ([]dora.Incident, error) {
	//nolint:gosec // condition is a constant, not input
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, s.name, i.caused_by_deployment_id, i.severity, i.title, i.started_at, i.resolved_at
		FROM incidents i JOIN services s ON s.id = i.service_id
		WHERE `+condition+`
		ORDER BY i.started_at, i.id`, args...)
	if err != nil {
		return nil, err
	}
	incidents, err := collect(rows, scanIncident)
	if err != nil {
		return nil, err
	}
	return incidents, nil
}

func scanIncident(r *sql.Rows) (dora.Incident, error) {
	var id int64
	var service, severity, title, startedAt string
	var causedBy sql.NullInt64
	var resolvedAt sql.NullString
	if err := r.Scan(&id, &service, &causedBy, &severity, &title, &startedAt, &resolvedAt); err != nil {
		return dora.Incident{}, err
	}
	started, err := parseTime(startedAt)
	if err != nil {
		return dora.Incident{}, err
	}
	resolved, err := parseNullTime(resolvedAt)
	if err != nil {
		return dora.Incident{}, err
	}
	return dora.Incident{
		ID:                   id,
		Service:              service,
		CausedByDeploymentID: nullInt64(causedBy),
		Severity:             severity,
		Title:                title,
		StartedAt:            started,
		ResolvedAt:           resolved,
	}, nil
}

// nullInt64 returns a pointer to the value, or nil when it is NULL.
func nullInt64(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

// parseNullTime parses the time, or returns nil when it is NULL.
func parseNullTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTime(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// collect returns what scan reads from each of rows, and closes rows.
func collect[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	items, err := scanAll(rows, scan)
	if err := errors.Join(err, rows.Close()); err != nil {
		return nil, err
	}
	return items, nil
}

func scanAll[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	items := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}
