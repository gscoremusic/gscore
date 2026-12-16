/*
 * preview.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package preview

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stricaud/gscore/internal/app"
	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format"
	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
	ghtml "github.com/stricaud/gscore/internal/render/html"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
	"github.com/stricaud/gscore/internal/render/svg"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/symbol"
)

/*
 * gscore DIR, or -preview: a folder of scores, looked through the way a
 * folder of photographs is.
 *
 * The first page of every score in the folder, side by side with its name
 * under it, and the folders inside it to go into. A score opened from there
 * opens in the editor, a window of its own; the play button on its card
 * shows the page -o OUT.html writes instead — the whole of the music and a
 * player — so the one being looked for can be heard before it is opened,
 * and the arrow keys go on to the next.
 *
 * A folder is read when it is opened and a page is engraved when it comes
 * into view: a shelf of three thousand files is not read through before the
 * first of them can be seen. Everything is kept once made, and made again
 * when the file changes.
 *
 * Only what is under the folder it was started on can be reached. The
 * addresses carry paths, and they are opened through an os.Root, which will
 * not follow one out of it.
 */

// Run serves the gallery of dir on addr, opening it in a browser
// where open says to, and does not return while it serves.
func Run(dir, addr string, open bool) error {
	pv, err := newPreviewer(dir)
	if err != nil {
		return err
	}
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Printf("previewing %s at %s\n", pv.path, url)
	if open {
		app.Launch(url)
	}
	return http.Serve(ln, pv.handler())
}

// newPreviewer looks through dir, which has to be a folder.
func newPreviewer(dir string) (*previewer, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder; -preview looks through a folder of scores", dir)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	return &previewer{
		root:  root,
		path:  abs,
		work:  make(chan struct{}, max(1, runtime.NumCPU())),
		items: map[string]*previewItem{},
		edit:  openInEditor,
	}, nil
}

// openInEditor starts gscore on file, in a window of its own that stays
// open when the preview stops.
func openInEditor(file string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, file)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// handler is the gallery's addresses: the folders, the first pages, the
// scores to play, and the music font they are all drawn in.
func (pv *previewer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", pv.gallery)
	mux.HandleFunc("GET /thumb", pv.thumb)
	mux.HandleFunc("GET /view", pv.view)
	mux.HandleFunc("POST /open", pv.open)
	mux.HandleFunc("GET /font.otf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/otf")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(smufl.FontData())
	})
	return mux
}

type previewer struct {
	root *os.Root
	path string // the folder on disk, for saying which one this is
	// work holds how many scores may be engraved at once: one per core,
	// so that a page of thumbnails asked for together does not ask for
	// all of them at once.
	work chan struct{}

	mu    sync.Mutex
	items map[string]*previewItem

	// edit opens a score, by its path on disk, in the editor.
	edit func(file string) error
}

// previewItem is one score and what has been made of it, for as long as
// the file stays as it was.
type previewItem struct {
	mod  time.Time
	size int64

	readOnce sync.Once
	score    *model.Score
	symbols  *symbol.Registry
	readErr  error

	thumbOnce sync.Once
	thumb     []byte
	thumbErr  error

	pageOnce sync.Once
	page     []byte
	pageErr  error

	scope string // the drawing's own class, so its styles stay its own
}

// clean turns a path from an address into one under the root, or says it
// is not one.
func clean(p string) (string, error) {
	p = path.Clean("/" + strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return ".", nil
	}
	local := filepath.FromSlash(p)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("%q is not in the folder being previewed", p)
	}
	return local, nil
}

// isScore says whether a file is one gscore can read, by its name.
func isScore(name string) bool {
	if strings.HasPrefix(name, ".") {
		return false
	}
	_, err := format.ImporterFor(name)
	return err == nil
}

// item is the score at rel, made afresh if the file has changed since it
// was last asked for.
func (pv *previewer) item(rel string) (*previewItem, error) {
	info, err := pv.root.Stat(rel)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || !isScore(info.Name()) {
		return nil, fmt.Errorf("%s is not a score", filepath.ToSlash(rel))
	}
	pv.mu.Lock()
	defer pv.mu.Unlock()
	it := pv.items[rel]
	if it == nil || !it.mod.Equal(info.ModTime()) || it.size != info.Size() {
		it = &previewItem{mod: info.ModTime(), size: info.Size(),
			scope: fmt.Sprintf("pv%d", len(pv.items)+1)}
		pv.items[rel] = it
	}
	return it, nil
}

