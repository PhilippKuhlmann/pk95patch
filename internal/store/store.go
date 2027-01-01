// Package store keeps the state of PK95 Patch in SQLite: settings, configuration objects as
// JSON documents (hosts, groups, inventories), users and sessions, the event log, the job
// history, agent tokens and a cache for vulnerability and end-of-life data.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	_ "modernc.org/sqlite"

	"pk95patch/internal/model"
)

const dsnOptions = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)" +
	"&_pragma=synchronous(NORMAL)&_txlock=immediate"

var migrations = []string{
	`
CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE objects (
	kind       TEXT    NOT NULL,
	id         TEXT    NOT NULL,
	data       TEXT    NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (kind, id)
);
CREATE TABLE users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT    NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT    NOT NULL,
	created_at    INTEGER NOT NULL
);
CREATE TABLE sessions (
	token_hash TEXT    PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);
CREATE TABLE events (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	ts       INTEGER NOT NULL,
	severity TEXT    NOT NULL,
	source   TEXT    NOT NULL,
	title    TEXT    NOT NULL,
	body     TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX events_ts ON events (ts);
CREATE TABLE jobs (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	host_id  TEXT    NOT NULL,
	host     TEXT    NOT NULL DEFAULT '',
	kind     TEXT    NOT NULL,
	params   TEXT    NOT NULL DEFAULT '{}',
	trigger  TEXT    NOT NULL DEFAULT '',
	state    TEXT    NOT NULL,
	created  INTEGER NOT NULL,
	started  INTEGER NOT NULL DEFAULT 0,
	ended    INTEGER NOT NULL DEFAULT 0,
	exit     INTEGER NOT NULL DEFAULT 0,
	summary  TEXT    NOT NULL DEFAULT '',
	output   TEXT    NOT NULL DEFAULT '',
	changes  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX jobs_host ON jobs (host_id, id);
CREATE INDEX jobs_state ON jobs (state);
CREATE TABLE agent_tokens (
	host_id    TEXT    PRIMARY KEY,
	token_hash TEXT    NOT NULL UNIQUE,
	created    INTEGER NOT NULL
);
CREATE TABLE cache (
	key     TEXT    PRIMARY KEY,
	value   TEXT    NOT NULL,
	fetched INTEGER NOT NULL
);
`,
	// jobs may expire: a policy job must not run after its maintenance window
	`ALTER TABLE jobs ADD COLUMN deadline INTEGER NOT NULL DEFAULT 0;`,
	// passkeys (WebAuthn): sign in without the password
	`
CREATE TABLE passkeys (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	cred_id    BLOB    NOT NULL UNIQUE,
	public_key BLOB    NOT NULL,
	sign_count INTEGER NOT NULL DEFAULT 0,
	origin     TEXT    NOT NULL,
	name       TEXT    NOT NULL,
	created    INTEGER NOT NULL,
	last_used  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX passkeys_user ON passkeys (user_id);
`,
	// package changes of the hosts, whoever made them (from their own logs)
	`
CREATE TABLE pkg_events (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	host_id TEXT    NOT NULL,
	ts      INTEGER NOT NULL,
	since   INTEGER NOT NULL DEFAULT 0,
	action  TEXT    NOT NULL,
	name    TEXT    NOT NULL,
	arch    TEXT    NOT NULL DEFAULT '',
	old     TEXT    NOT NULL DEFAULT '',
	new     TEXT    NOT NULL DEFAULT '',
	title   TEXT    NOT NULL DEFAULT '',
	grp     INTEGER NOT NULL DEFAULT 0,
	job_id  INTEGER NOT NULL DEFAULT 0,
	trigger TEXT    NOT NULL DEFAULT '',
	source  TEXT    NOT NULL DEFAULT '',
	user    TEXT    NOT NULL DEFAULT '',
	command TEXT    NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX pkg_events_key ON pkg_events (host_id, ts, name, arch, new);
CREATE INDEX pkg_events_name ON pkg_events (host_id, name);
`,
	// last use of a session (sign-out after inactivity); older versions ignore the column
	`ALTER TABLE sessions ADD COLUMN last_seen INTEGER NOT NULL DEFAULT 0;
UPDATE sessions SET last_seen = created_at;`,
}

// ErrNotFound is returned when an object does not exist.
var ErrNotFound = errors.New("nicht gefunden")

