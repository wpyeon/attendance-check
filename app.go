package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// App is the API exposed to the frontend.
type App struct {
	ctx   context.Context
	store *Store
}

func NewApp() *App { return &App{} }

func dataDir() (string, error) {
	base, err := os.UserConfigDir() // %APPDATA% on Windows, ~/Library/Application Support on macOS
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "AttendanceCheck")
	return dir, os.MkdirAll(dir, 0o755)
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	path := os.Getenv("ATTENDANCE_DB") // override for development/testing
	if path == "" {
		dir, err := dataDir()
		if err != nil {
			panic(err)
		}
		path = filepath.Join(dir, "attendance.db")
	}
	st, err := OpenStore(path)
	if err != nil {
		panic(err)
	}
	a.store = st
}

func (a *App) shutdown(ctx context.Context) {
	if a.store != nil {
		a.store.Close()
	}
}

// --- Uploaded files ---

// Sheet is one worksheet read by the frontend (SheetJS), every cell as text.
type Sheet struct {
	Name  string     `json:"name"`
	Cells [][]string `json:"cells"`
}

type UploadFile struct {
	Filename string  `json:"filename"`
	Sheets   []Sheet `json:"sheets"`
}

// FileCheck is what we learned about one uploaded file.
type FileCheck struct {
	Kind     string   `json:"kind"` // what the file looks like: infotech | schedule | unknown
	Period   string   `json:"period"`
	Summary  string   `json:"summary"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

type parsedFile struct {
	check FileCheck
	inf   *InfotechExport
	sch   *Schedule
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// parseUpload works out which kind of file this is and parses it.
// want is the box it was dropped into; a file of the other kind is reported as an error.
func parseUpload(f *UploadFile, want string) parsedFile {
	pf := parsedFile{check: FileCheck{Kind: "unknown", Errors: []string{}, Warnings: []string{}}}
	var firstErr error
	for _, sh := range f.Sheets {
		if hdr, _ := scheduleHeader(sh.Cells); hdr >= 0 {
			pf.check.Kind = KindSchedule
			sch, err := ParseSchedule(sh.Cells)
			if err != nil {
				firstErr = err
				break
			}
			pf.sch = sch
			pf.check.Period = sch.Period()
			pf.check.Summary = fmt.Sprintf("%s · %s", monthName(sch.Year, sch.Month), plural(len(sch.Rows), "contractor", "contractors"))
			pf.check.Warnings = append(pf.check.Warnings, sch.Warnings...)
			break
		}
		if looksLikeInfotech(sh.Cells) {
			pf.check.Kind = KindInfotech
			inf, err := ParseInfotech(sh.Cells)
			if err != nil {
				firstErr = err
				break
			}
			pf.inf = inf
			pf.check.Period = inf.From.Format("2006-01")
			people := len(infotechPeople(inf))
			pf.check.Summary = fmt.Sprintf("%s · %s · %s", monthName(inf.From.Year(), inf.From.Month()),
				plural(people, "person", "people"), plural(len(inf.Rows), "punch", "punches"))
			if inf.Skipped > 0 {
				pf.check.Warnings = append(pf.check.Warnings, fmt.Sprintf("%s had an unreadable date and were skipped.", plural(inf.Skipped, "row", "rows")))
			}
			if inf.From.Day() != 1 || inf.To.AddDate(0, 0, 1).Day() != 1 {
				pf.check.Warnings = append(pf.check.Warnings, fmt.Sprintf("Only covers %s to %s. Days outside that won't be checked.",
					inf.From.Format("2 Jan"), inf.To.Format("2 Jan")))
			}
			break
		}
	}

	switch {
	case pf.check.Kind == "unknown":
		pf.check.Errors = append(pf.check.Errors, "This doesn't look like an Infotech export or a Schedule Record.")
	case pf.check.Kind != want:
		other := map[string]string{KindInfotech: "an Infotech export", KindSchedule: "a Schedule Record"}[pf.check.Kind]
		pf.check.Errors = append(pf.check.Errors, fmt.Sprintf("This is %s. It belongs in the other box.", other))
	case firstErr != nil:
		msg := firstErr.Error()
		pf.check.Errors = append(pf.check.Errors, strings.ToUpper(msg[:1])+msg[1:]+".")
	}
	return pf
}

func looksLikeInfotech(cells [][]string) bool {
	for _, row := range cells {
		if len(row) > 0 && strings.EqualFold(strings.TrimSpace(row[0]), "Code") {
			for _, c := range row {
				if norm(c) == "clockin time" {
					return true
				}
			}
		}
	}
	return false
}

// --- Validation and projects ---

type ValidateRequest struct {
	ProjectID int64       `json:"projectId"` // 0 when creating; otherwise missing files come from this project
	Infotech  *UploadFile `json:"infotech"`
	Schedule  *UploadFile `json:"schedule"`
}

type ValidateResult struct {
	Infotech *FileCheck `json:"infotech"` // nil when no new file was given
	Schedule *FileCheck `json:"schedule"`
	Pair     *PairCheck `json:"pair"` // nil until both files are known
	Ready    bool       `json:"ready"`
}

type validated struct {
	res ValidateResult
	inf *InfotechExport // the new file, if one was given and parsed
	sch *Schedule
}

func (a *App) validate(req ValidateRequest) (validated, error) {
	var v validated
	ok := true
	var inf, sch = (*InfotechExport)(nil), (*Schedule)(nil)
	if req.Infotech != nil {
		pf := parseUpload(req.Infotech, KindInfotech)
		v.res.Infotech, v.inf, inf = &pf.check, pf.inf, pf.inf
		ok = ok && len(pf.check.Errors) == 0
	} else if req.ProjectID > 0 {
		var err error
		if inf, err = a.store.LoadInfotech(req.ProjectID); err != nil {
			return v, err
		}
	}
	if req.Schedule != nil {
		pf := parseUpload(req.Schedule, KindSchedule)
		v.res.Schedule, v.sch, sch = &pf.check, pf.sch, pf.sch
		ok = ok && len(pf.check.Errors) == 0
	} else if req.ProjectID > 0 {
		var err error
		if sch, err = a.store.LoadSchedule(req.ProjectID); err != nil {
			return v, err
		}
	}
	if inf != nil && sch != nil {
		pc := CheckPair(inf, sch)
		v.res.Pair = &pc
		ok = ok && len(pc.Errors) == 0
	} else {
		ok = false
	}
	changed := req.Infotech != nil || req.Schedule != nil
	v.res.Ready = ok && changed
	return v, nil
}

// Validate checks the files picked so far without saving anything.
func (a *App) Validate(req ValidateRequest) (ValidateResult, error) {
	v, err := a.validate(req)
	return v.res, err
}

// CreateProject validates both files again and saves them as a new project.
func (a *App) CreateProject(name string, infotech, schedule UploadFile) (*ProjectInfo, error) {
	v, err := a.validate(ValidateRequest{Infotech: &infotech, Schedule: &schedule})
	if err != nil {
		return nil, err
	}
	if !v.res.Ready {
		return nil, fmt.Errorf("the files didn't pass the checks")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = monthName(v.sch.Year, v.sch.Month)
	}
	id, err := a.store.CreateProject(name, v.inf, infotech.Filename, v.sch, schedule.Filename)
	if err != nil {
		return nil, err
	}
	return a.store.Project(id)
}

// ReplaceFiles swaps one or both files of a project. Memos and resolutions are kept.
func (a *App) ReplaceFiles(req ValidateRequest) (*ProjectInfo, error) {
	if req.ProjectID == 0 {
		return nil, fmt.Errorf("no project given")
	}
	v, err := a.validate(req)
	if err != nil {
		return nil, err
	}
	if !v.res.Ready {
		return nil, fmt.Errorf("the files didn't pass the checks")
	}
	var infName, schName string
	if req.Infotech != nil {
		infName = req.Infotech.Filename
	}
	if req.Schedule != nil {
		schName = req.Schedule.Filename
	}
	if err := a.store.ReplaceFiles(req.ProjectID, v.inf, infName, v.sch, schName); err != nil {
		return nil, err
	}
	return a.store.Project(req.ProjectID)
}

func (a *App) LatestProject() (*ProjectInfo, error)      { return a.store.LatestProject() }
func (a *App) ListProjects() ([]ProjectInfo, error)      { return a.store.ListProjects() }
func (a *App) GetProject(id int64) (*ProjectView, error) { return a.store.View(id) }
func (a *App) DeleteProject(id int64) error              { return a.store.DeleteProject(id) }
func (a *App) SaveMemo(id int64, key, date, text string) error {
	return a.store.SaveMemo(id, key, date, text)
}
func (a *App) SetResolved(id int64, key string, r bool) error { return a.store.SetResolved(id, key, r) }
func (a *App) RenameProject(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("the name can't be empty")
	}
	return a.store.RenameProject(id, name)
}

func (a *App) GetSettings() (Settings, error)  { return a.store.Settings() }
func (a *App) SaveSettings(set Settings) error { return a.store.SaveSettings(set) }

func (a *App) SetDayResolved(id int64, key, date string, r bool) error {
	return a.store.SetDayResolved(id, key, date, r)
}

// Version is the release this build came from ("dev" for local builds).
func (a *App) Version() string { return version }
