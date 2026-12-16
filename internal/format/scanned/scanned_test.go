/*
 * scanned_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The page reader is a program run over copies of the pictures, and what
 * it writes is read as MusicXML. A stand-in reader, a shell script, plays
 * the program.
 */

package scanned

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

// A page of one bar: a whole note C.
const onePage = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <part-list><score-part id="P1"><part-name>Piano</part-name></score-part></part-list>
  <part id="P1">
    <measure number="1">
      <attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time>
        <clef><sign>G</sign><line>2</line></clef></attributes>
      <note><pitch><step>C</step><octave>5</octave></pitch><duration>4</duration><type>whole</type></note>
    </measure>
  </part>
</score-partwise>
`

// pngBytes is the smallest thing that is a PNG to anybody looking at its
// first bytes, and jpegBytes a JPEG.
var (
	pngBytes  = []byte("\x89PNG\r\n\x1a\n" + "not really a picture")
	jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 'J', 'F', 'I', 'F'}
)

// fakeReader is a stand-in for homr: a script that writes the page above
// beside the first picture it is given, and notes what it was asked.
func fakeReader(t *testing.T) (Engine, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in reader is a shell script")
	}
	dir := t.TempDir()
	xml := filepath.Join(dir, "page.musicxml")
	asked := filepath.Join(dir, "asked.txt")
	if err := os.WriteFile(xml, []byte(onePage), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "homr")
	body := "#!/bin/sh\n" +
		"echo \"$PWD $*\" > '" + asked + "'\n" +
		"for a in \"$@\"; do case \"$a\" in -*) ;; *) first=\"$a\"; break;; esac; done\n" +
		"cp '" + xml + "' \"${first%.*}.musicxml\"\n" +
		"echo 'Finished' >&2\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return Engine{Command: []string{script}, Source: "the test"}, asked
}

func pitchesOf(s *model.Score) string {
	var out []string
	for _, m := range s.Parts[0].Measures {
		for _, el := range m.Voices[0].Elements {
			if n, ok := el.(*model.Note); ok {
				out = append(out, n.Pitch.String())
			}
		}
	}
	return strings.Join(out, " ")
}

func TestPagesAreCopiedNamedInOrderAndReadAsOne(t *testing.T) {
	eng, asked := fakeReader(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "iputaspellonyousheetmusic1.jpg")
	b := filepath.Join(dir, "second.png")
	os.WriteFile(a, jpegBytes, 0o600)
	os.WriteFile(b, pngBytes, 0o600)

	s, err := ImportFiles(context.Background(), eng, []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if got := pitchesOf(s); got != "C5" {
		t.Errorf("the page read as %q", got)
	}
	said, _ := os.ReadFile(asked)
	// Run in a folder of its own, on the pages in order, without the title
	// detection, and named by what they are rather than what they were
	// called.
	if !strings.Contains(string(said), "--no-title page-01.jpg page-02.png") {
		t.Errorf("the reader was asked %q", said)
	}
	if strings.Contains(string(said), dir) {
		t.Errorf("the reader was run on the originals: %q", said)
	}
}

func TestOnePageComesThroughTheRegistry(t *testing.T) {
	eng, asked := fakeReader(t)
	was := Find
	Find = func() (Engine, error) { return eng, nil }
	defer func() { Find = was }()

	imp, err := format.ImporterFor("photo.JPG")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Name() != "Scanned page" {
		t.Fatalf("a .JPG goes to %q", imp.Name())
	}
	// The bytes say PNG whatever the name said.
	s, err := imp.Import(strings.NewReader(string(pngBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if got := pitchesOf(s); got != "C5" {
		t.Errorf("the page read as %q", got)
	}
	if said, _ := os.ReadFile(asked); !strings.Contains(string(said), "page-01.png") {
		t.Errorf("the picture was given to the reader as %q", said)
	}
}

func TestWithoutAReaderNothingIsRead(t *testing.T) {
	was := Find
	Find = func() (Engine, error) { return Engine{}, ErrNoEngine }
	defer func() { Find = was }()
	_, err := Import(strings.NewReader(string(pngBytes)))
	if err != ErrNoEngine {
		t.Errorf("with no reader: %v", err)
	}
	_, err = Import(strings.NewReader("<html>a page of the other kind</html>"))
	if err == nil || !strings.Contains(err.Error(), "neither a PNG") {
		t.Errorf("a web page was answered %v", err)
	}
}

func TestAReaderThatFailsSaysWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "homr")
	os.WriteFile(script, []byte("#!/bin/sh\necho 'lots of progress'\necho 'CUDA device not found' >&2\nexit 3\n"), 0o700)
	page := filepath.Join(dir, "p.png")
	os.WriteFile(page, pngBytes, 0o600)
	_, err := ImportFiles(context.Background(), Engine{Command: []string{script}}, []string{page})
	if err == nil || !strings.Contains(err.Error(), "CUDA device not found") {
		t.Errorf("the failure was reported as %v", err)
	}

	// And one that says nothing and writes nothing.
	os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o700)
	_, err = ImportFiles(context.Background(), Engine{Command: []string{script}}, []string{page})
	if err == nil || !strings.Contains(err.Error(), "wrote no music") {
		t.Errorf("silence was reported as %v", err)
	}
}

func TestKind(t *testing.T) {
	if Kind(pngBytes) != ".png" || Kind(jpegBytes) != ".jpg" || Kind([]byte("%PDF-1.4")) != ".pdf" || Kind([]byte("<svg/>")) != "" {
		t.Error("the kinds are not told apart by their first bytes")
	}
}

// The reader's own account of its work is read into a position, line by
// line, as homr writes it.
func TestTheReadersProgressIsFollowed(t *testing.T) {
	var seen []Progress
	w := &progressWriter{report: func(p Progress) { seen = append(seen, p) }}
	lines := []string{
		"Merging 2 files: ['page-01.jpg', 'page-02.jpg']",
		"=========================================",
		"Processing page-01.jpg",
		"Starting Inference.",
		"Found 936 staff line fragments",
		"Found 4 staffs",
		"Dewarping staff 0",
		"Running TrOmr inference on staff image 0",
		"Running TrOmr inference on staff image 1",
		"Running TrOmr inference on staff image 2",
		"Running TrOmr inference on staff image 3",
		"Finished parsing 2 staves",
		"Finished page-01.jpg",
		"Processing page-02.jpg",
		"Found 2 staffs",
		"Running TrOmr inference on staff image 0",
	}
	// In pieces, as a pipe delivers them: a line may arrive in two writes.
	text := strings.Join(lines, "\n") + "\n"
	w.Write([]byte(text[:40]))
	w.Write([]byte(text[40:]))
	if len(seen) == 0 {
		t.Fatal("nothing was reported")
	}
	last := seen[len(seen)-1]
	if last.Page != 2 || last.Pages != 2 || last.Staff != 1 || last.Staves != 2 {
		t.Errorf("the position at the end is %+v", last)
	}
	// Half a page through the second of two: a little over three quarters.
	if last.Percent < 70 || last.Percent > 80 {
		t.Errorf("the percentage at the end is %d", last.Percent)
	}
	if last.String() != "page 2 of 2, staff 1 of 2" {
		t.Errorf("said as %q", last.String())
	}
	// The percentage only ever climbs, and never says done.
	for i := 1; i < len(seen); i++ {
		if seen[i].Percent < seen[i-1].Percent {
			t.Errorf("the percentage fell from %d to %d at %+v", seen[i-1].Percent, seen[i].Percent, seen[i])
		}
		if seen[i].Percent >= 100 {
			t.Errorf("the percentage reached %d before the end", seen[i].Percent)
		}
	}
	// Reported from the reader itself, when it is given somewhere to say so.
	eng, _ := fakeReader(t)
	page := filepath.Join(t.TempDir(), "p.png")
	os.WriteFile(page, pngBytes, 0o600)
	var told int
	if _, err := ImportFilesWith(context.Background(), eng, []string{page}, func(Progress) { told++ }); err != nil {
		t.Fatal(err)
	}
	_ = told // the stand-in says only "Finished", which is no position
}

// A staff the reader passed over comes back with the music that was read,
// as a partial reading and not as a failure.
func TestAStaffLeftOutIsSaidAndTheRestKept(t *testing.T) {
	eng, _ := fakeReader(t)
	body, err := os.ReadFile(eng.Command[0])
	if err != nil {
		t.Fatal(err)
	}
	said := "echo 'Could not read staff 13 and left it out: inv_scale_x > 0' >&2\n"
	if err := os.WriteFile(eng.Command[0], append(body, said...), 0o700); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(t.TempDir(), "p.png")
	os.WriteFile(page, pngBytes, 0o600)

	s, err := ImportFiles(context.Background(), eng, []string{page})
	if s == nil || pitchesOf(s) == "" {
		t.Fatalf("the music that was read was not kept: %v", err)
	}
	var partial format.Partial
	if !errors.As(err, &partial) {
		t.Fatalf("a staff left out was reported as %v", err)
	}
	got := partial.Details()
	if len(got) != 1 || !strings.Contains(got[0], "staff 14") || !strings.Contains(got[0], "inv_scale_x") {
		t.Errorf("what was left out: %q", got)
	}
}

// A page the reader finds no staves on is left out and said, and the pages
// that were read come back. Ten parts chosen together were refused whole
// for one page of cymbals written on a single line.
func TestAPageLeftOutIsSaidAndTheRestKept(t *testing.T) {
	eng, _ := fakeReader(t)
	body, err := os.ReadFile(eng.Command[0])
	if err != nil {
		t.Fatal(err)
	}
	said := "echo 'Could not read page page-02_1.png and left it out: No staffs found' >&2\n" +
		"echo 'Could not read page page-03.jpg and left it out: No staffs found' >&2\n" +
		"echo 'Could not read staff 4 and left it out: inv_scale_x > 0' >&2\n"
	if err := os.WriteFile(eng.Command[0], append(body, said...), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var paths []string
	for i, data := range [][]byte{pngBytes, []byte("%PDF-1.4 not really"), jpegBytes} {
		p := filepath.Join(dir, fmt.Sprintf("%02d", i+1))
		os.WriteFile(p, data, 0o600)
		paths = append(paths, p)
	}
	names := []string{"flute.png", "percussion.pdf", "photo.jpg"}

	s, err := ImportNamedWith(context.Background(), eng, paths, names, nil)
	if s == nil || pitchesOf(s) == "" {
		t.Fatalf("the music that was read was not kept: %v", err)
	}
	var partial format.Partial
	if !errors.As(err, &partial) {
		t.Fatalf("a page left out was reported as %v", err)
	}
	if got := partial.Error(); got != "the page reader left out 2 pages and one staff it could not read" {
		t.Errorf("said in short: %q", got)
	}
	got := partial.Details()
	want := []string{
		"page 2 of percussion.pdf was left out: No staffs found",
		"photo.jpg was left out: No staffs found",
		"staff 5, counting down the pages, was left out: inv_scale_x > 0",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("what was left out:\n%s\nwanted:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A part printed twice on its sheet is read once, and that is said: it is
// ink that was passed over, and whoever chose the page should know.
func TestAPageReadOnceOfItsTwoCopiesIsSaid(t *testing.T) {
	eng, _ := fakeReader(t)
	body, err := os.ReadFile(eng.Command[0])
	if err != nil {
		t.Fatal(err)
	}
	said := "echo 'Read one of the two copies of the music on page page-01.png' >&2\n"
	if err := os.WriteFile(eng.Command[0], append(body, said...), 0o700); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(t.TempDir(), "flute.pdf")
	os.WriteFile(page, []byte("%PDF-1.4 not really"), 0o600)

	s, err := ImportFiles(context.Background(), eng, []string{page})
	if s == nil || pitchesOf(s) == "" {
		t.Fatalf("the music was not kept: %v", err)
	}
	var partial format.Partial
	if !errors.As(err, &partial) {
		t.Fatalf("a copy passed over was reported as %v", err)
	}
	if got := partial.Error(); got != "the page reader read one copy of a page that carries its music twice" {
		t.Errorf("said in short: %q", got)
	}
	if got := partial.Details(); len(got) != 1 ||
		got[0] != "page 1 of flute.pdf carries its music twice, and the first copy was read" {
		t.Errorf("said at length: %q", got)
	}
}

// What the reader calls a page, as whoever chose it would.
func TestAPageGoesByTheNameOfItsFile(t *testing.T) {
	names := []string{"a.pdf", "b.png", "C.PDF"}
	for file, want := range map[string]string{
		"page-01.png":    "page 1 of a.pdf",
		"page-01_3.png":  "page 4 of a.pdf",
		"page-02.png":    "b.png",
		"page-03_1.png":  "page 2 of C.PDF",
		"page-09.png":    "page-09.png", // not one of ours: as the reader said it
		"something else": "something else",
	} {
		if got := pageName(file, names); got != want {
			t.Errorf("%s is called %q, not %q", file, got, want)
		}
	}
}

// The lines the reader's starter writes are the lines read here: the two
// are in different languages and nothing else holds them together.
func TestTheStarterSaysWhatIsListenedFor(t *testing.T) {
	src, err := os.ReadFile("../../app/gscore_homr.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, words := range [][]string{
		{"Could not read staff", "and left it out:"},
		{"Could not read page", "and left it out:"},
		{"Read one of the two copies of the music on page"},
	} {
		for _, w := range words {
			if !strings.Contains(string(src), `"`+w+`"`) {
				t.Errorf("gscore_homr.py does not say %q", w)
			}
		}
	}
	for _, said := range []string{saidStaff, saidPage, saidCopy, saidWhy} {
		if !strings.Contains(string(src), strings.TrimSpace(said)) {
			t.Errorf("%q is listened for and never said", said)
		}
	}
	if !strings.Contains(string(src), "homr_main.run_homr = run_homr") {
		t.Error("a page that cannot be read still costs the whole score")
	}
}

// The music the reader wrote can have something wrong with it too, and
// that is said after what the reader passed over, not instead of it. Twelve
// parts opened with a remark about a clef and not a word about their pages.
func TestWhatWasLeftOutIsNotHiddenByWhatWasMisread(t *testing.T) {
	eng, _ := fakeReader(t)
	body, err := os.ReadFile(eng.Command[0])
	if err != nil {
		t.Fatal(err)
	}
	odd := strings.Replace(onePage, "<sign>G</sign><line>2</line>",
		"<sign>G</sign><line>2</line><clef-octave-change>3</clef-octave-change>", 1)
	said := "cat > \"${first%.*}.musicxml\" <<'XML'\n" + odd + "XML\n" +
		"echo 'Could not read page page-01_1.png and left it out: No staffs found' >&2\n"
	if err := os.WriteFile(eng.Command[0], append(body, said...), 0o700); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(t.TempDir(), "claves.pdf")
	os.WriteFile(page, []byte("%PDF-1.4 not really"), 0o600)

	s, err := ImportFiles(context.Background(), eng, []string{page})
	if s == nil {
		t.Fatalf("nothing was kept: %v", err)
	}
	var partial format.Partial
	if !errors.As(err, &partial) {
		t.Fatalf("reported as %v", err)
	}
	short := partial.Error()
	if !strings.HasPrefix(short, "the page reader left out one page it could not read; ") ||
		!strings.Contains(short, "G clef moved") {
		t.Errorf("said in short: %q", short)
	}
	got := partial.Details()
	if len(got) != 2 || got[0] != "page 2 of claves.pdf was left out: No staffs found" ||
		!strings.Contains(got[1], "G clef moved") {
		t.Errorf("said at length: %q", got)
	}
}

func TestACrashOnWindowsSaysWhatItWasAndWhere(t *testing.T) {
	if why := crashCode(0xC0000005); !strings.Contains(why, "Visual C++") {
		t.Errorf("an access violation is explained as %q", why)
	}
	if crashCode(1) != "" {
		t.Error("an ordinary failure is taken for a crash")
	}
	// What Python writes as it dies, faulthandler being on: the innermost
	// frame first. The frames are what name the library.
	said := strings.Join([]string{
		"Merging 1 files: ['page-01.pdf']",
		"Windows fatal exception: access violation",
		"",
		"Current thread 0x00001a2c (most recent call first):",
		`  File "C:\\homr\\python\\Lib\\site-packages\\pypdfium2\\_helpers\\page.py", line 412 in render`,
		`  File "C:\\homr\\python\\Lib\\site-packages\\homr\\pdf_utils.py", line 23 in render_pdf_to_image`,
		`  File "C:\\homr\\python\\Lib\\site-packages\\homr\\main.py", line 540 in main`,
		`  File "C:\\homr\\gscore_homr.py", line 196 in <module>`,
		`  File "<frozen runpy>", line 88 in _run_code`,
	}, "\n")
	got := crashSite(said)
	for _, want := range []string{"access violation", "pypdfium2", "pdf_utils.py"} {
		if !strings.Contains(got, want) {
			t.Errorf("the crash is reported as %q, without %q", got, want)
		}
	}
	if strings.Contains(got, "Merging") || strings.Contains(got, "runpy") {
		t.Errorf("the report carries more than the crash: %q", got)
	}
}
