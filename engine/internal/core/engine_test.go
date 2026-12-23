package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gotd/td/tgerr"
)

type fakeSender struct {
	mu         sync.Mutex
	failErr    error
	failFinite bool
	failLeft   int
	attempts   int
	nextID     int
	sent       []string
	netIDs     []string
	filenames  []string
	meta       []byte
	onSend     func()
}

func (f *fakeSender) failAttempt() error {
	if f.failErr == nil {
		return nil
	}
	if f.failFinite {
		if f.failLeft <= 0 {
			return nil
		}
		f.failLeft--
	}
	return f.failErr
}

func (f *fakeSender) SendText(chatID, text, replyTo, netID string, mentions []Mention) (string, int64, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	f.netIDs = append(f.netIDs, netID)
	if f.onSend != nil {
		f.onSend()
	}
	if err := f.failAttempt(); err != nil {
		return "", 0, 0, err
	}
	f.nextID++
	f.sent = append(f.sent, text)
	return fmt.Sprintf("srv-%d", f.nextID), time.Now().UnixMilli(), int64(f.nextID), nil
}

func (f *fakeSender) SendMedia(chatID, path, filename, mime, caption string, voice bool, durationMS int64, replyTo, netID string) (string, int64, int64, string, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	f.netIDs = append(f.netIDs, netID)
	f.filenames = append(f.filenames, filename)
	if err := f.failAttempt(); err != nil {
		return "", 0, 0, "", nil, err
	}
	f.nextID++
	return fmt.Sprintf("srv-med-%d", f.nextID), time.Now().UnixMilli(), int64(f.nextID), path, f.meta, nil
}

func (f *fakeSender) React(chatID, msgID, key string) error   { return nil }
func (f *fakeSender) Edit(chatID, msgID, text string) error   { return nil }
func (f *fakeSender) Delete(chatID, msgID string) error       { return nil }
func (f *fakeSender) MarkRead(chatID, msgID string) error     { return nil }
func (f *fakeSender) Typing(chatID string, active bool) error { return nil }
func (f *fakeSender) LoadHistory(chatID, beforeID string) error {
	return nil
}

func TestParseCommandValidation(t *testing.T) {
	valid := []string{
		`{"cmd":"wa_login"}`,
		`{"cmd":"wa_logout"}`,
		`{"cmd":"tg_login","phone":"+15551234567"}`,
		`{"cmd":"tg_code","code":"12345"}`,
		`{"cmd":"tg_password","password":"secret"}`,
		`{"cmd":"tg_logout"}`,
		`{"cmd":"send","chat_id":"wa:wa1:123@s.whatsapp.net","text":"hi","client_id":"c1"}`,
		`{"cmd":"send","chat_id":"tg:user:1","text":"@Sari hi","client_id":"c3","mentions":[{"id":"1","offset":0,"length":5}]}`,
		`{"cmd":"send","network":"whatsapp","chat_id":"123@s.whatsapp.net","text":"hi"}`,
		`{"cmd":"send","network":"telegram","chat_id":"user:1:2","text":"hi"}`,
		`{"cmd":"send_media","chat_id":"tg:user:1","path":"/tmp/a.ogg","mime":"audio/ogg","voice":true,"duration_ms":1200,"client_id":"c2"}`,
		`{"cmd":"react","chat_id":"wa:wa1:123@s.whatsapp.net","id":"m1","key":"👍"}`,
		`{"cmd":"edit","chat_id":"tg:user:1","id":"42","text":"edited"}`,
		`{"cmd":"delete","chat_id":"tg:user:1","id":"42"}`,
		`{"cmd":"mark_read","chat_id":"wa:wa1:123@s.whatsapp.net","id":"m1"}`,
		`{"cmd":"typing","chat_id":"wa:wa1:123@s.whatsapp.net","active":true}`,
		`{"cmd":"set_chat","chat_id":"wa:wa1:123@s.whatsapp.net","pinned":true}`,
		`{"cmd":"load_history","chat_id":"tg:user:1","before_id":"40"}`,
		`{"cmd":"retry","chat_id":"wa:wa1:123@s.whatsapp.net","client_id":"c1"}`,
		`{"cmd":"cancel","chat_id":"wa:wa1:123@s.whatsapp.net","client_id":"c1"}`,
		`{"cmd":"status"}`,
	}
	for _, raw := range valid {
		if _, err := ParseCommand(raw); err != nil {
			t.Fatalf("expected valid command %s, got error: %v", raw, err)
		}
	}

	invalid := []string{
		``,
		`not json`,
		`{}`,
		`{"cmd":""}`,
		`{"cmd":"unknown_cmd"}`,
		`{"cmd":"tg_login"}`,
		`{"cmd":"tg_login","phone":"   "}`,
		`{"cmd":"tg_code"}`,
		`{"cmd":"tg_password"}`,
		`{"cmd":"send","network":"signal","chat_id":"1","text":"hi"}`,
		`{"cmd":"send","chat_id":"","text":"hi"}`,
		`{"cmd":"send","chat_id":"tg:user:1","text":""}`,
		`{"cmd":"send_media","chat_id":"bad","path":"/a","mime":"image/png"}`,
		`{"cmd":"edit","chat_id":"tg:user:1","id":"1","text":""}`,
		`{"cmd":"retry","chat_id":"tg:user:1","client_id":""}`,
	}
	for _, raw := range invalid {
		if _, err := ParseCommand(raw); err == nil {
			t.Fatalf("expected error for invalid command %s", raw)
		}
	}
}

