package app

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	word    = regexp.MustCompile(`[\p{L}\d]+`)
	breaks  = regexp.MustCompile(`([.!?]["”’)]?)\s+|\n+`)
	short   = regexp.MustCompile(`(?:\b(?:Mr|Mrs|Ms|Dr|St|No|vs|etc|approx|ca|e\.g|i\.e|c|Inc|Ltd|Jan|Feb|Aug|Sept|Oct|Nov|Dec)|\b\p{Lu})\.$`)
	common  = map[string]bool{}
	errands = map[string]bool{}
)

func init() {
	for _, w := range strings.Fields("about after all also and any are because been before being but can could did does for from had has have her him his how into its just like may more most much not now one only other our out over she should some such than that the their them then there these they this those through too two under very was way were what when where which while who why will with would you your") {
		common[w] = true
	}
	for _, w := range strings.Fields("compare create deck explain give make overview present presentation report show slide slides summarise summarize table write me us want need please short brief") {
		errands[w] = true
	}
}

// stems reduces a text to comparable words and counts them.
func stems(s string) map[string]int {
	out := map[string]int{}
	for _, w := range word.FindAllString(strings.ToLower(s), -1) {
		if len(w) < 3 || common[w] {
			continue
		}
		for _, e := range []string{"ing", "ies", "es", "ed", "s", "y", "e"} {
			if t, ok := strings.CutSuffix(w, e); ok && len(t) > 3 {
				w = t
				break
			}
		}
		out[w]++
	}
	return out
}

// subject turns “Make a report about heat pumps” into words worth looking up.
func subject(goal string) string {
	first, _, _ := strings.Cut(goal, "\n")
	out := []string{}
	for _, w := range word.FindAllString(first, -1) {
		l := strings.ToLower(w)
		if !common[l] && !errands[l] && (len(l) > 2 || strings.ToUpper(w) == w) && len(out) < 8 {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// sentences splits a text and drops headings, menus and fragments.
func sentences(s string) []string {
	out, last := []string{}, 0
	add := func(t string) {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "-*#>| "))
		if n := utf8.RuneCountInString(t); n < 35 || n > 420 || !strings.ContainsAny(t[len(t)-1:], ".!?\"”)") || strings.Count(t, " ") < 5 {
			if r, _ := utf8.DecodeLastRuneInString(t); r != '”' || n < 35 || n > 420 {
				return
			}
		}
		out = append(out, strings.Join(strings.Fields(t), " "))
	}
	for _, m := range breaks.FindAllStringSubmatchIndex(s, -1) {
		if m[2] >= 0 { // a full stop, unless it belongs to a short form or a lower-case word follows
			next, _ := utf8.DecodeRuneInString(s[m[1]:])
			if unicode.IsLower(next) || short.MatchString(s[last:m[3]]) {
				continue
			}
			add(s[last:m[3]])
		} else {
			add(s[last:m[0]])
		}
		last = m[1]
	}
	add(s[last:])
	return out
}

// Key returns the n sentences that say most about the goal, in their original order.
func Key(text, goal string, n, limit int) []string {
	ss := sentences(text)
	want, freq := stems(goal), stems(text)
	type hit struct {
		i int
		v float64
	}
	hs := []hit{}
	seen := map[string]bool{}
	for i, s := range ss {
		if utf8.RuneCountInString(s) > limit || seen[s] {
			continue
		}
		seen[s] = true
		v, k := 0.0, 0
		for w := range stems(s) {
			if want[w] > 0 {
				v += 3
			}
			v += min(float64(freq[w]-1), 4) * .35
			k++
		}
		if k == 0 {
			continue
		}
		if len(figures(s)) > 0 {
			v++
		}
		v = v / (1 + float64(k)*.06)
		if i < 2 {
			v += .8 // the opening usually says what the text is about
		}
		hs = append(hs, hit{i, v})
	}
	slices.SortStableFunc(hs, func(a, b hit) int { return cmp.Compare(b.v, a.v) })
	hs = hs[:min(n, len(hs))]
	slices.SortFunc(hs, func(a, b hit) int { return a.i - b.i })
	out := []string{}
	for _, h := range hs {
		out = append(out, ss[h.i])
	}
	return out
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// extract keeps the parts of a long source that fit the goal, in order.
func extract(text, goal string, budget int) string {
	if len(text) <= budget {
		return text
	}
	want := stems(goal)
	type part struct {
		i int
		s string
		v float64
	}
	ps := []part{}
	cur := ""
	flush := func() {
		if strings.TrimSpace(cur) != "" {
			v := 0.0
			for w, n := range stems(cur) {
				if want[w] > 0 {
					v += 1 + min(float64(n), 3)*.2
				}
			}
			ps = append(ps, part{len(ps), strings.TrimSpace(cur), v})
		}
		cur = ""
	}
	for _, l := range strings.Split(text, "\n") {
		for len(l) > 900 {
			h := clip(l, 900)
			cur += h
			l = l[len(h):]
			flush()
		}
		cur += l + "\n"
		if len(cur) > 700 {
			flush()
		}
	}
	flush()
	if len(ps) > 0 {
		ps[0].v += 2
	}
	by := slices.Clone(ps)
	slices.SortStableFunc(by, func(a, b part) int { return cmp.Compare(b.v, a.v) })
	keep, size := []part{}, 0
	for _, p := range by {
		if size+len(p.s) > budget {
			break
		}
		size += len(p.s) + 7
		keep = append(keep, p)
	}
	slices.SortFunc(keep, func(a, b part) int { return a.i - b.i })
	out := []string{}
	for _, p := range keep {
		out = append(out, p.s)
	}
	return strings.Join(out, "\n[…]\n")
}
