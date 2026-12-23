package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/telegram/updates"
	"go.mau.fi/whatsmeow/types"
)

func TestParseChatIDAndLegacyNormalization(t *testing.T) {
	valid := []struct {
		raw       string
		network   string
		canon     string
		waAccount string
		tgKind    TGPeerKind
		tgID      int64
	}{
		{"wa:wa1:15551234567@s.whatsapp.net", NetworkWhatsApp, "wa:wa1:15551234567@s.whatsapp.net", "wa1", "", 0},
		{"wa:wa1:120363000000@g.us", NetworkWhatsApp, "wa:wa1:120363000000@g.us", "wa1", "", 0},
		{"wa:wa1:99887766@lid", NetworkWhatsApp, "wa:wa1:99887766@lid", "wa1", "", 0},
		{"wa:wa1:15551234567:2@s.whatsapp.net", NetworkWhatsApp, "wa:wa1:15551234567@s.whatsapp.net", "wa1", "", 0},
		{"wa:wa12:15551234567@s.whatsapp.net", NetworkWhatsApp, "wa:wa12:15551234567@s.whatsapp.net", "wa12", "", 0},
		{"tg:user:42", NetworkTelegram, "tg:user:42", "", TGPeerUser, 42},
		{"tg:chat:100", NetworkTelegram, "tg:chat:100", "", TGPeerChat, 100},
		{"tg:channel:2001", NetworkTelegram, "tg:channel:2001", "", TGPeerChannel, 2001},
	}
	for _, tc := range valid {
		p, err := ParseChatID(tc.raw)
		if err != nil {
			t.Fatalf("ParseChatID(%q) failed: %v", tc.raw, err)
		}
		if p.Network != tc.network || p.Raw != tc.canon || p.WAAccount != tc.waAccount || p.TGKind != tc.tgKind || p.TGPeerID != tc.tgID {
			t.Fatalf("ParseChatID(%q) = %+v, want network=%s canon=%s waAccount=%s tgKind=%s tgID=%d", tc.raw, p, tc.network, tc.canon, tc.waAccount, tc.tgKind, tc.tgID)
		}
	}

	invalid := []string{
		"",
		"15551234567@s.whatsapp.net",
		"wa:",
		"wa:bad",
		"wa:15551234567@s.whatsapp.net",
		"wa:120363000000@g.us",
		"wa:WA1:15551234567@s.whatsapp.net",
		"wa::15551234567@s.whatsapp.net",
		"wa:wa-1:15551234567@s.whatsapp.net",
		"wa:wa1:",
		"wa:abcdefghijklmnopqrstuvwxyz1234567:15551234567@s.whatsapp.net",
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
	if err != nil || normWA != "wa:wa1:123@s.whatsapp.net" {
		t.Fatalf("NormalizeLegacyChatID WA got (%q, %v)", normWA, err)
	}
	normLegacy, _, err := NormalizeLegacyChatID("", "wa:123@s.whatsapp.net")
	if err != nil || normLegacy != "wa:wa1:123@s.whatsapp.net" {
		t.Fatalf("NormalizeLegacyChatID legacy WA got (%q, %v)", normLegacy, err)
	}
	normScoped, _, err := NormalizeLegacyChatID(NetworkWhatsApp, "wa:wa2:123@s.whatsapp.net")
	if err != nil || normScoped != "wa:wa2:123@s.whatsapp.net" {
		t.Fatalf("NormalizeLegacyChatID scoped WA got (%q, %v)", normScoped, err)
	}
}

func TestWAChatIDRoundTrip(t *testing.T) {
	jid, err := types.ParseJID("15551234567:9@s.whatsapp.net")
	if err != nil {
		t.Fatalf("ParseJID: %v", err)
	}
	raw := FormatWAChatID("wa3", jid)
	if raw != "wa:wa3:15551234567@s.whatsapp.net" {
		t.Fatalf("FormatWAChatID = %q", raw)
	}
	parsed, err := ParseChatID(raw)
	if err != nil {
		t.Fatalf("ParseChatID: %v", err)
	}
	if parsed.WAAccount != "wa3" || parsed.WAJID != jid.ToNonAD() || parsed.Raw != raw || parsed.Network != NetworkWhatsApp {
		t.Fatalf("round trip = %+v", parsed)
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

	hits, err := st.SearchMessages("alpha", "", 10)
	if err != nil {
		t.Fatalf("SearchMessages alpha: %v", err)
	}
	if len(hits) != 5 || hits[0].Message.ID != "m5" || hits[4].Message.ID != "m1" {
		t.Fatalf("expected 5 hits newest first, got %+v", hits)
	}

	specialHits, err := st.SearchMessages("hello-world", "", 10)
	if err != nil {
		t.Fatalf("SearchMessages special: %v", err)
	}
	if len(specialHits) != 1 || specialHits[0].ChatID != "tg:user:222" {
		t.Fatalf("expected 1 special hit, got %+v", specialHits)
	}

	waHits, err := st.SearchMessages("alpha", NetworkWhatsApp, 2)
	if err != nil || len(waHits) != 2 || waHits[0].Message.ID != "m5" {
		t.Fatalf("expected 2 whatsapp hits, got %+v (err=%v)", waHits, err)
	}
	if tgHits, err := st.SearchMessages("alpha", NetworkTelegram, 10); err != nil || len(tgHits) != 0 {
		t.Fatalf("expected no telegram alpha hits, got %+v (err=%v)", tgHits, err)
	}
	if tgHits, err := st.SearchMessages("hello-world", NetworkTelegram, 10); err != nil || len(tgHits) != 1 {
		t.Fatalf("expected 1 telegram special hit, got %+v (err=%v)", tgHits, err)
	}

	byIDs, err := st.GetMessagesByIDs("wa:111@s.whatsapp.net", []string{"m4", "missing", "m2"})
	if err != nil || len(byIDs) != 2 || byIDs[0].ID != "m2" || byIDs[1].ID != "m4" {
		t.Fatalf("expected [m2 m4] by ids, got %+v (err=%v)", byIDs, err)
	}

	if _, err := st.SearchMessages("--- !!!", "", 10); err != nil {
		t.Fatalf("punctuation search should not fail: %v", err)
	}

	if changed, err := st.EditMessage("wa:111@s.whatsapp.net", "m5", "updated omega text"); err != nil || !changed {
		t.Fatalf("EditMessage: changed=%v err=%v", changed, err)
	}
	omegaHits, err := st.SearchMessages("omega", "", 10)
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
	omegaAfterDel, err := st.SearchMessages("omega", "", 10)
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

func TestStoreWAAccountsAndLabels(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	accounts, err := st.ListWAAccounts()
	if err != nil || len(accounts) != 0 {
		t.Fatalf("expected no whatsapp accounts, got %+v (err=%v)", accounts, err)
	}

	first, err := st.ReserveWAAccount()
	if err != nil || first != "wa1" {
		t.Fatalf("ReserveWAAccount = %q (err=%v)", first, err)
	}
	second, err := st.ReserveWAAccount()
	if err != nil || second != "wa2" {
		t.Fatalf("ReserveWAAccount = %q (err=%v)", second, err)
	}

	if err := st.SetWAAccountJID(first, "15551234567@s.whatsapp.net", "Alice"); err != nil {
		t.Fatalf("SetWAAccountJID: %v", err)
	}
	if err := st.SetWAAccountJID("nope", "1@s.whatsapp.net", ""); err == nil {
		t.Fatal("expected error for unknown whatsapp account")
	}
	label, err := st.WAAccountLabel(first)
	if err != nil || label != "WhatsApp · 15551234567" {
		t.Fatalf("WAAccountLabel = %q (err=%v)", label, err)
	}
	label, err = st.WAAccountLabel(second)
	if err != nil || label != "WhatsApp" {
		t.Fatalf("WAAccountLabel unpaired = %q (err=%v)", label, err)
	}
	slug, err := st.WAAccountByJID("15551234567@s.whatsapp.net")
	if err != nil || slug != first {
		t.Fatalf("WAAccountByJID = %q (err=%v)", slug, err)
	}
	if err := st.SetAccount(NetworkWhatsApp, first, "connected", "15551234567@s.whatsapp.net", "Alice"); err != nil {
		t.Fatalf("SetAccount whatsapp: %v", err)
	}
	if err := st.SetAccount(NetworkTelegram, "", "connected", "42", "Bob"); err != nil {
		t.Fatalf("SetAccount telegram: %v", err)
	}

	infos, err := st.ListAccounts()
	if err != nil || len(infos) != 2 {
		t.Fatalf("ListAccounts = %+v (err=%v)", infos, err)
	}
	if infos[0].Network != NetworkWhatsApp || infos[0].Account != first || infos[0].Label != "WhatsApp · 15551234567" {
		t.Fatalf("unexpected whatsapp account info: %+v", infos[0])
	}
	if infos[1].Network != NetworkTelegram || infos[1].Account != "" || infos[1].Label != "Telegram" {
		t.Fatalf("unexpected telegram account info: %+v", infos[1])
	}

	if err := st.SetAccount(NetworkWhatsApp, first, "logged_out", "", ""); err != nil {
		t.Fatalf("SetAccount unlink: %v", err)
	}
	accounts, err = st.ListWAAccounts()
	if err != nil || len(accounts) != 2 || accounts[0].Slug != first || accounts[0].JID != "15551234567@s.whatsapp.net" {
		t.Fatalf("unlink dropped whatsapp account: %+v (err=%v)", accounts, err)
	}
}

func TestStoreMigratesLegacyWhatsAppIDs(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "meld.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	stmts := []string{
		`CREATE TABLE accounts (
			network TEXT PRIMARY KEY,
			state TEXT NOT NULL DEFAULT 'logged_out',
			id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO accounts (network, state, id, name) VALUES ('whatsapp', 'connected', '15551234567@s.whatsapp.net', 'Alice')`,
		`INSERT INTO accounts (network, state, id, name) VALUES ('telegram', 'connected', '42', 'Bob')`,
		`CREATE TABLE chats (
			id TEXT PRIMARY KEY,
			network TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			is_group INTEGER NOT NULL DEFAULT 0,
			has_avatar INTEGER NOT NULL DEFAULT 0,
			avatar_path TEXT NOT NULL DEFAULT '',
			avatar_mime TEXT NOT NULL DEFAULT '',
			avatar_photo_id TEXT NOT NULL DEFAULT '',
			is_pinned INTEGER NOT NULL DEFAULT 0,
			is_archived INTEGER NOT NULL DEFAULT 0,
			is_muted INTEGER NOT NULL DEFAULT 0,
			unread_count INTEGER NOT NULL DEFAULT 0,
			mention_count INTEGER NOT NULL DEFAULT 0,
			last_preview TEXT NOT NULL DEFAULT '',
			last_ts INTEGER NOT NULL DEFAULT 0,
			last_message_id TEXT NOT NULL DEFAULT '',
			last_read_ts INTEGER NOT NULL DEFAULT 0,
			last_read_id TEXT NOT NULL DEFAULT '',
			read_inbox_max_id INTEGER NOT NULL DEFAULT 0,
			read_outbox_max_id INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE messages (
			chat_id TEXT NOT NULL,
			id TEXT NOT NULL,
			sender_id TEXT NOT NULL DEFAULT '',
			sender_name TEXT NOT NULL DEFAULT '',
			from_me INTEGER NOT NULL DEFAULT 0,
			ts INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			kind TEXT NOT NULL DEFAULT 'text',
			text TEXT NOT NULL DEFAULT '',
			media_json TEXT NOT NULL DEFAULT '',
			media_meta BLOB,
			media_path TEXT NOT NULL DEFAULT '',
			media_mime TEXT NOT NULL DEFAULT '',
			thumb_path TEXT NOT NULL DEFAULT '',
			thumb_mime TEXT NOT NULL DEFAULT '',
			reply_to_json TEXT NOT NULL DEFAULT '',
			edited INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			client_id TEXT NOT NULL DEFAULT '',
			send_payload TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (chat_id, id)
		)`,
		`CREATE TABLE reactions (
			chat_id TEXT NOT NULL,
			message_id TEXT NOT NULL,
			sender_id TEXT NOT NULL,
			key TEXT NOT NULL,
			mine INTEGER NOT NULL DEFAULT 0,
			count INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY (chat_id, message_id, sender_id, key)
		)`,
		`CREATE VIRTUAL TABLE messages_fts USING fts5(
			chat_id UNINDEXED,
			message_id UNINDEXED,
			text
		)`,
		`INSERT INTO chats (id, network, name, unread_count, last_ts, last_message_id) VALUES
			('wa:15551234567@s.whatsapp.net', 'whatsapp', 'Alice', 2, 3000, 'm3'),
			('wa:120363000000@g.us', 'whatsapp', 'Group', 3, 2000, 'm2'),
			('tg:user:42', 'telegram', 'Bob', 0, 4000, '42')`,
		`INSERT INTO messages (chat_id, id, sender_id, sender_name, ts, kind, text, status, client_id, send_payload) VALUES
			('wa:15551234567@s.whatsapp.net', 'm1', '15551234567@s.whatsapp.net', 'Alice', 1000, 'text', 'alpha one', 'sent', '', ''),
			('wa:120363000000@g.us', 'm2', '15551234567@s.whatsapp.net', 'Alice', 2000, 'text', 'group beta', 'pending', 'c2', '{"kind":"text","reply_to":"wa:15551234567@s.whatsapp.net"}'),
			('wa:15551234567@s.whatsapp.net', 'm3', '15551234567@s.whatsapp.net', 'Alice', 3000, 'text', 'later', 'pending', 'c3', '{"kind":"text","text":"wa:19998887777@s.whatsapp.net"}'),
			('tg:user:42', '42', '42', 'Bob', 4000, 'text', 'telegram gamma', 'sent', '', '')`,
		`INSERT INTO reactions (chat_id, message_id, sender_id, key, mine, count) VALUES
			('wa:15551234567@s.whatsapp.net', 'm1', '15551234567@s.whatsapp.net', 'x', 0, 1)`,
		`INSERT INTO messages_fts (chat_id, message_id, text) VALUES
			('wa:15551234567@s.whatsapp.net', 'm1', 'alpha one'),
			('wa:120363000000@g.us', 'm2', 'group beta'),
			('tg:user:42', '42', 'telegram gamma')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("legacy schema: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	personID := "wa:wa1:15551234567@s.whatsapp.net"
	groupID := "wa:wa1:120363000000@g.us"
	person, ok, err := st.GetChat(personID)
	if err != nil || !ok {
		t.Fatalf("scoped person chat missing: ok=%v err=%v", ok, err)
	}
	if person.Name != "Alice" || person.UnreadCount != 2 || person.LastMessageID != "m3" {
		t.Fatalf("person chat not preserved: %+v", person)
	}
	if person.Account != "wa1" || person.AccountLabel != "WhatsApp · 15551234567" {
		t.Fatalf("person chat account = %q label = %q", person.Account, person.AccountLabel)
	}
	if _, ok, _ := st.GetChat("wa:15551234567@s.whatsapp.net"); ok {
		t.Fatal("legacy chat id survived migration")
	}
	group, ok, err := st.GetChat(groupID)
	if err != nil || !ok || group.Name != "Group" || group.UnreadCount != 3 {
		t.Fatalf("group chat not preserved: %+v ok=%v err=%v", group, ok, err)
	}
	tg, ok, err := st.GetChat("tg:user:42")
	if err != nil || !ok || tg.Name != "Bob" || tg.Account != "" || tg.AccountLabel != "Telegram" {
		t.Fatalf("telegram chat changed: %+v ok=%v err=%v", tg, ok, err)
	}

	msgs, err := st.GetMessages(personID, "", 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("person messages = %+v (err=%v)", msgs, err)
	}
	for _, m := range msgs {
		if m.ChatID != personID {
			t.Fatalf("message chat id not scoped: %+v", m)
		}
	}
	failed, ok, err := st.GetMessage(personID, "m3")
	if err != nil || !ok || failed.Status != "failed" || failed.Error == "" {
		t.Fatalf("unrewritten queued send not failed: %+v ok=%v err=%v", failed, ok, err)
	}
	queued, ok, err := st.GetPendingByClientID(groupID, "c2")
	if err != nil || !ok {
		t.Fatalf("queued payload missing: ok=%v err=%v", ok, err)
	}
	if !strings.Contains(queued.SendPayload, personID) || strings.Contains(queued.SendPayload, `"wa:15551234567@s.whatsapp.net"`) {
		t.Fatalf("send payload not rewritten: %s", queued.SendPayload)
	}
	reacted, ok, err := st.GetMessage(personID, "m1")
	if err != nil || !ok || len(reacted.Reactions) != 1 {
		t.Fatalf("reaction not migrated: %+v ok=%v err=%v", reacted.Reactions, ok, err)
	}

	var legacyFTS int
	if err := st.db.QueryRow(
		`SELECT COUNT(*) FROM messages_fts WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1`,
	).Scan(&legacyFTS); err != nil || legacyFTS != 0 {
		t.Fatalf("legacy fts rows = %d (err=%v)", legacyFTS, err)
	}
	hits, err := st.SearchMessages("alpha", "", 10)
	if err != nil || len(hits) != 1 || hits[0].ChatID != personID {
		t.Fatalf("fts search after migration = %+v (err=%v)", hits, err)
	}

	waAccounts, err := st.ListWAAccounts()
	if err != nil || len(waAccounts) != 1 {
		t.Fatalf("wa accounts = %+v (err=%v)", waAccounts, err)
	}
	if waAccounts[0].Slug != "wa1" || waAccounts[0].JID != "15551234567@s.whatsapp.net" || waAccounts[0].Label != "WhatsApp · 15551234567" {
		t.Fatalf("wa1 row = %+v", waAccounts[0])
	}
	if slug, err := st.WAAccountByJID("15551234567@s.whatsapp.net"); err != nil || slug != "wa1" {
		t.Fatalf("WAAccountByJID = %q (err=%v)", slug, err)
	}
	infos, err := st.ListAccounts()
	if err != nil || len(infos) != 2 {
		t.Fatalf("accounts = %+v (err=%v)", infos, err)
	}
	for _, info := range infos {
		switch info.Network {
		case NetworkWhatsApp:
			if info.Account != "wa1" || info.State != "connected" || info.ID != "15551234567@s.whatsapp.net" {
				t.Fatalf("whatsapp account row = %+v", info)
			}
		case NetworkTelegram:
			if info.Account != "" || info.Label != "Telegram" {
				t.Fatalf("telegram account row = %+v", info)
			}
		default:
			t.Fatalf("unexpected account row = %+v", info)
		}
	}

	if err := st.SetAccount(NetworkWhatsApp, "wa1", "connected", "15551234567@s.whatsapp.net", "Alice"); err != nil {
		t.Fatalf("SetAccount after migration: %v", err)
	}
	if infos, err := st.ListAccounts(); err != nil || len(infos) != 2 {
		t.Fatalf("composite accounts key broken: %+v (err=%v)", infos, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	st2, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st2.Close()
	chats, err := st2.ListChats()
	if err != nil || len(chats) != 3 {
		t.Fatalf("chats after reopen = %+v (err=%v)", chats, err)
	}
	for _, c := range chats {
		if strings.Contains(c.ID, "wa:wa1:wa1:") {
			t.Fatalf("chat id migrated twice: %s", c.ID)
		}
	}
	if waAccounts, err := st2.ListWAAccounts(); err != nil || len(waAccounts) != 1 {
		t.Fatalf("wa accounts after reopen = %+v (err=%v)", waAccounts, err)
	}
}

func TestStoreFreshDatabaseIsVersioned(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	version, err := st.userVersion()
	if err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d (err=%v), want %d", version, err, schemaVersion)
	}
	if _, err := os.Stat(filepath.Join(dir, "backups")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fresh database created a backup directory (err=%v)", err)
	}
}

func TestStoreUpgradesLegacySchemaWithBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "meld.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE chats (
			id TEXT PRIMARY KEY,
			network TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO chats (id, network, name) VALUES ('wa:wa1:15551234567@s.whatsapp.net', 'whatsapp', 'Alice')`,
		`CREATE TABLE messages (
			chat_id TEXT NOT NULL,
			id TEXT NOT NULL,
			text TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (chat_id, id)
		)`,
		`INSERT INTO messages (chat_id, id, text) VALUES ('wa:wa1:15551234567@s.whatsapp.net', 'm1', 'hello')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("legacy fixture (%s): %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("upgrade legacy store: %v", err)
	}
	defer st.Close()
	version, err := st.userVersion()
	if err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d (err=%v), want %d", version, err, schemaVersion)
	}
	for table, cols := range map[string][]columnDef{"chats": chatColumns, "messages": messageColumns} {
		rows, err := st.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
		if err != nil {
			t.Fatalf("table_info(%s): %v", table, err)
		}
		have := map[string]bool{}
		for rows.Next() {
			var cid, notNull, pk int
			var name, colType string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
				t.Fatalf("scan table_info(%s): %v", table, err)
			}
			have[name] = true
		}
		_ = rows.Close()
		for _, col := range cols {
			if !have[col.name] {
				t.Fatalf("%s is missing column %s after upgrade", table, col.name)
			}
		}
	}
	chats, err := st.ListChats()
	if err != nil || len(chats) != 1 || chats[0].Name != "Alice" {
		t.Fatalf("chats after upgrade = %+v (err=%v)", chats, err)
	}
	backups, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("read backups: %v", err)
	}
	if len(backups) != 1 || !strings.HasPrefix(backups[0].Name(), "meld-v0-") || !strings.HasSuffix(backups[0].Name(), ".db") {
		t.Fatalf("backups = %+v, want one meld-v0-*.db", backups)
	}
}

func TestStoreRefusesNewerSchema(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.setUserVersion(schemaVersion + 1); err != nil {
		t.Fatalf("set newer version: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	if _, err := OpenStore(dir); err == nil || !strings.Contains(err.Error(), "newer Meld") {
		t.Fatalf("open newer schema error = %v, want newer Meld", err)
	}
}

func TestStoreRejectsCorruptDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meld.db"), []byte("this is not sqlite"), 0o600); err != nil {
		t.Fatalf("write corrupt db: %v", err)
	}
	if _, err := OpenStore(dir); err == nil {
		t.Fatal("corrupt database opened without an error")
	}
}

func TestStorePrunesBackups(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	for i := 0; i < 5; i++ {
		name := fmt.Sprintf("meld-v0-2026010%dT120000.000000000Z.db", i+1)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write backup %d: %v", i, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write stray file: %v", err)
	}
	if err := pruneBackups(dir); err != nil {
		t.Fatalf("prune backups: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read backups: %v", err)
	}
	var kept []string
	for _, entry := range entries {
		kept = append(kept, entry.Name())
	}
	sort.Strings(kept)
	want := []string{
		"keep.txt",
		"meld-v0-20260103T120000.000000000Z.db",
		"meld-v0-20260104T120000.000000000Z.db",
		"meld-v0-20260105T120000.000000000Z.db",
	}
	if strings.Join(kept, ",") != strings.Join(want, ",") {
		t.Fatalf("kept = %v, want %v", kept, want)
	}
}

func writeCacheFile(t *testing.T, dir, name string, size int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func insertCacheMessage(t *testing.T, st *Store, id string, ts int64, mediaPath, thumbPath string) {
	t.Helper()
	if _, err := st.db.Exec(
		`INSERT INTO messages (chat_id, id, ts, kind, media_path, media_mime, thumb_path, thumb_mime)
		 VALUES ('tg:user:1', ?, ?, 'video', ?, 'video/mp4', ?, 'image/jpeg')`,
		id, ts, mediaPath, thumbPath,
	); err != nil {
		t.Fatalf("insert message %s: %v", id, err)
	}
}

func TestStorePruneMediaCacheEvictsOldest(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	mediaDir := filepath.Join(st.dataDir, "media")
	oldPath := writeCacheFile(t, mediaDir, "old.mp4", 400)
	midPath := writeCacheFile(t, mediaDir, "mid.mp4", 400)
	newPath := writeCacheFile(t, mediaDir, "new.mp4", 400)
	insertCacheMessage(t, st, "m1", 100, oldPath, "")
	insertCacheMessage(t, st, "m2", 200, midPath, "")
	insertCacheMessage(t, st, "m3", 300, newPath, "")

	freed, err := st.PruneMediaCache(1000)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if freed != 400 {
		t.Fatalf("freed = %d, want 400", freed)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest file still present (err=%v)", err)
	}
	for _, path := range []string{midPath, newPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("newer file %s removed: %v", path, err)
		}
	}
	stored, ok, err := st.GetMessageMediaMeta("tg:user:1", "m1")
	if err != nil || !ok || stored.MediaPath != "" || stored.MediaMime != "" {
		t.Fatalf("oldest columns not cleared: %+v (ok=%v err=%v)", stored, ok, err)
	}
}

func TestStorePruneMediaCacheClearsMissingFiles(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	missing := filepath.Join(st.dataDir, "media", "gone.mp4")
	insertCacheMessage(t, st, "gone", 100, missing, "")

	if _, err := st.PruneMediaCache(1 << 30); err != nil {
		t.Fatalf("prune: %v", err)
	}
	stored, ok, err := st.GetMessageMediaMeta("tg:user:1", "gone")
	if err != nil || !ok || stored.MediaPath != "" {
		t.Fatalf("missing file columns not cleared: %+v (ok=%v err=%v)", stored, ok, err)
	}
}

func TestStoreClearMediaCache(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	mediaPath := writeCacheFile(t, filepath.Join(st.dataDir, "media"), "a.jpg", 300)
	thumbPath := writeCacheFile(t, filepath.Join(st.dataDir, "media"), "a_thumb.jpg", 100)
	avatarPath := writeCacheFile(t, filepath.Join(st.dataDir, "avatars"), "b.jpg", 200)
	insertCacheMessage(t, st, "m1", 100, mediaPath, thumbPath)
	if _, err := st.db.Exec(
		`INSERT INTO chats (id, network, avatar_path, avatar_mime) VALUES ('tg:user:1', 'telegram', ?, 'image/jpeg')`,
		avatarPath,
	); err != nil {
		t.Fatalf("insert chat: %v", err)
	}

	before, err := st.CacheInfo()
	if err != nil {
		t.Fatalf("cache info: %v", err)
	}
	if before.MediaBytes != 400 || before.AvatarBytes != 200 || before.Files != 3 {
		t.Fatalf("cache info before = %+v, want 400/200/3", before)
	}
	freed, err := st.ClearMediaCache()
	if err != nil {
		t.Fatalf("clear cache: %v", err)
	}
	if freed != 600 {
		t.Fatalf("freed = %d, want 600", freed)
	}
	after, err := st.CacheInfo()
	if err != nil || after != (CacheInfo{}) {
		t.Fatalf("cache info after = %+v (err=%v), want zero", after, err)
	}
	stored, _, err := st.GetMessageMediaMeta("tg:user:1", "m1")
	if err != nil || stored.MediaPath != "" || stored.ThumbPath != "" {
		t.Fatalf("message cache columns not cleared: %+v (err=%v)", stored, err)
	}
	avatarPathNow, _, _, _, err := st.GetChatAvatar("tg:user:1")
	if err != nil || avatarPathNow != "" {
		t.Fatalf("avatar path not cleared: %q (err=%v)", avatarPathNow, err)
	}
}

func TestStoreGetMessagesAround(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	chatID := "wa:wa1:15550002222@s.whatsapp.net"
	for i := 1; i <= 9; i++ {
		if _, err := st.UpsertMessage(StoredMessage{
			Message: Message{
				ID:     fmt.Sprintf("m%d", i),
				ChatID: chatID,
				TS:     int64(i * 1000),
				Kind:   "text",
				Text:   fmt.Sprintf("msg %d", i),
			},
		}, i%2 == 0, false); err != nil {
			t.Fatalf("insert m%d: %v", i, err)
		}
	}

	ids := func(msgs []Message) []string {
		out := make([]string, len(msgs))
		for i, m := range msgs {
			out[i] = m.ID
		}
		return out
	}

	middle, err := st.GetMessagesAround(chatID, "m5", 4)
	if err != nil {
		t.Fatalf("around middle: %v", err)
	}
	if got := strings.Join(ids(middle), ","); got != "m3,m4,m5,m6,m7" {
		t.Fatalf("middle window = %s, want m3,m4,m5,m6,m7", got)
	}

	first, err := st.GetMessagesAround(chatID, "m1", 4)
	if err != nil {
		t.Fatalf("around first: %v", err)
	}
	if got := strings.Join(ids(first), ","); got != "m1,m2,m3" {
		t.Fatalf("first window = %s, want m1,m2,m3", got)
	}

	last, err := st.GetMessagesAround(chatID, "m9", 4)
	if err != nil {
		t.Fatalf("around last: %v", err)
	}
	if got := strings.Join(ids(last), ","); got != "m7,m8,m9" {
		t.Fatalf("last window = %s, want m7,m8,m9", got)
	}

	if _, err := st.GetMessagesAround(chatID, "missing", 4); err == nil {
		t.Fatal("around unknown id did not fail")
	}
}

func TestStorePruneBackupsOrdersByTimestamp(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	names := []string{
		"meld-v9-20260201T120000.000000000Z.db",
		"meld-v10-20260101T120000.000000000Z.db",
		"meld-v10-20260102T120000.000000000Z.db",
		"meld-v9-20260103T120000.000000000Z.db",
		"meld-v10-20260104T120000.000000000Z.db",
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := pruneBackups(dir); err != nil {
		t.Fatalf("prune backups: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read backups: %v", err)
	}
	var kept []string
	for _, entry := range entries {
		kept = append(kept, entry.Name())
	}
	sort.Strings(kept)
	want := []string{
		"meld-v10-20260104T120000.000000000Z.db",
		"meld-v9-20260103T120000.000000000Z.db",
		"meld-v9-20260201T120000.000000000Z.db",
	}
	if strings.Join(kept, ",") != strings.Join(want, ",") {
		t.Fatalf("kept = %v, want %v", kept, want)
	}
}

func TestCancelPendingOnlyMatchesUnsentRows(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer s.Close()

	chatID := "tg:user:55"
	insert := func(id, clientID, status string) {
		t.Helper()
		msg := StoredMessage{Message: Message{
			ID: id, ChatID: chatID, TS: time.Now().UnixMilli(), Kind: "text",
			Text: id, Status: status, ClientID: clientID, SenderName: "me",
		}}
		if err := s.InsertPendingMessage(msg); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	insert("sent-tmp", "c-sent", "pending")
	insert("pending-1", "c-pending", "pending")
	insert("failed-1", "c-failed", "pending")
	sentID, err := s.PromotePendingMessage(chatID, "c-sent", "sent-1", time.Now().UnixMilli(), 1)
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if _, err := s.MarkPendingFailed(chatID, "c-failed", "boom"); err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	if _, err := s.CancelPending(chatID, "c-sent"); err == nil {
		t.Fatal("cancel on a sent row should report not found")
	}
	if _, ok, err := s.GetMessage(chatID, sentID); err != nil || !ok {
		t.Fatalf("sent row must stay: ok=%v err=%v", ok, err)
	}
	for _, clientID := range []string{"c-pending", "c-failed"} {
		if _, err := s.CancelPending(chatID, clientID); err != nil {
			t.Fatalf("cancel %s: %v", clientID, err)
		}
	}
	for _, id := range []string{"pending-1", "failed-1"} {
		if _, ok, err := s.GetMessage(chatID, id); err != nil || ok {
			t.Fatalf("%s should be deleted: ok=%v err=%v", id, ok, err)
		}
	}
}

func TestStoreGetMessagesPastFiveHundred(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	chatID := "wa:wa1:15550003333@s.whatsapp.net"
	for i := 1; i <= 600; i++ {
		if _, err := st.UpsertMessage(StoredMessage{
			Message: Message{
				ID:     fmt.Sprintf("m%d", i),
				ChatID: chatID,
				TS:     int64(i * 1000),
				Kind:   "text",
				Text:   fmt.Sprintf("msg %d", i),
			},
		}, false, false); err != nil {
			t.Fatalf("insert m%d: %v", i, err)
		}
	}
	msgs, err := st.GetMessages(chatID, "", 540)
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}
	if len(msgs) != 540 {
		t.Fatalf("GetMessages returned %d messages, want 540", len(msgs))
	}
}

func TestStoreSenderLookupUsesIndex(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	rows, err := st.db.Query(
		`EXPLAIN QUERY PLAN SELECT sender_name FROM messages WHERE chat_id LIKE ? AND sender_id=? AND sender_name != '' ORDER BY ts DESC LIMIT 1`,
		"wa:%", "111@s.whatsapp.net",
	)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan: %v", err)
		}
		plan += detail + "\n"
	}
	if !strings.Contains(plan, "idx_messages_sender") || strings.Contains(plan, "SCAN messages") {
		t.Fatalf("sender lookup plan = %q", plan)
	}
}

func TestReactionRestore(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if got := st.OwnWAReaction("wa:1", "m1", "me"); got != "" {
		t.Fatalf("expected none, got %q", got)
	}
	_ = st.SetWAReaction("wa:1", "m1", "me", "A", true)
	prev := st.OwnWAReaction("wa:1", "m1", "me")
	_ = st.SetWAReaction("wa:1", "m1", "me", "B", true)
	_ = st.SetWAReaction("wa:1", "m1", "me", prev, true)
	if got := st.OwnWAReaction("wa:1", "m1", "me"); got != "A" {
		t.Fatalf("expected A restored, got %q", got)
	}
	_ = st.SetWAReaction("wa:1", "m1", "me", "", true)
	if got := st.OwnWAReaction("wa:1", "m1", "me"); got != "" {
		t.Fatalf("expected removed, got %q", got)
	}

	_ = st.SetTGReactions("tg:1", "5", []Reaction{{Key: "A", Count: 2, Mine: true}, {Key: "B", Count: 1}})
	prevTG, err := st.TGReactions("tg:1", "5")
	if err != nil || len(prevTG) != 2 {
		t.Fatalf("TGReactions: %+v %v", prevTG, err)
	}
	_ = st.OptimisticTGReaction("tg:1", "5", "B")
	_ = st.SetTGReactions("tg:1", "5", prevTG)
	got, _ := st.TGReactions("tg:1", "5")
	mine := map[string]bool{}
	for _, r := range got {
		mine[r.Key] = r.Mine
	}
	if len(got) != 2 || !mine["A"] || mine["B"] {
		t.Fatalf("TG restore wrong: %+v", got)
	}
}

func TestStorePurgeChatsKeepsOtherAccounts(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	mediaDir := filepath.Join(st.dataDir, "media")
	gonePath := writeCacheFile(t, mediaDir, "gone.jpg", 10)
	keptPath := writeCacheFile(t, mediaDir, "kept.jpg", 10)
	for _, row := range []struct{ chatID, network, media string }{
		{"wa:wa1:1@s.whatsapp.net", NetworkWhatsApp, gonePath},
		{"wa:wa10:1@s.whatsapp.net", NetworkWhatsApp, keptPath},
		{"tg:user:1", NetworkTelegram, ""},
	} {
		if _, err := st.db.Exec(`INSERT INTO chats (id, network) VALUES (?, ?)`, row.chatID, row.network); err != nil {
			t.Fatalf("insert chat: %v", err)
		}
		if _, err := st.db.Exec(`INSERT INTO messages (chat_id, id, media_path) VALUES (?, 'm1', ?)`, row.chatID, row.media); err != nil {
			t.Fatalf("insert message: %v", err)
		}
		if _, err := st.db.Exec(`INSERT INTO reactions (chat_id, message_id, sender_id, key) VALUES (?, 'm1', 's', 'x')`, row.chatID); err != nil {
			t.Fatalf("insert reaction: %v", err)
		}
		if _, err := st.db.Exec(`INSERT INTO messages_fts (chat_id, message_id, text) VALUES (?, 'm1', 'hello')`, row.chatID); err != nil {
			t.Fatalf("insert fts: %v", err)
		}
	}

	purged, err := st.PurgeChats("wa:wa1:")
	if err != nil {
		t.Fatalf("PurgeChats: %v", err)
	}
	if len(purged) != 1 || purged[0] != "wa:wa1:1@s.whatsapp.net" {
		t.Fatalf("unexpected purged ids %v", purged)
	}
	for _, table := range []string{"chats", "messages", "reactions", "messages_fts"} {
		col := "chat_id"
		if table == "chats" {
			col = "id"
		}
		var n int
		if err := st.db.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE ` + col + ` = 'wa:wa1:1@s.whatsapp.net'`).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("%s still has %d purged rows", table, n)
		}
		if err := st.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 2 {
			t.Fatalf("%s expected 2 remaining rows, got %d", table, n)
		}
	}
	if _, err := os.Stat(gonePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("purged media file still on disk: %v", err)
	}
	if _, err := os.Stat(keptPath); err != nil {
		t.Fatalf("other account media removed: %v", err)
	}
}

