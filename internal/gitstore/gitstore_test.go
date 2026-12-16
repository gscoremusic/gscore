/*
 * gitstore_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gitstore

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func threeVersions() *Repo {
	r := New()
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	format := []byte("{\"format\":\"gscore\"}\n")
	r.Add(map[string][]byte{
		"score.json":           []byte("{\n  \"bars\": 4\n}\n"),
		"META-INF/format.json": format,
	}, at, "Saved")
	r.Add(map[string][]byte{
		"score.json":           []byte("{\n  \"bars\": 8\n}\n"),
		"META-INF/format.json": format,
		"symbols/a.xpm":        []byte("xpm"),
	}, at.Add(time.Minute), "Autosaved")
	r.Add(map[string][]byte{
		"score.json":           []byte("{\n  \"bars\": 12\n}\n"),
		"META-INF/format.json": format,
		"symbols/a.xpm":        []byte("xpm"),
		"movements/02.json":    []byte("{}\n"),
	}, at.Add(2*time.Minute), "Saved")
	return r
}

// The versions come back newest first, each with what it held, and a file
// that did not change between two of them is one object and not two.
func TestAHistoryKeepsEveryVersion(t *testing.T) {
	r := threeVersions()
	log := r.Log()
	if len(log) != 3 {
		t.Fatalf("%d versions, want 3", len(log))
	}
	for i, want := range []string{"Saved", "Autosaved", "Saved"} {
		if log[i].Message != want {
			t.Errorf("version %d is %q, want %q", i, log[i].Message, want)
		}
	}
	if !log[0].When.After(log[2].When) {
		t.Error("the newest version is not first")
	}
	oldest, err := r.Files(log[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(oldest["score.json"]); !strings.Contains(got, "\"bars\": 4") {
		t.Errorf("the first version holds %q", got)
	}
	if len(oldest) != 2 {
		t.Errorf("the first version holds %d files, want 2", len(oldest))
	}
	newest, _ := r.Files(log[0].ID)
	if string(newest["movements/02.json"]) != "{}\n" || string(newest["symbols/a.xpm"]) != "xpm" {
		t.Errorf("the newest version came back as %v", newest)
	}

	blobs := 0
	for _, o := range r.Objects() {
		if o.Kind == Blob {
			blobs++
		}
	}
	// Three scores, the format once, the symbol once, the movement once.
	if blobs != 6 {
		t.Errorf("%d files are kept, want 6: one that did not change is kept once", blobs)
	}
}

// What is written is read back the same, object for object.
func TestABundleIsReadBackAsItWasWritten(t *testing.T) {
	r := threeVersions()
	var b bytes.Buffer
	if err := r.WriteBundle(&b); err != nil {
		t.Fatal(err)
	}
	back, err := ReadBundle(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if back.Head != r.Head {
		t.Errorf("the newest version came back as %s, want %s", back.Head, r.Head)
	}
	if got, want := len(back.Objects()), len(r.Objects()); got != want {
		t.Errorf("%d objects came back, want %d", got, want)
	}
	// And a version added to what was read sits on top of it.
	back.Add(map[string][]byte{"score.json": []byte("{}\n")}, time.Now(), "Saved")
	if len(back.Log()) != 4 {
		t.Errorf("%d versions after adding one to a history read back, want 4", len(back.Log()))
	}
}

// The point of the whole package: git itself reads it. Cloned, checked with
// fsck at its strictest, and compared file for file.
func TestGitClonesTheBundle(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	r := threeVersions()
	dir := t.TempDir()
	bundle := filepath.Join(dir, "score.bundle")
	var b bytes.Buffer
	if err := r.WriteBundle(&b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundle, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(dir, "clone")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, args...)
		// Nothing of the machine's own git settings: the test is of the
		// bundle, not of whoever is running it.
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	run("clone", "-q", bundle, clone)
	run("-C", clone, "fsck", "--strict")
	if got := strings.TrimSpace(run("-C", clone, "branch", "--show-current")); got != "main" {
		t.Errorf("the clone is on %q, want main", got)
	}
	if got := strings.Count(run("-C", clone, "log", "--format=%s"), "\n"); got != 3 {
		t.Errorf("git log shows %d versions, want 3", got)
	}
	if got := strings.TrimSpace(run("-C", clone, "rev-parse", "HEAD")); got != r.Head.String() {
		t.Errorf("git says the newest version is %s, gscore says %s", got, r.Head)
	}
	got, err := os.ReadFile(filepath.Join(clone, "META-INF", "format.json"))
	if err != nil || string(got) != "{\"format\":\"gscore\"}\n" {
		t.Errorf("the file in a folder came out as %q (%v)", got, err)
	}
	if diff := run("-C", clone, "diff", "HEAD~2", "HEAD~1", "--", "score.json"); !strings.Contains(diff, "+  \"bars\": 8") {
		t.Errorf("git diff between two versions shows:\n%s", diff)
	}
}

func TestTheLastVersionsOfAHistoryAreAHistoryOfTheirOwn(t *testing.T) {
	r := New()
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	for i, text := range []string{"one", "two", "three", "four"} {
		r.Add(map[string][]byte{"score.json": []byte(text)}, at.Add(time.Duration(i)*time.Minute), text)
	}
	short, err := r.Last(2)
	if err != nil {
		t.Fatal(err)
	}
	log := short.Log()
	if len(log) != 2 || log[0].Message != "four" || log[1].Message != "three" {
		t.Fatalf("the last two of four are %+v", log)
	}
	if !log[1].When.Equal(at.Add(2 * time.Minute)) {
		t.Errorf("the version kept is dated %v", log[1].When)
	}
	files, err := short.Files(log[1].ID)
	if err != nil || string(files["score.json"]) != "three" {
		t.Errorf("it holds %q: %v", files["score.json"], err)
	}
	// Nothing of what was dropped is carried: the oldest kept has no
	// version before it.
	for _, o := range short.Objects() {
		if o.Kind == Blob && (string(o.Data) == "one" || string(o.Data) == "two") {
			t.Errorf("a dropped version's %q is still in the history", o.Data)
		}
	}
	// And the one it was taken from is as it was.
	if len(r.Log()) != 4 {
		t.Errorf("taking the last two left %d in the history they came from", len(r.Log()))
	}
	if all, _ := r.Last(10); len(all.Log()) != 4 {
		t.Error("asking for more than there are did not give them all")
	}
}
