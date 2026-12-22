package store

import (
	"strings"
	"time"

	"pk95patch/internal/model"
)

// pkgCols in the order of scanPkgEvent and AddPkgEvents.
const pkgCols = "ts, since, action, name, arch, old, new, title, grp, job_id, trigger, source, user, command"

// AddPkgEvents stores package changes of a host; changes it already knows are skipped.
func (s *Store) AddPkgEvents(hostID string, list []model.PkgEvent) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // after Commit a no-op
	st, err := tx.Prepare("INSERT OR IGNORE INTO pkg_events (host_id, " + pkgCols + ") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer st.Close()
	for _, e := range list {
		if _, err := st.Exec(hostID, e.TS, e.Since, e.Action, e.Name, e.Arch, e.From, e.To, e.Title, e.Group, e.JobID, e.Trigger, e.Source, e.User, e.Command); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LastPkgEvent is the time of the newest change from the host's own logs (0 = none; times after
// limit do not count – a clock that was wrong must not hide everything that follows).
func (s *Store) LastPkgEvent(hostID string, limit int64) (int64, error) {
	var ts int64
	err := s.db.QueryRow("SELECT COALESCE(MAX(ts), 0) FROM pkg_events WHERE host_id = ? AND since = 0 AND ts <= ?", hostID, limit).Scan(&ts)
	return ts, err
}

// HasPkgEvent: is a change of the package to this version known since from?
func (s *Store) HasPkgEvent(hostID, name, version string, from int64) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM pkg_events WHERE host_id = ? AND name = ? AND new = ? AND ts >= ?", hostID, name, version, from).Scan(&n)
	return n > 0, err
}

// WindowsInstalls: the Windows updates (KB…) installed on one of the hosts since from, with the
// time of the first installation.
func (s *Store) WindowsInstalls(hostIDs []string, from int64) (map[string]int64, error) {
	out := map[string]int64{}
	for _, id := range hostIDs {
		rows, err := s.db.Query("SELECT name, MIN(ts) FROM pkg_events WHERE host_id = ? AND name GLOB 'KB[0-9]*' AND action = 'install' AND ts >= ? GROUP BY name", id, from)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var name string
			var ts int64
			if err := rows.Scan(&name, &ts); err != nil {
				rows.Close()
				return out, err
			}
			if t, ok := out[name]; !ok || ts < t {
				out[name] = ts
			}
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
	}
	return out, nil
}

// PkgFilter selects package changes of a host, newest first.
type PkgFilter struct {
	HostID   string
	Query    string // part of the package name or title
	By       string // "own" (PK95 Patch), "other", "" = all
	BeforeTS int64  // page: older than this change (with BeforeID)
	BeforeID int64
	Limit    int
}

func (f PkgFilter) where() (string, []any) {
	q, args := " WHERE host_id = ?", []any{f.HostID}
	if f.Query != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Query) + "%"
		q += ` AND (name LIKE ? ESCAPE '\' OR title LIKE ? ESCAPE '\')`
		args = append(args, like, like)
	}
	return q, args
}

// PkgEvents lists package changes of a host, newest first.
func (s *Store) PkgEvents(f PkgFilter) ([]model.PkgEvent, error) {
	q, args := f.where()
	switch f.By {
	case "own":
		q += " AND job_id > 0"
	case "other":
		q += " AND job_id = 0"
	}
	if f.BeforeTS > 0 {
		q += " AND (ts < ? OR ts = ? AND id < ?)"
		args = append(args, f.BeforeTS, f.BeforeTS, f.BeforeID)
	}
	rows, err := s.db.Query("SELECT id, "+pkgCols+" FROM pkg_events"+q+" ORDER BY ts DESC, id DESC LIMIT ?", append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PkgEvent{}
	for rows.Next() {
		var e model.PkgEvent
		if err := rows.Scan(&e.ID, &e.TS, &e.Since, &e.Action, &e.Name, &e.Arch, &e.From, &e.To, &e.Title, &e.Group, &e.JobID, &e.Trigger, &e.Source, &e.User, &e.Command); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountPkgEvents counts the changes PK95 Patch made and the others (By and the page do not matter).
func (s *Store) CountPkgEvents(f PkgFilter) (own, other int, err error) {
	q, args := f.where()
	err = s.db.QueryRow("SELECT COALESCE(SUM(job_id > 0), 0), COALESCE(SUM(job_id = 0), 0) FROM pkg_events"+q, args...).Scan(&own, &other)
	return own, other, err
}

// PrunePkgEvents drops changes older than maxAge.
func (s *Store) PrunePkgEvents(maxAge time.Duration) error {
	_, err := s.db.Exec("DELETE FROM pkg_events WHERE ts < ?", time.Now().Add(-maxAge).Unix())
	return err
}

// DeletePkgEvents removes the changes of a host.
func (s *Store) DeletePkgEvents(hostID string) error {
	_, err := s.db.Exec("DELETE FROM pkg_events WHERE host_id = ?", hostID)
	return err
}
