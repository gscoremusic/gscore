/*
 * templates.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Starting a score from a template.
 *
 * File ▸ New offers the ensembles a score is usually written for — a string
 * quartet, a choir with piano, a big band — already laid out: the staves in
 * score order, each family bracketed, a piano on its two staves. They are
 * made the way the Setup dialog makes them, from a list of instruments, so
 * a template here is nothing but that list and a name.
 *
 * And a person's own: any score saved with File ▸ Save as Template goes in
 * Gscore/Templates beside their scores, as an ordinary .gscore, and is
 * offered with the others from then on. A folder in there is a section of
 * its own — Templates/Jazz/Quintet.gscore is offered under "Jazz" — so
 * somebody with a great many can sort them the way they think of them, by
 * moving files about or by naming a section when saving. Taking one copies it into a new,
 * untitled score — saving afterwards asks where, and never writes over the
 * template itself.
 */

package app

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/render/svg"
)

// builtinTemplate is an ensemble gscore offers: its name, the group it is
// listed under, and the instruments, each as the Setup dialog names it.
type builtinTemplate struct {
	ID          string
	Category    string
	Name        string
	Instruments []string
}

// The groups, in the order they are shown.
var templateCategories = []string{
	"Solo", "Chamber", "Choral", "Orchestral", "Band", "Jazz", "Popular",
}

// Shorthands for the lists below.
var (
	stringSection = []string{"strings.violin", "strings.violin", "strings.viola",
		"strings.cello", "strings.contrabass"}
	satb = []string{"voice.soprano", "voice.alto", "voice.tenor", "voice.bass"}
)

func with(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func times(n int, id string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = id
	}
	return out
}

