package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
)

type waManagerSet struct {
	ctx     context.Context
	cancel  context.CancelFunc
	dataDir string
	store   *Store
	batcher *eventBatcher
	typing  *typingTracker
	emit    func(any)

	container *sqlstore.Container

	mu       sync.Mutex
	managers map[string]*waManager
	order    []string
}

type waManager struct {
	ctx     context.Context
	cancel  context.CancelFunc
	dataDir string
	store   *Store
	batcher *eventBatcher
	typing  *typingTracker
	emit    func(any)
	slug    string

	container *sqlstore.Container

	mu          sync.Mutex
	client      *whatsmeow.Client
	state       string
	jid         string
	pushName    string
	loginCancel context.CancelFunc
	stopped     bool
	groupNames  map[string]string
	wg          sync.WaitGroup

	membersMu    sync.Mutex
	membersCache map[string]memberCacheEntry
}

func newWAManagerSet(parentCtx context.Context, dataDir string, store *Store, batcher *eventBatcher, typing *typingTracker, emit func(any)) (*waManagerSet, error) {
	ctx, cancel := context.WithCancel(parentCtx)
	waStore.DeviceProps.HistorySyncConfig.FullSyncDaysLimit = proto.Uint32(90)

	dbPath := filepath.Join(dataDir, "whatsapp.db")
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
	container, err := sqlstore.New(ctx, "sqlite", dsn, waLibLogger)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open whatsapp store: %w", err)
	}
	s := &waManagerSet{
		ctx:       ctx,
		cancel:    cancel,
		dataDir:   dataDir,
		store:     store,
		batcher:   batcher,
		typing:    typing,
		emit:      emit,
		container: container,
		managers:  make(map[string]*waManager),
	}
	if err := s.load(); err != nil {
		s.stop()
		return nil, err
	}
	return s, nil
}

func (s *waManagerSet) load() error {
	accounts, err := s.store.ListWAAccounts()
	if err != nil {
		return fmt.Errorf("list whatsapp accounts: %w", err)
	}
	if len(accounts) == 0 {
		if _, err := s.store.ReserveWAAccount(); err != nil {
			return fmt.Errorf("create default whatsapp account: %w", err)
		}
		if accounts, err = s.store.ListWAAccounts(); err != nil {
			return fmt.Errorf("list whatsapp accounts: %w", err)
		}
	}
	devices, err := s.container.GetAllDevices(s.ctx)
	if err != nil {
		return fmt.Errorf("list whatsapp devices: %w", err)
	}
	linked := make(map[string]bool, len(accounts))
	for _, acc := range accounts {
		if acc.JID != "" {
			linked[acc.JID] = true
		}
	}
	claimed := make(map[string]bool, len(accounts))
	for _, acc := range accounts {
		var device *waStore.Device
		if acc.JID != "" {
			for _, d := range devices {
				if d.ID == nil || claimed[d.ID.ToNonAD().String()] {
					continue
				}
				if d.ID.ToNonAD().String() == acc.JID {
					device = d
					claimed[acc.JID] = true
					break
				}
			}
		}
		if device == nil {
			device = s.container.NewDevice()
		}
		s.addManager(acc.Slug, device)
	}
	for _, d := range devices {
		if d.ID == nil {
			continue
		}
		jid := d.ID.ToNonAD().String()
		if linked[jid] {
			continue
		}
		slug, rerr := s.store.ReserveWAAccount()
		if rerr != nil {
			return fmt.Errorf("reserve whatsapp account: %w", rerr)
		}
		if werr := s.store.SetWAAccountJID(slug, jid, d.PushName); werr != nil {
			return fmt.Errorf("adopt whatsapp device: %w", werr)
		}
		s.addManager(slug, d)
	}
	return nil
}

func (s *waManagerSet) addManager(slug string, device *waStore.Device) *waManager {
	s.mu.Lock()
	existing, ok := s.managers[slug]
	s.mu.Unlock()
	if ok {
		return existing
	}
	w := newWAManager(s.ctx, s.dataDir, s.store, s.batcher, s.typing, s.emit, s.container, slug, device)
	s.mu.Lock()
	s.managers[slug] = w
	s.order = append(s.order, slug)
	s.mu.Unlock()
	return w
}

func (s *waManagerSet) manager(account string) *waManager {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.managers[account]
}

func (s *waManagerSet) slugs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

func (s *waManagerSet) forAccount(account string) (*waManager, error) {
	if w := s.manager(account); w != nil {
		return w, nil
	}
	return nil, fmt.Errorf("whatsapp account %s is not linked", account)
}

func (s *waManagerSet) sender(account string) (NetworkSender, error) {
	w, err := s.forAccount(account)
	if err != nil {
		return nil, err
	}
	if !w.linked() {
		return nil, fmt.Errorf("whatsapp account %s is not linked", account)
	}
	return w, nil
}

func (s *waManagerSet) accountInfos() []AccountInfo {
	slugs := s.slugs()
	infos := make([]AccountInfo, 0, len(slugs))
	for _, slug := range slugs {
		if w := s.manager(slug); w != nil {
			infos = append(infos, w.accountInfo())
		}
	}
	return infos
}

func (s *waManagerSet) emitStates() {
	for _, slug := range s.slugs() {
		if w := s.manager(slug); w != nil {
			w.emitState()
		}
	}
}

func (s *waManagerSet) login(account string) {
	if s.ctx.Err() != nil {
		return
	}
	w := s.loginTarget(account)
	if w == nil {
		return
	}
	if account != "" {
		w.relink()
		return
	}
	w.login()
}

func (s *waManagerSet) loginTarget(account string) *waManager {
	if account != "" {
		w := s.manager(account)
		if w == nil {
			s.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: account, Message: fmt.Sprintf("whatsapp account %s is not linked", account)})
		}
		return w
	}
	if accounts, err := s.store.ListWAAccounts(); err == nil {
		for _, acc := range accounts {
			if acc.JID != "" {
				continue
			}
			if w := s.manager(acc.Slug); w != nil && !w.linked() {
				return w
			}
		}
	}
	return s.reserveManager()
}

func (s *waManagerSet) reserveManager() *waManager {
	slug, err := s.store.ReserveWAAccount()
	if err != nil {
		s.emit(EventError{Type: "error", Network: NetworkWhatsApp, Message: err.Error()})
		return nil
	}
	return s.addManager(slug, s.container.NewDevice())
}

func (s *waManagerSet) logout(account string) {
	if account != "" {
		w := s.manager(account)
		if w == nil {
			s.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: account, Message: fmt.Sprintf("whatsapp account %s is not linked", account)})
			return
		}
		w.logout()
		return
	}
	for _, slug := range s.slugs() {
		if w := s.manager(slug); w != nil {
			w.logout()
		}
	}
}

func (s *waManagerSet) stop() {
	s.cancel()
	for _, slug := range s.slugs() {
		if w := s.manager(slug); w != nil {
			w.stop()
		}
	}
	if s.container != nil {
		_ = s.container.Close()
	}
}

func newWAManager(parentCtx context.Context, dataDir string, store *Store, batcher *eventBatcher, typing *typingTracker, emit func(any), container *sqlstore.Container, slug string, device *waStore.Device) *waManager {
	ctx, cancel := context.WithCancel(parentCtx)
	w := &waManager{
		ctx:          ctx,
		cancel:       cancel,
		dataDir:      dataDir,
		store:        store,
		batcher:      batcher,
		typing:       typing,
		emit:         emit,
		slug:         slug,
		container:    container,
		state:        "logged_out",
		groupNames:   make(map[string]string),
		membersCache: make(map[string]memberCacheEntry),
	}
	client := w.newClient(device)
	w.client = client

	if device.ID != nil {
		jid := device.ID.ToNonAD().String()
		w.state = "connecting"
		w.jid = jid
		w.pushName = device.PushName
		_ = store.SetAccount(NetworkWhatsApp, w.slug, "connecting", jid, device.PushName)
		w.emitState()
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			if err := client.Connect(); err != nil && ctx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: slug, Message: err.Error()})
			}
		}()
	} else {
		_ = store.SetAccount(NetworkWhatsApp, w.slug, "logged_out", "", "")
	}

	return w
}

func (w *waManager) newClient(device *waStore.Device) *whatsmeow.Client {
	client := whatsmeow.NewClient(device, waLibLogger)
	client.AddEventHandler(w.handleEvent)
	client.InitialAutoReconnect = true
	return client
}

func (w *waManager) linked() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client != nil && w.client.Store != nil && w.client.Store.ID != nil
}

