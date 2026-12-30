package app

import (
	"bytes"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/imranbru99/genspark-alternative-source-code/internal/platform"
)

//go:embed deck
var deckFiles embed.FS

func deckFile(name string) string {
	b, _ := deckFiles.ReadFile("deck/" + name)
	return string(b)
}

// Slide is one page of a deck. Body is Markdown.
type Slide struct {
	Layout string `json:"layout"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Notes  string `json:"notes,omitempty"`
}

// Layouts are the slide forms a person or a model can choose.
var Layouts = []string{"title", "points", "statement", "quote"}

// Table is a grid of text cells.
type Table struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

const (
	maxSlides, maxCols, maxRows = 60, 30, 2000
	maxDoc                      = 400000
)

// tidyDeck limits a deck to valid slides.
func tidyDeck(in []Slide) ([]Slide, error) {
	out := []Slide{}
	for _, s := range in {
		s.Title, s.Body, s.Notes = platform.Trunc(200, strings.TrimSpace(s.Title)), platform.Trunc(3000, strings.TrimSpace(strings.ReplaceAll(s.Body, "\r", ""))), platform.Trunc(3000, strings.TrimSpace(s.Notes))
		if s.Title == "" && s.Body == "" {
			continue
		}
		if !slices.Contains(Layouts, s.Layout) {
			s.Layout = "points"
		}
		if s.Layout == "quote" && s.Body == "" {
			s.Layout = "statement"
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, platform.UserError("A deck needs at least one slide with text.")
	}
	if len(out) > maxSlides {
		return nil, platform.UserError("A deck may have up to 60 slides.")
	}
	return out, nil
}

// tidyTable makes every row as wide as the header.
func tidyTable(t Table) (Table, error) {
	if len(t.Columns) == 0 || len(t.Columns) > maxCols || len(t.Rows) > maxRows {
		return t, platform.UserError("A table needs 1 to 30 columns and up to 2,000 rows.")
	}
	out := Table{Columns: make([]string, len(t.Columns)), Rows: [][]string{}}
	cell := func(s string) string { return platform.Trunc(2000, strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))) }
	for i, c := range t.Columns {
		if out.Columns[i] = cell(c); out.Columns[i] == "" {
			out.Columns[i] = "Column " + strconv.Itoa(i+1)
		}
	}
	for _, r := range t.Rows {
		row, some := make([]string, len(t.Columns)), false
		for i := range row {
			if i < len(r) {
				row[i] = cell(r[i])
			}
			some = some || row[i] != ""
		}
		if some {
			out.Rows = append(out.Rows, row)
		}
	}
	return out, nil
}

func encode(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

func deckOf(doc string) []Slide {
	out := []Slide{}
	_ = json.Unmarshal([]byte(doc), &out)
	return out
}

func tableOf(doc string) Table {
	t := Table{}
	_ = json.Unmarshal([]byte(doc), &t)
	return t
}

// inner cuts the JSON part out of an answer that may contain other text.
func inner(s string) string {
	i, j := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}')
	if i < 0 || j < i {
		return ""
	}
	return s[i : j+1]
}

// parseDoc checks what a model wrote and returns the stored form.
func parseDoc(kind, s string) (string, error) {
	switch kind {
	case "deck":
		var d struct{ Slides []Slide }
		if err := json.Unmarshal([]byte(inner(s)), &d); err != nil {
			return "", errors.New("the slides were not valid JSON")
		}
		ss, err := tidyDeck(d.Slides)
		return encode(ss), err
	case "table":
		var d struct {
			Columns []any
			Rows    [][]any
		}
		if err := json.Unmarshal([]byte(inner(s)), &d); err != nil {
			return "", errors.New("the table was not valid JSON")
		}
		str := func(in []any) []string {
			out := []string{}
			for _, v := range in {
				switch x := v.(type) {
				case nil:
					out = append(out, "")
				case float64:
					out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
				default:
					out = append(out, fmt.Sprint(x))
				}
			}
			return out
		}
		t := Table{Columns: str(d.Columns)}
		for _, r := range d.Rows {
			t.Rows = append(t.Rows, str(r))
		}
		t, err := tidyTable(t)
		if err == nil && len(t.Rows) == 0 {
			err = errors.New("the table was empty")
		}
		return encode(t), err
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	if t, ok := strings.CutPrefix(s, "```markdown\n"); ok {
		s = strings.TrimSpace(strings.TrimSuffix(t, "```"))
	}
	if s == "" || len(s) > maxDoc {
		return "", errors.New("the report was empty or too long")
	}
	return s, nil
}

