package engine

import (
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/store"
)

func TestFilterDigest(t *testing.T) {
	payload := map[string]any{
		"date": "2026-11-23", "total": 120.0, "truncated": true,
		"by_project": map[string]any{"HR": 3.0, "KR": 117.0},
		"items": []any{
			map[string]any{"key": "HR-1", "project": "HR"},
			map[string]any{"key": "KR-9", "project": "KR"},
			map[string]any{"key": "HR-4", "project": "HR"},
		},
	}
	out, ok := FilterDigest(payload, map[string]bool{"HR": true})
	if !ok {
		t.Fatal("HR has overdue items")
	}
	items := out["items"].([]any)
	if len(items) != 2 || out["total"] != 3 || out["truncated"] != true {
		t.Fatalf("filtered: %v", out)
	}
	if bp := out["by_project"].(map[string]any); len(bp) != 1 || bp["HR"] != 3.0 {
		t.Fatalf("by_project leaks other projects: %v", bp)
	}
	if payload["total"] != 120.0 || len(payload["items"].([]any)) != 3 {
		t.Fatal("input payload was modified")
	}
	if _, ok := FilterDigest(payload, map[string]bool{"SEC": true}); ok {
		t.Fatal("a webhook without overdue items in its projects gets no digest")
	}
}

func TestFilterDigestDueToday(t *testing.T) {
	payload := map[string]any{
		"total": 0.0, "by_project": map[string]any{}, "items": []any{},
		"today_total": 2.0, "today_by_project": map[string]any{"YIG": 1.0, "HR": 1.0},
		"today": []any{
			map[string]any{"key": "YIG-7", "project": "YIG", "title": "Əli", "assignee_name": "Elmar"},
			map[string]any{"key": "HR-2", "project": "HR", "title": "Məzuniyyət"},
		},
	}
	out, ok := FilterDigest(payload, map[string]bool{"YIG": true})
	if !ok {
		t.Fatal("YIG has an item due today")
	}
	if today := out["today"].([]any); len(today) != 1 || out["today_total"] != 1 {
		t.Fatalf("today filtered: %v", out)
	}
	text := ChatContext{}.overdueDigest(store.Event{Action: store.ActionOverdueDigest, Payload: out})
	if !strings.Contains(text, "📅 Bu gün son tarix (1):") || !strings.Contains(text, "YIG-7 Əli — Elmar") || strings.Contains(text, "Gecikmədə") {
		t.Fatalf("rendered: %q", text)
	}
	if _, ok := FilterDigest(payload, map[string]bool{"SEC": true}); ok {
		t.Fatal("nothing due or overdue in SEC: no digest")
	}
	// Both lists: today first, then overdue.
	payload["total"], payload["by_project"] = 1.0, map[string]any{"YIG": 1.0}
	payload["items"] = []any{map[string]any{"key": "YIG-1", "project": "YIG", "title": "Köhnə", "days_overdue": 3.0, "due_date": "2026-11-23"}}
	out, _ = FilterDigest(payload, map[string]bool{"YIG": true})
	text = ChatContext{}.overdueDigest(store.Event{Action: store.ActionOverdueDigest, Payload: out})
	if i, j := strings.Index(text, "Bu gün"), strings.Index(text, "Gecikmədə olanlar (1)"); i < 0 || j < i || !strings.Contains(text, "3 gün gecikir") {
		t.Fatalf("both lists: %q", text)
	}
}

func TestRenderPeriodClosed(t *testing.T) {
	ev := store.Event{Action: "period.closed", Payload: map[string]any{
		"project_name": "Müştəri *Aylıq* Hesabat", "period": "2026-11", "items": 48.0, "changed": 45.0, "failed": 1.0,
	}}
	got := RenderChat(ev, ChatContext{})
	want := "📅 Müştəri \\*Aylıq\\* Hesabat: Noyabr 2026 bağlandı — 48 tapşırıq tarixçəyə yazıldı, 45 yeniləndi; 1 tapşırıq yenilənmədi, əl ilə yoxlayın — Sistem"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := azMonth("bad"); got != "bad" {
		t.Fatalf("azMonth(bad) = %q", got)
	}
}

func TestIsCycleReset(t *testing.T) {
	if !isCycleReset(store.Event{Action: "item.updated", Payload: map[string]any{"cycle": map[string]any{"period": "2026-11"}}}) {
		t.Fatal("a monthly reset is not recognised")
	}
	if isCycleReset(store.Event{Action: "item.updated", Payload: map[string]any{}}) || isCycleReset(store.Event{Action: "period.closed", Payload: map[string]any{"cycle": 1}}) {
		t.Fatal("other events are skipped too")
	}
}