var builtinTemplates = []builtinTemplate{
	{"blank", "", "Blank", nil},

	{"piano", "Solo", "Piano", []string{"keyboard.piano"}},
	{"organ", "Solo", "Organ", []string{"keyboard.organ"}},
	{"harp", "Solo", "Harp", []string{"pluck.harp"}},
	{"guitar", "Solo", "Guitar", []string{"pluck.guitar"}},
	{"guitar-tab", "Solo", "Guitar Tablature", []string{"pluck.guitar/tab"}},
	{"guitar-both", "Solo", "Guitar, Notation and Tab", []string{"pluck.guitar/both"}},
	{"bass-tab", "Solo", "Bass Guitar Tablature", []string{"pluck.bass.electric/tab"}},
	{"voice-piano", "Solo", "Voice and Piano", []string{"voice", "keyboard.piano"}},
	{"violin-piano", "Solo", "Violin and Piano", []string{"strings.violin", "keyboard.piano"}},
	{"cello-piano", "Solo", "Cello and Piano", []string{"strings.cello", "keyboard.piano"}},
	{"flute-piano", "Solo", "Flute and Piano", []string{"wind.flutes.flute", "keyboard.piano"}},
	{"clarinet-piano", "Solo", "Clarinet and Piano", []string{"wind.reed.clarinet.bflat", "keyboard.piano"}},
	{"trumpet-piano", "Solo", "Trumpet and Piano", []string{"brass.trumpet.bflat", "keyboard.piano"}},

	{"string-trio", "Chamber", "String Trio", []string{"strings.violin", "strings.viola", "strings.cello"}},
	{"string-quartet", "Chamber", "String Quartet", stringSection[:4]},
	{"string-quintet", "Chamber", "String Quintet", []string{"strings.violin", "strings.violin",
		"strings.viola", "strings.viola", "strings.cello"}},
	{"string-sextet", "Chamber", "String Sextet", []string{"strings.violin", "strings.violin",
		"strings.viola", "strings.viola", "strings.cello", "strings.cello"}},
	{"piano-trio", "Chamber", "Piano Trio", []string{"strings.violin", "strings.cello", "keyboard.piano"}},
	{"piano-quartet", "Chamber", "Piano Quartet", []string{"strings.violin", "strings.viola",
		"strings.cello", "keyboard.piano"}},
	{"piano-quintet", "Chamber", "Piano Quintet", with(stringSection[:4], []string{"keyboard.piano"})},
	{"pierrot", "Chamber", "Pierrot Ensemble", []string{"wind.flutes.flute", "wind.reed.clarinet.bflat",
		"strings.violin", "strings.cello", "keyboard.piano"}},
	{"woodwind-trio", "Chamber", "Woodwind Trio", []string{"wind.reed.oboe", "wind.reed.clarinet.bflat",
		"wind.reed.bassoon"}},
	{"woodwind-quartet", "Chamber", "Woodwind Quartet", []string{"wind.flutes.flute", "wind.reed.oboe",
		"wind.reed.clarinet.bflat", "wind.reed.bassoon"}},
	{"woodwind-quintet", "Chamber", "Woodwind Quintet", []string{"wind.flutes.flute", "wind.reed.oboe",
		"wind.reed.clarinet.bflat", "brass.french-horn", "wind.reed.bassoon"}},
	{"sax-quartet", "Chamber", "Saxophone Quartet", []string{"wind.reed.saxophone.soprano",
		"wind.reed.saxophone.alto", "wind.reed.saxophone.tenor", "wind.reed.saxophone.baritone"}},
	{"brass-trio", "Chamber", "Brass Trio", []string{"brass.trumpet.bflat", "brass.french-horn", "brass.trombone"}},
	{"brass-quartet", "Chamber", "Brass Quartet", []string{"brass.trumpet.bflat", "brass.trumpet.bflat",
		"brass.french-horn", "brass.trombone"}},
	{"brass-quintet", "Chamber", "Brass Quintet", []string{"brass.trumpet.bflat", "brass.trumpet.bflat",
		"brass.french-horn", "brass.trombone", "brass.tuba"}},

	{"satb", "Choral", "SATB a cappella", satb},
	{"satb-piano", "Choral", "SATB with Piano", with(satb, []string{"keyboard.piano"})},
	{"ssa", "Choral", "SSA a cappella", []string{"voice.soprano", "voice.soprano", "voice.alto"}},
	{"ssa-piano", "Choral", "SSA with Piano", []string{"voice.soprano", "voice.soprano", "voice.alto", "keyboard.piano"}},
	{"ttb", "Choral", "TTB a cappella", []string{"voice.tenor", "voice.tenor", "voice.bass"}},
	{"ttb-piano", "Choral", "TTB with Piano", []string{"voice.tenor", "voice.tenor", "voice.bass", "keyboard.piano"}},

	{"string-orchestra", "Orchestral", "String Orchestra", stringSection},
	{"chamber-orchestra", "Orchestral", "Chamber Orchestra", with([]string{"wind.flutes.flute", "wind.reed.oboe",
		"wind.reed.clarinet.bflat", "wind.reed.bassoon", "brass.french-horn", "brass.french-horn"}, stringSection)},
	{"classical-orchestra", "Orchestral", "Classical Orchestra", with(
		times(2, "wind.flutes.flute"), times(2, "wind.reed.oboe"), times(2, "wind.reed.clarinet.bflat"),
		times(2, "wind.reed.bassoon"), times(2, "brass.french-horn"), times(2, "brass.trumpet.bflat"),
		[]string{"pitched-percussion.timpani"}, stringSection)},
	{"romantic-orchestra", "Orchestral", "Romantic Orchestra", with(
		times(2, "wind.flutes.flute"), times(2, "wind.reed.oboe"), times(2, "wind.reed.clarinet.bflat"),
		times(2, "wind.reed.bassoon"), times(4, "brass.french-horn"), times(2, "brass.trumpet.bflat"),
		times(2, "brass.trombone"), []string{"brass.trombone.bass", "brass.tuba", "pitched-percussion.timpani"},
		stringSection)},
	{"modern-orchestra", "Orchestral", "Modern Orchestra", with(
		[]string{"wind.flutes.flute.piccolo"}, times(2, "wind.flutes.flute"), times(2, "wind.reed.oboe"),
		[]string{"wind.reed.english-horn"}, times(2, "wind.reed.clarinet.bflat"), []string{"wind.reed.clarinet.bass"},
		times(2, "wind.reed.bassoon"), []string{"wind.reed.contrabassoon"}, times(4, "brass.french-horn"),
		times(3, "brass.trumpet.bflat"), times(2, "brass.trombone"), []string{"brass.trombone.bass", "brass.tuba",
			"pitched-percussion.timpani", "drum.snare-drum", "pitched-percussion.glockenspiel", "pluck.harp",
			"keyboard.celesta"}, stringSection)},

	{"concert-band", "Band", "Concert Band", with(
		[]string{"wind.flutes.flute.piccolo"}, times(2, "wind.flutes.flute"), []string{"wind.reed.oboe",
			"wind.reed.bassoon"}, times(3, "wind.reed.clarinet.bflat"), []string{"wind.reed.clarinet.bass"},
		times(2, "wind.reed.saxophone.alto"), []string{"wind.reed.saxophone.tenor", "wind.reed.saxophone.baritone"},
		times(3, "brass.trumpet.bflat"), times(4, "brass.french-horn"), times(3, "brass.trombone"),
		[]string{"brass.euphonium", "brass.tuba", "pitched-percussion.timpani", "drum.snare-drum",
			"drum.bass-drum", "pitched-percussion.glockenspiel"})},
	{"brass-band", "Band", "Brass Band", with(
		times(4, "brass.cornet"), []string{"brass.flugelhorn"}, times(3, "brass.alto-horn"),
		times(2, "brass.baritone-horn"), times(2, "brass.trombone"), []string{"brass.trombone.bass"},
		times(2, "brass.euphonium"), times(2, "brass.tuba"), []string{"pitched-percussion.timpani", "drum.snare-drum"})},
	{"marching-band", "Band", "Marching Band", with(
		[]string{"wind.flutes.flute.piccolo"}, times(2, "wind.reed.clarinet.bflat"),
		times(2, "wind.reed.saxophone.alto"), []string{"wind.reed.saxophone.tenor"},
		times(3, "brass.trumpet.bflat"), []string{"brass.mellophone"}, times(2, "brass.trombone"),
		[]string{"brass.baritone-horn", "brass.sousaphone", "drum.snare-drum", "drum.tenor-drum",
			"drum.bass-drum", "metal.cymbal.clash"})},

	{"lead-sheet", "Jazz", "Lead Sheet", nil},
	{"jazz-combo", "Jazz", "Jazz Combo", []string{"brass.trumpet.bflat", "wind.reed.saxophone.tenor",
		"keyboard.piano", "strings.contrabass", "drum.group.set"}},
	{"big-band", "Jazz", "Big Band", with(
		times(2, "wind.reed.saxophone.alto"), times(2, "wind.reed.saxophone.tenor"),
		[]string{"wind.reed.saxophone.baritone"}, times(4, "brass.trumpet.bflat"), times(3, "brass.trombone"),
		[]string{"brass.trombone.bass", "pluck.guitar", "keyboard.piano", "strings.contrabass", "drum.group.set"})},

	{"rock-band", "Popular", "Rock Band", []string{"voice.vocals", "pluck.guitar.electric/both",
		"pluck.guitar.electric/both", "pluck.bass.electric/both", "drum.group.set"}},
	{"guitar-band-tab", "Popular", "Guitars, Bass and Drums (tab)", []string{"pluck.guitar.electric/tab",
		"pluck.guitar.electric/tab", "pluck.bass.electric/tab", "drum.group.set"}},
	{"singer-songwriter", "Popular", "Voice and Guitar", []string{"voice.vocals", "pluck.guitar.acoustic/both"}},
	{"pop-band", "Popular", "Pop Band", []string{"voice.vocals", "keyboard.piano", "pluck.guitar.electric",
		"pluck.bass.electric", "drum.group.set"}},
}

