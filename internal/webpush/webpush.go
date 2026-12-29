// Package webpush sends Web Push messages: payload encryption (RFC 8291,
// aes128gcm) and application server identification (VAPID, RFC 8292), with
// the standard library's cryptography only.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MaxPayload keeps the encrypted body under the 4096 bytes every push
	// service must accept (RFC 8030): 86 header, 1 delimiter, 16 tag.
	MaxPayload = 4096 - 103

	saltLen    = 16
	recordSize = 4096

	// Tokens are reused for tokenReuse (Apple: refresh at most hourly) and
	// never live longer than the 24 hours RFC 8292 allows.
	tokenLife  = 12 * time.Hour
	tokenReuse = 6 * time.Hour
)

var b64 = base64.RawURLEncoding

// ErrGone means the push service no longer knows the subscription: delete it.
var ErrGone = errors.New("push subscription is gone")

// StatusError is any other refusal by the push service.
type StatusError struct {
	Status int
	Reason string // the start of the answer, e.g. Apple's {"reason":"BadJwtToken"}
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("push service answered %d: %s", e.Status, e.Reason)
}

// Temporary reports whether trying again later can help.
func (e *StatusError) Temporary() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= 500
}

// Subscription is where and how to reach one browser.
type Subscription struct {
	Endpoint string
	P256dh   []byte // the browser's public key, uncompressed point
	Auth     []byte // the browser's 16-byte secret
}

// pushHosts are the push services of the browsers people use: Chrome and
// Samsung Internet (FCM), Safari, Firefox, Edge. The endpoint comes from the
// client, so an open list would let anyone make the server call any address.
var pushHosts = []string{"fcm.googleapis.com", ".push.apple.com", ".push.services.mozilla.com", ".notify.windows.com"}

// KnownHost reports whether an endpoint is an https URL of a known push service.
func KnownHost(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushHosts {
		if host == h || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// ValidKeys checks the key material a browser sent.
func ValidKeys(p256dh, auth []byte) bool {
	_, err := ecdh.P256().NewPublicKey(p256dh)
	return err == nil && len(p256dh) == 65 && len(auth) == 16
}

// Encrypt seals a payload for one subscription as a single aes128gcm record.
func Encrypt(sub Subscription, payload []byte) ([]byte, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(sub, payload, key, salt)
}

func encrypt(sub Subscription, payload []byte, key *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(payload) > MaxPayload {
		return nil, fmt.Errorf("push payload is %d bytes, at most %d fit", len(payload), MaxPayload)
	}
	browser, err := ecdh.P256().NewPublicKey(sub.P256dh)
	if err != nil {
		return nil, err
	}
	shared, err := key.ECDH(browser)
	if err != nil {
		return nil, err
	}
	pub := key.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, sub.Auth, "WebPush: info\x00"+string(sub.P256dh)+string(pub), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, saltLen+4+1+len(pub)+len(payload)+1+aead.Overhead())
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(pub)))
	out = append(out, pub...)
	// 0x02 marks the last (only) record.
	return aead.Seal(out, nonce, append(bytes.Clone(payload), 2), nil), nil
}

// NewKey generates a VAPID key pair: the public key as browsers want it
// (uncompressed point) and the private scalar.
func NewKey() (public, private []byte, err error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	if public, err = k.PublicKey.Bytes(); err != nil {
		return nil, nil, err
	}
	private, err = k.Bytes()
	return public, private, err
}

// EncodeKey is the base64url form used by the browser API and the headers.
func EncodeKey(b []byte) string { return b64.EncodeToString(b) }

// Sender posts messages, signed with one VAPID key.
type Sender struct {
	http    *http.Client
	key     *ecdsa.PrivateKey
	public  string
	subject string // https URL or mailto: the contact RFC 8292 asks for
	now     func() time.Time

	mu     sync.Mutex
	tokens map[string]token // by push service origin
}

type token struct {
	value  string
	issued time.Time
}

// NewSender returns a Sender for a private key made by NewKey.
func NewSender(client *http.Client, private []byte, subject string) (*Sender, error) {
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), private)
	if err != nil {
		return nil, err
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &Sender{http: client, key: k, public: EncodeKey(pub), subject: subject, now: time.Now, tokens: map[string]token{}}, nil
}

// authorization returns the VAPID header for a push service origin.
func (s *Sender) authorization(origin string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	t, ok := s.tokens[origin]
	if !ok || now.Sub(t.issued) >= tokenReuse {
		claims, err := json.Marshal(map[string]any{"aud": origin, "exp": now.Add(tokenLife).Unix(), "sub": s.subject})
		if err != nil {
			return "", err
		}
		signed := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
		sum := sha256.Sum256([]byte(signed))
		r, sv, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
		if err != nil {
			return "", err
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		sv.FillBytes(sig[32:])
		t = token{value: signed + "." + b64.EncodeToString(sig), issued: now}
		s.tokens[origin] = t
	}
	return "vapid t=" + t.value + ", k=" + s.public, nil
}

// Send encrypts and posts one payload; the push service keeps it for ttl
// while the device is offline. Errors never contain the endpoint: whoever
// knows it can address the device.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, ttl time.Duration) error {
	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return errors.New("invalid push endpoint")
	}
	body, err := Encrypt(sub, payload)
	if err != nil {
		return err
	}
	auth, err := s.authorization(u.Scheme + "://" + u.Host)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid push endpoint")
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	res, err := s.http.Do(req)
	if err != nil {
		var ue *url.Error // its text starts with the URL
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("push to %s: %w", u.Hostname(), err)
	}
	defer func() { _ = res.Body.Close() }()
	reason, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	}
	return &StatusError{Status: res.StatusCode, Reason: strings.ToValidUTF8(string(reason), "?")}
}
