package main

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	unorm "golang.org/x/text/unicode/norm"
)

// Infotech writes names as "SURNAME GIVEN NAMES" in capitals, the schedule as
// "Given Names Surname", and either side may drop or add a middle name. So we
// compare names as sets of words, ignoring order, case and accents.

var stripAccents = transform.Chain(unorm.NFD, runes.Remove(runes.In(unicode.Mn)), unorm.NFC)

func nameTokens(name string) []string {
	s, _, err := transform.String(stripAccents, strings.ToLower(name))
	if err != nil {
		s = strings.ToLower(name)
	}
	s = strings.ReplaceAll(s, "đ", "d")
	f := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := f[:0]
	for _, t := range f {
		if len(t) > 1 { // drop initials like "B." and the "a/p" in Malaysian names
			out = append(out, t)
		}
	}
	return out
}

func tokenMatch(a, b string) bool {
	if a == b {
		return true
	}
	// "Dewi" vs "DEWIANTI": one side shortened a word.
	if len(a) >= 4 && len(b) >= 4 && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) {
		return true
	}
	// "Santosso" vs "SANTOSO": a one-letter typo in a longer word.
	return len(a) >= 5 && len(b) >= 5 && editDistance(a, b) <= 1
}

func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(y)]
}

// nameScore returns how many words two names share, and whether that's enough to call them the same person:
// at least two shared words, or every word of a one-word name.
func nameScore(a, b []string) (int, bool) {
	used := make([]bool, len(b))
	n := 0
	for _, x := range a {
		for j, y := range b {
			if !used[j] && tokenMatch(x, y) {
				used[j] = true
				n++
				break
			}
		}
	}
	short := min(len(a), len(b))
	return n, n >= 2 || (short == 1 && n == 1)
}

// MatchNames pairs Infotech people (code -> name) with schedule rows (by index).
// Each side is used at most once; the strongest matches are taken first.
func MatchNames(infotech map[string]string, schedule []ScheduleRow) map[string]int {
	type cand struct {
		code  string
		row   int
		score int
		ratio float64
	}
	var cands []cand
	for code, name := range infotech {
		a := nameTokens(name)
		for i, r := range schedule {
			b := nameTokens(r.FullName)
			n, ok := nameScore(a, b)
			if ok {
				cands = append(cands, cand{code, i, n, float64(n) / float64(max(len(a), len(b)))})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		if cands[i].ratio != cands[j].ratio {
			return cands[i].ratio > cands[j].ratio
		}
		if cands[i].code != cands[j].code {
			return cands[i].code < cands[j].code
		}
		return cands[i].row < cands[j].row
	})
	out := map[string]int{}
	taken := map[int]bool{}
	for _, c := range cands {
		if _, done := out[c.code]; done || taken[c.row] {
			continue
		}
		out[c.code] = c.row
		taken[c.row] = true
	}
	return out
}
