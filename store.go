package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// schemaVersion is stored in PRAGMA user_version. Version 1 was the single-file
// (Infotech only) model; it's dropped on upgrade since it had no schedule to pair with.
const schemaVersion = 2

const dropV1 = `
DROP TABLE IF EXISTS resolutions;
DROP TABLE IF EXISTS memos;
DROP TABLE IF EXISTS punches;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS imports;
`

// A project is one month's check: an Infotech export plus a Schedule Record.
// Either file can be replaced later; memos and resolutions belong to the project, so they survive.
// Several projects may cover the same month.
const schema = `
CREATE TABLE IF NOT EXISTS projects (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	period     TEXT NOT NULL,   -- YYYY-MM
	created_at TEXT NOT NULL,   -- RFC3339
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sources (
	project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	kind        TEXT NOT NULL,  -- infotech | schedule
	filename    TEXT NOT NULL,
	imported_at TEXT NOT NULL,
	period_from TEXT NOT NULL,  -- YYYY-MM-DD
	period_to   TEXT NOT NULL,
	PRIMARY KEY (project_id, kind)
);
CREATE TABLE IF NOT EXISTS punches (
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	emp_code   TEXT NOT NULL,
	emp_name   TEXT NOT NULL,
	location   TEXT NOT NULL DEFAULT '',
	date       TEXT NOT NULL,
	time       TEXT NOT NULL,
	remark     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS punches_by_project ON punches(project_id);
CREATE TABLE IF NOT EXISTS schedule_rows (
	project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	idx         INTEGER NOT NULL,
	short_name  TEXT NOT NULL,
	full_name   TEXT NOT NULL,
	branch      TEXT NOT NULL DEFAULT '',
	type        TEXT NOT NULL DEFAULT '',
	total_hours REAL NOT NULL DEFAULT 0,
	days        TEXT NOT NULL,  -- JSON array, one code per day
	PRIMARY KEY (project_id, idx)
);
CREATE TABLE IF NOT EXISTS memos (
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	emp_key    TEXT NOT NULL,
	date       TEXT NOT NULL,
	text       TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (project_id, emp_key, date)
);
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS day_resolutions (
	project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	emp_key     TEXT NOT NULL,
	date        TEXT NOT NULL,
	resolved_at TEXT NOT NULL,
	PRIMARY KEY (project_id, emp_key, date)
);
CREATE TABLE IF NOT EXISTS resolutions (
	project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	emp_key     TEXT NOT NULL,
	resolved_at TEXT NOT NULL,
	PRIMARY KEY (project_id, emp_key)
);
`

const (
	KindInfotech = "infotech"
	KindSchedule = "schedule"
)

