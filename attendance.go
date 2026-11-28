package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Day statuses.
const (
	StatusOK    = "ok"    // worked hours meet expected hours
	StatusShort = "short" // fewer hours than expected (including no punches on a workday)
	StatusErr   = "err"   // punch count is not exactly 4, so the day can't be trusted
	StatusOff   = "off"   // nothing expected, nothing punched (rest day or day off in the schedule)
	StatusNone  = "none"  // can't be judged: no schedule for this person, or outside the Infotech period
	StatusTBD   = "tbd"   // last day of the export, not complete yet: would be red, but may still be filled in
)

// halfDayMax: on days scheduled for this many hours or fewer, a plain in/out (no lunch) is complete.
const halfDayMax = 4

// Employee row statuses.
const (
	RowOK       = "ok"       // every day was fine from the start
	RowIssue    = "issue"    // at least one day is red and not yet resolved
	RowResolved = "resolved" // had red days, HR marked it resolved
	RowNoData   = "nodata"   // scheduled, but not in the Infotech export at all
)

// dedupeWindow: punches closer than this to the previous one are treated as accidental double taps.
const dedupeWindow = 2 * time.Minute

const slotErr = "err"

// Punch is one clock event from the Infotech export.
type Punch struct {
	Time   string `json:"time"` // HH:MM:SS
	Remark string `json:"remark"`
}

// DayResult is one cell of the attendance chart.
type DayResult struct {
	Date     string   `json:"date"` // YYYY-MM-DD
	Code     string   `json:"code"` // schedule cell: "8", "4", "RES", "O", "SICK", "PH", ... ("" if unknown)
	Expected float64  `json:"expected"`
	Hours    int      `json:"hours"` // worked hours rounded down
	Minutes  int      `json:"minutes"`
	Status   string   `json:"status"`
	Slots    []string `json:"slots"`    // check in, lunch out, lunch in, check out ("" = none, "err" = missing)
	Punches  []Punch  `json:"punches"`  // every punch after de-duplication
	Dropped  int      `json:"dropped"`  // number of duplicate punches removed
	Buffered bool     `json:"buffered"` // short of the schedule, but within the buffer, so counted as OK
	// ResolvedAt is set when HR resolved this red day on its own; it then no longer makes the person red.
	ResolvedAt string `json:"resolvedAt"`
	Memo       string `json:"memo"`
}

func parseClock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04:05", strings.TrimSpace(s))
	if err != nil {
		t, err = time.Parse("15:04", strings.TrimSpace(s))
		if err != nil {
			return 0, err
		}
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second, nil
}

// EvaluateDay turns a day's raw punches into a chart cell.
//
// Rules:
//   - Exactly 4 punches: (lunch out - check in) + (check out - lunch in).
//   - Any other non-zero count: status "err"; missing slots show "err" and count as zero.
//     Hours are summed over complete in/out pairs (2 punches = in/out with no lunch).
//   - 2 punches on a half day (expected <= 4h) are a complete in/out with no lunch.
//   - No punches: 0 hours; red if hours were expected, otherwise "off".
//   - Only shortfalls are red; working more than expected is fine.
//   - buffer forgives a small shortfall: worked time + buffer >= expected is OK.
func EvaluateDay(date, code string, expected float64, raw []Punch, buffer time.Duration) DayResult {
	type tp struct {
		d time.Duration
		p Punch
	}
	var parsed []tp
	for _, p := range raw {
		d, err := parseClock(p.Time)
		if err != nil {
			continue
		}
		parsed = append(parsed, tp{d, p})
	}
	sort.SliceStable(parsed, func(i, j int) bool { return parsed[i].d < parsed[j].d })

	var kept []tp
	dropped := 0
	for _, x := range parsed {
		if len(kept) > 0 && x.d-kept[len(kept)-1].d < dedupeWindow {
			dropped++
			continue
		}
		kept = append(kept, x)
	}

	res := DayResult{Date: date, Code: code, Expected: expected, Dropped: dropped, Slots: make([]string, 4), Punches: []Punch{}}
	for _, k := range kept {
		res.Punches = append(res.Punches, k.p)
	}

	n := len(kept)
	var worked time.Duration
	for i := 0; i+1 < n && i < 4; i += 2 {
		worked += kept[i+1].d - kept[i].d
	}
	res.Minutes = int(worked / time.Minute)
	res.Hours = int(worked / time.Hour)

	switch {
	case n == 0:
		if expected > 0 {
			res.Status = StatusShort
		} else {
			res.Status = StatusOff
		}
	case n == 4 || (n == 2 && expected > 0 && expected <= halfDayMax):
		if n == 4 {
			for i := range 4 {
				res.Slots[i] = kept[i].p.Time
			}
		} else {
			res.Slots[0], res.Slots[3] = kept[0].p.Time, kept[1].p.Time
		}
		need := time.Duration(expected * float64(time.Hour))
		if worked >= need {
			res.Status = StatusOK
		} else if worked+buffer >= need {
			res.Status = StatusOK
			res.Buffered = true
		} else {
			res.Status = StatusShort
		}
	default:
		res.Status = StatusErr
		for i := range res.Slots {
			res.Slots[i] = slotErr
		}
		if n == 2 {
			// Clocked in and out but skipped both lunch punches.
			res.Slots[0], res.Slots[3] = kept[0].p.Time, kept[1].p.Time
		} else {
			for i := 0; i < n && i < 4; i++ {
				res.Slots[i] = kept[i].p.Time
			}
		}
	}
	return res
}

