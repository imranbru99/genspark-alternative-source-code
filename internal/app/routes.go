package app

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/imranbru99/genspark-alternative-source-code/internal/platform"
)

var unsafeName = regexp.MustCompile(`[^\pL\pN _-]+`)

// piece loads a piece the person may read. The second value tells whether they may change it.
func (s *service) piece(c *ctx, id int64) (Row, bool, error) {
	p, err := s.a.DB.One("SELECT p.*,u.name AS person FROM pieces p JOIN users u ON u.id=p.created_by WHERE p.id=? AND p.workspace_id=? AND (p.created_by=? OR (p.access<>'private' AND p.version>0))", id, c.WSID(), c.UID())
	if err != nil {
		return nil, false, err
	}
	if p == nil {
		return nil, false, platform.ErrNotFound
	}
	return p, c.Can("editor"), nil
}

func (s *service) editable(c *ctx) (Row, error) {
	p, ok, err := s.piece(c, c.ID("id"))
	if err == nil && !ok {
		err = platform.ErrForbidden
	}
	return p, err
}

func owns(c *ctx, p Row) bool { return p.I("created_by") == c.UID() || c.Can("manager") }

func (s *service) sources(id int64) ([]Row, error) {
	return s.a.DB.All("SELECT * FROM sources WHERE piece_id=? ORDER BY n", id)
}

func (s *service) lookFor(p Row) Look {
	r, _ := s.a.DB.One("SELECT * FROM looks WHERE id=? AND workspace_id=?", p.I("look_id"), p.I("workspace_id"))
	return lookOf(r)
}

// save stores a new version, unless somebody else was faster.
func (s *service) save(c *ctx, p Row, base int64, title, doc, note string) error {
	if len(doc) > maxDoc {
		return platform.UserError("This is too long to be saved.")
	}
	if title = platform.Trunc(120, strings.TrimSpace(title)); title == "" {
		title = p.S("title")
	}
	n, err := s.a.DB.Changed("UPDATE pieces SET title=?,doc=?,version=version+1,problem='',updated_at=? WHERE id=? AND version=? AND status='ready'", title, doc, platform.Now(), p.I("id"), base)
	if err != nil {
		return err
	}
	if n == 0 {
		return platform.UserError("Somebody changed this piece while you were editing. Copy your text, reload the page and try again.")
	}
	_, err = s.a.DB.Insert("versions", Row{"piece_id": p.I("id"), "version": base + 1, "title": title, "doc": doc, "note": note, "user_id": c.UID(), "created_at": platform.Now()})
	return err
}

// thumb draws a small picture of a piece.
func (s *service) thumb(p Row) {
	switch {
	case p.I("version") == 0:
	case p.S("kind") == "deck":
		if ss := deckOf(p.S("doc")); len(ss) > 0 {
			ss[0].Title, ss[0].Body = reCite.ReplaceAllString(ss[0].Title, ""), reCite.ReplaceAllString(ss[0].Body, "")
			p["thumb"], p["css"] = slideHTML(ss[0], 0, p.I("id"), 0), s.lookFor(p).CSS()
		}
	case p.S("kind") == "table":
		t := tableOf(reCite.ReplaceAllString(p.S("doc"), ""))
		if len(t.Columns) > 4 {
			t.Columns = t.Columns[:4]
			for i := range t.Rows {
				t.Rows[i] = t.Rows[i][:4]
			}
		}
		p["thumb"] = tableHTML(t, p.I("id"), 0, 6)
	default:
		p["thumb"] = Rich(clip(reCite.ReplaceAllString(p.S("doc"), ""), 900), 0, 0)
	}
	delete(p, "doc")
}