func (w *waManager) setState(state, jid string) {
	w.mu.Lock()
	w.state = state
	w.jid = jid
	cli := w.client
	pushName := w.pushName
	if cli != nil && cli.Store != nil && cli.Store.PushName != "" {
		pushName = cli.Store.PushName
		w.pushName = pushName
	}
	if state == "logged_out" {
		pushName = ""
		w.pushName = ""
	}
	w.mu.Unlock()
	if w.store != nil {
		_ = w.store.SetAccount(NetworkWhatsApp, w.slug, state, jid, pushName)
	}
	w.emit(EventWAState{Type: "wa_state", Account: w.slug, State: state, JID: jid})
}

func (w *waManager) emitState() {
	w.mu.Lock()
	state := w.state
	jid := w.jid
	w.mu.Unlock()
	w.emit(EventWAState{Type: "wa_state", Account: w.slug, State: state, JID: jid})
}

func (w *waManager) chatID(jid types.JID) string {
	slug := w.slug
	if slug == "" {
		slug = DefaultWAAccount
	}
	return FormatWAChatID(slug, jid)
}

func (w *waManager) accountInfo() AccountInfo {
	w.mu.Lock()
	state := w.state
	jid := w.jid
	name := w.pushName
	cli := w.client
	if cli != nil && cli.Store != nil && cli.Store.PushName != "" {
		name = cli.Store.PushName
	}
	w.mu.Unlock()
	if state == "logged_out" {
		jid = ""
		name = ""
	}
	slug := w.slug
	if slug == "" {
		slug = DefaultWAAccount
	}
	label := waAccountLabel("", jid)
	if w.store != nil {
		if stored, err := w.store.WAAccountLabel(slug); err == nil {
			label = stored
		}
	}
	return AccountInfo{
		Network: NetworkWhatsApp,
		Account: slug,
		State:   state,
		ID:      jid,
		Name:    name,
		Label:   label,
	}
}

func (w *waManager) login() {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	cli := w.client
	if cli != nil && cli.Store != nil && cli.Store.ID != nil {
		jid := cli.Store.ID.ToNonAD().String()
		if cli.IsConnected() {
			w.mu.Unlock()
			w.setState("connected", jid)
			return
		}
		w.mu.Unlock()
		w.setState("connecting", jid)
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			if err := cli.Connect(); err != nil && w.ctx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: err.Error()})
			}
		}()
		return
	}

	if w.loginCancel != nil {
		w.loginCancel()
		w.loginCancel = nil
	}
	w.mu.Unlock()

	if cli != nil && cli.IsConnected() {
		cli.Disconnect()
	}

	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	loginCtx, cancel := context.WithCancel(w.ctx)
	w.loginCancel = cancel
	cli = w.client
	w.mu.Unlock()

	w.setState("pairing", "")

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()

		qrChan, err := cli.GetQRChannel(loginCtx)
		if err != nil {
			if loginCtx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: err.Error()})
			}
			return
		}
		if err := cli.Connect(); err != nil {
			if loginCtx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: err.Error()})
			}
			return
		}
		for item := range qrChan {
			if loginCtx.Err() != nil {
				return
			}
			switch {
			case item.Event == "code":
				w.emit(EventWAQR{Type: "wa_qr", Account: w.slug, Code: item.Code})
			case item == whatsmeow.QRChannelSuccess:
				w.persistLink(cli)
				return
			case item == whatsmeow.QRChannelTimeout:
				cli.Disconnect()
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: "QR pairing timed out"})
				return
			case item.Event == "error":
				cli.Disconnect()
				w.setState("logged_out", "")
				if item.Error != nil {
					w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: item.Error.Error()})
				}
				return
			default:
				cli.Disconnect()
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: fmt.Sprintf("pairing ended: %s", item.Event)})
				return
			}
		}
	}()
}

func (w *waManager) persistLink(cli *whatsmeow.Client) {
	jid := ""
	pushName := ""
	if cli != nil && cli.Store != nil && cli.Store.ID != nil {
		jid = cli.Store.ID.ToNonAD().String()
		pushName = cli.Store.PushName
	}
	if jid == "" {
		return
	}
	if w.store != nil {
		_ = w.store.SetWAAccountJID(w.slug, jid, pushName)
		_ = w.store.SetAccount(NetworkWhatsApp, w.slug, "connected", jid, pushName)
	}
	w.setState("connected", jid)
}

func (w *waManager) relink() {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.mu.Lock()
		if w.stopped {
			w.mu.Unlock()
			return
		}
		if w.loginCancel != nil {
			w.loginCancel()
			w.loginCancel = nil
		}
		old := w.client
		w.mu.Unlock()

		if old != nil && old.Store != nil && old.Store.ID != nil {
			w.login()
			return
		}
		if old != nil {
			old.Disconnect()
		}

		w.mu.Lock()
		if w.stopped {
			w.mu.Unlock()
			return
		}
		w.client = w.newClient(w.container.NewDevice())
		w.jid = ""
		w.pushName = ""
		w.mu.Unlock()
		w.login()
	}()
}

func (w *waManager) deviceLocked() *waStore.Device {
	if w.jid != "" {
		devices, err := w.container.GetAllDevices(w.ctx)
		if err == nil {
			for _, d := range devices {
				if d.ID != nil && d.ID.ToNonAD().String() == w.jid {
					return d
				}
			}
		}
	}
	return w.container.NewDevice()
}

func (w *waManager) resetClientLocked() {
	w.client = w.newClient(w.deviceLocked())
}

func (w *waManager) logout() {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.mu.Lock()
		if w.stopped {
			w.mu.Unlock()
			return
		}
		if w.loginCancel != nil {
			w.loginCancel()
			w.loginCancel = nil
		}
		cli := w.client
		w.mu.Unlock()

		if cli != nil {
			if cli.Store != nil && cli.Store.ID != nil {
				if err := cli.Logout(w.ctx); err != nil {
					cli.Disconnect()
					_ = cli.Store.Delete(w.ctx)
				}
			} else {
				cli.Disconnect()
			}
		}

		w.mu.Lock()
		if !w.stopped {
			w.resetClientLocked()
		}
		w.mu.Unlock()

		purged, err := w.store.PurgeChats("wa:" + w.slug + ":")
		if err != nil {
			w.emit(EventError{Type: "error", Network: NetworkWhatsApp, Account: w.slug, Message: err.Error()})
		}
		for _, id := range purged {
			w.batcher.markChat(id)
		}

		if w.ctx.Err() == nil {
			w.setState("logged_out", "")
		}
	}()
}

func (w *waManager) connectedClient() (*whatsmeow.Client, error) {
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli == nil || cli.Store == nil || cli.Store.ID == nil || !cli.IsConnected() {
		return nil, fmt.Errorf("%w: whatsapp", ErrNotConnected)
	}
	return cli, nil
}

func waSendExtra(netID string) whatsmeow.SendRequestExtra {
	if netID == "" {
		return whatsmeow.SendRequestExtra{}
	}
	return whatsmeow.SendRequestExtra{ID: types.MessageID(netID)}
}

func (w *waManager) isSkippedJID(jid types.JID) bool {
	if jid.IsEmpty() {
		return true
	}
	if jid == types.StatusBroadcastJID || jid.IsBroadcastList() {
		return true
	}
	if jid.Server == types.NewsletterServer || jid.Server == types.BroadcastServer {
		return true
	}
	return false
}

func (w *waManager) canonicalChatJID(ctx context.Context, cli *whatsmeow.Client, chatJID, altJID types.JID) types.JID {
	chatJID = chatJID.ToNonAD()
	if chatJID.Server == types.HiddenUserServer {
		if !altJID.IsEmpty() && altJID.ToNonAD().Server == types.DefaultUserServer {
			pn := altJID.ToNonAD()
			if cli != nil {
				cli.StoreLIDPNMapping(ctx, chatJID, pn)
			}
			w.mergeLIDChat(chatJID, pn)
			return pn
		}
		if cli != nil && cli.Store != nil && cli.Store.LIDs != nil {
			if pn, err := cli.Store.LIDs.GetPNForLID(ctx, chatJID); err == nil && !pn.IsEmpty() {
				pn = pn.ToNonAD()
				w.mergeLIDChat(chatJID, pn)
				return pn
			}
		}
	} else if chatJID.Server == types.DefaultUserServer && !altJID.IsEmpty() && altJID.ToNonAD().Server == types.HiddenUserServer {
		lid := altJID.ToNonAD()
		if cli != nil {
			cli.StoreLIDPNMapping(ctx, lid, chatJID)
		}
		w.mergeLIDChat(lid, chatJID)
	}
	return chatJID
}

