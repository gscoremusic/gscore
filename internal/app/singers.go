/*
 * singers.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// Singing voices: fetching them, keeping them, and saying which staff is
// sung by which.
//
// A singing voice is a DiffSinger voice as its makers publish it — a folder
// of models and dictionaries, some hundreds of megabytes — and gscore sings
// with it through internal/singing. None is shipped: each belongs to whoever
// made it and comes with their terms, so a voice is fetched from where its
// maker put it, by whoever wants it, and kept beside their scores.
//
// Three things have to be on the disk before a staff can be sung: the
// voice; the vocoder it was made for, which turns its spectrograms into
// sound and is shared between voices; and ONNX Runtime, the library that
// runs the models. Fetching a voice fetches whichever of the other two is
// missing, so that there is one thing to ask for and not three.
//
// A fourth is wanted by some languages: no voice brings a list of German or
// French words, and those are turned into sounds by a small model that is
// fetched the first time a staff is sung in the language. See
// pronunciationDir.
//
// Nothing here is reached in a page. The models are run by a library opened
// from the disk, and a page has neither; ort.Available says so, and every
// way in asks it before it asks the filesystem anything — which in a page
// would not fail but stop the program. See soundfontnodisk.go.

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/stricaud/gscore/internal/ort"
	"github.com/stricaud/gscore/internal/singing"
)

// VoicesFolder is the folder of singing voices, inside the folder of scores.
const VoicesFolder = "Voices"

// The three folders in there that are not voices.
const (
	vocodersFolder      = "Vocoders"
	runtimeFolder       = "Runtime"
	pronunciationFolder = "Pronunciation"
)

// notAVoice reports a name in the folder of voices that is one of those.
func notAVoice(name string) bool {
	return name == vocodersFolder || name == runtimeFolder || name == pronunciationFolder
}

// voicesDir is where singing voices are kept: in the folder somebody's
// scores are in, where they can see it, add a voice to it by hand and take
// one away.
func voicesDir() string {
	if voicesRoot != "" {
		return voicesRoot
	}
	return filepath.Join(ScoresDir(), VoicesFolder)
}

// voicesRoot puts the voices somewhere else, for the tests.
var voicesRoot string

// singerSource is a voice gscore knows how to go and get.
type singerSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"-"`
	// Sum is the SHA-256 of the file as it was when it was tried. A voice
	// is models that are run, and what arrives is checked to be the file
	// that was looked at.
	Sum   string `json:"-"`
	Size  int64  `json:"size"`
	About string `json:"about"`
	// Page is where the voice is published, with its maker's terms of use.
	Page      string   `json:"page"`
	Languages []string `json:"languages"`
	// Vocoder is the shared vocoder the voice needs, where it does not
	// bring its own.
	Vocoder   string `json:"-"`
	Installed bool   `json:"installed"`
}

// singerCatalogue is the voices offered in the window.
//
// Short, and for the reason the list of soundfonts is short: a voice offered
// here is one gscore has sung with, published where its maker publishes it,
// as a file that can be fetched without an account. The community's voices
// are mostly not that — a page, a form, a drive folder — and those are
// added from the file once somebody has fetched it themselves.
var singerCatalogue = []singerSource{{
	ID:   "qixuan",
	Name: "Qixuan",
	URL: "https://github.com/yqzhishen/qixuan-diffsinger/releases/download/" +
		"v2.7.0/Qixuan_v2.7.0_DiffSinger_OpenUtau.zip",
	Sum:  "fe8ee7c95883d327a2b7facbbe832a7a53e1344918dc791ca83fc23b08034110",
	Size: 420707627,
	About: "A voice from the DiffSinger community, version 2.7.0. Sings " +
		"words in English, Japanese and Mandarin.",
	Page:      "https://github.com/yqzhishen/qixuan-diffsinger",
	Languages: []string{"en", "ja", "zh"},
	Vocoder:   "pc_nsf_hifigan_44.1k_hop512_128bin_2025.02",
}, {
	ID:   "nishiren",
	Name: "Nishiren Gard",
	URL: "https://github.com/Gardanana/Nishiren-AI-Diffsinger/releases/download/" +
		"v2.1/Nishiren.Diffsinger.v2.1.zip",
	Sum:  "138baf89820fc9084fc8b2313cb80b3f6ab0974009e2b3638646d7036f73a5c7",
	Size: 623822790,
	About: "A voice by Gardanana, version 2.1. Sings words in English, " +
		"French, German, Japanese, Korean and Mandarin.",
	Page:      "https://github.com/Gardanana/Nishiren-AI-Diffsinger",
	Languages: []string{"de-marzipan", "en", "fr-millefeuille", "ja", "ko", "zh"},
}}

// vocoderSource is where a shared vocoder is fetched from.
type vocoderSource struct {
	URL  string
	Sum  string
	Size int64
}

// vocoders are the DiffSinger community's vocoders, by the name a voice
// asks for one by. Published by the OpenVPI team under CC BY-NC-SA 4.0.
var vocoders = map[string]vocoderSource{
	"pc_nsf_hifigan_44.1k_hop512_128bin_2025.02": {
		URL: "https://github.com/openvpi/vocoders/releases/download/" +
			"pc-nsf-hifigan-44.1k-hop512-128bin-2025.02/" +
			"pc_nsf_hifigan_44.1k_hop512_128bin_2025.02.oudep",
		Sum:  "ba7d43142d41f6900c8264b5662ca7125a50feb8760bb8b9615c61a8f5e6902e",
		Size: 52760610,
	},
	"nsf_hifigan_44.1k_hop512_128bin_2024.02": {
		URL: "https://github.com/openvpi/vocoders/releases/download/" +
			"nsf-hifigan-44.1k-hop512-128bin-2024.02/" +
			"nsf_hifigan_44.1k_hop512_128bin_2024.02.oudep",
	},
}

// pronunciationSource is one pronunciation: the archive OpenUtau keeps it
// in, and that archive's SHA-256.
type pronunciationSource struct {
	file, sum string
}

// pronunciations are the models that say a language's words, by name: see
// internal/singing's pronounce.go, which knows which language wants which.
// The files are OpenUtau's (MIT), fetched from its repository as they stood
// on the day they were tried.
var pronunciations = map[string]pronunciationSource{
	"de": {"g2p-de.zip",
		"632de5830101038765de92679a3fddfcc216c1ad068ff8df7220c1d44bf811ac"},
	"de-marzipan": {"g2p-de-marzipan.zip",
		"a991a6aefb2de24e326d186c4dfae4bb7b8c871ae58d29fc379133acc642595c"},
	"fr-millefeuille": {"g2p-fr-millefeuille.zip",
		"f5407ec5b57441b60a958224e668e7c44326ae34f1b233a13565be4c631bb42d"},
	"fr": {"g2p-fr.zip",
		"7820256e7361f9f0469e0ad9e553db67cd4f083011c0e83ecae5cb978c7e9e71"},
}

// A variable for the tests, which serve the files themselves.
var pronunciationBase = "https://raw.githubusercontent.com/openutau/OpenUtau/" +
	"a2643a805dc82db2a1d75efb7615029d56163cd8/OpenUtau.Core/G2p/Data/"

// runtimeVersion is the ONNX Runtime gscore's binding was written against.
const runtimeVersion = "1.32.0"

// runtimeSource is one of Microsoft's builds of ONNX Runtime: the archive
// it is published in, that archive's SHA-256, and the library inside.
type runtimeSource struct {
	file, sum, lib string
}

// runtimes are the builds, by system and processor. There is none for a Mac
// with an Intel processor: this version is not published for one.
var runtimes = map[string]runtimeSource{
	"darwin/arm64": {"onnxruntime-osx-arm64-1.32.0.tgz",
		"8ddca23f532b9d4fbb279ba9b08dab6c0ac94fdc9aec2eb44a1db7049216c043",
		"libonnxruntime.1.32.0.dylib"},
	"linux/amd64": {"onnxruntime-linux-x64-1.32.0.tgz",
		"bb169b7e374731730d2ae406fb39de7be4b315f413a9132efe896261c31bb503",
		"libonnxruntime.so.1.32.0"},
	"linux/arm64": {"onnxruntime-linux-aarch64-1.32.0.tgz",
		"81a46251dd90da4122f4b9ceb4433f836fbc79ee1eddffca7c09033af81a1939",
		"libonnxruntime.so.1.32.0"},
	"windows/amd64": {"onnxruntime-win-x64-1.32.0.zip",
		"aaa1d04fcf86bd31e84b90bc0cbde80e632bd0720dcc5d8ba05c4fe45c09d127",
		"onnxruntime.dll"},
	"windows/arm64": {"onnxruntime-win-arm64-1.32.0.zip",
		"5eacf4eb3bee0cc99e280ddef563c90c561de61b1e08809fe648922326e3ce50",
		"onnxruntime.dll"},
}

const runtimeBase = "https://github.com/microsoft/onnxruntime/releases/download/v" +
	runtimeVersion + "/"

// runtimeEnv names a library to use in place of the one gscore fetches: a
// system's own ONNX Runtime, or one built for a machine Microsoft publishes
// none for.
const runtimeEnv = "GSCORE_ORT_LIB"

// runtimeLib is where the library is, or is to be put, and whether there is
// one to be had for this machine at all.
func runtimeLib() (string, bool) {
	if path := os.Getenv(runtimeEnv); path != "" {
		return path, true
	}
	src, ok := runtimes[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", false
	}
	return filepath.Join(voicesDir(), runtimeFolder, src.lib), true
}

// canSing says whether this gscore can sing at all, and why not where it
// cannot.
func (a *App) canSing() (bool, string) {
	if !ort.Available() {
		if runtime.GOOS == "js" {
			return false, "Singing voices need gscore running on a computer, not in a page."
		}
		// Built with the nosing tag: see ort_other.go.
		return false, "This is the static build of gscore, which runs on any Linux " +
			"and cannot sing. The ordinary Linux download can."
	}
	if !a.local {
		return false, "Singing voices are fetched and sung on the machine gscore runs on."
	}
	if _, ok := runtimeLib(); !ok {
		return false, "ONNX Runtime " + runtimeVersion + ", which runs the voices, is not " +
			"published for this kind of machine (" + runtime.GOOS + ", " + runtime.GOARCH + ")."
	}
	return true, ""
}

// singers is what is open: the engine, once the library has been loaded,
// and the voices that have been read.
var singers struct {
	sync.Mutex
	engine *singing.Engine
	open   map[string]*singing.Voice

	// render is held while a line is sung, and while a voice is taken
	// away: one line at a time, and never a model closed under a line.
	render sync.Mutex
}

// singEngine is the engine, made the first time something is sung.
func singEngine() (*singing.Engine, error) {
	singers.Lock()
	defer singers.Unlock()
	if singers.engine != nil {
		return singers.engine, nil
	}
	path, ok := runtimeLib()
	if !ok || !fileExists(path) {
		return nil, errors.New("ONNX Runtime, which runs the singing voices, has not been fetched")
	}
	rt, err := ort.Load(path)
	if err != nil {
		return nil, err
	}
	e := singing.NewEngine(rt)
	e.Vocoder = vocoderDir
	e.Pronunciation = pronunciationDir
	singers.engine = e
	return e, nil
}

// vocoderDir is the folder of a shared vocoder, or empty where it has not
// been fetched.
func vocoderDir(name string) string {
	if name == "" || filepath.Base(name) != name {
		return ""
	}
	dir := filepath.Join(voicesDir(), vocodersFolder, name)
	if fileExists(filepath.Join(dir, "vocoder.yaml")) {
		return dir
	}
	return ""
}

// pronunciation is what has been tried and did not come.
var pronunciation struct {
	sync.Mutex
	failed map[string]time.Time
}

// pronunciationRetry is how long one that could not be fetched is left
// alone. A line is sung every second or two, and a machine with no
// network is not asked at each of them.
const pronunciationRetry = time.Minute

// pronunciationClient gives up. The fetch happens while a line waits to be
// sung, and a server that stops answering must not stop the singing.
var pronunciationClient = &http.Client{Timeout: 30 * time.Second}

// pronunciationDir is the folder of a pronunciation, by its name, fetched
// if it is not here yet. Empty where there is none of that name or it could
// not be fetched: the words are then sung on a plain vowel, and the reason
// is said on the terminal.
//
// Fetched when it is first wanted, and not with a voice, because a voice is
// as often put in the folder by hand as fetched from the window — and two
// megabytes are not worth a button of their own.
func pronunciationDir(name string) string {
	src, ok := pronunciations[name]
	if !ok {
		return ""
	}
	dir := filepath.Join(voicesDir(), pronunciationFolder, name)
	if singing.IsPronunciation(dir) {
		return dir
	}
	pronunciation.Lock()
	defer pronunciation.Unlock()
	if singing.IsPronunciation(dir) {
		return dir // fetched while this waited
	}
	if at, tried := pronunciation.failed[name]; tried && time.Since(at) < pronunciationRetry {
		return ""
	}
	err := func() error {
		archive, err := fetchFileWith(pronunciationClient, pronunciationBase+src.file, src.sum,
			false, &download{started: time.Now()})
		if err != nil {
			return err
		}
		defer os.Remove(archive)
		return unpacked(archive, func(tmp string) error {
			if !singing.IsPronunciation(tmp) {
				return errors.New("what arrived is not a pronunciation: a file of it is missing")
			}
			if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
				return err
			}
			os.RemoveAll(dir) // a folder of that name with less than all of it in
			return os.Rename(tmp, dir)
		})
	}()
	if err != nil {
		if pronunciation.failed == nil {
			pronunciation.failed = map[string]time.Time{}
		}
		pronunciation.failed[name] = time.Now()
		fmt.Fprintf(os.Stderr, "gscore: the pronunciation %q could not be fetched, "+
			"and the words it says are sung on a plain vowel: %v\n", name, err)
		return ""
	}
	return dir
}

// findVoice is the voice inside a folder: the folder itself, or one a
// level or two down — an archive unpacked by hand leaves the voice inside
// a folder of the archive's name.
func findVoice(dir string, depth int) string {
	if singing.IsVoice(dir) {
		if _, err := singing.Open(dir); err == nil {
			return dir
		}
	}
	if depth == 0 {
		return ""
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if found := findVoice(filepath.Join(dir, e.Name()), depth-1); found != "" {
			return found
		}
	}
	return ""
}

// singerVoice opens a voice by the name of its folder.
func singerVoice(id string) (*singing.Voice, error) {
	if id == "" || filepath.Base(id) != id || notAVoice(id) || strings.HasPrefix(id, ".") {
		return nil, fmt.Errorf("there is no singing voice called %q", id)
	}
	dir := findVoice(filepath.Join(voicesDir(), id), 2)
	if dir == "" {
		return nil, fmt.Errorf("the singing voice %q is not on this machine", id)
	}
	singers.Lock()
	defer singers.Unlock()
	if v := singers.open[dir]; v != nil {
		return v, nil
	}
	v, err := singing.Open(dir)
	if err != nil {
		return nil, err
	}
	if singers.open == nil {
		singers.open = map[string]*singing.Voice{}
	}
	singers.open[dir] = v
	return v, nil
}

// singerInfo is a voice that is on this machine.
type singerInfo struct {
	// ID is the name of its folder, which is what a staff names it by.
	ID        string   `json:"id"`
	Languages []string `json:"languages"`
	// Missing is what it still needs before it can sing, in words; empty
	// for a voice that is ready.
	Missing string `json:"missing,omitempty"`
}

// voiceMissing says what a voice still needs, or nothing.
func voiceMissing(v *singing.Voice) string {
	if v.OwnVocoder() == "" && vocoderDir(v.VocoderName()) == "" {
		return "its vocoder, " + v.VocoderName()
	}
	if path, ok := runtimeLib(); !ok || !fileExists(path) {
		return "ONNX Runtime"
	}
	return ""
}

// listSingers is the voices in the folder, by name.
func listSingers() []singerInfo {
	out := []singerInfo{}
	entries, _ := os.ReadDir(voicesDir())
	for _, e := range entries {
		v, err := singerVoice(e.Name())
		if err != nil {
			continue
		}
		langs := v.Languages()
		if langs == nil {
			langs = []string{}
		}
		out = append(out, singerInfo{ID: e.Name(), Languages: langs, Missing: voiceMissing(v)})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})
	return out
}

// singerStaff is one staff, as the window lists it.
type singerStaff struct {
	Name   string `json:"name"`
	Singer string `json:"singer"`
	Lang   string `json:"lang"`
	// Words says the staff has lyrics: the staves worth giving a voice.
	Words bool `json:"words"`
}

// singersAnswer is everything the window shows.
type singersAnswer struct {
	// Available is whether this gscore can sing, and Why the reason where
	// it cannot.
	Available bool   `json:"available"`
	Why       string `json:"why,omitempty"`
	// Dir is the folder the voices are in.
	Dir       string         `json:"dir"`
	Installed []singerInfo   `json:"installed"`
	Catalogue []singerSource `json:"catalogue"`
	Staves    []singerStaff  `json:"staves"`
}

func (a *App) singersAnswer() singersAnswer {
	out := singersAnswer{Installed: []singerInfo{}, Catalogue: []singerSource{}}
	for i, p := range a.score.Parts {
		st := singerStaff{Name: partName(p, i), Singer: p.Singer, Lang: p.SingerLang}
	words:
		for _, m := range p.Measures {
			for _, v := range m.Ordered() {
				if mk := marksOf(v.El); mk != nil && len(mk.Lyrics) > 0 {
					st.Words = true
					break words
				}
			}
		}
		out.Staves = append(out.Staves, st)
	}
	ok, why := a.canSing()
	out.Available, out.Why = ok, why
	if !ok {
		return out
	}
	out.Dir = voicesDir()
	out.Installed = listSingers()
	have := map[string]bool{}
	for _, s := range out.Installed {
		have[s.ID] = true
	}
	for _, s := range singerCatalogue {
		s.Installed = have[s.Name]
		out.Catalogue = append(out.Catalogue, s)
	}
	return out
}

// handleSingers lists the voices: those here, those that can be fetched,
// and which staff is sung by which.
func (a *App) handleSingers(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, a.singersAnswer())
}

// handleSinger gives a staff a singing voice, or takes it away.
//
// An edit like any other: it is written in the file, so it can be undone.
// A voice that is not on this machine can be named — the score may have
// come from a machine that has it — and the staff is then played by its
// instrument, as it is wherever nothing can sing.
func (a *App) handleSinger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Part   int    `json:"part"`
		Singer string `json:"singer"`
		Lang   string `json:"lang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "the voice could not be read: "+err.Error(), http.StatusBadRequest)
		return
	}
	a.lock()
	defer a.mu.Unlock()
	if in.Part < 0 || in.Part >= len(a.score.Parts) {
		http.Error(w, fmt.Sprintf("there is no staff %d", in.Part+1), http.StatusBadRequest)
		return
	}
	p := a.score.Parts[in.Part]
	p.Singer = strings.TrimSpace(in.Singer)
	p.SingerLang = ""
	if p.Singer != "" {
		p.SingerLang = strings.TrimSpace(in.Lang)
	}
	writeJSON(w, a.singersAnswer())
}

// handleSingerFetch fetches a voice from the list and whatever it needs.
func (a *App) handleSingerFetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if ok, why := a.canSing(); !ok {
		http.Error(w, why, http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	var src *singerSource
	for i := range singerCatalogue {
		if singerCatalogue[i].ID == q.Get("id") {
			src = &singerCatalogue[i]
		}
	}
	if src == nil {
		http.Error(w, "no such singing voice", http.StatusBadRequest)
		return
	}
	prog := watchDownload(q.Get("job"))
	// What is to come, as far as it is known: the bar then fills across
	// the voice and what it needs, and not once for each.
	here := findVoice(filepath.Join(voicesDir(), safeFileName(src.Name)), 2) != ""
	needsVocoder := src.Vocoder != "" && vocoderDir(src.Vocoder) == ""
	if !here {
		prog.expect(src.Size)
	}
	if needsVocoder {
		prog.expect(vocoders[src.Vocoder].Size)
	}

	err := func() error {
		if err := fetchRuntime(prog); err != nil {
			return err
		}
		if !here {
			archive, err := fetchFile(src.URL, src.Sum, true, prog)
			if err != nil {
				return err
			}
			defer os.Remove(archive)
			if _, err := installVoice(archive, src.Name); err != nil {
				return err
			}
		}
		return fetchVocoder(src.Vocoder, true, prog)
	}()
	prog.finish(err)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, a.singersAnswer())
}

// handleSingerAdd adds a voice from an archive already on the disk: the
// zip a voice's maker publishes, chosen in the system's file panel.
func (a *App) handleSingerAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if ok, why := a.canSing(); !ok {
		http.Error(w, why, http.StatusForbidden)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		picked, err := pickFile()
		if err != nil {
			http.Error(w, "the file panel could not be opened: "+err.Error(),
				http.StatusNotImplemented)
			return
		}
		if picked == "" {
			writeJSON(w, map[string]any{"cancelled": true})
			return
		}
		path = picked
	}
	prog := watchDownload(r.URL.Query().Get("job"))
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var missing string
	err := func() error {
		dir, err := installVoice(path, name)
		if err != nil {
			return err
		}
		v, err := singing.Open(dir)
		if err != nil {
			return err
		}
		if err := fetchRuntime(prog); err != nil {
			return err
		}
		if v.OwnVocoder() != "" {
			return nil
		}
		// A vocoder gscore does not know where to find is not a reason to
		// refuse the voice: it is said, with where to put it.
		if _, known := vocoders[v.VocoderName()]; !known {
			missing = v.VocoderName()
			return nil
		}
		return fetchVocoder(v.VocoderName(), false, prog)
	}()
	prog.finish(err)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := map[string]any{"singers": a.singersAnswer()}
	if missing != "" {
		out["note"] = fmt.Sprintf("The voice is in place, and it needs the vocoder %q, "+
			"which gscore does not know where to fetch. Put its folder in %s.",
			missing, filepath.Join(voicesDir(), vocodersFolder))
	}
	writeJSON(w, out)
}

// handleSingerRemove takes a voice off the disk.
func (a *App) handleSingerRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if ok, why := a.canSing(); !ok {
		http.Error(w, why, http.StatusForbidden)
		return
	}
	id := r.URL.Query().Get("id")
	if _, err := singerVoice(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	dir := filepath.Join(voicesDir(), id)

	// Not while a line is being sung with it: its models are closed first,
	// and a model closed under a line is a crash.
	singers.render.Lock()
	singers.Lock()
	if singers.engine != nil {
		singers.engine.Forget(dir)
	}
	for open := range singers.open {
		if open == dir || strings.HasPrefix(open, dir+string(filepath.Separator)) {
			delete(singers.open, open)
		}
	}
	singers.Unlock()
	err := os.RemoveAll(dir)
	singers.render.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, a.singersAnswer())
}

/*
 * Fetching and unpacking
 */

