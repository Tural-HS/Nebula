package server

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/webpush"
)

const (
	pushPath    = "/api/v1/me/push"
	pushSubPath = pushPath + "/subscription"
)

// fakeBrowser is a push service with one subscribed device: it decrypts what
// arrives, like the browser does before it wakes the service worker.
type fakeBrowser struct {
	t    *testing.T
	srv  *httptest.Server
	key  *ecdh.PrivateKey
	auth []byte

	mu     sync.Mutex
	status int
	got    []map[string]any
	raw    []string
}

func newFakeBrowser(t *testing.T) *fakeBrowser {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBrowser{t: t, key: key, auth: make([]byte, 16), status: http.StatusCreated}
	_, _ = rand.Read(b.auth)
	b.srv = httptest.NewServer(b)
	t.Cleanup(b.srv.Close)
	return b
}

func (b *fakeBrowser) endpoint() string { return b.srv.URL + "/device" }

func (b *fakeBrowser) subscription(locale string) map[string]any {
	return map[string]any{"endpoint": b.endpoint(), "locale": locale, "keys": map[string]any{
		"p256dh": webpush.EncodeKey(b.key.PublicKey().Bytes()), "auth": webpush.EncodeKey(b.auth)}}
}

func (b *fakeBrowser) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if b.status == http.StatusCreated {
		plain := b.decrypt(body)
		var m map[string]any
		if err := json.Unmarshal(plain, &m); err != nil {
			b.t.Errorf("payload %q: %v", plain, err)
		}
		b.got, b.raw = append(b.got, m), append(b.raw, string(plain))
	}
	w.WriteHeader(b.status)
}

func (b *fakeBrowser) decrypt(body []byte) []byte {
	salt, server, sealed := body[:16], body[21:86], body[86:]
	pub, err := ecdh.P256().NewPublicKey(server)
	if err != nil {
		b.t.Error(err)
		return nil
	}
	shared, _ := b.key.ECDH(pub)
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(server), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	aead, _ := cipher.NewGCM(block)
	plain, err := aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		b.t.Error(err)
		return nil
	}
	return plain[:len(plain)-1] // the record delimiter
}

// take returns the messages since the last call.
func (b *fakeBrowser) take() []map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	got := b.got
	b.got = nil
	return got
}

func (b *fakeBrowser) answer(status int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status = status
}

// push runs the queue including the pushes held for a burst or the night.
// Real time then moves on to the next ten seconds; here the finished jobs
// give up their dedupe keys instead, or the next notification of the same ten
// seconds would find its job already done.
func (e *p1env) push() {
	e.t.Helper()
	e.drain()
	e.retryNow()
	e.drain()
	if _, err := e.pool.Exec(context.Background(), `UPDATE jobs SET dedupe_key = NULL WHERE kind = 'push.send' AND state = 'done'`); err != nil {
		e.t.Fatal(err)
	}
}