func TestStoreLocalChatFlagsSurviveSync(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer st.Close()

	f := false
	tr := true
	if err := st.UpsertChatFromSync(ChatSyncUpdate{
		ID:         "tg:user:77",
		Network:    NetworkTelegram,
		Name:       "Sam",
		IsPinned:   &f,
		IsArchived: &f,
		IsMuted:    &f,
	}); err != nil {
		t.Fatalf("initial upsert: %v", err)
	}

	if err := st.SetChatFlags("tg:user:77", &tr, nil, &tr); err != nil {
		t.Fatalf("SetChatFlags: %v", err)
	}

	if err := st.UpsertChatFromSync(ChatSyncUpdate{
		ID:         "tg:user:77",
		Network:    NetworkTelegram,
		Name:       "Sam Updated",
		IsPinned:   &f,
		IsArchived: &tr,
		IsMuted:    &f,
	}); err != nil {
		t.Fatalf("sync upsert: %v", err)
	}

	got, ok, err := st.GetChat("tg:user:77")
	if err != nil || !ok {
		t.Fatalf("GetChat ok=%v err=%v", ok, err)
	}
	if !got.IsPinned || !got.IsMuted || !got.IsArchived || got.Name != "Sam Updated" {
		t.Fatalf("unexpected chat state after sync: %+v", got)
	}
}

