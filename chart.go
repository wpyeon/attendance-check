package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Why a person is only in one of the two files.
const (
	MissingSchedule = "schedule" // has punches but no row in the Schedule Record
	MissingInfotech = "infotech" // scheduled but never appears in the Infotech export
)

type EmployeeRow struct {
	Key            string      `json:"key"`  // stable id for memos/resolutions: Infotech code, or "S:" + schedule name
	Code           string      `json:"code"` // Infotech code ("" if not in Infotech)
	Name           string      `json:"name"`
	ShortName      string      `json:"shortName"`
	Branch         string      `json:"branch"`
	InfotechName   string      `json:"infotechName"`
	ScheduledHours float64     `json:"scheduledHours"`
	Missing        string      `json:"missing"`
	Status         string      `json:"status"`
	RedDays        int         `json:"redDays"`
	ResolvedAt     string      `json:"resolvedAt"`
	Days           []DayResult `json:"days"`
}

type infotechPerson struct{ code, name, location string }

func infotechPeople(inf *InfotechExport) []infotechPerson {
	seen := map[string]bool{}
	var out []infotechPerson
	for _, r := range inf.Rows {
		if !seen[r.Code] {
			seen[r.Code] = true
			out = append(out, infotechPerson{r.Code, r.Name, r.Location})
		}
	}
	return out
}

func matchFiles(inf *InfotechExport, sch *Schedule) (people []infotechPerson, codeToRow map[string]int) {
	people = infotechPeople(inf)
	names := map[string]string{}
	for _, p := range people {
		names[p.code] = p.name
	}
	return people, MatchNames(names, sch.Rows)
}

// BuildChart lays out one row per person and one cell per day of the schedule's month.
// Order: scheduled people found in Infotech (schedule order), people only Infotech knows,
// then scheduled people with no Infotech data (no day cells).
// Rules are the adjustable parts of the checking (see Settings).
type Rules struct {
	Buffer        time.Duration // forgive a shortfall this small
	IgnoreLastDay bool          // a red last working day of the export shows as TBD
}

// lastWorkingDay is the last date in the export on which anyone was scheduled to work.
// The export is pulled on that day, so its punches may still be incomplete.
// Falls back to the export's last date when the schedule has no working day in range.
func lastWorkingDay(sch *Schedule, dates []string, from, to string) string {
	for i := len(dates) - 1; i >= 0; i-- {
		if dates[i] > to || dates[i] < from {
			continue
		}
		for _, r := range sch.Rows {
			if h, _ := ExpectedFromCode(r.Days[i]); h > 0 {
				return dates[i]
			}
		}
	}
	return to
}

