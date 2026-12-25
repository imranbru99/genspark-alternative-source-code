package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/imranbru99/genspark-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

const schema = `
CREATE TABLE IF NOT EXISTS pieces(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, created_by INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, kind TEXT NOT NULL, title TEXT NOT NULL, goal TEXT NOT NULL, wiki INTEGER NOT NULL DEFAULT 0, topics TEXT NOT NULL DEFAULT '', look_id INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'queued', engine TEXT NOT NULL DEFAULT '', problem TEXT NOT NULL DEFAULT '', doc TEXT NOT NULL DEFAULT '', version INTEGER NOT NULL DEFAULT 0, access TEXT NOT NULL DEFAULT 'private', link TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_pieces ON pieces(workspace_id,updated_at);
CREATE INDEX IF NOT EXISTS ix_pieces_queue ON pieces(id) WHERE status='queued';
CREATE UNIQUE INDEX IF NOT EXISTS ix_pieces_link ON pieces(link) WHERE link<>'';
CREATE TABLE IF NOT EXISTS sources(id INTEGER PRIMARY KEY AUTOINCREMENT, piece_id INTEGER NOT NULL REFERENCES pieces(id) ON DELETE CASCADE, n INTEGER NOT NULL, name TEXT NOT NULL, url TEXT NOT NULL DEFAULT '', via TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', grid TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT 'waiting', UNIQUE(piece_id,n));
CREATE TABLE IF NOT EXISTS moves(id INTEGER PRIMARY KEY AUTOINCREMENT, piece_id INTEGER NOT NULL REFERENCES pieces(id) ON DELETE CASCADE, text TEXT NOT NULL, state TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_moves ON moves(piece_id,id);
CREATE TABLE IF NOT EXISTS versions(piece_id INTEGER NOT NULL REFERENCES pieces(id) ON DELETE CASCADE, version INTEGER NOT NULL, title TEXT NOT NULL, doc TEXT NOT NULL, note TEXT NOT NULL, user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(piece_id,version));
`

type service struct{ a *platform.App }

// Kinds of results.
var kinds = map[string]string{"report": "Report", "deck": "Slides", "table": "Table"}

// Setup registers modules, pages and the background worker.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	// making a piece has no effects outside, so interrupted work simply starts again
	if _, err := a.DB.Exec("UPDATE pieces SET status='queued' WHERE status IN('working','preparing')"); err != nil {
		return err
	}
	s.routes()
	a.Dashboard = s.bench
	a.Starter = s.starter
	for range 4 { // four pieces can be made at the same time
		a.Every(bg, time.Second, func(x context.Context) {
			for x.Err() == nil && s.next(x) {
			}
		})
	}
	return nil
}

func (s *service) modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "briefs", Title: "Briefs", Singular: "brief", Order: "name", Desc: "Goals you use again. A brief fills in the bench, and you add the material.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "kind", Label: "Result", Type: "select", Options: []string{"report", "deck", "table"}, Default: "report", List: true},
			{Name: "goal", Label: "Goal", Type: "textarea", Required: true, List: true, Help: "What the result should answer, for whom, and which parts or columns it needs."},
		}},
		{Key: "looks", Title: "Looks", Singular: "look", Order: "name", Desc: "Colours and lettering of your slides.", Show: s.look, Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "back", Label: "Background", Type: "text", Required: true, Default: "#ffffff", List: true, Help: "A colour like #ffffff"},
			{Name: "ink", Label: "Text", Type: "text", Required: true, Default: "#1b1b1f", List: true},
			{Name: "accent", Label: "Accent", Type: "text", Required: true, Default: "#b3186d", List: true, Help: "Also the background of quote slides."},
			{Name: "font", Label: "Lettering", Type: "select", Options: []string{"plain", "book", "machine"}, Default: "plain", List: true},
		}, Check: func(_ *ctx, r Row) error {
			for _, k := range []string{"back", "ink", "accent"} {
				if v, ok := r[k]; ok && !hexColour.MatchString(fmt.Sprint(v)) {
					return platform.UserError("Write colours with six digits, like #1b1b1f.")
				}
			}
			if r["back"] != nil && r["ink"] != nil && contrast(r.S("back"), r.S("ink")) < 4.5 {
				return platform.UserError("Text and background are too similar to read. Choose a darker and a lighter colour.")
			}
			if r["back"] != nil && r["accent"] != nil && contrast(r.S("back"), r.S("accent")) < 3 {
				return platform.UserError("Accent and background are too similar. Quote slides put one on the other.")
			}
			return nil
		}},
	}
}

