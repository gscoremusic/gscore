/*
 * main.go - assembles the gscore web site.
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

/*
 * What this does, and what it deliberately does not.
 *
 * The music on the site is engraved by gscore itself: web/build.sh runs the
 * real binary over samples/ and writes a self-contained page for each piece,
 * the same page anybody gets from "Export as a web page". This program takes
 * those pages apart for the drawing and the performance inside them, drops
 * both into the front page, and renders the documentation.
 *
 * It does not engrave anything. Resolving a score into notes and times is
 * the program's job and is tested as such; a site builder that did it again,
 * slightly differently, would be a second answer to the same question and
 * the one nobody checks.
 */

package main

import (
	"bytes"
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghtml "github.com/yuin/goldmark/renderer/html"
)

func main() {
	var (
		out     = flag.String("out", "web/dist", "the directory to build into")
		site    = flag.String("site", "web/site", "the page shells and their assets")
		docsDir = flag.String("docs", "docs", "the markdown to publish")
		samples = flag.String("samples", "samples", "the scores to show")
		version = flag.String("version", "", "what to print as the version")
	)
	flag.Parse()

	if err := run(*out, *site, *docsDir, *samples, *version); err != nil {
		fmt.Fprintln(os.Stderr, "mksite:", err)
		os.Exit(1)
	}
}

func run(out, site, docsDir, samples, version string) error {
	pieces, err := readPieces(samples, filepath.Join(out, "scores"))
	if err != nil {
		return err
	}
	if len(pieces) == 0 {
		return fmt.Errorf("no scores were built into %s/scores", out)
	}
	if err := writeLanding(out, site, version, pieces); err != nil {
		return err
	}
	if err := writeGallery(out, site, pieces); err != nil {
		return err
	}
	if err := writePage(out, site, "embed.html", "Embed it"); err != nil {
		return err
	}
	if err := writeAcid(out, site); err != nil {
		return err
	}
	return writeDocs(out, site, docsDir)
}

// writeAcid puts the page about the Scorewriter Acid Test at acid/, beside
// the results page and the zip that build.sh copied there.
//
// The test is a project of its own, so the site does not run it; it
// publishes a snapshot kept in web/acid/. Without that snapshot the page
// would offer two links to files that are not there, so the build stops
// instead. The shell's navigation links to acid/ from every page.
func writeAcid(out, site string) error {
	dir := filepath.Join(out, "acid")
	for _, f := range []string{"report.html", "scorewriter-acid-test.zip"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return fmt.Errorf("the acid test snapshot is incomplete: %w (see web/acid/update.sh)", err)
		}
	}
	body, err := os.ReadFile(filepath.Join(site, "acid.html.in"))
	if err != nil {
		return err
	}
	page, err := shellPage(site, "The Scorewriter Acid Test", "../",
		strings.ReplaceAll(string(body), "@ROOT@", "../"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644)
}

// writePage puts one of the site's own written pages into the shell the
// documentation uses.
//
// The body is kept as HTML rather than as markdown because these pages
// are tools and not prose: the embedding page has a textarea, a preview
// and a script of its own, and none of that survives being written as
// markdown.
func writePage(out, site, name, title string) error {
	body, err := os.ReadFile(filepath.Join(site, name+".in"))
	if err != nil {
		return err
	}
	// At the top of the site, so the shell's links are relative to here.
	//
	// The body's own @ROOT@ markers are filled in here: shellPage fills
	// the shell's before the body goes into it, so a marker written in
	// the body would come out as it stands.
	page, err := shellPage(site, title, "",
		strings.ReplaceAll(string(body), "@ROOT@", ""))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, name), []byte(page), 0o644)
}

/*
 * The scores
 */

// piece is one sample, and everything the site says about it.
type piece struct {
	ID       string // the file's base name, which is also its slug
	Title    string
	Composer string
	Note     string // the first comment line of the ABC, if it reads as prose
	ABC      string // only for a score written as ABC, which fits in a link
	Source   string // the file it was written in, as published
	Kind     string // what that file is: abc, mxl, musicxml, gscore
	SVG      string // lifted out of the page gscore wrote
	Sound    string // the performance, as the JSON gscore wrote
	Ways     []way  // every format it was exported to
}

// way is one file a piece can be had as.
type way struct {
	Label string
	File  string
}

