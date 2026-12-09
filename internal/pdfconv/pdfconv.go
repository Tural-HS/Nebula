// Package pdfconv turns rendered .docx documents into PDF through a Gotenberg
// sidecar (ADR-0095).
//
// The converter is an internal service the operator configures
// (NEBULA_PDF_CONVERTER_URL), on a network with no route to the outside
// world. It is not reached through safehttp: its address is private by
// design and never comes from a user. Requests carry only the document;
// redirects are refused and the answer is bounded.
package pdfconv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// MaxPDFBytes bounds a converted document. A one-page power of attorney with a
// seal is a few hundred kilobytes.
const MaxPDFBytes = 20 << 20

// ErrUnavailable is a converter that did not answer or failed: the caller
// reports "PDF is unavailable right now", never the converter's text.
var ErrUnavailable = errors.New("pdf converter unavailable")

// Client converts documents. A nil *Client means PDF is off.
type Client struct {
	endpoint string
	http     *http.Client
	cache    *cache
}

// New returns a client for the Gotenberg base URL (http://gotenberg:3000).
func New(base string, timeout time.Duration) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("pdfconv: invalid converter URL")
	}
	return &Client{
		endpoint: strings.TrimRight(u.String(), "/") + "/forms/libreoffice/convert",
		http: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		cache: newCache(32),
	}, nil
}

// Convert returns the PDF of a .docx. Identical documents (same bytes) are
// served from a small in-memory cache, so reopening an unchanged document
// does not convert it again.
func (c *Client) Convert(ctx context.Context, docx []byte) ([]byte, error) {
	sum := sha256.Sum256(docx)
	if pdf, ok := c.cache.get(sum); ok {
		return pdf, nil
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("files", "document.docx")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(docx); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	pdf, err := io.ReadAll(io.LimitReader(resp.Body, MaxPDFBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(pdf) > MaxPDFBytes {
		return nil, fmt.Errorf("%w: answer too large", ErrUnavailable)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: answer is not a PDF", ErrUnavailable)
	}
	c.cache.put(sum, pdf)
	return pdf, nil
}

// cache is a tiny LRU of converted documents by the hash of their .docx.
type cache struct {
	mu    sync.Mutex
	max   int
	order [][32]byte // oldest first
	byKey map[[32]byte][]byte
}

func newCache(n int) *cache { return &cache{max: n, byKey: map[[32]byte][]byte{}} }

func (c *cache) get(k [32]byte) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.byKey[k]
	if ok {
		c.touch(k)
	}
	return v, ok
}

func (c *cache) put(k [32]byte, v []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.byKey[k]; ok {
		c.touch(k)
		return
	}
	c.byKey[k] = v
	c.order = append(c.order, k)
	for len(c.order) > c.max {
		delete(c.byKey, c.order[0])
		c.order = c.order[1:]
	}
}

func (c *cache) touch(k [32]byte) {
	for i, o := range c.order {
		if o == k {
			c.order = append(append(c.order[:i:i], c.order[i+1:]...), k)
			return
		}
	}
}
