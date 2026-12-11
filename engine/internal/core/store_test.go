package core

import (
	"context"
	"fmt"
	"testing"

	"github.com/gotd/td/telegram/updates"
)

func TestParseChatIDAndLegacyNormalization(t *testing.T) {
	valid := []struct {
		raw     string
		network string
		canon   string
		tgKind  TGPeerKind
		tgID    int64
	}{
		{"wa:15551234567@s.whatsapp.net", NetworkWhatsApp, "wa:15551234567@s.whatsapp.net", "", 0},
		{"wa:120363000000@g.us", NetworkWhatsApp, "wa:120363000000@g.us", "", 0},
		{"wa:99887766@lid", NetworkWhatsApp, "wa:99887766@lid", "", 0},
		{"wa:15551234567:2@s.whatsapp.net", NetworkWhatsApp, "wa:15551234567@s.whatsapp.net", "", 0},
		{"tg:user:42", NetworkTelegram, "tg:user:42", TGPeerUser, 42},
		{"tg:chat:100", NetworkTelegram, "tg:chat:100", TGPeerChat, 100},
		{"tg:channel:2001", NetworkTelegram, "tg:channel:2001", TGPeerChannel, 2001},
	}
	for _, tc := range valid {
		p, err := ParseChatID(tc.raw)
		if err != nil {
			t.Fatalf("ParseChatID(%q) failed: %v", tc.raw, err)
		}
		if p.Network != tc.network || p.Raw != tc.canon || p.TGKind != tc.tgKind || p.TGPeerID != tc.tgID {
			t.Fatalf("ParseChatID(%q) = %+v, want network=%s canon=%s tgKind=%s tgID=%d", tc.raw, p, tc.network, tc.canon, tc.tgKind, tc.tgID)
		}
	}

	invalid := []string{
		"",
		"15551234567@s.whatsapp.net",
		"wa:",
		"wa:bad",
		"tg:",
		"tg:user:",
		"tg:user:0",
		"tg:user:abc",
		"tg:supergroup:123",
		"tg:user:123:9999",
		"signal:123",
	}
	for _, raw := range invalid {
		if _, err := ParseChatID(raw); err == nil {
			t.Fatalf("expected error for ParseChatID(%q)", raw)
		}
	}

	norm, hash, err := NormalizeLegacyChatID(NetworkTelegram, "user:77:8899")
	if err != nil || norm != "tg:user:77" || hash != 8899 {
		t.Fatalf("NormalizeLegacyChatID got (%q, %d, %v)", norm, hash, err)
	}
	normWA, _, err := NormalizeLegacyChatID(NetworkWhatsApp, "123@s.whatsapp.net")
	if err != nil || normWA != "wa:123@s.whatsapp.net" {
		t.Fatalf("NormalizeLegacyChatID WA got (%q, %v)", normWA, err)
	}
}