func TestEngineDispatchStatusAndQueries(t *testing.T) {
	dir := t.TempDir()
	cfgBytes, err := json.Marshal(Config{DataDir: dir})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	var mu sync.Mutex
	var events []map[string]any
	eng, err := Start(string(cfgBytes), func(payload []byte) {
		var m map[string]any
		if err := json.Unmarshal(payload, &m); err == nil {
			mu.Lock()
			events = append(events, m)
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer eng.Stop()

	if err := eng.Command(`{bad`); err == nil {
		t.Fatal("expected error for malformed command")
	}
	if err := eng.Command(`{"cmd":"bogus"}`); err == nil {
		t.Fatal("expected error for unknown command")
	}
	if err := eng.Command(`{"cmd":"status"}`); err != nil {
		t.Fatalf("status command failed: %v", err)
	}

	mu.Lock()
	count := len(events)
	mu.Unlock()
	if count < 2 {
		t.Fatalf("expected at least 2 state events from status, got %d", count)
	}

	checkQueryErr := func(q string) {
		t.Helper()
		raw := eng.Query(q)
		var resp QueryResponse
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatalf("invalid query response JSON %s: %v", raw, err)
		}
		if resp.OK || resp.Error == "" {
			t.Fatalf("expected error response for %s, got %s", q, raw)
		}
	}
	checkQueryErr(`{not-json`)
	checkQueryErr(`{"q":"nonexistent"}`)
	checkQueryErr(`{"q":"chat","chat_id":"bad"}`)
	checkQueryErr(`{"q":"chat","chat_id":"wa:999@s.whatsapp.net"}`)
	checkQueryErr(`{"q":"message","chat_id":"wa:999@s.whatsapp.net","id":""}`)
	checkQueryErr(`{"q":"message","chat_id":"wa:999@s.whatsapp.net","id":"m1"}`)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r QueryResponse
			if err := json.Unmarshal([]byte(eng.Query(`{"q":"accounts"}`)), &r); err != nil || !r.OK {
				t.Errorf("concurrent accounts query failed: %+v %v", r, err)
			}
			if err := json.Unmarshal([]byte(eng.Query(`{"q":"chats"}`)), &r); err != nil || !r.OK {
				t.Errorf("concurrent chats query failed: %+v %v", r, err)
			}
		}()
	}
	wg.Wait()

	eng.Stop()
	eng.Stop()
	if err := eng.Command(`{"cmd":"status"}`); err == nil {
		t.Fatal("expected error when sending command to stopped engine")
	}
	checkQueryErr(`{"q":"accounts"}`)
}