var (
	svgTag = regexp.MustCompile(`(?s)<svg[^>]*class="gscore-score".*?</svg>`)
	// The @font-face the page it came from carries inside it. The base64 of
	// an OpenType face holds no closing brace, so stopping at the first one
	// ends the rule exactly.
	fontFace = regexp.MustCompile(`(?s)@font-face\s*\{[^}]*\}`)
	soundTag = regexp.MustCompile(`(?s)<script id="gscore-sound"[^>]*>(.*?)</script>`)
)

// scoreFile says whether a file in samples/ is a score gscore can read.
func scoreFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".abc", ".mxl", ".musicxml", ".xml", ".mscz", ".mscx", ".nwctxt", ".musx", ".gmn", ".gscore":
		return true
	}
	return false
}

func readPieces(samples, built string) ([]piece, error) {
	all, err := filepath.Glob(filepath.Join(samples, "*"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range all {
		if scoreFile(f) {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	files = inOrder(files, filepath.Join(samples, "ORDER"))

	var out []piece
	for _, f := range files {
		base := filepath.Base(f)
		id := strings.TrimSuffix(base, filepath.Ext(base))
		// Only a score written as ABC can be carried in a link: it is the
		// one format small enough to fit in one. Anything else is shared as
		// the page built for it, which is a few tens of kilobytes and still
		// needs nothing at the other end.
		var abc []byte
		if strings.EqualFold(filepath.Ext(f), ".abc") {
			if abc, err = os.ReadFile(f); err != nil {
				return nil, err
			}
		}
		page, err := os.ReadFile(filepath.Join(built, id+".html"))
		if err != nil {
			// The score did not get a page, which means gscore could not
			// read it. Saying so beats a gallery with a hole in it.
			return nil, fmt.Errorf("%s has no built page: %w", id, err)
		}
		svg := svgTag.Find(page)
		if svg == nil {
			return nil, fmt.Errorf("%s: the built page has no score in it", id)
		}
		// The drawing on its own, for the front page to fetch when it shows
		// this piece. The face it is set in comes out: site.css declares
		// Bravura once for the whole page and every piece is drawn in it,
		// which is the difference between thirty kilobytes and a megabyte
		// and a half. The page and the .svg beside it keep the font, because
		// those are the files somebody downloads and they have to stand on
		// their own wherever they are opened.
		if err := os.WriteFile(filepath.Join(built, id+".inline.svg"),
			fontFace.ReplaceAll(svg, nil), 0o644); err != nil {
			return nil, err
		}

		p := piece{ID: id, ABC: string(abc)}
		p.Title, p.Composer, p.Note = readHeader(string(abc))
		// What gscore itself said the piece is, which is the only thing
		// that can read every format in samples/.
		if said, err := os.ReadFile(filepath.Join(built, id+".txt")); err == nil {
			t, c := described(string(said))
			if t != "" {
				p.Title = t
			}
			if c != "" {
				p.Composer = c
			}
		}
		if p.Title == "" {
			p.Title = id
		}
		p.Kind = strings.TrimPrefix(strings.ToLower(filepath.Ext(f)), ".")
		p.Source = id + "." + p.Kind
		p.Ways = waysFor(built, id)
		out = append(out, p)
	}
	return out, nil
}

// readHeader pulls the title and the credit out of an ABC file, and the
// first line of prose above them if the file opens with one.
func readHeader(abc string) (title, composer, note string) {
	for _, line := range strings.Split(abc, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "T:") && title == "":
			title = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "C:") && composer == "":
			composer = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "%") && note == "":
			s := strings.TrimSpace(strings.TrimLeft(line, "% "))
			// A sentence, not a machine-written banner.
			if len(s) > 20 && !strings.Contains(s, "://") &&
				!strings.HasPrefix(s, "File generated") {
				note = s
			}
		case strings.HasPrefix(line, "K:"):
			return // the header ends at the key
		}
	}
	return
}

// described reads what `gscore -describe` said about a file.
func described(s string) (title, composer string) {
	for _, line := range strings.Split(s, "\n") {
		f := strings.SplitN(strings.TrimSpace(line), " ", 2)
		if len(f) != 2 {
			continue
		}
		switch f[0] {
		case "title":
			if title == "" {
				title = strings.TrimSpace(f[1])
			}
		case "composer":
			if composer == "" {
				composer = strings.TrimSpace(f[1])
			}
		}
	}
	return
}

