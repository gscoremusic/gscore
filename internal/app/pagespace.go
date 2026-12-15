/*
 * pagespace.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
)

/*
 * Spacing the systems of a page evenly.
 *
 * The printed page packs its systems at the top and leaves whatever is over
 * at the foot, which is right for the last page of a piece and wrong for a
 * page in the middle of one: a page of five systems with a hand's breadth
 * of white under them reads as a page somebody forgot to finish. So pages
 * can be spread — their systems set evenly down to the bottom margin — and
 * told how many systems they hold.
 *
 * The pages are the printed ones, numbered as the PDF numbers them, because
 * that is where they exist. They are worked out here exactly as the PDF of
 * whatever is on the screen works them out.
 *
 * What is written is a rule and not page breaks (see model.PageRule): on
 * the bar the first page of the stretch begins at, and on the bar the page
 * after the stretch then begins at, the rule that was in force there put
 * back, so the pages after it go on as they were.
 */

// printedPage is one page of the printed document.
type printedPage struct {
	Number int `json:"number"`
	// First and Last are the bars on it, by index.
	First int `json:"first"`
	Last  int `json:"last"`
	// Systems is how many systems it holds.
	Systems int `json:"systems"`
	// Full is how much of the page the music fills, nought to one.
	Full float64 `json:"full"`
	// Spread says its systems are spread to its foot, and Fixed that a
	// page rule begins with it.
	Spread bool `json:"spread"`
	Fixed  bool `json:"fixed"`
	// Rule is the page rule over it.
	Rule model.PageRule `json:"rule"`
}

// docOnScreen is the document being looked at, laid out as it prints: the
// score, or the part on the screen. The caller holds the lock.
func (a *App) docOnScreen() (*model.Score, bool) {
	if a.showingSheet() != nil {
		return sheetOf(a.score, a.sheet), true
	}
	return a.score, false
}

// printedPages lays a document out as the PDF of it is laid out and says
// what is on each page.
//
// page is the paper it is printed on: a part's is model.PartPage.
func printedPages(doc *model.Score, part bool, page model.Page) []printedPage {
	paper := paperFor(page)
	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.ShowMeasureNumbers = true
	eopt.ShowPartNames = !part
	po, eo := gpdf.Fit(doc, paper, eopt)
	lay := engrave.Engrave(doc, eo)
	usable := (po.PageHeight - po.MarginTop - po.MarginBottom) / po.StaffSpace
	if usable <= 0 {
		return nil
	}
	var out []printedPage
	for _, b := range gpdf.PageBands(lay, po) {
		// How much of this page the music may fill: its own margins,
		// where its rule gives it some.
		usable := (po.PageHeight - b.MarginTop - b.MarginBottom) / po.StaffSpace
		if usable <= 0 {
			usable = 1
		}
		pg := printedPage{First: -1, Spread: b.Gap > 0}
		bottom := b.Top
		for _, sys := range lay.Systems {
			if sys.Top < b.Top-0.6 || sys.Top >= b.Bottom {
				continue
			}
			if pg.First < 0 {
				pg.First = sys.First
				pg.Fixed = sys.StartsPage
				pg.Rule = sys.Pages
			}
			pg.Last = sys.Last
			pg.Systems++
			bottom = sys.Bottom
		}
		if pg.First < 0 {
			continue
		}
		pg.Full = (bottom - b.Top) / usable
		if pg.Full > 1 {
			pg.Full = 1
		}
		pg.Number = len(out) + 1
		out = append(out, pg)
	}
	return out
}

// pagesNow is the pages of what is on the screen. The caller holds the lock.
func (a *App) pagesNow() []printedPage {
	doc, part := a.docOnScreen()
	page, _ := a.pageOnScreen()
	return printedPages(doc, part, page)
}

// pageRuleAt is the page rule written at a bar of what is on the screen,
// or nil. The caller holds the lock.
func (a *App) pageRuleAt(at int) *model.PageRule {
	if sh := a.showingSheet(); sh != nil {
		for _, r := range sh.Pages {
			if r.At == at {
				rule := r.PageRule
				return &rule
			}
		}
		return nil
	}
	for _, p := range a.score.Parts {
		if at < len(p.Measures) && p.Measures[at].Pages != nil {
			rule := *p.Measures[at].Pages
			return &rule
		}
	}
	return nil
}

// pageRuleOver is the page rule in force over a bar: the last written at
// it or before it, or the program's own.
func (a *App) pageRuleOver(at int) model.PageRule {
	for ; at >= 0; at-- {
		if r := a.pageRuleAt(at); r != nil {
			return *r
		}
	}
	return model.PageRule{}
}

// setPageRule writes a page rule at a bar, or takes it away where rule is
// nil, on whichever document is being looked at: the part's own list, or
// every staff of the score.
func (a *App) setPageRule(at int, rule *model.PageRule) {
	if sh := a.showingSheet(); sh != nil {
		kept := sh.Pages[:0]
		for _, r := range sh.Pages {
			if r.At != at {
				kept = append(kept, r)
			}
		}
		if rule != nil {
			kept = append(kept, model.PageRuleAt{At: at, PageRule: *rule})
		}
		sort.Slice(kept, func(i, j int) bool { return kept[i].At < kept[j].At })
		if len(kept) == 0 {
			kept = nil
		}
		sh.Pages = kept
		return
	}
	for _, p := range a.score.Parts {
		if at < len(p.Measures) {
			if rule == nil {
				p.Measures[at].Pages = nil
			} else {
				r := *rule
				p.Measures[at].Pages = &r
			}
		}
	}
}

