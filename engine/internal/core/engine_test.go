package core

import (
	"encoding/json"
	"sync"
	"testing"
)

func TestParseCommandValidation(t *testing.T) {
	valid := []string{
		`{"cmd":"wa_login"}`,
		`{"cmd":"wa_logout"}`,
		`{"cmd":"tg_login","phone":"+15551234567"}`,
		`{"cmd":"tg_code","code":"12345"}`,
		`{"cmd":"tg_password","password":"secret"}`,
		`{"cmd":"tg_logout"}`,
		`{"cmd":"send","network":"whatsapp","chat_id":"123@s.whatsapp.net","text":"hi"}`,
		`{"cmd":"send","network":"telegram","chat_id":"user:1:2","text":"hi"}`,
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
		`{"cmd":"send","network":"whatsapp","chat_id":"","text":"hi"}`,
		`{"cmd":"send","network":"telegram","chat_id":"user:1:2","text":""}`,
	}
	for _, raw := range invalid {
		if _, err := ParseCommand(raw); err == nil {
			t.Fatalf("expected error for invalid command %s", raw)
		}
	}
}

func TestEngineDispatchAndStatus(t *testing.T) {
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

	eng.Stop()
	eng.Stop()
	if err := eng.Command(`{"cmd":"status"}`); err == nil {
		t.Fatal("expected error when sending command to stopped engine")
	}
}
