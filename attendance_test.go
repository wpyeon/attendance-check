package main

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func punches(times ...string) []Punch {
	out := make([]Punch, len(times))
	for i, t := range times {
		out[i] = Punch{Time: t}
	}
	return out
}

func TestEvaluateDay(t *testing.T) {
	cases := []struct {
		name     string
		expected float64
		in       []Punch
		buffer   time.Duration
		status   string
		hours    int
		slots    []string
	}{
		{"normal day", 8, punches("09:00:05", "13:00:25", "14:00:21", "18:00:35"), 0, StatusOK, 8, []string{"09:00:05", "13:00:25", "14:00:21", "18:00:35"}},
		{"short by minutes rounds down", 8, punches("09:01:00", "12:33:43", "13:32:42", "17:59:00"), 0, StatusShort, 7, nil},
		{"unsorted input", 8, punches("18:00:35", "09:00:05", "14:00:21", "13:00:25"), 0, StatusOK, 8, nil},
		{"overtime is fine", 8, punches("08:00:00", "12:00:00", "13:00:00", "20:00:00"), 0, StatusOK, 11, nil},
		{"part-timer meets 4h", 4, punches("09:00:00", "11:00:00", "11:30:00", "13:30:00"), 0, StatusOK, 4, nil},
		{"no lunch punches", 8, punches("09:00:00", "18:00:00"), 0, StatusErr, 9, []string{"09:00:00", "err", "err", "18:00:00"}},
		{"missing checkout", 8, punches("09:00:00", "13:00:00", "14:00:00"), 0, StatusErr, 4, []string{"09:00:00", "13:00:00", "14:00:00", "err"}},
		{"single punch", 8, punches("09:43:15"), 0, StatusErr, 0, []string{"09:43:15", "err", "err", "err"}},
		{"double tap is deduped", 8, punches("09:00:00", "13:00:00", "13:00:30", "14:00:00", "18:00:00"), 0, StatusOK, 8, nil},
		{"absent on workday", 8, nil, 0, StatusShort, 0, []string{"", "", "", ""}},
		{"rest day", 0, nil, 0, StatusOff, 0, nil},
		{"7h52m is short without a buffer", 8, punches("09:00:00", "13:00:00", "14:00:00", "17:52:00"), 0, StatusShort, 7, nil},
		{"7h52m is fine with a 10 min buffer", 8, punches("09:00:00", "13:00:00", "14:00:00", "17:52:00"), 10 * time.Minute, StatusOK, 7, nil},
		{"7h49m is short even with a 10 min buffer", 8, punches("09:00:00", "13:00:00", "14:00:00", "17:49:00"), 10 * time.Minute, StatusShort, 7, nil},
		{"half day without lunch", 4, punches("09:00:00", "13:05:00"), 0, StatusOK, 4, []string{"09:00:00", "", "", "13:05:00"}},
		{"half day left early", 4, punches("09:00:00", "12:30:00"), 0, StatusShort, 3, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EvaluateDay("2026-09-01", "", c.expected, c.in, c.buffer)
			if got.Status != c.status || got.Hours != c.hours {
				t.Fatalf("got status=%s hours=%d, want %s %d", got.Status, got.Hours, c.status, c.hours)
			}
			if c.slots != nil {
				for i := range c.slots {
					if got.Slots[i] != c.slots[i] {
						t.Fatalf("slots = %v, want %v", got.Slots, c.slots)
					}
				}
			}
		})
	}
}

func sampleCells() [][]string {
	hdr := []string{"Code", "Name", "Job Code", "Job Location", "Date", "ClockIn Time", "ClockIn Location", "Remarks"}
	row := func(code, name, date, tm string) []string {
		return []string{code, name, "HQ", "Main office", date, tm, "somewhere", ""}
	}
	return [][]string{
		{"Example Co. Contractors"},
		{"Individual Wise Attendance Report"},
		{"Date : 30/09/2026 15:52:32", "", "", "", "", "Period From: 01-09-2026 To 30-09-2026"},
		hdr,
		row("LMR", "REYES LENA MARIE", "01-09-2026", "09:00:05"),
		row("LMR", "REYES LENA MARIE", "01-09-2026", "13:00:25"),
		row("LMR", "REYES LENA MARIE", "01-09-2026", "14:00:21"),
		row("LMR", "REYES LENA MARIE", "01-09-2026", "18:00:35"),
		row("NKW", "WARDANI NADIA", "01-09-2026", "09:43:15"),
	}
}