// Store wraps the database.
type Store struct{ db *sql.DB }

// Open opens (and migrates) the database file.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?"+dsnOptions)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Checkpoint truncates the WAL (before a backup of the data directory).
func (s *Store) Checkpoint() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// CopyTo writes a consistent copy of the database (it replaces an older one).
func (s *Store) CopyTo(path string) error {
	tmp := path + ".tmp"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := s.db.Exec("VACUUM INTO ?", tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ---- settings ----

// GetSetting decodes the JSON value of key into v. Missing keys leave v unchanged.
func (s *Store) GetSetting(key string, v any) error {
	var raw string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

// SetSetting stores v as JSON under key.
func (s *Store) SetSetting(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, string(b))
	return err
}

// ---- objects ----

// Put inserts or replaces an object.
func (s *Store) Put(kind, id string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	now := time.Now().UnixNano()
	_, err = s.db.Exec(`INSERT INTO objects (kind, id, data, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (kind, id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`, kind, id, string(b), now, now)
	return err
}

// Get loads one object.
func (s *Store) Get(kind, id string, v any) error {
	var raw string
	err := s.db.QueryRow("SELECT data FROM objects WHERE kind = ? AND id = ?", kind, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

// Delete removes one object.
func (s *Store) Delete(kind, id string) error {
	_, err := s.db.Exec("DELETE FROM objects WHERE kind = ? AND id = ?", kind, id)
	return err
}

// List loads all objects of a kind in creation order.
func List[T any](s *Store, kind string) ([]T, error) {
	rows, err := s.db.Query("SELECT data FROM objects WHERE kind = ? ORDER BY created_at, id", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			// one broken document must not hide all others (e.g. every host)
			log.Printf("store: %s object: %v", kind, err)
			continue
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- users and sessions ----

// User is an account of the web UI.
type User struct {
	ID       int64
	Username string
	Hash     string
}

// UserCount returns the number of accounts.
func (s *Store) UserCount() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

// CreateUser adds an account.
func (s *Store) CreateUser(username, hash string) (int64, error) {
	res, err := s.db.Exec("INSERT INTO users (username, password_hash, created_at) VALUES (?, ?, ?)", username, hash, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UserByName finds an account by name.
func (s *Store) UserByName(username string) (User, error) {
	var u User
	err := s.db.QueryRow("SELECT id, username, password_hash FROM users WHERE username = ?", username).Scan(&u.ID, &u.Username, &u.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// UserByID finds an account by id.
func (s *Store) UserByID(id int64) (User, error) {
	var u User
	err := s.db.QueryRow("SELECT id, username, password_hash FROM users WHERE id = ?", id).Scan(&u.ID, &u.Username, &u.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// SetPassword replaces the password hash oldHash and ends all other sessions of the user, both or
// nothing. ErrNotFound: the password is no longer the one that was checked – somebody who only
// knows the old one must not undo a change made at the same time.
func (s *Store) SetPassword(userID int64, oldHash, hash, keepToken string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := affected(tx.Exec("UPDATE users SET password_hash = ? WHERE id = ? AND password_hash = ?", hash, userID, oldHash)); err != nil {
		return err
	}
	if _, err := tx.Exec(endOtherSessions, userID, hashToken(keepToken)); err != nil {
		return err
	}
	return tx.Commit()
}

const endOtherSessions = "DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?"

// EndOtherSessions signs the user out everywhere else.
func (s *Store) EndOtherSessions(userID int64, keepToken string) error {
	_, err := s.db.Exec(endOtherSessions, userID, hashToken(keepToken))
	return err
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// CreateSession stores a new session token.
func (s *Store) CreateSession(token string, userID int64, ttl time.Duration) error {
	now := time.Now()
	_, err := s.db.Exec("INSERT INTO sessions (token_hash, user_id, created_at, expires_at, last_seen) VALUES (?, ?, ?, ?, ?)",
		hashToken(token), userID, now.Unix(), now.Add(ttl).Unix(), now.Unix())
	return err
}

// CreatePasswordSession stores a session for a user whose password was checked against u.Hash.
// ErrNotFound: the password was changed since – checking takes a while, and the change must end
// this sign-in like all others.
func (s *Store) CreatePasswordSession(token string, u User, ttl time.Duration) error {
	now := time.Now()
	return affected(s.db.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, expires_at, last_seen)
		SELECT ?, id, ?, ?, ? FROM users WHERE id = ? AND password_hash = ?`,
		hashToken(token), now.Unix(), now.Add(ttl).Unix(), now.Unix(), u.ID, u.Hash))
}

// SessionLimits ends a session after Idle without use and at the latest Max after sign-in
// (0: no limit of that kind).
type SessionLimits struct{ Idle, Max time.Duration }

// Session is a valid session: its user and how long it still lasts.
type Session struct {
	User User
	// Left is the time until the session ends unless it is used, IdleLeft the part of it the
	// next use renews; both in seconds.
	Left, IdleLeft int64
	// Max is set when Left is bound by the maximum duration, not by inactivity.
	Max bool
}

// SessionUser returns the user of a valid session.
func (s *Store) SessionUser(token string, lim SessionLimits) (User, error) {
	ss, err := s.Session(token, lim)
	return ss.User, err
}

// Session returns a valid session; an expired one is removed. Callers check it before they
// note a use (TouchSession): a use must never bring an ended session back.
func (s *Store) Session(token string, lim SessionLimits) (Session, error) {
	var id, created, expires, seen int64
	err := s.db.QueryRow("SELECT user_id, created_at, expires_at, last_seen FROM sessions WHERE token_hash = ?", hashToken(token)).Scan(&id, &created, &expires, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	now := time.Now().Unix()
	maxEnd := expires
	if lim.Max > 0 {
		maxEnd = min(maxEnd, created+int64(lim.Max.Seconds()))
	}
	end := maxEnd
	idleEnd := int64(0)
	if lim.Idle > 0 {
		idleEnd = max(seen, created) + int64(lim.Idle.Seconds())
		end = min(end, idleEnd)
	}
	if end <= now {
		_ = s.DeleteSession(token)
		return Session{}, ErrNotFound
	}
	u, err := s.UserByID(id)
	if err != nil {
		return Session{}, err
	}
	ss := Session{User: u, Left: end - now, Max: end == maxEnd}
	if idleEnd > 0 {
		ss.IdleLeft = idleEnd - now
	}
	return ss, nil
}

// TouchSession notes that a valid session was used (at most every 15 seconds a write).
func (s *Store) TouchSession(token string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec("UPDATE sessions SET last_seen = ? WHERE token_hash = ? AND last_seen < ?", now, hashToken(token), now-15)
	return err
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token_hash = ?", hashToken(token))
	return err
}

// PruneSessions removes expired sessions.
func (s *Store) PruneSessions() error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix())
	return err
}

// ---- events ----

// Event is an entry of the event log.
type Event struct {
	ID       int64  `json:"id"`
	TS       int64  `json:"ts"`
	Severity string `json:"severity"` // info, warning, critical
	Source   string `json:"source"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

// AddEvent appends to the event log.
func (s *Store) AddEvent(e Event) (Event, error) {
	if e.TS == 0 {
		e.TS = time.Now().Unix()
	}
	res, err := s.db.Exec("INSERT INTO events (ts, severity, source, title, body) VALUES (?, ?, ?, ?, ?)", e.TS, e.Severity, e.Source, e.Title, e.Body)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	return e, nil
}

// Events lists the newest events, optionally only from a minimum severity, before an id
// (paging). limit <= 0 means 100.
func (s *Store) Events(ctx context.Context, minSeverity string, before int64, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	q := "SELECT id, ts, severity, source, title, body FROM events WHERE 1=1"
	args := []any{}
	switch minSeverity {
	case "warning":
		q += " AND severity IN ('warning','critical')"
	case "critical":
		q += " AND severity = 'critical'"
	}
	if before > 0 {
		q += " AND id < ?"
		args = append(args, before)
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.TS, &e.Severity, &e.Source, &e.Title, &e.Body); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneEvents keeps the event log at the given age.
func (s *Store) PruneEvents(maxAge time.Duration) error {
	_, err := s.db.Exec("DELETE FROM events WHERE ts < ?", time.Now().Add(-maxAge).Unix())
	return err
}

// ---- jobs ----

const jobCols = "id, host_id, host, kind, params, trigger, state, created, started, ended, exit, summary, deadline"

func scanJob(sc interface{ Scan(...any) error }, withOutput bool) (model.Job, error) {
	var j model.Job
	var params string
	dst := []any{&j.ID, &j.HostID, &j.HostName, &j.Kind, &params, &j.Trigger, &j.State, &j.Created, &j.Started, &j.Ended, &j.Exit, &j.Summary, &j.Deadline}
	var changes string
	if withOutput {
		dst = append(dst, &j.Output, &changes)
	}
	if err := sc.Scan(dst...); err != nil {
		return j, err
	}
	if err := json.Unmarshal([]byte(params), &j.Params); err != nil {
		log.Printf("job %d: params: %v", j.ID, err)
	}
	if changes != "" {
		if err := json.Unmarshal([]byte(changes), &j.Changes); err != nil {
			log.Printf("job %d: changes: %v", j.ID, err)
		}
	}
	return j, nil
}

// SetJobOutput stores the log of a running job so far (progress of agent and SSH jobs).
func (s *Store) SetJobOutput(id int64, output string) error {
	_, err := s.db.Exec("UPDATE jobs SET output = ? WHERE id = ? AND state = ?", output, id, model.JobRunning)
	return err
}

// SetJobSummary notes something about a job while it runs.
func (s *Store) SetJobSummary(id int64, summary string) error {
	_, err := s.db.Exec("UPDATE jobs SET summary = ? WHERE id = ? AND state = ?", summary, id, model.JobRunning)
	return err
}

// JobsCreated lists the jobs of the kinds created in [from, to), oldest first, with their
// package changes (without output) – for reports.
func (s *Store) JobsCreated(from, to int64, kinds []string) ([]model.Job, error) {
	return s.jobsBetween("created", from, to, kinds)
}

// JobsEnded is JobsCreated for the jobs that ended in [from, to). Every ended job is in exactly one
// period; by its creation one that is still running when a report is made would be in none.
func (s *Store) JobsEnded(from, to int64, kinds []string) ([]model.Job, error) {
	return s.jobsBetween("ended", from, to, kinds)
}

// jobsBetween: column is "created" or "ended".
func (s *Store) jobsBetween(column string, from, to int64, kinds []string) ([]model.Job, error) {
	q := "SELECT " + jobCols + ", '', changes FROM jobs WHERE " + column + " >= ? AND " + column + " < ?"
	args := []any{from, to}
	if len(kinds) > 0 {
		q += " AND kind IN (?" + repeat(",?", len(kinds)-1) + ")"
		for _, k := range kinds {
			args = append(args, k)
		}
	}
	rows, err := s.db.Query(q+" ORDER BY id LIMIT 20000", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Job
	for rows.Next() {
		j, err := scanJob(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// AddJob inserts a queued job and returns it with its id.
func (s *Store) AddJob(j model.Job) (model.Job, error) {
	p, _ := json.Marshal(j.Params)
	if j.Created == 0 {
		j.Created = time.Now().Unix()
	}
	if j.State == "" {
		j.State = model.JobQueued
	}
	res, err := s.db.Exec("INSERT INTO jobs (host_id, host, kind, params, trigger, state, created, summary, deadline) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		j.HostID, j.HostName, j.Kind, string(p), j.Trigger, j.State, j.Created, j.Summary, j.Deadline)
	if err != nil {
		return j, err
	}
	j.ID, err = res.LastInsertId()
	return j, err
}

// ImportJob inserts a job that has already ended, with all its times (the sample past of the
// public demo).
func (s *Store) ImportJob(j model.Job) (model.Job, error) {
	p, _ := json.Marshal(j.Params)
	ch := ""
	if len(j.Changes) > 0 {
		b, _ := json.Marshal(j.Changes)
		ch = string(b)
	}
	res, err := s.db.Exec("INSERT INTO jobs (host_id, host, kind, params, trigger, state, created, started, ended, exit, summary, output, changes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		j.HostID, j.HostName, j.Kind, string(p), j.Trigger, j.State, j.Created, j.Started, j.Ended, j.Exit, j.Summary, j.Output, ch)
	if err != nil {
		return j, err
	}
	j.ID, err = res.LastInsertId()
	return j, err
}

// Job loads one job with its output.
func (s *Store) Job(id int64) (model.Job, error) {
	j, err := scanJob(s.db.QueryRow("SELECT "+jobCols+", output, changes FROM jobs WHERE id = ?", id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

// JobFilter selects jobs for Jobs.
type JobFilter struct {
	HostID string
	States []string // empty = all
	Kinds  []string // empty = all
	Before int64    // id < Before (paging)
	Limit  int      // <= 0 means 50
}

// Jobs lists jobs newest first, without output.
func (s *Store) Jobs(f JobFilter) ([]model.Job, error) {
	q := "SELECT " + jobCols + " FROM jobs WHERE 1=1"
	args := []any{}
	if f.HostID != "" {
		q += " AND host_id = ?"
		args = append(args, f.HostID)
	}
	if len(f.States) > 0 {
		q += " AND state IN (?" + repeat(",?", len(f.States)-1) + ")"
		for _, st := range f.States {
			args = append(args, st)
		}
	}
	if len(f.Kinds) > 0 {
		q += " AND kind IN (?" + repeat(",?", len(f.Kinds)-1) + ")"
		for _, k := range f.Kinds {
			args = append(args, k)
		}
	}
	if f.Before > 0 {
		q += " AND id < ?"
		args = append(args, f.Before)
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, f.Limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Job{}
	for rows.Next() {
		j, err := scanJob(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

// ClaimJob moves the oldest queued job of a host to running and returns it (ok false: none).
// Expired jobs (deadline passed) are not handed out; failStale ends them.
func (s *Store) ClaimJob(hostID string, now int64) (model.Job, bool, error) {
	// most polls find nothing: look first without the write lock every writer waits for
	var one int
	err := s.db.QueryRow("SELECT 1 FROM jobs WHERE host_id = ? AND state = ? AND (deadline = 0 OR deadline > ?) LIMIT 1",
		hostID, model.JobQueued, now).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Job{}, false, nil
	}
	if err != nil {
		return model.Job{}, false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.Job{}, false, err
	}
	defer tx.Rollback()
	j, err := scanJob(tx.QueryRow("SELECT "+jobCols+" FROM jobs WHERE host_id = ? AND state = ? AND (deadline = 0 OR deadline > ?) ORDER BY id LIMIT 1",
		hostID, model.JobQueued, now), false)
	if errors.Is(err, sql.ErrNoRows) {
		return j, false, nil
	}
	if err != nil {
		return j, false, err
	}
	j.State, j.Started = model.JobRunning, time.Now().Unix()
	if _, err := tx.Exec("UPDATE jobs SET state = ?, started = ? WHERE id = ?", j.State, j.Started, j.ID); err != nil {
		return j, false, err
	}
	return j, true, tx.Commit()
}

// RequeueJob puts a running job back into the queue (the agent never got it).
func (s *Store) RequeueJob(id int64) error {
	return affected(s.db.Exec("UPDATE jobs SET state = ?, started = 0 WHERE id = ? AND state = ?", model.JobQueued, id, model.JobRunning))
}

// StartJob marks a queued job running (SSH and demo jobs run on the server).
func (s *Store) StartJob(id int64) error {
	return affected(s.db.Exec("UPDATE jobs SET state = ?, started = ? WHERE id = ? AND state = ?",
		model.JobRunning, time.Now().Unix(), id, model.JobQueued))
}

// FinishJob stores the result of a job (only while it is queued or running).
func (s *Store) FinishJob(j model.Job) error {
	ch := ""
	if len(j.Changes) > 0 {
		b, _ := json.Marshal(j.Changes)
		ch = string(b)
	}
	if j.Ended == 0 {
		j.Ended = time.Now().Unix()
	}
	return affected(s.db.Exec("UPDATE jobs SET state = ?, ended = ?, exit = ?, summary = ?, output = ?, changes = ? WHERE id = ? AND state IN (?, ?)",
		j.State, j.Ended, j.Exit, j.Summary, j.Output, ch, j.ID, model.JobQueued, model.JobRunning))
}

// FailStale ends jobs that have been running longer than their limit or are left over from
// a restart of the server (SSH and demo jobs cannot survive it). It returns the jobs ended.
// reason returns why a job ends ("" = keep it).
func (s *Store) FailStale(reason func(model.Job) (state, why string)) ([]model.Job, error) {
	list, err := s.Jobs(JobFilter{States: []string{model.JobQueued, model.JobRunning}, Limit: 10000})
	if err != nil {
		return nil, err
	}
	var out []model.Job
	for _, j := range list {
		state, msg := reason(j)
		if state == "" {
			continue
		}
		j.State, j.Summary, j.Exit = state, msg, -1
		if err := s.FinishJob(j); err == nil {
			out = append(out, j)
		} else if !errors.Is(err, ErrNotFound) {
			log.Printf("end stale job %d: %v", j.ID, err)
		}
	}
	return out, nil
}

// CancelJob cancels a queued job; why is its summary.
func (s *Store) CancelJob(id int64, why string) error {
	return affected(s.db.Exec("UPDATE jobs SET state = ?, ended = ?, summary = ? WHERE id = ? AND state = ?",
		model.JobCanceled, time.Now().Unix(), why, id, model.JobQueued))
}

// CancelHostJobs cancels all queued jobs of a host and returns how many.
func (s *Store) CancelHostJobs(hostID string) (int, error) {
	res, err := s.db.Exec("UPDATE jobs SET state = ?, ended = ?, summary = ? WHERE host_id = ? AND state = ?",
		model.JobCanceled, time.Now().Unix(), "Abgebrochen: Client deaktiviert", hostID, model.JobQueued)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// PruneJobs deletes finished jobs older than maxAge, keeping at least the newest keep per host.
// Installations stay at least for installs: rollout rings read from them what is proven.
func (s *Store) PruneJobs(maxAge time.Duration, keep int, installs time.Duration) error {
	now := time.Now()
	_, err := s.db.Exec(`DELETE FROM jobs WHERE ended > 0 AND ended < ? AND (kind NOT IN (?, ?) OR ended < ?) AND id NOT IN (
		SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY host_id ORDER BY id DESC) AS n FROM jobs) WHERE n <= ?)`,
		now.Add(-maxAge).Unix(), model.JobUpgrade, model.JobRelease, now.Add(-installs).Unix(), keep)
	return err
}

// DeleteHostJobs removes the job history of a host.
func (s *Store) DeleteHostJobs(hostID string) error {
	_, err := s.db.Exec("DELETE FROM jobs WHERE host_id = ?", hostID)
	return err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- agent tokens ----

// SetAgentToken sets the token of an agent host, replacing the previous one.
func (s *Store) SetAgentToken(hostID, plain string) error {
	if plain == "" {
		return errors.New("leerer Agent-Token")
	}
	_, err := s.db.Exec("INSERT OR REPLACE INTO agent_tokens (host_id, token_hash, created) VALUES (?, ?, ?)",
		hostID, hashToken(plain), time.Now().Unix())
	return err
}

// AgentHost returns the host id of an agent token (ErrNotFound when unknown).
func (s *Store) AgentHost(plain string) (string, error) {
	if plain == "" {
		return "", ErrNotFound
	}
	var id string
	err := s.db.QueryRow("SELECT host_id FROM agent_tokens WHERE token_hash = ?", hashToken(plain)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// HasAgentToken reports whether the host has a valid agent token.
func (s *Store) HasAgentToken(hostID string) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM agent_tokens WHERE host_id = ?", hostID).Scan(&n)
	return n > 0, err
}

// DeleteAgentToken revokes the token of an agent host.
func (s *Store) DeleteAgentToken(hostID string) error {
	_, err := s.db.Exec("DELETE FROM agent_tokens WHERE host_id = ?", hostID)
	return err
}

// ---- cache ----

// CacheGet decodes a cached value; ok is false when missing or older than maxAge.
func (s *Store) CacheGet(key string, maxAge time.Duration, v any) (bool, error) {
	var raw string
	var fetched int64
	err := s.db.QueryRow("SELECT value, fetched FROM cache WHERE key = ?", key).Scan(&raw, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if maxAge > 0 && time.Since(time.Unix(fetched, 0)) > maxAge {
		return false, nil
	}
	return true, json.Unmarshal([]byte(raw), v)
}

// CachePut stores a value.
func (s *Store) CachePut(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO cache (key, value, fetched) VALUES (?, ?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value, fetched = excluded.fetched",
		key, string(b), time.Now().Unix())
	return err
}

// PruneCache drops entries older than maxAge.
func (s *Store) PruneCache(maxAge time.Duration) error {
	_, err := s.db.Exec("DELETE FROM cache WHERE fetched < ?", time.Now().Add(-maxAge).Unix())
	return err
}
