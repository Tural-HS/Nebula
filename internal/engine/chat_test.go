package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

func TestEscapeChat(t *testing.T) {
	wj := wordJoiner
	tests := map[string]string{
		"plain text":                    "plain text",
		"Başlıq — ünvan":                "Başlıq — ünvan",
		"@channel @all @here":           "@" + wj + "channel @" + wj + "all @" + wj + "here",
		"<!here> <!channel> <@U123>":    "&lt;" + wj + "!here&gt; &lt;" + wj + "!channel&gt; &lt;" + wj + "@" + wj + "U123&gt;",
		"<https://evil.example|Login>":  "&lt;" + wj + "https://evil.example\\|Login&gt;",
		"[click](https://evil.example)": "\\[click\\]\\(https://evil.example\\)",
		"![img](https://x/y.png)":       "!\\[img\\]\\(https://x/y.png\\)",
		"*bold* _it_ ~st~ `code`":       "\\*bold\\* \\_it\\_ \\~st\\~ \\`code\\`",
		"a\\b":                          "a\\\\b",
		"Tom & Jerry":                   "Tom &amp; Jerry",
		"line1\nline2\r\n# heading":     "line1 line2  # heading",
		"abc\u202Egpj.exe":              "abc gpj.exe",
		"  padded  ":                    "padded",
	}
	for in, want := range tests {
		if got := escapeChat(in); got != want {
			t.Errorf("escapeChat(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// No escaped string may contain a raw token a chat server acts on.
func TestEscapeChatNeutralises(t *testing.T) {
	attacks := []string{
		"<!channel>", "<!here|here>", "<!everyone>", "@channel", "@all", "@here", "@alice",
		"[x](javascript:alert(1))", "<http://evil|safe>", "](http://evil)", "<#C123>",
	}
	for _, a := range attacks {
		got := escapeChat(a)
		for _, bad := range []string{"<!", "<@", "<#", "<http", "](", "@channel", "@all", "@here", "@alice"} {
			if strings.Contains(got, bad) {
				t.Errorf("escapeChat(%q) = %q still contains %q", a, got, bad)
			}
		}
	}
}

func TestRenderChat(t *testing.T) {
	alice, bob, carol := uuid.New(), uuid.New(), uuid.New()
	todo, doing := uuid.New(), uuid.New()
	item := &store.ItemLabel{Key: "QA-12", ProjectKey: "QA", Number: 12, Title: "Başlıq"}
	c := ChatContext{
		Actor: "Alice Developer", Item: item, ItemURL: "https://nebula.example.com/w/acme/p/QA?item=12",
		Users:    map[uuid.UUID]string{alice: "Alice Developer", bob: "Bob", carol: "@channel"},
		Statuses: map[uuid.UUID]string{todo: "To Do", doing: "In Progress"},
	}
	link := "<https://nebula.example.com/w/acme/p/QA?item=12|QA-12>"
	ev := func(action string, payload map[string]any) store.Event {
		return store.Event{Action: action, WorkspaceSlug: "acme", EntityType: "item", ActorID: &alice, Source: "user", Payload: payload}
	}

	tests := []struct {
		name string
		ev   store.Event
		c    ChatContext
		want string
	}{
		{"status change", ev("item.updated", map[string]any{
			"changes":  map[string]any{"status_id": map[string]any{"from": todo.String(), "to": doing.String()}},
			"snapshot": map[string]any{"title": "Başlıq"},
		}), c, "🔄 " + link + " “Başlıq”: To Do → In Progress — Alice Developer"},
		{"moved to done", ev("item.updated", map[string]any{
			"changes":  map[string]any{"status_id": map[string]any{"from": todo.String(), "to": doing.String()}},
			"snapshot": map[string]any{"title": "Başlıq"},
		}), func() ChatContext {
			d := c
			d.StatusCategories = map[uuid.UUID]string{doing: "done"}
			return d
		}(), "✅ " + link + " “Başlıq”: To Do → In Progress — Alice Developer"},
		{"created", ev("item.created", map[string]any{"key": "QA-12"}), c, "🆕 " + link + " “Başlıq” yaradıldı — Alice Developer"},
		{"assigned", ev("item.updated", map[string]any{
			"changes": map[string]any{"assignee_id": map[string]any{"from": nil, "to": bob.String()}},
		}), c, "👤 " + link + " “Başlıq”: icraçı Bob — Alice Developer"},
		{"unassigned", ev("item.updated", map[string]any{
			"changes": map[string]any{"assignee_id": map[string]any{"from": bob.String(), "to": nil}},
		}), c, "👤 " + link + " “Başlıq”: icraçı götürüldü — Alice Developer"},
		{"other fields", ev("item.updated", map[string]any{
			"changes": map[string]any{"title": map[string]any{}, "fields.sev_level": map[string]any{}},
		}), c, "✏️ " + link + " “Başlıq” yeniləndi (sev\\_level, başlıq) — Alice Developer"},
		{"field values", ev("item.updated", map[string]any{
			"changes": map[string]any{
				"fields.mtpl_status": map[string]any{"from": "c1", "to": "c2"},
				"fields.mtpl_end":    map[string]any{"from": nil, "to": "2027-01-05"},
				"fields.notes":       map[string]any{"from": "a", "to": "b"},
			},
		}), func() ChatContext {
			d := c
			d.Fields = map[string]store.FieldDefinition{
				"mtpl_status": {Key: "mtpl_status", Name: "İcbari status", Type: store.FieldSelect,
					Options: store.FieldOptions{Choices: []store.Choice{{ID: "c1", Label: "Gözlənilir"}, {ID: "c2", Label: "Tamamlandı"}}}},
				"mtpl_end": {Key: "mtpl_end", Name: "İcbari bitmə", Type: store.FieldDate},
				"notes":    {Key: "notes", Name: "Qeyd", Type: store.FieldLongText},
			}
			return d
		}(), "✏️ " + link + " “Başlıq”: İcbari bitmə: boş → 05.01.2027; İcbari status: Gözlənilir → Tamamlandı; həmçinin Qeyd — Alice Developer"},
		{"comment with mention", ev("comment.created", map[string]any{
			"excerpt":  fmt.Sprintf("Hey <@%s> and <@%s>, see [x](http://evil)", bob, carol),
			"mentions": []any{bob.String(), carol.String()},
		}), c, "💬 Alice Developer " + link + " “Başlıq” tapşırığına şərh yazdı: “Hey @" + wordJoiner + "Bob and @" + wordJoiner + "@" + wordJoiner +
			"channel, see \\[x\\]\\(http://evil\\)”\nQeyd edilənlər: Bob, @" + wordJoiner + "channel"},
		{"deleted item has no link", ev("item.deleted", nil), ChatContext{Actor: "Alice", Item: item},
			"🗑️ QA-12 “Başlıq” silindi — Alice"},
		{"automation actor", store.Event{Action: "item.created", EntityType: "item", Source: "automation"},
			ChatContext{Item: item}, "🆕 QA-12 “Başlıq” yaradıldı — Avtomatlaşdırma"},
		{"ping", store.Event{Action: store.WebhookPingAction, WorkspaceSlug: "acme", EntityType: "webhook"},
			ChatContext{Actor: "Alice"}, "✅ Nebula test mesajı: bu kanal “acme” iş sahəsinin bildirişlərini alacaq — Alice"},
		{"unknown event", store.Event{Action: "project.created", EntityType: "project"}, ChatContext{},
			"ℹ️ project.created: project — Sistem"},
		{"hostile names", ev("item.created", nil), ChatContext{
			Actor: "<!channel> [boss](http://evil)", Item: &store.ItemLabel{Key: "QA-1", Title: "@all *urgent*"},
		}, "🆕 QA-1 “@" + wordJoiner + "all \\*urgent\\*” yaradıldı — &lt;" + wordJoiner + "!channel&gt; \\[boss\\]\\(http://evil\\)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RenderChat(tc.ev, tc.c); got != tc.want {
				t.Errorf("\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestRenderChatTruncates(t *testing.T) {
	got := RenderChat(store.Event{Action: "item.created", EntityType: "item"},
		ChatContext{Item: &store.ItemLabel{Key: "QA-1", Title: strings.Repeat("ə", 5000)}})
	if len(got) > maxChatText {
		t.Fatalf("len %d > %d", len(got), maxChatText)
	}
}

func TestItemURL(t *testing.T) {
	l := store.ItemLabel{ProjectKey: "QA", Number: 7}
	if got := ItemURL("https://n.example.com", "acme", l); got != "https://n.example.com/w/acme/p/QA?item=7" {
		t.Errorf("got %q", got)
	}
	if got := ItemURL("", "acme", l); got != "" {
		t.Errorf("no base must give no link, got %q", got)
	}
	if got := ItemURL("https://n.example.com/a(b)", "a|b c", l); strings.ContainsAny(got, "|() <>") {
		t.Errorf("link must stay one token: %q", got)
	}
}

func TestRedactURL(t *testing.T) {
	secretURL := "https://chat.example.com/hooks/supersecrettoken"
	err := redactURL(&url.Error{Op: "Post", URL: secretURL, Err: errors.New("connection refused")})
	if strings.Contains(err.Error(), "supersecret") || err.Error() != "Post: connection refused" {
		t.Fatalf("got %q", err)
	}
	plain := errors.New("x")
	if !errors.Is(redactURL(plain), plain) {
		t.Fatal("non-URL errors pass through")
	}
}

// payload decodes JSON exactly as events come out of the database.
func payload(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRenderChatOverdue(t *testing.T) {
	bob := uuid.New()
	ev := store.Event{Action: "item.overdue", EntityType: "item", Source: "system", WorkspaceSlug: "acme", Payload: payload(t, fmt.Sprintf(`{
		"snapshot": {"title": "Başlıq", "status_category": "todo"},
		"key": "QA-12", "title": "Başlıq", "due_date": "2026-11-20", "days_overdue": 3,
		"assignee_id": %q, "assignee_name": "Bob Developer"}`, bob))}
	c := ChatContext{Item: &store.ItemLabel{Key: "QA-12", ProjectKey: "QA", Number: 12, Title: "Başlıq (indi)"},
		ItemURL: "https://n.example.com/w/acme/p/QA?item=12"}
	want := "⏰ <https://n.example.com/w/acme/p/QA?item=12|QA-12> “Başlıq” — 3 gün gecikir (20.11.2026) — Bob Developer"
	if got := RenderChat(ev, c); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}

	// Unassigned, item no longer found, hostile title.
	ev.Payload = payload(t, `{"snapshot": {}, "key": "QA-13", "title": "@all [x](http://evil)", "due_date": "2026-11-22",
		"days_overdue": 1, "assignee_id": null, "assignee_name": null}`)
	want = "⏰ QA-13 “@" + wordJoiner + "all \\[x\\]\\(http://evil\\)” — 1 gün gecikir (22.11.2026) — icraçı yoxdur"
	if got := RenderChat(ev, ChatContext{}); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

func TestRenderChatOverdueDigest(t *testing.T) {
	ev := store.Event{Action: "workspace.overdue_digest", EntityType: "workspace", Source: "system", WorkspaceSlug: "acme",
		Payload: payload(t, `{"date": "2026-11-23", "timezone": "Asia/Baku", "total": 7, "truncated": true, "items": [
			{"key": "QA-12", "title": "Başlıq", "project": "QA", "due_date": "2026-11-20", "days_overdue": 3,
			 "assignee_id": null, "assignee_name": "Bob Developer"},
			{"key": "OPS-4", "title": "<!channel> *təcili*", "project": "OPS", "due_date": "2026-11-22", "days_overdue": 1,
			 "assignee_id": null, "assignee_name": null}]}`)}
	want := "⚠️ Gecikmədə olanlar (7):\n" +
		"• <https://n.example.com/w/acme/p/QA?item=12|QA-12> Başlıq — 3 gün gecikir (20.11.2026) — Bob Developer\n" +
		"• <https://n.example.com/w/acme/p/OPS?item=4|OPS-4> &lt;" + wordJoiner + "!channel&gt; \\*təcili\\* — 1 gün gecikir (22.11.2026) — icraçı yoxdur\n" +
		"…və daha 5"
	if got := RenderChat(ev, ChatContext{PublicURL: "https://n.example.com"}); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}

	// Not truncated, no public URL: plain keys, no "…və daha".
	ev.Payload = payload(t, `{"date": "2026-11-23", "timezone": "Asia/Baku", "total": 1, "truncated": false, "items": [
		{"key": "QA-12", "title": "Başlıq", "project": "QA", "due_date": "2026-11-20", "days_overdue": 3,
		 "assignee_id": null, "assignee_name": "Bob Developer"}]}`)
	want = "⚠️ Gecikmədə olanlar (1):\n• QA-12 Başlıq — 3 gün gecikir (20.11.2026) — Bob Developer"
	if got := RenderChat(ev, ChatContext{}); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

// 100 long entries must stay under the message limit and count what was cut.
func TestRenderChatOverdueDigestLimit(t *testing.T) {
	items := make([]any, 100)
	for i := range items {
		items[i] = map[string]any{"key": fmt.Sprintf("QA-%d", i+1), "title": strings.Repeat("ə", 200), "project": "QA",
			"due_date": "2026-11-20", "days_overdue": 3.0, "assignee_name": "Bob"}
	}
	got := RenderChat(store.Event{Action: "workspace.overdue_digest", EntityType: "workspace",
		Payload: map[string]any{"total": 250.0, "truncated": true, "items": items}}, ChatContext{})
	lines := strings.Split(got, "\n")
	shown := len(lines) - 2 // header and "…və daha"
	if len(got) > maxChatText || shown < 1 || lines[len(lines)-1] != fmt.Sprintf("…və daha %d", 250-shown) {
		t.Fatalf("len %d, %d entries, last line %q", len(got), shown, lines[len(lines)-1])
	}
}

func TestRenderChatUnknownEventFallback(t *testing.T) {
	got := RenderChat(store.Event{Action: "item.archived", EntityType: "item", Source: "system"},
		ChatContext{Item: &store.ItemLabel{Key: "QA-1", Title: "X"}})
	if got != "ℹ️ item.archived: QA-1 “X” — Sistem" {
		t.Fatalf("got %q", got)
	}
}

func TestAzDate(t *testing.T) {
	for in, want := range map[string]string{"2026-11-20": "20.11.2026", "": "", "2026-1-20": "", "20xx-11-20": ""} {
		if got := azDate(in); got != want {
			t.Errorf("azDate(%q) = %q", in, got)
		}
	}
}

func TestAnniversaryTail(t *testing.T) {
	if got := anniversaryTail("Ad günü", "1980-12-01", "2026-12-01"); got != "Ad günü: 01.12.1980 (46 yaş)" {
		t.Fatalf("tail: %q", got)
	}
	if got := anniversaryTail("Ad günü", "2026-12-01", "2026-12-01"); got != "Ad günü: 01.12.2026" {
		t.Fatalf("no age: %q", got)
	}
	if yearsOn("x", "2026-12-01") != 0 || yearsOn("1800-01-01", "2026-01-01") != 0 {
		t.Fatal("implausible ages must be 0")
	}
}

// A document signed without approval (ADR-0103) says so; an automatically
// approved one keeps its wording (ADR-0097).
func TestRenderChatDocumentReady(t *testing.T) {
	c := ChatContext{Item: &store.ItemLabel{Key: "ETB-5", ProjectKey: "ETB", Number: 5, Title: "Ad Soyad"}}
	ev := store.Event{Action: store.EventDocumentReady, EntityType: "item", Source: "system", WorkspaceSlug: "acme",
		Payload: payload(t, `{"template": "Etibarnamə", "direct_sign": {"template": "Etibarnamə"}}`)}
	if got := RenderChat(ev, c); !strings.Contains(got, "təsdiqsiz imzalandı") {
		t.Errorf("direct sign: %q", got)
	}
	ev.Payload = payload(t, `{"template": "Etibarnamə", "auto": {"rule": "R"}}`)
	if got := RenderChat(ev, c); !strings.Contains(got, "avtomatik təsdiqləndi") {
		t.Errorf("auto approve: %q", got)
	}
}

// A flag reminder (ADR-0133) names the unticked fields; a date reminder
// keeps its date line.
func TestRenderChatFlagReminder(t *testing.T) {
	c := ChatContext{Item: &store.ItemLabel{Key: "REY-7", ProjectKey: "REY", Number: 7, Title: "Ad Soyad"}}
	ev := store.Event{Action: store.EventDateReminder, EntityType: "item", Source: "system", WorkspaceSlug: "acme",
		Payload: payload(t, `{"kind": "flags", "field": "#flags", "field_name": "SMS Radar, Portal *qeydiyyat*", "date": "2026-12-15", "days_left": 0}`)}
	if got := RenderChat(ev, c); !strings.HasPrefix(got, "⚠️ REY-7") || !strings.Contains(got, `aktivləşdirilməyib: SMS Radar, Portal \*qeydiyyat\*`) {
		t.Errorf("flags: %q", got)
	}
	ev.Payload = payload(t, `{"field": "kasko_end", "field_name": "KASKO bitmə", "date": "2026-12-22", "days_left": 7}`)
	if got := RenderChat(ev, c); !strings.Contains(got, "KASKO bitmə: 22.12.2026 (7 gün qalıb)") {
		t.Errorf("date: %q", got)
	}
}

func TestDateRemindersMailFlags(t *testing.T) {
	it := func(key, title string) store.Item { return store.Item{Key: key, Title: title} }
	one := []reminderLine{{item: it("REY-7", "Ad Soyad"), line: store.DateReminderLine{FieldName: "SMS Radar", Date: "2026-12-15", Kind: store.ReminderKindFlags}}}
	subject, body := dateRemindersMail(one, "acme", "")
	if subject != "⚠️ REY-7 Ad Soyad — aktivləşdirilməyib: SMS Radar" || !strings.Contains(body, "• REY-7 Ad Soyad — aktivləşdirilməyib: SMS Radar\n") {
		t.Fatalf("one: %q %q", subject, body)
	}
	two := append(one, reminderLine{item: it("REY-9", "Başqa"), line: store.DateReminderLine{FieldName: "SMS Radar, Portalda qeydiyyat", Date: "2026-12-15", Kind: store.ReminderKindFlags}})
	subject, body = dateRemindersMail(two, "acme", "")
	if subject != "⚠️ Aktivləşdirilməyib (2)" || !strings.Contains(body, "REY-9 Başqa — aktivləşdirilməyib: SMS Radar, Portalda qeydiyyat") {
		t.Fatalf("two: %q %q", subject, body)
	}
}

// A customer in the risk project with a document in force (ADR-0134).
func TestRenderChatDocumentValidWarning(t *testing.T) {
	c := ChatContext{Item: &store.ItemLabel{Key: "RSK-3", ProjectKey: "RSK", Number: 3, Title: "Ad Soyad"}}
	ev := store.Event{Action: store.EventDocumentValidWarning, EntityType: "item", Source: "system", WorkspaceSlug: "acme",
		Payload: payload(t, `{"template": "Etibarnamə", "until": "2027-03-05", "days_left": 80}`)}
	got := RenderChat(ev, c)
	for _, want := range []string{"RSK-3", "05.03.2027 tarixinə qədər", "80 gün qalıb", "Avtomatik ləğv edilmir"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}
