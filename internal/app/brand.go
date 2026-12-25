// Package app contains the product modules.
package app

import "github.com/imranbru99/genspark-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Trestle", Tagline: "From sources to something you can show",
	Description: "Trestle is a self-hosted workbench that turns links, notes and encyclopedia articles into a sourced report, a slide deck or a data table. Watch it being made, edit every part and share the result.",
	Repo:        "https://github.com/imranbru99/genspark-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "file", Title: "Reports with sources", Text: "Clear sections in Markdown, with a number after each claim that leads to the source it came from."},
		{Icon: "layers", Title: "Slide decks", Text: "Real slides in your colours. Edit them one by one, present full screen, print to PDF or download one HTML file."},
		{Icon: "list", Title: "Data tables", Text: "Facts lined up in rows and columns. Edit cells, add rows, sort, and export as CSV."},
		{Icon: "check", Title: "Figure check", Text: "Trestle compares the numbers in the result with the sources and lists those of two or more digits that it cannot find there."},
		{Icon: "share", Title: "One set of sources, three results", Text: "Turn a report into slides or a table without gathering the material again."},
		{Icon: "clock", Title: "Versions and sharing", Text: "Go back to any version. Keep a result private, share it with the workspace or publish a link."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "For texts written to fit your goal, yes. Connect any endpoint that follows the OpenAI format. Without one, Trestle picks the key sentences of your sources word for word, and takes over tables it finds in pages and notes."},
		{Q: "Where does the material come from?", A: "From the links and notes you add, and from English Wikipedia when you switch it on. Trestle does not search the whole web."},
		{Q: "Are the numbers right?", A: "The figure check finds numbers of two or more digits that appear in no source. It cannot tell whether a number from a source is used in the right place, so read before you publish."},
		{Q: "What counts as a piece in my plan?", A: "Every report, deck or table that is made, also when you make it again or turn it into another format, and every change by request. Editing by hand is free."},
		{Q: "Can I open a deck in PowerPoint?", A: "No. Decks are web slides. You can present them in any browser, print them to PDF or download them as a single HTML file."},
		{Q: "What is sent to the model provider?", A: "Your goal and extracts of the sources of that one piece."},
		{Q: "Is Trestle the same as Genspark?", A: "No. It is an independent project with its own code and has no connection to Genspark."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Bench", Blurb: "For your own first pieces.", Limits: map[string]int64{"pieces": 20, "seats": 2}, Perks: []string{"20 pieces a month", "All three formats", "2 seats"}},
		{Key: "team", Name: "Workshop", Blurb: "For teams that present every week.", Price: 2500, Limits: map[string]int64{"pieces": 600, "seats": 15}, Perks: []string{"600 pieces a month", "Your own looks and briefs", "15 seats"}},
		{Key: "org", Name: "Factory", Blurb: "For agencies and large teams.", Price: 12900, Limits: map[string]int64{"pieces": -1, "seats": -1}, Perks: []string{"Unlimited pieces", "Unlimited seats", "REST API for every format"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/pieces", Label: "Pieces", Icon: "layers", Min: "viewer"}, {Href: "/app/briefs", Label: "Briefs", Icon: "list", Min: "viewer"}, {Href: "/app/looks", Label: "Looks", Icon: "play", Min: "viewer"},
	},
	Metrics: map[string]string{"pieces": "pieces"},
	Post: platform.Post{Title: "Start with the last slide", Summary: "A report gets shorter when you write the end first.",
		Body: "People often collect material until the time is used up and then ask what it means. The result is long, and the reader has to do the last step alone.\n\nTurn it round. Write the one sentence that your reader should repeat to somebody else. Then look for the figures that support it, and for the one that speaks against it. Show both.\n\nIn Trestle each figure keeps its source. If you cannot say where a number comes from, leave it out. Nobody misses it, and nobody can take the rest apart because of it."},
	About:     []string{"Research is only finished when somebody else can use it. Trestle starts with the result: a page to read, slides to show or a table to work with.", "Every result keeps its sources, so that the next person can check it."},
	DocsIntro: "Order reports, decks and tables from your own apps and collect the finished result.",
}
