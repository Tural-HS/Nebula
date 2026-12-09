package pdfconv

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewRejectsBadURLs(t *testing.T) {
	for _, u := range []string{"", "gotenberg:3000", "ftp://x", "http://", "http://u:p@x", "http://x?a=1", "http://x#f"} {
		if _, err := New(u, time.Second); err == nil {
			t.Errorf("New(%q): want error", u)
		}
	}
	c, err := New("http://gotenberg:3000/", time.Second)
	if err != nil || c.endpoint != "http://gotenberg:3000/forms/libreoffice/convert" {
		t.Fatalf("endpoint = %v, %v", c, err)
	}
}

func TestConvert(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/forms/libreoffice/convert" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		f, h, err := r.FormFile("files")
		if err != nil || h.Filename != "document.docx" {
			http.Error(w, "no file", http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(f)
		switch string(body) {
		case "fail":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "html":
			_, _ = w.Write([]byte("<html>"))
		case "redirect":
			http.Redirect(w, r, "http://example.com/", http.StatusFound)
		default:
			_, _ = w.Write([]byte("%PDF-1.7 " + string(body)))
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	pdf, err := c.Convert(ctx, []byte("doc-a"))
	if err != nil || string(pdf) != "%PDF-1.7 doc-a" {
		t.Fatalf("Convert = %q, %v", pdf, err)
	}
	if _, err := c.Convert(ctx, []byte("doc-a")); err != nil || calls.Load() != 1 {
		t.Fatalf("second Convert of the same document should hit the cache: calls=%d err=%v", calls.Load(), err)
	}
	for _, in := range []string{"fail", "html", "redirect"} {
		if _, err := c.Convert(ctx, []byte(in)); !errors.Is(err, ErrUnavailable) {
			t.Errorf("Convert(%q) = %v, want ErrUnavailable", in, err)
		}
	}
	if _, err := c.Convert(ctx, []byte("html")); err == nil || strings.Contains(err.Error(), "<html>") {
		t.Errorf("converter body must not leak into errors: %v", err)
	}
}

func TestCacheEvictsOldest(t *testing.T) {
	c := newCache(2)
	k := func(b byte) [32]byte { return [32]byte{b} }
	c.put(k(1), []byte("1"))
	c.put(k(2), []byte("2"))
	c.get(k(1)) // 1 is now newest
	c.put(k(3), []byte("3"))
	if _, ok := c.get(k(2)); ok {
		t.Error("2 should be evicted")
	}
	if _, ok := c.get(k(1)); !ok {
		t.Error("1 should stay")
	}
}
