package core

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestResolveTGMentions(t *testing.T) {
	users := map[int64]*tg.User{
		42: {ID: 42, Username: "fachri"},
		43: {ID: 43, FirstName: "Sari", LastName: "Wijaya"},
	}
	manager := &tgManager{}

	text := "Hai 😀 "
	entities := make([]tg.MessageEntityClass, 0, 3)
	addMention := func(token string, userID int64, asURL bool) {
		start := utf16Length(text)
		text += token
		if asURL {
			entities = append(entities, &tg.MessageEntityTextURL{
				Offset: start,
				Length: utf16Length(token),
				URL:    fmt.Sprintf("tg://user?id=%d", userID),
			})
			return
		}
		entities = append(entities, &tg.MessageEntityMentionName{
			Offset: start,
			Length: utf16Length(token),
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
	firstOffset := utf16Length(text)
	text += "@Sari"
	text += " dan "
	secondOffset := utf16Length(text)
	text += "@Budi"

	got, jids := applyWAMentions(text, []Mention{
		{ID: "6281234567890@s.whatsapp.net", Offset: firstOffset, Length: utf16Length("@Sari")},
		{ID: "6282@s.whatsapp.net", Offset: secondOffset, Length: utf16Length("@Budi")},
	})
	want := "Hai 😀 @6281234567890 dan @6282"
	if got != want {
		t.Fatalf("applyWAMentions() = %q, want %q", got, want)
	}
	if len(jids) != 2 || jids[0] != "6281234567890@s.whatsapp.net" || jids[1] != "6282@s.whatsapp.net" {
		t.Fatalf("applyWAMentions() jids = %v", jids)
	}
}

func TestRepairTelegramMentions(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	if err := store.UpsertChatFromSync(ChatSyncUpdate{
		ID:      "tg:user:222",
		Network: NetworkTelegram,
		Name:    "Project Group",
	}); err != nil {
		t.Fatalf("UpsertChatFromSync: %v", err)
	}
	if err := store.UpsertTGPeer(TGPeerUser, 269797078089820, 1, "Fachrizal", 0, 0, false); err != nil {
		t.Fatalf("UpsertTGPeer 42: %v", err)
	}
	if err := store.UpsertTGPeer(TGPeerUser, 147429097734158, 1, "@fachri", 0, 0, false); err != nil {
		t.Fatalf("UpsertTGPeer 43: %v", err)
	}
	if _, err := store.UpsertMessage(StoredMessage{
		Message: Message{
			ID:         "1",
			ChatID:     "tg:user:222",
			SenderID:   "222",
			SenderName: "Sender",
			TS:         1,
			Kind:       "text",
			Text:       "Peserta: @269797078089820 dan @147429097734158 plus @99999",
		},
		SortOrder: 1,
	}, false, false); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}

	changed, err := store.RepairTelegramMentions()
	if err != nil {
		t.Fatalf("RepairTelegramMentions: %v", err)
	}
	if changed != 1 {
		t.Fatalf("RepairTelegramMentions changed = %d, want 1", changed)
	}
	msg, ok, err := store.GetMessage("tg:user:222", "1")
	if err != nil || !ok {
		t.Fatalf("GetMessage: ok=%v err=%v", ok, err)
	}
	want := "Peserta: @Fachrizal dan @fachri plus @99999"
	if msg.Text != want {
		t.Fatalf("message text = %q, want %q", msg.Text, want)
	}
}

func TestRepairWhatsAppMentions(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	if err := store.UpsertChatFromSync(ChatSyncUpdate{
		ID:      "wa:120363000000@g.us",
		Network: NetworkWhatsApp,
		Name:    "Project Group",
	}); err != nil {
		t.Fatalf("UpsertChatFromSync: %v", err)
	}
	if _, err := store.UpsertMessage(StoredMessage{
		Message: Message{
			ID:         "a1",
			ChatID:     "wa:120363000000@g.us",
			SenderID:   "6281234567890@s.whatsapp.net",
			SenderName: "Sari",
			TS:         1,
			Kind:       "text",
			Text:       "hello",
		},
		SortOrder: 1,
	}, false, false); err != nil {
		t.Fatalf("UpsertMessage sender: %v", err)
	}
	if _, err := store.UpsertMessage(StoredMessage{
		Message: Message{
			ID:         "a2",
			ChatID:     "wa:120363000000@g.us",
			SenderID:   "6282@s.whatsapp.net",
			SenderName: "Budi",
			TS:         2,
			Kind:       "text",
			Text:       "Peserta: @6281234567890 dan @99999",
		},
		SortOrder: 2,
	}, false, false); err != nil {
		t.Fatalf("UpsertMessage mention: %v", err)
	}

	changed, err := store.RepairWhatsAppMentions()
	if err != nil {
		t.Fatalf("RepairWhatsAppMentions: %v", err)
	}
	if changed != 1 {
		t.Fatalf("RepairWhatsAppMentions changed = %d, want 1", changed)
	}
	msg, ok, err := store.GetMessage("wa:120363000000@g.us", "a2")
	if err != nil || !ok {
		t.Fatalf("GetMessage: ok=%v err=%v", ok, err)
	}
	want := "Peserta: @Sari dan @99999"
	if msg.Text != want {
		t.Fatalf("message text = %q, want %q", msg.Text, want)
	}
}

func TestCleanWAName(t *testing.T) {
	cases := map[string]string{
		"Sari":                   "Sari",
		"-":                      "",
		"~":                      "",
		"6283@s.whatsapp.net":    "",
		"6283:12@s.whatsapp.net": "",
		"   ":                    "",
	}
	for input, want := range cases {
		if got := cleanWAName(input); got != want {
			t.Fatalf("cleanWAName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolveTGMentionsAppendsTextLinks(t *testing.T) {
	link := func(text, span, url string) *tg.MessageEntityTextURL {
		idx := strings.Index(text, span)
		return &tg.MessageEntityTextURL{Offset: utf16Length(text[:idx]), Length: utf16Length(span), URL: url}
	}
	cases := []struct {
		name     string
		text     string
		entities func(string) []tg.MessageEntityClass
		want     string
	}{
		{"ascii", "read docs now", func(s string) []tg.MessageEntityClass {
			return []tg.MessageEntityClass{link(s, "docs", "https://example.com/d")}
		}, "read docs (https://example.com/d) now"},
		{"after emoji", "😀 see here ok", func(s string) []tg.MessageEntityClass {
			return []tg.MessageEntityClass{link(s, "here", "http://a.io")}
		}, "😀 see here (http://a.io) ok"},
		{"same as span", "https://a.io", func(s string) []tg.MessageEntityClass {
			return []tg.MessageEntityClass{link(s, "https://a.io", "https://a.io")}
		}, "https://a.io"},
		{"user link skipped", "ping Sari", func(s string) []tg.MessageEntityClass {
			return []tg.MessageEntityClass{link(s, "Sari", "tg://user?id=43")}
		}, "ping Sari"},
		{"multiple", "a 😀 one two", func(s string) []tg.MessageEntityClass {
			return []tg.MessageEntityClass{link(s, "one", "https://1.io"), link(s, "two", "https://2.io")}
		}, "a 😀 one (https://1.io) two (https://2.io)"},
	}
	for _, tc := range cases {
		if got := (&tgManager{}).resolveTGMentions(tc.text, tc.entities(tc.text), nil); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveTGMentionsKeepsOffsetsWithLinks(t *testing.T) {
	users := map[int64]*tg.User{42: {ID: 42, Username: "fachri"}}
	manager := &tgManager{}
	text := "see docs and Fachri"
	entities := []tg.MessageEntityClass{
		&tg.MessageEntityTextURL{Offset: 4, Length: 4, URL: "https://a.io"},
		&tg.MessageEntityMentionName{Offset: 13, Length: 6, UserID: 42},
	}
	want := "see docs (https://a.io) and @fachri"
	if got := manager.resolveTGMentions(text, entities, users); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