func texts(s string) []string {
	out := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (s *service) starter(ws, owner int64) error {
	base := func(r Row) Row {
		r["workspace_id"], r["created_by"], r["created_at"] = ws, owner, platform.Now()
		return r
	}
	for _, b := range [][3]string{
		{"Decision paper", "report", "Help us decide: \n\nStart with a recommendation in three sentences. Then compare the options by cost, effort and risk. End with what is still unknown."},
		{"Ten-minute talk", "deck", "Explain to people who hear about it for the first time: \n\nOne idea per slide, eight slides at most. Start with why it matters and end with one request to the audience."},
		{"Side by side", "table", "Compare these options: \n\nOne row per option. Columns: name, price, who it is for, strength, weakness."},
	} {
		if _, err := s.a.DB.Insert("briefs", base(Row{"name": b[0], "kind": b[1], "goal": b[2]})); err != nil {
			return err
		}
	}
	for _, l := range [][5]string{{"Daylight", "#ffffff", "#1b1b1f", "#b3186d", "plain"}, {"Harbour at night", "#0f2233", "#f2f6f8", "#7ee0c3", "plain"}, {"Field notes", "#e9f0dc", "#22301a", "#2f6b2a", "book"}} {
		if _, err := s.a.DB.Insert("looks", base(Row{"name": l[0], "back": l[1], "ink": l[2], "accent": l[3], "font": l[4]})); err != nil {
			return err
		}
	}
	return nil
}

type material struct{ name, url, via, text string }

// order creates a piece with its material and puts it in the queue.
func (s *service) order(ws, user int64, kind, goal, topics string, look int64, wiki bool, ms []material) (int64, error) {
	title := platform.Trunc(90, strings.TrimRight(strings.TrimSpace(strings.SplitN(goal, "\n", 2)[0]), ":. "))
	id, err := s.a.DB.Insert("pieces", Row{"workspace_id": ws, "created_by": user, "kind": kind, "title": title, "goal": goal, "topics": topics, "look_id": look, "wiki": wiki, "status": "preparing", "created_at": platform.Now(), "updated_at": platform.Now()})
	if err != nil {
		return 0, err
	}
	for i, m := range ms {
		state, grid := "waiting", ""
		if m.via == "note" {
			state = "read"
			if t, ok := readTable(m.text); ok {
				grid = encode(t)
			}
		}
		if _, err := s.a.DB.Insert("sources", Row{"piece_id": id, "n": i + 1, "name": platform.Trunc(160, m.name), "url": m.url, "via": m.via, "text": m.text, "grid": grid, "state": state}); err != nil {
			return 0, err
		}
	}
	_, err = s.a.DB.Run("UPDATE pieces SET status='queued' WHERE id=?", id)
	return id, err
}

const vanLog = `Van log 2025. The book van stopped at 14 villages every two weeks and drove 11,300 kilometres. It broke down 9 times. On 21 days no van came at all. Diesel cost 3,150 euros and repairs cost 6,400 euros. The van is 17 years old. Its longest day is 96 kilometres.`

const riders = `Survey of readers, March 2025. 212 people answered. 61 percent of them are older than 65. For 48 people the van is the only way to borrow books. "When the van does not come, I read the newspaper twice," wrote a reader from the island. Most people ask for one thing: a van that comes on the day it is announced.`

const offers = `Offer, New price, Range in winter, Charging, Delivery
Electric van, 74000 euros, 180 km, Overnight at the depot, 9 months
Diesel van, 52000 euros, 700 km, None, 5 months
Used diesel van, 28000 euros, 700 km, None, 1 month`

// Seed adds sample records for the demo.
func Seed(a *platform.App, ws, owner int64) error {
	s, now := &service{a}, platform.Now()
	if err := s.starter(ws, owner); err != nil {
		return err
	}
	ms := []material{{name: "Van log 2025", via: "note", text: vanLog}, {name: "Survey of readers", via: "note", text: riders}, {name: "Three offers", via: "note", text: offers}}
	report := "# A new book van for the coast\n\nWe recommend the **electric van**. It costs more to buy, but its winter range of 180 km covers the longest day of 96 kilometres almost twice [1][3]. The weak point is delivery: nine months, against one month for a used diesel van [3].\n\n## Why the old van has to go\n\nThe van is 17 years old and broke down 9 times in one year. On 21 days no van came at all [1]. For 48 readers it is the only way to borrow books [2].\n\n> When the van does not come, I read the newspaper twice. [2]\n\n## The options\n\n| Option | Price | Winter range | Delivery |\n| --- | --- | --- | --- |\n| Electric van | 74,000 euros | 180 km | 9 months |\n| Diesel van | 52,000 euros | 700 km | 5 months |\n| Used diesel van | 28,000 euros | 700 km | 1 month |\n\nAll prices come from the dealers' offers [3].\n\n## What we do not know yet\n\n- What electricity for one year will cost. The sources only name diesel: 3,150 euros [1].\n- Who pays for a charging point at the depot.\n- How we bridge the nine months until delivery."
	deck := []Slide{
		{"title", "A van that comes when it says so", "Three offers for the library on wheels", "Welcome everyone. Ask who has used the van."},
		{"statement", "21 days without a van", "", "Pause here. This is the number people remember."},
		{"points", "What went wrong in 2025", "- 9 breakdowns on 11,300 kilometres [1]\n- 6,400 euros for repairs, twice the cost of diesel [1]\n- 14 villages wait for every visit [1]", "The van is 17 years old."},
		{"quote", "A reader from the island [2]", "“When the van does not come, I read the newspaper twice.”", ""},
		{"points", "Three offers", "| | Price | Winter range | Delivery |\n| --- | --- | --- | --- |\n| Electric | 74,000 euros | 180 km | 9 months |\n| Diesel | 52,000 euros | 700 km | 5 months |\n| Used diesel | 28,000 euros | 700 km | 1 month |", "Source: the three dealers."},
		{"points", "Why electric is enough", "- The longest day is 96 kilometres [1]\n- The range in winter is 180 km [3]\n- It charges overnight at the depot [3]", ""},
		{"statement", "Say yes to the electric van today", "", "Ask for the vote."},
	}
	table := Table{Columns: []string{"Option", "Price", "Winter range", "Charging", "Delivery", "Covers the longest day (96 km)"}, Rows: [][]string{{"Electric van [3]", "74,000 euros", "180 km", "Overnight at the depot", "9 months", "Yes, with 84 km left"}, {"Diesel van [3]", "52,000 euros", "700 km", "None", "5 months", "Yes"}, {"Used diesel van [3]", "28,000 euros", "700 km", "None", "1 month", "Yes"}}}
	looks, err := a.DB.One("SELECT id FROM looks WHERE workspace_id=? AND name='Harbour at night'", ws)
	if err != nil {
		return err
	}
	for i, x := range []struct{ kind, title, goal, doc, access string }{
		{"report", "A new book van for the coast", "Help us decide which van should replace the old book van", report, "team"},
		{"table", "Three vans side by side", "Compare the three offers and check whether each covers our longest day", encode(table), "private"},
		{"deck", "A van that comes when it says so", "Convince the town council to replace the book van", encode(deck), "team"},
	} {
		id, err := s.order(ws, owner, x.kind, x.goal, "", looks.I("id"), false, ms)
		if err != nil {
			return err
		}
		at := now - int64(3-i)*5400
		if _, err := a.DB.Run("UPDATE pieces SET status='ready',title=?,doc=?,version=1,engine='sample',access=?,created_at=?,updated_at=? WHERE id=?", x.title, x.doc, x.access, at, at, id); err != nil {
			return err
		}
		if _, err := a.DB.Insert("versions", Row{"piece_id": id, "version": 1, "title": x.title, "doc": x.doc, "note": "Made", "user_id": owner, "created_at": at}); err != nil {
			return err
		}
	}
	return nil
}