func TestSearchMessagesPageAndSetWAAccountLabel(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	slug, err := st.ReserveWAAccount()
	if err != nil || slug != "wa1" {
		t.Fatalf("reserve wa account: %q err=%v", slug, err)
	}
	if err := st.SetWAAccountJID(slug, "111@s.whatsapp.net", "Alice"); err != nil {
		t.Fatalf("set wa jid: %v", err)
	}
	if err := st.SetWAAccountLabel("wa1", "  Personal Phone  "); err != nil {
		t.Fatalf("set label: %v", err)
	}
	label, err := st.WAAccountLabel("wa1")
	if err != nil || label != "Personal Phone" {
		t.Fatalf("expected trimmed label, got %q err=%v", label, err)
	}
	longLabel := strings.Repeat("x", 60)
	if err := st.SetWAAccountLabel("wa1", longLabel); err != nil {
		t.Fatalf("set long label: %v", err)
	}
	label, err = st.WAAccountLabel("wa1")
	if err != nil || len([]rune(label)) != 40 {
		t.Fatalf("expected 40 rune label, got %d err=%v", len([]rune(label)), err)
	}
	if err := st.SetWAAccountLabel("wa99", "Nope"); err == nil {
		t.Fatalf("expected error for missing account")
	}
	if err := st.SetWAAccountLabel("wa1", "Main"); err != nil {
		t.Fatalf("reset label: %v", err)
	}

	chatA := "wa:wa1:100@s.whatsapp.net"
	chatB := "wa:wa1:200@s.whatsapp.net"
	for i := 1; i <= 3; i++ {
		if _, err := st.UpsertMessage(StoredMessage{
			Message: Message{
				ID:     fmt.Sprintf("a%d", i),
				ChatID: chatA,
				TS:     int64(i * 100),
				Kind:   "text",
				Text:   fmt.Sprintf("needle alpha %d", i),
			},
		}, false, false); err != nil {
			t.Fatalf("upsert A%d: %v", i, err)
		}
	}
	if _, err := st.UpsertMessage(StoredMessage{
		Message: Message{
			ID:     "b1",
			ChatID: chatB,
			TS:     500,
			Kind:   "file",
			Text:   "",
			Media:  &MediaInfo{Filename: "quarterly_needle_report.pdf", Mime: "application/pdf"},
		},
	}, false, false); err != nil {
		t.Fatalf("upsert B1: %v", err)
	}

	page1, err := st.SearchMessagesPage("needle", "", "", 2, 0)
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 2 || page1[0].Message.ID != "b1" || page1[1].Message.ID != "a3" {
		t.Fatalf("unexpected page1: %+v", page1)
	}
	if page1[0].Account != "wa1" || page1[0].AccountLabel != "Main" {
		t.Fatalf("unexpected account metadata: %+v", page1[0])
	}

	page2, err := st.SearchMessagesPage("needle", "", "", 2, 2)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) != 2 || page2[0].Message.ID != "a2" || page2[1].Message.ID != "a1" {
		t.Fatalf("unexpected page2: %+v", page2)
	}

	scoped, err := st.SearchMessagesPage("needle", "", chatA, 10, 0)
	if err != nil {
		t.Fatalf("scoped: %v", err)
	}
	if len(scoped) != 3 {
		t.Fatalf("expected 3 scoped hits, got %d", len(scoped))
	}

	byFile, err := st.SearchMessagesPage("quarterly", "", "", 10, 0)
	if err != nil {
		t.Fatalf("filename search: %v", err)
	}
	if len(byFile) != 1 || byFile[0].Message.ID != "b1" {
		t.Fatalf("expected b1 from filename search, got %+v", byFile)
	}
}

