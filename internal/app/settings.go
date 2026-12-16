/*
 * settings.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// What gscore remembers between sessions.
//
// Almost nothing, and on purpose: a score carries its own settings and the
// program should not have opinions that outlive it. The exception is the
// instruments, because a soundfont is a file somewhere on this machine that
// the person went and found, and asking them which one every time they press
// play would be asking them to answer a question they have already answered.

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// settings is everything kept between sessions.
type settings struct {
	// PlaybackFont is the soundfont the editor plays through, by path.
	// Empty means whichever one looks best among those installed.
	PlaybackFont string `json:"playbackFont,omitempty"`

	// RecordFont is the soundfont a recording is rendered through, which
	// is not always the one the editor plays through.
	//
	// They are different jobs. Playing is answered while you are typing,
	// so a light bank is worth having there; a recording is rendered once
	// and listened to by somebody else, so the two hundred megabyte one
	// earns its download. Kept apart so that choosing the big one for an
	// export does not make every keystroke load it.
	//
	// Empty means the one the editor plays through, which is the right
	// answer for anybody who has never thought about it.
	RecordFont string `json:"recordFont,omitempty"`

	// InstrumentFonts is the soundfont to play a given instrument through,
	// by the instrument's sound id — "wind.flutes.flute" and the rest.
	//
	// For the person who has a library for one instrument and a General
	// MIDI bank for everything else: a good solo violin, a real piano, a
	// drum kit somebody sampled. Said once about the instrument rather
	// than every time about the staff, because it is the same answer in
	// every score they will ever write.
	//
	// Kept here and not in the score, which is the part worth being sure
	// about. These are paths on this machine. A score carrying
	// "/Users/someone/Samples/Violin.sf2" and sent to anybody else names
	// a file that is not there, and a score is a thing people send each
	// other — so what the piece is scored for lives in the piece, and
	// which recordings this machine plays it with lives here.
	InstrumentFonts map[string]string `json:"instrumentFonts,omitempty"`

	// Recent is the scores last opened or saved, newest first.
	//
	// Paths and not contents: the file on the disk is the score, and a
	// list that remembered anything about it would be a second copy to go
	// stale. A path that has since been moved or deleted is dropped from
	// the list when the list is read, which is the only moment it matters.
	Recent []string `json:"recent,omitempty"`

	// NoScorePDF turns off the PDF that a .gscore file carries in front of
	// the music.
	//
	// On by default, which is why the setting is the negative of it: a
	// .gscore renamed .pdf opens in anything that reads one, and that is
	// most of what the format is for. Somebody who only ever opens them in
	// gscore is paying a second rendering of the whole score on every save
	// for a page nobody looks at, and this is how they stop.
	NoScorePDF bool `json:"noScorePDF,omitempty"`

	// NoScoreHistory turns off the history a .gscore file keeps of itself.
	//
	// On by default, and the negative of it for the same reason as the
	// PDF: with it on, every save is a version that can be looked at and
	// gone back to, kept in the file as a git bundle, so that the file can
	// be cloned with git and its versions compared. With it off a save
	// writes the music as it stands and nothing of what it was — and
	// whatever history the file had is not written again.
	NoScoreHistory bool `json:"noScoreHistory,omitempty"`

	// Autosave is how many minutes a changed score waits before a copy of
	// it is kept without being asked: on this machine, in gscore's own
	// folder, and not in the score's file. See timedcopies.go.
	//
	// Zero is nobody having said, which is every half hour: see
	// defaultAutosave. Never is therefore not zero but autosaveNever, so
	// that a settings file from before the choice existed, and one in
	// which it was never made, both get the default.
	Autosave int `json:"autosave,omitempty"`

	// Lang is the language the interface is shown in, as a two-letter code.
	//
	// Empty means whichever the browser asks for, which is right nearly
	// always and is why there is no default to store. It is kept here so
	// that somebody who wants French on an English machine — or English on
	// a French one — says so once.
	Lang string `json:"lang,omitempty"`

	// Movements is how a file of several movements is opened: "tabs", each
	// in a tab of its own, or "together", one under another in the tab
	// that opened it. Empty is to ask each time, which is what somebody
	// who has never been asked gets. See movements.go.
	Movements string `json:"movements,omitempty"`

	// Keys is the keyboard bindings the person has changed, as the name of
	// the command against the keystroke they want for it.
	//
	// Only the changes. The defaults live in the editor beside the commands
	// they run, which is the only place they can be kept honest, and a copy
	// of them here would be a second list to go stale — and would freeze
	// somebody's bindings to whatever gscore did the day they first ran it.
	Keys map[string]string `json:"keys,omitempty"`

	// LooseBarlines stops gscore moving notes across a barline to make the
	// bars add up.
	//
	// On by default, which is why this is the negative of it: a bar that is
	// too long is nearly always a mistake, and moving what will not fit into
	// the next bar is what makes typing music in feel like typing. It is not
	// always a mistake. Plenty of old music is barred by phrase rather than
	// by beat, or sketches the harmony and leaves the count to the player,
	// and none of it can be typed in at all while the program keeps
	// correcting the arithmetic.
	LooseBarlines bool `json:"looseBarlines,omitempty"`

	// ColourNotes draws every notehead in a colour that says which note it
	// is, and NoteColours is the palette, as the note's letter against a
	// CSS hex colour: {"C": "#d0312d"}.
	//
	// Kept for the person and not in the score, which is the whole of what
	// makes it useful. Somebody learning to read is learning to read, not
	// learning to read this piece: the colours have to be there in the next
	// score they open and in the one after that, or they have to be set up
	// again every time — and a beginner who has to configure the program
	// before they can practise does not practise.
	//
	// It also means the printed page agrees with the screen. The PDF is
	// rendered here, from these, so what comes out of the printer is what
	// was being read on the way to it.
	//
	// A letter and not a number as the key, so that a settings file can be
	// read and edited by a person: "C" says which note it is and 0 does
	// not. Missing letters fall back to the built-in palette, so a file
	// naming one colour changes one colour.
	ColourNotes bool `json:"colourNotes,omitempty"`

	// HideReview keeps the review colours off the bars, and ReviewColours
	// is the colour of each mark, "good", "check" and "fix", as a CSS hex
	// colour. See review.go.
	//
	// Shown by default, which is why this is the negative: a bar somebody
	// has just marked and cannot see marked is a command that seems not to
	// have worked. Hidden is for looking at the music alone. Both are the
	// person's and not the score's, like the note colours: whoever marks
	// bars picks colours they can tell apart, and has them in every score.
	HideReview    bool              `json:"hideReview,omitempty"`
	ReviewColours map[string]string `json:"reviewColours,omitempty"`

	// Assistant is the model that writes music on request, and where it
	// is. Only read when gscore is started with AI_ASSISTANT=1; see
	// assistant.go.
	Assistant   assistantSettings `json:"assistant,omitempty"`
	NoteColours map[string]string `json:"noteColours,omitempty"`

	// NoFirstScore keeps the guide to a first score from coming up when
	// gscore starts.
	//
	// It comes up by default, which is why this is the negative: somebody
	// who has never written a score in gscore is met by an empty staff and
	// forty menus, and the guide is what walks them from the one to four
	// bars of music. Once is enough for most, and the guide carries the box
	// that says so. Kept here and not in the page, because the page of the
	// application is at a new address every time it starts and remembers
	// nothing of the last one.
	NoFirstScore bool `json:"noFirstScore,omitempty"`

	// EngravingProfiles are the sets of engraving measurements this person
	// keeps, by the names they gave them: each holds what it sets
	// differently from gscore's own style and nothing else. EngravingDefault
	// is the one every score follows that does not name another; empty is
	// gscore's own. See engravingprofile.go.
	EngravingProfiles map[string]map[string]float64 `json:"engravingProfiles,omitempty"`
	EngravingDefault  string                        `json:"engravingDefault,omitempty"`

	// UIScale is how big the interface is drawn, where one is the size it
	// was designed at.
	//
	// The menus, the palette and the panels are measured in pixels, which
	// on a large high-resolution display is physically small: the whole
	// interface came out tiny on a 2000-pixel-wide screen while the score
	// beside it was readable. This is a property of the screen rather than
	// of any score, so it is remembered for the person and not kept in a
	// file. Zero means nobody has chosen, which is one.
	UIScale float64 `json:"uiScale,omitempty"`

	// PlayLag is how long after the audio clock the sound actually reaches
	// the ears, in milliseconds, where the browser will not say.
	//
	// The cursor is meant to sit on the note being heard, so it is put back
	// by however far behind the speakers are. A browser that implements
	// outputLatency answers that, and nothing here is needed. WebKit — the
	// Mac application, and every browser on a Mac — does not: it offers
	// baseLatency, which counts the part of the journey inside the browser
	// and knows nothing about the rest of it. Bluetooth headphones are a
	// fifth of a second further on, which at a brisk tempo is a quaver, and
	// the only thing that can measure that is the person listening.
	//
	// So it is a number they set once, for their own headphones, and it is
	// kept for them rather than with any score: the same score on the same
	// machine through the speakers needs a different one.
	PlayLag int `json:"playLag,omitempty"`

	// MicLag is how much later than it happened the microphone has a sound,
	// in milliseconds, as measured by clapping along with the click: what
	// is taken off every note recorded in time through it. Nought, with
	// MicMeasured false, is not measured yet.
	MicLag      int  `json:"micLag,omitempty"`
	MicMeasured bool `json:"micMeasured,omitempty"`

	// NoEntrySound stops gscore sounding a note as it is written.
	//
	// On by default, which is why this is the negative of it. Hearing what
	// you just typed is how you catch a wrong note at the moment you make
	// it rather than three bars later on playback, and it is what every
	// instrument a person has ever learnt does: the note sounds when you
	// put your finger down.
	//
	// It is not always wanted. Somebody copying a part out at speed does
	// not want a note on every keystroke, somebody working next to other
	// people may not want any sound at all, and somebody who has set up a
	// soundfont for playback will find the editor's own voices a poor
	// imitation of it. So it is a checkbox, and it is remembered.
	NoEntrySound bool `json:"noEntrySound,omitempty"`

	// NoRecoveryOffer stops gscore asking, as it starts, what to do with
	// scores an earlier run was stopped without saving.
	//
	// The copies are still kept and still offered once this is turned back
	// on: what is turned off is the question, not the safety net.
	NoRecoveryOffer bool `json:"noRecoveryOffer,omitempty"`

	// ScanReader is what the page reader runs on: empty or "cpu" for the
	// processor, "cuda" for an NVIDIA card, or "custom" for the command in
	// ScanCommand. See scanengine.go for how the choice is used.
	ScanReader  string `json:"scanReader,omitempty"`
	ScanCommand string `json:"scanCommand,omitempty"`
}

// noteLetters is the order the engraver indexes a palette in, which is
// model.Step's own order: the scale spelled from C.
var noteLetters = [7]string{"C", "D", "E", "F", "G", "A", "B"}

// cleanNoteColours keeps the entries that name a note and a colour gscore can
// actually draw.
//
// Checked here rather than trusted, because this is written to a file that
// outlives the session and is read back without the browser in the way: a
// colour nobody can parse, stored, is a score that comes out wrong every time
// it is opened from then on, with nothing on the screen saying why.
func cleanNoteColours(in map[string]string) map[string]string {
	out := map[string]string{}
	for _, letter := range noteLetters {
		v, ok := in[letter]
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, _, _, good := engrave.RGB(v); !good {
			continue
		}
		out[letter] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// defaultReviewColours are the marks' colours until somebody chooses: green
// for right, orange for to look at again, red for wrong.
var defaultReviewColours = map[string]string{
	model.ReviewGood:  "#2e9e44",
	model.ReviewCheck: "#f08c00",
	model.ReviewFix:   "#d6332e",
}

// ReviewColourMap is the colour of every review mark, the chosen ones over
// the defaults: always all three, so the picker can show what is drawn.
func ReviewColourMap() map[string]string {
	out := map[string]string{}
	for k, v := range defaultReviewColours {
		out[k] = v
	}
	for k, v := range loadSettings().ReviewColours {
		out[k] = v
	}
	return out
}

// cleanReviewColours keeps the entries that name a mark and a colour gscore
// can draw. See cleanNoteColours for why they are checked.
func cleanReviewColours(in map[string]string) map[string]string {
	out := map[string]string{}
	for k := range defaultReviewColours {
		v := strings.TrimSpace(in[k])
		if v == "" {
			continue
		}
		if _, _, _, good := engrave.RGB(v); !good {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NoteColourMap is the palette as it stands, letter by letter, with the
// built-in colours filling in whatever has not been changed.
//
// Always a full set. The editor's colour picker shows seven colours whether
// or not anybody has chosen any, and a picker with blanks in it is a picker
// that cannot say what the score currently looks like.
func NoteColourMap() map[string]string {
	stored := loadSettings().NoteColours
	out := make(map[string]string, len(noteLetters))
	for i, letter := range noteLetters {
		if v, ok := stored[letter]; ok {
			out[letter] = v
			continue
		}
		out[letter] = engrave.DefaultNoteColours[i]
	}
	return out
}

// NoteColours is that palette in the form the engraver takes it.
func NoteColours() engrave.NoteColours {
	m := NoteColourMap()
	var out engrave.NoteColours
	for i, letter := range noteLetters {
		out[i] = m[letter]
	}
	return out
}

// ColourNotes says whether the noteheads are drawn by what note they are.
func ColourNotes() bool { return loadSettings().ColourNotes }

// engraving is the engraving options with the person's own settings folded
// in, which is what every drawing of the score is made with.
//
// Read at the moment of drawing rather than copied into the app when they
// change. The colours belong to the person and not to the score, so they
// are not part of the document's state, and there is more than one way into
// a drawing — the editor's own view, the print, the PDF a .gscore carries,
// each export. Every one of them has to agree, and the only way to be sure
// they do is for every one of them to ask the same question here. A copy
// kept on the app is a copy that is right until somebody adds a fourth
// route and forgets it.
func (a *App) engraving() engrave.Options {
	opt := a.engraveOpt
	if a.score == nil {
		opt.ColourNotes = ColourNotes()
		opt.NoteColours = NoteColours()
		return opt
	}
	// The score's own colours where the file named any, and the person's
	// where it did not. See viewstate.go.
	opt.ColourNotes = a.colourNotes()
	opt.NoteColours = a.scoreNoteColours()
	return opt
}

// uiScaleRange is what the interface may be scaled to.
//
// Below three-quarters the labels stop being legible, and past twice the
// size the menus no longer fit a laptop screen — at which point the thing
// to change is the window, not this.
const (
	uiScaleMin = 0.75
	uiScaleMax = 2.0
)

// UIScale is how big to draw the interface, with nobody's choice meaning
// the size it was designed at.
func UIScale() float64 {
	v := loadSettings().UIScale
	if v < uiScaleMin || v > uiScaleMax {
		return 1
	}
	return v
}

// How far the sound may be said to lag the picture, in milliseconds.
//
// A fifth of a second is ordinary over Bluetooth and a third is a bad day;
// a second is not a headphone, it is a mistake, and the dialog says so
// rather than taking it. The other end is negative because the correction
// can go the other way: a browser that over-reports its own latency leaves
// the cursor behind the sound, and somebody has to be able to pull it back.
const (
	playLagMin = -250
	playLagMax = 1000
)

// PlayLag is how long the sound takes to arrive after the audio clock says
// it has, in milliseconds, as measured by the person listening.
func PlayLag() int {
	v := loadSettings().PlayLag
	if v < playLagMin || v > playLagMax {
		return 0
	}
	return v
}

// mostRecent is how many files the list holds.
//
// Ten is what every application settles on: long enough to cover the thing
// you were working on last week, short enough to read without looking.
const mostRecent = 10

var stored struct {
	sync.Mutex
	settings settings
	read     bool
}

// loadSettings reads what was kept, once, and never fails: a settings file
// that cannot be read is a settings file that has not been written yet, and
// every value in it has an answer for that case.
func loadSettings() settings {
	stored.Lock()
	defer stored.Unlock()
	if stored.read {
		return stored.settings
	}
	stored.read = true
	b, err := readSettings()
	if err != nil {
		return stored.settings
	}
	_ = json.Unmarshal(b, &stored.settings)
	return stored.settings
}

func saveSettings(s settings) error {
	stored.Lock()
	stored.settings, stored.read = s, true
	stored.Unlock()

	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeSettings(append(b, '\n'))
}

// playbackFont is the soundfont to play through.
//
// Whatever was chosen, if it is still there. Failing that the best one
// installed, preferring FluidR3 — the bank FluidSynth plays MIDI files with,
// and the fullest of the General MIDI sets — then GeneralUser GS, which is
// the one the application is shipped with. A soundfont of one instrument is
// a poor guess for a whole score and is only reached if it is all there is.
func (a *App) playbackFont() string {
	if chosen := loadSettings().PlaybackFont; chosen != "" {
		// Loaded into this process, or still where it was on the disk.
		if f, err := loadFont(chosen); err == nil && f != nil {
			return chosen
		}
		if fileExists(chosen) {
			return chosen
		}
	}
	installed := listSoundfonts()
	for _, want := range []string{"fluidr3", "generaluser"} {
		for _, f := range installed {
			name := strings.ToLower(f.Name + " " + filepath.Base(f.Path))
			if strings.Contains(strings.ReplaceAll(name, " ", ""), want) {
				return f.Path
			}
		}
	}
	if len(installed) > 0 {
		return installed[0].Path
	}
	return ""
}

// recordFont is the soundfont a recording is rendered through.
//
// Whatever was chosen for recording and is still there; failing that,
// whatever the editor plays through. Somebody who has never opened the
// question gets one answer for both, and somebody who has chosen the big
// bank for exports keeps it without it slowing their typing down.
func (a *App) recordFont() string {
	if chosen := loadSettings().RecordFont; chosen != "" {
		if f, err := loadFont(chosen); err == nil && f != nil {
			return chosen
		}
		if fileExists(chosen) {
			return chosen
		}
	}
	return a.playbackFont()
}

// remember puts a file at the top of the recent list.
//
// Called where a score is opened or saved and nowhere else: a PDF or an
// audio file that came out of gscore is not a score to be reopened, and a
// list that offered to open one would be offering to fail.
func (a *App) remember(path string) {
	if path == "" || !a.local {
		// Served over a network there is no "this machine" to have a
		// recent file on, and the paths would be the server's.
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	s := loadSettings()
	out := []string{path}
	for _, old := range s.Recent {
		if old != path && len(out) < mostRecent {
			out = append(out, old)
		}
	}
	s.Recent = out
	_ = saveSettings(s)
}

// recentFiles is the list as it stands, with whatever has gone since
// dropped.
//
// Checked at the moment of asking rather than kept true: a file lives on a
// disk that gscore does not own, and the only honest time to ask whether it
// is still there is when somebody is about to be offered it.
func (a *App) recentFiles() []recentFile {
	if !a.local {
		return nil
	}
	s := loadSettings()
	out := make([]recentFile, 0, len(s.Recent))
	kept := make([]string, 0, len(s.Recent))
	for _, path := range s.Recent {
		if !fileExists(path) {
			continue // the same question: is this file still there
		}
		kept = append(kept, path)
		out = append(out, recentFile{Path: path, Name: filepath.Base(path)})
	}
	if len(kept) != len(s.Recent) {
		s.Recent = kept
		_ = saveSettings(s)
	}
	return out
}

// recentFile is one entry: where it is, and what to call it in a menu.
type recentFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// handleRecent lists the files last opened, and empties the list.
func (a *App) handleRecent(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Query().Get("clear") == "1" {
		s := loadSettings()
		s.Recent = nil
		_ = saveSettings(s)
	}
	writeJSON(w, map[string]any{"files": a.recentFiles()})
}

// handleSettings reads and writes what is kept.
func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s := loadSettings()
		if v, ok := r.URL.Query()["playbackFont"]; ok && len(v) > 0 {
			s.PlaybackFont = v[0]
		}
		if v, ok := r.URL.Query()["recordFont"]; ok && len(v) > 0 {
			s.RecordFont = v[0]
		}
		// "wind.flutes.flute=/Sounds/Flute.sf2", one instrument at a time,
		// and the same with nothing after the = to take it off again. One
		// at a time because that is how the dialog changes them, and a
		// whole map sent on every change is a way to lose the others.
		for _, v := range r.URL.Query()["instrumentFont"] {
			sound, path, ok := strings.Cut(v, "=")
			if !ok || strings.TrimSpace(sound) == "" {
				http.Error(w, "an instrument's soundfont is written "+
					"sound=path", http.StatusBadRequest)
				return
			}
			sound = strings.TrimSpace(sound)
			if strings.TrimSpace(path) == "" {
				delete(s.InstrumentFonts, sound)
				continue
			}
			if s.InstrumentFonts == nil {
				s.InstrumentFonts = map[string]string{}
			}
			s.InstrumentFonts[sound] = path
		}
		if v, ok := r.URL.Query()["scorePDF"]; ok && len(v) > 0 {
			s.NoScorePDF = v[0] == "0"
		}
		if v, ok := r.URL.Query()["scoreHistory"]; ok && len(v) > 0 {
			s.NoScoreHistory = v[0] == "0"
		}
		if v, ok := r.URL.Query()["autosave"]; ok && len(v) > 0 {
			// Asked for as a number of minutes with 0 for never, and
			// kept as Settings.Autosave says.
			n, _ := strconv.Atoi(v[0])
			if s.Autosave = min(n, 60); n <= 0 {
				s.Autosave = autosaveNever
			}
		}
		if v, ok := r.URL.Query()["trackBarlines"]; ok && len(v) > 0 {
			s.LooseBarlines = v[0] == "0"
		}
		if v, ok := r.URL.Query()["entrySound"]; ok && len(v) > 0 {
			s.NoEntrySound = v[0] == "0"
		}
		if v, ok := r.URL.Query()["offerRecovery"]; ok && len(v) > 0 {
			s.NoRecoveryOffer = v[0] == "0"
		}
		if v, ok := r.URL.Query()["firstScore"]; ok && len(v) > 0 {
			s.NoFirstScore = v[0] == "0"
		}
		if v, ok := r.URL.Query()["scanReader"]; ok && len(v) > 0 {
			switch v[0] {
			case "cpu", "":
				s.ScanReader = ""
			case "cuda", "custom":
				s.ScanReader = v[0]
			default:
				http.Error(w, "the page reader runs on cpu, cuda or a custom command",
					http.StatusBadRequest)
				return
			}
		}
		if v, ok := r.URL.Query()["scanCommand"]; ok && len(v) > 0 {
			s.ScanCommand = strings.TrimSpace(v[0])
		}
		if v, ok := r.URL.Query()["uiScale"]; ok && len(v) > 0 {
			n, err := strconv.ParseFloat(v[0], 64)
			if err != nil || n < uiScaleMin || n > uiScaleMax {
				http.Error(w, "the interface scale is a number between "+
					trimFloat(uiScaleMin)+" and "+trimFloat(uiScaleMax),
					http.StatusBadRequest)
				return
			}
			s.UIScale = n
		}
		if v, ok := r.URL.Query()["playLag"]; ok && len(v) > 0 {
			n, err := strconv.Atoi(v[0])
			if err != nil || n < playLagMin || n > playLagMax {
				http.Error(w, "the sound delay is a whole number of "+
					"milliseconds between "+strconv.Itoa(playLagMin)+
					" and "+strconv.Itoa(playLagMax), http.StatusBadRequest)
				return
			}
			s.PlayLag = n
		}
		if v, ok := r.URL.Query()["micLag"]; ok && len(v) > 0 {
			n, err := strconv.Atoi(v[0])
			if err != nil || n < -500 || n > 1000 {
				http.Error(w, "the microphone's delay is a whole number of "+
					"milliseconds between -500 and 1000", http.StatusBadRequest)
				return
			}
			s.MicLag, s.MicMeasured = n, true
		}
		if v, ok := r.URL.Query()["movements"]; ok && len(v) > 0 {
			switch v[0] {
			case "tabs", "together":
				s.Movements = v[0]
			case "ask":
				s.Movements = ""
			default:
				http.Error(w, "movements open in \"tabs\", \"together\", "+
					"or as you \"ask\"", http.StatusBadRequest)
				return
			}
		}
		if v, ok := r.URL.Query()["lang"]; ok && len(v) > 0 {
			// "auto" is not a language; it is the absence of a choice, and
			// an empty setting is how that is stored.
			if v[0] == "auto" {
				s.Lang = ""
			} else {
				s.Lang = v[0]
			}
		}
		colours := false
		if v, ok := r.URL.Query()["colourNotes"]; ok && len(v) > 0 {
			s.ColourNotes = v[0] == "1"
			colours = true
		}
		if v, ok := r.URL.Query()["noteColours"]; ok && len(v) > 0 {
			colours = true
			// The whole palette each time, the same way the bindings are
			// sent: going back to the built-in colours is sending nothing.
			// Unreadable is a request gscore did not send and is left
			// alone rather than quietly wiping somebody's palette.
			var cols map[string]string
			if err := json.Unmarshal([]byte(v[0]), &cols); err == nil {
				s.NoteColours = cleanNoteColours(cols)
			}
		}
		if v, ok := r.URL.Query()["reviewMarks"]; ok && len(v) > 0 {
			s.HideReview = v[0] == "0"
		}
		if v, ok := r.URL.Query()["reviewColours"]; ok && len(v) > 0 {
			// The whole set each time; going back to the defaults is
			// sending none. Unreadable is left alone, as for the notes.
			var cols map[string]string
			if err := json.Unmarshal([]byte(v[0]), &cols); err == nil {
				s.ReviewColours = cleanReviewColours(cols)
			}
		}
		if v, ok := r.URL.Query()["keys"]; ok && len(v) > 0 {
			// The whole set each time, so taking a binding back to its
			// default is sending a set without it. Unreadable means a
			// request gscore did not send, and is left alone rather than
			// quietly emptying somebody's bindings.
			var keys map[string]string
			if err := json.Unmarshal([]byte(v[0]), &keys); err == nil {
				if len(keys) == 0 {
					keys = nil
				}
				s.Keys = keys
			}
		}
		// A failure to write is not a failure to set: saveSettings has
		// already kept it for this session, and in the browser there is no
		// disk to keep it on at all. Reporting that as an error would be an
		// error message about something nobody asked for.
		_ = saveSettings(s)
		// Choosing a colour is an instruction about the score in front of
		// you, so it lands on that score as well as on the settings — and
		// is then saved with it. See App.adoptSettingsColours.
		if colours {
			a.lock()
			a.adoptSettingsColours()
			a.mu.Unlock()
		}
	}
	chosen := a.playbackFont()
	name := ""
	if chosen != "" {
		if f, err := loadFont(chosen); err == nil {
			name = f.Name
		}
	}
	writeJSON(w, map[string]any{
		"playbackFont":     chosen,
		"playbackFontName": name,
		"stored":           loadSettings().PlaybackFont,
		// What a recording is rendered through, worked out the same way:
		// what was chosen for it, or what the editor plays through where
		// nobody has chosen. The stored one is reported beside it so that
		// "the same as playback" and "set to this, which happens to be
		// the playback one" can be told apart.
		"recordFont":       a.recordFont(),
		"recordFontStored": loadSettings().RecordFont,
		"instrumentFonts":  loadSettings().InstrumentFonts,
		"scorePDF":         SaveScorePDF(),
		"scoreHistory":     SaveScoreHistory(),
		"autosave":         autosaveChoice(loadSettings()),
		"trackBarlines":    TrackBarlines(),
		"entrySound":       EntrySound(),
		"offerRecovery":    OfferRecovery(),
		"firstScore":       !loadSettings().NoFirstScore,
		"scanReader":       scanReaderChoice(loadSettings()),
		"scanCommand":      loadSettings().ScanCommand,
		"scanEngine":       scanEngineReport(),
		"keys":             loadSettings().Keys,
		"lang":             loadSettings().Lang,
		"movements":        MovementsOpen(),
		"colourNotes":      loadSettings().ColourNotes,
		"noteColours":      NoteColourMap(),
		"reviewMarks":      !loadSettings().HideReview,
		"reviewColours":    ReviewColourMap(),
		"uiScale":          UIScale(),
		"playLag":          PlayLag(),
		"micLag":           loadSettings().MicLag,
		"micMeasured":      loadSettings().MicMeasured,
	})
}

// MovementsOpen is how a file of several movements is opened: "ask",
// "tabs" or "together".
func MovementsOpen() string {
	if how := loadSettings().Movements; how != "" {
		return how
	}
	return "ask"
}

// SaveScorePDF says whether a .gscore file should carry a PDF of the score.
func SaveScorePDF() bool { return !loadSettings().NoScorePDF }

// SaveScoreHistory says whether a .gscore file keeps its earlier versions.
func SaveScoreHistory() bool { return !loadSettings().NoScoreHistory }

// defaultAutosave is how long a changed score waits before a copy of it is
// kept without being asked, in minutes, until somebody says otherwise.
// Long enough that the copies are few — two an hour — and short enough
// that there is one from before whatever went wrong this afternoon.
const defaultAutosave = 30

// autosaveNever is Settings.Autosave where it has been turned off.
const autosaveNever = -1

// autosaveChoice is what is chosen, in minutes, with zero for never.
func autosaveChoice(s settings) int {
	switch {
	case s.Autosave == 0:
		return defaultAutosave
	case s.Autosave < 0:
		return 0
	}
	return s.Autosave
}

// AutosaveMinutes is how long a changed score waits before a copy of it is
// kept without being asked, and zero where none ever is. See
// Settings.Autosave.
func AutosaveMinutes() int { return autosaveChoice(loadSettings()) }

// TrackBarlines says whether notes that overflow a bar are moved into the
// next one.
func TrackBarlines() bool { return !loadSettings().LooseBarlines }

// EntrySound says whether to sound a note as it is written.
func EntrySound() bool { return !loadSettings().NoEntrySound }

// OfferRecovery says whether gscore asks, as it starts, about scores an
// earlier run was stopped without saving.
func OfferRecovery() bool { return !loadSettings().NoRecoveryOffer }