type Store struct{ db *sql.DB }

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		db.Close()
		return nil, err
	}
	if v < schemaVersion {
		if _, err := db.Exec(dropV1); err != nil {
			db.Close()
			return nil, fmt.Errorf("upgrade database: %w", err)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init database: %w", err)
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func now() string { return time.Now().Format(time.RFC3339) }

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func writeInfotech(tx execer, id int64, exp *InfotechExport, filename string) error {
	if _, err := tx.Exec(`DELETE FROM punches WHERE project_id = ?`, id); err != nil {
		return err
	}
	for _, r := range exp.Rows {
		if _, err := tx.Exec(`INSERT INTO punches(project_id, emp_code, emp_name, location, date, time, remark) VALUES (?,?,?,?,?,?,?)`,
			id, r.Code, r.Name, r.Location, r.Date, r.Time, r.Remark); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO sources(project_id, kind, filename, imported_at, period_from, period_to) VALUES (?,?,?,?,?,?)`,
		id, KindInfotech, filename, now(), exp.From.Format("2006-01-02"), exp.To.Format("2006-01-02"))
	return err
}

func writeSchedule(tx execer, id int64, sch *Schedule, filename string) error {
	if _, err := tx.Exec(`DELETE FROM schedule_rows WHERE project_id = ?`, id); err != nil {
		return err
	}
	for i, r := range sch.Rows {
		days, _ := json.Marshal(r.Days)
		if _, err := tx.Exec(`INSERT INTO schedule_rows(project_id, idx, short_name, full_name, branch, type, total_hours, days) VALUES (?,?,?,?,?,?,?,?)`,
			id, i, r.ShortName, r.FullName, r.Branch, r.Type, r.TotalHours, string(days)); err != nil {
			return err
		}
	}
	from := time.Date(sch.Year, sch.Month, 1, 0, 0, 0, 0, time.UTC)
	_, err := tx.Exec(`INSERT OR REPLACE INTO sources(project_id, kind, filename, imported_at, period_from, period_to) VALUES (?,?,?,?,?,?)`,
		id, KindSchedule, filename, now(), from.Format("2006-01-02"), from.AddDate(0, 1, -1).Format("2006-01-02"))
	return err
}

// CreateProject stores both files as a new project and returns its id.
func (s *Store) CreateProject(name string, inf *InfotechExport, infName string, sch *Schedule, schName string) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	t := now()
	r, err := tx.Exec(`INSERT INTO projects(name, period, created_at, updated_at) VALUES (?,?,?,?)`, name, sch.Period(), t, t)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	if err := writeInfotech(tx, id, inf, infName); err != nil {
		return 0, err
	}
	if err := writeSchedule(tx, id, sch, schName); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// ReplaceFiles swaps in new versions of either or both files (nil = keep the current one).
func (s *Store) ReplaceFiles(id int64, inf *InfotechExport, infName string, sch *Schedule, schName string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if inf != nil {
		if err := writeInfotech(tx, id, inf, infName); err != nil {
			return err
		}
	}
	if sch != nil {
		if err := writeSchedule(tx, id, sch, schName); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET period = ? WHERE id = ?`, sch.Period(), id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE projects SET updated_at = ? WHERE id = ?`, now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RenameProject(id int64, name string) error {
	_, err := s.db.Exec(`UPDATE projects SET name = ? WHERE id = ?`, name, id)
	return err
}

func (s *Store) DeleteProject(id int64) error {
	_, err := s.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

type SourceInfo struct {
	Filename   string `json:"filename"`
	ImportedAt string `json:"importedAt"`
	From       string `json:"from"`
	To         string `json:"to"`
}

type ProjectInfo struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Period    string      `json:"period"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
	Infotech  *SourceInfo `json:"infotech"`
	Schedule  *SourceInfo `json:"schedule"`
}

func (s *Store) projects(where string, args ...any) ([]ProjectInfo, error) {
	rows, err := s.db.Query(`SELECT id, name, period, created_at, updated_at FROM projects `+where, args...)
	if err != nil {
		return nil, err
	}
	out := []ProjectInfo{}
	for rows.Next() {
		var p ProjectInfo
		if err := rows.Scan(&p.ID, &p.Name, &p.Period, &p.CreatedAt, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		srows, err := s.db.Query(`SELECT kind, filename, imported_at, period_from, period_to FROM sources WHERE project_id = ?`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for srows.Next() {
			var kind string
			var si SourceInfo
			if err := srows.Scan(&kind, &si.Filename, &si.ImportedAt, &si.From, &si.To); err != nil {
				srows.Close()
				return nil, err
			}
			if kind == KindInfotech {
				out[i].Infotech = &si
			} else {
				out[i].Schedule = &si
			}
		}
		srows.Close()
	}
	return out, nil
}

// ListProjects returns every project, newest month first.
func (s *Store) ListProjects() ([]ProjectInfo, error) {
	return s.projects(`ORDER BY period DESC, created_at DESC`)
}

// LatestProject is the project touched most recently, or nil when there is none.
func (s *Store) LatestProject() (*ProjectInfo, error) {
	ps, err := s.projects(`ORDER BY updated_at DESC, id DESC LIMIT 1`)
	if err != nil || len(ps) == 0 {
		return nil, err
	}
	return &ps[0], nil
}

func (s *Store) Project(id int64) (*ProjectInfo, error) {
	ps, err := s.projects(`WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, fmt.Errorf("project %d not found", id)
	}
	return &ps[0], nil
}

// LoadInfotech rebuilds the stored export of a project.
func (s *Store) LoadInfotech(id int64) (*InfotechExport, error) {
	var from, to string
	if err := s.db.QueryRow(`SELECT period_from, period_to FROM sources WHERE project_id = ? AND kind = ?`, id, KindInfotech).Scan(&from, &to); err != nil {
		return nil, fmt.Errorf("no Infotech file in project %d: %w", id, err)
	}
	exp := &InfotechExport{}
	exp.From, _ = time.Parse("2006-01-02", from)
	exp.To, _ = time.Parse("2006-01-02", to)
	rows, err := s.db.Query(`SELECT emp_code, emp_name, location, date, time, remark FROM punches WHERE project_id = ? ORDER BY rowid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r InfotechRow
		if err := rows.Scan(&r.Code, &r.Name, &r.Location, &r.Date, &r.Time, &r.Remark); err != nil {
			return nil, err
		}
		exp.Rows = append(exp.Rows, r)
	}
	return exp, rows.Err()
}

// LoadSchedule rebuilds the stored schedule of a project.
func (s *Store) LoadSchedule(id int64) (*Schedule, error) {
	var from string
	if err := s.db.QueryRow(`SELECT period_from FROM sources WHERE project_id = ? AND kind = ?`, id, KindSchedule).Scan(&from); err != nil {
		return nil, fmt.Errorf("no Schedule Record in project %d: %w", id, err)
	}
	f, _ := time.Parse("2006-01-02", from)
	sch := &Schedule{Year: f.Year(), Month: f.Month()}
	rows, err := s.db.Query(`SELECT short_name, full_name, branch, type, total_hours, days FROM schedule_rows WHERE project_id = ? ORDER BY idx`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r ScheduleRow
		var days string
		if err := rows.Scan(&r.ShortName, &r.FullName, &r.Branch, &r.Type, &r.TotalHours, &days); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(days), &r.Days); err != nil {
			return nil, err
		}
		sch.Rows = append(sch.Rows, r)
	}
	return sch, rows.Err()
}

type ProjectView struct {
	Project   ProjectInfo   `json:"project"`
	Dates     []string      `json:"dates"`
	Employees []EmployeeRow `json:"employees"`
}

// View builds the chart for a project, applying its memos and resolutions.
func (s *Store) View(id int64) (*ProjectView, error) {
	p, err := s.Project(id)
	if err != nil {
		return nil, err
	}
	inf, err := s.LoadInfotech(id)
	if err != nil {
		return nil, err
	}
	sch, err := s.LoadSchedule(id)
	if err != nil {
		return nil, err
	}

	memos := map[string]string{}
	mrows, err := s.db.Query(`SELECT emp_key, date, text FROM memos WHERE project_id = ?`, id)
	if err != nil {
		return nil, err
	}
	for mrows.Next() {
		var key, date, text string
		if err := mrows.Scan(&key, &date, &text); err != nil {
			mrows.Close()
			return nil, err
		}
		memos[key+"|"+date] = text
	}
	mrows.Close()

	resolved := map[string]string{}
	rrows, err := s.db.Query(`SELECT emp_key, resolved_at FROM resolutions WHERE project_id = ?`, id)
	if err != nil {
		return nil, err
	}
	for rrows.Next() {
		var key, at string
		if err := rrows.Scan(&key, &at); err != nil {
			rrows.Close()
			return nil, err
		}
		resolved[key] = at
	}
	rrows.Close()

	dayResolved := map[string]string{}
	drows, err := s.db.Query(`SELECT emp_key, date, resolved_at FROM day_resolutions WHERE project_id = ?`, id)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var key, date, at string
		if err := drows.Scan(&key, &date, &at); err != nil {
			drows.Close()
			return nil, err
		}
		dayResolved[key+"|"+date] = at
	}
	drows.Close()

	set, err := s.Settings()
	if err != nil {
		return nil, err
	}
	dates, emps := BuildChart(inf, sch, set.Rules())
	for i := range emps {
		e := &emps[i]
		e.RedDays = 0 // recount: red days resolved one by one no longer count
		for j := range e.Days {
			d := &e.Days[j]
			d.Memo = memos[e.Key+"|"+d.Date]
			if d.IsRed() {
				if at := dayResolved[e.Key+"|"+d.Date]; at != "" {
					d.ResolvedAt = at
				} else {
					e.RedDays++
				}
			}
		}
		switch {
		case e.Missing == MissingInfotech:
			e.Status = RowNoData
		case e.RedDays == 0 && e.Missing == "":
			e.Status = RowOK
		case resolved[e.Key] != "":
			e.Status = RowResolved
			e.ResolvedAt = resolved[e.Key]
		default:
			e.Status = RowIssue
		}
	}
	return &ProjectView{Project: *p, Dates: dates, Employees: emps}, nil
}

func (s *Store) SaveMemo(id int64, key, date, text string) error {
	if text == "" {
		_, err := s.db.Exec(`DELETE FROM memos WHERE project_id = ? AND emp_key = ? AND date = ?`, id, key, date)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO memos(project_id, emp_key, date, text, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(project_id, emp_key, date) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at`,
		id, key, date, text, now())
	return err
}

func (s *Store) SetResolved(id int64, key string, resolved bool) error {
	if !resolved {
		_, err := s.db.Exec(`DELETE FROM resolutions WHERE project_id = ? AND emp_key = ?`, id, key)
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO resolutions(project_id, emp_key, resolved_at) VALUES (?,?,?)`, id, key, now())
	return err
}

// Settings apply to every project.
type Settings struct {
	// BufferMinutes: a day this many minutes or less short of the schedule still counts as OK.
	BufferMinutes int `json:"bufferMinutes"`
	// IgnoreLastDay: the export is usually pulled on the last working day, so that day's punches may be incomplete.
	// A last working day that would be red shows as TBD instead.
	IgnoreLastDay bool `json:"ignoreLastDay"`
}

var defaultSettings = Settings{BufferMinutes: 10, IgnoreLastDay: true}

// Rules turns the settings into what BuildChart needs.
func (s Settings) Rules() Rules {
	return Rules{Buffer: time.Duration(s.BufferMinutes) * time.Minute, IgnoreLastDay: s.IgnoreLastDay}
}

func (s *Store) Settings() (Settings, error) {
	set := defaultSettings
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'settings'`).Scan(&v)
	if err == sql.ErrNoRows {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	return set, json.Unmarshal([]byte(v), &set)
}

func (s *Store) SaveSettings(set Settings) error {
	if set.BufferMinutes < 0 || set.BufferMinutes > 120 {
		return fmt.Errorf("the buffer must be between 0 and 120 minutes")
	}
	b, _ := json.Marshal(set)
	_, err := s.db.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES ('settings', ?)`, string(b))
	return err
}

// SetDayResolved marks a single red day as dealt with. When every red day of a person is
// resolved this way, the person counts as all good.
func (s *Store) SetDayResolved(id int64, key, date string, resolved bool) error {
	if !resolved {
		_, err := s.db.Exec(`DELETE FROM day_resolutions WHERE project_id = ? AND emp_key = ? AND date = ?`, id, key, date)
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO day_resolutions(project_id, emp_key, date, resolved_at) VALUES (?,?,?,?)`, id, key, date, now())
	return err
}