func builtinByID(id string) (builtinTemplate, bool) {
	for _, t := range builtinTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return builtinTemplate{}, false
}

// templateScore makes the score a built-in template stands for.
func templateScore(t builtinTemplate) (*model.Score, error) {
	s := model.NewScore()
	if len(t.Instruments) == 0 {
		if t.ID == "lead-sheet" {
			s.Parts[0].Name = ""
			// Set by hand, as a lead sheet is: the music in Petaluma and
			// the chords in its script.
			s.MusicFont, s.ChordFont = "Petaluma", "Petaluma Script"
			// A lead sheet is a melody with its chords over it, four bars
			// to a line, which is how a fake book sets one. Said as the
			// score's own limit rather than as line breaks, so it holds for
			// every bar written after these and can be changed in Page
			// setup like any other score's.
			for len(s.Parts[0].Measures) < 4 {
				s.Parts[0].AppendMeasure()
			}
			s.Engraving = map[string]float64{"barsPerLine": 4}
			// And its chords are heard: a lead sheet is a tune and the
			// harmony under it, and played without the second it is half
			// of what was written.
			s.ChordSound = model.ChordSound{Play: true}
		}
		return s, nil
	}
	want, err := chosenInstruments(strings.Join(t.Instruments, ","))
	if err != nil {
		return nil, err
	}
	for _, c := range want {
		if !model.SoundKnown(c.Sound) {
			return nil, errors.New("the template names an instrument gscore does not know: " + c.Sound)
		}
	}
	// In the order written above, which is the order each ensemble is
	// printed in. The orchestral score order puts a piano over the strings,
	// which is right in an orchestra and wrong for a violin and piano, a
	// piano trio or a choir with piano, where the piano is at the foot.
	s.Parts, s.Groups = buildStaves(want, s, 1, nil)
	numberAlike(s.Parts, s.Groups)
	s.Normalise()
	return s, nil
}