// plainDoc is the text of a document, for search and for the figure check.
func plainDoc(kind, doc string) string {
	var b strings.Builder
	switch kind {
	case "deck":
		for _, s := range deckOf(doc) {
			b.WriteString(s.Title + "\n" + s.Body + "\n" + s.Notes + "\n")
		}
	case "table":
		t := tableOf(doc)
		b.WriteString(strings.Join(t.Columns, "\n") + "\n")
		for _, r := range t.Rows {
			b.WriteString(strings.Join(r, "\n") + "\n")
		}
	default:
		return doc
	}
	return b.String()
}

var (
	number   = regexp.MustCompile(`\d(?:[\d.,'\x{202f}\x{a0}]*\d)?`)
	listMark = regexp.MustCompile(`(?m)^\s*\d{1,4}[.)]\s`)
	links    = regexp.MustCompile(`https?://\S+`)
)

func figures(s string) []string {
	s = links.ReplaceAllString(listMark.ReplaceAllString(reCite.ReplaceAllString(s, " "), " "), " ")
	return number.FindAllString(s, -1)
}

var digits = strings.NewReplacer(".", "", ",", "", "'", "", "\u202f", "", "\u00a0", "")

// Unfounded lists the numbers of two digits or more that appear in no source.
func Unfounded(text, sources string) []string {
	have := map[string]bool{}
	for _, f := range figures(sources) {
		have[digits.Replace(f)] = true
	}
	out, seen := []string{}, map[string]bool{}
	for _, f := range figures(text) {
		k := digits.Replace(f)
		if len(k) > 1 && !have[k] && !seen[k] && len(out) < 30 {
			seen[k] = true
			out = append(out, f)
		}
	}
	return out
}

// Look is the appearance of a deck.
type Look struct{ Back, Ink, Accent, Font string }

var (
	hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fonts     = map[string]string{"plain": `"Inter","Helvetica Neue",Arial,sans-serif`, "book": `"Source Serif 4","Noto Serif",Georgia,serif`, "machine": `ui-monospace,"DejaVu Sans Mono",Menlo,Consolas,monospace`}
)

func lookOf(r Row) Look {
	l := Look{"#ffffff", "#1b1b1f", "#b3186d", fonts["plain"]}
	if hexColour.MatchString(r.S("back")) && hexColour.MatchString(r.S("ink")) && hexColour.MatchString(r.S("accent")) {
		l.Back, l.Ink, l.Accent = r.S("back"), r.S("ink"), r.S("accent")
	}
	if f := fonts[r.S("font")]; f != "" {
		l.Font = f
	}
	return l
}

// CSS returns the look as custom properties.
func (l Look) CSS() template.CSS {
	return template.CSS("--sb:" + l.Back + ";--si:" + l.Ink + ";--sa:" + l.Accent + ";--sf:" + strings.ReplaceAll(l.Font, `"`, "'"))
}