func scheduleCells() [][]string {
	hdr := []string{"", "Short Name", "Contractor Full Name", "Branch", "Type", "Total Hours"}
	wd := []string{"", "", "", "", "", ""}
	for d := 1; d <= 30; d++ {
		hdr = append(hdr, fmt.Sprint(d))
		wd = append(wd, time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC).Weekday().String()[:3])
	}
	row := func(short, full string, day1 string) []string {
		r := []string{"", short, full, "PH", "Digital", "0"}
		var total float64
		for d := 1; d <= 30; d++ {
			code := "8"
			if d == 1 {
				code = day1
			} else if wdy := time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC).Weekday(); wdy == time.Saturday || wdy == time.Sunday {
				code = "RES"
			}
			h, _ := ExpectedFromCode(code)
			total += h
			r = append(r, code)
		}
		r[5] = fmt.Sprint(total)
		return r
	}
	return [][]string{
		{"", "Monthly Contractor Shift Schedule"},
		{"", "Year", "2026"},
		{"", "Month", "9"},
		wd,
		hdr,
		row("Lena", "Lena Marie Reyes", "8"),
		row("Nadia", "Nadia Ayu Kusuma Wardani", "8"),
		row("Grace", "Grace Lim", "O"),
	}
}

func TestParseSchedule(t *testing.T) {
	s, err := ParseSchedule(scheduleCells())
	if err != nil {
		t.Fatal(err)
	}
	if s.Period() != "2026-09" || len(s.Rows) != 3 || len(s.Rows[0].Days) != 30 || len(s.Warnings) != 0 {
		t.Fatalf("bad parse: %s rows=%d warnings=%v", s.Period(), len(s.Rows), s.Warnings)
	}
	if _, err := ParseSchedule(sampleCells()); err == nil {
		t.Fatal("an Infotech export must not parse as a schedule")
	}
}

func TestMatchNames(t *testing.T) {
	sched := []ScheduleRow{
		{FullName: "Dimas Arya Wicaksana"}, {FullName: "Marco Luis Bautista"}, {FullName: "Patricia Joy Ramos Villanueva"},
		{FullName: "Linh Chi Pham"}, {FullName: "Sari Dewi"}, {FullName: "PRIYA A/P RAJAN"},
		{FullName: "Minji Park"}, {FullName: "Seo Yeon Park"}, {FullName: "Angela Rose Mendoza"}, {FullName: "Kevin Lau"}, {FullName: "Budi Santosso"},
	}
	inf := map[string]string{
		"DAW": "WICAKSANA DIMAS ARYA", "MLB": "BAUTISTA MARCO LUIS SANTOS", "PJV": "VILLANUEVA PATRICIA JOY",
		"LCP": "PHẠM LINH CHI", "DS": "DEWIANTI SARI", "PR": "RAJAN PRIYA", "MPK": "PARK MINJI",
		"ARM": "MENDOZA ANGELA ROSE B.", "BSA": "SANTOSO BUDI",
	}
	want := map[string]int{"DAW": 0, "MLB": 1, "PJV": 2, "LCP": 3, "DS": 4, "PR": 5, "MPK": 6, "ARM": 8, "BSA": 10}
	got := MatchNames(inf, sched)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s matched row %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
}

