package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func newTestWASet(t *testing.T, dir string, emit func(any)) *waManagerSet {
	t.Helper()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	set, err := newWAManagerSet(context.Background(), dir, store, nil, nil, emit)
	if err != nil {
		t.Fatalf("newWAManagerSet: %v", err)
	}
	t.Cleanup(set.stop)
	return set
}

func TestWAManagerSetBootstrapsDefaultAccount(t *testing.T) {
	set := newTestWASet(t, t.TempDir(), func(any) {})

	infos := set.accountInfos()
	if len(infos) != 1 {
		t.Fatalf("expected exactly one whatsapp account, got %+v", infos)
	}
	info := infos[0]
	if info.Network != NetworkWhatsApp || info.Account != DefaultWAAccount || info.State != "logged_out" {
		t.Fatalf("unexpected default account: %+v", info)
	}
	if info.Label != "WhatsApp" {
		t.Fatalf("unexpected default label: %q", info.Label)
	}
	manager := set.manager(DefaultWAAccount)
	if manager == nil {
		t.Fatal("missing default whatsapp manager")
	}
	if manager.linked() || manager.client.IsConnected() {
		t.Fatal("default whatsapp manager should have no live client")
	}

	slug, err := set.store.ReserveWAAccount()
	if err != nil || slug != "wa2" {
		t.Fatalf("ReserveWAAccount after bootstrap = %q (err=%v)", slug, err)
	}
}

func TestWAManagerSetRoutesAccounts(t *testing.T) {
	dir := t.TempDir()
	seed, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore seed: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := seed.ReserveWAAccount(); err != nil {
			t.Fatalf("ReserveWAAccount %d: %v", i, err)
		}
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	set := newTestWASet(t, dir, func(any) {})

	first, err := set.forAccount("wa1")
	if err != nil || first == nil {
		t.Fatalf("route wa1: %v", err)
	}
	second, err := set.forAccount("wa2")
	if err != nil || second == nil {
		t.Fatalf("route wa2: %v", err)
	}
	if first == second {
		t.Fatal("wa1 and wa2 should route to distinct managers")
	}
	if _, err := set.forAccount("wa9"); err == nil || !strings.Contains(err.Error(), "wa9 is not linked") {
		t.Fatalf("wa9 route error = %v", err)
	}
	if _, err := set.sender("wa9"); err == nil || !strings.Contains(err.Error(), "wa9 is not linked") {
		t.Fatalf("wa9 sender error = %v", err)
	}
	if _, err := set.sender("wa1"); err == nil || !strings.Contains(err.Error(), "wa1 is not linked") {
		t.Fatalf("unlinked wa1 sender error = %v", err)
	}
}