func BuildChart(inf *InfotechExport, sch *Schedule, rules Rules) ([]string, []EmployeeRow) {
	buffer := rules.Buffer
	people, codeToRow := matchFiles(inf, sch)
	rowToPerson := map[int]infotechPerson{}
	for _, p := range people {
		if r, ok := codeToRow[p.code]; ok {
			rowToPerson[r] = p
		}
	}

	punches := map[string]map[string][]Punch{}
	for _, r := range inf.Rows {
		if punches[r.Code] == nil {
			punches[r.Code] = map[string][]Punch{}
		}
		punches[r.Code][r.Date] = append(punches[r.Code][r.Date], Punch{Time: r.Time, Remark: r.Remark})
	}

	first := time.Date(sch.Year, sch.Month, 1, 0, 0, 0, 0, time.UTC)
	var dates []string
	for d := first; d.Month() == sch.Month; d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format("2006-01-02"))
	}
	infFrom, infTo := inf.From.Format("2006-01-02"), inf.To.Format("2006-01-02")
	covered := func(date string) bool { return date >= infFrom && date <= infTo }
	tbdDay := ""
	if rules.IgnoreLastDay {
		tbdDay = lastWorkingDay(sch, dates, infFrom, infTo)
	}

	evaluate := func(e *EmployeeRow, days []string, code string) {
		for i, date := range dates {
			var day DayResult
			p := punches[code][date]
			switch {
			case days == nil: // not in the schedule: show what was punched, but don't judge hours
				day = EvaluateDay(date, "", 0, p, buffer)
				if day.Status != StatusErr {
					day.Status = StatusNone
				}
			case !covered(date):
				exp, _ := ExpectedFromCode(days[i])
				day = EvaluateDay(date, days[i], exp, nil, buffer)
				day.Status = StatusNone
			default:
				exp, _ := ExpectedFromCode(days[i])
				day = EvaluateDay(date, days[i], exp, p, buffer)
			}
			if date == tbdDay && day.IsRed() {
				day.Status = StatusTBD
			}
			if day.IsRed() {
				e.RedDays++
			}
			e.Days = append(e.Days, day)
		}
	}

	var rows, absent []EmployeeRow
	for i, sr := range sch.Rows {
		e := EmployeeRow{Name: sr.FullName, ShortName: strings.TrimSpace(sr.ShortName), Branch: sr.Branch, ScheduledHours: sr.TotalHours, Days: []DayResult{}}
		p, ok := rowToPerson[i]
		if !ok {
			// No Infotech data at all: listed at the bottom with no day cells, nothing to judge.
			e.Key, e.Missing = "S:"+norm(sr.FullName), MissingInfotech
			absent = append(absent, e)
			continue
		}
		e.Key, e.Code, e.InfotechName = p.code, p.code, p.name
		evaluate(&e, sr.Days, e.Code)
		rows = append(rows, e)
	}

	var extra []EmployeeRow
	for _, p := range people {
		if _, ok := codeToRow[p.code]; ok {
			continue
		}
		e := EmployeeRow{Key: p.code, Code: p.code, Name: p.name, InfotechName: p.name, Branch: p.location, Missing: MissingSchedule}
		evaluate(&e, nil, p.code)
		extra = append(extra, e)
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i].Name < extra[j].Name })
	return dates, append(append(rows, extra...), absent...)
}

// PairCheck is the result of checking an Infotech export and a Schedule Record against each other.
type PairCheck struct {
	Errors       []string `json:"errors"`
	Warnings     []string `json:"warnings"`
	Matched      int      `json:"matched"`
	OnlyInfotech []string `json:"onlyInfotech"` // names in Infotech with no schedule row
	OnlySchedule []string `json:"onlySchedule"` // scheduled names with no punches at all
}

func monthName(y int, m time.Month) string {
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
}

func CheckPair(inf *InfotechExport, sch *Schedule) PairCheck {
	pc := PairCheck{Errors: []string{}, Warnings: []string{}, OnlyInfotech: []string{}, OnlySchedule: []string{}}
	if inf.From.Year() != sch.Year || inf.From.Month() != sch.Month {
		pc.Errors = append(pc.Errors, fmt.Sprintf("The months don't match: the Infotech export is for %s but the Schedule Record is for %s.",
			monthName(inf.From.Year(), inf.From.Month()), monthName(sch.Year, sch.Month)))
	}
	people, codeToRow := matchFiles(inf, sch)
	pc.Matched = len(codeToRow)
	taken := map[int]bool{}
	for _, p := range people {
		if r, ok := codeToRow[p.code]; ok {
			taken[r] = true
		} else {
			pc.OnlyInfotech = append(pc.OnlyInfotech, fmt.Sprintf("%s (%s)", p.name, p.code))
		}
	}
	for i, r := range sch.Rows {
		if !taken[i] {
			pc.OnlySchedule = append(pc.OnlySchedule, r.FullName)
		}
	}
	if pc.Matched == 0 && len(pc.Errors) == 0 {
		pc.Errors = append(pc.Errors, "No names in the two files match. Are they from the same team?")
	}
	if len(pc.OnlyInfotech) > 0 {
		pc.Warnings = append(pc.Warnings, fmt.Sprintf("%d in Infotech but not in the schedule: %s", len(pc.OnlyInfotech), strings.Join(pc.OnlyInfotech, ", ")))
	}
	if len(pc.OnlySchedule) > 0 {
		pc.Warnings = append(pc.Warnings, fmt.Sprintf("%d scheduled but not in Infotech: %s", len(pc.OnlySchedule), strings.Join(pc.OnlySchedule, ", ")))
	}
	return pc
}
