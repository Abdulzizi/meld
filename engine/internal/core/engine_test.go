package core

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeSender struct {
	mu      sync.Mutex
	failErr error
	nextID  int
	sent    []string
}

func (f *fakeSender) SendText(chatID, text, replyTo, clientID string, mentions []Mention) (string, int64, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		return "", 0, 0, f.failErr
	}
	f.nextID++
	f.sent = append(f.sent, text)
	return "srv-" + clientID, time.Now().UnixMilli(), int64(f.nextID), nil
}

func (f *fakeSender) SendMedia(chatID, path, mime, caption string, voice bool, durationMS int64, replyTo, clientID string) (string, int64, int64, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		return "", 0, 0, "", f.failErr
	}
	f.nextID++
	return "srv-med-" + clientID, time.Now().UnixMilli(), int64(f.nextID), path, nil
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
		msg, ok, err := eng.store.GetMessage("wa:wa1:15551234567@s.whatsapp.net", "srv-cid-ok")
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
		msg, ok, err := eng.store.GetMessage("tg:user:55", "srv-cid-fail")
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