func TestProjectLifecycle(t *testing.T) {
	inf, err := ParseInfotech(sampleCells())
	if err != nil {
		t.Fatal(err)
	}
	if inf.From.Format("2006-01-02") != "2026-09-01" || inf.To.Format("2006-01-02") != "2026-09-30" || len(inf.Rows) != 5 {
		t.Fatalf("bad parse: %+v", inf)
	}
	sch, err := ParseSchedule(scheduleCells())
	if err != nil {
		t.Fatal(err)
	}
	pc := CheckPair(inf, sch)
	if len(pc.Errors) != 0 || pc.Matched != 2 || len(pc.OnlySchedule) != 1 {
		t.Fatalf("pair check: %+v", pc)
	}

	st, err := OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.CreateProject("September", inf, "infotech.xls", sch, "schedule.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	// A second project for the same month is allowed.
	if _, err := st.CreateProject("September (redo)", inf, "infotech.xls", sch, "schedule.xlsx"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveMemo(id, "NKW", "2026-09-01", "forgot to clock out"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetResolved(id, "NKW", true); err != nil {
		t.Fatal(err)
	}
	// Replacing a file keeps memos and resolutions.
	if err := st.ReplaceFiles(id, inf, "infotech-v2.xls", nil, ""); err != nil {
		t.Fatal(err)
	}
	v, err := st.View(id)
	if err != nil {
		t.Fatal(err)
	}
	if v.Project.Infotech.Filename != "infotech-v2.xls" || v.Project.Schedule.Filename != "schedule.xlsx" {
		t.Fatalf("sources: %+v %+v", v.Project.Infotech, v.Project.Schedule)
	}
	if len(v.Dates) != 30 || len(v.Employees) != 3 {
		t.Fatalf("dates=%d employees=%d", len(v.Dates), len(v.Employees))
	}
	lena, nadia, grace := v.Employees[0], v.Employees[1], v.Employees[2]
	if lena.Code != "LMR" || lena.Days[0].Status != StatusOK || lena.Days[4].Status != StatusOff || lena.Days[4].Code != "RES" {
		t.Fatalf("Lena: %+v / %+v", lena.Days[0], lena.Days[4])
	}
	if nadia.Code != "NKW" || nadia.Status != RowResolved || nadia.Days[0].Status != StatusErr || nadia.Days[0].Memo != "forgot to clock out" {
		t.Fatalf("Nadia: %s %+v", nadia.Status, nadia.Days[0])
	}
	// The sample export runs to 30 Sep but nobody punched that day: with the default settings it's TBD, not red.
	if d := lena.Days[29]; d.Status != StatusTBD {
		t.Fatalf("last day: want tbd, got %s", d.Status)
	}
	_, strict := BuildChart(inf, sch, Rules{})
	if d := strict[0].Days[29]; d.Status != StatusShort {
		t.Fatalf("last day without IgnoreLastDay: want short, got %s", d.Status)
	}
	if grace.Missing != MissingInfotech || len(grace.Days) != 0 || grace.Status != RowNoData {
		t.Fatalf("Grace: %+v", grace)
	}
	// Resolving every one of Lena's red days one by one makes Lena all good.
	if lena.RedDays == 0 || lena.Status != RowIssue {
		t.Fatalf("Lena before: red=%d status=%s", lena.RedDays, lena.Status)
	}
	var redDates []string
	for _, d := range lena.Days {
		if d.IsRed() {
			redDates = append(redDates, d.Date)
		}
	}
	for _, date := range redDates {
		if err := st.SetDayResolved(id, "LMR", date, true); err != nil {
			t.Fatal(err)
		}
	}
	v, _ = st.View(id)
	if a := v.Employees[0]; a.Status != RowOK || a.RedDays != 0 || a.Days[1].ResolvedAt == "" {
		t.Fatalf("Lena after resolving the days: red=%d status=%s", a.RedDays, a.Status)
	}
	if err := st.SetDayResolved(id, "LMR", redDates[0], false); err != nil {
		t.Fatal(err)
	}
	if a := mustView(t, st, id).Employees[0]; a.Status != RowIssue || a.RedDays != 1 {
		t.Fatalf("Lena after unresolving one day: red=%d status=%s", a.RedDays, a.Status)
	}
	ps, _ := st.ListProjects()
	if len(ps) != 2 {
		t.Fatalf("want 2 projects, got %d", len(ps))
	}
	if err := st.DeleteProject(id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.View(id); err == nil {
		t.Fatal("deleted project still loads")
	}
}

func TestSettings(t *testing.T) {
	st, err := OpenStore(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if s, _ := st.Settings(); s.BufferMinutes != 10 || !s.IgnoreLastDay {
		t.Fatalf("default buffer = %d, want 10", s.BufferMinutes)
	}
	if err := st.SaveSettings(Settings{BufferMinutes: 15}); err != nil {
		t.Fatal(err)
	}
	if s, _ := st.Settings(); s.BufferMinutes != 15 {
		t.Fatalf("buffer = %d, want 15", s.BufferMinutes)
	}
	if st.SaveSettings(Settings{BufferMinutes: -1}) == nil {
		t.Fatal("negative buffer accepted")
	}
}

func TestLastWorkingDay(t *testing.T) {
	sch, err := ParseSchedule(scheduleCells())
	if err != nil {
		t.Fatal(err)
	}
	var dates []string
	for d := 1; d <= 30; d++ {
		dates = append(dates, fmt.Sprintf("2026-09-%02d", d))
	}
	// 30 Sep 2026 is a Wednesday: it's the last working day.
	if got := lastWorkingDay(sch, dates, "2026-09-01", "2026-09-30"); got != "2026-09-30" {
		t.Fatalf("got %s", got)
	}
	// An export pulled through Sunday 27 Sep: the last working day is Friday 25 Sep.
	if got := lastWorkingDay(sch, dates, "2026-09-01", "2026-09-27"); got != "2026-09-25" {
		t.Fatalf("got %s", got)
	}
	// Nobody works on the 30th (e.g. a public holiday): fall back to the 29th.
	for i := range sch.Rows {
		sch.Rows[i].Days[29] = "PH"
	}
	if got := lastWorkingDay(sch, dates, "2026-09-01", "2026-09-30"); got != "2026-09-29" {
		t.Fatalf("got %s", got)
	}
}

func mustView(t *testing.T, st *Store, id int64) *ProjectView {
	t.Helper()
	v, err := st.View(id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
