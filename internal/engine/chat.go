package engine

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// ChatMessage is the body of a Slack-compatible incoming webhook, which
// Mattermost accepts unchanged.
type ChatMessage struct {
	Text        string           `json:"text"`
	Username    string           `json:"username,omitempty"`
	IconURL     string           `json:"icon_url,omitempty"`
	Attachments []ChatAttachment `json:"attachments,omitempty"`
}

// ChatContext is everything RenderChat shows besides the event itself.
// Lookups that fail leave fields empty; rendering never fails.
type ChatContext struct {
	Actor    string           // actor display name ("" for none)
	Item     *store.ItemLabel // the event's item, if any
	ItemURL  string           // link to the item in the web UI ("" = no link)
	Users    map[uuid.UUID]string
	Statuses map[uuid.UUID]string
	// StatusCategories of the statuses in Statuses: a move to done reads ✅.
	StatusCategories map[uuid.UUID]string
	// PublicURL is the web UI base URL, for links to items that are not the
	// event's own entity (digest entries). "" = no links.
	PublicURL string
	// Fields are the definitions of the custom fields an item.updated event
	// changed, so the message shows their names and new values.
	Fields map[string]store.FieldDefinition
	// Approvers who may still decide on an approval.requested event (display
	// names, at most maxChatApprovers) and how many there are in all.
	Approvers      []string
	ApproversTotal int
}

const maxChatText = 3000 // well under Mattermost's 16k and Slack's 40k limits