func TestPendingToSentAndFailedTransitions(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeSender{}

	var mu sync.Mutex
	var events []map[string]any
	eng, err := newTestEngine(dir, fake, fake, func(payload []byte) {
		var m map[string]any
		if json.Unmarshal(payload, &m) == nil {
			mu.Lock()
			events = append(events, m)
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	if err := eng.Command(`{"cmd":"send","chat_id":"wa:wa1:15551234567@s.whatsapp.net","text":"hello world","client_id":"cid-ok"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		msg, ok, err := eng.store.GetPendingByClientID("wa:wa1:15551234567@s.whatsapp.net", "cid-ok")
		if err == nil && ok && msg.Status == "sent" {
			if msg.ClientID != "cid-ok" || msg.Text != "hello world" {
				t.Fatalf("unexpected promoted message: %+v", msg)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for pending -> sent transition")
		}
		time.Sleep(10 * time.Millisecond)
	}

	fake.mu.Lock()
	fake.failErr = errors.New("network timeout")
	fake.failLeft = 0
	fake.mu.Unlock()

	if err := eng.Command(`{"cmd":"send","chat_id":"tg:user:55","text":"will fail","client_id":"cid-fail"}`); err != nil {
		t.Fatalf("send fail command: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for {
		msg, ok, err := eng.store.GetPendingByClientID("tg:user:55", "cid-fail")
		if err == nil && ok && msg.Status == "failed" {
			if msg.Error != "network timeout" || msg.ID != "pending:cid-fail" {
				t.Fatalf("unexpected failed message: %+v", msg)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for pending -> failed transition")
		}
		time.Sleep(10 * time.Millisecond)
	}

	fake.mu.Lock()
	fake.failErr = nil
	fake.mu.Unlock()

	if err := eng.Command(`{"cmd":"retry","chat_id":"tg:user:55","client_id":"cid-fail"}`); err != nil {
		t.Fatalf("retry command: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		msg, ok, err := eng.store.GetPendingByClientID("tg:user:55", "cid-fail")
		if err == nil && ok && msg.Status == "sent" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for retry -> sent transition")
		}
		time.Sleep(10 * time.Millisecond)
	}

	fake.mu.Lock()
	fake.failErr = errors.New("offline")
	fake.mu.Unlock()
	if err := eng.Command(`{"cmd":"send","chat_id":"tg:user:55","text":"drop me","client_id":"cid-drop"}`); err != nil {
		t.Fatalf("send drop command: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		msg, ok, _ := eng.store.GetPendingByClientID("tg:user:55", "cid-drop")
		if ok && msg.Status == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for failed message before cancel")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := eng.Command(`{"cmd":"cancel","chat_id":"tg:user:55","client_id":"cid-drop"}`); err != nil {
		t.Fatalf("cancel command: %v", err)
	}
	if _, ok, _ := eng.store.GetPendingByClientID("tg:user:55", "cid-drop"); ok {
		t.Fatal("canceled message should be removed")
	}

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	var sawChatsChanged, sawMsgsChanged bool
	for _, ev := range events {
		switch ev["type"] {
		case "chats_changed":
			sawChatsChanged = true
		case "messages_changed":
			sawMsgsChanged = true
		}
	}
	mu.Unlock()
	if !sawChatsChanged || !sawMsgsChanged {
		t.Fatalf("expected coalesced chats_changed and messages_changed events, got %+v", events)
	}
}

func TestIsRetryableSendError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"not connected", fmt.Errorf("%w: whatsapp", ErrNotConnected), true},
		{"deadline", context.DeadlineExceeded, true},
		{"network", &net.OpError{Op: "dial", Err: errors.New("connection refused")}, true},
		{"flood wait", tgerr.New(420, "FLOOD_WAIT_5"), true},
		{"permanent", errors.New("message too long"), false},
	}
	for _, tc := range cases {
		if got := isRetryableSendError(tc.err); got != tc.want {
			t.Fatalf("%s: isRetryableSendError(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}

func waitFor(t *testing.T, timeout time.Duration, label string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", label)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestOfflineSendRetriesWithStableNetID(t *testing.T) {
	old := sendRetryInitialBackoff
	sendRetryInitialBackoff = 5 * time.Millisecond
	defer func() { sendRetryInitialBackoff = old }()

	fake := &fakeSender{failErr: ErrNotConnected, failFinite: true, failLeft: 2}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "wa:wa1:15550001111@s.whatsapp.net"
	if err := eng.Command(`{"cmd":"send","chat_id":"` + chatID + `","text":"offline hello","client_id":"off-1"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}

	waitFor(t, 3*time.Second, "offline message to be sent", func() bool {
		msg, ok, err := eng.store.GetPendingByClientID(chatID, "off-1")
		return err == nil && ok && msg.Status == "sent"
	})

	fake.mu.Lock()
	attempts := fake.attempts
	sent := len(fake.sent)
	netIDs := append([]string(nil), fake.netIDs...)
	fake.mu.Unlock()

	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if sent != 1 {
		t.Fatalf("sent = %d, want exactly 1", sent)
	}
	if len(netIDs) != 3 {
		t.Fatalf("netIDs = %v, want 3 entries", netIDs)
	}
	for _, id := range netIDs {
		if id == "" || id != netIDs[0] {
			t.Fatalf("netIDs = %v, want one stable non-empty id", netIDs)
		}
	}
	if !strings.HasPrefix(netIDs[0], "3EB0") {
		t.Fatalf("whatsapp net id = %q, want 3EB0 prefix", netIDs[0])
	}
	var rows int
	if err := eng.store.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE client_id = 'off-1'`).Scan(&rows); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if rows != 1 {
		t.Fatalf("message rows for client_id = %d, want 1", rows)
	}
}

func TestOfflineSendCancelStopsRetries(t *testing.T) {
	old := sendRetryInitialBackoff
	sendRetryInitialBackoff = 5 * time.Millisecond
	defer func() { sendRetryInitialBackoff = old }()

	fake := &fakeSender{failErr: ErrNotConnected}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:77"
	if err := eng.Command(`{"cmd":"send","chat_id":"` + chatID + `","text":"stuck","client_id":"off-2"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}
	waitFor(t, 2*time.Second, "retries to start", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.attempts >= 2
	})

	if err := eng.Command(`{"cmd":"cancel","chat_id":"` + chatID + `","client_id":"off-2"}`); err != nil {
		t.Fatalf("cancel command: %v", err)
	}
	if _, ok, _ := eng.store.GetPendingByClientID(chatID, "off-2"); ok {
		t.Fatal("canceled message should be removed")
	}
	fake.mu.Lock()
	before := fake.attempts
	fake.mu.Unlock()
	time.Sleep(80 * time.Millisecond)
	fake.mu.Lock()
	after := fake.attempts
	sent := len(fake.sent)
	fake.mu.Unlock()
	if after > before {
		t.Fatalf("retries continued after cancel: %d -> %d", before, after)
	}
	if sent != 0 {
		t.Fatalf("sent = %d, want 0", sent)
	}
}

func TestResumePendingSendsSkipsExpired(t *testing.T) {
	fake := &fakeSender{}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	insert := func(id string, ts int64) {
		t.Helper()
		msg := StoredMessage{
			Message: Message{
				ID:         "pending:" + id,
				ChatID:     "tg:user:88",
				TS:         ts,
				Kind:       "text",
				Text:       id,
				Status:     "pending",
				ClientID:   id,
				SenderName: "me",
			},
			SendPayload: `{"kind":"text","text":"` + id + `"}`,
		}
		if err := eng.store.InsertPendingMessage(msg); err != nil {
			t.Fatalf("insert pending %s: %v", id, err)
		}
	}
	insert("recent", time.Now().UnixMilli())
	insert("stale", time.Now().Add(-8*24*time.Hour).UnixMilli())

	eng.resumePendingSends()

	waitFor(t, 2*time.Second, "recent pending to send", func() bool {
		msg, ok, err := eng.store.GetPendingByClientID("tg:user:88", "recent")
		return err == nil && ok && msg.Status == "sent"
	})
	msg, ok, err := eng.store.GetPendingByClientID("tg:user:88", "stale")
	if err != nil || !ok {
		t.Fatalf("stale pending row missing: ok=%v err=%v", ok, err)
	}
	if msg.Status != "failed" || msg.Error != "expired while offline" {
		t.Fatalf("stale row = %+v, want failed with expired while offline", msg)
	}
	fake.mu.Lock()
	netIDs := append([]string(nil), fake.netIDs...)
	fake.mu.Unlock()
	if len(netIDs) != 1 {
		t.Fatalf("attempts = %v, want only the recent row", netIDs)
	}
	if _, perr := strconv.ParseInt(netIDs[0], 10, 64); perr != nil {
		t.Fatalf("telegram net id %q is not an int64", netIDs[0])
	}
}

func TestQueryMediaRejectsOversizedDownload(t *testing.T) {
	dir := t.TempDir()
	eng, err := newTestEngine(dir, nil, nil, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	thumbPath := filepath.Join(dir, "thumb.jpg")
	if err := os.WriteFile(thumbPath, []byte("thumb"), 0o600); err != nil {
		t.Fatalf("write thumb: %v", err)
	}
	bigSize := maxInlineMediaBytes + 1
	msg := StoredMessage{
		Message: Message{
			ID:     "big-1",
			ChatID: "tg:user:99",
			TS:     time.Now().UnixMilli(),
			Kind:   "video",
			Media:  &MediaInfo{Mime: "video/mp4", Filename: "big.mp4", Size: bigSize},
			Status: "sent",
		},
		ThumbPath: thumbPath,
		ThumbMime: "image/jpeg",
	}
	if err := eng.store.InsertPendingMessage(msg); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	var resp QueryResponse
	if err := json.Unmarshal([]byte(eng.Query(`{"q":"media","chat_id":"tg:user:99","id":"big-1"}`)), &resp); err != nil {
		t.Fatalf("decode media response: %v", err)
	}
	if resp.OK {
		t.Fatalf("expected oversized media to be refused, got %+v", resp)
	}
	if want := fmt.Sprintf("media_too_large: %d", bigSize); !strings.Contains(resp.Error, want) {
		t.Fatalf("media error = %q, want it to contain %q", resp.Error, want)
	}

	var thumb struct {
		OK    bool        `json:"ok"`
		Data  MediaResult `json:"data"`
		Error string      `json:"error"`
	}
	if err := json.Unmarshal([]byte(eng.Query(`{"q":"media","chat_id":"tg:user:99","id":"big-1","thumbnail":true}`)), &thumb); err != nil {
		t.Fatalf("decode thumbnail response: %v", err)
	}
	if !thumb.OK || thumb.Data.Path != thumbPath {
		t.Fatalf("thumbnail query = %+v, want cached thumb %s", thumb, thumbPath)
	}
}

func TestLaunchSendExpiresStalePendingRow(t *testing.T) {
	fake := &fakeSender{}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:88"
	msg := StoredMessage{
		Message: Message{
			ID:         "pending:stale",
			ChatID:     chatID,
			TS:         time.Now().Add(-8 * 24 * time.Hour).UnixMilli(),
			Kind:       "text",
			Text:       "stale",
			Status:     "pending",
			ClientID:   "stale",
			SenderName: "me",
		},
		SendPayload: `{"kind":"text","text":"stale"}`,
	}
	if err := eng.store.InsertPendingMessage(msg); err != nil {
		t.Fatalf("insert pending: %v", err)
	}
	parsed, err := ParseChatID(chatID)
	if err != nil {
		t.Fatalf("parse chat id: %v", err)
	}
	eng.launchSend(fake, parsed, "stale", sendPayload{Kind: "text", Text: "stale"}, false)

	waitFor(t, 2*time.Second, "stale row to fail", func() bool {
		stored, ok, err := eng.store.GetPendingByClientID(chatID, "stale")
		return err == nil && ok && stored.Status == "failed"
	})
	stored, ok, err := eng.store.GetPendingByClientID(chatID, "stale")
	if err != nil || !ok {
		t.Fatalf("stale row missing: ok=%v err=%v", ok, err)
	}
	if stored.Error != "expired while offline" {
		t.Fatalf("stale row error = %q, want expired while offline", stored.Error)
	}
	fake.mu.Lock()
	attempts := fake.attempts
	fake.mu.Unlock()
	if attempts != 0 {
		t.Fatalf("sender attempts = %d, want 0", attempts)
	}
}

func TestRetryNudgesActiveSendLoop(t *testing.T) {
	old := sendRetryInitialBackoff
	sendRetryInitialBackoff = 10 * time.Second
	defer func() { sendRetryInitialBackoff = old }()

	fake := &fakeSender{failErr: ErrNotConnected}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:66"
	if err := eng.Command(`{"cmd":"send","chat_id":"` + chatID + `","text":"nudge me","client_id":"nudge-1"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}
	waitFor(t, 2*time.Second, "first send attempt", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.attempts >= 1
	})
	if err := eng.Command(`{"cmd":"retry","chat_id":"` + chatID + `","client_id":"nudge-1"}`); err != nil {
		t.Fatalf("retry command: %v", err)
	}
	waitFor(t, 300*time.Millisecond, "nudged send attempt", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.attempts >= 2
	})
}

func TestRetryKeepsSingleSendLoop(t *testing.T) {
	old := sendRetryInitialBackoff
	sendRetryInitialBackoff = 10 * time.Second
	defer func() { sendRetryInitialBackoff = old }()

	fake := &fakeSender{failErr: ErrNotConnected}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:65"
	if err := eng.Command(`{"cmd":"send","chat_id":"` + chatID + `","text":"single loop","client_id":"loop-1"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}
	waitFor(t, 2*time.Second, "first send attempt", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.attempts >= 1
	})
	fake.mu.Lock()
	before := fake.attempts
	fake.mu.Unlock()

	for i := 0; i < 6; i++ {
		if err := eng.Command(`{"cmd":"retry","chat_id":"` + chatID + `","client_id":"loop-1"}`); err != nil {
			t.Fatalf("retry command %d: %v", i, err)
		}
	}
	time.Sleep(300 * time.Millisecond)

	eng.sendMu.Lock()
	loops := len(eng.sendLoops)
	eng.sendMu.Unlock()
	if loops != 1 {
		t.Fatalf("active send loops = %d, want 1", loops)
	}
	fake.mu.Lock()
	after := fake.attempts
	fake.mu.Unlock()
	if after-before > 6 {
		t.Fatalf("attempts after retry burst = %d, want at most %d", after, before+6)
	}
	var rows int
	if err := eng.store.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE client_id = 'loop-1'`).Scan(&rows); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if rows != 1 {
		t.Fatalf("message rows for client_id = %d, want 1", rows)
	}
}

func TestManualRetryBypassesStaleExpiry(t *testing.T) {
	fake := &fakeSender{}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:99"
	msg := StoredMessage{
		Message: Message{
			ID:       "pending:old-failed",
			ChatID:   chatID,
			TS:       time.Now().Add(-10 * 24 * time.Hour).UnixMilli(),
			Kind:     "text",
			Text:     "retry me",
			Status:   "failed",
			ClientID: "old-failed",
			Error:    "network timeout",
		},
		SendPayload: `{"kind":"text","text":"retry me"}`,
	}
	if err := eng.store.InsertPendingMessage(msg); err != nil {
		t.Fatalf("insert failed row: %v", err)
	}
	if err := eng.Command(`{"cmd":"retry","chat_id":"` + chatID + `","client_id":"old-failed"}`); err != nil {
		t.Fatalf("retry command: %v", err)
	}
	waitFor(t, 2*time.Second, "manual retry to send", func() bool {
		stored, ok, err := eng.store.GetPendingByClientID(chatID, "old-failed")
		return err == nil && ok && stored.Status == "sent"
	})
}

func TestRetryAfterSendDoesNotResend(t *testing.T) {
	fake := &fakeSender{}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:44"
	if err := eng.Command(`{"cmd":"send","chat_id":"` + chatID + `","text":"once","client_id":"once-1"}`); err != nil {
		t.Fatalf("send command: %v", err)
	}
	waitFor(t, 2*time.Second, "message to be sent", func() bool {
		stored, ok, err := eng.store.GetPendingByClientID(chatID, "once-1")
		return err == nil && ok && stored.Status == "sent"
	})

	if err := eng.Command(`{"cmd":"retry","chat_id":"` + chatID + `","client_id":"once-1"}`); err == nil {
		t.Fatal("retry of an already-sent message should fail")
	}
	fake.mu.Lock()
	attempts := fake.attempts
	sent := len(fake.sent)
	fake.mu.Unlock()
	if attempts != 1 || sent != 1 {
		t.Fatalf("attempts=%d sent=%d, want exactly 1 each", attempts, sent)
	}
	stored, ok, err := eng.store.GetPendingByClientID(chatID, "once-1")
	if err != nil || !ok || stored.Status != "sent" {
		t.Fatalf("row after rejected retry = %+v (ok=%v err=%v)", stored, ok, err)
	}
}

func TestLaunchSendDropsPendingRowOnRandomIDDuplicate(t *testing.T) {
	fake := &fakeSender{failErr: tgerr.New(400, "RANDOM_ID_DUPLICATE")}
	eng, err := newTestEngine(t.TempDir(), fake, fake, nil)
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	chatID := "tg:user:77"
	msg := StoredMessage{
		Message: Message{
			ID:         "pending:dup",
			ChatID:     chatID,
			TS:         time.Now().UnixMilli(),
			Kind:       "text",
			Text:       "dup",
			Status:     "pending",
			ClientID:   "dup",
			SenderName: "me",
		},
		SendPayload: `{"kind":"text","text":"dup"}`,
	}
	if err := eng.store.InsertPendingMessage(msg); err != nil {
		t.Fatalf("insert pending: %v", err)
	}
	parsed, err := ParseChatID(chatID)
	if err != nil {
		t.Fatalf("parse chat id: %v", err)
	}
	eng.launchSend(fake, parsed, "dup", sendPayload{Kind: "text", Text: "dup"}, false)

	waitFor(t, 2*time.Second, "duplicate row to be dropped", func() bool {
		_, ok, err := eng.store.GetPendingByClientID(chatID, "dup")
		return err == nil && !ok
	})
}

func waitSent(t *testing.T, eng *Engine, chatID, clientID string) StoredMessage {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		msg, ok, err := eng.store.GetPendingByClientID(chatID, clientID)
		if err == nil && ok && msg.Status == "sent" && msg.ChatID == chatID {
			return msg
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s to be sent in %s: msg=%+v ok=%v err=%v", clientID, chatID, msg, ok, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSendMediaUsesOriginalFilenameAndSavesMeta(t *testing.T) {
	root := t.TempDir()
	fake := &fakeSender{meta: []byte("wa-media-meta")}
	eng, err := newTestEngine(filepath.Join(root, "engine"), fake, fake, func([]byte) {})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	staged := filepath.Join(root, "upload_tmp", "local_1_2_Report_final.pdf")
	if err := os.MkdirAll(filepath.Dir(staged), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(staged, []byte("pdf"), 0o600); err != nil {
		t.Fatalf("write staged: %v", err)
	}

	chatID := "wa:wa1:15551234567@s.whatsapp.net"
	cmd := `{"cmd":"send_media","chat_id":"` + chatID + `","path":` + strconv.Quote(staged) + `,"filename":"Report final.pdf","mime":"application/pdf","client_id":"local_1_2"}`
	if err := eng.Command(cmd); err != nil {
		t.Fatalf("send_media: %v", err)
	}
	msg := waitSent(t, eng, chatID, "local_1_2")

	fake.mu.Lock()
	names := append([]string(nil), fake.filenames...)
	fake.mu.Unlock()
	if len(names) != 1 || names[0] != "Report final.pdf" {
		t.Fatalf("network filename = %v, want [Report final.pdf]", names)
	}
	if msg.Media == nil || msg.Media.Filename != "Report final.pdf" {
		t.Fatalf("stored filename = %+v", msg.Media)
	}
	meta, ok, err := eng.store.GetMessageMediaMeta(chatID, msg.ID)
	if err != nil || !ok || string(meta.MediaMeta) != "wa-media-meta" {
		t.Fatalf("media meta after send = %q ok=%v err=%v", meta.MediaMeta, ok, err)
	}
}

func TestPendingSendSurvivesLIDChatMerge(t *testing.T) {
	lidChat := "wa:wa1:999@lid"
	pnChat := "wa:wa1:15550001111@s.whatsapp.net"
	fake := &fakeSender{}
	eng, err := newTestEngine(t.TempDir(), fake, fake, func([]byte) {})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()
	fake.onSend = func() {
		if merged, merr := eng.store.MergeWAChat(lidChat, pnChat); merr != nil || !merged {
			t.Errorf("MergeWAChat merged=%v err=%v", merged, merr)
		}
	}

	if err := eng.Command(`{"cmd":"send","chat_id":"` + lidChat + `","text":"hi","client_id":"local_9_1"}`); err != nil {
		t.Fatalf("send: %v", err)
	}
	msg := waitSent(t, eng, pnChat, "local_9_1")
	if msg.ID == "pending:local_9_1" {
		t.Fatalf("message was not promoted: %+v", msg)
	}
}

func TestSendMediaRemovesStagedUploadOnly(t *testing.T) {
	root := t.TempDir()
	fake := &fakeSender{}
	eng, err := newTestEngine(filepath.Join(root, "engine"), fake, fake, func([]byte) {})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	staged := filepath.Join(root, "upload_tmp", "up_1_a.png")
	original := filepath.Join(root, "a.png")
	for _, path := range []string{staged, original} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	chatID := "tg:user:5"
	cmd := `{"cmd":"send_media","chat_id":"` + chatID + `","path":` + strconv.Quote(staged) + `,"mime":"image/png","client_id":"up_0"}`
	if err := eng.Command(cmd); err != nil {
		t.Fatalf("send_media: %v", err)
	}
	waitSent(t, eng, chatID, "up_0")
	badCmd := `{"cmd":"send_media","chat_id":"` + chatID + `","path":` + strconv.Quote(original) + `,"mime":"image/png","client_id":"up_1"}`
	if err := eng.Command(badCmd); err == nil {
		t.Fatal("expected send_media outside upload_tmp to be rejected")
	}
	waitFor(t, 2*time.Second, "staged upload removal", func() bool {
		_, err := os.Stat(staged)
		return errors.Is(err, os.ErrNotExist)
	})
	if _, err := os.Stat(original); err != nil {
		t.Fatalf("original file outside upload_tmp removed: %v", err)
	}
}

func TestSendMediaRejectsOutsideUploadTmp(t *testing.T) {
	root := t.TempDir()
	fake := &fakeSender{}
	eng, err := newTestEngine(filepath.Join(root, "engine"), fake, fake, func([]byte) {})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	uploadDir := filepath.Join(root, "upload_tmp")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatalf("mkdir upload_tmp: %v", err)
	}
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	link := filepath.Join(uploadDir, "escape.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	traversal := filepath.Join(uploadDir, "..", "secret.txt")

	for i, path := range []string{outside, traversal, link} {
		cmd := `{"cmd":"send_media","chat_id":"tg:user:5","path":` + strconv.Quote(path) + `,"mime":"text/plain","client_id":"bad_` + strconv.Itoa(i) + `"}`
		if err := eng.Command(cmd); err == nil {
			t.Fatalf("expected error for path %q", path)
		}
	}
}

func TestClearMediaCacheCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "engine")
	fake := &fakeSender{}
	eng, err := newTestEngine(dir, fake, fake, func([]byte) {})
	if err != nil {
		t.Fatalf("newTestEngine: %v", err)
	}
	defer eng.Stop()

	mediaPath := writeCacheFile(t, filepath.Join(dir, "media"), "m.jpg", 128)
	avatarPath := writeCacheFile(t, filepath.Join(dir, "avatars"), "a.jpg", 64)
	insertCacheMessage(t, eng.store, "m1", 100, mediaPath, "")
	if _, err := eng.store.db.Exec(
		`INSERT INTO chats (id, network, avatar_path, avatar_mime) VALUES ('tg:user:1', 'telegram', ?, 'image/jpeg')`,
		avatarPath,
	); err != nil {
		t.Fatalf("insert chat: %v", err)
	}

	if err := eng.Command(`{"cmd":"clear_media_cache"}`); err != nil {
		t.Fatalf("clear_media_cache command: %v", err)
	}
	for _, p := range []string{mediaPath, avatarPath} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s to be removed, stat err = %v", p, err)
		}
	}
	info, err := eng.store.CacheInfo()
	if err != nil {
		t.Fatalf("CacheInfo: %v", err)
	}
	if info != (CacheInfo{}) {
		t.Fatalf("CacheInfo after clear = %+v, want zero", info)
	}
}
