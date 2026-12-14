package core

import (
	"fmt"
	"testing"

	"github.com/gotd/td/tg"
)

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xffff {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func TestResolveTGMentions(t *testing.T) {
	users := map[int64]*tg.User{
		42: {ID: 42, Username: "fachri"},
		43: {ID: 43, FirstName: "Sari", LastName: "Wijaya"},
	}
	manager := &tgManager{}

	text := "Hai 😀 "
	entities := make([]tg.MessageEntityClass, 0, 3)
	addMention := func(token string, userID int64, asURL bool) {
		start := utf16Len(text)
		text += token
		if asURL {
			entities = append(entities, &tg.MessageEntityTextURL{
				Offset: start,
				Length: utf16Len(token),
				URL:    fmt.Sprintf("tg://user?id=%d", userID),
			})
			return
		}
		entities = append(entities, &tg.MessageEntityMentionName{
			Offset: start,
			Length: utf16Len(token),
			UserID: userID,
		})
	}

	addMention("@42", 42, false)
	text += " dan "
	addMention("@43", 43, true)
	text += " plus "
	addMention("@999", 999, false)

	got := manager.resolveTGMentions(text, entities, users)
	want := "Hai 😀 @fachri dan @Sari Wijaya plus @999"
	if got != want {
		t.Fatalf("resolveTGMentions() = %q, want %q", got, want)
	}
}

func TestUTF16ToRuneIndex(t *testing.T) {
	runes := []rune("😀a")
	cases := []struct {
		units int
		want  int
	}{
		{0, 0},
		{2, 1},
		{3, 2},
		{9, 2},
	}
	for _, tc := range cases {
		if got := utf16ToRuneIndex(runes, tc.units); got != tc.want {
			t.Fatalf("utf16ToRuneIndex(%d) = %d, want %d", tc.units, got, tc.want)
		}
	}
}

func TestApplyWAMentions(t *testing.T) {
	text := "Hai 😀 "
	firstOffset := utf16Len(text)
	text += "@Sari"
	text += " dan "
	secondOffset := utf16Len(text)
	text += "@Budi"

	got, jids := applyWAMentions(text, []Mention{
		{ID: "6281@s.whatsapp.net", Offset: firstOffset, Length: utf16Len("@Sari")},
		{ID: "6282@s.whatsapp.net", Offset: secondOffset, Length: utf16Len("@Budi")},
	})
	want := "Hai 😀 @6281 dan @6282"
	if got != want {
		t.Fatalf("applyWAMentions() = %q, want %q", got, want)
	}
	if len(jids) != 2 || jids[0] != "6281@s.whatsapp.net" || jids[1] != "6282@s.whatsapp.net" {
		t.Fatalf("applyWAMentions() jids = %v", jids)
	}
}
