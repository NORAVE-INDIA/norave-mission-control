package board

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// A card's link stays inside Mission Control: a path, or the path of a pasted address; never another site or the API.
func TestCleanLink(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"/purchase-orders?po=1", "/purchase-orders?po=1", true},
		{"/vendors?vendor=2#licences", "/vendors?vendor=2#licences", true},
		{"https://www.example.com/steal", "", false},
		{"http://localhost:3200/board", "", false},
		{"/\\evil.example", "", false},
		{"//evil.example/x", "", false},
		{"javascript:alert(1)", "", false},
		{"orders", "", false},
		{"/v1/board", "", false},
		{"ftp://example.com/x", "", false},
		{"/" + strings.Repeat("a", 300), "", false},
	} {
		got, ok := cleanLink(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("cleanLink(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestClean(t *testing.T) {
	out, due, bad := clean(Input{Title: "  Call   the  tannery ", Note: " ask about the 34s ", DueOn: "2026-12-10"})
	if len(bad) != 0 || out.Title != "Call the tannery" || out.Note != "ask about the 34s" || out.Lane != LaneTodo || !due.Valid {
		t.Errorf("a tidy card: %+v %v %v", out, due, bad)
	}
	_, _, bad = clean(Input{Title: " ", Lane: "later", ForID: "someone", DueOn: "tomorrow", Link: "javascript:alert(1)"})
	for _, f := range []string{"title", "lane", "for_id", "due_on", "link"} {
		if bad[f] == "" {
			t.Errorf("%s should be refused: %v", f, bad)
		}
	}
	if _, _, bad = clean(Input{Title: strings.Repeat("x", 141)}); bad["title"] == "" {
		t.Error("a title over 140 letters is refused")
	}
}

// Who changes a card: its maker, the person it is for, owners and admins; never a viewer.
func TestMayChange(t *testing.T) {
	maker, forID, other := "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "33333333-3333-3333-3333-333333333333"
	for _, c := range []struct {
		a    Actor
		want bool
	}{
		{Actor{ID: maker, Role: auth.RoleEditor}, true},
		{Actor{ID: forID, Role: auth.RoleOperations}, true},
		{Actor{ID: other, Role: auth.RoleFinance}, false},
		{Actor{ID: other, Role: auth.RoleOwner}, true},
		{Actor{ID: other, Role: auth.RoleAdmin}, true},
		{Actor{ID: maker, Role: auth.RoleViewer}, false},
	} {
		if got := mayChange(c.a, maker, forID); got != c.want {
			t.Errorf("%s: %v, want %v", c.a.Role, got, c.want)
		}
	}
}
