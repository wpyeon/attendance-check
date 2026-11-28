package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// --- Schedule Record ("Monthly Contractor Shift Schedule") parsing ---
//
// Layout (any offset is fine, cells are found by their labels):
//
//	Year   2026
//	Month  10
//	...    Thu Fri Sat ...              <- weekday row (optional, used as a sanity check)
//	Short Name | Contractor Full Name | Branch | Type | Total Hours | 1 | 2 | ... | 31
//	Lena       | Lena Marie Reyes     | HQ     | ...  | 176         | 8 | 8 | RES ...
//
// Day cells: a number is the expected hours, RES is a rest day, anything else
// (O, SICK, PH, ...) is a day off with that reason.

// Schedule day codes with special meaning.
const (
	CodeRest = "RES"
)

// ScheduleRow is one contractor's planned month.
type ScheduleRow struct {
	ShortName  string   `json:"shortName"`
	FullName   string   `json:"fullName"`
	Branch     string   `json:"branch"`
	Type       string   `json:"type"`
	TotalHours float64  `json:"totalHours"`
	Days       []string `json:"days"` // index 0 = day 1; "" when the cell is blank
}

type Schedule struct {
	Year     int
	Month    time.Month
	Rows     []ScheduleRow
	Warnings []string
}

func (s *Schedule) Period() string { return fmt.Sprintf("%04d-%02d", s.Year, int(s.Month)) }

func (s *Schedule) DaysInMonth() int {
	return time.Date(s.Year, s.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// ExpectedFromCode turns a schedule cell into expected hours.
// ok is false when the code is neither a number nor text we can treat as a day off (i.e. blank).
func ExpectedFromCode(code string) (hours float64, ok bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return 0, false
	}
	if h, err := strconv.ParseFloat(code, 64); err == nil {
		return h, h >= 0 && h <= 24
	}
	return 0, true // RES, O, SICK, PH, ...
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func parseMonthValue(s string) (time.Month, bool) {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 1 && n <= 12 {
		return time.Month(n), true
	}
	for _, layout := range []string{"January", "Jan"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.Month(), true
		}
	}
	return 0, false
}

// looksLikeSchedule reports whether the cells contain the schedule header row.
func scheduleHeader(cells [][]string) (rowIdx int, col map[string]int) {
	for r, row := range cells {
		col = map[string]int{}
		for i, c := range row {
			if c != "" {
				col[norm(c)] = i
			}
		}
		_, short := col["short name"]
		_, full := col["contractor full name"]
		if !full {
			_, full = col["full name"]
		}
		if short && full {
			return r, col
		}
	}
	return -1, nil
}

func ParseSchedule(cells [][]string) (*Schedule, error) {
	hdr, col := scheduleHeader(cells)
	if hdr < 0 {
		return nil, fmt.Errorf("this doesn't look like a Schedule Record: no header row with \"Short Name\" and \"Contractor Full Name\"")
	}
	s := &Schedule{}

	// Year and Month are label/value pairs above the header.
	for _, row := range cells[:hdr] {
		for i, c := range row {
			switch norm(c) {
			case "year":
				if y, err := strconv.Atoi(cell(row, i+1)); err == nil && y > 2000 && y < 2100 {
					s.Year = y
				}
			case "month":
				if m, ok := parseMonthValue(cell(row, i+1)); ok {
					s.Month = m
				}
			}
		}
	}
	if s.Year == 0 || s.Month == 0 {
		return nil, fmt.Errorf("couldn't find the Year and Month at the top of the Schedule Record")
	}

	fullCol, ok := col["contractor full name"]
	if !ok {
		fullCol = col["full name"]
	}
	shortCol := col["short name"]
	branchCol, hasBranch := col["branch"]
	typeCol, hasType := col["type"]
	totalCol, hasTotal := col["total hours"]

	// Day columns: header cells holding 1..31.
	dayCol := map[int]int{} // day -> column
	for i, c := range cells[hdr] {
		if d, err := strconv.Atoi(strings.TrimSpace(c)); err == nil && d >= 1 && d <= 31 && i > fullCol {
			if _, dup := dayCol[d]; !dup {
				dayCol[d] = i
			}
		}
	}
	n := s.DaysInMonth()
	for d := 1; d <= n; d++ {
		if _, ok := dayCol[d]; !ok {
			return nil, fmt.Errorf("the Schedule Record has no column for day %d of %s", d, time.Date(s.Year, s.Month, 1, 0, 0, 0, 0, time.UTC).Format("January 2006"))
		}
	}
	if _, extra := dayCol[n+1]; extra {
		s.Warnings = append(s.Warnings, fmt.Sprintf("The sheet has a column for day %d, but %s only has %d days. It was ignored.", n+1, time.Date(s.Year, s.Month, 1, 0, 0, 0, 0, time.UTC).Format("January"), n))
	}

	// Sanity check: the weekday row above the header should agree with Year/Month.
	if hdr > 0 {
		wrow := cells[hdr-1]
		if lbl := cell(wrow, dayCol[1]); lbl != "" {
			want := time.Date(s.Year, s.Month, 1, 0, 0, 0, 0, time.UTC).Weekday().String()[:3]
			if !strings.EqualFold(lbl[:min(3, len(lbl))], want) {
				s.Warnings = append(s.Warnings, fmt.Sprintf("Day 1 is labelled %q in the sheet, but %s 1 is a %s. Check the Year and Month cells.", lbl, s.Month, want))
			}
		}
	}

	var blank, badTotal []string
	for _, row := range cells[hdr+1:] {
		full := cell(row, fullCol)
		if full == "" {
			continue
		}
		sr := ScheduleRow{ShortName: cell(row, shortCol), FullName: full, Days: make([]string, n)}
		if hasBranch {
			sr.Branch = cell(row, branchCol)
		}
		if hasType {
			sr.Type = cell(row, typeCol)
		}
		var sum float64
		blanks := 0
		for d := 1; d <= n; d++ {
			code := strings.ToUpper(cell(row, dayCol[d]))
			sr.Days[d-1] = code
			h, ok := ExpectedFromCode(code)
			if !ok {
				blanks++
			}
			sum += h
		}
		if blanks > 0 {
			blank = append(blank, sr.FullName)
		}
		if hasTotal {
			if t, err := strconv.ParseFloat(cell(row, totalCol), 64); err == nil {
				sr.TotalHours = t
				if t != sum {
					badTotal = append(badTotal, fmt.Sprintf("%s (sheet %g, days add up to %g)", sr.FullName, t, sum))
				}
			}
		} else {
			sr.TotalHours = sum
		}
		s.Rows = append(s.Rows, sr)
	}
	if len(s.Rows) == 0 {
		return nil, fmt.Errorf("the Schedule Record has no contractors under the header row")
	}
	if len(blank) > 0 {
		s.Warnings = append(s.Warnings, fmt.Sprintf("Blank days (treated as 0 hours) for: %s", strings.Join(blank, ", ")))
	}
	if len(badTotal) > 0 {
		s.Warnings = append(s.Warnings, "Total Hours doesn't match the days for: "+strings.Join(badTotal, "; "))
	}
	return s, nil
}