// IsRed reports whether a day needs attention.
func (d DayResult) IsRed() bool { return d.Status == StatusShort || d.Status == StatusErr }

// --- Infotech export parsing ---

// InfotechRow is one punch row from the export.
type InfotechRow struct {
	Code     string
	Name     string
	Location string // "Job Code" column, e.g. HQ / BR2
	Date     string // YYYY-MM-DD
	Time     string
	Remark   string
}

// InfotechExport is a parsed Infotech "Individual Wise Attendance Report".
type InfotechExport struct {
	From, To time.Time
	Rows     []InfotechRow
	Skipped  int // rows with a code but an unreadable date
}

var periodRe = regexp.MustCompile(`Period From:\s*(\d{2}-\d{2}-\d{4})\s*To\s*(\d{2}-\d{2}-\d{4})`)

func parseDMY(s string) (time.Time, error) {
	return time.Parse("02-01-2006", strings.TrimSpace(s))
}

// ParseInfotech reads the sheet cells (as strings) of an Infotech export.
func ParseInfotech(cells [][]string) (*InfotechExport, error) {
	exp := &InfotechExport{}
	col := map[string]int{}
	headerFound := false
	for _, row := range cells {
		if !headerFound {
			for _, c := range row {
				if m := periodRe.FindStringSubmatch(c); m != nil {
					from, err1 := parseDMY(m[1])
					to, err2 := parseDMY(m[2])
					if err1 == nil && err2 == nil {
						exp.From, exp.To = from, to
					}
				}
			}
			if len(row) > 0 && strings.EqualFold(strings.TrimSpace(row[0]), "Code") {
				for i, c := range row {
					col[strings.ToLower(strings.TrimSpace(c))] = i
				}
				for _, need := range []string{"code", "name", "date", "clockin time"} {
					if _, ok := col[need]; !ok {
						return nil, fmt.Errorf("this doesn't look like an Infotech export: missing %q column", need)
					}
				}
				headerFound = true
			}
			continue
		}
		get := func(name string) string {
			i, ok := col[name]
			if !ok || i >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[i])
		}
		code := get("code")
		if code == "" {
			continue
		}
		d, err := parseDMY(get("date"))
		if err != nil {
			exp.Skipped++
			continue
		}
		exp.Rows = append(exp.Rows, InfotechRow{
			Code:     code,
			Name:     get("name"),
			Location: get("job code"),
			Date:     d.Format("2006-01-02"),
			Time:     get("clockin time"),
			Remark:   get("remarks"),
		})
	}
	if !headerFound {
		return nil, fmt.Errorf("this doesn't look like an Infotech export: no header row starting with \"Code\"")
	}
	if len(exp.Rows) == 0 {
		return nil, fmt.Errorf("the file has no attendance rows")
	}
	if exp.From.IsZero() {
		// Fall back to the whole month of the first punch.
		d, _ := time.Parse("2006-01-02", exp.Rows[0].Date)
		exp.From = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		exp.To = exp.From.AddDate(0, 1, -1)
	}
	if exp.From.Year() != exp.To.Year() || exp.From.Month() != exp.To.Month() {
		return nil, fmt.Errorf("the export covers %s to %s; export one month at a time",
			exp.From.Format("2 Jan 2006"), exp.To.Format("2 Jan 2006"))
	}
	return exp, nil
}