// expect says how much is to come, where it is known before it starts.
func (d *download) expect(n int64) {
	d.mu.Lock()
	d.total += n
	d.mu.Unlock()
}

// fetchFile downloads to a temporary file in the voices' folder and checks
// it against its sum, where it has one. The caller unpacks it and takes it
// away. counted says its size is already in what the progress expects.
func fetchFile(url, sum string, counted bool, prog *download) (string, error) {
	return fetchFileWith(http.DefaultClient, url, sum, counted, prog)
}

func fetchFileWith(client *http.Client, url, sum string, counted bool, prog *download) (string, error) {
	dir := voicesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the download answered %s", resp.Status)
	}
	if !counted && resp.ContentLength > 0 {
		prog.expect(resp.ContentLength)
	}
	tmp, err := os.CreateTemp(dir, ".download-*.part")
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, hash), counter{r: resp.Body, d: prog})
	tmp.Close()
	if err == nil && sum != "" && hex.EncodeToString(hash.Sum(nil)) != sum {
		err = errors.New("what arrived is not the file that was expected " +
			"(its checksum is different), and it was not kept")
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// The most an archive may unpack to. A voice is under a gigabyte; this is
// the room an archive is given before it is taken for something else.
const (
	unpackBytes = 6 << 30
	unpackFiles = 50000
)

// unzipInto unpacks an archive into a folder, and refuses one that would
// write anywhere else.
func unzipInto(archive, dst string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("that is not a zip archive: %w", err)
	}
	defer z.Close()
	if len(z.File) > unpackFiles {
		return errors.New("that archive has too many files in it to be a voice")
	}
	var total int64
	for _, f := range z.File {
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("that archive has a file that is not inside it (%s)", f.Name)
		}
		path := filepath.Join(dst, name)
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			continue // a link, or something stranger: a voice has none
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			in.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, unpackBytes-total+1))
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if total += n; total > unpackBytes {
			return errors.New("that archive unpacks to more than a voice is")
		}
	}
	return nil
}