func (e *p1env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestPushNotifications(t *testing.T) {
	e := newP1Env(t)
	e.eng.PublicURL = "https://nebula.test"
	e.setup() // alice owner, bob guest, carol member, dave outsider
	carol := e.userID("carol")
	phone := newFakeBrowser(t)

	info := e.must(200, "carol", "GET", pushPath, nil).Body
	if info["enabled"] != true || len(info["public_key"].(string)) != 87 {
		t.Fatalf("push info: %v", info)
	}
	if again := e.must(200, "bob", "GET", pushPath, nil).Body; again["public_key"] != info["public_key"] {
		t.Fatal("the key must be the same for everyone, every time")
	}

	const secret = "Customer Name"
	assign := func(title string) {
		e.must(201, "alice", "POST", items, map[string]any{"title": title, "assignee_id": carol})
	}
	assign(secret + " before") // ACME-1: before the device existed
	e.drain()
	e.must(204, "carol", "PUT", pushSubPath, phone.subscription("az"))
	e.push()
	if got := phone.take(); len(got) != 0 {
		t.Fatalf("old notifications pushed: %v", got)
	}

	// One message, with the key but no title and no name.
	assign(secret) // ACME-2
	e.push()
	got := phone.take()
	if len(got) != 1 || got[0]["kind"] != "assigned" || got[0]["key"] != "ACME-2" ||
		got[0]["url"] != "/w/acme/p/ACME?item=2" || got[0]["locale"] != "az" || got[0]["unread"] != 2.0 {
		t.Fatalf("push: %v", got)
	}
	if strings.Contains(phone.raw[0], secret) || strings.Contains(phone.raw[0], "Alice") {
		t.Fatalf("payload names people: %s", phone.raw[0])
	}
	e.push()
	if got := phone.take(); len(got) != 0 {
		t.Fatalf("pushed twice: %v", got)
	}

	// A notification read in the app before the push went out is not pushed.
	assign("Read") // ACME-3
	e.drain()
	e.must(200, "carol", "POST", notesPath+"/read-all", nil)
	e.push()
	if got := phone.take(); len(got) != 0 {
		t.Fatalf("read notification pushed: %v", got)
	}

	// A burst is one message with a count.
	for range store.MaxSeparatePushes + 1 {
		assign("Burst")
	}
	e.push()
	if got := phone.take(); len(got) != 1 || got[0]["count"] != 4.0 || got[0]["url"] != "/" || got[0]["kind"] != nil {
		t.Fatalf("burst: %v", got)
	}

	// A push service having a bad moment is tried again, without repeats.
	phone.answer(http.StatusServiceUnavailable)
	assign("Later") // ACME-8
	e.push()
	phone.answer(http.StatusCreated)
	e.push()
	if got := phone.take(); len(got) != 1 || got[0]["key"] != "ACME-8" {
		t.Fatalf("retry: %v", got)
	}

	// Someone else signs in on the phone: the endpoint moves to them, and
	// carol's notifications no longer arrive there.
	e.must(204, "alice", "PUT", pushSubPath, phone.subscription("en"))
	assign("Not for alice")
	e.push()
	if got := phone.take(); len(got) != 0 {
		t.Fatalf("carol's notification on alice's phone: %v", got)
	}
	// carol cannot remove alice's device; alice signing out does.
	e.must(204, "carol", "POST", pushPath+"/unsubscribe", map[string]any{"endpoint": phone.endpoint()})
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Fatalf("%d subscriptions after someone else's sign-out", n)
	}
	e.must(204, "alice", "POST", pushPath+"/unsubscribe", map[string]any{"endpoint": phone.endpoint()})
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("%d subscriptions after sign-out", n)
	}

	// The browser dropped the subscription: so do we.
	e.must(204, "carol", "PUT", pushSubPath, phone.subscription("ru"))
	phone.answer(http.StatusGone)
	assign("Gone")
	e.push()
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("%d subscriptions after 410", n)
	}
	if n := e.count(`SELECT count(*) FROM jobs WHERE kind = 'push.send' AND state <> 'done'`); n != 0 {
		t.Fatalf("%d push jobs not done", n)
	}
}

func TestPushSubscriptionRules(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	phone := newFakeBrowser(t)
	bad := func(field string, value any) {
		t.Helper()
		sub := phone.subscription("az")
		sub[field] = value
		e.must(422, "carol", "PUT", pushSubPath, sub)
	}
	bad("locale", "de")
	bad("endpoint", "")
	bad("endpoint", "https://fcm.googleapis.com/"+strings.Repeat("x", 1024))
	bad("keys", map[string]any{"p256dh": webpush.EncodeKey(make([]byte, 65)), "auth": webpush.EncodeKey(phone.auth)})
	bad("keys", map[string]any{"p256dh": webpush.EncodeKey(phone.key.PublicKey().Bytes()), "auth": "AA"})
	e.must(401, "", "GET", pushPath, nil)

	// Without the development switch only known push services are accepted.
	ctx := context.Background()
	raw, _ := json.Marshal(phone.subscription("az"))
	var in store.PushSubscriptionInput
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	uid := uuid.MustParse(e.userID("carol"))
	if err := e.st.SavePushSubscription(ctx, uid, in, false); err == nil {
		t.Fatal("unknown push service accepted")
	}
	in.Endpoint = "https://web.push.apple.com/abc"
	if err := e.st.SavePushSubscription(ctx, uid, in, false); err != nil {
		t.Fatal(err)
	}

	// At most ten devices: the one not opened for the longest time goes.
	for i := range 10 {
		in.Endpoint = "https://web.push.apple.com/device-" + string(rune('a'+i))
		if err := e.st.SavePushSubscription(ctx, uid, in, false); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 10 {
		t.Fatalf("%d devices", n)
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = 'https://web.push.apple.com/abc'`); n != 0 {
		t.Fatal("the oldest device was kept")
	}
}