func (w *waManager) mergeLIDChat(lid, pn types.JID) {
	if w.store == nil {
		return
	}
	oldID := w.chatID(lid)
	newID := w.chatID(pn)
	if merged, err := w.store.MergeWAChat(oldID, newID); err == nil && merged {
		w.batcher.markChat(newID)
		w.batcher.markChat(oldID)
	}
}

func (w *waManager) resolveSendTargetJID(ctx context.Context, cli *whatsmeow.Client, chatID string) (types.JID, string, error) {
	parsed, err := ParseChatID(chatID)
	if err != nil {
		return types.EmptyJID, "", err
	}
	if parsed.Network != NetworkWhatsApp {
		return types.EmptyJID, "", fmt.Errorf("not a whatsapp chat_id: %s", chatID)
	}
	jid := w.canonicalChatJID(ctx, cli, parsed.WAJID, types.EmptyJID)
	return jid, w.chatID(jid), nil
}

func (w *waManager) buildReplyContextInfo(chatID, replyToID string) *waE2E.ContextInfo {
	if replyToID == "" || w.store == nil {
		return nil
	}
	quoted, ok, err := w.store.GetMessage(chatID, replyToID)
	if err != nil || !ok {
		return &waE2E.ContextInfo{
			StanzaID: proto.String(replyToID),
		}
	}
	participant := quoted.SenderID
	if quoted.FromMe {
		w.mu.Lock()
		cli := w.client
		w.mu.Unlock()
		if cli != nil && cli.Store != nil && cli.Store.ID != nil {
			participant = cli.Store.ID.ToNonAD().String()
		}
	}
	preview := BuildPreviewText(quoted.Kind, quoted.Text)
	ci := &waE2E.ContextInfo{
		StanzaID: proto.String(replyToID),
		QuotedMessage: &waE2E.Message{
			Conversation: proto.String(preview),
		},
	}
	if participant != "" {
		ci.Participant = proto.String(participant)
	}
	return ci
}

func applyWAMentions(text string, mentions []Mention) (string, []string) {
	if len(mentions) == 0 {
		return text, nil
	}
	type replacement struct {
		start int
		end   int
		text  string
	}
	runes := []rune(text)
	repls := make([]replacement, 0, len(mentions))
	jids := make([]string, 0, len(mentions))
	seen := make(map[string]bool, len(mentions))
	for _, mention := range mentions {
		jid, err := types.ParseJID(strings.TrimSpace(mention.ID))
		if err != nil || jid.User == "" || mention.Length <= 0 || mention.Offset < 0 {
			continue
		}
		start := utf16ToRuneIndex(runes, mention.Offset)
		end := utf16ToRuneIndex(runes, mention.Offset+mention.Length)
		if start < 0 || end > len(runes) || start >= end {
			continue
		}
		repls = append(repls, replacement{start: start, end: end, text: "@" + jid.User})
		normalized := jid.ToNonAD().String()
		if !seen[normalized] {
			seen[normalized] = true
			jids = append(jids, normalized)
		}
	}
	sort.Slice(repls, func(i, j int) bool { return repls[i].start > repls[j].start })
	for _, r := range repls {
		runes = append(runes[:r.start], append([]rune(r.text), runes[r.end:]...)...)
	}
	return string(runes), jids
}

func (w *waManager) SendText(chatID, text, replyTo, netID string, mentions []Mention) (string, int64, int64, error) {
	cli, err := w.connectedClient()
	if err != nil {
		return "", 0, 0, err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return "", 0, 0, err
	}
	networkText, mentionedJIDs := applyWAMentions(text, mentions)
	ci := w.buildReplyContextInfo(canonicalID, replyTo)
	if len(mentionedJIDs) > 0 {
		if ci == nil {
			ci = &waE2E.ContextInfo{}
		}
		ci.MentionedJID = mentionedJIDs
	}
	var msg *waE2E.Message
	if ci != nil {
		msg = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(networkText),
				ContextInfo: ci,
			},
		}
	} else {
		msg = &waE2E.Message{
			Conversation: proto.String(networkText),
		}
	}
	resp, err := cli.SendMessage(w.ctx, jid, msg, waSendExtra(netID))
	if err != nil {
		return "", 0, 0, err
	}
	ts := resp.Timestamp.UnixMilli()
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}
	return resp.ID, ts, 0, nil
}

func (w *waManager) SendMedia(chatID, path, mime, caption string, voice bool, durationMS int64, replyTo, netID string) (string, int64, int64, string, error) {
	cli, err := w.connectedClient()
	if err != nil {
		return "", 0, 0, "", err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return "", 0, 0, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, 0, "", err
	}
	ci := w.buildReplyContextInfo(canonicalID, replyTo)
	var waMsg *waE2E.Message
	effectiveMime := mime
	switch {
	case voice:
		if effectiveMime == "" || !strings.Contains(effectiveMime, "opus") {
			effectiveMime = "audio/ogg; codecs=opus"
		}
		up, uerr := cli.Upload(w.ctx, data, whatsmeow.MediaAudio)
		if uerr != nil {
			return "", 0, 0, "", uerr
		}
		secs := uint32(durationMS / 1000)
		waMsg = &waE2E.Message{
			AudioMessage: &waE2E.AudioMessage{
				URL:           &up.URL,
				DirectPath:    &up.DirectPath,
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    &up.FileLength,
				Mimetype:      proto.String(effectiveMime),
				PTT:           proto.Bool(true),
				Seconds:       proto.Uint32(secs),
				ContextInfo:   ci,
			},
		}
	case strings.HasPrefix(mime, "image/"):
		up, uerr := cli.Upload(w.ctx, data, whatsmeow.MediaImage)
		if uerr != nil {
			return "", 0, 0, "", uerr
		}
		var capPtr *string
		if caption != "" {
			capPtr = proto.String(caption)
		}
		waMsg = &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				URL:           &up.URL,
				DirectPath:    &up.DirectPath,
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    &up.FileLength,
				Mimetype:      proto.String(effectiveMime),
				Caption:       capPtr,
				ContextInfo:   ci,
			},
		}
	case strings.HasPrefix(mime, "video/"):
		up, uerr := cli.Upload(w.ctx, data, whatsmeow.MediaVideo)
		if uerr != nil {
			return "", 0, 0, "", uerr
		}
		var capPtr *string
		if caption != "" {
			capPtr = proto.String(caption)
		}
		secs := uint32(durationMS / 1000)
		waMsg = &waE2E.Message{
			VideoMessage: &waE2E.VideoMessage{
				URL:              &up.URL,
				DirectPath:       &up.DirectPath,
				MediaKey:         up.MediaKey,
				FileEncSHA256:    up.FileEncSHA256,
				FileSHA256:       up.FileSHA256,
				FileLength:       &up.FileLength,
				Mimetype:         proto.String(effectiveMime),
				Caption:          capPtr,
				Seconds:          proto.Uint32(secs),
				StreamingSidecar: up.StreamingSidecar,
				ContextInfo:      ci,
			},
		}
	case strings.HasPrefix(mime, "audio/"):
		up, uerr := cli.Upload(w.ctx, data, whatsmeow.MediaAudio)
		if uerr != nil {
			return "", 0, 0, "", uerr
		}
		secs := uint32(durationMS / 1000)
		waMsg = &waE2E.Message{
			AudioMessage: &waE2E.AudioMessage{
				URL:           &up.URL,
				DirectPath:    &up.DirectPath,
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    &up.FileLength,
				Mimetype:      proto.String(effectiveMime),
				PTT:           proto.Bool(false),
				Seconds:       proto.Uint32(secs),
				ContextInfo:   ci,
			},
		}
	default:
		up, uerr := cli.Upload(w.ctx, data, whatsmeow.MediaDocument)
		if uerr != nil {
			return "", 0, 0, "", uerr
		}
		filename := filepath.Base(path)
		var capPtr *string
		if caption != "" {
			capPtr = proto.String(caption)
		}
		waMsg = &waE2E.Message{
			DocumentMessage: &waE2E.DocumentMessage{
				URL:           &up.URL,
				DirectPath:    &up.DirectPath,
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    &up.FileLength,
				Mimetype:      proto.String(effectiveMime),
				FileName:      proto.String(filename),
				Title:         proto.String(filename),
				Caption:       capPtr,
				ContextInfo:   ci,
			},
		}
	}

	resp, err := cli.SendMessage(w.ctx, jid, waMsg, waSendExtra(netID))
	if err != nil {
		return "", 0, 0, "", err
	}
	ts := resp.Timestamp.UnixMilli()
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}
	cachedPath, _ := writeMediaCache(w.dataDir, canonicalID, resp.ID, false, effectiveMime, data)
	if metaBytes, merr := proto.Marshal(waMsg); merr == nil {
		_ = w.store.UpdateMessageMediaMeta(canonicalID, resp.ID, metaBytes)
	}
	return resp.ID, ts, 0, cachedPath, nil
}