// RenderChat returns a short Azerbaijani, markdown-safe line (or two) for ev.
// All user-controlled text goes through escapeChat.
func RenderChat(ev store.Event, c ChatContext) string {
	who := actorLabel(ev, c)
	ref, title := c.itemRef()
	var lines []string
	switch ev.Action {
	case store.WebhookPingAction:
		lines = append(lines, fmt.Sprintf("✅ Nebula test mesajı: bu kanal %s iş sahəsinin bildirişlərini alacaq — %s",
			quote(ev.WorkspaceSlug), who))
	case "item.created":
		lines = append(lines, fmt.Sprintf("🆕 %s%s yaradıldı — %s", ref, title, who))
	case "item.deleted":
		lines = append(lines, fmt.Sprintf("🗑️ %s%s silindi — %s", ref, title, who))
	case store.ActionItemRestored:
		lines = append(lines, fmt.Sprintf("♻️ %s%s bərpa edildi — %s", ref, title, who))
	case store.ActionPaymentReverted:
		lines = append(lines, fmt.Sprintf("↩️ %s%s ödənişi geri alındı — %s", ref, title, who))
	case store.ActionItemDeactivated:
		lines = append(lines, fmt.Sprintf("📦 %s%s passiv edildi — %s", ref, title, who))
	case store.ActionItemReactivated:
		lines = append(lines, fmt.Sprintf("♻️ %s%s yenidən aktiv edildi — %s", ref, title, who))
	case "item.updated":
		lines = append(lines, c.itemUpdated(ev, ref, title, who)...)
	case "comment.created":
		line := fmt.Sprintf("💬 %s %s%s tapşırığına şərh yazdı", who, ref, title)
		if ex, _ := ev.Payload["excerpt"].(string); ex != "" {
			line += ": " + quote(c.expandMentions(ex))
		}
		lines = append(lines, line)
		if names := c.names(uuids(ev.Payload["mentions"])); len(names) > 0 {
			lines = append(lines, "Qeyd edilənlər: "+strings.Join(names, ", "))
		}
	case "comment.updated":
		lines = append(lines, fmt.Sprintf("💬 %s %s%s tapşırığındakı şərhi redaktə etdi", who, ref, title))
	case "comment.deleted":
		lines = append(lines, fmt.Sprintf("💬 %s %s%s tapşırığındakı şərhi sildi", who, ref, title))
	case "item.overdue":
		if t, _ := ev.Payload["title"].(string); t != "" {
			title = " " + quote(t)
		}
		if ref == "" {
			ref = escapeChat(str(ev.Payload["key"]))
		}
		lines = append(lines, fmt.Sprintf("⏰ %s%s — %s", ref, title, overdueTail(ev.Payload)))
	case "workspace.overdue_digest":
		return c.overdueDigest(ev)
	case store.EventDateReminder:
		if str(ev.Payload["kind"]) == store.ReminderKindFlags {
			lines = append(lines, fmt.Sprintf("⚠️ %s%s — %s", ref, title, flagReminderTail(str(ev.Payload["field_name"]))))
			break
		}
		lines = append(lines, fmt.Sprintf("⏳ %s%s — %s", ref, title, dateReminderTail(ev.Payload)))
	case store.EventDocumentReady:
		how := "avtomatik təsdiqləndi"
		if _, direct := ev.Payload["direct_sign"]; direct {
			how = "təsdiqsiz imzalandı" // ADR-0103
		}
		lines = append(lines, fmt.Sprintf("📄 %s%s hazırdır: %s %s, imzalı sənəd yüklənə bilər", ref, title,
			quote(str(ev.Payload["template"])), how))
	case store.EventDocumentValidWarning:
		left, _ := ev.Payload["days_left"].(float64)
		lines = append(lines, fmt.Sprintf("⚠️ %s%s: müştərinin %s sənədi hələ qüvvədədir — %s tarixinə qədər (%s). Avtomatik ləğv edilmir",
			ref, title, quote(str(ev.Payload["template"])), escapeChat(dotDate(str(ev.Payload["until"]))), daysLeft(int(left))))
	case store.EventItemAnniversary:
		lines = append(lines, fmt.Sprintf("🎂 Bu gün %s%s — %s", ref, title,
			anniversaryTail(str(ev.Payload["field_name"]), str(ev.Payload["date"]), str(ev.Payload["on"]))))
	case "period.closed":
		line := fmt.Sprintf("📅 %s: %s bağlandı — %s tapşırıq tarixçəyə yazıldı, %s yeniləndi",
			escapeChat(str(ev.Payload["project_name"])), escapeChat(azMonth(str(ev.Payload["period"]))),
			count(ev.Payload["items"]), count(ev.Payload["changed"]))
		if f := count(ev.Payload["failed"]); f != "0" {
			line += fmt.Sprintf("; %s tapşırıq yenilənmədi, əl ilə yoxlayın", f)
		}
		lines = append(lines, line+" — "+who)
	case "period.close_failed":
		lines = append(lines, fmt.Sprintf("⚠️ Aylıq dövr bağlanmadı: %s", escapeChat(str(ev.Payload["error"]))))
	case store.EventApprovalRequested:
		lines = append(lines, fmt.Sprintf("🔏 %s %s%s üçün təsdiq istədi (%s/%s)", who, ref, title,
			count(ev.Payload["approvals"]), count(ev.Payload["min_approvals"])))
	case store.EventApprovalApproved:
		lines = append(lines, fmt.Sprintf("👍 %s %s%s tapşırığını təsdiqlədi (%s/%s)", who, ref, title,
			count(ev.Payload["approvals"]), count(ev.Payload["min_approvals"])))
	case store.EventApprovalRejected:
		lines = append(lines, fmt.Sprintf("⛔ %s %s%s tapşırığını rədd etdi: %s", who, ref, title, quote(str(ev.Payload["reason"]))))
	case store.EventApprovalCanceled:
		lines = append(lines, fmt.Sprintf("↩️ %s %s%s üçün təsdiq sorğusunu ləğv etdi", who, ref, title))
	case store.EventApprovalApplied:
		lines = append(lines, fmt.Sprintf("✅ %s%s təsdiqləndi və statusu dəyişdi — %s", ref, title, who))
	case store.EventApprovalInvalidated:
		lines = append(lines, fmt.Sprintf("♻️ %s %s%s tapşırığının təsdiqlənmiş məzmununu dəyişdi: təsdiq etibarsızdır, yenidən təsdiq lazımdır", who, ref, title))
	case store.EventApprovalOverdue:
		lines = append(lines, fmt.Sprintf("⏰ %s%s: təsdiq müddəti keçib (son gün %s, %s/%s)", ref, title,
			escapeChat(str(ev.Payload["due_on"])), count(ev.Payload["approvals"]), count(ev.Payload["min_approvals"])))
	default:
		subject := ref + title
		if subject == "" {
			subject = escapeChat(ev.EntityType)
		}
		lines = append(lines, fmt.Sprintf("ℹ️ %s: %s — %s", escapeChat(ev.Action), strings.TrimSpace(subject), who))
	}
	return truncate(strings.Join(lines, "\n"), maxChatText)
}