func (s *service) list(c *ctx, q, kind string, n int) ([]Row, error) {
	rs, err := s.a.DB.All("SELECT p.id,p.workspace_id,p.look_id,p.kind,p.title,p.status,p.access,p.version,p.updated_at,p.created_by,p.doc,u.name AS person FROM pieces p JOIN users u ON u.id=p.created_by WHERE p.workspace_id=?1 AND (p.created_by=?2 OR (p.access<>'private' AND p.version>0)) AND (?3='' OR p.title LIKE '%'||?3||'%' OR p.goal LIKE '%'||?3||'%' OR p.doc LIKE '%'||?3||'%') AND (?4='' OR p.kind=?4) ORDER BY p.updated_at DESC,p.id DESC LIMIT ?5", c.WSID(), c.UID(), q, kind, n)
	for _, r := range rs {
		s.thumb(r)
	}
	return rs, err
}

// bench is the start page.
func (s *service) bench(c *ctx) (string, Row, error) {
	d := Row{"Title": "Bench", "Kind": "report", "Model": s.model(c.WS).Ready()}
	if n := (Row{"n": c.F("brief")}).I("n"); n > 0 {
		b, err := s.a.Record("briefs", c.WSID(), n)
		if err != nil {
			return "", nil, err
		}
		d["Goal"], d["Kind"] = b.S("goal"), b.S("kind")
	}
	d["Briefs"], _ = s.a.DB.All("SELECT id,name,kind FROM briefs WHERE workspace_id=? ORDER BY name LIMIT 8", c.WSID())
	d["Looks"], _ = s.a.DB.All("SELECT id,name FROM looks WHERE workspace_id=? ORDER BY name LIMIT 100", c.WSID())
	rs, err := s.list(c, "", "", 6)
	d["Pieces"] = rs
	return "dash", d, err
}

func (s *service) look(c *ctx, l Row) error {
	sample := []template.HTML{
		slideHTML(Slide{Layout: "title", Title: "The first slide", Body: "Your name and the occasion"}, 0, 0, 0),
		slideHTML(Slide{Layout: "points", Title: "Three things to know", Body: "- One idea on every slide\n- A figure with its source\n- A clear request at the end"}, 1, 0, 0),
		slideHTML(Slide{Layout: "statement", Title: "One sentence that stays"}, 2, 0, 0),
		slideHTML(Slide{Layout: "quote", Title: "A person you spoke to", Body: "“Exactly the words they used.”"}, 3, 0, 0),
	}
	return c.Render("look", Row{"Title": l.S("name"), "L": l, "Slides": sample, "Css": lookOf(l).CSS()})
}

// readOrder checks the wishes of a form or an API call.
func (s *service) readOrder(c *ctx, kind, goal, topics, urls, notes string, look int64, wiki bool) (int64, error) {
	if kinds[kind] == "" {
		return 0, platform.UserError("Choose a report, slides or a table.")
	}
	if goal = strings.TrimSpace(goal); goal == "" || len(goal) > 5000 {
		return 0, platform.UserError("Say what the result should achieve, in up to 5,000 characters.")
	}
	if len(notes) > 200000 || len(topics) > 500 {
		return 0, platform.UserError("Notes may have up to 200,000 characters and topics up to 500.")
	}
	ms := []material{}
	for _, l := range texts(urls) {
		for _, w := range strings.Fields(l) {
			u, err := url.Parse(w)
			if err != nil || !safeURL(w) || u.Host == "" || len(w) > 2000 {
				return 0, platform.UserError("“" + platform.Trunc(80, w) + "” is not a web address. Start with https://")
			}
			ms = append(ms, material{name: platform.Trunc(120, u.Host+u.Path), url: w, via: "link"})
		}
	}
	if len(ms) > 12 {
		return 0, platform.UserError("Add up to 12 links.")
	}
	if t := strings.TrimSpace(notes); t != "" {
		ms = append(ms, material{name: "Notes", via: "note", text: t})
	}
	if len(ms) == 0 && !wiki {
		return 0, platform.UserError("Trestle needs material: add a link, paste notes or switch on Wikipedia.")
	}
	if look > 0 {
		if _, err := s.a.Record("looks", c.WSID(), look); err != nil {
			return 0, platform.UserError("This look does not exist any more.")
		}
	}
	if err := s.a.CheckQuota(c.WSID(), "pieces"); err != nil {
		return 0, err
	}
	id, err := s.order(c.WSID(), c.UID(), kind, goal, topics, look, wiki, ms)
	if err == nil {
		s.a.Meter(c.WSID(), "pieces", 1)
		c.Audit("pieces.create", kinds[kind])
	}
	return id, err
}