func (w *waManager) React(chatID, msgID, key string) error {
	cli, err := w.connectedClient()
	if err != nil {
		return err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return err
	}
	var senderJID types.JID
	if msg, ok, _ := w.store.GetMessage(canonicalID, msgID); ok && !msg.FromMe && msg.SenderID != "" {
		if parsedSender, perr := types.ParseJID(msg.SenderID); perr == nil {
			senderJID = parsedSender
		}
	}
	ownID := ""
	if cli.Store != nil && cli.Store.ID != nil {
		ownID = cli.Store.ID.ToNonAD().String()
	}
	prev := w.store.OwnWAReaction(canonicalID, msgID, ownID)
	_ = w.store.SetWAReaction(canonicalID, msgID, ownID, key, true)
	w.batcher.markMessage(canonicalID, msgID)

	_, err = cli.SendMessage(w.ctx, jid, cli.BuildReaction(jid, senderJID, msgID, key))
	if err != nil {
		_ = w.store.SetWAReaction(canonicalID, msgID, ownID, prev, true)
		w.batcher.markMessage(canonicalID, msgID)
	}
	return err
}

func (w *waManager) Edit(chatID, msgID, text string) error {
	cli, err := w.connectedClient()
	if err != nil {
		return err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return err
	}
	msg, ok, err := w.store.GetMessage(canonicalID, msgID)
	if err != nil {
		return err
	}
	if ok && !msg.FromMe {
		return errors.New("can only edit own messages")
	}
	_, err = cli.SendMessage(w.ctx, jid, cli.BuildEdit(jid, msgID, &waE2E.Message{
		Conversation: proto.String(text),
	}))
	if err != nil {
		return err
	}
	if changed, _ := w.store.EditMessage(canonicalID, msgID, text); changed {
		w.batcher.markMessage(canonicalID, msgID)
		w.batcher.markChat(canonicalID)
	}
	return nil
}

func (w *waManager) Delete(chatID, msgID string) error {
	cli, err := w.connectedClient()
	if err != nil {
		return err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return err
	}
	var senderJID types.JID
	if msg, ok, _ := w.store.GetMessage(canonicalID, msgID); ok && !msg.FromMe && msg.SenderID != "" {
		if parsedSender, perr := types.ParseJID(msg.SenderID); perr == nil {
			senderJID = parsedSender
		}
	}
	_, err = cli.SendMessage(w.ctx, jid, cli.BuildRevoke(jid, senderJID, msgID))
	if err != nil {
		return err
	}
	if changed, _ := w.store.DeleteMessage(canonicalID, msgID); changed {
		w.batcher.markMessage(canonicalID, msgID)
		w.batcher.markChat(canonicalID)
	}
	return nil
}

func (w *waManager) MarkRead(chatID, upToID string) error {
	parsed, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	canonicalID := parsed.Raw
	if cli, cerr := w.connectedClient(); cerr == nil {
		_, canonicalID, _ = w.resolveSendTargetJID(w.ctx, cli, chatID)
	}
	_, unreadMsgs, err := w.store.MarkChatRead(canonicalID, upToID)
	if err != nil {
		return err
	}
	w.batcher.markChat(canonicalID)

	cli, err := w.connectedClient()
	if err != nil {
		return nil
	}
	jid := parsed.WAJID
	if len(unreadMsgs) == 0 && upToID != "" {
		var senderJID types.JID
		var ts = time.Now()
		if m, ok, _ := w.store.GetMessage(canonicalID, upToID); ok && !m.FromMe {
			if m.SenderID != "" {
				senderJID, _ = types.ParseJID(m.SenderID)
			}
			if m.TS > 0 {
				ts = time.UnixMilli(m.TS)
			}
			_ = cli.MarkRead(w.ctx, []types.MessageID{upToID}, ts, jid, senderJID)
		}
		return nil
	}

	bySender := make(map[string][]types.MessageID)
	latestTS := make(map[string]time.Time)
	for _, im := range unreadMsgs {
		bySender[im.SenderID] = append(bySender[im.SenderID], im.ID)
		ts := time.UnixMilli(im.TS)
		if ts.After(latestTS[im.SenderID]) {
			latestTS[im.SenderID] = ts
		}
	}
	for senderStr, ids := range bySender {
		var senderJID types.JID
		if senderStr != "" {
			senderJID, _ = types.ParseJID(senderStr)
		}
		ts := latestTS[senderStr]
		if ts.IsZero() {
			ts = time.Now()
		}
		if err := cli.MarkRead(w.ctx, ids, ts, jid, senderJID); err != nil {
			return err
		}
	}
	return nil
}

func (w *waManager) Typing(chatID string, active bool) error {
	cli, err := w.connectedClient()
	if err != nil {
		return err
	}
	jid, _, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return err
	}
	presence := types.ChatPresencePaused
	if active {
		presence = types.ChatPresenceComposing
	}
	return cli.SendChatPresence(w.ctx, jid, presence, types.ChatPresenceMediaText)
}

func (w *waManager) LoadHistory(chatID, beforeID string) error {
	cli, err := w.connectedClient()
	if err != nil {
		return err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return err
	}
	id, _, fromMe, tsMS, found, err := w.store.GetOldestMessageInfo(canonicalID, beforeID)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("no anchor message in chat for history request")
	}
	if cli.Store == nil || cli.Store.ID == nil {
		return errors.New("whatsapp device id missing")
	}
	ownJID := cli.Store.ID.ToNonAD()
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     jid,
			IsFromMe: fromMe,
			IsGroup:  jid.Server == types.GroupServer,
		},
		ID:        id,
		Timestamp: time.UnixMilli(tsMS),
	}
	req := cli.BuildHistorySyncRequest(info, 50)
	_, err = cli.SendMessage(w.ctx, ownJID, req, whatsmeow.SendRequestExtra{Peer: true})
	return err
}

func (w *waManager) downloadMedia(chatID, msgID string, thumbnail bool) (string, string, error) {
	meta, ok, err := w.store.GetMessageMediaMeta(chatID, msgID)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", errors.New("message not found")
	}
	if thumbnail && meta.ThumbPath != "" {
		if _, serr := os.Stat(meta.ThumbPath); serr == nil {
			return meta.ThumbPath, meta.ThumbMime, nil
		}
	}
	if !thumbnail && meta.MediaPath != "" {
		if _, serr := os.Stat(meta.MediaPath); serr == nil {
			return meta.MediaPath, meta.MediaMime, nil
		}
	}
	if len(meta.MediaMeta) == 0 {
		return "", "", errors.New("message has no downloadable media")
	}
	var waMsg waE2E.Message
	if err := proto.Unmarshal(meta.MediaMeta, &waMsg); err != nil {
		return "", "", fmt.Errorf("decode media metadata: %w", err)
	}

	if thumbnail {
		data, mime, err := w.extractOrDownloadThumbnail(&waMsg)
		if err != nil {
			return "", "", err
		}
		path, err := writeMediaCache(w.dataDir, chatID, msgID, true, mime, data)
		if err != nil {
			return "", "", err
		}
		_ = w.store.SaveMessageMediaCache(chatID, msgID, true, path, mime)
		return path, mime, nil
	}

	cli, err := w.connectedClient()
	if err != nil {
		return "", "", err
	}
	data, err := cli.DownloadAny(w.ctx, &waMsg)
	if err != nil {
		return "", "", err
	}
	mime := ""
	if meta.Media != nil && meta.Media.Mime != "" {
		mime = meta.Media.Mime
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	path, err := writeMediaCache(w.dataDir, chatID, msgID, false, mime, data)
	if err != nil {
		return "", "", err
	}
	_ = w.store.SaveMessageMediaCache(chatID, msgID, false, path, mime)
	return path, mime, nil
}