func (c ChatContext) itemUpdated(ev store.Event, ref, title, who string) []string {
	changes, _ := ev.Payload["changes"].(map[string]any)
	// The title as of this event, not as of delivery.
	if snap, ok := ev.Payload["snapshot"].(map[string]any); ok {
		if t, ok := snap["title"].(string); ok && t != "" {
			title = " " + quote(t)
		}
	}
	var lines, values, other []string
	keys := make([]string, 0, len(changes))
	for k := range changes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		ch, _ := changes[k].(map[string]any)
		switch k {
		case "status_id":
			from, to := c.status(ch["from"]), c.status(ch["to"])
			icon := "🔄"
			if id, ok := uuidOf(ch["to"]); ok && c.StatusCategories[id] == "done" {
				icon = "✅"
			}
			lines = append(lines, fmt.Sprintf("%s %s%s: %s → %s — %s", icon, ref, title, from, to, who))
		case "assignee_id":
			if id, ok := uuidOf(ch["to"]); ok {
				lines = append(lines, fmt.Sprintf("👤 %s%s: icraçı %s — %s", ref, title, c.user(id), who))
			} else {
				lines = append(lines, fmt.Sprintf("👤 %s%s: icraçı götürüldü — %s", ref, title, who))
			}
		case "title":
			other = append(other, "başlıq")
		case "description":
			other = append(other, "təsvir")
		default:
			key := strings.TrimPrefix(k, "fields.")
			def, ok := c.Fields[key]
			if !ok {
				other = append(other, escapeChat(key))
				continue
			}
			from, okFrom := fieldValue(def, ch["from"])
			to, okTo := fieldValue(def, ch["to"])
			if okFrom && okTo {
				values = append(values, fmt.Sprintf("%s: %s → %s", escapeChat(def.Name), from, to))
			} else {
				other = append(other, escapeChat(def.Name))
			}
		}
	}
	switch {
	case len(values) > 0:
		line := fmt.Sprintf("✏️ %s%s: %s", ref, title, strings.Join(values, "; "))
		if len(other) > 0 {
			line += fmt.Sprintf("; həmçinin %s", strings.Join(other, ", "))
		}
		lines = append(lines, line+" — "+who)
	case len(other) > 0:
		lines = append(lines, fmt.Sprintf("✏️ %s%s yeniləndi (%s) — %s", ref, title, strings.Join(other, ", "), who))
	}
	if len(lines) == 0 {
		lines = append(lines, fmt.Sprintf("✏️ %s%s yeniləndi — %s", ref, title, who))
	}
	return lines
}

// fieldValue renders a short field value for a chat line: choice labels,
// dates, numbers and yes/no. ok is false for types whose values stay out
// of chat (free text, money, users, links).
func fieldValue(def store.FieldDefinition, v any) (string, bool) {
	if v == nil {
		return "boş", true
	}
	label := func(id string) string {
		for _, ch := range def.Options.Choices {
			if ch.ID == id {
				return escapeChat(ch.Label)
			}
		}
		return "?"
	}
	switch def.Type {
	case store.FieldSelect:
		id, ok := v.(string)
		if !ok {
			return "", false
		}
		if id == "" {
			return "boş", true
		}
		return label(id), true
	case store.FieldMultiSelect:
		ids, ok := v.([]any)
		if !ok {
			return "", false
		}
		if len(ids) == 0 {
			return "boş", true
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			out = append(out, label(str(id)))
		}
		return strings.Join(out, ", "), true
	case store.FieldDate:
		d, ok := v.(string)
		if !ok {
			return "", false
		}
		return escapeChat(dotDate(d)), true
	case store.FieldNumber:
		f, ok := v.(float64)
		if !ok {
			return "", false
		}
		n := strconv.FormatFloat(f, 'f', -1, 64)
		if def.Options.Unit != "" {
			n += " " + escapeChat(def.Options.Unit)
		}
		return n, true
	case store.FieldBoolean:
		b, ok := v.(bool)
		if !ok {
			return "", false
		}
		if b {
			return "bəli", true
		}
		return "xeyr", true
	}
	return "", false
}