// ADR-0068: items due on the days off ahead are filtered per project and
// rendered between today's list and the overdue list, with their day.
func TestFilterDigestAhead(t *testing.T) {
	payload := map[string]any{
		"total": 0.0, "by_project": map[string]any{}, "items": []any{},
		"today_total": 0.0, "today_by_project": map[string]any{}, "today": []any{},
		"ahead_total": 2.0, "ahead_by_project": map[string]any{"MAH": 1.0, "HR": 1.0}, "ahead_dates": []any{"2026-11-29"},
		"ahead": []any{
			map[string]any{"key": "MAH-7", "project": "MAH", "title": "Əli", "due_date": "2026-11-29", "assignee_name": "Elmar"},
			map[string]any{"key": "HR-2", "project": "HR", "title": "Məzuniyyət", "due_date": "2026-11-29"},
		},
	}
	out, ok := FilterDigest(payload, map[string]bool{"MAH": true})
	if !ok {
		t.Fatal("MAH has an item due on the day off ahead")
	}
	if ahead := out["ahead"].([]any); len(ahead) != 1 || out["ahead_total"] != 1 {
		t.Fatalf("ahead filtered: %v", out)
	}
	text := ChatContext{}.overdueDigest(store.Event{Action: store.ActionOverdueDigest, Payload: out})
	if want := "🗓️ İstirahət günündə son tarix (1):\n• MAH-7 Əli — 29 noy, bazar, Elmar"; text != want {
		t.Fatalf("\n got %q\nwant %q", text, want)
	}
	if _, ok := FilterDigest(payload, map[string]bool{"SEC": true}); ok {
		t.Fatal("nothing for SEC: no digest")
	}
}

func TestOverdueDigestMail(t *testing.T) {
	ev := store.Event{Action: store.ActionOverdueDigest, WorkspaceSlug: "acme", Payload: map[string]any{
		"today":       []any{map[string]any{"key": "MAH-6", "project": "MAH", "title": "Aidə", "assignee_name": "Nazira"}},
		"today_total": float64(1),
		"items": []any{map[string]any{"key": "MAH-36", "project": "MAH", "title": "Zaur", "days_overdue": float64(55),
			"due_date": "2026-10-09", "assignee_name": "Nazira"}},
		"total": float64(1),
	}}
	subject, body := overdueDigestMail(ev, "https://nebula.example.com")
	if subject != "📋 Son tarixlər: bu gün 1, gecikmədə 1" {
		t.Errorf("subject %q", subject)
	}
	for _, want := range []string{
		"📅 Bu gün son tarix (1):\n• MAH-6 Aidə — Nazira\n  https://nebula.example.com/w/acme/p/MAH?item=6\n",
		"⚠️ Gecikmədə olanlar (1):\n• MAH-36 Zaur — 55 gün gecikir (09.10.2026) — Nazira\n",
		"— Nebula",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if s, b := overdueDigestMail(store.Event{Payload: map[string]any{}}, ""); s != "" || b != "" {
		t.Errorf("empty digest mailed: %q %q", s, b)
	}
}

func TestApprovalRequestMail(t *testing.T) {
	l := store.ItemLabel{Key: "ETB-3", ProjectKey: "ETB", Number: 3, Title: "Etibarnamə\nyeni"}
	subject, body := approvalRequestMail(l, "Aydan", ItemURL("https://n.test", "fintez", l))
	if subject != "Təsdiqinizi gözləyir: ETB-3 Etibarnamə yeni" {
		t.Fatalf("subject %q", subject)
	}
	if !strings.HasPrefix(body, "Aydan təsdiqinizi istəyir:") || !strings.Contains(body, "https://n.test/w/fintez/p/ETB?item=3") {
		t.Fatalf("body %q", body)
	}
	if _, body := approvalRequestMail(l, "", ""); !strings.HasPrefix(body, "Təsdiqinizi gözləyən sorğu var:") || strings.Contains(body, "https://") {
		t.Fatalf("body without requester or link %q", body)
	}
}

// ADR-0129: a mail-only project's lines leave the workspace's digest and
// make its own; one without an address is dropped from both.
func TestSplitDigest(t *testing.T) {
	addr := "pay@example.com"
	entry := func(p string) map[string]any { return map[string]any{"key": p + "-1", "project": p} }
	payload := map[string]any{
		"date": "2026-12-15", "timezone": "Asia/Baku",
		"items": []any{entry("MD"), entry("OPS"), entry("X")}, "total": 7.0,
		"by_project": map[string]any{"MD": 3.0, "OPS": 2.0, "X": 2.0},
		"today":      []any{entry("OPS")}, "today_total": 1.0, "today_by_project": map[string]any{"OPS": 1.0},
	}
	rest, own := splitDigest(payload, map[string]*string{"MD": &addr, "X": nil})
	if len(own) != 1 || own["MD"] == nil {
		t.Fatalf("own: %v", own)
	}
	md := own["MD"]
	if md["total"] != 3.0 || len(md["items"].([]any)) != 1 || md["date"] != "2026-12-15" || md["today"] != nil {
		t.Fatalf("MD payload: %v", md)
	}
	if rest["total"] != 2.0 || len(rest["items"].([]any)) != 1 || rest["today_total"] != 1.0 || len(rest["today"].([]any)) != 1 {
		t.Fatalf("rest: %v", rest)
	}
	if _, ok := rest["ahead"]; ok {
		t.Fatalf("rest grew an ahead list: %v", rest)
	}
	if len(payload["items"].([]any)) != 3 || payload["total"] != 7.0 {
		t.Fatalf("payload changed: %v", payload)
	}
	same, none := splitDigest(payload, nil)
	if len(none) != 0 || same["total"] != 7.0 {
		t.Fatalf("no mail-only projects: %v %v", same, none)
	}
}
