package engine

import (
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/store"
)

func TestMemberRequestMail(t *testing.T) {
	subject, body := memberRequestMail(store.MemberRequestMail{SenderName: "Ann\r\nBcc: x@evil.test", Body: "Status?\nLine two"},
		"https://nebula.test/requests/m/1")
	if strings.ContainsAny(subject, "\r\n") || subject != "📨 Yeni tələb: Ann  Bcc: x@evil.test" {
		t.Fatalf("subject: %q", subject)
	}
	for _, want := range []string{"sizə tələb göndərdi", "Status?\nLine two", "https://nebula.test/requests/m/1", "— Nebula"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if _, body := memberRequestMail(store.MemberRequestMail{SenderName: "Ann", Body: "x"}, ""); strings.Contains(body, "açın") {
		t.Errorf("no link, no call to open it:\n%s", body)
	}
}
