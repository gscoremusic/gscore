<p align="center">
  <img src="assets/icon/gscore.png" width="128" alt="Gilbert, the gscore mascot">
</p>

<h1 align="center">Gscore</h1>

<p align="center">
  <b>Music notation that gives you your hours back.</b><br>
  It reads PDF so you do not retype it, and writes a bar as fast as you can type it.
</p>

A musical score editor built for writing music fast:
one key per note value, a typing bar, and a continuous strip of music rather
than a page to fight while you work. Then it plays, prints, and goes out as a
file other programs read or a page that plays itself.

![The editor: two scores open in tabs, one of them playing](docs/images/readme-editor.png)

## What it does

```mermaid
flowchart LR
  subgraph inputs [What goes in]
    files["<b>Score files</b><br/>MusicXML · MuseScore · Finale<br/>Dorico · Guitar Pro · LilyPond<br/>ABC · NoteWorthy · GUIDO · tab"]
    pages["<b>PDFs and pictures</b><br/>engraved PDFs, read exactly<br/>scans and photos, through homr"]
    keys["<b>Fast entry</b><br/>one key per note value<br/>a typing bar · a MIDI keyboard"]
    mic["<b>Your own instrument</b><br/>recorded a note at a time"]
  end
  g(["<b>gscore</b><br/>write · engrave · play · analyse"])
  subgraph outputs [What comes out]
    paper["<b>Paper</b><br/>PDF · SVG · score and parts"]
    others["<b>Other programs</b><br/>MusicXML · MIDI · LilyPond<br/>ABC · GUIDO"]
    sound["<b>Sound and film</b><br/>FLAC audio<br/>MP4 video of the score playing"]
    web["<b>The web</b><br/>a page that plays<br/>a score inside your own page"]
    own["<b>.gscore</b><br/>one file that is also a PDF"]
  end
  files --> g
  pages --> g
  keys --> g
  mic --> g
  g --> paper
  g --> others
  g --> sound
  g --> web
  g --> own
```

**Write as fast as you think.** Type `8abcdef` and six eighth notes climb the
staff. Every note value and every mark has a key of its own.

![The typing bar under a new score](docs/images/readme-typing.png)

**Open almost anything.** Score files from the other notation programs, and
PDFs: one made by a notation program is read back note for note, and the
reading is shown over the page so you can check it. Scans and photographs
go through [homr](https://github.com/liebharc/homr).

![A PDF read back into music, with the reading drawn over the page](docs/images/readme-pdf.png)

**Engrave it your way.** Every distance the engraver uses is a number you can
change, with a picture of what it does, saved with the score or as a profile
for all of them.

![The engraving options, on the page about slurs and ties](docs/images/readme-engraving.png)

And the rest, briefly:

- **Tabs**, one score in each; a work in several movements opens one movement
  to a tab and saves back as one file.
- **Playback** through a General MIDI soundfont, or one you record from your
  own instrument; audio and video exports.
- **Analysis**: harmony, range, keys, voice leading, rhythm.
- **Scripting**: everything the editor does is an HTTP endpoint, so a score
  can be written, engraved and recorded with `curl`.

## Install

From [the latest release](https://github.com/gscoremusic/gscore/releases/latest):

| | Download | Then |
|---|---|---|
| macOS | `Gscore-<version>.dmg` | Open it, drag Gscore to Applications |
| Windows | `gscore-<version>-windows-setup.exe` | Run it |
| Linux | `gscore-<version>-linux-amd64.tar.gz` | Unpack, run `./gscore`, or `sudo ./install.sh` |
| Linux, static | `gscore-<version>-linux-amd64-static.tar.gz` | The same, for Alpine and other distributions without glibc; no singing voices |
| Debian, Ubuntu | `gscore_<version>_amd64.deb` | `sudo apt install ./gscore_<version>_amd64.deb` |

Each one carries a soundfont, so it plays real instruments the first time it
is opened. None is signed with a paid certificate, so macOS and Windows will
want telling once that you meant to open it; the release notes say how.

## In a web page

The whole program compiles to WebAssembly, so a page about a piece of music
can show it and play it with nothing behind it but a file host.

A score kept in a file, in a frame:

```html
<iframe src="https://gscore.music/app/?player=1&score=https://example.org/tune.abc"
        width="100%" height="220" style="border:0"></iframe>
```

Or the music written into the page itself, and one script:

```html
<script src="https://gscore.music/app/embed.js"></script>

<div class="gscore">
X:1
T:A tune
M:C
L:1/4
K:C
c2 c'2 | b2 a2 | g2 f2 | e2 d2 :|
</div>
```

`player=1` leaves the score and a play button and takes the editor away.
`score=` is read from the gscore page, so give it a whole address.

### The script from a CDN

Yes, and there is nothing to publish: [jsDelivr](https://www.jsdelivr.com/)
serves any file of a public GitHub repository.

```html
<script src="https://cdn.jsdelivr.net/gh/gscoremusic/gscore@latest/web/site/embed.js"
        data-app="https://gscore.music/app/"></script>
```

`@latest` follows the newest release; put a release tag there instead (`@v`
and the number) to pin the script a page loads. `data-app` says where the
editor itself is: the script only makes the frames, and the editor that runs
in them is served from GitHub Pages, or from a copy of your own built with
`make web`.

Every setting, driving a frame from your own page, and hosting it yourself
are in [the embedding guide](docs/embedding.md).

## Documentation

Everything is published at
[gscore.music/docs/](https://gscore.music/docs/),
built from the [`docs/`](docs/) folder. The places to start:

- [Quick start](docs/quickstart.md): twenty minutes from opening it to a
  printed part.
- [The manual](docs/manual.md), in full.
- [How it is put together](docs/architecture.md), for anybody changing it.

## Build it

```sh
go build ./...
go test ./...
go run . samples/altes-10e-solo.abc     # opens the editor
```

`make` lists the other targets: the installers, the web site, the slides.

## History and licence

gscore was first written in C and GTK+ between 2001 and 2005. This is the
2026 rewrite, in Go; [what changed, and why](docs/architecture.md) is written
down.

MIT. See [LICENSE](LICENSE), which also names what in here is somebody else's
work: the music font is Bravura, under the SIL Open Font License.