// readDoc turns the fields of the editor into a document.
func readDoc(c *ctx, p Row) (string, error) {
	switch p.S("kind") {
	case "deck":
		f := c.R.Form
		at := func(k string, i int) string {
			if v := f[k]; i < len(v) {
				return v[i]
			}
			return ""
		}
		ss := []Slide{}
		for i := range f["layout"] {
			ss = append(ss, Slide{at("layout", i), at("slide", i), at("body", i), at("notes", i)})
		}
		ss, err := tidyDeck(ss)
		return encode(ss), err
	case "table":
		if t := c.R.FormValue("csv"); strings.TrimSpace(t) != "" {
			x, ok := readTable(t)
			if !ok {
				return "", platform.UserError("No table was found in this text. Every line needs the same number of cells.")
			}
			return encode(x), nil
		}
		t := Table{}
		if json.Unmarshal([]byte(c.R.FormValue("grid")), &t) != nil {
			return "", platform.UserError("The table could not be read.")
		}
		t, err := tidyTable(t)
		return encode(t), err
	}
	b := strings.TrimSpace(strings.ReplaceAll(c.R.FormValue("body"), "\r", ""))
	if b == "" {
		return "", platform.UserError("A report needs text.")
	}
	return b, nil
}

func (s *service) show(c *ctx, p Row, public bool) error {
	ss, err := s.sources(p.I("id"))
	if err != nil {
		return err
	}
	d := Row{"Title": p.S("title"), "P": p, "Sources": sourceList(ss, p.I("id"))}
	switch p.S("kind") {
	case "deck":
		d["Slides"], d["Css"], d["Deck"] = slides(p.S("doc"), ss, p.I("id")), s.lookFor(p).CSS(), deckOf(p.S("doc"))
	case "table":
		t := tableOf(p.S("doc"))
		d["Html"], d["Rows"], d["Table"], d["Grid"] = tableHTML(t, p.I("id"), top(ss), maxRows), len(t.Rows), t, encode(t)
	default:
		d["Html"] = Rich(p.S("doc"), p.I("id"), top(ss))
	}
	if public {
		c.W.Header().Set("X-Robots-Tag", "noindex")
		c.W.Header().Set("Referrer-Policy", "no-referrer")
		return c.Render("public", d)
	}
	db := s.a.DB
	d["Blank"] = Slide{Layout: "points"}
	d["All"], d["CanEdit"], d["Mine"], d["Base"], d["Model"], d["Layouts"] = ss, c.Can("editor"), owns(c, p), s.a.Cfg.BaseURL, s.model(c.WS).Ready(), Layouts
	d["Edit"] = c.Can("editor") && c.F("edit") != "" && p["old"] == nil && p.S("status") == "ready"
	busy := p.S("status") != "ready" && p.S("status") != "failed"
	d["Busy"] = busy
	d["Moves"], _ = db.All("SELECT * FROM moves WHERE piece_id=? ORDER BY id", p.I("id"))
	d["Versions"], _ = db.All("SELECT v.version,v.note,v.created_at,u.name AS person FROM versions v LEFT JOIN users u ON u.id=v.user_id WHERE v.piece_id=? ORDER BY v.version DESC LIMIT 60", p.I("id"))
	d["Looks"], _ = db.All("SELECT id,name FROM looks WHERE workspace_id=? ORDER BY name LIMIT 100", c.WSID())
	if p.I("version") > 0 && !busy {
		var b strings.Builder
		b.WriteString(p.S("goal") + "\n")
		for _, x := range ss {
			b.WriteString(x.S("text") + "\n" + x.S("name") + "\n" + plainDoc("table", x.S("grid")))
		}
		d["Checked"], d["Unfounded"] = true, Unfounded(plainDoc(p.S("kind"), p.S("doc")), b.String())
	}
	return c.Render("piece", d)
}

