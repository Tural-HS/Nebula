package server

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/store"
)

const (
	sendRequestPath = "/api/v1/workspaces/acme/member-requests"
	myRequestsPath  = "/api/v1/me/member-requests"
)

// Member requests (ADR-0119): a member sends a colleague a task or a
// status question; only the two of them see it, the recipient gets a
// "request" notification and a direct mail, the sender hears of the reply
// and of "done".
func TestMemberRequests(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member, dave outsider
	e.must(200, "eve", "GET", "/api/v1/me", nil)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "eve@example.com", "role": "member"})
	carol, eve, bob, dave := e.userID("carol"), e.userID("eve"), e.userID("bob"), e.userID("dave")
	// Mail goes to the notification address and the daily mail, except
	// direct mail: the new-request mail must bypass both (ADR-0096).
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/notify-email", map[string]any{"notify_email": "ops@example.com"})
	hook := newReceiver(t, 200)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/webhooks", map[string]any{"url": hook.srv.URL, "events": []string{"*"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Ödəniş"}) // ACME-1
	e.drain()
	mailsBefore := len(e.mail.messages())
	hooksBefore := e.count(`SELECT count(*) FROM jobs WHERE kind = $1`, store.JobDeliverWebhook)

	t.Run("who may send to whom", func(t *testing.T) {
		cases := []struct {
			user   string
			body   map[string]any
			status int
			field  string
		}{
			{"carol", map[string]any{"recipient_id": carol, "body": "x"}, 422, "recipient_id"},             // yourself
			{"carol", map[string]any{"recipient_id": bob, "body": "x"}, 422, "recipient_id"},               // a guest
			{"carol", map[string]any{"recipient_id": dave, "body": "x"}, 422, "recipient_id"},              // not a member
			{"carol", map[string]any{"recipient_id": eve, "body": "   "}, 422, "body"},                     // empty
			{"carol", map[string]any{"recipient_id": eve, "body": strings.Repeat("a", 4001)}, 422, "body"}, // too long
			{"carol", map[string]any{"recipient_id": eve, "body": "x", "item_key": "nope"}, 422, "item_key"},
			{"carol", map[string]any{"recipient_id": eve, "body": "x", "item_key": "ACME-99"}, 422, "item_key"},
			{"bob", map[string]any{"recipient_id": eve, "body": "x"}, 403, ""},  // guests read only
			{"dave", map[string]any{"recipient_id": eve, "body": "x"}, 404, ""}, // outsider
		}
		for _, c := range cases {
			r := e.call(c.user, "POST", sendRequestPath, c.body)
			if r.Status != c.status || (c.field != "" && !contains(r.Raw, c.field)) {
				t.Errorf("%s %v: %d %s", c.user, c.body["body"], r.Status, r.Raw)
			}
		}
	})

	const secret = "Kredit sənədləri hazırdırmı?"
	req := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "  " + secret + "  ", "item_key": "acme-1"}).Body
	id := req["id"].(string)
	item, _ := req["item"].(map[string]any)
	if req["body"] != secret || req["status"] != "open" || req["box"] != "sent" || item == nil || item["key"] != "ACME-1" ||
		req["recipient"].(map[string]any)["display_name"] != "Eve" {
		t.Fatalf("created: %v", req)
	}
	e.drain()

	t.Run("recipient is notified, with its own kind", func(t *testing.T) {
		list := e.notes("eve", "")
		if len(list) != 1 || list[0]["kind"] != "request" || list[0]["request_id"] != id ||
			list[0]["request_excerpt"] != secret || list[0]["item_key"] != "" || list[0]["actor_name"] != "Carol" {
			t.Fatalf("eve: %v", list)
		}
		if n := e.unread("eve"); n != 1 {
			t.Fatalf("unread: %d", n)
		}
		if got := e.notes("carol", ""); len(got) != 0 {
			t.Fatalf("sender notified of her own request: %v", got)
		}
	})

	t.Run("one direct mail to the recipient", func(t *testing.T) {
		msgs := e.mail.messages()[mailsBefore:]
		if len(msgs) != 1 || !slices.Equal(msgs[0].To, []string{"eve@example.com"}) ||
			!strings.Contains(msgs[0].Subject, "Yeni tələb: Carol") || !strings.Contains(msgs[0].Body, secret) {
			t.Fatalf("mail: %+v", msgs)
		}
	})

	t.Run("private to the two people", func(t *testing.T) {
		if n := e.count(`SELECT count(*) FROM jobs WHERE kind = $1`, store.JobDeliverWebhook); n != hooksBefore {
			t.Fatalf("a webhook heard of a request: %d jobs, was %d", n, hooksBefore)
		}
		if n := e.countEvents(`entity_type = 'member_request' AND payload::text LIKE '%' || $1 || '%'`, "Kredit"); n != 0 {
			t.Fatalf("request text in %d event payloads", n)
		}
		e.must(404, "alice", "GET", myRequestsPath+"/"+id, nil) // the owner neither
		e.must(404, "alice", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"done": true})
		e.must(404, "alice", "DELETE", myRequestsPath+"/"+id, nil)
		e.must(404, "alice", "POST", myRequestsPath+"/"+id+"/seen", nil)
		e.must(404, "eve", "GET", myRequestsPath+"/01a20727-0000-7000-8000-000000000000", nil)
		if got := e.must(200, "alice", "GET", myRequestsPath, nil).Body["requests"].([]any); len(got) != 0 {
			t.Fatalf("alice inbox: %v", got)
		}
		e.must(403, "carol", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"done": true}) // sender
		e.must(403, "eve", "DELETE", myRequestsPath+"/"+id, nil)                                    // recipient
	})

	t.Run("boxes and badges", func(t *testing.T) {
		inbox := e.must(200, "eve", "GET", myRequestsPath+"?box=inbox", nil).Body["requests"].([]any)
		if len(inbox) != 1 || inbox[0].(map[string]any)["unseen"] != true || inbox[0].(map[string]any)["box"] != "inbox" {
			t.Fatalf("eve inbox: %v", inbox)
		}
		sent := e.must(200, "carol", "GET", myRequestsPath+"?box=sent", nil).Body["requests"].([]any)
		if len(sent) != 1 || sent[0].(map[string]any)["unseen"] != false {
			t.Fatalf("carol sent: %v", sent)
		}
		c := e.must(200, "eve", "GET", myRequestsPath+"/counts", nil).Body
		if c["inbox_open"] != 1.0 || c["inbox_unseen"] != 1.0 || c["sent_unseen"] != 0.0 {
			t.Fatalf("eve counts: %v", c)
		}
		e.must(400, "eve", "GET", myRequestsPath+"?box=all", nil)
		e.must(400, "eve", "GET", myRequestsPath+"?cursor=x", nil)
	})

	t.Run("opening it marks the notification read", func(t *testing.T) {
		e.must(204, "eve", "POST", myRequestsPath+"/"+id+"/seen", nil)
		if n := e.unread("eve"); n != 0 {
			t.Fatalf("unread after seen: %d", n)
		}
		if r := e.must(200, "eve", "GET", myRequestsPath+"/"+id, nil).Body; r["unseen"] != false || r["box"] != "inbox" {
			t.Fatalf("after seen: %v", r)
		}
	})

	t.Run("reply, then done", func(t *testing.T) {
		e.must(422, "eve", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{})
		e.must(422, "eve", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"reply": " "})
		r := e.must(200, "eve", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"reply": "Sabah hazır olacaq"}).Body
		if r["reply"] != "Sabah hazır olacaq" || r["status"] != "open" || r["replied_at"] == nil {
			t.Fatalf("reply: %v", r)
		}
		e.drain()
		if got := kinds(e.notes("carol", "")); !sameList(got, []string{"request_replied:"}) {
			t.Fatalf("carol after reply: %v", got)
		}
		if c := e.must(200, "carol", "GET", myRequestsPath+"/counts", nil).Body; c["sent_unseen"] != 1.0 {
			t.Fatalf("carol counts: %v", c)
		}
		r = e.must(200, "eve", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"done": true}).Body
		if r["status"] != "done" || r["done_at"] == nil || r["reply"] != "Sabah hazır olacaq" {
			t.Fatalf("done: %v", r)
		}
		e.must(200, "eve", "POST", myRequestsPath+"/"+id+"/answer", map[string]any{"done": true}) // again: no-op
		e.drain()
		if got := kinds(e.notes("carol", "")); !sameList(got, []string{"request_done:", "request_replied:"}) {
			t.Fatalf("carol after done: %v", got)
		}
		if n := e.countEvents(`entity_type = 'member_request' AND action = 'request.done'`); n != 1 {
			t.Fatalf("done events: %d", n)
		}
		e.must(204, "carol", "POST", myRequestsPath+"/"+id+"/seen", nil)
		if c := e.must(200, "carol", "GET", myRequestsPath+"/counts", nil).Body; c["sent_unseen"] != 0.0 {
			t.Fatalf("carol counts after seen: %v", c)
		}
		if got := e.must(200, "eve", "GET", myRequestsPath+"?open=true", nil).Body["requests"].([]any); len(got) != 0 {
			t.Fatalf("open inbox after done: %v", got)
		}
		if mails := len(e.mail.messages()) - mailsBefore; mails != 1 {
			t.Fatalf("answers must not mail: %d mails", mails)
		}
	})

	t.Run("the item link follows the viewer's access", func(t *testing.T) {
		e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "SEC", "name": "Gizli", "visibility": "private"})
		e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects/SEC/items", map[string]any{"title": "Gizli iş"})
		// Carol cannot see SEC: the key is rejected like a missing one.
		r := e.call("carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "x", "item_key": "SEC-1"})
		if r.Status != 422 || !contains(r.Raw, "item_key") {
			t.Fatalf("hidden item: %d %s", r.Status, r.Raw)
		}
		// The owner links it; Eve, who cannot see SEC, gets the request
		// without the item.
		got := e.must(201, "alice", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Bax", "item_key": "SEC-1"}).Body
		if got["item"] == nil {
			t.Fatalf("sender sees her item: %v", got)
		}
		if r := e.must(200, "eve", "GET", myRequestsPath+"/"+got["id"].(string), nil).Body; r["item"] != nil {
			t.Fatalf("recipient sees a hidden item: %v", r["item"])
		}
	})

	t.Run("withdrawn before delivery: no notification, no mail", func(t *testing.T) {
		e.drain()
		before := len(e.mail.messages())
		r := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Səhv göndərdim"}).Body
		e.must(204, "carol", "DELETE", myRequestsPath+"/"+r["id"].(string), nil)
		e.drain()
		if n := len(e.mail.messages()) - before; n != 0 {
			t.Fatalf("mail for a withdrawn request: %d", n)
		}
		for _, n := range e.notes("eve", "") {
			if n["request_id"] == r["id"] {
				t.Fatalf("notification for a withdrawn request: %v", n)
			}
		}
		e.must(404, "eve", "GET", myRequestsPath+"/"+r["id"].(string), nil)
	})

	t.Run("leaving the workspace removes the requests", func(t *testing.T) {
		e.must(204, "eve", "DELETE", "/api/v1/workspaces/acme/members/"+eve, nil)
		if n := e.count(`SELECT count(*) FROM member_requests WHERE recipient_id = $1`, eve); n != 0 {
			t.Fatalf("requests left after leaving: %d", n)
		}
		if got := e.must(200, "carol", "GET", myRequestsPath+"?box=sent", nil).Body["requests"].([]any); len(got) != 0 {
			t.Fatalf("carol sent after eve left: %v", got)
		}
	})
}
