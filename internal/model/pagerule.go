/*
 * pagerule.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

// PageRule is how the printed pages are laid out from a bar on.
//
// A rule and not a list of page breaks, because the pages of a printed
// score are not fixed things: the type is chosen to fit the paper, and a
// bar written in the middle moves every line after it. Six systems to a
// page is six systems to a page whatever size they come out, where page
// breaks written at the bars that began pages once are in the wrong places
// the moment anything moves.
//
// The bar that carries one begins a page, and the rule holds until the next
// bar that carries one — which is how one page alone is changed: a rule on
// its first bar, and the rule that was in force before put back on the
// first bar of the page after it.
type PageRule struct {
	// Systems is how many systems go on each page, or nought for as many
	// as fit.
	Systems int `json:",omitempty"`
	// Spread sets the systems of each page down to its foot, evenly,
	// rather than packed at the top — on the pages whose music fills more
	// than Full of them, nought to one. A last page holding two systems is
	// left at the top: spread down a whole sheet it looks like a mistake.
	Spread bool    `json:",omitempty"`
	Full   float64 `json:",omitempty"`

	// MarginTop and MarginBottom are the top and bottom margins of each
	// page, in millimetres, or nought for the paper's own. More room over
	// the music of the first page, say, or less under the last.
	//
	// The top and the bottom and not the sides: how wide a system is gets
	// settled when the music is laid into lines, before anything says
	// which page each line will fall on, so the sides are the paper's —
	// the score's, or a part's own.
	MarginTop    float64 `json:",omitempty"`
	MarginBottom float64 `json:",omitempty"`
}

// PageRuleAt is a page rule and the bar it begins at, as a part keeps its
// own.
type PageRuleAt struct {
	At int
	PageRule
}

// IsZero says the rule is the program's own: as many systems as fit, at
// the top of the page.
func (r PageRule) IsZero() bool { return r == PageRule{} }