// waysFor lists the formats a piece was actually exported to, in the order
// somebody is likely to want them.
func waysFor(built, id string) []way {
	want := []way{
		{"web page", id + ".html"},
		{"PDF", id + ".pdf"},
		{"MusicXML", id + ".musicxml"},
		{"LilyPond", id + ".ly"},
		{"MIDI", id + ".mid"},
		{"ABC", id + ".abc"},
		{"MusicXML (original)", id + ".mxl"},
	}
	var out []way
	for _, w := range want {
		if st, err := os.Stat(filepath.Join(built, w.File)); err == nil && st.Size() > 0 {
			out = append(out, w)
		}
	}
	return out
}

/*
 * The front page
 */

func writeLanding(out, site, version string, pieces []piece) error {
	shell, err := os.ReadFile(filepath.Join(site, "index.html.in"))
	if err != nil {
		return err
	}

	var tabs, blocks bytes.Buffer
	for _, p := range pieces {
		fmt.Fprintf(&tabs, "<button type=\"button\" data-id=%q aria-pressed=\"false\">%s</button>\n",
			p.ID, html.EscapeString(p.Title))

		// The drawing is fetched, not written into the page. Inlining every
		// piece put nearly two megabytes of SVG into the front page — a
		// hundred and thirty bars of flute and piano is nine hundred
		// kilobytes on its own — and all but the one being looked at was
		// weight nobody asked for.
		fmt.Fprintf(&blocks, `<div class="piece" data-id=%q data-title=%q data-composer=%q data-note=%q data-file=%q data-src=%q data-kind=%q hidden>
<script type="text/plain" class="abc">%s</script>
<div class="paper"></div>
</div>
`,
			p.ID, p.Title, p.Composer, p.Note, p.ID+".html",
			p.Source, p.Kind,
			escapeForScript(p.ABC))
	}

	page := string(shell)
	page = strings.ReplaceAll(page, "@TABS@", tabs.String())
	page = strings.ReplaceAll(page, "@PIECES@", blocks.String())
	page = strings.ReplaceAll(page, "@VERSION@", html.EscapeString(version))
	return os.WriteFile(filepath.Join(out, "index.html"), []byte(page), 0o644)
}

// escapeForScript keeps text safe inside a <script> block, where the parser
// is looking for a closing tag and nothing else.
func escapeForScript(s string) string {
	return strings.ReplaceAll(s, "</", "<\\/")
}

/*
 * The gallery
 */

func writeGallery(out, site string, pieces []piece) error {
	var body bytes.Buffer
	body.WriteString("<h1>Scores</h1>\n")
	body.WriteString(`<p>Every one of these was engraved by gscore. Each page stands on its own — ` +
		`open it, press play, send it to somebody. There is nothing behind it.</p>` + "\n")
	body.WriteString("<ul class=\"index\">\n")
	for _, p := range pieces {
		fmt.Fprintf(&body, "<li>\n<h3><a href=%q>%s</a></h3>\n",
			p.ID+".html", html.EscapeString(p.Title))
		if p.Composer != "" {
			fmt.Fprintf(&body, "<p>%s</p>\n", html.EscapeString(p.Composer))
		}
		if p.Note != "" {
			fmt.Fprintf(&body, "<p>%s</p>\n", html.EscapeString(p.Note))
		}
		body.WriteString("<p class=\"ways\">")
		for _, w := range p.Ways {
			fmt.Fprintf(&body, "<a href=%q download>%s</a>", w.File, html.EscapeString(w.Label))
		}
		body.WriteString("</p>\n</li>\n")
	}
	body.WriteString("</ul>\n")

	// The gallery is written on the dark page rather than on paper: it is a
	// list of things, not something to read.
	page, err := shellPage(site, "Scores", "../", body.String())
	if err != nil {
		return err
	}
	page = strings.Replace(page, `<article class="sheet">`, `<article>`, 1)
	return os.WriteFile(filepath.Join(out, "scores", "index.html"), []byte(page), 0o644)
}

/*
 * The documentation
 */

var mdLink = regexp.MustCompile(`href="([^":]*)\.md(#[^"]*)?"`)