func (s *service) export(c *ctx, p Row, kind string) error {
	ss, err := s.sources(p.I("id"))
	if err != nil {
		return err
	}
	name := strings.ReplaceAll(strings.TrimSpace(unsafeName.ReplaceAllString(p.S("title"), "")), " ", "-")
	var body []byte
	ct := "text/html; charset=utf-8"
	switch {
	case kind == "html":
		body = []byte(standalone(p, ss, s.lookFor(p)))
	case kind == "csv" && p.S("kind") == "table":
		body, ct = tableOf(p.S("doc")).CSV(), "text/csv; charset=utf-8"
	case kind == "md" && p.S("kind") == "report":
		t := p.S("doc") + "\n"
		k := 0
		for _, x := range ss {
			if x.S("state") == "read" {
				if k++; k == 1 {
					t += "\n## Sources\n\n"
				}
				t += "- [" + x.S("n") + "] " + strings.TrimSpace(x.S("name")+" "+x.S("url")) + "\n"
			}
		}
		body, ct = []byte(t), "text/markdown; charset=utf-8"
	default:
		return platform.ErrNotFound
	}
	c.W.Header().Set("Content-Type", ct)
	c.W.Header().Set("Content-Disposition", `attachment; filename="piece.`+kind+`"; filename*=UTF-8''`+url.PathEscape(name)+"."+kind)
	_, err = c.W.Write(body)
	return err
}

func (s *service) present(c *ctx, p Row, back string) error {
	if p.S("kind") != "deck" || p.I("version") == 0 {
		return platform.ErrNotFound
	}
	ss, err := s.sources(p.I("id"))
	if err != nil {
		return err
	}
	return c.Render("present", Row{"Title": p.S("title"), "Slides": slides(p.S("doc"), ss, p.I("id")), "Css": s.lookFor(p).CSS(), "Back": back})
}

