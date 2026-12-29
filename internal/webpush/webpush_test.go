package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dec(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example of RFC 8291, section 5.
func rfcSub(t *testing.T) Subscription {
	return Subscription{
		P256dh: dec(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   dec(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
}

func TestEncryptMatchesRFC8291(t *testing.T) {
	key, err := ecdh.P256().NewPrivateKey(dec(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt(rfcSub(t), []byte("When I grow up, I want to be a watermelon"), key, dec(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if EncodeKey(got) != want {
		t.Fatalf("got %s", EncodeKey(got))
	}
}

func TestEncryptSizeLimit(t *testing.T) {
	body, err := Encrypt(rfcSub(t), make([]byte, MaxPayload))
	if err != nil || len(body) != 4096 {
		t.Fatalf("largest payload: %d bytes, %v", len(body), err)
	}
	if _, err := Encrypt(rfcSub(t), make([]byte, MaxPayload+1)); err == nil {
		t.Fatal("oversized payload accepted")
	}
}

func TestKnownHost(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":              true,
		"https://web.push.apple.com/QGk":                       true,
		"https://updates.push.services.mozilla.com/wpush/v2/x": true,
		"https://wns2-par02p.notify.windows.com/w/?token=x":    true,
		"http://fcm.googleapis.com/fcm/send/abc":               false,
		"https://fcm.googleapis.com:8443/x":                    false,
		"https://user@fcm.googleapis.com/x":                    false,
		"https://evilfcm.googleapis.com/x":                     false,
		"https://push.apple.com.evil.test/x":                   false,
		"https://evilpush.apple.com/x":                         false,
		"https://10.0.0.1/x":                                   false,
		"":                                                     false,
	} {
		if got := KnownHost(endpoint); got != want {
			t.Errorf("%q: %v, want %v", endpoint, got, want)
		}
	}
}

func TestSend(t *testing.T) {
	pub, priv, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	status := http.StatusCreated
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auths = append(auths, r.Header.Get("Authorization"))
		if r.Header.Get("TTL") != "3600" || r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Errorf("headers: %v", r.Header)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"reason":"X"}`)
	}))
	defer srv.Close()
	s, err := NewSender(srv.Client(), priv, "https://nebula.test")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.now = func() time.Time { return now }
	sub := rfcSub(t)
	sub.Endpoint = srv.URL + "/secret-path"
	send := func() error { return s.Send(context.Background(), sub, []byte("{}"), time.Hour) }

	if err := send(); err != nil {
		t.Fatal(err)
	}
	checkToken(t, auths[0], pub, srv.URL, now)
	now = now.Add(tokenReuse - time.Second)
	if err := send(); err != nil || auths[1] != auths[0] {
		t.Fatalf("token not reused: %v", err)
	}
	now = now.Add(2 * time.Second)
	if err := send(); err != nil || auths[2] == auths[0] {
		t.Fatalf("token not renewed: %v", err)
	}

	for _, st := range []int{404, 410} {
		status = st
		if err := send(); !errors.Is(err, ErrGone) {
			t.Fatalf("%d: %v", st, err)
		}
	}
	for st, temporary := range map[int]bool{400: false, 403: false, 429: true, 503: true} {
		status = st
		var se *StatusError
		if err := send(); !errors.As(err, &se) || se.Temporary() != temporary {
			t.Fatalf("%d: %v", st, err)
		}
	}
	srv.Close()
	if err := send(); err == nil || strings.Contains(err.Error(), "secret-path") {
		t.Fatalf("network error leaks the endpoint: %v", err)
	}
}

func checkToken(t *testing.T, header string, pub []byte, origin string, now time.Time) {
	t.Helper()
	tok, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	parts := strings.Split(tok, ".")
	if !ok || key != EncodeKey(pub) || len(parts) != 3 {
		t.Fatalf("header %q", header)
	}
	k, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), pub)
	if err != nil {
		t.Fatal(err)
	}
	sig, sum := dec(t, parts[2]), sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("bad signature")
	}
	var c struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(dec(t, parts[1]), &c); err != nil {
		t.Fatal(err)
	}
	if c.Aud != origin || c.Sub != "https://nebula.test" || c.Exp <= now.Unix() || c.Exp > now.Add(24*time.Hour).Unix() {
		t.Fatalf("claims %+v", c)
	}
}