// handlePages reads the printed pages of what is on the screen, or spaces
// some of them.
//
//	from, to      the pages, numbered as printed; from the first where
//	              from is unsaid, and where to is, from on to the end with
//	              the pages the music then takes following the rule too
//	systems=N     N systems on each page, or fewer where N will not fit
//	systems=fit   as many as fit on each
//	systems=keep  as many as they hold by the rule over them (the default)
//	full=P        spread only the pages more than P per cent full (60)
//	marginTop=M, marginBottom=M
//	              the top and bottom margins of the pages, in mm, nought
//	              for the paper's own; unsaid, they keep the ones over them
//	clear=1       back to as they fall: packed at the top, as many as fit
func (a *App) handlePages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		defer a.mu.Unlock()
		a.writePages(w)
		return
	case http.MethodPost:
	default:
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()

	a.lock()
	defer a.mu.Unlock()

	pages := a.pagesNow()
	if len(pages) == 0 {
		http.Error(w, "there is nothing written yet", http.StatusBadRequest)
		return
	}
	page := func(name string, fallback int) (int, bool) {
		v := strings.TrimSpace(q.Get(name))
		if v == "" {
			return fallback, true
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > len(pages) {
			http.Error(w, "there is no page "+v+": the document has "+
				strconv.Itoa(len(pages)), http.StatusBadRequest)
			return 0, false
		}
		return n, true
	}
	from, ok := page("from", 1)
	if !ok {
		return
	}
	to, ok := page("to", len(pages))
	if !ok {
		return
	}
	if to < from {
		from, to = to, from
	}

	var rule model.PageRule
	if q.Get("clear") != "1" {
		rule = model.PageRule{Spread: true, Full: 0.6}
		if v := q.Get("full"); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f > 100 {
				http.Error(w, "full is a percentage, 0 to 100", http.StatusBadRequest)
				return
			}
			rule.Full = f / 100
		}
		switch how := q.Get("systems"); how {
		case "", "keep":
			rule.Systems = pages[from-1].Rule.Systems
		case "fit":
		default:
			n, err := strconv.Atoi(how)
			if err != nil || n < 1 || n > 64 {
				http.Error(w, "systems is a number of systems, fit or keep",
					http.StatusBadRequest)
				return
			}
			rule.Systems = n
		}
		for _, m := range []struct {
			name string
			to   *float64
			kept float64
		}{
			{"marginTop", &rule.MarginTop, pages[from-1].Rule.MarginTop},
			{"marginBottom", &rule.MarginBottom, pages[from-1].Rule.MarginBottom},
		} {
			v := strings.TrimSpace(q.Get(m.name))
			if v == "" {
				*m.to = m.kept
				continue
			}
			mm, err := strconv.ParseFloat(v, 64)
			if err != nil || mm < 0 || mm > 150 {
				http.Error(w, m.name+" is a margin in millimetres, 0 to 150, "+
					"0 for the paper's own", http.StatusBadRequest)
				return
			}
			*m.to = mm
		}
	}

	// The rule the pages after the stretch go on with, where it has an
	// end: one of their own where it begins on the bar after it, or else
	// the one over that bar. A stretch that was the last page or pages
	// has an end too, when it was given one, since the pages the music
	// then takes are not the ones that were asked for.
	first, last := pages[from-1].First, pages[to-1].Last
	var after *model.PageRule
	if q.Get("to") != "" || to < len(pages) {
		r := a.pageRuleOver(last + 1)
		after = &r
	}
	for at := first; at <= last; at++ {
		a.setPageRule(at, nil)
	}
	if to < len(pages) {
		a.setPageRule(pages[to].First, nil)
	}

	// The stretch's own rule, where it is not the one over it already: a
	// rule written for nothing would begin a page where none need begin.
	if first == 0 && rule.IsZero() {
		a.setPageRule(0, nil)
	} else if first == 0 || a.pageRuleOver(first-1) != rule || pages[from-1].Fixed {
		a.setPageRule(first, &rule)
	}

	// And the rule after it put back, on the bar the page after the
	// stretch now begins at: the pages are laid out again to find it, the
	// stretch being the same number of pages it was.
	if after != nil {
		now := a.pagesNow()
		if k := to; k < len(now) {
			if *after != rule || to < len(pages) && pages[to].Fixed {
				a.setPageRule(now[k].First, after)
			}
		}
	}
	a.writePages(w)
}

// writePages sends the pages as they now stand. The caller holds the lock.
func (a *App) writePages(w http.ResponseWriter) {
	of := ""
	if sh := a.showingSheet(); sh != nil {
		of = sh.Name
	}
	pages := a.pagesNow()
	if pages == nil {
		pages = []printedPage{}
	}
	writeJSON(w, map[string]any{"pages": pages, "of": of})
}