// contrast returns the WCAG contrast ratio of two colours.
func contrast(a, b string) float64 {
	lum := func(h string) float64 {
		n, _ := strconv.ParseUint(strings.TrimPrefix(h, "#"), 16, 32)
		f := func(v uint64) float64 {
			x := float64(v&255) / 255
			if x <= .03928 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*f(n>>16) + .7152*f(n>>8) + .0722*f(n)
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// slideHTML draws one slide. n is the highest source number.
func slideHTML(s Slide, i int, piece int64, n int) template.HTML {
	size := len([]rune(s.Body)) + 40*strings.Count(s.Body, "\n")
	cls := s.Layout
	switch {
	case s.Layout == "title" || s.Layout == "statement":
		if len([]rune(s.Title)) > 46 {
			cls += " long"
		}
	case s.Layout == "quote":
		if size > 220 {
			cls += " long"
		}
	case size > 1700:
		cls += " full tiny"
	case size > 900:
		cls += " full"
	case size > 480:
		cls += " long"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="sl %s"><div class="in">`, cls)
	if s.Title != "" {
		b.WriteString("<h2>" + reCite.ReplaceAllStringFunc(template.HTMLEscapeString(s.Title), func(m string) string {
			if k, _ := strconv.Atoi(m[1 : len(m)-1]); k > 0 && k <= n {
				return fmt.Sprintf(`<a class="cite" href="#s%d-%d">%d</a>`, piece, k, k)
			}
			return m
		}) + "</h2>")
	}
	if s.Body != "" {
		fmt.Fprintf(&b, `<div class="bd">%s</div>`, Rich(s.Body, piece, n))
	}
	fmt.Fprintf(&b, `</div><span class="no">%d</span></section>`, i+1)
	return template.HTML(b.String())
}

func sourceSlide(ss []Row, i int, piece int64) template.HTML {
	var b strings.Builder
	b.WriteString(`<section class="sl sources"><div class="in"><h2>Sources</h2><div class="bd"><ol>`)
	k := 0
	for _, s := range ss {
		if s.S("state") != "read" {
			continue
		}
		if k++; k > 14 {
			b.WriteString("<li>and more in the workspace</li>")
			break
		}
		fmt.Fprintf(&b, `<li value="%d">%s`, s.I("n"), template.HTMLEscapeString(s.S("name")))
		if u := s.S("url"); safeURL(u) {
			fmt.Fprintf(&b, ` <a href="%s" rel="noopener noreferrer nofollow">%s</a>`, template.HTMLEscapeString(u), template.HTMLEscapeString(platform.Trunc(70, u)))
		}
		b.WriteString("</li>")
	}
	fmt.Fprintf(&b, `</ol></div></div><span class="no">%d</span></section>`, i+1)
	if k == 0 {
		return ""
	}
	return template.HTML(b.String())
}

func safeURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func top(ss []Row) int {
	n := int64(0)
	for _, s := range ss {
		n = max(n, s.I("n"))
	}
	return int(n)
}

// slides draws the whole deck with its source list.
func slides(doc string, ss []Row, piece int64) []template.HTML {
	out := []template.HTML{}
	for i, s := range deckOf(doc) {
		out = append(out, slideHTML(s, i, piece, top(ss)))
	}
	if h := sourceSlide(ss, len(out), piece); h != "" {
		out = append(out, h)
	}
	return out
}

func tableHTML(t Table, piece int64, n, rows int) template.HTML {
	var b strings.Builder
	b.WriteString(`<div class="scroll"><table class="data"><thead><tr>`)
	for _, c := range t.Columns {
		b.WriteString("<th>" + template.HTMLEscapeString(c) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for i, r := range t.Rows {
		if i == rows {
			break
		}
		b.WriteString("<tr>")
		for _, c := range r {
			h := string(Rich(c, piece, n))
			if strings.Count(h, "<p>") == 1 && strings.HasPrefix(h, "<p>") && strings.HasSuffix(h, "</p>") {
				h = h[3 : len(h)-4]
			}
			b.WriteString("<td>" + h + "</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>")
	return template.HTML(b.String())
}

func sourceList(ss []Row, piece int64) template.HTML {
	var b strings.Builder
	for _, s := range ss {
		if s.S("state") != "read" {
			continue
		}
		fmt.Fprintf(&b, `<li id="s%d-%d" value="%d">%s`, piece, s.I("n"), s.I("n"), template.HTMLEscapeString(s.S("name")))
		if u := s.S("url"); safeURL(u) {
			fmt.Fprintf(&b, ` <a href="%s" rel="noopener noreferrer nofollow">%s</a>`, template.HTMLEscapeString(u), template.HTMLEscapeString(platform.Trunc(90, u)))
		}
		b.WriteString("</li>")
	}
	if b.Len() == 0 {
		return ""
	}
	return template.HTML("<h2>Sources</h2><ol>" + b.String() + "</ol>")
}

const reportCSS = `body{margin:0;background:#fff;color:#1b1b1f;font:18px/1.65 "Inter","Helvetica Neue",Arial,sans-serif}main{max-width:720px;margin:auto;padding:64px 24px}h2{font-size:2rem;line-height:1.15;letter-spacing:-.02em}h3{font-size:1.3rem;margin-top:1.8em}a{color:#b3186d}.cite{font-size:.72em;vertical-align:.4em;text-decoration:none;font-weight:700}table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:8px;border-bottom:1px solid #ccc}blockquote{margin:0;padding-left:18px;border-left:3px solid #b3186d}li{overflow-wrap:anywhere}`

// standalone returns one HTML file that works without a server.
func standalone(p Row, ss []Row, look Look) string {
	title := template.HTMLEscapeString(p.S("title"))
	head := `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + title + `</title><style>`
	if p.S("kind") == "deck" {
		var b strings.Builder
		for _, s := range slides(p.S("doc"), ss, p.I("id")) {
			b.WriteString(string(s) + "\n")
		}
		return head + deckFile("deck.css") + `</style></head><body class="show" style="` + string(look.CSS()) + `">` + b.String() + `<div class="ctl"><button data-do="back">Back</button><button data-do="next">Next</button><button data-do="full">Full screen</button><button data-do="print">Print</button></div><script>` + deckFile("deck.js") + `</script></body></html>`
	}
	body := string(Rich(p.S("doc"), p.I("id"), top(ss)))
	if p.S("kind") == "table" {
		body = "<h2>" + title + "</h2>" + string(tableHTML(tableOf(p.S("doc")), p.I("id"), top(ss), maxRows))
	}
	return head + reportCSS + `</style></head><body><main>` + body + string(sourceList(ss, p.I("id"))) + `</main></body></html>`
}

// CSV exports a table. Cells that a spreadsheet would run as a formula are marked as text.
func (t Table) CSV() []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	put := func(r []string) {
		out := make([]string, len(r))
		for i, c := range r {
			if _, err := strconv.ParseFloat(c, 64); err != nil && formulaStart(c) {
				c = "'" + c
			}
			out[i] = c
		}
		_ = w.Write(out)
	}
	put(t.Columns)
	for _, r := range t.Rows {
		put(r)
	}
	w.Flush()
	return b.Bytes()
}

// readTable finds a table in pasted text: CSV, tabs, semicolons or Markdown.
func readTable(s string) (Table, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(s, "\r", ""), "\ufeff"))
	pipes := []string{}
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "|") && strings.Count(t, "|") > 2 {
			pipes = append(pipes, t)
		}
	}
	rows := [][]string{}
	if len(pipes) > 2 {
		for _, l := range pipes {
			if !reRule.MatchString(l) {
				rows = append(rows, strings.Split(strings.Trim(l, "|"), "|"))
			}
		}
	} else {
		for _, sep := range []rune{'\t', ';', ','} {
			r := csv.NewReader(strings.NewReader(s))
			r.Comma, r.FieldsPerRecord, r.TrimLeadingSpace = sep, 0, true // every row needs the same number of cells
			if x, err := r.ReadAll(); err == nil && len(x) > 1 && len(x[0]) > 1 {
				rows = x
				break
			}
		}
	}
	return gridTable(rows)
}

func gridTable(rows [][]string) (Table, bool) {
	if len(rows) < 2 {
		return Table{}, false
	}
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	t := Table{Columns: rows[0], Rows: rows[1:]}
	if len(t.Columns) > maxCols {
		t.Columns = t.Columns[:maxCols]
	}
	t, err := tidyTable(t)
	return t, err == nil && len(t.Rows) > 0
}

// formulaStart tells whether a spreadsheet could run the text as a formula, also after blanks or with full-width signs.
func formulaStart(s string) bool {
	t := strings.TrimLeft(s, " \t\r\n\u00a0\ufeff\u3000")
	return t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0]) || s != "" && strings.ContainsRune("\t\r", rune(s[0]))
}
