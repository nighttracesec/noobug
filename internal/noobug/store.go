package noobug

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("execution not found")

type Store struct {
	db   *sql.DB
	path string
}

// SecureExportFile applies private permissions to a newly created export file.
// It does not alter the parent directory or any pre-existing destination.
func SecureExportFile(path string) error { return secureExportFile(path) }

func DefaultStorePath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("NOOBUG_DB")); override != "" {
		return filepath.Abs(override)
	}
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			var err error
			base, err = os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(base, "AppData", "Local")
		}
		base = filepath.Join(base, "NOOBUG")
	} else {
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
		base = filepath.Join(base, "noobug")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	if err := securePrivateDirectory(base); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(base, 0700); err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "evidence.sqlite3"), nil
}

func OpenStore(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultStorePath()
		if err != nil {
			return nil, err
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(abs); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing database path that is a symbolic link")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := ensureSQLitePath(abs); err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" && !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := (&url.URL{Scheme: "file", Path: uriPath}).String()
	uri += "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, path: abs}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := secureDatabaseFiles(abs); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Path() string { return s.path }

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > SchemaVersion {
		return fmt.Errorf("database schema %d is newer than this NOOBUG build (%d)", version, SchemaVersion)
	}
	if version == 0 {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		statements := []string{
			`CREATE TABLE IF NOT EXISTS runs (
				id TEXT PRIMARY KEY,
				schema_version INTEGER NOT NULL,
				status TEXT NOT NULL CHECK(status IN ('running','success','failure','spawn_failed','interrupted','abandoned','unknown')),
				created_at TEXT NOT NULL, started_at TEXT NOT NULL, ended_at TEXT,
				duration_ms INTEGER, platform TEXT NOT NULL, architecture TEXT NOT NULL,
				executable TEXT NOT NULL, argument_count INTEGER NOT NULL,
				pid INTEGER, process_started_id TEXT, system_boot_id TEXT,
				controller_pid INTEGER, controller_started_id TEXT, controller_boot_id TEXT,
				exit_code INTEGER,
				workspace_identity TEXT NOT NULL, repository_commit TEXT, repository_dirty INTEGER,
				process_coverage TEXT NOT NULL, result_certainty TEXT NOT NULL,
				controller_missing INTEGER NOT NULL DEFAULT 0, recovery_note TEXT, error_code TEXT
			)`,
			`CREATE INDEX IF NOT EXISTS runs_started_at_idx ON runs(started_at DESC)`,
			`CREATE INDEX IF NOT EXISTS runs_status_idx ON runs(status)`,
			`CREATE INDEX IF NOT EXISTS runs_workspace_idx ON runs(workspace_identity, started_at DESC)`,
			`CREATE TABLE IF NOT EXISTS process_observations (
				run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
				pid INTEGER NOT NULL, parent_pid INTEGER NOT NULL, started_id TEXT NOT NULL,
				name TEXT NOT NULL, observed_at TEXT NOT NULL, certainty TEXT NOT NULL,
				PRIMARY KEY(run_id,pid,started_id)
			)`,
			`CREATE TABLE IF NOT EXISTS run_relations (
				from_id TEXT NOT NULL,
				to_id TEXT NOT NULL,
				type TEXT NOT NULL, certainty TEXT NOT NULL, observed_at TEXT NOT NULL,
				PRIMARY KEY(from_id,to_id,type), CHECK(from_id <> to_id)
			)`,
			`CREATE TABLE IF NOT EXISTS store_meta (key TEXT PRIMARY KEY, value BLOB NOT NULL)`,
			`PRAGMA user_version=1`,
		}
		for _, q := range statements {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	return nil
}

// WorkspaceIdentity is a local HMAC so exported evidence does not expose a
// reversible plain hash of a likely home-directory path. The random key stays
// in the local database and is deliberately omitted from exports.
func (s *Store) WorkspaceIdentity(path string) (string, error) {
	key, err := s.workspaceKey()
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(filepath.Clean(path)))
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Store) workspaceKey() ([]byte, error) {
	candidate := make([]byte, 32)
	if _, err := rand.Read(candidate); err != nil {
		return nil, err
	}
	// A single INSERT avoids a read-then-write transaction upgrade race when
	// several NOOBUG processes initialize the same store at once.
	stmt, err := s.db.Prepare(`INSERT OR IGNORE INTO store_meta(key,value) VALUES('workspace_hmac_key_v1',?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	if _, err := stmt.Exec(candidate); err != nil {
		return nil, err
	}
	var stored []byte
	if err := s.db.QueryRow(`SELECT value FROM store_meta WHERE key='workspace_hmac_key_v1'`).Scan(&stored); err != nil {
		return nil, err
	}
	if len(stored) != 32 {
		return nil, fmt.Errorf("invalid local workspace HMAC key")
	}
	return stored, nil
}

func (s *Store) BeginRun(r Run) error {
	if err := validateRun(r, true); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO runs(
		id,schema_version,status,created_at,started_at,platform,architecture,executable,argument_count,
		workspace_identity,repository_commit,repository_dirty,process_coverage,result_certainty,
		controller_pid,controller_started_id,controller_boot_id)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	var dirty any
	if r.RepositoryDirty != nil {
		dirty = boolInt(*r.RepositoryDirty)
	}
	var controllerPID any
	if r.ControllerPID != nil {
		controllerPID = *r.ControllerPID
	}
	if _, err := stmt.Exec(r.ID, r.SchemaVersion, r.Status, formatTime(r.CreatedAt), formatTime(r.StartedAt), r.Platform, r.Architecture, r.Executable, r.ArgumentCount, r.WorkspaceIdentity, r.RepositoryCommit, dirty, r.ProcessCoverage, r.ResultCertainty, controllerPID, r.ControllerStartedID, r.ControllerBootID); err != nil {
		return err
	}
	var previous string
	err = tx.QueryRow(`SELECT id FROM runs WHERE workspace_identity=? AND id<>? ORDER BY started_at DESC LIMIT 1`, r.WorkspaceIdentity, r.ID).Scan(&previous)
	if err == nil {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO run_relations(from_id,to_id,type,certainty,observed_at) VALUES(?,?,?,?,?)`, previous, r.ID, "previous_in_workspace", "inferred", formatTime(r.StartedAt)); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetProcessIdentity(id string, p ProcessIdentity, started time.Time) error {
	stmt, err := s.db.Prepare(`UPDATE runs SET pid=?,process_started_id=?,system_boot_id=?,started_at=? WHERE id=? AND status='running'`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	res, err := stmt.Exec(p.PID, p.StartedID, p.BootID, formatTime(started), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) FinishRun(id, status, errorCode string, started, ended time.Time, exitCode *int, observations []ProcessObservation, coverage string) error {
	if !validStatus(status) || status == "running" {
		return fmt.Errorf("invalid final status %q", status)
	}
	ms := ended.Sub(started).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	certainty := "observed"
	if status == "unknown" || status == "abandoned" {
		certainty = "unknown"
	}
	stmt, err := tx.Prepare(`UPDATE runs SET status=?,ended_at=?,duration_ms=?,exit_code=?,error_code=?,process_coverage=?,result_certainty=?,controller_missing=0,recovery_note=NULL WHERE id=? AND status='running'`)
	if err != nil {
		return err
	}
	var ec any
	if exitCode != nil {
		ec = *exitCode
	}
	res, err := stmt.Exec(status, formatTime(ended), ms, ec, errorCode, coverage, certainty, id)
	stmt.Close()
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotFound
	}
	obsStmt, err := tx.Prepare(`INSERT OR IGNORE INTO process_observations(run_id,pid,parent_pid,started_id,name,observed_at,certainty) VALUES(?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer obsStmt.Close()
	for _, p := range observations {
		if _, err := obsStmt.Exec(id, p.PID, p.ParentPID, p.StartedID, p.Name, formatTime(p.ObservedAt), p.Certainty); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetRun(id string) (Run, []Relation, error) {
	var r Run
	var created, started string
	var ended sql.NullString
	var duration, pid, exit, controllerPID sql.NullInt64
	var boot, procStart, controllerStart, controllerBoot, commit sql.NullString
	var dirty sql.NullInt64
	var controller int
	err := s.db.QueryRow(`SELECT id,schema_version,status,created_at,started_at,ended_at,duration_ms,platform,architecture,executable,argument_count,pid,process_started_id,system_boot_id,controller_pid,controller_started_id,controller_boot_id,exit_code,workspace_identity,repository_commit,repository_dirty,process_coverage,result_certainty,controller_missing,COALESCE(recovery_note,''),COALESCE(error_code,'') FROM runs WHERE id=?`, id).Scan(&r.ID, &r.SchemaVersion, &r.Status, &created, &started, &ended, &duration, &r.Platform, &r.Architecture, &r.Executable, &r.ArgumentCount, &pid, &procStart, &boot, &controllerPID, &controllerStart, &controllerBoot, &exit, &r.WorkspaceIdentity, &commit, &dirty, &r.ProcessCoverage, &r.ResultCertainty, &controller, &r.RecoveryNote, &r.ErrorCode)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, nil, ErrNotFound
	}
	if err != nil {
		return Run{}, nil, err
	}
	r.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	r.StartedAt, _ = time.Parse(time.RFC3339Nano, started)
	if ended.Valid {
		t, _ := time.Parse(time.RFC3339Nano, ended.String)
		r.EndedAt = &t
	}
	if duration.Valid {
		v := duration.Int64
		r.DurationMS = &v
	}
	if pid.Valid {
		v := int(pid.Int64)
		r.PID = &v
	}
	if exit.Valid {
		v := int(exit.Int64)
		r.ExitCode = &v
	}
	if procStart.Valid {
		r.ProcessStartedID = procStart.String
	}
	if boot.Valid {
		r.SystemBootID = boot.String
	}
	if controllerPID.Valid {
		v := int(controllerPID.Int64)
		r.ControllerPID = &v
	}
	if controllerStart.Valid {
		r.ControllerStartedID = controllerStart.String
	}
	if controllerBoot.Valid {
		r.ControllerBootID = controllerBoot.String
	}
	if commit.Valid {
		r.RepositoryCommit = commit.String
	}
	if dirty.Valid {
		v := dirty.Int64 != 0
		r.RepositoryDirty = &v
	}
	r.ControllerMissing = controller != 0
	rows, err := s.db.Query(`SELECT pid,parent_pid,started_id,name,observed_at,certainty FROM process_observations WHERE run_id=? ORDER BY observed_at,pid`, id)
	if err != nil {
		return Run{}, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProcessObservation
		var at string
		if err := rows.Scan(&p.PID, &p.ParentPID, &p.StartedID, &p.Name, &at, &p.Certainty); err != nil {
			return Run{}, nil, err
		}
		p.ObservedAt, _ = time.Parse(time.RFC3339Nano, at)
		r.ProcessObservations = append(r.ProcessObservations, p)
	}
	if err := rows.Err(); err != nil {
		return Run{}, nil, err
	}
	relations, err := s.Relations(id)
	return r, relations, err
}

func (s *Store) Relations(id string) ([]Relation, error) {
	rows, err := s.db.Query(`SELECT from_id,to_id,type,certainty,observed_at FROM run_relations WHERE from_id=? OR to_id=? ORDER BY observed_at`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Relation
	for rows.Next() {
		var x Relation
		var at string
		if err := rows.Scan(&x.From, &x.To, &x.Type, &x.Certainty, &at); err != nil {
			return nil, err
		}
		x.ObservedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) ListRuns(status string, limit int) ([]Run, error) {
	return s.ListRunsSince(status, limit, time.Time{})
}

func (s *Store) ListRunsSince(status string, limit int, since time.Time) ([]Run, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if status != "" && !validStatus(status) {
		return nil, fmt.Errorf("invalid status filter")
	}
	query := `SELECT id,schema_version,status,created_at,started_at,duration_ms,exit_code,platform,architecture,executable,argument_count,workspace_identity,process_coverage,result_certainty FROM runs`
	where := []string{}
	args := []any{}
	if status != "" {
		where = append(where, "status=?")
		args = append(args, status)
	}
	if !since.IsZero() {
		where = append(where, "started_at>=?")
		args = append(args, formatTime(since))
	}
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	query += ` ORDER BY started_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var c, st string
		var duration, exit sql.NullInt64
		if err := rows.Scan(&r.ID, &r.SchemaVersion, &r.Status, &c, &st, &duration, &exit, &r.Platform, &r.Architecture, &r.Executable, &r.ArgumentCount, &r.WorkspaceIdentity, &r.ProcessCoverage, &r.ResultCertainty); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, c)
		r.StartedAt, _ = time.Parse(time.RFC3339Nano, st)
		if duration.Valid {
			v := duration.Int64
			r.DurationMS = &v
		}
		if exit.Valid {
			v := int(exit.Int64)
			r.ExitCode = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Reconcile() error {
	rows, err := s.db.Query(`SELECT id,pid,process_started_id,system_boot_id,controller_pid,controller_started_id,controller_boot_id FROM runs WHERE status='running'`)
	if err != nil {
		return err
	}
	type pending struct {
		id                                               string
		pid, controllerPID                               sql.NullInt64
		started, boot, controllerStarted, controllerBoot sql.NullString
	}
	var items []pending
	for rows.Next() {
		var x pending
		if err := rows.Scan(&x.id, &x.pid, &x.started, &x.boot, &x.controllerPID, &x.controllerStarted, &x.controllerBoot); err != nil {
			rows.Close()
			return err
		}
		items = append(items, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, x := range items {
		if !x.controllerPID.Valid || !x.controllerStarted.Valid {
			// Without controller creation identity, a still-active wrapper cannot
			// be distinguished safely from an orphaned one.
			continue
		}
		controller := ProcessIdentity{PID: int(x.controllerPID.Int64), StartedID: x.controllerStarted.String}
		if x.controllerBoot.Valid {
			controller.BootID = x.controllerBoot.String
		}
		controllerAlive, controllerKnown := ProcessIdentityAlive(controller)
		if !controllerKnown || controllerAlive {
			continue
		}
		if !x.pid.Valid || !x.started.Valid {
			if err := s.markRecovery(x.id, "unknown", true, "controller identity is gone; child process identity was not durably recorded"); err != nil {
				return err
			}
			continue
		}
		p := ProcessIdentity{PID: int(x.pid.Int64), StartedID: x.started.String}
		if x.boot.Valid {
			p.BootID = x.boot.String
		}
		alive, known := ProcessIdentityAlive(p)
		if !known {
			if err := s.markRecovery(x.id, "unknown", true, "controller identity is gone; child process identity could not be checked"); err != nil {
				return err
			}
			continue
		}
		if alive {
			if err := s.markControllerMissing(x.id); err != nil {
				return err
			}
			continue
		}
		if err := s.markRecovery(x.id, "abandoned", true, "controller identity is gone and child identity is no longer live; exit result is unknown"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) markControllerMissing(id string) error {
	_, err := s.db.Exec(`UPDATE runs SET controller_missing=1,result_certainty='unknown',recovery_note='process identity still alive; original controller is absent' WHERE id=? AND status='running'`, id)
	return err
}
func (s *Store) markRecovery(id, status string, controller bool, note string) error {
	_, err := s.db.Exec(`UPDATE runs SET status=?,controller_missing=?,recovery_note=?,result_certainty='unknown' WHERE id=? AND status='running'`, status, boolInt(controller), note, id)
	return err
}

func (s *Store) Export(id string) (ExportEnvelope, error) {
	r, rels, err := s.GetRun(id)
	if err != nil {
		return ExportEnvelope{}, err
	}
	if r.Status == "running" {
		return ExportEnvelope{}, fmt.Errorf("cannot export an execution that is still running")
	}
	p := ExportPayload{FormatVersion: SchemaVersion, Run: r, Relations: rels}
	raw, err := json.Marshal(p)
	if err != nil {
		return ExportEnvelope{}, err
	}
	sum := sha256.Sum256(raw)
	return ExportEnvelope{Payload: p, PayloadSHA256: hex.EncodeToString(sum[:])}, nil
}

func (s *Store) Import(e ExportEnvelope) error {
	if e.Payload.FormatVersion != SchemaVersion || e.Payload.Run.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported evidence format")
	}
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), e.PayloadSHA256) {
		return fmt.Errorf("evidence digest mismatch")
	}
	r := e.Payload.Run
	if err := validateRun(r, false); err != nil {
		return err
	}
	if r.Status == "running" {
		return fmt.Errorf("cannot import an execution still marked running")
	}
	if len(e.Payload.Relations) > 10000 {
		return fmt.Errorf("too many evidence relations")
	}
	for _, rel := range e.Payload.Relations {
		if !validUUID(rel.From) || !validUUID(rel.To) || rel.From == rel.To || rel.Type == "" || len(rel.Type) > 64 || strings.ContainsAny(rel.Type, "\r\n\x00") || rel.Certainty != "observed" && rel.Certainty != "inferred" && rel.Certainty != "unknown" || rel.ObservedAt.IsZero() {
			return fmt.Errorf("invalid evidence relation")
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var dirty any
	if r.RepositoryDirty != nil {
		dirty = boolInt(*r.RepositoryDirty)
	}
	var pid, exit, duration, controllerPID any
	if r.PID != nil {
		pid = *r.PID
	}
	if r.ControllerPID != nil {
		controllerPID = *r.ControllerPID
	}
	if r.ExitCode != nil {
		exit = *r.ExitCode
	}
	if r.DurationMS != nil {
		duration = *r.DurationMS
	}
	var ended any
	if r.EndedAt != nil {
		ended = formatTime(*r.EndedAt)
	}
	_, err = tx.Exec(`INSERT INTO runs(id,schema_version,status,created_at,started_at,ended_at,duration_ms,platform,architecture,executable,argument_count,pid,process_started_id,system_boot_id,controller_pid,controller_started_id,controller_boot_id,exit_code,workspace_identity,repository_commit,repository_dirty,process_coverage,result_certainty,controller_missing,recovery_note,error_code) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.ID, r.SchemaVersion, r.Status, formatTime(r.CreatedAt), formatTime(r.StartedAt), ended, duration, r.Platform, r.Architecture, r.Executable, r.ArgumentCount, pid, r.ProcessStartedID, r.SystemBootID, controllerPID, r.ControllerStartedID, r.ControllerBootID, exit, r.WorkspaceIdentity, r.RepositoryCommit, dirty, r.ProcessCoverage, r.ResultCertainty, boolInt(r.ControllerMissing), r.RecoveryNote, r.ErrorCode)
	if err != nil {
		return fmt.Errorf("import run: %w", err)
	}
	for _, p := range r.ProcessObservations {
		if _, err := tx.Exec(`INSERT INTO process_observations(run_id,pid,parent_pid,started_id,name,observed_at,certainty) VALUES(?,?,?,?,?,?,?)`, r.ID, p.PID, p.ParentPID, p.StartedID, p.Name, formatTime(p.ObservedAt), p.Certainty); err != nil {
			return err
		}
	}
	for _, rel := range e.Payload.Relations {
		if rel.From != r.ID && rel.To != r.ID {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO run_relations(from_id,to_id,type,certainty,observed_at) VALUES(?,?,?,?,?)`, rel.From, rel.To, rel.Type, rel.Certainty, formatTime(rel.ObservedAt)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Prune(cutoff time.Time, apply bool) (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM runs WHERE started_at<? AND status<>'running'`, formatTime(cutoff)).Scan(&count)
	if err != nil || !apply {
		return count, err
	}
	_, err = s.db.Exec(`DELETE FROM runs WHERE started_at<? AND status<>'running'`, formatTime(cutoff))
	return count, err
}

func (s *Store) IntegrityCheck() (string, error) {
	var out string
	err := s.db.QueryRow(`PRAGMA integrity_check`).Scan(&out)
	return out, err
}
func (s *Store) SQLiteVersion() (string, error) {
	var out string
	err := s.db.QueryRow(`SELECT sqlite_version()`).Scan(&out)
	return out, err
}

func validateRun(r Run, requireRunning bool) error {
	if len(r.ID) != 36 || !validUUID(r.ID) {
		return fmt.Errorf("invalid run ID")
	}
	if r.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported run schema")
	}
	if !validStatus(r.Status) || (requireRunning && r.Status != "running") {
		return fmt.Errorf("invalid run status")
	}
	if r.CreatedAt.IsZero() || r.StartedAt.IsZero() {
		return fmt.Errorf("run timestamps are required")
	}
	if requireRunning && (r.ControllerPID == nil || *r.ControllerPID <= 0 || r.ControllerStartedID == "") {
		return fmt.Errorf("controller process identity is required before launching a child")
	}
	if r.ArgumentCount < 0 || r.ArgumentCount > 10000 {
		return fmt.Errorf("invalid argument count")
	}
	if r.Executable == "" || len(r.Executable) > 255 || strings.ContainsAny(r.Executable, "\r\n\x00/\\") {
		return fmt.Errorf("invalid executable name")
	}
	if len(r.WorkspaceIdentity) != 64 {
		return fmt.Errorf("invalid workspace identity")
	}
	if _, err := hex.DecodeString(r.WorkspaceIdentity); err != nil {
		return fmt.Errorf("invalid workspace identity")
	}
	if r.ProcessCoverage == "" || len(r.ProcessCoverage) > 256 {
		return fmt.Errorf("invalid process coverage")
	}
	if r.ResultCertainty != "observed" && r.ResultCertainty != "inferred" && r.ResultCertainty != "unknown" {
		return fmt.Errorf("invalid result certainty")
	}
	if len(r.ProcessObservations) > 10000 {
		return fmt.Errorf("too many process observations")
	}
	for _, p := range r.ProcessObservations {
		if p.PID <= 0 || p.ParentPID < 0 || p.StartedID == "" || len(p.StartedID) > 128 || p.Name == "" || len(p.Name) > 255 || strings.ContainsAny(p.Name, "\r\n\x00/\\") || p.Certainty != "observed" && p.Certainty != "inferred" && p.Certainty != "unknown" {
			return fmt.Errorf("invalid process observation")
		}
	}
	if len(r.RecoveryNote) > 1024 || len(r.ErrorCode) > 128 {
		return fmt.Errorf("run metadata exceeds limits")
	}
	if r.PID != nil && *r.PID <= 0 {
		return fmt.Errorf("invalid process ID")
	}
	if r.ControllerPID != nil && *r.ControllerPID <= 0 {
		return fmt.Errorf("invalid controller process ID")
	}
	if r.ControllerStartedID != "" && len(r.ControllerStartedID) > 128 {
		return fmt.Errorf("invalid controller process identity")
	}
	if r.ControllerBootID != "" && len(r.ControllerBootID) > 128 {
		return fmt.Errorf("invalid controller boot identity")
	}
	if r.PID == nil && (r.ProcessStartedID != "" || r.SystemBootID != "") {
		return fmt.Errorf("process identity fields require a PID")
	}
	if r.ProcessStartedID != "" && len(r.ProcessStartedID) > 128 {
		return fmt.Errorf("invalid process identity")
	}
	if r.SystemBootID != "" && len(r.SystemBootID) > 128 {
		return fmt.Errorf("invalid boot identity")
	}
	if r.ExitCode != nil && (*r.ExitCode < -1 || *r.ExitCode > 2147483647) {
		return fmt.Errorf("invalid exit code")
	}
	if r.DurationMS != nil && *r.DurationMS < 0 {
		return fmt.Errorf("invalid duration")
	}
	if r.RepositoryCommit != "" {
		if len(r.RepositoryCommit) < 40 || len(r.RepositoryCommit) > 64 {
			return fmt.Errorf("invalid repository commit")
		}
		for _, c := range r.RepositoryCommit {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return fmt.Errorf("invalid repository commit")
			}
		}
	}
	if r.Status == "success" && (r.ExitCode == nil || *r.ExitCode != 0) {
		return fmt.Errorf("success status requires exit code zero")
	}
	if r.Status == "failure" && (r.ExitCode == nil || *r.ExitCode == 0) {
		return fmt.Errorf("failure status requires a nonzero exit code")
	}
	return nil
}
func validStatus(s string) bool {
	switch s {
	case "running", "success", "failure", "spawn_failed", "interrupted", "abandoned", "unknown":
		return true
	}
	return false
}
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
func formatTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z07:00") }
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