// overdueTail renders "3 gün gecikir (20.11.2026) — Bob Developer".
func overdueTail(p map[string]any) string {
	days, _ := p["days_overdue"].(float64)
	out := fmt.Sprintf("%d gün gecikir", int64(days))
	if d := azDate(str(p["due_date"])); d != "" {
		out += " (" + d + ")"
	}
	if n := str(p["assignee_name"]); n != "" {
		out += " — " + escapeChat(n)
	} else {
		out += " — icraçı yoxdur"
	}
	return out
}

// overdueDigest renders the daily digest: items due today, items due on the
// days off ahead (ADR-0068), then overdue
// items, stopping before the message limit and saying how many entries of
// each list were left out.
func (c ChatContext) overdueDigest(ev store.Event) string {
	var b strings.Builder
	todayTotal, _ := ev.Payload["today_total"].(float64)
	if today, _ := ev.Payload["today"].([]any); len(today) > 0 || todayTotal > 0 {
		c.digestSection(ev, &b, fmt.Sprintf("📅 Bu gün son tarix (%d):", max(int(todayTotal), len(today))),
			today, max(int(todayTotal), len(today)), todayTail, maxChatText/2)
	}
	aheadTotal, _ := ev.Payload["ahead_total"].(float64)
	if ahead, _ := ev.Payload["ahead"].([]any); len(ahead) > 0 || aheadTotal > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		c.digestSection(ev, &b, fmt.Sprintf("🗓️ İstirahət günündə son tarix (%d):", max(int(aheadTotal), len(ahead))),
			ahead, max(int(aheadTotal), len(ahead)), aheadTail, maxChatText*3/4)
	}
	entries, _ := ev.Payload["items"].([]any)
	total, _ := ev.Payload["total"].(float64)
	if shownTotal := max(int(total), len(entries)); shownTotal > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		c.digestSection(ev, &b, fmt.Sprintf("⚠️ Gecikmədə olanlar (%d):", shownTotal), entries, shownTotal, overdueTail, maxChatText)
	}
	return b.String()
}