func (w *waManager) extractOrDownloadThumbnail(msg *waE2E.Message) ([]byte, string, error) {
	switch {
	case msg.ImageMessage != nil:
		if len(msg.ImageMessage.GetJPEGThumbnail()) > 0 {
			return msg.ImageMessage.GetJPEGThumbnail(), "image/jpeg", nil
		}
		if msg.ImageMessage.GetThumbnailDirectPath() != "" {
			cli, err := w.connectedClient()
			if err != nil {
				return nil, "", err
			}
			b, err := cli.DownloadThumbnail(w.ctx, msg.ImageMessage)
			return b, "image/jpeg", err
		}
	case msg.VideoMessage != nil:
		if len(msg.VideoMessage.GetJPEGThumbnail()) > 0 {
			return msg.VideoMessage.GetJPEGThumbnail(), "image/jpeg", nil
		}
		if msg.VideoMessage.GetThumbnailDirectPath() != "" {
			cli, err := w.connectedClient()
			if err != nil {
				return nil, "", err
			}
			b, err := cli.DownloadThumbnail(w.ctx, msg.VideoMessage)
			return b, "image/jpeg", err
		}
	case msg.DocumentMessage != nil:
		if len(msg.DocumentMessage.GetJPEGThumbnail()) > 0 {
			return msg.DocumentMessage.GetJPEGThumbnail(), "image/jpeg", nil
		}
		if msg.DocumentMessage.GetThumbnailDirectPath() != "" {
			cli, err := w.connectedClient()
			if err != nil {
				return nil, "", err
			}
			b, err := cli.DownloadThumbnail(w.ctx, msg.DocumentMessage)
			return b, "image/jpeg", err
		}
	case msg.StickerMessage != nil:
		if len(msg.StickerMessage.GetPngThumbnail()) > 0 {
			return msg.StickerMessage.GetPngThumbnail(), "image/png", nil
		}
	}
	return nil, "", errors.New("thumbnail unavailable")
}

func (w *waManager) downloadAvatar(chatID string) (string, string, error) {
	path, mime, _, hasAvatar, err := w.store.GetChatAvatar(chatID)
	if err != nil {
		return "", "", err
	}
	if path != "" {
		if _, serr := os.Stat(path); serr == nil {
			return path, mime, nil
		}
	}
	if !hasAvatar && path == "" {
		return "", "", nil
	}

	cli, err := w.connectedClient()
	if err != nil {
		return "", "", err
	}
	jid, canonicalID, err := w.resolveSendTargetJID(w.ctx, cli, chatID)
	if err != nil {
		return "", "", err
	}
	info, err := cli.GetProfilePictureInfo(w.ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: true})
	if err != nil {
		if errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) {
			_ = w.store.SetChatAvatar(canonicalID, "", "", "", false)
			w.batcher.markChat(canonicalID)
			return "", "", nil
		}
		return "", "", err
	}
	if info == nil || info.URL == "" {
		_ = w.store.SetChatAvatar(canonicalID, "", "", "", false)
		return "", "", nil
	}

	req, err := http.NewRequestWithContext(w.ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		_ = w.store.SetChatAvatar(canonicalID, "", "", "", false)
		return "", "", nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("avatar http %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", "", err
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}
	avatarPath, err := writeAvatarCache(w.dataDir, canonicalID, contentType, data)
	if err != nil {
		return "", "", err
	}
	_ = w.store.SetChatAvatar(canonicalID, avatarPath, contentType, info.ID, true)
	return avatarPath, contentType, nil
}

func (w *waManager) handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Connected:
		w.mu.Lock()
		cli := w.client
		w.mu.Unlock()
		jid := ""
		if cli != nil && cli.Store != nil && cli.Store.ID != nil {
			jid = cli.Store.ID.ToNonAD().String()
		}
		w.setState("connected", jid)
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.syncJoinedGroups()
		}()
	case *events.Disconnected:
		w.mu.Lock()
		stopped := w.stopped
		cli := w.client
		curState := w.state
		jid := w.jid
		w.mu.Unlock()
		if stopped || curState == "pairing" || curState == "logged_out" {
			return
		}
		if cli != nil && cli.Store != nil && cli.Store.ID != nil {
			w.setState("connecting", jid)
		} else {
			w.setState("logged_out", "")
		}
	case *events.LoggedOut:
		w.mu.Lock()
		cli := w.client
		stopped := w.stopped
		w.mu.Unlock()
		if stopped {
			return
		}
		if cli != nil {
			cli.Disconnect()
			if cli.Store != nil {
				_ = cli.Store.Delete(w.ctx)
			}
		}
		w.mu.Lock()
		if !w.stopped {
			w.resetClientLocked()
		}
		w.mu.Unlock()
		w.setState("logged_out", "")
	case *events.HistorySync:
		w.handleHistorySync(evt)
	case *events.Message:
		w.handleMessage(evt, true, 0)
	case *events.Receipt:
		w.handleReceipt(evt)
	case *events.ChatPresence:
		w.handleChatPresence(evt)
	case *events.PushName:
		w.handlePushName(evt)
	case *events.Contact:
		w.handleContact(evt)
	case *events.Pin:
		w.handlePin(evt)
	case *events.Archive:
		w.handleArchive(evt)
	case *events.Mute:
		w.handleMute(evt)
	case *events.MarkChatAsRead:
		w.handleMarkChatAsRead(evt)
	case *events.DeleteForMe:
		w.handleDeleteForMe(evt)
	case *events.GroupInfo:
		w.handleGroupInfo(evt)
	case *events.JoinedGroup:
		w.handleJoinedGroup(evt)
	case *events.Picture:
		w.handlePicture(evt)
	}
}

func (w *waManager) syncJoinedGroups() {
	cli, err := w.connectedClient()
	if err != nil {
		return
	}
	groups, err := cli.GetJoinedGroups(w.ctx)
	if err != nil {
		return
	}
	for _, g := range groups {
		if g == nil || g.JID.IsEmpty() {
			continue
		}
		chatID := w.chatID(g.JID)
		if g.Name != "" {
			w.mu.Lock()
			w.groupNames[chatID] = g.Name
			w.mu.Unlock()
			if changed, _ := w.store.UpdateChatName(chatID, g.Name); changed {
				w.batcher.markChat(chatID)
			}
		}
	}
}

