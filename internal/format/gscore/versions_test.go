/*
 * versions_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"archive/zip"
	"bytes"
	"hash/adler32"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/gitstore"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
)

// realPDF is the score engraved, as a save hands it over: with the music
// font inside it, which is the stream too big for one block.
func realPDF(t *testing.T, s *model.Score) []byte {
	t.Helper()
	opt, eopt := gpdf.Fit(s, gpdf.DefaultOptions(), engrave.DefaultOptions())
	var b bytes.Buffer
	if err := gpdf.Render(&b, engrave.Engrave(s, eopt), opt); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// threeSaves saves a score three times, changing its title each time, and
// returns the file as it stands after the last.
func threeSaves(t *testing.T, withPDF bool, password string) ([]byte, *model.Score) {
	t.Helper()
	s := aScore()
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	var file []byte
	for i, title := range []string{"First", "Second", "Third"} {
		s.Identity.Title = title
		var repo *gitstore.Repo
		if file == nil {
			repo = gitstore.New()
		} else {
			var err error
			if repo, err = ReadHistory(file, password); err != nil || repo == nil {
				t.Fatalf("the history of save %d could not be read back: %v", i, err)
			}
		}
		save := Save{
			Scores: []*model.Score{s}, History: repo, Password: password,
			Message: []string{"Saved", "Autosaved", "Saved"}[i],
			When:    at.Add(time.Duration(i) * time.Minute),
		}
		if withPDF {
			save.PDF = realPDF(t, s)
		}
		var b bytes.Buffer
		if err := save.Write(&b); err != nil {
			t.Fatal(err)
		}
		file = b.Bytes()
	}
	return file, s
}

// The file is still the container it always was: gscore reads the music
// out of it with the reader it has always had.
func TestAFileThatKeepsItsVersionsIsStillAContainer(t *testing.T) {
	for _, withPDF := range []bool{true, false} {
		file, _ := threeSaves(t, withPDF, "")
		got, _, err := Read(bytes.NewReader(file))
		if err != nil {
			t.Fatalf("pdf=%v: %v", withPDF, err)
		}
		if got.Identity.Title != "Third" {
			t.Errorf("pdf=%v: the score read back is %q, want the last one saved", withPDF, got.Identity.Title)
		}
		// And as a ZIP it holds what a .gscore holds, each entry whole.
		zr, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
			if _, err := readAll(f); err != nil {
				t.Errorf("pdf=%v: %s: %v", withPDF, f.Name, err)
			}
		}
		if !names["score.json"] || !names["META-INF/format.json"] {
			t.Errorf("pdf=%v: the ZIP holds %v", withPDF, names)
		}
	}
}

// Every save is a version, and each can be read back as the score it was.
func TestEverySaveIsAVersion(t *testing.T) {
	file, _ := threeSaves(t, true, "")
	repo, err := ReadHistory(file, "")
	if err != nil || repo == nil {
		t.Fatalf("no history: %v", err)
	}
	log := repo.Log()
	if len(log) != 3 {
		t.Fatalf("%d versions, want 3", len(log))
	}
	for i, want := range []struct{ message, title string }{
		{"Saved", "Third"}, {"Autosaved", "Second"}, {"Saved", "First"},
	} {
		if log[i].Message != want.message {
			t.Errorf("version %d is called %q, want %q", i, log[i].Message, want.message)
		}
		scores, _, err := ReadVersion(repo, log[i].ID)
		if err != nil || len(scores) != 1 {
			t.Fatalf("version %d: %v", i, err)
		}
		if scores[0].Identity.Title != want.title {
			t.Errorf("version %d is the score %q, want %q", i, scores[0].Identity.Title, want.title)
		}
	}
}

// Saving what is already saved adds nothing, unless it is asked for.
func TestSavingNothingNewIsNoNewVersion(t *testing.T) {
	file, s := threeSaves(t, false, "")
	again := func(always bool) int {
		repo, err := ReadHistory(file, "")
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := (Save{Scores: []*model.Score{s}, History: repo, Message: "Here", When: time.Now(), Always: always}).Write(&b); err != nil {
			t.Fatal(err)
		}
		back, _ := ReadHistory(b.Bytes(), "")
		return len(back.Log())
	}
	if n := again(false); n != 3 {
		t.Errorf("saving with nothing changed left %d versions, want 3", n)
	}
	if n := again(true); n != 4 {
		t.Errorf("a version asked for by name left %d versions, want 4", n)
	}
}

// A file saved without versions is the file it was before there were any,
// and reads as having none.
func TestAFileWithoutVersionsHasNone(t *testing.T) {
	var b bytes.Buffer
	if err := (Save{Scores: []*model.Score{aScore()}, PDF: pretendPDF}).Write(&b); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-")) {
		t.Error("without versions the PDF is not in front, where it has always been")
	}
	repo, err := ReadHistory(b.Bytes(), "")
	if err != nil || repo != nil {
		t.Errorf("a file with no versions gave %v, %v", repo, err)
	}
}

// A locked file keeps its versions inside the lock.
func TestALockedFileKeepsItsVersionsLocked(t *testing.T) {
	file, _ := threeSaves(t, false, "sesame")
	if gitstore.IsBundle(file) || bytes.Contains(file, []byte("Second")) {
		t.Error("the versions of a locked file can be read without its password")
	}
	if _, err := ReadHistory(file, ""); err != ErrPasswordNeeded {
		t.Errorf("reading the versions without the password gave %v", err)
	}
	repo, err := ReadHistory(file, "sesame")
	if err != nil || repo == nil || len(repo.Log()) != 3 {
		t.Fatalf("with the password: %v, %v", repo, err)
	}
	got, _, err := ReadWithPassword(bytes.NewReader(file), "sesame")
	if err != nil || got.Identity.Title != "Third" {
		t.Errorf("the locked score read back as %v, %v", got, err)
	}
}

// The objects that carry the PDF and the ZIP's records belong to one
// writing of the file. Saved a hundred times, a file holds the history and
// one set of them, not a hundred.
func TestTheCarriersAreNotKept(t *testing.T) {
	file, s := threeSaves(t, true, "")
	size := len(file)
	for i := 0; i < 5; i++ {
		repo, err := ReadHistory(file, "")
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := (Save{Scores: []*model.Score{s}, History: repo, PDF: realPDF(t, s), When: time.Now()}).Write(&b); err != nil {
			t.Fatal(err)
		}
		file = b.Bytes()
	}
	if len(file) != size {
		t.Errorf("saving five more times with nothing changed took the file from %d bytes to %d", size, len(file))
	}
}

// The padding makes the checksum whatever it is asked to be, and has no
// line ending in it.
func TestThePaddingMakesAnyChecksum(t *testing.T) {
	data := bytes.Repeat([]byte("the music font, or anything else\x00\xff"), 9000)
	for _, want := range []uint32{0x00010000, 0x00000001, 0xfff0fff0, 0x12345678, adler32.Checksum(data), 0x7fff8000} {
		pad, err := forge([]byte("%"), padLen, []byte("\nhead"), data, want)
		if err != nil {
			t.Fatalf("%08x: %v", want, err)
		}
		whole := append(append([]byte("%"), pad...), "\nhead"...)
		if got := adler32.Checksum(append(whole, data...)); got != want {
			t.Errorf("the checksum came out %08x, want %08x", got, want)
		}
		if bytes.ContainsAny(pad, "\r\n") {
			t.Errorf("%08x: the padding has a line ending in it", want)
		}
	}
}

// What it is all for. Git clones the file and shows the versions and what
// changed between them; a PDF reader opens the same file and finds the
// page, drawn in the music font.
func TestGitAndAPDFReaderOpenTheSameFile(t *testing.T) {
	file, _ := threeSaves(t, true, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "score.gscore")
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
	if at := bytes.Index(file, []byte("%PDF-")); at < 0 || at > 1024 {
		t.Errorf("the PDF begins at byte %d, and a reader looks in the first 1024", at)
	}
	if end := bytes.LastIndex(file, []byte("%%EOF")); len(file)-end > 1024 {
		t.Errorf("the PDF ends %d bytes before the file does, and a reader looks in the last 1024", len(file)-end)
	}

	if git, err := exec.LookPath("git"); err != nil {
		t.Log("git is not installed: the file was not cloned")
	} else {
		run := func(args ...string) string {
			t.Helper()
			cmd := exec.Command(git, args...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
			}
			return string(out)
		}
		clone := filepath.Join(dir, "clone")
		run("clone", "-q", path, clone)
		if got := strings.TrimSpace(run("-C", clone, "branch", "--show-current")); got != "main" {
			t.Errorf("the clone is on %q, want main", got)
		}
		if got := strings.TrimSpace(run("-C", clone, "log", "--format=%s")); got != "Saved\nAutosaved\nSaved" {
			t.Errorf("git log shows %q", got)
		}
		if diff := run("-C", clone, "diff", "HEAD~1", "HEAD", "--", "score.json"); !strings.Contains(diff, "Third") || !strings.Contains(diff, "Second") {
			t.Errorf("git diff of the last save does not show the title changing:\n%s", diff)
		}
		// Nothing wrong with any object; the carriers are reported as
		// reached by nothing, which is what they are.
		for _, line := range strings.Split(strings.TrimSpace(run("-C", clone, "fsck", "--strict")), "\n") {
			if line != "" && !strings.HasPrefix(line, "dangling blob") {
				t.Errorf("git fsck: %s", line)
			}
		}
	}

	if pdffonts, err := exec.LookPath("pdffonts"); err != nil {
		t.Log("poppler is not installed: the file was not opened as a PDF")
	} else {
		asPDF := filepath.Join(dir, "score.pdf")
		if err := os.WriteFile(asPDF, file, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(pdffonts, asPDF).CombinedOutput()
		if err != nil {
			t.Fatalf("pdffonts: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Bravura") {
			t.Errorf("the PDF reader did not find the music font:\n%s", out)
		}
		if strings.Contains(string(out), "Error") {
			t.Errorf("the PDF reader complained:\n%s", out)
		}
	}
}