func TestGetChatMedia(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	chatID := "tg:user:42"
	msgs := []StoredMessage{
		{Message: Message{ID: "m_img", ChatID: chatID, TS: 10, Kind: "image", Status: "sent"}},
		{Message: Message{ID: "m_vid", ChatID: chatID, TS: 20, Kind: "video", Status: "sent"}},
		{Message: Message{ID: "m_file", ChatID: chatID, TS: 30, Kind: "file", Status: "sent"}},
		{Message: Message{ID: "m_aud", ChatID: chatID, TS: 40, Kind: "audio", Status: "sent"}},
		{Message: Message{ID: "m_voice", ChatID: chatID, TS: 50, Kind: "voice", Status: "sent"}},
		{Message: Message{ID: "m_link1", ChatID: chatID, TS: 60, Kind: "text", Text: "See HTTPS://example.com", Status: "sent"}},
		{Message: Message{ID: "m_link2", ChatID: chatID, TS: 70, Kind: "text", Text: "plain http://foo.test", Status: "sent"}},
		{Message: Message{ID: "m_plain", ChatID: chatID, TS: 80, Kind: "text", Text: "no url here", Status: "sent"}},
		{Message: Message{ID: "m_fail", ChatID: chatID, TS: 90, Kind: "image", Status: "failed"}},
		{Message: Message{ID: "m_del", ChatID: chatID, TS: 100, Kind: "deleted", Status: "sent"}},
	}
	for _, m := range msgs {
		if _, err := st.UpsertMessage(m, false, false); err != nil {
			t.Fatalf("upsert %s: %v", m.ID, err)
		}
	}

	media, err := st.GetChatMedia(chatID, "media", 10)
	if err != nil {
		t.Fatalf("media filter: %v", err)
	}
	if len(media) != 2 || media[0].ID != "m_vid" || media[1].ID != "m_img" {
		t.Fatalf("unexpected media results: %+v", media)
	}

	files, err := st.GetChatMedia(chatID, "files", 10)
	if err != nil {
		t.Fatalf("files filter: %v", err)
	}
	if len(files) != 3 || files[0].ID != "m_voice" || files[1].ID != "m_aud" || files[2].ID != "m_file" {
		t.Fatalf("unexpected files results: %+v", files)
	}

	links, err := st.GetChatMedia(chatID, "links", 10)
	if err != nil {
		t.Fatalf("links filter: %v", err)
	}
	if len(links) != 2 || links[0].ID != "m_link2" || links[1].ID != "m_link1" {
		t.Fatalf("unexpected links results: %+v", links)
	}

	if _, err := st.GetChatMedia(chatID, "bogus", 10); err == nil {
		t.Fatal("expected error for unknown filter")
	}
}
