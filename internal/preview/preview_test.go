/*
 * preview_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package preview

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const previewTune = `X:1
T:Preview tune
M:4/4
L:1/8
K:G
GABc d2 B2 | c2 A2 G4 |]
`

// A folder of two tunes, one of them in a folder inside it, a file that is
// not music, a hidden one, and a secret beside the folder that must stay
// out of reach.
func previewFixture(t *testing.T) (*previewer, *httptest.Server) {
	t.Helper()
	outside := t.TempDir()
	dir := filepath.Join(outside, "scores")
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tune.abc", previewTune)
	write("set/second.abc", strings.Replace(previewTune, "Preview tune", "Second tune", 1))
	write("broken.musicxml", "not music")
	write(".hidden.abc", previewTune)
	if err := os.WriteFile(filepath.Join(outside, "secret.abc"), []byte(previewTune), 0o644); err != nil {
		t.Fatal(err)
	}
	pv, err := newPreviewer(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(pv.handler())
	t.Cleanup(srv.Close)
	return pv, srv
}

func get(t *testing.T, srv *httptest.Server, path string) (int, string) {
	t.Helper()
	r, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func TestPreviewListsAFolderAndTheFoldersInIt(t *testing.T) {
	_, srv := previewFixture(t)

	code, body := get(t, srv, "/")
	if code != http.StatusOK {
		t.Fatalf("the gallery: %d", code)
	}
	for _, want := range []string{`data-path="tune.abc"`, `data-path="broken.musicxml"`,
		`href="/?dir=set"`, "1 score"} {
		if !strings.Contains(body, want) {
			t.Errorf("the gallery does not have %s", want)
		}
	}
	if strings.Contains(body, ".hidden.abc") {
		t.Error("a hidden file is listed")
	}

	code, body = get(t, srv, "/?dir=set")
	if code != http.StatusOK || !strings.Contains(body, `data-path="set/second.abc"`) {
		t.Fatalf("the folder inside: %d, second.abc listed %v", code,
			strings.Contains(body, "second.abc"))
	}
	// And the way back up.
	if !strings.Contains(body, `<a href="/?dir=">scores</a>`) {
		t.Error("no link back to the folder the preview started on")
	}
}

func TestPreviewDrawsFirstPagesAndPlaysScores(t *testing.T) {
	_, srv := previewFixture(t)

	code, body := get(t, srv, "/thumb?path="+url.QueryEscape("set/second.abc"))
	if code != http.StatusOK || !strings.HasPrefix(body, `<div class="sheet"`) ||
		!strings.Contains(body, "<svg") {
		t.Fatalf("the first page: %d %.80q", code, body)
	}
	code, body = get(t, srv, "/view?path=tune.abc")
	if code != http.StatusOK || !strings.Contains(body, `id="play"`) {
		t.Fatalf("the score page: %d, with a player %v", code, strings.Contains(body, `id="play"`))
	}
	// A file that is not music is a card saying why, not a failure.
	code, body = get(t, srv, "/thumb?path=broken.musicxml")
	if code != http.StatusUnprocessableEntity || body == "" {
		t.Errorf("a broken file: %d %q", code, body)
	}
}

func TestPreviewStaysInsideItsFolder(t *testing.T) {
	_, srv := previewFixture(t)
	for _, p := range []string{
		"/thumb?path=../secret.abc",
		"/view?path=" + url.QueryEscape("../secret.abc"),
		"/thumb?path=/etc/passwd",
		"/view?path=set/../../secret.abc",
	} {
		if code, body := get(t, srv, p); code == http.StatusOK {
			t.Errorf("%s was served: %.60q", p, body)
		}
	}
	// A folder above is the folder itself.
	if _, body := get(t, srv, "/?dir=../.."); strings.Contains(body, "secret.abc") {
		t.Error("the folder above was listed")
	}
}

func TestPreviewOpensAScoreInTheEditor(t *testing.T) {
	pv, srv := previewFixture(t)
	var opened []string
	pv.edit = func(file string) error {
		opened = append(opened, file)
		return nil
	}
	post := func(p, origin string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+p, nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}

	if code := post("/open?path=set/second.abc", srv.URL); code != http.StatusNoContent {
		t.Fatalf("opening a score: %d", code)
	}
	want := filepath.Join(pv.path, "set", "second.abc")
	if len(opened) != 1 || opened[0] != want {
		t.Fatalf("opened %q, want %q", opened, want)
	}

	// Nothing outside the folder, no folders, nothing that is not a
	// score, nothing asked for by another site, and nothing by a GET.
	for _, p := range []string{"../secret.abc", "set", ".hidden.abc", "nothing.abc"} {
		if code := post("/open?path="+url.QueryEscape(p), ""); code == http.StatusNoContent {
			t.Errorf("%s was opened", p)
		}
	}
	if code := post("/open?path=tune.abc", "http://elsewhere.example"); code != http.StatusForbidden {
		t.Errorf("another site's page opened a score: %d", code)
	}
	if code, _ := get(t, srv, "/open?path=tune.abc"); code != http.StatusMethodNotAllowed {
		t.Errorf("a GET opened a score: %d", code)
	}
	if len(opened) != 1 {
		t.Errorf("opened %q", opened)
	}
}