// numberAlike numbers the staves that would otherwise have the same name:
// the two violins of a quartet are Violin 1 and Violin 2, as their parts are
// printed. A piano's second staff has no name of its own and is left alone,
// and a guitar written twice, as notes and as tab, is named on the pair:
// the pair's name goes with its first staff's.
func numberAlike(parts []*model.Part, groups []model.StaffGroup) {
	count := map[string]int{}
	for _, p := range parts {
		if p.Name != "" {
			count[p.Name]++
		}
	}
	seen := map[string]int{}
	for i, p := range parts {
		if count[p.Name] < 2 {
			continue
		}
		was := p.Name
		seen[was]++
		p.Name = fmt.Sprintf("%s %d", was, seen[was])
		for g := range groups {
			if groups[g].First == i && groups[g].Name == was {
				groups[g].Name = p.Name
			}
		}
	}
}

// templatesDir is where a person's own templates are kept: Gscore/Templates,
// beside their scores. Empty where there is no Gscore folder to keep them
// in. A variable, so that the tests keep theirs somewhere of their own.
var templatesDir = func() string {
	base := ScoresDir()
	if filepath.Base(base) != ScoresFolder {
		return ""
	}
	return filepath.Join(base, "Templates")
}

// userTemplate is one template a person saved: its path inside the
// templates folder, its name, and the section it is in — the folders on the
// way to it, or none for one at the top.
type userTemplate struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Section  string `json:"section"`
	Modified int64  `json:"modified"`
}

// templateDepth is how many folders deep templates are looked for: a
// section, and a section inside it, and no further. Deeper than that is not
// a way of sorting templates but somewhere else on the disk.
const templateDepth = 2

