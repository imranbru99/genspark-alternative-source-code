package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Article is an encyclopedia entry.
type Article struct{ Title, URL, Text string }

// Articles searches Wikipedia and returns the plain text of the best entries.
func Articles(ctx context.Context, topic string, n int) ([]Article, error) {
	const api = "https://en.wikipedia.org/w/api.php?action=query&format=json&"
	b, _, err := get(ctx, api+"list=search&srlimit=3&srprop=&srsearch="+url.QueryEscape(cut(topic, 250)), false)
	if err != nil {
		return nil, err
	}
	var found struct {
		Query struct{ Search []struct{ Title string } }
	}
	if err := json.Unmarshal([]byte(b), &found); err != nil {
		return nil, err
	}
	out := []Article{}
	for _, f := range found.Query.Search {
		if len(out) == n {
			break
		}
		b, _, err := get(ctx, api+"prop=extracts%7Cinfo&inprop=url&explaintext=1&exlimit=1&redirects=1&titles="+url.QueryEscape(f.Title), false)
		if err != nil {
			return out, err
		}
		var d struct {
			Query struct {
				Pages map[string]struct{ Title, Extract, Fullurl string }
			}
		}
		if err := json.Unmarshal([]byte(b), &d); err != nil {
			return out, err
		}
		for _, p := range d.Query.Pages {
			if t := strings.TrimSpace(p.Extract); len(t) > 80 {
				out = append(out, Article{p.Title, p.Fullurl, t})
			}
		}
	}
	return out, nil
}

var (
	tableRe = regexp.MustCompile(`(?is)<table\b.*?</table>`)
	rowRe   = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	cellRe  = regexp.MustCompile(`(?is)<t[hd]\b[^>]*>(.*?)</t[hd]>`)
)

// Page is a web page as text, with its title and largest table.
type Page struct {
	Title, Text string
	Table       [][]string
}

// FetchPage reads a web page. Private addresses are refused unless allowed.
func FetchPage(ctx context.Context, address string, private bool) (Page, error) {
	b, ct, err := get(ctx, address, private)
	if err != nil {
		return Page{}, err
	}
	if strings.Contains(ct, "html") || (ct == "" && strings.HasPrefix(strings.TrimSpace(b), "<")) {
		return ReadHTML(b), nil
	}
	if ct != "" && !strings.HasPrefix(ct, "text/") && !strings.Contains(ct, "json") && !strings.Contains(ct, "xml") {
		return Page{}, fmt.Errorf("cannot read %s content", ct)
	}
	return Page{Text: strings.TrimSpace(b)}, nil
}

// ReadHTML turns HTML into a page.
func ReadHTML(h string) Page {
	p := Page{Text: Text(h)}
	if m := titleRe.FindStringSubmatch(h); m != nil {
		p.Title = strings.TrimSpace(spaceRe.ReplaceAllString(html.UnescapeString(m[1]), " "))
	}
	for _, t := range tableRe.FindAllString(h, 20) {
		rows := [][]string{}
		for _, r := range rowRe.FindAllStringSubmatch(t, 1000) {
			cells := []string{}
			for _, c := range cellRe.FindAllStringSubmatch(r[1], 30) {
				cells = append(cells, strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(c[1], " "))), " "))
			}
			if len(cells) > 1 {
				rows = append(rows, cells)
			}
		}
		if len(rows) > 2 && len(rows) > len(p.Table) {
			p.Table = rows
		}
	}
	return p
}