// read loads the score, once. A file that holds several — the movements of
// a sonata — is shown by its first.
func (pv *previewer) read(rel string, it *previewItem) error {
	it.readOnce.Do(func() {
		imp, err := format.ImporterFor(rel)
		if err != nil {
			it.readErr = err
			return
		}
		f, err := pv.root.Open(rel)
		if err != nil {
			it.readErr = err
			return
		}
		defer f.Close()
		scores, err := format.ImportAll(imp, f)
		if len(scores) == 0 || scores[0] == nil {
			if err == nil {
				err = errors.New("there is no music in it")
			}
			it.readErr = err
			return
		}
		// Whatever could be read is worth seeing; what could not is the
		// editor's business, where the log says what it was.
		it.score = scores[0]
		if strings.EqualFold(filepath.Ext(rel), ".gscore") {
			if g, err := pv.root.Open(rel); err == nil {
				it.symbols, _ = gscorefmt.ReadSymbols(g)
				g.Close()
			}
		}
	})
	return it.readErr
}

// busy takes a turn at the engraver, and gives it back.
func (pv *previewer) busy() func() {
	pv.work <- struct{}{}
	return func() { <-pv.work }
}

// safely runs a drawing and turns a panic into an error: one score the
// engraver cannot cope with is a card that says so, not a gallery gone.
func safely(f func() ([]byte, error)) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("could not be drawn: %v", r)
		}
	}()
	return f()
}

