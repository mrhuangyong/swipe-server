package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidPath(t *testing.T) {
	for _, p := range []string{"../secret", "a/../b", "/etc/passwd", "a//b", "a\\b", ".env", "a/.secret"} {
		if validPath(p, false) {
			t.Errorf("accepted %q", p)
		}
	}
	for _, p := range []string{"", "a/b", "第2集.mp4", "a b.pdf"} {
		if !validPath(p, false) {
			t.Errorf("rejected %q", p)
		}
	}
}
func TestFilesAndRange(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "1.mp4"), []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(d, ".hidden"), []byte("secret"), 0600)
	_ = os.Symlink(".hidden", filepath.Join(d, "link.txt"))
	_ = os.WriteFile(filepath.Join(d, "static.html"), []byte("<h1>hello</h1>"), 0600)
	root, e := os.OpenRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	h := fileHandler(root, false, false)
	for _, p := range []string{"/file/.hidden", "/file/link.txt", "/file/../secret"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 403 {
			t.Errorf("%s got %d", p, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/file/1.mp4", nil)
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "234" {
		t.Fatalf("range %d %q", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/file/static.html", nil))
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("HTML sandbox missing")
	}
	l := listHandler(root, false, false, "test", "")
	w = httptest.NewRecorder()
	l.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/list", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), ".hidden") || strings.Contains(w.Body.String(), "link.txt") {
		t.Fatal(w.Body.String())
	}
}

func TestPortLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	a, e := tryPortLock(p)
	if e != nil {
		t.Fatal(e)
	}
	if b, e := tryPortLock(p); e == nil {
		b.Close()
		a.Close()
		t.Fatal("same port lock succeeded twice")
	}
	a.Close()
	b, e := tryPortLock(p)
	if e != nil {
		t.Fatal(e)
	}
	b.Close()
}

func TestTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.log")
	if e := os.WriteFile(p, []byte("first\nsecond\nthird\n"), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	var b strings.Builder
	if e := tail(f, 2, &b); e != nil {
		t.Fatal(e)
	}
	if b.String() != "second\nthird\n" {
		t.Fatal(b.String())
	}
}