// overdueDigestMail is the plain-text email of the daily digest: the same
// lists as the chat message, each entry with its link on the next line.
func overdueDigestMail(ev store.Event, publicURL string) (string, string) {
	c := ChatContext{PublicURL: publicURL}
	var b strings.Builder
	counts := []string{}
	section := func(heading, short, listKey, totalKey string, tail func(map[string]any) string) {
		entries, _ := ev.Payload[listKey].([]any)
		total, _ := ev.Payload[totalKey].(float64)
		n := max(int(total), len(entries))
		if n == 0 {
			return
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s (%d):\n", heading, n)
		shown := 0
		for _, x := range entries {
			it, ok := x.(map[string]any)
			if !ok {
				continue
			}
			line := "• " + str(it["key"])
			if t := str(it["title"]); t != "" {
				line += " " + t
			}
			b.WriteString(line + " — " + plainChat(tail(it)) + "\n")
			if u := c.digestURL(ev.WorkspaceSlug, it); u != "" {
				b.WriteString("  " + u + "\n")
			}
			shown++
		}
		if rest := n - shown; rest > 0 {
			fmt.Fprintf(&b, "…və daha %d\n", rest)
		}
		counts = append(counts, fmt.Sprintf("%s %d", short, n))
	}
	section("📅 Bu gün son tarix", "bu gün", "today", "today_total", todayTail)
	section("🗓️ İstirahət günündə son tarix", "istirahət günündə", "ahead", "ahead_total", aheadTail)
	section("⚠️ Gecikmədə olanlar", "gecikmədə", "items", "total", overdueTail)
	if b.Len() == 0 {
		return "", ""
	}
	b.WriteString("\n— Nebula")
	return "📋 Son tarixlər: " + strings.Join(counts, ", "), b.String()
}

// plainChat undoes escapeChat's markdown escapes for plain-text mail.
func plainChat(s string) string {
	return strings.NewReplacer("\\\\", "\\", "\\*", "*", "\\_", "_", "\\~", "~", "\\`", "`", "\\[", "[", "\\]", "]",
		"\\(", "(", "\\)", ")", "\\|", "|", "&lt;", "<", "&gt;", ">", "&amp;", "&", wordJoiner, "").Replace(s)
}

// digestSection appends a heading and its entries while b stays under limit.
func (c ChatContext) digestSection(ev store.Event, b *strings.Builder, heading string, entries []any, total int,
	tail func(map[string]any) string, limit int) {
	b.WriteString(heading)
	shown := 0
	for _, x := range entries {
		it, ok := x.(map[string]any)
		if !ok {
			continue
		}
		key := escapeChat(str(it["key"]))
		if u := c.digestURL(ev.WorkspaceSlug, it); u != "" {
			key = "<" + u + "|" + key + ">"
		}
		line := "\n• " + key
		if t := escapeChat(str(it["title"])); t != "" {
			line += " " + t
		}
		line += " — " + tail(it)
		// Reserve room for the "…və daha N" line.
		if b.Len()+len(line) > limit-40 {
			break
		}
		b.WriteString(line)
		shown++
	}
	if rest := total - shown; rest > 0 {
		fmt.Fprintf(b, "\n…və daha %d", rest)
	}
}

var azMonths = [...]string{"Yanvar", "Fevral", "Mart", "Aprel", "May", "İyun", "İyul", "Avqust", "Sentyabr", "Oktyabr", "Noyabr", "Dekabr"}

// azMonth renders "2026-11" as "Noyabr 2026"; anything else as it is.
func azMonth(period string) string {
	var y, m int
	if n, err := fmt.Sscanf(period, "%d-%d", &y, &m); err != nil || n != 2 || m < 1 || m > 12 {
		return period
	}
	return fmt.Sprintf("%s %d", azMonths[m-1], y)
}

// todayTail renders the assignee of an item due today.
func todayTail(p map[string]any) string {
	if n := str(p["assignee_name"]); n != "" {
		return escapeChat(n)
	}
	return "icraçı yoxdur"
}

// dateReminderTail renders "KASKO bitmə: 07.12.2026 (7 gün qalıb)" (ADR-0069).
func dateReminderTail(p map[string]any) string {
	left, _ := p["days_left"].(float64)
	return fmt.Sprintf("%s: %s (%s)", escapeChat(str(p["field_name"])), escapeChat(dotDate(str(p["date"]))), daysLeft(int(left)))
}

// flagReminderTail renders "aktivləşdirilməyib: SMS Radar, Portal" (ADR-0133).
func flagReminderTail(names string) string {
	return "aktivləşdirilməyib: " + escapeChat(names)
}

// daysLeft words a reminder's distance to its date; a renewal still open
// after the date (ADR-0071) counts the days past it.
func daysLeft(n int) string {
	switch {
	case n > 0:
		return fmt.Sprintf("%d gün qalıb", n)
	case n < 0:
		return fmt.Sprintf("%d gün keçib", -n)
	}
	return "bu gün"
}

// anniversaryTail: "Ad günü: 01.12.1980 (46 yaş)"; the age only for a
// plausible year.
func anniversaryTail(field, date, on string) string {
	tail := fmt.Sprintf("%s: %s", escapeChat(field), escapeChat(dotDate(date)))
	if age := yearsOn(date, on); age > 0 {
		tail += fmt.Sprintf(" (%d yaş)", age)
	}
	return tail
}

// yearsOn is the whole years from date to on (both YYYY-MM-DD); 0 when
// either is not a date or the result is not 1–130.
func yearsOn(date, on string) int {
	d, err1 := time.Parse(time.DateOnly, date)
	o, err2 := time.Parse(time.DateOnly, on)
	if err1 != nil || err2 != nil {
		return 0
	}
	n := o.Year() - d.Year()
	if n < 1 || n > 130 {
		return 0
	}
	return n
}

// anniversariesMail is the plain-text email of a day's yearly dates.
func anniversariesMail(items []store.Item, dates []string, field, on, wsSlug, publicURL string) (string, string) {
	subject := fmt.Sprintf("🎂 Bu gün: %s (%d)", field, len(items))
	if len(items) == 1 {
		subject = fmt.Sprintf("🎂 Bu gün: %s — %s %s", field, items[0].Key, items[0].Title)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — bu gün (%s):\n\n", field, dotDate(on))
	for i, it := range items {
		line := fmt.Sprintf("• %s %s — %s", it.Key, it.Title, dotDate(dates[i]))
		if age := yearsOn(dates[i], on); age > 0 {
			line += fmt.Sprintf(" (%d yaş)", age)
		}
		b.WriteString(line + "\n")
		project, num, _ := strings.Cut(it.Key, "-")
		if n, err := strconv.ParseInt(num, 10, 64); err == nil {
			if u := ItemURL(publicURL, wsSlug, store.ItemLabel{ProjectKey: project, Number: n}); u != "" {
				fmt.Fprintf(&b, "  %s\n", u)
			}
		}
	}
	b.WriteString("\n— Nebula")
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(subject), b.String()
}

// dotDate renders "2026-12-07" as "07.12.2026"; anything else as it is.
func dotDate(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02.01.2006")
}

type reminderLine struct {
	item store.Item
	line store.DateReminderLine
}

// dateRemindersMail is the plain-text email of a run's date reminders:
// one line per item with its date, days left and a link.
func dateRemindersMail(lines []reminderLine, wsSlug, publicURL string) (string, string) {
	subject := fmt.Sprintf("⏳ Tarix xatırlatmaları (%d)", len(lines))
	heading := "Tarix xatırlatmaları:"
	if lines[0].line.Kind == store.ReminderKindFlags {
		// A flag run (ADR-0133) has only flag lines.
		subject = fmt.Sprintf("⚠️ Aktivləşdirilməyib (%d)", len(lines))
		heading = "Aktivləşdirilməyib (hər gün, işarələnənə qədər):"
	}
	if len(lines) == 1 {
		l := lines[0]
		subject = fmt.Sprintf("⏳ %s: %s %s — %s", l.line.FieldName, l.item.Key, l.item.Title, dotDate(l.line.Date))
		if l.line.Kind == store.ReminderKindFlags {
			subject = fmt.Sprintf("⚠️ %s %s — aktivləşdirilməyib: %s", l.item.Key, l.item.Title, l.line.FieldName)
		}
	}
	var b strings.Builder
	b.WriteString(heading + "\n\n")
	for _, l := range lines {
		if l.line.Kind == store.ReminderKindFlags {
			fmt.Fprintf(&b, "• %s %s — aktivləşdirilməyib: %s\n", l.item.Key, l.item.Title, l.line.FieldName)
		} else {
			fmt.Fprintf(&b, "• %s %s — %s: %s (%s)\n", l.item.Key, l.item.Title, l.line.FieldName, dotDate(l.line.Date), daysLeft(l.line.DaysLeft))
		}
		project, num, _ := strings.Cut(l.item.Key, "-")
		if n, err := strconv.ParseInt(num, 10, 64); err == nil {
			if u := ItemURL(publicURL, wsSlug, store.ItemLabel{ProjectKey: project, Number: n}); u != "" {
				fmt.Fprintf(&b, "  %s\n", u)
			}
		}
	}
	b.WriteString("\n— Nebula")
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(subject), b.String()
}

// aheadTail renders the day and the assignee of an item due on a day off.
func aheadTail(p map[string]any) string {
	return azDay(str(p["due_date"])) + ", " + todayTail(p)
}

var azWeekdays = [...]string{"bazar", "bazar ertəsi", "çərşənbə axşamı", "çərşənbə", "cümə axşamı", "cümə", "şənbə"}
var azMonthsShort = [...]string{"yan", "fev", "mar", "apr", "may", "iyn", "iyl", "avq", "sen", "okt", "noy", "dek"}

// azDay renders "2026-11-29" as "29 noy, bazar"; anything else as it is.
func azDay(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return escapeChat(date)
	}
	return fmt.Sprintf("%d %s, %s", d.Day(), azMonthsShort[d.Month()-1], azWeekdays[d.Weekday()])
}

func (c ChatContext) digestURL(wsSlug string, it map[string]any) string {
	project, key := str(it["project"]), str(it["key"])
	n, err := strconv.ParseInt(strings.TrimPrefix(key, project+"-"), 10, 64)
	if project == "" || err != nil {
		return ""
	}
	return ItemURL(c.PublicURL, wsSlug, store.ItemLabel{ProjectKey: project, Number: n})
}

// azDate turns 2026-11-20 into 20.11.2026; anything else gives "".
func azDate(iso string) string {
	if len(iso) != 10 || iso[4] != '-' || iso[7] != '-' {
		return ""
	}
	for i, r := range iso {
		if i != 4 && i != 7 && (r < '0' || r > '9') {
			return ""
		}
	}
	return iso[8:10] + "." + iso[5:7] + "." + iso[0:4]
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// count formats a small JSON number (decoded as float64), "?" if absent.
func count(v any) string {
	f, ok := v.(float64)
	if !ok {
		return "?"
	}
	return strconv.Itoa(int(f))
}

// itemRef returns the (linked) item key and the quoted title, each with a
// leading space where needed so callers can concatenate them.
func (c ChatContext) itemRef() (ref, title string) {
	if c.Item == nil {
		return "", ""
	}
	ref = escapeChat(c.Item.Key)
	if c.ItemURL != "" {
		// Slack link syntax; Mattermost converts it to a markdown link. Escaped
		// user text contains no raw < > |, so only our own links match.
		ref = "<" + c.ItemURL + "|" + ref + ">"
	}
	if c.Item.Title != "" {
		title = " " + quote(c.Item.Title)
	}
	return ref, title
}

func actorLabel(ev store.Event, c ChatContext) string {
	switch {
	case c.Actor != "":
		// A delegate decided for an absent approver (ADR-0042): name both.
		if id, ok := uuidOf(ev.Payload["on_behalf_of"]); ok {
			return escapeChat(c.Actor) + " (" + c.user(id) + " adına)"
		}
		return escapeChat(c.Actor)
	case ev.Source == "automation":
		return "Avtomatlaşdırma"
	default:
		return "Sistem"
	}
}

func (c ChatContext) status(v any) string {
	if id, ok := uuidOf(v); ok {
		if n, ok := c.Statuses[id]; ok {
			return escapeChat(n)
		}
	}
	return "?"
}

func (c ChatContext) user(id uuid.UUID) string {
	if n, ok := c.Users[id]; ok {
		return escapeChat(n)
	}
	return "naməlum istifadəçi"
}

func (c ChatContext) names(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, ok := c.Users[id]; ok {
			out = append(out, escapeChat(n))
		}
	}
	return out
}

// expandMentions shows <@uuid> tokens as @Name. escapeChat (applied by quote)
// then defuses the @ so the chat server never pings anyone.
func (c ChatContext) expandMentions(s string) string {
	return store.MentionRe.ReplaceAllStringFunc(s, func(tok string) string {
		id, err := uuid.Parse(tok[2 : len(tok)-1])
		if n, ok := c.Users[id]; err == nil && ok {
			return "@" + n
		}
		return "@?"
	})
}

func quote(s string) string { return "\u201c" + escapeChat(s) + "\u201d" }

// wordJoiner is an invisible character that splits tokens chat servers parse.
const wordJoiner = "\u2060"

// escapeChat makes user-controlled text inert in Slack mrkdwn and Mattermost
// markdown:
//   - & < > become entities (Slack requires it); a word joiner after "&lt;"
//     keeps <!channel>, <!here>, <@U123> and <url|text> from being recognised
//     even by a server that decodes entities before parsing them;
//   - "@" is followed by a word joiner: no @channel, @all, @here or @user;
//   - markdown punctuation that builds links or formatting ([ ] ( ) * _ ~ ` | \)
//     is backslash-escaped (Mattermost honours this; Slack shows the backslash);
//   - control and bidi-override characters and newlines become spaces, so user
//     text can neither start a new block nor visually reorder the message.
func escapeChat(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 16)
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;" + wordJoiner)
		case r == '>':
			b.WriteString("&gt;")
		case r == '@':
			b.WriteString("@" + wordJoiner)
		case strings.ContainsRune("[]()*_~`|\\", r):
			b.WriteByte('\\')
			b.WriteRune(r)
		case unicode.IsControl(r) || isBidiControl(r) || r == '\u2028' || r == '\u2029':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func isBidiControl(r rune) bool {
	return (r >= '\u202A' && r <= '\u202E') || (r >= '\u2066' && r <= '\u2069') || r == '\u200E' || r == '\u200F' || r == '\u061C'
}

func uuidOf(v any) (uuid.UUID, bool) {
	s, ok := v.(string)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(s)
	return id, err == nil
}

func uuids(v any) []uuid.UUID {
	list, _ := v.([]any)
	var out []uuid.UUID
	for _, x := range list {
		if id, ok := uuidOf(x); ok {
			out = append(out, id)
		}
	}
	return out
}

// ItemURL links to an item in the web UI: <base>/w/<ws>/p/<project>?item=<n>.
func ItemURL(base, wsSlug string, l store.ItemLabel) string {
	if base == "" || wsSlug == "" || l.ProjectKey == "" {
		return ""
	}
	u := base + "/w/" + url.PathEscape(wsSlug) + "/p/" + url.PathEscape(l.ProjectKey) + "?item=" + strconv.FormatInt(l.Number, 10)
	// Keep the link a single token for both link syntaxes.
	return strings.NewReplacer("|", "%7C", "<", "%3C", ">", "%3E", "(", "%28", ")", "%29", " ", "%20").Replace(u)
}

// chatContext loads names for ev. Lookup errors are returned so delivery is
// retried rather than sending a message full of question marks.
func (e *Engine) chatContext(ctx context.Context, ev store.Event) (ChatContext, error) {
	c := ChatContext{PublicURL: e.PublicURL}
	var users, statuses []uuid.UUID
	if ev.ActorID != nil {
		users = append(users, *ev.ActorID)
	}
	if changes, ok := ev.Payload["changes"].(map[string]any); ok {
		if ch, ok := changes["status_id"].(map[string]any); ok {
			for _, v := range []any{ch["from"], ch["to"]} {
				if id, ok := uuidOf(v); ok {
					statuses = append(statuses, id)
				}
			}
		}
		if ch, ok := changes["assignee_id"].(map[string]any); ok {
			if id, ok := uuidOf(ch["to"]); ok {
				users = append(users, id)
			}
		}
	}
	users = append(users, uuids(ev.Payload["mentions"])...)
	if changes, ok := ev.Payload["changes"].(map[string]any); ok && ev.Action == "item.updated" {
		changed := map[string]bool{}
		for k := range changes {
			if key, ok := strings.CutPrefix(k, "fields."); ok {
				changed[key] = true
			}
		}
		if len(changed) > 0 {
			defs, err := e.Store.ListFields(ctx, ev.WorkspaceID)
			if err != nil {
				return c, err
			}
			c.Fields = map[string]store.FieldDefinition{}
			for _, d := range defs {
				if changed[d.Key] {
					c.Fields[d.Key] = d
				}
			}
		}
	}
	if isApprovalEvent(ev.Action) {
		for _, k := range []string{"requested_by", "on_behalf_of"} {
			if id, ok := uuidOf(ev.Payload[k]); ok {
				users = append(users, id)
			}
		}
		for _, k := range []string{"from_status_id", "to_status_id"} {
			if id, ok := uuidOf(ev.Payload[k]); ok {
				statuses = append(statuses, id)
			}
		}
	}
	if ex, ok := ev.Payload["excerpt"].(string); ok {
		for _, m := range store.MentionRe.FindAllStringSubmatch(ex, 20) {
			if id, err := uuid.Parse(m[1]); err == nil {
				users = append(users, id)
			}
		}
	}

	var err error
	if c.Users, err = e.Store.DisplayNames(ctx, users); err != nil {
		return c, err
	}
	if c.Statuses, err = e.Store.StatusNames(ctx, ev.WorkspaceID, statuses); err != nil {
		return c, err
	}
	if c.StatusCategories, err = e.Store.StatusCategories(ctx, ev.WorkspaceID, statuses); err != nil {
		return c, err
	}
	if ev.ActorID != nil {
		c.Actor = c.Users[*ev.ActorID]
	}
	if ev.Action == store.EventApprovalRequested || ev.Action == store.EventApprovalOverdue {
		if id, ok := uuidOf(ev.Payload["request_id"]); ok {
			if c.Approvers, c.ApproversTotal, err = e.Store.PendingApprovers(ctx, ev.WorkspaceID, id, maxChatApprovers); err != nil {
				return c, err
			}
			// Delegates of absent approvers can decide too (ADR-0042).
			delegates, err := e.Store.PendingDelegates(ctx, ev.WorkspaceID, id, maxChatApprovers)
			if err != nil {
				return c, err
			}
			c.Approvers, c.ApproversTotal = withDelegates(c.Approvers, c.ApproversTotal, delegates)
		}
	}
	if ev.EntityType == "item" {
		l, err := e.Store.ItemLabelByID(ctx, ev.WorkspaceID, ev.EntityID)
		switch {
		case err == nil:
			c.Item = &l
			if ev.Action != "item.deleted" {
				c.ItemURL = ItemURL(e.PublicURL, ev.WorkspaceSlug, l)
			}
		case !errors.Is(err, store.ErrNotFound):
			return c, err
		}
	}
	return c, nil
}