func TestStoreChatsMessagesPaginationAndSearch(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	pinned := true
	unpinned := false
	hasAvatar := true
	if err := st.UpsertChatFromSync(ChatSyncUpdate{
		ID: "wa:111@s.whatsapp.net", Network: NetworkWhatsApp, Name: "Alice", HasAvatar: &hasAvatar, IsPinned: &unpinned,
	}); err != nil {
		t.Fatalf("UpsertChat Alice: %v", err)
	}
	if err := st.UpsertChatFromSync(ChatSyncUpdate{
		ID: "tg:user:222", Network: NetworkTelegram, Name: "Bob", HasAvatar: &hasAvatar, IsPinned: &pinned,
	}); err != nil {
		t.Fatalf("UpsertChat Bob: %v", err)
	}

	for i := 1; i <= 5; i++ {
		_, err := st.UpsertMessage(StoredMessage{
			Message: Message{
				ID:         fmt.Sprintf("m%d", i),
				ChatID:     "wa:111@s.whatsapp.net",
				SenderID:   "111@s.whatsapp.net",
				SenderName: "Alice",
				TS:         int64(1000 * i),
				Kind:       "text",
				Text:       fmt.Sprintf("alpha message number %d", i),
			},
			SortOrder: int64(i),
		}, true, false)
		if err != nil {
			t.Fatalf("UpsertMessage %d: %v", i, err)
		}
	}

	_, err = st.UpsertMessage(StoredMessage{
		Message: Message{
			ID:         "10",
			ChatID:     "tg:user:222",
			SenderID:   "222",
			SenderName: "Bob",
			TS:         2000,
			Kind:       "text",
			Text:       "hello-world special query",
		},
		SortOrder: 10,
	}, true, false)
	if err != nil {
		t.Fatalf("UpsertMessage Bob: %v", err)
	}

	chats, err := st.ListChats()
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	if len(chats) != 2 {
		t.Fatalf("expected 2 chats, got %d", len(chats))
	}
	if chats[0].ID != "tg:user:222" || !chats[0].IsPinned {
		t.Fatalf("expected pinned chat first, got %+v", chats[0])
	}
	if chats[1].ID != "wa:111@s.whatsapp.net" || chats[1].UnreadCount != 5 || chats[1].LastMessageID != "m5" {
		t.Fatalf("unexpected second chat: %+v", chats[1])
	}

	latest, err := st.GetMessages("wa:111@s.whatsapp.net", "", 2)
	if err != nil {
		t.Fatalf("GetMessages latest: %v", err)
	}
	if len(latest) != 2 || latest[0].ID != "m4" || latest[1].ID != "m5" {
		t.Fatalf("expected [m4 m5], got %+v", latest)
	}

	page2, err := st.GetMessages("wa:111@s.whatsapp.net", "m4", 2)
	if err != nil {
		t.Fatalf("GetMessages page2: %v", err)
	}
	if len(page2) != 2 || page2[0].ID != "m2" || page2[1].ID != "m3" {
		t.Fatalf("expected [m2 m3], got %+v", page2)
	}

	page3, err := st.GetMessages("wa:111@s.whatsapp.net", "m2", 2)
	if err != nil {
		t.Fatalf("GetMessages page3: %v", err)
	}
	if len(page3) != 1 || page3[0].ID != "m1" {
		t.Fatalf("expected [m1], got %+v", page3)
	}

	hits, err := st.SearchMessages("alpha", 10)
	if err != nil {
		t.Fatalf("SearchMessages alpha: %v", err)
	}
	if len(hits) != 5 || hits[0].Message.ID != "m5" || hits[4].Message.ID != "m1" {
		t.Fatalf("expected 5 hits newest first, got %+v", hits)
	}

	specialHits, err := st.SearchMessages("hello-world", 10)
	if err != nil {
		t.Fatalf("SearchMessages special: %v", err)
	}
	if len(specialHits) != 1 || specialHits[0].ChatID != "tg:user:222" {
		t.Fatalf("expected 1 special hit, got %+v", specialHits)
	}

	if _, err := st.SearchMessages("--- !!!", 10); err != nil {
		t.Fatalf("punctuation search should not fail: %v", err)
	}

	if changed, err := st.EditMessage("wa:111@s.whatsapp.net", "m5", "updated omega text"); err != nil || !changed {
		t.Fatalf("EditMessage: changed=%v err=%v", changed, err)
	}
	omegaHits, err := st.SearchMessages("omega", 10)
	if err != nil || len(omegaHits) != 1 || !omegaHits[0].Message.Edited {
		t.Fatalf("expected edited message in search, got %+v (err=%v)", omegaHits, err)
	}

	if err := st.SetWAReaction("wa:111@s.whatsapp.net", "m5", "111@s.whatsapp.net", "🔥", false); err != nil {
		t.Fatalf("SetWAReaction: %v", err)
	}
	if err := st.SetWAReaction("wa:111@s.whatsapp.net", "m5", "me@s.whatsapp.net", "🔥", true); err != nil {
		t.Fatalf("SetWAReaction mine: %v", err)
	}
	msg5, ok, err := st.GetMessage("wa:111@s.whatsapp.net", "m5")
	if err != nil || !ok || len(msg5.Reactions) != 1 || msg5.Reactions[0].Count != 2 || !msg5.Reactions[0].Mine {
		t.Fatalf("expected aggregated reaction count=2 mine=true, got %+v (err=%v)", msg5.Reactions, err)
	}

	if changed, err := st.DeleteMessage("wa:111@s.whatsapp.net", "m5"); err != nil || !changed {
		t.Fatalf("DeleteMessage: changed=%v err=%v", changed, err)
	}
	omegaAfterDel, err := st.SearchMessages("omega", 10)
	if err != nil || len(omegaAfterDel) != 0 {
		t.Fatalf("deleted message should leave FTS index, got %+v (err=%v)", omegaAfterDel, err)
	}
}

func TestStoreMergeWAChatAndTGStatePersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	_, err = st.UpsertMessage(StoredMessage{
		Message: Message{
			ID: "lid1", ChatID: "wa:999@lid", SenderID: "999@lid", SenderName: "Carol", TS: 1000, Kind: "text", Text: "from lid",
		},
	}, true, false)
	if err != nil {
		t.Fatalf("UpsertMessage lid: %v", err)
	}
	_, err = st.UpsertMessage(StoredMessage{
		Message: Message{
			ID: "pn1", ChatID: "wa:15550001111@s.whatsapp.net", SenderID: "15550001111@s.whatsapp.net", SenderName: "Carol", TS: 2000, Kind: "text", Text: "from pn",
		},
	}, true, false)
	if err != nil {
		t.Fatalf("UpsertMessage pn: %v", err)
	}

	merged, err := st.MergeWAChat("wa:999@lid", "wa:15550001111@s.whatsapp.net")
	if err != nil || !merged {
		t.Fatalf("MergeWAChat failed: merged=%v err=%v", merged, err)
	}
	if _, ok, _ := st.GetChat("wa:999@lid"); ok {
		t.Fatal("old LID chat should have been deleted after merge")
	}
	msgs, err := st.GetMessages("wa:15550001111@s.whatsapp.net", "", 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("expected 2 merged messages, got %d (err=%v)", len(msgs), err)
	}

	ctx := context.Background()
	if err := st.SetState(ctx, 42, updates.State{Pts: 10, Qts: 2, Date: 1700000000, Seq: 5}); err != nil {
		t.Fatalf("SetState: %v", err)
	}
	if err := st.SetChannelPts(ctx, 42, 777, 99); err != nil {
		t.Fatalf("SetChannelPts: %v", err)
	}
	if err := st.SetChannelAccessHash(ctx, 42, 777, 123456789); err != nil {
		t.Fatalf("SetChannelAccessHash: %v", err)
	}
	_ = st.Close()

	st2, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st2.Close()

	gotState, found, err := st2.GetState(ctx, 42)
	if err != nil || !found || gotState.Pts != 10 || gotState.Seq != 5 {
		t.Fatalf("expected persisted tg state, got %+v found=%v err=%v", gotState, found, err)
	}
	pts, found, err := st2.GetChannelPts(ctx, 42, 777)
	if err != nil || !found || pts != 99 {
		t.Fatalf("expected persisted channel pts=99, got %d found=%v err=%v", pts, found, err)
	}
	hash, found, err := st2.GetChannelAccessHash(ctx, 42, 777)
	if err != nil || !found || hash != 123456789 {
		t.Fatalf("expected persisted access hash, got %d found=%v err=%v", hash, found, err)
	}
}