func (pv *previewer) thumb(w http.ResponseWriter, r *http.Request) {
	rel, err := clean(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	it, err := pv.item(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	it.thumbOnce.Do(func() {
		done := pv.busy()
		defer done()
		if err := pv.read(rel, it); err != nil {
			it.thumbErr = err
			return
		}
		it.thumb, it.thumbErr = safely(func() ([]byte, error) {
			return firstPage(it.score, it.symbols, it.scope)
		})
	})
	if it.thumbErr != nil {
		http.Error(w, it.thumbErr.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(it.thumb)
}

// open opens a score in the editor, on the machine the preview runs on.
//
// Only for the gallery's own page: a window opened on this machine is not
// something another site, or another machine reaching a preview served with
// -serve, gets to ask for.
func (pv *previewer) open(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		http.Error(w, "not from the gallery", http.StatusForbidden)
		return
	}
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || !net.ParseIP(h).IsLoopback() {
		http.Error(w, "scores open in the editor on the machine the preview runs on", http.StatusForbidden)
		return
	}
	rel, err := clean(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	info, err := pv.root.Stat(rel)
	if err != nil || info.IsDir() || !isScore(info.Name()) {
		http.Error(w, "no such score", http.StatusNotFound)
		return
	}
	if err := pv.edit(filepath.Join(pv.path, rel)); err != nil {
		http.Error(w, "could not open gscore: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (pv *previewer) view(w http.ResponseWriter, r *http.Request) {
	rel, err := clean(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	it, err := pv.item(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	it.pageOnce.Do(func() {
		done := pv.busy()
		defer done()
		if err := pv.read(rel, it); err != nil {
			it.pageErr = err
			return
		}
		it.page, it.pageErr = safely(func() ([]byte, error) {
			return scorePage(it.score, it.symbols)
		})
	})
	if it.pageErr != nil {
		http.Error(w, it.pageErr.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(it.page)
}

// ownFonts says whether a drawing is set in anything but the music font
// the gallery serves, so has to carry its fonts with it.
func ownFonts(lay *engrave.Layout) bool {
	return (lay.Font != nil && lay.Font.Family != smufl.FontFamily) ||
		lay.ChordFace != nil || len(lay.Faces) > 0
}

// firstPage is the first page of a score as it is printed, on a sheet the
// shape of its paper, to go inside the gallery.
func firstPage(s *model.Score, syms *symbol.Registry, scope string) ([]byte, error) {
	// Set as -o OUT.pdf sets it, so that the first page here is the first
	// page of the PDF.
	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.ShowMeasureNumbers = true
	eopt.ShowPartNames = len(s.Parts) > 1
	popt := app.PaperFor(s.Page)
	popt, eopt = gpdf.Fit(s, popt, eopt)
	lay := engrave.Engrave(s, eopt)

	top, bottom := 0.0, lay.Height
	marginTop := popt.MarginTop
	if bands := gpdf.PageBands(lay, popt); len(bands) > 0 {
		top, bottom = bands[0].Top, bands[0].Bottom
		marginTop = bands[0].MarginTop
	}
	ropt := svg.DefaultOptions()
	ropt.StaffSpace = popt.StaffSpace
	ropt.Symbols = syms
	ropt.Scope = scope
	ropt.EmbedFont = ownFonts(lay)
	// Less the engraver's own border at the sides, as the PDF leaves it
	// off: the page margins are the margins. And as wide as the line the
	// paper holds, not as the ink: a score of one short system was cut to
	// that system and then stretched across the sheet, a bar of music the
	// width of a page.
	line := (popt.PageWidth - popt.MarginLeft - popt.MarginRight) / popt.StaffSpace
	ropt.Crop = &svg.Box{X0: lay.Inset, Y0: top, X1: lay.Inset + max(line, lay.Width-2*lay.Inset), Y1: bottom}

	// The margins as shares of the sheet's width, which is what a
	// percentage of padding is measured against on every side.
	share := func(v float64) float64 { return 100 * v / popt.PageWidth }
	var b bytes.Buffer
	fmt.Fprintf(&b, `<div class="sheet" style="aspect-ratio:%.1f/%.1f;padding:%.2f%% %.2f%% 0 %.2f%%">`,
		popt.PageWidth, popt.PageHeight, share(marginTop), share(popt.MarginRight), share(popt.MarginLeft))
	if err := svg.Render(&b, lay, ropt); err != nil {
		return nil, err
	}
	b.WriteString("</div>")
	return b.Bytes(), nil
}

// scorePage is the page -o OUT.html writes: the music and a player.
func scorePage(s *model.Score, syms *symbol.Registry) ([]byte, error) {
	eopt := engrave.DefaultOptions()
	eopt.ShowPartNames = len(s.Parts) > 1
	lay := engrave.Refill(s, eopt, engrave.Engrave(s, eopt))

	ropt := svg.DefaultOptions()
	ropt.Symbols = syms
	hopt := ghtml.DefaultOptions()
	hopt.SVG = ropt
	if !ownFonts(lay) {
		hopt.FontURL = "/font.otf"
	}
	hopt.Sound = app.PageSound(s, lay, ropt.StaffSpace)
	var b bytes.Buffer
	if err := ghtml.Render(&b, lay, s, nil, hopt); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

/*
 * The gallery.
 */

type previewCrumb struct {
	Name, Path string
	Here       bool // the folder being shown, which is not a link
}

type previewFolder struct {
	Name, Path string
	Scores     int // directly inside it
	Folders    int
}

type previewScore struct{ Name, Path string }

type previewPage struct {
	Root    string
	Here    string
	Crumbs  []previewCrumb
	Folders []previewFolder
	Scores  []previewScore
	Font    string
}

func (pv *previewer) gallery(w http.ResponseWriter, r *http.Request) {
	rel, err := clean(r.URL.Query().Get("dir"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	entries, err := fs.ReadDir(pv.root.FS(), filepath.ToSlash(rel))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	page := previewPage{Root: filepath.Base(pv.path), Font: smufl.FontFamily}
	// The way back up: the folder it was started on, and each one down to
	// this.
	page.Crumbs = []previewCrumb{{Name: page.Root, Path: ""}}
	if rel != "." {
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for i, p := range parts {
			page.Crumbs = append(page.Crumbs, previewCrumb{Name: p, Path: strings.Join(parts[:i+1], "/")})
		}
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		p := path.Join(filepath.ToSlash(rel), name)
		if rel == "." {
			p = name
		}
		// A link is followed if it stays inside: the root says whether it
		// does.
		info, err := pv.root.Stat(filepath.FromSlash(p))
		if err != nil {
			continue
		}
		switch {
		case info.IsDir():
			f := previewFolder{Name: name, Path: p}
			if inner, err := fs.ReadDir(pv.root.FS(), p); err == nil {
				for _, x := range inner {
					switch {
					case strings.HasPrefix(x.Name(), "."):
					case x.IsDir():
						f.Folders++
					case isScore(x.Name()):
						f.Scores++
					}
				}
			}
			page.Folders = append(page.Folders, f)
		case isScore(name):
			page.Scores = append(page.Scores, previewScore{Name: name, Path: p})
		}
	}
	byName := func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }
	slices.SortFunc(page.Folders, func(a, b previewFolder) int { return byName(a.Name, b.Name) })
	slices.SortFunc(page.Scores, func(a, b previewScore) int { return byName(a.Name, b.Name) })

	last := &page.Crumbs[len(page.Crumbs)-1]
	last.Here = true
	page.Here = last.Name

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := galleryPage.Execute(w, page); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

var galleryPage = template.Must(template.New("gallery").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Here}} — gscore preview</title>
<style>
@font-face{font-family:"{{.Font}}";src:url("/font.otf");}
*{box-sizing:border-box}
body{margin:0;font:15px/1.4 -apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif;background:#ececec;color:#222}
header{position:sticky;top:0;z-index:1;background:#f8f8f8;border-bottom:1px solid #d4d4d4;padding:10px 20px;display:flex;gap:16px;align-items:baseline}
nav a{color:#2a5db0;text-decoration:none}
nav a:hover{text-decoration:underline}
nav .sep{color:#999;margin:0 6px}
nav b{font-weight:600}
header .count{color:#777;margin-left:auto;font-size:13px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:28px 22px;padding:24px 20px 60px}
.card{cursor:pointer;display:flex;flex-direction:column;gap:8px;min-width:0;text-decoration:none;color:inherit}
.frame{position:relative;background:#fff;box-shadow:0 1px 3px rgba(0,0,0,.18);border-radius:2px;overflow:hidden;aspect-ratio:210/297;transition:box-shadow .15s,transform .15s}
.card:hover .frame,.card:focus-visible .frame{box-shadow:0 4px 14px rgba(0,0,0,.25);transform:translateY(-2px)}
.sheet{width:100%;background:#fff}
.sheet svg{display:block;width:100%;height:auto}
.frame .msg{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;padding:14px;text-align:center;color:#999;font-size:13px}
.frame.failed .msg{color:#b03030}
.play{position:absolute;right:10px;bottom:10px;width:42px;height:42px;border-radius:50%;border:0;background:rgba(30,30,30,.8);color:#fff;font-size:17px;cursor:pointer;opacity:0;transition:opacity .15s}
.card:hover .play,.play:focus-visible{opacity:1}
.card.opened .frame{box-shadow:0 0 0 3px #2a5db0}
.name{font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.folder .frame{aspect-ratio:auto;height:auto;background:#f6f1dc;display:flex;flex-direction:column;justify-content:center;align-items:center;padding:28px 10px;gap:6px}
.folder .icon{font-size:44px;line-height:1}
.folder .what{font-size:12px;color:#7a7259}
.empty{padding:40px 20px;color:#777}
#viewer{position:fixed;inset:0;z-index:2;background:rgba(20,20,20,.92);display:none;flex-direction:column}
#viewer.open{display:flex}
#viewer .bar{display:flex;align-items:center;gap:10px;padding:8px 14px;color:#eee;background:#1d1d1d}
#viewer .bar .title{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
#viewer .bar button{background:#3a3a3a;color:#eee;border:0;border-radius:4px;padding:6px 12px;font-size:14px;cursor:pointer}
#viewer .bar button:hover{background:#505050}
#viewer iframe{flex:1;border:0;background:#fff;margin:0 14px 14px;border-radius:2px}
</style>
<body>
<header>
<nav>{{range $i, $c := .Crumbs}}{{if $i}}<span class="sep">/</span>{{end}}{{if $c.Here}}<b>{{$c.Name}}</b>{{else}}<a href="/?dir={{$c.Path}}">{{$c.Name}}</a>{{end}}{{end}}</nav>
<span class="count">{{len .Folders}} folder{{if ne (len .Folders) 1}}s{{end}} · {{len .Scores}} score{{if ne (len .Scores) 1}}s{{end}}</span>
</header>
<div class="grid">
{{range .Folders}}<a class="card folder" href="/?dir={{.Path}}">
<div class="frame"><div class="icon">📁</div><div class="what">{{.Scores}} score{{if ne .Scores 1}}s{{end}}{{if .Folders}} · {{.Folders}} folder{{if ne .Folders 1}}s{{end}}{{end}}</div></div>
<div class="name" title="{{.Name}}">{{.Name}}</div></a>
{{end}}
{{range $i, $s := .Scores}}<div class="card score" tabindex="0" title="Open in gscore" data-i="{{$i}}" data-path="{{$s.Path}}" data-name="{{$s.Name}}">
<div class="frame"><div class="msg">…</div><button class="play" title="Play" aria-label="Play {{$s.Name}}">▶</button></div>
<div class="name" title="{{$s.Name}}">{{$s.Name}}</div></div>
{{end}}
</div>
{{if and (not .Folders) (not .Scores)}}<p class="empty">Nothing gscore can read in this folder.</p>{{end}}
<div id="viewer" role="dialog" aria-modal="true">
<div class="bar"><button id="prev" title="Previous (←)">◀</button><button id="next" title="Next (→)">▶</button>
<span class="title" id="vtitle"></span><span id="vcount"></span><button id="edit" title="Open in gscore (Enter)">Open in gscore</button><button id="close" title="Close (Esc)">✕</button></div>
<iframe id="frame" allow="autoplay" title="Score"></iframe>
</div>
<script>
(function () {
  var cards = Array.prototype.slice.call(document.querySelectorAll(".card.score"));

  // The first pages, fetched as they come into view rather than all at once.
  function load(card) {
    var frame = card.querySelector(".frame");
    fetch("/thumb?path=" + encodeURIComponent(card.dataset.path)).then(function (r) {
      return r.text().then(function (t) { return { ok: r.ok, text: t }; });
    }).then(function (res) {
      if (res.ok) {
        frame.querySelector(".msg").remove();
        frame.insertAdjacentHTML("afterbegin", res.text);
      } else {
        frame.classList.add("failed");
        frame.querySelector(".msg").textContent = res.text.trim();
      }
    }).catch(function (e) {
      frame.classList.add("failed");
      frame.querySelector(".msg").textContent = String(e);
    });
  }
  var seen = new IntersectionObserver(function (entries) {
    entries.forEach(function (e) {
      if (!e.isIntersecting) return;
      seen.unobserve(e.target);
      load(e.target);
    });
  }, { rootMargin: "600px" });
  cards.forEach(function (c) { seen.observe(c); });

  // One score at a time, over the gallery, with the arrows going on to
  // the next.
  var viewer = document.getElementById("viewer");
  var frame = document.getElementById("frame");
  var at = -1, wantPlay = false;
  function show(i, play) {
    if (i < 0 || i >= cards.length) return;
    at = i;
    wantPlay = play;
    var c = cards[i];
    document.getElementById("vtitle").textContent = c.dataset.path;
    document.getElementById("vcount").textContent = (i + 1) + " / " + cards.length;
    viewer.classList.add("open");
    frame.src = "/view?path=" + encodeURIComponent(c.dataset.path);
  }
  function close() {
    viewer.classList.remove("open");
    frame.src = "about:blank";
    if (at >= 0) cards[at].focus();
  }
  function key(e) {
    if (!viewer.classList.contains("open")) {
      if (e.key === "Enter" && document.activeElement && document.activeElement.dataset.i !== undefined) {
        edit(cards[+document.activeElement.dataset.i]);
      }
      return;
    }
    if (e.key === "Escape") { close(); e.preventDefault(); }
    else if (e.key === "Enter") { edit(cards[at]); e.preventDefault(); }
    else if (e.key === "ArrowLeft") { show(at - 1, false); e.preventDefault(); }
    else if (e.key === "ArrowRight") { show(at + 1, false); e.preventDefault(); }
  }
  document.addEventListener("keydown", key);
  frame.addEventListener("load", function () {
    var doc;
    try { doc = frame.contentDocument; } catch (e) { return; }
    if (!doc || frame.src === "about:blank") return;
    // The keys work with the score in front, where the focus is.
    doc.addEventListener("keydown", key);
    frame.contentWindow.focus();
    if (wantPlay) {
      var b = doc.getElementById("play");
      if (b) b.click();
    }
  });
  // Opening a score is opening it in gscore.
  function edit(c) {
    fetch("/open?path=" + encodeURIComponent(c.dataset.path), { method: "POST" }).then(function (r) {
      if (!r.ok) return r.text().then(function (t) { alert(t.trim()); });
      c.classList.add("opened");
      setTimeout(function () { c.classList.remove("opened"); }, 1200);
    }).catch(function (e) { alert(String(e)); });
  }
  cards.forEach(function (c) {
    c.addEventListener("click", function (e) {
      if (e.target.classList.contains("play")) show(+c.dataset.i, true);
      else edit(c);
    });
  });
  document.getElementById("prev").onclick = function () { show(at - 1, false); };
  document.getElementById("next").onclick = function () { show(at + 1, false); };
  document.getElementById("close").onclick = close;
  document.getElementById("edit").onclick = function () { edit(cards[at]); };
})();
</script>
`))