// unpacked unpacks an archive beside where it is going and hands the folder
// to keep, which moves what it wants out of it; the rest is taken away.
func unpacked(archive string, keep func(dir string) error) error {
	if err := os.MkdirAll(voicesDir(), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(voicesDir(), ".unpacking-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := unzipInto(archive, tmp); err != nil {
		return err
	}
	return keep(tmp)
}

// installVoice unpacks a voice's archive into the folder of voices, under a
// name, and answers the voice's folder. A voice of that name already there
// is left as it is: nothing is written over.
func installVoice(archive, name string) (string, error) {
	name = safeFileName(name)
	dst := filepath.Join(voicesDir(), name)
	if notAVoice(name) {
		return "", fmt.Errorf("a voice cannot be called %s", name)
	}
	if _, err := os.Stat(dst); err == nil {
		if dir := findVoice(dst, 2); dir != "" {
			return dir, nil
		}
		return "", fmt.Errorf("there is already a folder called %s in %s, and it is not a voice",
			name, voicesDir())
	}
	err := unpacked(archive, func(tmp string) error {
		root := findVoice(tmp, 3)
		if root == "" {
			return errors.New("that archive is not a DiffSinger voice: " +
				"there is no dsconfig.yaml naming an acoustic model in it")
		}
		return os.Rename(root, dst)
	})
	if err != nil {
		return "", err
	}
	return dst, nil
}

// fetchVocoder fetches a shared vocoder, where it is not here already.
// counted says the progress already expects it.
func fetchVocoder(name string, counted bool, prog *download) error {
	if name == "" || vocoderDir(name) != "" {
		return nil
	}
	src, ok := vocoders[name]
	if !ok {
		return fmt.Errorf("gscore does not know where to fetch the vocoder %q", name)
	}
	archive, err := fetchFile(src.URL, src.Sum, counted && src.Size > 0, prog)
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	dst := filepath.Join(voicesDir(), vocodersFolder, name)
	return unpacked(archive, func(tmp string) error {
		if !fileExists(filepath.Join(tmp, "vocoder.yaml")) {
			return errors.New("what arrived is not a vocoder: it has no vocoder.yaml")
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		os.RemoveAll(dst) // a folder of that name with no vocoder in it
		return os.Rename(tmp, dst)
	})
}

// fetchRuntime fetches ONNX Runtime, where it is not here already: the one
// library out of Microsoft's archive for this machine.
func fetchRuntime(prog *download) error {
	path, ok := runtimeLib()
	if !ok {
		return errors.New("ONNX Runtime is not published for this kind of machine")
	}
	if fileExists(path) {
		return nil
	}
	if os.Getenv(runtimeEnv) != "" {
		return fmt.Errorf("%s names %s, and there is no such file", runtimeEnv, path)
	}
	src := runtimes[runtime.GOOS+"/"+runtime.GOARCH]
	archive, err := fetchFile(runtimeBase+src.file, src.sum, false, prog)
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".part"
	defer os.Remove(tmp)
	if strings.HasSuffix(src.file, ".zip") {
		err = libraryFromZip(archive, src.lib, tmp)
	} else {
		err = libraryFromTar(archive, src.lib, tmp)
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// The library is some tens of megabytes; this is the most it is let be.
const libraryBytes = 1 << 30

func writeLibrary(in io.Reader, dst string) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, libraryBytes))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func libraryFromTar(archive, lib, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("there is no %s in ONNX Runtime's archive", lib)
		}
		if err != nil {
			return err
		}
		// The file itself, and not the links to it that stand beside it.
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == lib {
			return writeLibrary(tr, dst)
		}
	}
}

func libraryFromZip(archive, lib, dst string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Mode().IsRegular() && filepath.Base(filepath.FromSlash(f.Name)) == lib {
			in, err := f.Open()
			if err != nil {
				return err
			}
			defer in.Close()
			return writeLibrary(in, dst)
		}
	}
	return fmt.Errorf("there is no %s in ONNX Runtime's archive", lib)
}