func TestWAManagerSetLoginTargets(t *testing.T) {
	dir := t.TempDir()
	seed, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore seed: %v", err)
	}
	if _, err := seed.ReserveWAAccount(); err != nil {
		t.Fatalf("ReserveWAAccount: %v", err)
	}
	if err := seed.SetWAAccountJID("wa1", "15551234567@s.whatsapp.net", "Alice"); err != nil {
		t.Fatalf("SetWAAccountJID: %v", err)
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	var mu sync.Mutex
	var events []EventError
	set := newTestWASet(t, dir, func(v any) {
		if evt, ok := v.(EventError); ok {
			mu.Lock()
			events = append(events, evt)
			mu.Unlock()
		}
	})

	if target := set.loginTarget(""); target == nil || target.slug != "wa2" {
		t.Fatalf("add-account login should reserve a new slug, got %+v", target)
	}
	if target := set.loginTarget("wa1"); target == nil || target.slug != "wa1" {
		t.Fatalf("per-account login should target wa1, got %+v", target)
	}
	if set.loginTarget("wa9") != nil {
		t.Fatal("unknown account should not have a login target")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 || events[0].Account != "wa9" || !strings.Contains(events[0].Message, "wa9 is not linked") {
		t.Fatalf("unexpected error events: %+v", events)
	}
}

func TestWAManagerSetAccountStateIsolation(t *testing.T) {
	dir := t.TempDir()
	seed, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore seed: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := seed.ReserveWAAccount(); err != nil {
			t.Fatalf("ReserveWAAccount %d: %v", i, err)
		}
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	set := newTestWASet(t, dir, func(any) {})
	second := set.manager("wa2")
	if second == nil {
		t.Fatal("missing wa2 manager")
	}
	second.setState("connected", "15550002222@s.whatsapp.net")

	firstInfo := set.manager("wa1").accountInfo()
	if firstInfo.State != "logged_out" || firstInfo.ID != "" {
		t.Fatalf("wa1 state changed with wa2: %+v", firstInfo)
	}
	secondInfo := second.accountInfo()
	if secondInfo.State != "connected" || secondInfo.ID != "15550002222@s.whatsapp.net" {
		t.Fatalf("wa2 state not applied: %+v", secondInfo)
	}

	infos := set.accountInfos()
	if len(infos) != 2 {
		t.Fatalf("expected two whatsapp accounts, got %+v", infos)
	}
	byAccount := make(map[string]AccountInfo, len(infos))
	for _, info := range infos {
		byAccount[info.Account] = info
	}
	if byAccount["wa1"].State != "logged_out" || byAccount["wa2"].State != "connected" {
		t.Fatalf("account states not isolated: %+v", infos)
	}

	storeInfos, err := set.store.ListAccounts()
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	stored := make(map[string]AccountInfo)
	for _, info := range storeInfos {
		if info.Network == NetworkWhatsApp {
			stored[info.Account] = info
		}
	}
	if stored["wa1"].State != "logged_out" || stored["wa1"].ID != "" {
		t.Fatalf("stored wa1 state = %+v", stored["wa1"])
	}
	if stored["wa2"].State != "connected" || stored["wa2"].ID != "15550002222@s.whatsapp.net" {
		t.Fatalf("stored wa2 state = %+v", stored["wa2"])
	}
}

func TestEngineWAAccountRouting(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	set, err := newWAManagerSet(context.Background(), dir, store, nil, nil, func(any) {})
	if err != nil {
		_ = store.Close()
		t.Fatalf("newWAManagerSet: %v", err)
	}
	fake := &fakeSender{}
	eng := &Engine{
		ctx:      context.Background(),
		cancel:   func() {},
		dataDir:  dir,
		store:    store,
		wa:       set,
		tgSender: fake,
		onEvent:  func([]byte) {},
	}
	eng.batcher = newEventBatcher(eng.emit, 10*time.Millisecond)
	eng.typing = newTypingTracker(eng.emit, time.Second)
	t.Cleanup(func() {
		set.stop()
		eng.batcher.stop()
		eng.typing.stop()
		_ = store.Close()
	})

	noop := func(NetworkSender) error { return nil }
	if err := eng.dispatchAsync("wa:wa1:15551234567@s.whatsapp.net", noop); err == nil || !strings.Contains(err.Error(), "wa1 is not linked") {
		t.Fatalf("dispatch to unlinked wa1 = %v", err)
	}
	if err := eng.dispatchAsync("wa:wa9:15551234567@s.whatsapp.net", noop); err == nil || !strings.Contains(err.Error(), "wa9 is not linked") {
		t.Fatalf("dispatch to unknown wa9 = %v", err)
	}
	if err := eng.handleSendCommand(Command{ChatID: "wa:wa9:15551234567@s.whatsapp.net", Text: "hi", ClientID: "c-wa"}); err == nil || !strings.Contains(err.Error(), "wa9 is not linked") {
		t.Fatalf("send to unknown wa9 = %v", err)
	}
	if _, ok, _ := store.GetPendingByClientID("wa:wa9:15551234567@s.whatsapp.net", "c-wa"); ok {
		t.Fatal("send to unknown account should not queue a pending message")
	}

	if err := eng.Command(`{"cmd":"send","chat_id":"tg:user:55","text":"hello","client_id":"c-tg"}`); err != nil {
		t.Fatalf("telegram send: %v", err)
	}
	eng.wg.Wait()
	msg, ok, err := store.GetPendingByClientID("tg:user:55", "c-tg")
	if err != nil || !ok || msg.Status != "sent" || msg.Text != "hello" {
		t.Fatalf("telegram send did not route: msg=%+v ok=%v err=%v", msg, ok, err)
	}
}

func TestWANewClientRetriesInitialConnect(t *testing.T) {
	set := newTestWASet(t, t.TempDir(), func(any) {})
	w := set.manager("wa1")
	if w == nil {
		t.Fatal("default account missing")
	}
	cli := w.newClient(w.container.NewDevice())
	if !cli.InitialAutoReconnect || !cli.EnableAutoReconnect {
		t.Fatalf("initial=%v enable=%v", cli.InitialAutoReconnect, cli.EnableAutoReconnect)
	}
}

func TestExtractWAEventContentViewOnce(t *testing.T) {
	msg := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption:  proto.String("secret"),
		Mimetype: proto.String("image/jpeg"),
	}}
	kind, text, media, _, store := extractWAEventContent(&events.Message{Message: msg, IsViewOnce: true})
	if kind != "text" || text != waViewOnceBody || media != nil || store {
		t.Fatalf("view once: %q %q %v %v", kind, text, media, store)
	}
	kind, text, media, _, store = extractWAEventContent(&events.Message{Message: msg})
	if kind != "image" || text != "secret" || media == nil || !store {
		t.Fatalf("normal: %q %q %v %v", kind, text, media, store)
	}
}