func writeDocs(out, site, docsDir string) error {
	files, err := filepath.Glob(filepath.Join(docsDir, "*.md"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return fmt.Errorf("no markdown in %s", docsDir)
	}
	groups := docOrder(filepath.Join(docsDir, "ORDER"), files)

	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		// Every heading gets an id made from its own words, so a section can
		// be linked to. A manual is read by being pointed at — "see the
		// scripting section" is a link or it is an instruction to go and
		// scroll — and without this the links in the documentation pointed
		// at headings that had no names to point at.
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(ghtml.WithUnsafe()),
	)

	type entry struct{ name, title, blurb string }
	index := map[string]entry{}

	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := md.Convert(src, &buf); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		// A link from one document to another was written as a path to the
		// markdown, which is right in the repository and a dead end here.
		body := mdLink.ReplaceAllString(buf.String(), `href="$1.html$2"`)
		body = chapterMark(body)

		name := strings.TrimSuffix(filepath.Base(f), ".md")
		title, blurb := summarise(string(src))
		page, err := shellPage(site, title, "../", body)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, "docs", name+".html"),
			[]byte(page), 0o644); err != nil {
			return err
		}
		index[name] = entry{name, title, blurb}
	}

	var body bytes.Buffer
	body.WriteString("<h1>Documentation</h1>\n")
	for _, g := range groups {
		if g.title != "" {
			fmt.Fprintf(&body, "<h2>%s</h2>\n", html.EscapeString(g.title))
		}
		if g.blurb != "" {
			fmt.Fprintf(&body, "<p class=\"group-blurb\">%s</p>\n",
				html.EscapeString(g.blurb))
		}
		body.WriteString("<ul class=\"index\">\n")
		for _, id := range g.ids {
			e, ok := index[id]
			if !ok {
				continue
			}
			fmt.Fprintf(&body,
				"<li>\n<h3><a href=%q>%s</a></h3>\n<p>%s</p>\n</li>\n",
				e.name+".html", html.EscapeString(unbacktick(e.title)),
				html.EscapeString(e.blurb))
		}
		body.WriteString("</ul>\n")
	}

	page, err := shellPage(site, "Documentation", "../", body.String())
	if err != nil {
		return err
	}
	page = strings.Replace(page, `<article class="sheet">`, `<article>`, 1)
	return os.WriteFile(filepath.Join(out, "docs", "index.html"), []byte(page), 0o644)
}

// h1 is the heading a document opens with, which is where the chapter mark
// goes.
var h1 = regexp.MustCompile(`(?s)<h1([^>]*)>(.*?)</h1>`)

// chapterMark puts the program's own mark at the head of a chapter.
//
// Done here and not in the markdown, so that every document gets one without
// anybody remembering to ask: a mark that is on eight pages out of nine looks
// like a mistake on the ninth, and the markdown is also what somebody reads
// in the repository, where an <img> tag at the top of every file is noise.
//
// Decorative, so it is marked as such: a screen reader announcing "gscore
// logo" before the title of every page is reading the furniture aloud.
func chapterMark(body string) string {
	return h1.ReplaceAllString(body,
		`<h1$1><img class="chapter-mark" src="../icon.png" alt="" `+
			`width="170" height="192">$2</h1>`)
}

// docGroup is a run of documents under a heading on the index.
type docGroup struct {
	title string
	blurb string
	ids   []string
}