func (a *App) userTemplates() []userTemplate {
	dir := templatesDir()
	if dir == "" || !a.local {
		return nil
	}
	var out []userTemplate
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if strings.HasPrefix(d.Name(), ".") && rel != "." {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if rel != "." && strings.Count(filepath.ToSlash(rel), "/")+1 > templateDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if !isGscoreName(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		section := filepath.ToSlash(filepath.Dir(rel))
		if section == "." {
			section = ""
		}
		out = append(out, userTemplate{
			ID:       filepath.ToSlash(rel),
			Name:     strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
			Section:  strings.ReplaceAll(section, "/", " / "),
			Modified: info.ModTime().Unix(),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		si, sj := strings.ToLower(out[i].Section), strings.ToLower(out[j].Section)
		if si != sj {
			// The ones at the top come first, then the sections.
			if si == "" || sj == "" {
				return si == ""
			}
			return si < sj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// templateSections is the sections there are, for the box that asks which
// one to save into.
func templateSections(mine []userTemplate) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range mine {
		if t.Section != "" && !seen[t.Section] {
			seen[t.Section] = true
			out = append(out, t.Section)
		}
	}
	return out
}

// templatePath is where a template named by its path inside the folder is,
// and false for anything that would reach outside it.
func templatePath(dir, rel string) (string, bool) {
	if dir == "" || rel == "" || filepath.IsAbs(rel) || !isGscoreName(rel) {
		return "", false
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", false
	}
	if strings.Count(filepath.ToSlash(clean), "/") > templateDepth {
		return "", false
	}
	return filepath.Join(dir, clean), true
}

// handleTemplates lists what File ▸ New offers.
func (a *App) handleTemplates(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID          string   `json:"id"`
		Category    string   `json:"category"`
		Name        string   `json:"name"`
		Instruments []string `json:"instruments,omitempty"`
	}
	var builtin []item
	for _, t := range builtinTemplates {
		it := item{ID: "builtin:" + t.ID, Category: t.Category, Name: t.Name}
		for _, id := range t.Instruments {
			sound, _, _ := strings.Cut(id, "/")
			if n, ok := model.SoundName(sound); ok {
				it.Instruments = append(it.Instruments, capitalised(n))
			}
		}
		builtin = append(builtin, it)
	}
	mine := a.userTemplates()
	if mine == nil {
		mine = []userTemplate{}
	}
	for i := range mine {
		mine[i].ID = "mine:" + mine[i].ID
	}
	folder := ""
	if a.local {
		folder = templatesDir()
	}
	sections := templateSections(mine)
	if sections == nil {
		sections = []string{}
	}
	writeJSON(w, map[string]any{
		"categories": templateCategories, "builtin": builtin, "mine": mine,
		"sections": sections, "folder": folder, "canSave": a.local && folder != "",
	})
}

// templateFromID makes the score a template stands for, built in or saved.
func (a *App) templateFromID(id string) ([]*model.Score, error) {
	if rest, ok := strings.CutPrefix(id, "builtin:"); ok {
		t, ok := builtinByID(rest)
		if !ok {
			return nil, errors.New("there is no template called " + rest)
		}
		s, err := templateScore(t)
		if err != nil {
			return nil, err
		}
		return []*model.Score{s}, nil
	}
	if rest, ok := strings.CutPrefix(id, "mine:"); ok {
		// A path inside the folder and nothing else: never one to
		// anywhere else on the disk.
		path, ok := templatePath(templatesDir(), rest)
		if !ok || !a.local {
			return nil, errors.New("there is no template called " + rest)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("there is no template called " + rest)
		}
		return a.readScores(filepath.Base(path), data, "")
	}
	return nil, errors.New("there is no template called " + id)
}

// handleNewFrom starts a new, untitled score from a template.
func (a *App) handleNewFrom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	scores, err := a.templateFromID(r.URL.Query().Get("id"))
	if len(scores) == 0 {
		if err == nil {
			err = errors.New("that template holds no score")
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.lock()
	// No filename: the score is new, and saving it asks where. Given the
	// template's, Save would have written over the template.
	a.setBook(scores, "", nil)
	a.mu.Unlock()
	writeJSON(w, map[string]any{"status": "ok", "staves": len(scores[0].Parts)})
}

// The pictures of the templates, made once each: a built-in one never
// changes, and a saved one is drawn again when its file does.
var templatePreviews struct {
	sync.Mutex
	svg map[string][]byte
}

// handleTemplatePreview draws the first page of a template, small.
func (a *App) handleTemplatePreview(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	key := id
	if rest, ok := strings.CutPrefix(id, "mine:"); ok {
		if path, ok := templatePath(templatesDir(), rest); ok {
			if st, err := os.Stat(path); err == nil {
				key = fmt.Sprintf("%s@%d", id, st.ModTime().UnixNano())
			}
		}
	}
	templatePreviews.Lock()
	cached := templatePreviews.svg[key]
	templatePreviews.Unlock()
	if cached == nil {
		scores, err := a.templateFromID(id)
		if len(scores) == 0 {
			if err == nil {
				err = errors.New("that template holds no score")
			}
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		s := scores[0]
		// A page with the staves on it, as the score will begin: four bars
		// so the systems look like music, and the title a template leaves
		// to be filled in.
		s = s.Clone()
		for _, p := range s.Parts {
			for len(p.Measures) < 4 && p.MirrorOf == nil {
				p.AppendMeasure()
			}
		}
		if s.Identity.Title == "" {
			s.Identity.Title = "Title"
		}
		opt := engrave.DefaultOptions()
		opt.Mode = engrave.Paginated
		// Named down the left where there is more than one staff to tell
		// apart, which is when a score prints them.
		opt.ShowPartNames = len(s.Parts) > 1
		lay := engrave.Engrave(s, opt)
		var buf bytes.Buffer
		// Scoped, because the picture goes inside the page, which has the
		// score being edited on it too: unscoped, its rules would be the
		// page's and would draw that score at the preview's size. The music
		// font is the page's own, so it is not carried in each picture.
		opt2 := svg.Options{StaffSpace: 2, Symbols: a.symbols, Scope: "template-preview"}
		if err := svg.Render(&buf, lay, opt2); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cached = buf.Bytes()
		templatePreviews.Lock()
		if templatePreviews.svg == nil {
			templatePreviews.svg = map[string][]byte{}
		}
		templatePreviews.svg[key] = cached
		templatePreviews.Unlock()
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(cached)
}

// handleSaveTemplate saves the score as a template, under the name given.
func (a *App) handleSaveTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	dir := templatesDir()
	if !a.local || dir == "" {
		http.Error(w, "templates are kept on the computer gscore runs on, and this one has nowhere to keep them",
			http.StatusBadRequest)
		return
	}
	name := cleanTemplateName(r.URL.Query().Get("name"))
	if name == "" {
		http.Error(w, "give the template a name", http.StatusBadRequest)
		return
	}
	// And the section it goes in, a folder inside the templates folder:
	// "Jazz", or "Jazz / Small groups" for one inside that.
	var folders []string
	for _, f := range strings.Split(strings.ReplaceAll(r.URL.Query().Get("section"), "\\", "/"), "/") {
		if f = cleanTemplateName(f); f != "" {
			folders = append(folders, f)
		}
	}
	if len(folders) > templateDepth {
		http.Error(w, fmt.Sprintf("a section goes %d folders deep at most", templateDepth),
			http.StatusBadRequest)
		return
	}
	into := filepath.Join(append([]string{dir}, folders...)...)
	path := filepath.Join(into, name+".gscore")
	if _, err := os.Stat(path); err == nil && r.URL.Query().Get("replace") != "1" {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"exists": true, "path": path})
		return
	}
	if err := os.MkdirAll(into, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.mu.RLock()
	var buf bytes.Buffer
	err := gscore.Write(&buf, a.score, a.symbols)
	a.mu.RUnlock()
	if err == nil {
		err = os.WriteFile(path, buf.Bytes(), 0o644)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "path": path, "name": name,
		"section": strings.Join(folders, " / ")})
}

// cleanTemplateName makes a name somebody typed into one a file can have:
// no folders, nothing a file system refuses, no dot to hide it.
func cleanTemplateName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ".gscore")
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimLeft(strings.TrimSpace(s), ".")
	if len(s) > 120 {
		s = s[:120]
	}
	return strings.TrimSpace(s)
}