func (w *waManager) handleHistorySync(evt *events.HistorySync) {
	if evt == nil || evt.Data == nil {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli == nil {
		return
	}
	hs := evt.Data

	for _, m := range hs.GetPhoneNumberToLidMappings() {
		pnStr := m.GetPnJID()
		lidStr := m.GetLidJID()
		if pnStr == "" || lidStr == "" {
			continue
		}
		pnJID, err1 := types.ParseJID(pnStr)
		lidJID, err2 := types.ParseJID(lidStr)
		if err1 == nil && err2 == nil {
			cli.StoreLIDPNMapping(w.ctx, lidJID, pnJID)
			w.mergeLIDChat(lidJID.ToNonAD(), pnJID.ToNonAD())
		}
	}

	if cli.Store != nil && cli.Store.Contacts != nil {
		for _, pn := range hs.GetPushnames() {
			jid, err := types.ParseJID(pn.GetID())
			if err == nil && pn.GetPushname() != "" {
				_, _, _ = cli.Store.Contacts.PutPushName(w.ctx, jid.ToNonAD(), pn.GetPushname())
			}
		}
	}

	isOnDemand := hs.GetSyncType() == waHistorySync.HistorySync_ON_DEMAND
	cutoffMS := time.Now().Add(-90 * 24 * time.Hour).UnixMilli()
	nowSec := uint64(time.Now().Unix())

	for _, conv := range hs.GetConversations() {
		if conv == nil || conv.GetID() == "" {
			continue
		}
		rawJID, err := types.ParseJID(conv.GetID())
		if err != nil || w.isSkippedJID(rawJID) {
			continue
		}
		var altJID types.JID
		if conv.GetPnJID() != "" && rawJID.Server == types.HiddenUserServer {
			if p, perr := types.ParseJID(conv.GetPnJID()); perr == nil {
				altJID = p
			}
		} else if conv.GetLidJID() != "" && rawJID.Server == types.DefaultUserServer {
			if l, lerr := types.ParseJID(conv.GetLidJID()); lerr == nil {
				altJID = l
			}
		}
		chatJID := w.canonicalChatJID(w.ctx, cli, rawJID, altJID)
		chatID := w.chatID(chatJID)
		isGroup := chatJID.Server == types.GroupServer

		name := conv.GetName()
		if name == "" {
			name = conv.GetDisplayName()
		}
		if name == "" {
			name = w.lookupContactName(chatJID)
		}
		if isGroup && name != "" {
			w.mu.Lock()
			w.groupNames[chatID] = name
			w.mu.Unlock()
		}

		hasAvatar := true
		isPinned := conv.GetPinned() > 0
		isArchived := conv.GetArchived()
		isMuted := conv.GetMuteEndTime() > nowSec
		convTS := int64(conv.GetConversationTimestamp()) * 1000
		if convTS == 0 {
			convTS = int64(conv.GetLastMsgTimestamp()) * 1000
		}

		syncUpdate := ChatSyncUpdate{
			ID:         chatID,
			Network:    NetworkWhatsApp,
			Name:       name,
			IsGroup:    isGroup,
			HasAvatar:  &hasAvatar,
			IsPinned:   &isPinned,
			IsArchived: &isArchived,
			IsMuted:    &isMuted,
		}
		if convTS > 0 {
			syncUpdate.LastTS = &convTS
		}
		_ = w.store.UpsertChatFromSync(syncUpdate)

		var incomingTS []int64
		var maxTS int64
		for _, hsm := range conv.GetMessages() {
			if hsm == nil || hsm.GetMessage() == nil {
				continue
			}
			webMsg := hsm.GetMessage()
			msgTS := int64(webMsg.GetMessageTimestamp()) * 1000
			if !isOnDemand && msgTS > 0 && msgTS < cutoffMS {
				continue
			}
			if webMsg.GetMessage() == nil {
				if webMsg.GetMessageStubType() == waWeb.WebMessageInfo_REVOKE {
					if id := webMsg.GetKey().GetID(); id != "" {
						if changed, _ := w.store.DeleteMessage(chatID, id); changed {
							w.batcher.markMessage(chatID, id)
						}
					}
				}
				continue
			}
			parsedEvt, perr := cli.ParseWebMessage(chatJID, webMsg)
			if perr != nil || parsedEvt == nil {
				continue
			}
			if !parsedEvt.Info.IsFromMe && msgTS > 0 {
				incomingTS = append(incomingTS, msgTS)
			}
			if msgTS > maxTS {
				maxTS = msgTS
			}
			w.handleMessage(parsedEvt, false, int64(hsm.GetMsgOrderID()))
		}

		if !isOnDemand && conv.UnreadCount != nil {
			unread := int(conv.GetUnreadCount())
			mentions := int(conv.GetUnreadMentionCount())
			var lastReadTS int64
			if unread == 0 && !conv.GetMarkedAsUnread() {
				lastReadTS = maxTS
				if convTS > lastReadTS {
					lastReadTS = convTS
				}
			} else if unread > 0 && len(incomingTS) > unread {
				slices.Sort(incomingTS)
				idx := len(incomingTS) - unread - 1
				if idx >= 0 {
					lastReadTS = incomingTS[idx]
				}
			}
			_ = w.store.UpsertChatFromSync(ChatSyncUpdate{
				ID:           chatID,
				Network:      NetworkWhatsApp,
				IsGroup:      isGroup,
				UnreadCount:  &unread,
				MentionCount: &mentions,
				LastReadTS:   &lastReadTS,
			})
		}

		w.batcher.markChat(chatID)
	}
}

func (w *waManager) chatMembers(chatID string, limit int) ([]Member, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	w.membersMu.Lock()
	if entry, ok := w.membersCache[chatID]; ok && time.Since(entry.at) < 5*time.Minute {
		members := append([]Member(nil), entry.members...)
		w.membersMu.Unlock()
		return members, nil
	}
	w.membersMu.Unlock()

	cli, err := w.connectedClient()
	if err != nil {
		return nil, err
	}
	parsed, err := ParseChatID(chatID)
	if err != nil {
		return nil, err
	}
	jid := parsed.WAJID
	members := make([]Member, 0)

	if jid.Server == types.GroupServer {
		info, gerr := cli.GetGroupInfo(w.ctx, jid)
		if gerr != nil {
			return nil, gerr
		}
		if info == nil {
			return nil, errors.New("group info unavailable")
		}
		for _, p := range info.Participants {
			participantJID := p.JID.ToNonAD()
			if participantJID.IsEmpty() && !p.PhoneNumber.IsEmpty() {
				participantJID = p.PhoneNumber.ToNonAD()
			}
			if participantJID.IsEmpty() || participantJID == cli.Store.ID.ToNonAD() {
				continue
			}
			lookupJID := participantJID
			if !p.PhoneNumber.IsEmpty() {
				lookupJID = p.PhoneNumber.ToNonAD()
			}
			name := w.waMentionName(cli, lookupJID)
			if name == "" {
				name = cleanWAName(p.DisplayName)
			}
			if name == "" {
				name = participantJID.User
			}
			members = append(members, Member{
				ID:   participantJID.String(),
				Name: name,
			})
		}
	} else {
		name := w.waMentionName(cli, jid)
		if name == "" {
			name = jid.User
		}
		members = append(members, Member{ID: jid.ToNonAD().String(), Name: name})
	}

	sort.Slice(members, func(i, j int) bool {
		return strings.ToLower(members[i].Name) < strings.ToLower(members[j].Name)
	})
	if len(members) > limit {
		members = members[:limit]
	}
	w.membersMu.Lock()
	w.membersCache[chatID] = memberCacheEntry{members: members, at: time.Now()}
	w.membersMu.Unlock()
	return members, nil
}

func (w *waManager) resolveWAMentions(cli *whatsmeow.Client, text string, ctxInfo *waE2E.ContextInfo) string {
	if text == "" || ctxInfo == nil || cli == nil || cli.Store == nil {
		return text
	}
	for _, raw := range ctxInfo.GetMentionedJID() {
		jid, err := types.ParseJID(raw)
		if err != nil || jid.User == "" {
			continue
		}
		name := w.waMentionName(cli, jid)
		if name == "" {
			continue
		}
		text = strings.ReplaceAll(text, "@"+jid.User, "@"+name)
	}
	return text
}

func (w *waManager) waMentionName(cli *whatsmeow.Client, jid types.JID) string {
	info, err := cli.Store.Contacts.GetContact(w.ctx, jid.ToNonAD())
	if err == nil {
		name := cleanMentionName(info.FullName, info.PushName, info.BusinessName, info.FirstName)
		if name := cleanWAName(name); name != "" {
			return name
		}
	}
	if name := cleanWAName(w.store.LookupSenderName("wa:", jid.ToNonAD().String())); name != "" {
		return name
	}
	return cleanWAName(w.store.LookupSenderName("wa:", jid.String()))
}

func (w *waManager) handleMessage(evt *events.Message, isLive bool, sortOrder int64) {
	if evt == nil || evt.Message == nil {
		return
	}
	if w.isSkippedJID(evt.Info.Chat) || evt.Info.IsIncomingBroadcast() {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()

	var altJID types.JID
	if !evt.Info.IsGroup {
		if evt.Info.IsFromMe {
			altJID = evt.Info.RecipientAlt
		} else {
			altJID = evt.Info.SenderAlt
		}
	}
	chatJID := w.canonicalChatJID(w.ctx, cli, evt.Info.Chat, altJID)
	chatID := w.chatID(chatJID)

	if rm := evt.Message.GetReactionMessage(); rm != nil {
		targetID := rm.GetKey().GetID()
		if targetID != "" {
			senderJID := evt.Info.Sender.ToNonAD()
			senderStr := senderJID.String()
			if evt.Info.IsFromMe && cli != nil && cli.Store != nil && cli.Store.ID != nil {
				senderStr = cli.Store.ID.ToNonAD().String()
			}
			_ = w.store.SetWAReaction(chatID, targetID, senderStr, rm.GetText(), evt.Info.IsFromMe)
			w.batcher.markMessage(chatID, targetID)
		}
		return
	}

	if pm := evt.Message.GetProtocolMessage(); pm != nil {
		switch pm.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			targetID := pm.GetKey().GetID()
			if targetID != "" {
				if changed, _ := w.store.DeleteMessage(chatID, targetID); changed {
					w.batcher.markMessage(chatID, targetID)
					w.batcher.markChat(chatID)
				}
			}
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			targetID := pm.GetKey().GetID()
			if targetID != "" && pm.GetEditedMessage() != nil {
				_, newText, _, editCtx, _ := extractWAMessageContent(pm.GetEditedMessage())
				newText = w.resolveWAMentions(cli, newText, editCtx)
				if changed, _ := w.store.EditMessage(chatID, targetID, newText); changed {
					w.batcher.markMessage(chatID, targetID)
					w.batcher.markChat(chatID)
				}
			}
		}
		return
	}

	if evt.Info.Edit == types.EditAttributeSenderRevoke || evt.Info.Edit == types.EditAttributeAdminRevoke {
		if changed, _ := w.store.DeleteMessage(chatID, evt.Info.ID); changed {
			w.batcher.markMessage(chatID, evt.Info.ID)
			w.batcher.markChat(chatID)
		}
		return
	}

	kind, text, mediaInfo, ctxInfo, storeMediaMeta := extractWAEventContent(evt)
	text = w.resolveWAMentions(cli, text, ctxInfo)
	if evt.IsEdit || evt.Info.Edit == types.EditAttributeMessageEdit {
		if changed, _ := w.store.EditMessage(chatID, evt.Info.ID, text); changed {
			w.batcher.markMessage(chatID, evt.Info.ID)
			w.batcher.markChat(chatID)
		}
		return
	}

	senderJID := evt.Info.Sender.ToNonAD()
	if !evt.Info.SenderAlt.IsEmpty() && senderJID.Server == types.HiddenUserServer && evt.Info.SenderAlt.ToNonAD().Server == types.DefaultUserServer {
		if cli != nil {
			cli.StoreLIDPNMapping(w.ctx, senderJID, evt.Info.SenderAlt.ToNonAD())
		}
		senderJID = evt.Info.SenderAlt.ToNonAD()
	}
	senderName := w.resolveSender(evt, senderJID)
	chatName := w.resolveChatName(evt, chatJID, senderName)

	hasAvatar := true
	_ = w.store.UpsertChatFromSync(ChatSyncUpdate{
		ID:        chatID,
		Network:   NetworkWhatsApp,
		Name:      chatName,
		IsGroup:   evt.Info.IsGroup,
		HasAvatar: &hasAvatar,
	})

	var replyTo *ReplyTo
	isMentioned := false
	if ctxInfo != nil {
		if stanzaID := ctxInfo.GetStanzaID(); stanzaID != "" {
			rt := &ReplyTo{ID: stanzaID}
			if qm, ok, _ := w.store.GetMessage(chatID, stanzaID); ok {
				rt.SenderName = qm.SenderName
				rt.Preview = BuildPreviewText(qm.Kind, qm.Text)
			} else if ctxInfo.GetQuotedMessage() != nil {
				qKind, qText, _, _, _ := extractWAMessageContent(ctxInfo.GetQuotedMessage())
				rt.Preview = BuildPreviewText(qKind, qText)
				if p := ctxInfo.GetParticipant(); p != "" {
					if pj, err := types.ParseJID(p); err == nil {
						if cn := w.lookupContactName(pj.ToNonAD()); cn != "" {
							rt.SenderName = cn
						} else {
							rt.SenderName = pj.ToNonAD().String()
						}
					}
				}
			}
			replyTo = rt
		}
		if cli != nil && cli.Store != nil && !evt.Info.IsFromMe {
			ownPN := ""
			if cli.Store.ID != nil {
				ownPN = cli.Store.ID.ToNonAD().String()
			}
			ownLID := ""
			if !cli.Store.LID.IsEmpty() {
				ownLID = cli.Store.LID.ToNonAD().String()
			}
			for _, mj := range ctxInfo.GetMentionedJID() {
				if (ownPN != "" && mj == ownPN) || (ownLID != "" && mj == ownLID) {
					isMentioned = true
					break
				}
			}
		}
	}

	var metaBytes []byte
	if storeMediaMeta {
		metaBytes, _ = proto.Marshal(evt.Message)
	}

	tsMS := evt.Info.Timestamp.UnixMilli()
	if tsMS <= 0 {
		tsMS = time.Now().UnixMilli()
	}

	status := ""
	if evt.Info.IsFromMe {
		status = "sent"
	}

	stored := StoredMessage{
		Message: Message{
			ID:         evt.Info.ID,
			ChatID:     chatID,
			SenderID:   senderJID.String(),
			SenderName: senderName,
			FromMe:     evt.Info.IsFromMe,
			TS:         tsMS,
			Kind:       kind,
			Text:       text,
			Media:      mediaInfo,
			ReplyTo:    replyTo,
			Status:     status,
		},
		SortOrder: sortOrder,
		MediaMeta: metaBytes,
	}

	inserted, err := w.store.UpsertMessage(stored, isLive && !evt.Info.IsFromMe, isMentioned)
	if err != nil {
		return
	}

	w.batcher.markMessage(chatID, evt.Info.ID)
	w.batcher.markChat(chatID)

	if isLive && inserted && !evt.Info.IsFromMe {
		w.emit(EventMessage{
			Type:       "message",
			ChatName:   chatName,
			ID:         stored.ID,
			ChatID:     stored.ChatID,
			SenderID:   stored.SenderID,
			SenderName: stored.SenderName,
			FromMe:     stored.FromMe,
			TS:         stored.TS,
			Kind:       stored.Kind,
			Text:       stored.Text,
			Media:      stored.Media,
			ReplyTo:    stored.ReplyTo,
			Status:     stored.Status,
		})
	}
}

const waViewOnceBody = "View once message. Open it on your phone."

func extractWAEventContent(evt *events.Message) (kind, text string, media *MediaInfo, ctxInfo *waE2E.ContextInfo, storeMeta bool) {
	kind, text, media, ctxInfo, storeMeta = extractWAMessageContent(evt.Message)
	if evt.IsViewOnce {
		return "text", waViewOnceBody, nil, ctxInfo, false
	}
	return kind, text, media, ctxInfo, storeMeta
}

func extractWAMessageContent(msg *waE2E.Message) (kind, text string, media *MediaInfo, ctxInfo *waE2E.ContextInfo, storeMeta bool) {
	if msg == nil {
		return "unsupported", "", nil, nil, false
	}
	switch {
	case msg.Conversation != nil:
		return "text", msg.GetConversation(), nil, nil, false
	case msg.ExtendedTextMessage != nil:
		et := msg.GetExtendedTextMessage()
		return "text", et.GetText(), nil, et.GetContextInfo(), false
	case msg.ImageMessage != nil:
		im := msg.GetImageMessage()
		hasThumb := len(im.GetJPEGThumbnail()) > 0 || im.GetThumbnailDirectPath() != ""
		return "image", im.GetCaption(), &MediaInfo{
			Mime:         im.GetMimetype(),
			Size:         int64(im.GetFileLength()),
			Width:        int(im.GetWidth()),
			Height:       int(im.GetHeight()),
			HasThumbnail: hasThumb,
		}, im.GetContextInfo(), true
	case msg.VideoMessage != nil:
		vm := msg.GetVideoMessage()
		hasThumb := len(vm.GetJPEGThumbnail()) > 0 || vm.GetThumbnailDirectPath() != ""
		return "video", vm.GetCaption(), &MediaInfo{
			Mime:         vm.GetMimetype(),
			Size:         int64(vm.GetFileLength()),
			Width:        int(vm.GetWidth()),
			Height:       int(vm.GetHeight()),
			DurationMS:   int64(vm.GetSeconds()) * 1000,
			HasThumbnail: hasThumb,
		}, vm.GetContextInfo(), true
	case msg.AudioMessage != nil:
		am := msg.GetAudioMessage()
		k := "audio"
		if am.GetPTT() {
			k = "voice"
		}
		return k, "", &MediaInfo{
			Mime:       am.GetMimetype(),
			Size:       int64(am.GetFileLength()),
			DurationMS: int64(am.GetSeconds()) * 1000,
		}, am.GetContextInfo(), true
	case msg.DocumentMessage != nil:
		dm := msg.GetDocumentMessage()
		filename := dm.GetFileName()
		if filename == "" {
			filename = dm.GetTitle()
		}
		hasThumb := len(dm.GetJPEGThumbnail()) > 0 || dm.GetThumbnailDirectPath() != ""
		return "file", dm.GetCaption(), &MediaInfo{
			Mime:         dm.GetMimetype(),
			Filename:     filename,
			Size:         int64(dm.GetFileLength()),
			HasThumbnail: hasThumb,
		}, dm.GetContextInfo(), true
	case msg.StickerMessage != nil:
		sm := msg.GetStickerMessage()
		return "sticker", "", &MediaInfo{
			Mime:         sm.GetMimetype(),
			Size:         int64(sm.GetFileLength()),
			Width:        int(sm.GetWidth()),
			Height:       int(sm.GetHeight()),
			HasThumbnail: len(sm.GetPngThumbnail()) > 0,
		}, sm.GetContextInfo(), true
	case msg.LocationMessage != nil:
		lm := msg.GetLocationMessage()
		locText := formatLocationText(lm.GetName(), lm.GetAddress(), lm.GetDegreesLatitude(), lm.GetDegreesLongitude())
		return "location", locText, nil, lm.GetContextInfo(), false
	case msg.LiveLocationMessage != nil:
		llm := msg.GetLiveLocationMessage()
		locText := formatLocationText(llm.GetCaption(), "", llm.GetDegreesLatitude(), llm.GetDegreesLongitude())
		return "location", locText, nil, llm.GetContextInfo(), false
	default:
		return "unsupported", "", nil, nil, false
	}
}

func formatLocationText(name, addr string, lat, lon float64) string {
	var parts []string
	if name != "" {
		parts = append(parts, name)
	}
	if addr != "" {
		parts = append(parts, addr)
	}
	coords := fmt.Sprintf("%.6f, %.6f", lat, lon)
	parts = append(parts, coords)
	return strings.Join(parts, " — ")
}

func (w *waManager) handleReceipt(evt *events.Receipt) {
	if evt == nil || w.isSkippedJID(evt.Chat) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	chatJID := w.canonicalChatJID(w.ctx, cli, evt.Chat, types.EmptyJID)
	chatID := w.chatID(chatJID)

	ids := make([]string, 0, len(evt.MessageIDs))
	for _, id := range evt.MessageIDs {
		ids = append(ids, string(id))
	}
	switch evt.Type {
	case types.ReceiptTypeDelivered:
		if updated, err := w.store.UpdateWAReceipt(chatID, ids, "delivered"); err == nil && len(updated) > 0 {
			for _, id := range updated {
				w.batcher.markMessage(chatID, id)
			}
		}
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		if updated, err := w.store.UpdateWAReceipt(chatID, ids, "read"); err == nil && len(updated) > 0 {
			for _, id := range updated {
				w.batcher.markMessage(chatID, id)
			}
		}
	case types.ReceiptTypeReadSelf:
		if len(ids) > 0 {
			_, _, _ = w.store.MarkChatRead(chatID, ids[len(ids)-1])
			w.batcher.markChat(chatID)
		}
	}
}

func (w *waManager) handleChatPresence(evt *events.ChatPresence) {
	if evt == nil || w.isSkippedJID(evt.Chat) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	chatJID := w.canonicalChatJID(w.ctx, cli, evt.Chat, evt.SenderAlt)
	chatID := w.chatID(chatJID)
	senderJID := evt.Sender.ToNonAD()
	if !evt.SenderAlt.IsEmpty() && senderJID.Server == types.HiddenUserServer && evt.SenderAlt.ToNonAD().Server == types.DefaultUserServer {
		senderJID = evt.SenderAlt.ToNonAD()
	}
	name := w.lookupContactName(senderJID)
	if name == "" {
		name = senderJID.String()
	}
	active := evt.State == types.ChatPresenceComposing
	w.typing.setTyping(chatID, TypingUser{ID: senderJID.String(), Name: name}, active)
}

func (w *waManager) handlePushName(evt *events.PushName) {
	if evt == nil || evt.NewPushName == "" {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, evt.JIDAlt)
	chatID := w.chatID(jid)
	if name := w.lookupContactName(jid); name != "" {
		if changed, _ := w.store.UpdateChatName(chatID, name); changed {
			w.batcher.markChat(chatID)
		}
	} else if changed, _ := w.store.UpdateChatName(chatID, evt.NewPushName); changed {
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleContact(evt *events.Contact) {
	if evt == nil || evt.JID.IsEmpty() {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	if name := w.lookupContactName(jid); name != "" {
		if changed, _ := w.store.UpdateChatName(chatID, name); changed {
			w.batcher.markChat(chatID)
		}
	}
}

func (w *waManager) handlePin(evt *events.Pin) {
	if evt == nil || evt.Action == nil || w.isSkippedJID(evt.JID) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	pinned := evt.Action.GetPinned()
	if err := w.store.SetChatFlags(chatID, &pinned, nil, nil); err == nil {
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleArchive(evt *events.Archive) {
	if evt == nil || evt.Action == nil || w.isSkippedJID(evt.JID) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	archived := evt.Action.GetArchived()
	if err := w.store.SetChatFlags(chatID, nil, &archived, nil); err == nil {
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleMute(evt *events.Mute) {
	if evt == nil || evt.Action == nil || w.isSkippedJID(evt.JID) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	muted := evt.Action.GetMuted()
	if muted && evt.Action.GetMuteEndTimestamp() > 0 && evt.Action.GetMuteEndTimestamp() < time.Now().Unix() {
		muted = false
	}
	if err := w.store.SetChatFlags(chatID, nil, nil, &muted); err == nil {
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleMarkChatAsRead(evt *events.MarkChatAsRead) {
	if evt == nil || evt.Action == nil || w.isSkippedJID(evt.JID) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	if evt.Action.GetRead() {
		if _, _, err := w.store.MarkChatRead(chatID, ""); err == nil {
			w.batcher.markChat(chatID)
		}
	}
}

func (w *waManager) handleDeleteForMe(evt *events.DeleteForMe) {
	if evt == nil || w.isSkippedJID(evt.ChatJID) || evt.MessageID == "" {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.ChatJID, types.EmptyJID)
	chatID := w.chatID(jid)
	if changed, _ := w.store.DeleteMessage(chatID, evt.MessageID); changed {
		w.batcher.markMessage(chatID, evt.MessageID)
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleGroupInfo(evt *events.GroupInfo) {
	if evt == nil || evt.JID.IsEmpty() || evt.Name == nil || evt.Name.Name == "" {
		return
	}
	chatID := w.chatID(evt.JID)
	w.mu.Lock()
	w.groupNames[chatID] = evt.Name.Name
	w.mu.Unlock()
	if changed, _ := w.store.UpdateChatName(chatID, evt.Name.Name); changed {
		w.batcher.markChat(chatID)
	}
}

func (w *waManager) handleJoinedGroup(evt *events.JoinedGroup) {
	if evt == nil || evt.JID.IsEmpty() {
		return
	}
	chatID := w.chatID(evt.JID)
	if evt.Name != "" {
		w.mu.Lock()
		w.groupNames[chatID] = evt.Name
		w.mu.Unlock()
	}
	hasAvatar := true
	_ = w.store.UpsertChatFromSync(ChatSyncUpdate{
		ID:        chatID,
		Network:   NetworkWhatsApp,
		Name:      evt.Name,
		IsGroup:   true,
		HasAvatar: &hasAvatar,
	})
	w.batcher.markChat(chatID)
}

func (w *waManager) handlePicture(evt *events.Picture) {
	if evt == nil || w.isSkippedJID(evt.JID) {
		return
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	jid := w.canonicalChatJID(w.ctx, cli, evt.JID, types.EmptyJID)
	chatID := w.chatID(jid)
	_ = w.store.InvalidateChatAvatar(chatID, !evt.Remove)
	w.batcher.markChat(chatID)
}

func (w *waManager) resolveSender(evt *events.Message, senderJID types.JID) string {
	if evt.Info.IsFromMe {
		w.mu.Lock()
		cli := w.client
		w.mu.Unlock()
		if cli != nil && cli.Store != nil && cli.Store.PushName != "" {
			return cli.Store.PushName
		}
	}
	if evt.Info.PushName != "" {
		return evt.Info.PushName
	}
	if name := w.lookupContactName(senderJID); name != "" {
		return name
	}
	return senderJID.String()
}

func (w *waManager) resolveChatName(evt *events.Message, chatJID types.JID, sender string) string {
	chatID := w.chatID(chatJID)
	if evt.Info.IsGroup {
		w.mu.Lock()
		cached := w.groupNames[chatID]
		cli := w.client
		w.mu.Unlock()
		if cached != "" {
			return cached
		}
		if cli != nil {
			if info, err := cli.GetGroupInfo(w.ctx, chatJID); err == nil && info != nil && info.Name != "" {
				w.mu.Lock()
				w.groupNames[chatID] = info.Name
				w.mu.Unlock()
				return info.Name
			}
		}
		return chatJID.String()
	}
	if !evt.Info.IsFromMe && sender != "" {
		return sender
	}
	if name := w.lookupContactName(chatJID); name != "" {
		return name
	}
	return chatJID.String()
}

func (w *waManager) lookupContactName(jid types.JID) string {
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli == nil || cli.Store == nil || cli.Store.Contacts == nil {
		return ""
	}
	info, err := cli.Store.Contacts.GetContact(w.ctx, jid)
	if (err != nil || !info.Found) && jid.Server == types.HiddenUserServer && cli.Store.LIDs != nil {
		if pn, perr := cli.Store.LIDs.GetPNForLID(w.ctx, jid); perr == nil && !pn.IsEmpty() {
			info, err = cli.Store.Contacts.GetContact(w.ctx, pn)
			if err != nil || !info.Found {
				return "+" + pn.User
			}
		}
	}
	if err != nil || !info.Found {
		return ""
	}
	if info.FullName != "" {
		return info.FullName
	}
	if info.FirstName != "" {
		return info.FirstName
	}
	if info.PushName != "" {
		return info.PushName
	}
	if info.BusinessName != "" {
		return info.BusinessName
	}
	return ""
}

func (w *waManager) stop() {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	w.stopped = true
	if w.loginCancel != nil {
		w.loginCancel()
		w.loginCancel = nil
	}
	cli := w.client
	w.mu.Unlock()

	w.cancel()
	if cli != nil {
		cli.Disconnect()
	}
	w.wg.Wait()
}