// docOrder reads docs/ORDER into the groups the index is listed in.
//
// The same idea as samples/ORDER, and for the same reason: alphabetical order
// is an order nobody chose. A reader arriving at the documentation wants the
// quick start first and the internals of the file format last, and sorting by
// file name gives them the opposite.
//
// A line beginning "== " opens a group, and the line after it, in brackets,
// is what that group is for. Everything not named in the file comes last, in
// alphabetical order, so a document added and not listed still appears —
// out of place, but never missing.
func docOrder(orderFile string, files []string) []docGroup {
	idOf := func(p string) string {
		b := filepath.Base(p)
		return strings.TrimSuffix(b, filepath.Ext(b))
	}
	all := map[string]bool{}
	for _, f := range files {
		all[idOf(f)] = true
	}

	raw, err := os.ReadFile(orderFile)
	if err != nil {
		// No ORDER file: one group of everything, as it was before.
		var ids []string
		for _, f := range files {
			ids = append(ids, idOf(f))
		}
		return []docGroup{{ids: ids}}
	}

	var groups []docGroup
	listed := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "== "):
			groups = append(groups, docGroup{title: strings.TrimSpace(line[3:])})
		case strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")"):
			if len(groups) > 0 {
				groups[len(groups)-1].blurb = strings.TrimSpace(line[1 : len(line)-1])
			}
		default:
			// A line that is neither a group, a blurb nor a document is a
			// mistake in the file — a misspelt name, or a blurb that ran
			// over onto a second line and so is not one. Said rather than
			// dropped: a document named wrongly here is a document that
			// quietly stops being listed, and the group it belonged to
			// loses its words with no sign that anything is missing.
			if !all[line] {
				fmt.Fprintf(os.Stderr,
					"docs/ORDER: %q is not a document, a group or a blurb "+
						"on one line\n", line)
				continue
			}
			if listed[line] {
				continue // named twice
			}
			if len(groups) == 0 {
				groups = append(groups, docGroup{})
			}
			listed[line] = true
			i := len(groups) - 1
			groups[i].ids = append(groups[i].ids, line)
		}
	}

	// Anything the file did not mention, so a new document is never lost.
	var rest []string
	for _, f := range files {
		if id := idOf(f); !listed[id] {
			rest = append(rest, id)
		}
	}
	if len(rest) > 0 {
		groups = append(groups, docGroup{title: "Everything else", ids: rest})
	}
	return groups
}

// summarise takes a document's own heading and its first sentence, so the
// index says what each one is without anybody maintaining a second copy of
// the description.
func summarise(src string) (title, blurb string) {
	var para []string
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case title == "" && strings.HasPrefix(line, "# "):
			title = strings.TrimSpace(line[2:])
		case title == "":
			continue // still before the heading
		case len(para) == 0 && (line == "" ||
			strings.HasPrefix(line, "#") || strings.HasPrefix(line, ">") ||
			strings.HasPrefix(line, "<")):
			continue // blank, another heading, a quote, or raw HTML
		case line == "":
			// The paragraph has ended. Markdown is hard-wrapped, so the
			// blurb is the whole of it joined back up: taking the first
			// line alone cut every description off mid-sentence, which on
			// the index read as a page whose text had failed to load.
			return title, firstSentence(strings.Join(para, " "))
		default:
			para = append(para, line)
		}
	}
	return title, firstSentence(strings.Join(para, " "))
}

// firstSentence trims a paragraph down to its opening sentence, where that
// is long enough to say anything on its own.
func firstSentence(s string) string {
	s = unbacktick(strings.TrimSpace(s))
	if i := strings.Index(s, ". "); i > 40 {
		return s[:i+1]
	}
	return s
}

// unbacktick drops the backticks of inline code.
//
// The index escapes what it prints, so `.gscore` arrived on the page with
// its backticks showing. They are markdown's way of saying "this is code",
// and the index has no code formatting to put it in.
func unbacktick(s string) string { return strings.ReplaceAll(s, "`", "") }

/*
 * The shell both of them sit in
 */

func shellPage(site, title, root, body string) (string, error) {
	shell, err := os.ReadFile(filepath.Join(site, "doc.html.in"))
	if err != nil {
		return "", err
	}
	page := string(shell)
	page = strings.ReplaceAll(page, "@TITLE@", html.EscapeString(title))
	page = strings.ReplaceAll(page, "@ROOT@", root)
	page = strings.ReplaceAll(page, "@BODY@", body)
	return page, nil
}

// inOrder puts the scores in the order samples/ORDER asks for.
//
// Alphabetical is an accident, and the first piece on the front page is the
// one a visitor judges the program by. So the order is written down, and
// anything the file does not mention follows after it.
func inOrder(files []string, orderFile string) []string {
	raw, err := os.ReadFile(orderFile)
	if err != nil {
		return files
	}
	rank := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, seen := rank[line]; !seen {
			rank[line] = len(rank)
		}
	}
	idOf := func(p string) string {
		b := filepath.Base(p)
		return strings.TrimSuffix(b, filepath.Ext(b))
	}
	sort.SliceStable(files, func(i, j int) bool {
		ri, oki := rank[idOf(files[i])]
		rj, okj := rank[idOf(files[j])]
		switch {
		case oki && okj:
			return ri < rj
		case oki:
			return true
		case okj:
			return false
		}
		return files[i] < files[j]
	})
	return files
}