func (s *service) routes() {
	a, num := s.a, func(c *ctx, k string) int64 { return Row{"n": c.F(k)}.I("n") }
	for name, ct := range map[string]string{"deck.css": "text/css; charset=utf-8", "deck.js": "text/javascript; charset=utf-8"} {
		a.Mux.HandleFunc("GET /deck/"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write([]byte(deckFile(name)))
		})
	}
	a.Member("GET /app/pieces", "viewer", func(c *ctx) error {
		rs, err := s.list(c, c.F("q"), c.F("kind"), 60)
		if err != nil {
			return err
		}
		return c.Render("pieces", Row{"Title": "Pieces", "Rows": rs, "Q": c.F("q"), "Kind": c.F("kind"), "Kinds": []string{"report", "deck", "table"}})
	})
	a.Member("POST /app/pieces", "editor", func(c *ctx) error {
		id, err := s.readOrder(c, c.F("kind"), c.F("goal"), c.F("topics"), c.F("links"), c.F("notes"), num(c, "look"), c.F("wiki") != "")
		if err != nil {
			return err
		}
		return c.Go("/app/pieces/"+Row{"id": id}.S("id"), "")
	})
	a.Member("GET /app/pieces/{id}", "viewer", func(c *ctx) error {
		p, _, err := s.piece(c, c.ID("id"))
		if err != nil {
			return err
		}
		if v := num(c, "version"); v > 0 && v != p.I("version") {
			o, err := a.DB.One("SELECT * FROM versions WHERE piece_id=? AND version=?", p.I("id"), v)
			if err != nil {
				return err
			}
			if o == nil {
				return platform.ErrNotFound
			}
			p["doc"], p["title"], p["old"] = o.S("doc"), o.S("title"), v
		}
		return s.show(c, p, false)
	})
	a.Member("GET /app/pieces/{id}/present", "viewer", func(c *ctx) error {
		p, _, err := s.piece(c, c.ID("id"))
		if err != nil {
			return err
		}
		return s.present(c, p, "/app/pieces/"+p.S("id"))
	})
	a.Member("GET /app/pieces/{id}/export/{kind}", "viewer", func(c *ctx) error {
		p, _, err := s.piece(c, c.ID("id"))
		if err != nil {
			return err
		}
		if p.I("version") == 0 {
			return platform.ErrNotFound
		}
		return s.export(c, p, c.R.PathValue("kind"))
	})
	a.Member("GET /app/pieces/{id}/sources/{n}", "viewer", func(c *ctx) error {
		p, _, err := s.piece(c, c.ID("id"))
		if err != nil {
			return err
		}
		x, err := a.DB.One("SELECT * FROM sources WHERE piece_id=? AND n=?", p.I("id"), c.ID("n"))
		if err != nil {
			return err
		}
		if x == nil {
			return platform.ErrNotFound
		}
		return c.Render("source", Row{"Title": x.S("name"), "P": p, "Src": x})
	})
	a.Member("POST /app/pieces/{id}", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		_ = c.F("version") // reads the form
		doc, err := readDoc(c, p)
		if err != nil {
			return err
		}
		if err := s.save(c, p, num(c, "version"), c.F("title"), doc, "Edited"); err != nil {
			return err
		}
		return c.Go("/app/pieces/"+p.S("id"), "Saved.")
	})
	a.Member("POST /app/pieces/{id}/change", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		m, ask := s.model(c.WS), c.F("ask")
		if !m.Ready() {
			return platform.UserError("Connect a language model in the settings to change pieces by request.")
		}
		if ask == "" || len(ask) > 2000 {
			return platform.UserError("Say what should change, in up to 2,000 characters.")
		}
		if p.S("status") != "ready" {
			return platform.UserError("Wait until the piece is finished.")
		}
		if err := a.CheckQuota(c.WSID(), "pieces"); err != nil {
			return err
		}
		ss, err := a.DB.All("SELECT * FROM sources WHERE piece_id=? AND state='read' ORDER BY n", p.I("id"))
		if err != nil {
			return err
		}
		doc, err := s.change(c.R.Context(), m, p, ss, ask)
		if err != nil {
			return err
		}
		if err := s.save(c, p, p.I("version"), titleOf(p.S("kind"), doc), doc, "Asked: "+platform.Trunc(120, ask)); err != nil {
			return err
		}
		a.Meter(c.WSID(), "pieces", 1)
		if _, err := a.DB.Run("UPDATE pieces SET engine=? WHERE id=?", m.Name, p.I("id")); err != nil {
			return err
		}
		return c.Go("/app/pieces/"+p.S("id"), "Changed. The version before is still in the list.")
	})
	a.Member("POST /app/pieces/{id}/restore", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		v, err := a.DB.One("SELECT * FROM versions WHERE piece_id=? AND version=?", p.I("id"), num(c, "version"))
		if err != nil {
			return err
		}
		if v == nil {
			return platform.ErrNotFound
		}
		if err := s.save(c, p, p.I("version"), v.S("title"), v.S("doc"), "Version "+v.S("version")+" restored"); err != nil {
			return err
		}
		return c.Go("/app/pieces/"+p.S("id"), "Restored.")
	})
	a.Member("POST /app/pieces/{id}/preview", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		x := Slide{Layout: c.F("layout"), Title: c.F("slide"), Body: c.F("body")}
		c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
		if d, err := tidyDeck([]Slide{x}); err == nil {
			ss, err := s.sources(p.I("id"))
			if err != nil {
				return err
			}
			_, _ = c.W.Write([]byte(slideHTML(d[0], int(num(c, "n")), p.I("id"), top(ss))))
		}
		return nil
	})
	// add material and make the piece again
	a.Member("POST /app/pieces/{id}/again", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		n := a.DB.Int("SELECT COALESCE(MAX(n),0) FROM sources WHERE piece_id=?", p.I("id"))
		add := []Row{}
		if l := c.F("link"); l != "" {
			u, err := url.Parse(l)
			if err != nil || !safeURL(l) || u.Host == "" || len(l) > 2000 {
				return platform.UserError("This is not a web address. Start with https://")
			}
			n++
			add = append(add, Row{"piece_id": p.I("id"), "n": n, "name": platform.Trunc(120, u.Host+u.Path), "url": l, "via": "link"})
		}
		if t := c.F("note"); t != "" {
			if len(t) > 200000 {
				return platform.UserError("Notes may have up to 200,000 characters.")
			}
			n++
			r := Row{"piece_id": p.I("id"), "n": n, "name": "Added note", "via": "note", "text": t, "state": "read"}
			if g, ok := readTable(t); ok {
				r["grid"] = encode(g)
			}
			add = append(add, r)
		}
		goal := c.F("goal")
		if goal == "" {
			goal = p.S("goal")
		}
		if len(goal) > 5000 {
			return platform.UserError("The goal may have up to 5,000 characters.")
		}
		if n > 30 {
			return platform.UserError("A piece may have up to 30 sources.")
		}
		if err := a.CheckQuota(c.WSID(), "pieces"); err != nil {
			return err
		}
		k, err := a.DB.Changed("UPDATE pieces SET status='preparing',goal=? WHERE id=? AND status IN('ready','failed')", goal, p.I("id"))
		if err != nil {
			return err
		}
		if k == 0 {
			return platform.UserError("This piece is already being made.")
		}
		for _, r := range add {
			if _, err := a.DB.Insert("sources", r); err != nil {
				return err
			}
		}
		if _, err := a.DB.Run("DELETE FROM sources WHERE piece_id=? AND via='wikipedia' AND state='failed'", p.I("id")); err != nil {
			return err
		}
		a.Meter(c.WSID(), "pieces", 1)
		if _, err := a.DB.Run("UPDATE pieces SET status='queued' WHERE id=?", p.I("id")); err != nil {
			return err
		}
		return c.Go("/app/pieces/"+p.S("id"), "")
	})
	// make another kind of result from the same sources
	a.Member("POST /app/pieces/{id}/turn", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		kind := c.F("kind")
		if kinds[kind] == "" {
			return platform.UserError("Choose a report, slides or a table.")
		}
		if err := a.CheckQuota(c.WSID(), "pieces"); err != nil {
			return err
		}
		id, err := a.DB.Insert("pieces", Row{"workspace_id": c.WSID(), "created_by": c.UID(), "kind": kind, "title": p.S("title"), "goal": p.S("goal"), "topics": p.S("topics"), "look_id": p.I("look_id"), "wiki": p.I("wiki"), "status": "preparing", "created_at": platform.Now(), "updated_at": platform.Now()})
		if err != nil {
			return err
		}
		if _, err := a.DB.Exec("INSERT INTO sources(piece_id,n,name,url,via,text,grid,state) SELECT ?,n,name,url,via,text,grid,state FROM sources WHERE piece_id=?", id, p.I("id")); err != nil {
			return err
		}
		if _, err := a.DB.Run("UPDATE pieces SET status='queued' WHERE id=?", id); err != nil {
			return err
		}
		a.Meter(c.WSID(), "pieces", 1)
		return c.Go("/app/pieces/"+Row{"id": id}.S("id"), "")
	})
	a.Member("POST /app/pieces/{id}/settings", "editor", func(c *ctx) error {
		p, err := s.editable(c)
		if err != nil {
			return err
		}
		to := "/app/pieces/" + p.S("id")
		if l := c.F("look"); l != "" {
			if _, err := a.Record("looks", c.WSID(), num(c, "look")); err != nil {
				return err
			}
			if _, err := a.DB.Run("UPDATE pieces SET look_id=? WHERE id=?", num(c, "look"), p.I("id")); err != nil {
				return err
			}
			return c.Go(to, "New look.")
		}
		if !owns(c, p) {
			return platform.ErrForbidden
		}
		if c.F("delete") != "" {
			if _, err := a.DB.Run("DELETE FROM pieces WHERE id=?", p.I("id")); err != nil {
				return err
			}
			c.Audit("pieces.delete", p.S("title"))
			return c.Go("/app/pieces", "Piece deleted.")
		}
		access, link := c.F("access"), ""
		switch access {
		case "public":
			if link = p.S("link"); link == "" {
				link = platform.Token(16)
			}
		case "team", "private":
		default:
			return platform.UserError("Choose who can see this piece.")
		}
		if _, err := a.DB.Run("UPDATE pieces SET access=?,link=? WHERE id=?", access, link, p.I("id")); err != nil {
			return err
		}
		c.Audit("pieces.access", p.S("title")+": "+access)
		return c.Go(to, map[string]string{"public": "Published. Anyone with the link can see it.", "team": "The workspace can see this piece. Editors can change it.", "private": "Only the author can see this piece."}[access])
	})
	shared := func(c *ctx) (Row, error) {
		p, err := a.DB.One("SELECT p.* FROM pieces p JOIN workspaces w ON w.id=p.workspace_id WHERE p.link=? AND p.link<>'' AND p.access='public' AND p.version>0 AND w.status='active'", c.R.PathValue("link"))
		if err == nil && p == nil {
			err = platform.ErrNotFound
		}
		return p, err
	}
	a.Public("GET /s/{link}", func(c *ctx) error {
		p, err := shared(c)
		if err != nil {
			return err
		}
		return s.show(c, p, true)
	})
	a.Public("GET /s/{link}/present", func(c *ctx) error {
		p, err := shared(c)
		if err != nil {
			return err
		}
		c.W.Header().Set("X-Robots-Tag", "noindex")
		return s.present(c, p, "/s/"+p.S("link"))
	})
	// REST API
	view := func(p Row) Row {
		r := Row{}
		for _, k := range []string{"id", "kind", "title", "goal", "status", "problem", "engine", "version", "access", "created_at", "updated_at"} {
			r[k] = p[k]
		}
		return r
	}
	a.API("GET /api/v1/pieces", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT * FROM pieces WHERE workspace_id=? AND (created_by=? OR (access<>'private' AND version>0)) ORDER BY id DESC LIMIT 200", c.WSID(), c.UID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, view(r))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/pieces", "editor", func(c *ctx) error {
		var in struct {
			Kind, Goal, Notes string
			Links, Topics     []string
			Wikipedia         bool
			Look              int64
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object with kind and goal.")
		}
		id, err := s.readOrder(c, in.Kind, in.Goal, strings.Join(in.Topics, "\n"), strings.Join(in.Links, "\n"), in.Notes, in.Look, in.Wikipedia)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusAccepted, Row{"id": id, "status": "queued"})
	})
	a.API("GET /api/v1/pieces/{id}", "viewer", func(c *ctx) error {
		p, _, err := s.piece(c, c.ID("id"))
		if err != nil {
			return err
		}
		out := view(p)
		if p.I("version") > 0 {
			switch p.S("kind") {
			case "deck":
				out["slides"] = deckOf(p.S("doc"))
			case "table":
				out["table"] = tableOf(p.S("doc"))
			default:
				out["markdown"] = p.S("doc")
			}
		}
		ss, err := s.sources(p.I("id"))
		if err != nil {
			return err
		}
		list := []Row{}
		for _, x := range ss {
			list = append(list, Row{"n": x["n"], "name": x["name"], "url": x["url"], "state": x["state"]})
		}
		out["sources"] = list
		return c.JSON(200, out)
	})
}
