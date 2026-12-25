package app

import (
	"strings"
	"testing"

	"github.com/imranbru99/genspark-alternative-source-code/internal/agent"
)

func TestSentences(t *testing.T) {
	s := sentences("Heat pumps\nMenu\nDr. Amal Idris measured 3.5 kilowatts in the old house. The U.S. market grew by 12 percent in 2024, e.g. in Maine. Short one.\nIs the noise a problem for the people next door? Yes")
	if len(s) != 3 || !strings.HasPrefix(s[0], "Dr. Amal") || !strings.HasSuffix(s[1], "in Maine.") {
		t.Errorf("%q", s)
	}
	for _, x := range []string{"", ".", "”", strings.Repeat("ü", 500), "a b c d e f g h i j k l m n o p q r s t “quoted”"} {
		sentences(x)
	}
}

func TestKey(t *testing.T) {
	text := "The van serves nine villages along the coast every week. " + strings.Repeat("Lunch is served in the staff room at noon on most days. ", 1) + "Repairs of the van cost 6,400 euros in the last year alone. The flowers near the door were painted by a school class."
	k := Key(text, "van repairs cost", 2, 200)
	if len(k) != 2 || !strings.Contains(k[1], "6,400") {
		t.Errorf("%q", k)
	}
}

func TestSubject(t *testing.T) {
	if s := subject("Make a report about the history of EU heat pumps\nshort"); s != "history EU heat pumps" {
		t.Error(s)
	}
}

func TestExtract(t *testing.T) {
	text := strings.Repeat(strings.Repeat("plain words here ", 45)+"\n", 40) + "The zebra crossing opened.\n" + strings.Repeat("ü", 5000)
	e := extract(text, "zebra", 4000)
	if len(e) > 4200 || !strings.Contains(e, "zebra") || !strings.Contains(e, "[…]") {
		t.Error(len(e))
	}
}

func TestUnfounded(t *testing.T) {
	got := Unfounded("1. In 2031 it costs 2.400 euros [12], 45 % more than 3.5 or 7 at https://x.y/999", "2,400 euros, 3.5 and 46 %")
	if strings.Join(got, " ") != "2031 45" {
		t.Errorf("%q", got)
	}
}

func TestParseDoc(t *testing.T) {
	d, err := parseDoc("deck", "Sure!\n```json\n{\"slides\":[{\"layout\":\"title\",\"title\":\"A <b>\"},{\"layout\":\"odd\",\"title\":\"B\",\"body\":\"- x\"},{\"title\":\" \"}]}\n```")
	if ss := deckOf(d); err != nil || len(ss) != 2 || ss[1].Layout != "points" || ss[0].Title != "A <b>" {
		t.Error(d, err)
	}
	d, err = parseDoc("table", `{"columns":["A",""],"rows":[["x",12.5,"cut"],[null,true],["",""]]}`)
	if tb := tableOf(d); err != nil || len(tb.Rows) != 2 || tb.Rows[0][1] != "12.5" || len(tb.Rows[0]) != 2 || tb.Columns[1] != "Column 2" {
		t.Error(d, err)
	}
	for _, x := range [][2]string{{"deck", "no"}, {"deck", `{"slides":[]}`}, {"table", `{"columns":[],"rows":[]}`}, {"table", `{"columns":["a"],"rows":[]}`}, {"report", "  "}} {
		if _, err := parseDoc(x[0], x[1]); err == nil {
			t.Error("accepted", x)
		}
	}
}

func TestReadTable(t *testing.T) {
	for _, s := range []string{"a,b\n1,\"x, y\"\n2,z", "a;b\n1;x\n2;z", "a\tb\n1\tx", "Text before\n\n| a | b |\n|---|---|\n| 1 | x |\nafter"} {
		if tb, ok := readTable(s); !ok || strings.TrimSpace(tb.Columns[1]) != "b" || tb.Rows[0][0] != "1" {
			t.Errorf("%q %v", s, tb)
		}
	}
	for _, s := range []string{"", "One line, with a comma.", "Plain text.\nMore, plain, text.\nEnd"} {
		if _, ok := readTable(s); ok {
			t.Error("not a table:", s)
		}
	}
}

func TestCSV(t *testing.T) {
	s := string(Table{Columns: []string{"a", "b"}, Rows: [][]string{{"=1+1", "-5"}, {"@x", "y\"z"}}}.CSV())
	if s != "\ufeffa,b\n'=1+1,-5\n'@x,\"y\"\"z\"\n" {
		t.Errorf("%q", s)
	}
}

func TestSlidesAreSafe(t *testing.T) {
	bad := `<img src=x onerror=1>`
	h := string(slideHTML(Slide{"points", bad, "- " + bad + "\n[x](javascript:1)", bad}, 0, 1, 2)) + string(tableHTML(Table{[]string{bad}, [][]string{{bad}}}, 1, 1, 9)) + string(sourceSlide([]Row{{"n": int64(1), "name": bad, "url": "javascript:alert(1)", "state": "read"}}, 1, 1))
	if strings.Contains(h, "<img") || strings.Contains(h, `href="javascript`) {
		t.Error(h)
	}
	if h := string(slideHTML(Slide{Layout: "quote", Title: "Ann <i> [2] [9]", Body: "x"}, 0, 7, 3)); !strings.Contains(h, `Ann &lt;i&gt; <a class="cite" href="#s7-2">2</a> [9]`) {
		t.Error(h)
	}
	if l := lookOf(Row{"back": "red;}", "ink": "#000000", "accent": "#111111", "font": "x"}); l.Back != "#ffffff" {
		t.Error(l)
	}
	if c := contrast("#ffffff", "#000000"); c < 20.9 || c > 21.1 {
		t.Error(c)
	}
}

func TestReadHTML(t *testing.T) {
	p := agent.ReadHTML("<html><head><title>Fares &amp; times</title></head><body><table><tr><th>City</th><th>Fare</th></tr><tr><td><b>Oslo</b></td><td>39&nbsp;kr</td></tr><tr><td>Bergen</td><td>40</td></tr></table><p>Text</p></body></html>")
	if p.Title != "Fares & times" || len(p.Table) != 3 || p.Table[1][1] != "39 kr" || !strings.Contains(p.Text, "Text") {
		t.Errorf("%+v", p)
	}
}
