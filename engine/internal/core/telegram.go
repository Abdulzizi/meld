package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gotd/log/logslog"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type tgAuthenticator struct {
	mgr    *tgManager
	phone  string
	codeCh <-chan string
	passCh <-chan string
}

func (a *tgAuthenticator) Phone(ctx context.Context) (string, error) {
	return a.phone, nil
}

func (a *tgAuthenticator) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	a.mgr.setState("wait_code", "")
	select {
	case code := <-a.codeCh:
		return code, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (a *tgAuthenticator) Password(ctx context.Context) (string, error) {
	a.mgr.setState("wait_password", "")
	select {
	case pass := <-a.passCh:
		return pass, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (a *tgAuthenticator) AcceptTermsOfService(_ context.Context, _ tg.HelpTermsOfService) error {
	return nil
}

func (a *tgAuthenticator) SignUp(_ context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errors.New("telegram sign up is not supported")
}

type tgMediaMeta struct {
	Kind       string `json:"kind"`
	ID         int64  `json:"id"`
	AccessHash int64  `json:"access_hash"`
	FileRef    []byte `json:"file_ref"`
	DCID       int    `json:"dc_id"`
	ThumbSize  string `json:"thumb_size,omitempty"`
	PhotoSize  string `json:"photo_size,omitempty"`
	Mime       string `json:"mime,omitempty"`
}

type tgManager struct {
	ctx         context.Context
	cancel      context.CancelFunc
	dataDir     string
	store       *Store
	batcher     *eventBatcher
	typing      *typingTracker
	emit        func(any)
	apiID       int
	apiHash     string
	sessionPath string

	mu                sync.Mutex
	state             string
	user              string
	selfID            int64
	selfName          string
	client            *telegram.Client
	runCancel         context.CancelFunc
	runDone           chan struct{}
	codeCh            chan string
	passCh            chan string
	stopped           bool
	broadcastChannels map[int64]bool
	startMu           sync.Mutex
	wg                sync.WaitGroup

	membersMu    sync.Mutex
	membersCache map[string]memberCacheEntry
}

type memberCacheEntry struct {
	members []Member
	at      time.Time
}

type tgRunMode int

const (
	tgRunAuto tgRunMode = iota
	tgRunPhone
	tgRunQR
)

type tgUpdateHandler interface {
	Handle(ctx context.Context, u tg.UpdatesClass) error
}

type tgLoginTokenRouter struct {
	gaps       tgUpdateHandler
	dispatcher *tg.UpdateDispatcher
}

func (r *tgLoginTokenRouter) OnLoginToken(h tg.LoginTokenHandler) {
	r.dispatcher.OnLoginToken(h)
}

func (r *tgLoginTokenRouter) Handle(ctx context.Context, u tg.UpdatesClass) error {
	if hasLoginToken(u) {
		return r.dispatcher.Handle(ctx, u)
	}
	return r.gaps.Handle(ctx, u)
}

func hasLoginToken(u tg.UpdatesClass) bool {
	switch v := u.(type) {
	case *tg.Updates:
		for _, upd := range v.Updates {
			if _, ok := upd.(*tg.UpdateLoginToken); ok {
				return true
			}
		}
	case *tg.UpdatesCombined:
		for _, upd := range v.Updates {
			if _, ok := upd.(*tg.UpdateLoginToken); ok {
				return true
			}
		}
	case *tg.UpdateShort:
		if _, ok := v.Update.(*tg.UpdateLoginToken); ok {
			return true
		}
	}
	return false
}

func newTGManager(parentCtx context.Context, dataDir string, apiID int, apiHash string, store *Store, batcher *eventBatcher, typing *typingTracker, emit func(any)) *tgManager {
	ctx, cancel := context.WithCancel(parentCtx)
	t := &tgManager{
		ctx:               ctx,
		cancel:            cancel,
		dataDir:           dataDir,
		store:             store,
		batcher:           batcher,
		typing:            typing,
		emit:              emit,
		apiID:             apiID,
		apiHash:           apiHash,
		sessionPath:       filepath.Join(dataDir, "telegram.session"),
		state:             "logged_out",
		broadcastChannels: make(map[int64]bool),
		membersCache:      make(map[string]memberCacheEntry),
	}
	_ = store.SetAccount(NetworkTelegram, "", "logged_out", "", "")

	if apiID > 0 && apiHash != "" {
		if info, err := os.Stat(t.sessionPath); err == nil && info.Size() > 0 {
			t.startClient(tgRunAuto, "")
		}
	}

	return t
}

func (t *tgManager) setState(state, user string) {
	t.mu.Lock()
	t.state = state
	t.user = user
	selfID := t.selfID
	t.mu.Unlock()
	if t.store != nil {
		idStr := ""
		if state == "connected" && selfID != 0 {
			idStr = strconv.FormatInt(selfID, 10)
		}
		_ = t.store.SetAccount(NetworkTelegram, "", state, idStr, user)
	}
	t.emit(EventTGState{Type: "tg_state", State: state, User: user})
}

func (t *tgManager) emitState() {
	t.mu.Lock()
	state := t.state
	user := t.user
	t.mu.Unlock()
	t.emit(EventTGState{Type: "tg_state", State: state, User: user})
}

func (t *tgManager) accountInfo() AccountInfo {
	t.mu.Lock()
	state := t.state
	user := t.user
	selfID := t.selfID
	t.mu.Unlock()
	idStr := ""
	if state == "connected" && selfID != 0 {
		idStr = strconv.FormatInt(selfID, 10)
	}
	if state == "logged_out" {
		user = ""
		idStr = ""
	}
	return AccountInfo{
		Network: NetworkTelegram,
		State:   state,
		ID:      idStr,
		Name:    user,
		Label:   "Telegram",
	}
}

func (t *tgManager) login(phone string) {
	if t.apiID <= 0 || strings.TrimSpace(t.apiHash) == "" {
		t.emit(EventError{Type: "error", Network: NetworkTelegram, Message: "telegram api_id and api_hash are required"})
		return
	}
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.startMu.Lock()
		defer t.startMu.Unlock()
		t.cancelRunAndWait()
		t.startClient(tgRunPhone, phone)
	}()
}

func (t *tgManager) loginQR() {
	if t.apiID <= 0 || strings.TrimSpace(t.apiHash) == "" {
		t.emit(EventError{Type: "error", Network: NetworkTelegram, Message: "telegram api_id and api_hash are required"})
		return
	}
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.startMu.Lock()
		defer t.startMu.Unlock()
		t.cancelRunAndWait()
		t.mu.Lock()
		connected := t.state == "connected"
		t.mu.Unlock()
		if !connected {
			_ = os.Remove(t.sessionPath)
			_ = t.store.ClearTGUpdateState()
		}
		t.startClient(tgRunQR, "")
	}()
}

func (t *tgManager) cancelRunAndWait() {
	t.mu.Lock()
	cancel := t.runCancel
	done := t.runDone
	t.runCancel = nil
	t.runDone = nil
	t.client = nil
	t.codeCh = nil
	t.passCh = nil
	t.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (t *tgManager) startClient(mode tgRunMode, phone string) {
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	runCtx, runCancel := context.WithCancel(t.ctx)
	done := make(chan struct{})
	codeCh := make(chan string, 1)
	passCh := make(chan string, 1)

	dispatcher := tg.NewUpdateDispatcher()
	gaps := updates.New(updates.Config{
		Handler:          dispatcher,
		Storage:          t.store,
		AccessHasher:     t.store,
		UserAccessHasher: t.store,
	})
	dispatcher.OnAnyNewMessage(func(ctx context.Context, e tg.Entities, msg tg.MessageClass) error {
		t.handleMessage(e, msg, true, 0)
		return nil
	})
	dispatcher.OnAnyEditMessage(func(ctx context.Context, e tg.Entities, msg tg.MessageClass) error {
		t.handleEditedMessage(e, msg)
		return nil
	})
	dispatcher.OnAnyDeleteMessages(func(ctx context.Context, e tg.Entities, channelID int64, ids []int) error {
		t.handleDeletedMessages(channelID, ids)
		return nil
	})
	dispatcher.OnMessageReactions(func(ctx context.Context, e tg.Entities, update *tg.UpdateMessageReactions) error {
		t.handleUpdateReactions(e, update)
		return nil
	})
	dispatcher.OnAnyReadInbox(func(ctx context.Context, e tg.Entities, read tg.AnyRead) error {
		t.handleReadInbox(e, read)
		return nil
	})
	dispatcher.OnAnyReadOutbox(func(ctx context.Context, e tg.Entities, read tg.AnyRead) error {
		t.handleReadOutbox(e, read)
		return nil
	})
	dispatcher.OnAnyTyping(func(ctx context.Context, e tg.Entities, typing tg.AnyTyping) error {
		t.handleTyping(e, typing)
		return nil
	})

	router := &tgLoginTokenRouter{gaps: gaps, dispatcher: &dispatcher}
	client := telegram.NewClient(t.apiID, t.apiHash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: t.sessionPath},
		UpdateHandler:  router,
		Logger:         logslog.New(tgLibLogger),
	})

	t.client = client
	t.runCancel = runCancel
	t.runDone = done
	t.codeCh = codeCh
	t.passCh = passCh
	t.mu.Unlock()

	t.setState("connecting", "")

	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		defer close(done)
		defer runCancel()

		err := client.Run(runCtx, func(ctx context.Context) error {
			switch mode {
			case tgRunAuto:
				status, err := client.Auth().Status(ctx)
				if err != nil {
					return err
				}
				if !status.Authorized {
					t.setState("logged_out", "")
					return nil
				}
			case tgRunPhone:
				authImpl := &tgAuthenticator{
					mgr:    t,
					phone:  phone,
					codeCh: codeCh,
					passCh: passCh,
				}
				flow := auth.NewFlow(authImpl, auth.SendCodeOptions{})
				if err := client.Auth().IfNecessary(ctx, flow); err != nil {
					return err
				}
			case tgRunQR:
				if err := t.runQRLogin(ctx, client, router, passCh); err != nil {
					return err
				}
			}

			self, err := client.Self(ctx)
			if err != nil {
				return err
			}
			selfName := formatTGUser(self)
			t.mu.Lock()
			t.selfID = self.ID
			t.selfName = selfName
			t.mu.Unlock()

			photoID, dcID := extractUserPhoto(self.Photo)
			_ = t.store.UpsertTGPeer(TGPeerUser, self.ID, self.AccessHash, selfName, photoID, dcID, false)

			t.setState("connected", selfName)

			return gaps.Run(ctx, client.API(), self.ID, updates.AuthOptions{
				Forget: false,
				OnStart: func(startCtx context.Context) {
					t.wg.Add(1)
					go func() {
						defer t.wg.Done()
						t.syncDialogs(runCtx, client.API(), self.ID)
					}()
				},
			})
		})

		t.mu.Lock()
		isCurrent := t.runDone == done
		stopped := t.stopped
		if isCurrent {
			t.client = nil
			t.runCancel = nil
			t.runDone = nil
			t.codeCh = nil
			t.passCh = nil
		}
		t.mu.Unlock()

		if !stopped && isCurrent && runCtx.Err() == nil {
			if err != nil {
				t.setState("logged_out", "")
				t.emit(EventError{Type: "error", Network: NetworkTelegram, Message: strings.TrimPrefix(err.Error(), "callback: ")})
			} else if mode == tgRunAuto {
				t.setState("logged_out", "")
			}
		}
	}()
}

func (t *tgManager) runQRLogin(ctx context.Context, client *telegram.Client, router *tgLoginTokenRouter, passCh <-chan string) error {
	loggedIn := qrlogin.OnLoginToken(router)
	authCtx, cancelAuth := context.WithCancel(ctx)
	defer cancelAuth()

	var passwordPhase atomic.Bool
	scanWatchdog := time.AfterFunc(3*time.Minute, cancelAuth)
	defer scanWatchdog.Stop()

	passwordCallback := func(ctx context.Context) (string, error) {
		passwordPhase.Store(true)
		scanWatchdog.Reset(3 * time.Minute)
		t.setState("wait_password", "")
		select {
		case pass := <-passCh:
			return pass, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	q := qrlogin.NewQR(client.API(), t.apiID, t.apiHash, qrlogin.Options{
		Migrate:  client.MigrateTo,
		Password: passwordCallback,
	})
	t.setState("pairing", "")
	_, err := q.Auth(authCtx, loggedIn, func(_ context.Context, tok qrlogin.Token) error {
		t.emit(EventTGQR{Type: "tg_qr", URL: tok.URL()})
		return nil
	})
	if err != nil {
		if errors.Is(err, context.Canceled) && ctx.Err() == nil {
			if passwordPhase.Load() {
				return errors.New("2FA prompt timed out")
			}
			return errors.New("QR pairing timed out")
		}
		return err
	}
	return nil
}

func (t *tgManager) submitCode(code string) {
	t.mu.Lock()
	state := t.state
	ch := t.codeCh
	t.mu.Unlock()
	if state != "wait_code" || ch == nil {
		t.emit(EventError{Type: "error", Network: NetworkTelegram, Message: "telegram is not waiting for code"})
		return
	}
	select {
	case ch <- code:
	default:
	}
}

func (t *tgManager) submitPassword(password string) {
	t.mu.Lock()
	state := t.state
	ch := t.passCh
	t.mu.Unlock()
	if state != "wait_password" || ch == nil {
		t.emit(EventError{Type: "error", Network: NetworkTelegram, Message: "telegram is not waiting for password"})
		return
	}
	select {
	case ch <- password:
	default:
	}
}

func (t *tgManager) logout() {
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.startMu.Lock()
		defer t.startMu.Unlock()
		t.mu.Lock()
		cli := t.client
		stopped := t.stopped
		t.mu.Unlock()
		if stopped {
			return
		}
		if cli != nil {
			logoutCtx, cancel := context.WithTimeout(t.ctx, 5*time.Second)
			_, _ = cli.LogOut(logoutCtx)
			cancel()
		}
		t.cancelRunAndWait()
		_ = os.Remove(t.sessionPath)
		_ = t.store.ClearTGUpdateState()
		t.mu.Lock()
		t.selfID = 0
		t.selfName = ""
		t.mu.Unlock()
		if t.ctx.Err() == nil {
			t.setState("logged_out", "")
		}
	}()
}

func (t *tgManager) connectedClient() (*telegram.Client, int64, error) {
	t.mu.Lock()
	cli := t.client
	state := t.state
	selfID := t.selfID
	t.mu.Unlock()
	if cli == nil || state != "connected" {
		return nil, 0, fmt.Errorf("%w: telegram", ErrNotConnected)
	}
	return cli, selfID, nil
}

func (t *tgManager) resolveInputPeer(chatID string) (tg.InputPeerClass, ParsedChatID, error) {
	parsed, err := ParseChatID(chatID)
	if err != nil {
		return nil, ParsedChatID{}, err
	}
	if parsed.Network != NetworkTelegram {
		return nil, ParsedChatID{}, fmt.Errorf("not a telegram chat_id: %s", chatID)
	}
	accessHash, _, _, _, _, err := t.store.GetTGPeer(parsed.TGKind, parsed.TGPeerID)
	if err != nil {
		return nil, ParsedChatID{}, err
	}
	switch parsed.TGKind {
	case TGPeerUser:
		return &tg.InputPeerUser{UserID: parsed.TGPeerID, AccessHash: accessHash}, parsed, nil
	case TGPeerChat:
		return &tg.InputPeerChat{ChatID: parsed.TGPeerID}, parsed, nil
	case TGPeerChannel:
		return &tg.InputPeerChannel{ChannelID: parsed.TGPeerID, AccessHash: accessHash}, parsed, nil
	default:
		return nil, ParsedChatID{}, fmt.Errorf("unknown telegram peer kind: %s", parsed.TGKind)
	}
}

type participantUserIDer interface {
	GetUserID() int64
}

func tgUsersByID(users []tg.UserClass) map[int64]*tg.User {
	out := make(map[int64]*tg.User, len(users))
	for _, uc := range users {
		if u, ok := uc.(*tg.User); ok && u != nil {
			out[u.ID] = u
		}
	}
	return out
}

func participantUserID(p any) int64 {
	if getter, ok := p.(participantUserIDer); ok {
		return getter.GetUserID()
	}
	return 0
}

func (t *tgManager) cacheMembers(chatID string, members []Member) {
	t.membersMu.Lock()
	t.membersCache[chatID] = memberCacheEntry{members: members, at: time.Now()}
	t.membersMu.Unlock()
}

func (t *tgManager) fetchUsers(cli *telegram.Client, ids []int64) map[int64]*tg.User {
	inputs := make([]tg.InputUserClass, 0, len(ids))
	for _, id := range ids {
		accessHash, _, _, _, _, _ := t.store.GetTGPeer(TGPeerUser, id)
		if accessHash == 0 {
			continue
		}
		inputs = append(inputs, &tg.InputUser{UserID: id, AccessHash: accessHash})
	}
	if len(inputs) == 0 {
		return nil
	}
	res, err := cli.API().UsersGetUsers(t.ctx, inputs)
	if err != nil {
		return nil
	}
	return tgUsersByID(res)
}

func (t *tgManager) chatMembers(chatID string, limit int) ([]Member, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	t.membersMu.Lock()
	if entry, ok := t.membersCache[chatID]; ok && time.Since(entry.at) < 5*time.Minute {
		members := append([]Member(nil), entry.members...)
		t.membersMu.Unlock()
		return members, nil
	}
	t.membersMu.Unlock()

	cli, selfID, err := t.connectedClient()
	if err != nil {
		return nil, err
	}
	_, parsed, err := t.resolveInputPeer(chatID)
	if err != nil {
		return nil, err
	}
	if parsed.TGKind == TGPeerUser {
		_, name, _, _, _, _ := t.store.GetTGPeer(TGPeerUser, parsed.TGPeerID)
		if name == "" {
			name = strconv.FormatInt(parsed.TGPeerID, 10)
		}
		members := []Member{{ID: strconv.FormatInt(parsed.TGPeerID, 10), Name: name}}
		t.cacheMembers(chatID, members)
		return members, nil
	}

	var users map[int64]*tg.User
	order := make([]int64, 0)

	switch parsed.TGKind {
	case TGPeerChat:
		full, qerr := cli.API().MessagesGetFullChat(t.ctx, parsed.TGPeerID)
		if qerr != nil {
			return nil, qerr
		}
		users = tgUsersByID(full.Users)
		if cf, ok := full.FullChat.(*tg.ChatFull); ok && cf != nil {
			if cp, ok := cf.Participants.(*tg.ChatParticipants); ok && cp != nil {
				for _, p := range cp.Participants {
					if uid := participantUserID(p); uid != 0 {
						order = append(order, uid)
					}
				}
			}
		}
		missing := make([]int64, 0)
		for _, id := range order {
			if users[id] == nil {
				missing = append(missing, id)
			}
		}
		for id, u := range t.fetchUsers(cli, missing) {
			users[id] = u
		}
	case TGPeerChannel:
		accessHash, _, _, _, _, qerr := t.store.GetTGPeer(TGPeerChannel, parsed.TGPeerID)
		if qerr != nil {
			return nil, qerr
		}
		res, qerr := cli.API().ChannelsGetParticipants(t.ctx, &tg.ChannelsGetParticipantsRequest{
			Channel: &tg.InputChannel{ChannelID: parsed.TGPeerID, AccessHash: accessHash},
			Filter:  &tg.ChannelParticipantsSearch{},
			Offset:  0,
			Limit:   limit,
			Hash:    0,
		})
		if qerr != nil {
			return nil, qerr
		}
		cp, ok := res.(*tg.ChannelsChannelParticipants)
		if !ok {
			return nil, errors.New("unexpected participants response")
		}
		users = tgUsersByID(cp.Users)
		for _, p := range cp.Participants {
			if uid := participantUserID(p); uid != 0 {
				order = append(order, uid)
			}
		}
	default:
		return nil, errors.New("unsupported telegram chat")
	}

	members := make([]Member, 0, len(order))
	seen := make(map[int64]bool, len(order))
	for _, id := range order {
		if id == selfID || seen[id] {
			continue
		}
		u := users[id]
		if u == nil || u.Deleted {
			continue
		}
		seen[id] = true
		members = append(members, Member{
			ID:       strconv.FormatInt(id, 10),
			Name:     formatTGUser(u),
			Username: u.Username,
		})
	}
	sort.Slice(members, func(i, j int) bool {
		return strings.ToLower(members[i].Name) < strings.ToLower(members[j].Name)
	})
	if len(members) > limit {
		members = members[:limit]
	}
	t.cacheMembers(chatID, members)
	return members, nil
}

func (t *tgManager) SendText(chatID, text, replyTo, netID string, mentions []Mention) (string, int64, int64, error) {
	cli, _, err := t.connectedClient()
	if err != nil {
		return "", 0, 0, err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return "", 0, 0, err
	}
	rnd := telegramSendID(netID, cli)
	req := &tg.MessagesSendMessageRequest{
		Peer:     peer,
		Message:  text,
		RandomID: rnd,
	}
	if len(mentions) > 0 {
		entities := make([]tg.MessageEntityClass, 0, len(mentions))
		for _, m := range mentions {
			userID, perr := strconv.ParseInt(strings.TrimSpace(m.ID), 10, 64)
			if perr != nil || userID == 0 || m.Length <= 0 || m.Offset < 0 {
				continue
			}
			if m.Offset+m.Length > utf16Length(text) {
				continue
			}
			entities = append(entities, &tg.MessageEntityMentionName{
				Offset: m.Offset,
				Length: m.Length,
				UserID: userID,
			})
		}
		if len(entities) > 0 {
			req.Entities = entities
		}
	}
	if replyTo != "" {
		if replyID, perr := strconv.Atoi(replyTo); perr == nil && replyID > 0 {
			req.ReplyTo = &tg.InputReplyToMessage{ReplyToMsgID: replyID}
		}
	}
	res, err := cli.API().MessagesSendMessage(t.ctx, req)
	if err != nil {
		return "", 0, 0, err
	}
	msgID, tsMS := extractSentUpdateInfo(res, rnd)
	if msgID == 0 {
		msgID = int(rnd & 0x7fffffff)
	}
	if tsMS == 0 {
		tsMS = time.Now().UnixMilli()
	}
	return strconv.Itoa(msgID), tsMS, int64(msgID), nil
}

func (t *tgManager) SendMedia(chatID, path, mime, caption string, voice bool, durationMS int64, replyTo, netID string) (string, int64, int64, string, error) {
	cli, _, err := t.connectedClient()
	if err != nil {
		return "", 0, 0, "", err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return "", 0, 0, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, 0, "", err
	}
	up := uploader.NewUploader(cli.API())
	inputFile, err := up.FromBytes(t.ctx, filepath.Base(path), data)
	if err != nil {
		return "", 0, 0, "", err
	}

	var inputMedia tg.InputMediaClass
	effectiveMime := mime
	durSec := int(durationMS / 1000)
	switch {
	case voice:
		if effectiveMime == "" {
			effectiveMime = "audio/ogg"
		}
		inputMedia = &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: effectiveMime,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeAudio{
					Voice:    true,
					Duration: durSec,
				},
			},
		}
	case strings.HasPrefix(mime, "image/"):
		inputMedia = &tg.InputMediaUploadedPhoto{
			File: inputFile,
		}
	case strings.HasPrefix(mime, "video/"):
		inputMedia = &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: effectiveMime,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeVideo{
					Duration:          float64(durationMS) / 1000.0,
					SupportsStreaming: true,
				},
				&tg.DocumentAttributeFilename{FileName: filepath.Base(path)},
			},
		}
	case strings.HasPrefix(mime, "audio/"):
		inputMedia = &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: effectiveMime,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeAudio{
					Duration: durSec,
				},
				&tg.DocumentAttributeFilename{FileName: filepath.Base(path)},
			},
		}
	default:
		inputMedia = &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: effectiveMime,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: filepath.Base(path)},
			},
		}
	}

	rnd := telegramSendID(netID, cli)
	req := &tg.MessagesSendMediaRequest{
		Peer:     peer,
		Media:    inputMedia,
		Message:  caption,
		RandomID: rnd,
	}
	if replyTo != "" {
		if replyID, perr := strconv.Atoi(replyTo); perr == nil && replyID > 0 {
			req.ReplyTo = &tg.InputReplyToMessage{ReplyToMsgID: replyID}
		}
	}
	res, err := cli.API().MessagesSendMedia(t.ctx, req)
	if err != nil {
		return "", 0, 0, "", err
	}
	msgID, tsMS := extractSentUpdateInfo(res, rnd)
	if msgID == 0 {
		msgID = int(rnd & 0x7fffffff)
	}
	if tsMS == 0 {
		tsMS = time.Now().UnixMilli()
	}
	realID := strconv.Itoa(msgID)
	cachedPath, _ := writeMediaCache(t.dataDir, chatID, realID, false, effectiveMime, data)
	return realID, tsMS, int64(msgID), cachedPath, nil
}

func telegramSendID(netID string, cli *telegram.Client) int64 {
	if v, err := strconv.ParseInt(netID, 10, 64); err == nil && v > 0 {
		return v
	}
	if rnd, err := cli.RandInt64(); err == nil {
		return rnd
	}
	return time.Now().UnixNano()
}

func extractSentUpdateInfo(res tg.UpdatesClass, rnd int64) (int, int64) {
	switch u := res.(type) {
	case *tg.UpdateShortSentMessage:
		return u.ID, int64(u.Date) * 1000
	case *tg.Updates:
		return findMsgIDInUpdates(u.Updates, rnd)
	case *tg.UpdatesCombined:
		return findMsgIDInUpdates(u.Updates, rnd)
	}
	return 0, 0
}

func findMsgIDInUpdates(list []tg.UpdateClass, rnd int64) (int, int64) {
	var msgID int
	var tsMS int64
	for _, upd := range list {
		switch v := upd.(type) {
		case *tg.UpdateMessageID:
			if v.RandomID == rnd {
				msgID = v.ID
			}
		case *tg.UpdateNewMessage:
			if m, ok := v.Message.(*tg.Message); ok {
				if msgID == 0 || m.ID == msgID {
					msgID = m.ID
					tsMS = int64(m.Date) * 1000
				}
			}
		case *tg.UpdateNewChannelMessage:
			if m, ok := v.Message.(*tg.Message); ok {
				if msgID == 0 || m.ID == msgID {
					msgID = m.ID
					tsMS = int64(m.Date) * 1000
				}
			}
		}
	}
	return msgID, tsMS
}

func (t *tgManager) React(chatID, msgIDStr, key string) error {
	cli, _, err := t.connectedClient()
	if err != nil {
		return err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	msgID, err := strconv.Atoi(msgIDStr)
	if err != nil {
		return fmt.Errorf("invalid telegram message id %q", msgIDStr)
	}
	prev, _ := t.store.TGReactions(chatID, msgIDStr)
	_ = t.store.OptimisticTGReaction(chatID, msgIDStr, key)
	t.batcher.markMessage(chatID, msgIDStr)

	var rx []tg.ReactionClass
	if key != "" {
		rx = []tg.ReactionClass{&tg.ReactionEmoji{Emoticon: key}}
	}
	_, err = cli.API().MessagesSendReaction(t.ctx, &tg.MessagesSendReactionRequest{
		Peer:     peer,
		MsgID:    msgID,
		Reaction: rx,
	})
	if err != nil {
		_ = t.store.SetTGReactions(chatID, msgIDStr, prev)
		t.batcher.markMessage(chatID, msgIDStr)
	}
	return err
}

func (t *tgManager) Edit(chatID, msgIDStr, text string) error {
	cli, _, err := t.connectedClient()
	if err != nil {
		return err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	msgID, err := strconv.Atoi(msgIDStr)
	if err != nil {
		return fmt.Errorf("invalid telegram message id %q", msgIDStr)
	}
	if msg, ok, _ := t.store.GetMessage(chatID, msgIDStr); ok && !msg.FromMe {
		return errors.New("can only edit own messages")
	}
	_, err = cli.API().MessagesEditMessage(t.ctx, &tg.MessagesEditMessageRequest{
		Peer:    peer,
		ID:      msgID,
		Message: text,
	})
	if err != nil {
		return err
	}
	if changed, _ := t.store.EditMessage(chatID, msgIDStr, text); changed {
		t.batcher.markMessage(chatID, msgIDStr)
		t.batcher.markChat(chatID)
	}
	return nil
}

func (t *tgManager) Delete(chatID, msgIDStr string) error {
	cli, _, err := t.connectedClient()
	if err != nil {
		return err
	}
	peer, parsed, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	msgID, err := strconv.Atoi(msgIDStr)
	if err != nil {
		return fmt.Errorf("invalid telegram message id %q", msgIDStr)
	}
	if parsed.TGKind == TGPeerChannel {
		chPeer := peer.(*tg.InputPeerChannel)
		_, err = cli.API().ChannelsDeleteMessages(t.ctx, &tg.ChannelsDeleteMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: chPeer.ChannelID, AccessHash: chPeer.AccessHash},
			ID:      []int{msgID},
		})
	} else {
		_, err = cli.API().MessagesDeleteMessages(t.ctx, &tg.MessagesDeleteMessagesRequest{
			Revoke: true,
			ID:     []int{msgID},
		})
	}
	if err != nil {
		return err
	}
	if changed, _ := t.store.DeleteMessage(chatID, msgIDStr); changed {
		t.batcher.markMessage(chatID, msgIDStr)
		t.batcher.markChat(chatID)
	}
	return nil
}

func (t *tgManager) MarkRead(chatID, upToID string) error {
	peer, parsed, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	var maxID int
	if upToID != "" {
		maxID, _ = strconv.Atoi(upToID)
	}
	if maxID == 0 {
		if chat, ok, _ := t.store.GetChat(chatID); ok && chat.LastMessageID != "" {
			maxID, _ = strconv.Atoi(chat.LastMessageID)
		}
	}
	if maxID > 0 {
		_ = t.store.MarkTGReadInbox(chatID, maxID)
		t.batcher.markChat(chatID)
	} else {
		_, _, _ = t.store.MarkChatRead(chatID, upToID)
		t.batcher.markChat(chatID)
	}

	cli, _, err := t.connectedClient()
	if err != nil {
		return nil
	}
	if parsed.TGKind == TGPeerChannel {
		chPeer := peer.(*tg.InputPeerChannel)
		_, err = cli.API().ChannelsReadHistory(t.ctx, &tg.ChannelsReadHistoryRequest{
			Channel: &tg.InputChannel{ChannelID: chPeer.ChannelID, AccessHash: chPeer.AccessHash},
			MaxID:   maxID,
		})
		return err
	}
	_, err = cli.API().MessagesReadHistory(t.ctx, &tg.MessagesReadHistoryRequest{
		Peer:  peer,
		MaxID: maxID,
	})
	return err
}

func (t *tgManager) Typing(chatID string, active bool) error {
	cli, _, err := t.connectedClient()
	if err != nil {
		return err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	var action tg.SendMessageActionClass = &tg.SendMessageCancelAction{}
	if active {
		action = &tg.SendMessageTypingAction{}
	}
	_, err = cli.API().MessagesSetTyping(t.ctx, &tg.MessagesSetTypingRequest{
		Peer:   peer,
		Action: action,
	})
	return err
}

func (t *tgManager) LoadHistory(chatID, beforeID string) error {
	cli, _, err := t.connectedClient()
	if err != nil {
		return err
	}
	peer, _, err := t.resolveInputPeer(chatID)
	if err != nil {
		return err
	}
	var offsetID int
	if beforeID != "" {
		offsetID, _ = strconv.Atoi(beforeID)
	} else {
		oldestID, _, _, _, found, err := t.store.GetOldestMessageInfo(chatID, "")
		if err == nil && found {
			offsetID, _ = strconv.Atoi(oldestID)
		}
	}
	res, err := cli.API().MessagesGetHistory(t.ctx, &tg.MessagesGetHistoryRequest{
		Peer:     peer,
		OffsetID: offsetID,
		Limit:    50,
	})
	if err != nil {
		return err
	}
	t.ingestMessagesResult(res, chatID)
	return nil
}

func (t *tgManager) ingestMessagesResult(res tg.MessagesMessagesClass, chatID string) {
	var msgs []tg.MessageClass
	var users []tg.UserClass
	var chats []tg.ChatClass
	switch v := res.(type) {
	case *tg.MessagesMessages:
		msgs, users, chats = v.Messages, v.Users, v.Chats
	case *tg.MessagesMessagesSlice:
		msgs, users, chats = v.Messages, v.Users, v.Chats
	case *tg.MessagesChannelMessages:
		msgs, users, chats = v.Messages, v.Users, v.Chats
	default:
		return
	}
	entities := t.cacheSliceEntities(users, chats)
	for _, mc := range msgs {
		t.handleMessage(entities, mc, false, 0)
	}
	if chatID != "" {
		t.batcher.markChat(chatID)
	}
}

func (t *tgManager) syncDialogs(ctx context.Context, api *tg.Client, selfID int64) {
	const maxDialogs = 300
	var offsetDate int
	var offsetID int
	var offsetPeer tg.InputPeerClass = &tg.InputPeerEmpty{}
	fetched := 0

	for fetched < maxDialogs && ctx.Err() == nil {
		res, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetDate: offsetDate,
			OffsetID:   offsetID,
			OffsetPeer: offsetPeer,
			Limit:      100,
		})
		if err != nil {
			return
		}
		var dialogs []tg.DialogClass
		var msgs []tg.MessageClass
		var users []tg.UserClass
		var chats []tg.ChatClass
		switch v := res.(type) {
		case *tg.MessagesDialogs:
			dialogs, msgs, users, chats = v.Dialogs, v.Messages, v.Users, v.Chats
		case *tg.MessagesDialogsSlice:
			dialogs, msgs, users, chats = v.Dialogs, v.Messages, v.Users, v.Chats
		default:
			return
		}
		if len(dialogs) == 0 {
			break
		}

		entities := t.cacheSliceEntities(users, chats)
		msgByID := make(map[string]tg.MessageClass)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				if cid, _ := t.resolvePeerChatID(m.PeerID); cid != "" {
					msgByID[cid+":"+strconv.Itoa(m.ID)] = mc
				}
			}
		}

		var lastMsgDate int
		var lastTopID int
		var lastPeer tg.InputPeerClass

		for _, dc := range dialogs {
			if fetched >= maxDialogs || ctx.Err() != nil {
				break
			}
			d, ok := dc.(*tg.Dialog)
			if !ok {
				continue
			}
			fetched++
			lastTopID = d.TopMessage

			chatID, isGroup := t.resolvePeerChatID(d.Peer)
			if chatID == "" {
				continue
			}

			if pc, ok := d.Peer.(*tg.PeerChannel); ok {
				t.mu.Lock()
				isBroadcast := t.broadcastChannels[pc.ChannelID]
				t.mu.Unlock()
				if isBroadcast {
					continue
				}
				if d.Pts > 0 {
					if _, found, _ := t.store.GetChannelPts(ctx, selfID, pc.ChannelID); !found {
						_ = t.store.SetChannelPts(ctx, selfID, pc.ChannelID, d.Pts)
					}
				}
			}

			inputPeer, _, perr := t.resolveInputPeer(chatID)
			if perr == nil {
				lastPeer = inputPeer
			}

			if mc, ok := msgByID[chatID+":"+strconv.Itoa(d.TopMessage)]; ok {
				if m, ok := mc.(*tg.Message); ok {
					lastMsgDate = m.Date
				}
				t.handleMessage(entities, mc, false, 0)
			}

			parsed, _ := ParseChatID(chatID)
			_, chatName, photoID, _, _, _ := t.store.GetTGPeer(parsed.TGKind, parsed.TGPeerID)
			hasAvatar := photoID != 0
			isPinned := d.Pinned
			isArchived := d.FolderID == 1
			isMuted := d.NotifySettings.MuteUntil > int(time.Now().Unix())
			unread := d.UnreadCount
			mentions := d.UnreadMentionsCount
			readInbox := d.ReadInboxMaxID

			_ = t.store.UpsertChatFromSync(ChatSyncUpdate{
				ID:             chatID,
				Network:        NetworkTelegram,
				Name:           chatName,
				IsGroup:        isGroup,
				HasAvatar:      &hasAvatar,
				IsPinned:       &isPinned,
				IsArchived:     &isArchived,
				IsMuted:        &isMuted,
				UnreadCount:    &unread,
				MentionCount:   &mentions,
				ReadInboxMaxID: &readInbox,
			})
			if d.ReadOutboxMaxID > 0 {
				_, _ = t.store.MarkTGReadOutbox(chatID, d.ReadOutboxMaxID)
			}

			_, topStored, _ := t.store.GetMessage(chatID, strconv.Itoa(d.TopMessage))
			if perr == nil && !topStored {
				hRes, herr := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
					Peer:  inputPeer,
					Limit: 30,
				})
				if herr == nil {
					t.ingestMessagesResult(hRes, chatID)
				}
			}
			t.batcher.markChat(chatID)
		}

		if len(dialogs) < 100 || lastPeer == nil {
			break
		}
		offsetDate = lastMsgDate
		offsetID = lastTopID
		offsetPeer = lastPeer
	}
}

func (t *tgManager) cacheSliceEntities(users []tg.UserClass, chats []tg.ChatClass) tg.Entities {
	e := tg.Entities{
		Users:    make(map[int64]*tg.User),
		Chats:    make(map[int64]*tg.Chat),
		Channels: make(map[int64]*tg.Channel),
	}
	for _, uc := range users {
		if u, ok := uc.(*tg.User); ok && u != nil {
			e.Users[u.ID] = u
		}
	}
	for _, cc := range chats {
		switch c := cc.(type) {
		case *tg.Chat:
			if c != nil {
				e.Chats[c.ID] = c
			}
		case *tg.Channel:
			if c != nil {
				e.Channels[c.ID] = c
			}
		}
	}
	t.cacheEntities(e)
	return e
}

func (t *tgManager) cacheEntities(e tg.Entities) {
	for id, u := range e.Users {
		if u == nil {
			continue
		}
		name := formatTGUser(u)
		photoID, dcID := extractUserPhoto(u.Photo)
		_ = t.store.UpsertTGPeer(TGPeerUser, id, u.AccessHash, name, photoID, dcID, u.Min)
	}
	for id, c := range e.Chats {
		if c == nil {
			continue
		}
		photoID, dcID := extractChatPhoto(c.Photo)
		_ = t.store.UpsertTGPeer(TGPeerChat, id, 0, c.Title, photoID, dcID, false)
	}
	for id, ch := range e.Channels {
		if ch == nil {
			continue
		}
		if ch.Broadcast && !ch.Megagroup {
			t.mu.Lock()
			t.broadcastChannels[id] = true
			t.mu.Unlock()
		} else if ch.Megagroup {
			t.mu.Lock()
			t.broadcastChannels[id] = false
			t.mu.Unlock()
		}
		photoID, dcID := extractChatPhoto(ch.Photo)
		_ = t.store.UpsertTGPeer(TGPeerChannel, id, ch.AccessHash, ch.Title, photoID, dcID, ch.Min)
	}
}

func extractUserPhoto(p tg.UserProfilePhotoClass) (int64, int) {
	if up, ok := p.(*tg.UserProfilePhoto); ok && up != nil {
		return up.PhotoID, up.DCID
	}
	return 0, 0
}

func extractChatPhoto(p tg.ChatPhotoClass) (int64, int) {
	if cp, ok := p.(*tg.ChatPhoto); ok && cp != nil {
		return cp.PhotoID, cp.DCID
	}
	return 0, 0
}

func (t *tgManager) resolvePeerChatID(peer tg.PeerClass) (string, bool) {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return FormatTGChatID(TGPeerUser, p.UserID), false
	case *tg.PeerChat:
		return FormatTGChatID(TGPeerChat, p.ChatID), true
	case *tg.PeerChannel:
		return FormatTGChatID(TGPeerChannel, p.ChannelID), true
	default:
		return "", false
	}
}

func (t *tgManager) isBroadcastChannel(chatID string) bool {
	parsed, err := ParseChatID(chatID)
	if err != nil || parsed.TGKind != TGPeerChannel {
		return false
	}
	t.mu.Lock()
	b := t.broadcastChannels[parsed.TGPeerID]
	t.mu.Unlock()
	return b
}

func (t *tgManager) handleMessage(e tg.Entities, msgClass tg.MessageClass, isLive bool, _ int64) {
	t.cacheEntities(e)
	m, ok := msgClass.(*tg.Message)
	if !ok || m == nil {
		return
	}
	chatID, isGroup := t.resolvePeerChatID(m.PeerID)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}

	parsedChat, _ := ParseChatID(chatID)
	_, chatName, photoID, _, _, _ := t.store.GetTGPeer(parsedChat.TGKind, parsedChat.TGPeerID)
	if chatName == "" {
		chatName = chatID
	}
	hasAvatar := photoID != 0
	_ = t.store.UpsertChatFromSync(ChatSyncUpdate{
		ID:        chatID,
		Network:   NetworkTelegram,
		Name:      chatName,
		IsGroup:   isGroup,
		HasAvatar: &hasAvatar,
	})

	senderID, senderName := t.resolveSender(m, chatName)
	kind, text, mediaInfo, metaBytes := extractTGMessageContent(m)
	text = t.resolveTGMentions(text, m.Entities, e.Users)

	var replyTo *ReplyTo
	if rh, ok := m.ReplyTo.(*tg.MessageReplyHeader); ok && rh != nil && rh.ReplyToMsgID > 0 {
		replyID := strconv.Itoa(rh.ReplyToMsgID)
		rt := &ReplyTo{ID: replyID}
		if qm, qok, _ := t.store.GetMessage(chatID, replyID); qok {
			rt.SenderName = qm.SenderName
			rt.Preview = BuildPreviewText(qm.Kind, qm.Text)
		} else if rh.QuoteText != "" {
			rt.Preview = rh.QuoteText
		}
		replyTo = rt
	}

	_, edited := m.GetEditDate()
	msgIDStr := strconv.Itoa(m.ID)
	status := ""
	if m.Out {
		status = "sent"
		if outboxMax := t.store.GetTGOutboxMaxID(chatID); outboxMax > 0 && m.ID <= outboxMax {
			status = "read"
		}
	}

	stored := StoredMessage{
		Message: Message{
			ID:         msgIDStr,
			ChatID:     chatID,
			SenderID:   senderID,
			SenderName: senderName,
			FromMe:     m.Out,
			TS:         int64(m.Date) * 1000,
			Kind:       kind,
			Text:       text,
			Media:      mediaInfo,
			ReplyTo:    replyTo,
			Edited:     edited,
			Status:     status,
		},
		SortOrder: int64(m.ID),
		MediaMeta: metaBytes,
	}

	inserted, err := t.store.UpsertMessage(stored, isLive && !m.Out, m.Mentioned)
	if err != nil {
		return
	}

	if rx, ok := m.GetReactions(); ok {
		rxList := convertTGReactions(rx.Results)
		_ = t.store.SetTGReactions(chatID, msgIDStr, rxList)
		stored.Reactions = rxList
	}

	t.batcher.markMessage(chatID, msgIDStr)
	t.batcher.markChat(chatID)

	if isLive && inserted && !m.Out {
		t.emit(EventMessage{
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
			Reactions:  stored.Reactions,
			Edited:     stored.Edited,
			Status:     stored.Status,
		})
	}
}

func (t *tgManager) handleEditedMessage(e tg.Entities, msgClass tg.MessageClass) {
	t.cacheEntities(e)
	m, ok := msgClass.(*tg.Message)
	if !ok || m == nil {
		return
	}
	chatID, _ := t.resolvePeerChatID(m.PeerID)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}
	t.handleMessage(e, msgClass, false, 0)
}

func (t *tgManager) handleDeletedMessages(channelID int64, ids []int) {
	if len(ids) == 0 {
		return
	}
	if channelID != 0 {
		chatID := FormatTGChatID(TGPeerChannel, channelID)
		for _, id := range ids {
			idStr := strconv.Itoa(id)
			if changed, _ := t.store.DeleteMessage(chatID, idStr); changed {
				t.batcher.markMessage(chatID, idStr)
			}
		}
		t.batcher.markChat(chatID)
		return
	}
	affected, err := t.store.DeleteTGNonChannelMessages(ids)
	if err != nil {
		return
	}
	for chatID, msgIDs := range affected {
		for _, idStr := range msgIDs {
			t.batcher.markMessage(chatID, idStr)
		}
		t.batcher.markChat(chatID)
	}
}

func (t *tgManager) handleUpdateReactions(e tg.Entities, upd *tg.UpdateMessageReactions) {
	t.cacheEntities(e)
	if upd == nil {
		return
	}
	chatID, _ := t.resolvePeerChatID(upd.Peer)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}
	msgIDStr := strconv.Itoa(upd.MsgID)
	rxList := convertTGReactions(upd.Reactions.Results)
	_ = t.store.SetTGReactions(chatID, msgIDStr, rxList)
	t.batcher.markMessage(chatID, msgIDStr)
}

func (t *tgManager) handleReadInbox(e tg.Entities, read tg.AnyRead) {
	t.cacheEntities(e)
	chatID, _ := t.resolvePeerChatID(read.Peer)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}
	if err := t.store.MarkTGReadInbox(chatID, read.MaxID); err == nil {
		t.batcher.markChat(chatID)
	}
}

func (t *tgManager) handleReadOutbox(e tg.Entities, read tg.AnyRead) {
	t.cacheEntities(e)
	chatID, _ := t.resolvePeerChatID(read.Peer)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}
	if ids, err := t.store.MarkTGReadOutbox(chatID, read.MaxID); err == nil && len(ids) > 0 {
		for _, id := range ids {
			t.batcher.markMessage(chatID, id)
		}
	}
}

func (t *tgManager) handleTyping(e tg.Entities, typing tg.AnyTyping) {
	t.cacheEntities(e)
	chatID, _ := t.resolvePeerChatID(typing.Peer)
	if chatID == "" || t.isBroadcastChannel(chatID) {
		return
	}
	var uid, name string
	switch p := typing.From.(type) {
	case *tg.PeerUser:
		t.mu.Lock()
		selfID := t.selfID
		t.mu.Unlock()
		if p.UserID == selfID {
			return
		}
		uid = strconv.FormatInt(p.UserID, 10)
		_, name, _, _, _, _ = t.store.GetTGPeer(TGPeerUser, p.UserID)
		if name == "" {
			name = uid
		}
	default:
		return
	}
	_, isCancel := typing.Action.(*tg.SendMessageCancelAction)
	t.typing.setTyping(chatID, TypingUser{ID: uid, Name: name}, !isCancel)
}

func convertTGReactions(results []tg.ReactionCount) []Reaction {
	if len(results) == 0 {
		return nil
	}
	out := make([]Reaction, 0, len(results))
	for _, rc := range results {
		var key string
		if em, ok := rc.Reaction.(*tg.ReactionEmoji); ok && em != nil {
			key = em.Emoticon
		}
		if key == "" {
			continue
		}
		_, mine := rc.GetChosenOrder()
		out = append(out, Reaction{
			Key:   key,
			Count: rc.Count,
			Mine:  mine,
		})
	}
	return out
}

func extractTGMessageContent(m *tg.Message) (kind, text string, media *MediaInfo, metaBytes []byte) {
	text = m.Message
	if m.Media == nil {
		return "text", text, nil, nil
	}
	switch med := m.Media.(type) {
	case *tg.MessageMediaEmpty, *tg.MessageMediaWebPage:
		return "text", text, nil, nil
	case *tg.MessageMediaGeo:
		if gp, ok := med.Geo.(*tg.GeoPoint); ok && gp != nil {
			return "location", fmt.Sprintf("%.6f, %.6f", gp.Lat, gp.Long), nil, nil
		}
		return "location", text, nil, nil
	case *tg.MessageMediaGeoLive:
		if gp, ok := med.Geo.(*tg.GeoPoint); ok && gp != nil {
			return "location", fmt.Sprintf("%.6f, %.6f", gp.Lat, gp.Long), nil, nil
		}
		return "location", text, nil, nil
	case *tg.MessageMediaVenue:
		if gp, ok := med.Geo.(*tg.GeoPoint); ok && gp != nil {
			return "location", formatLocationText(med.Title, med.Address, gp.Lat, gp.Long), nil, nil
		}
		return "location", formatLocationText(med.Title, med.Address, 0, 0), nil, nil
	case *tg.MessageMediaPhoto:
		photo, ok := med.Photo.(*tg.Photo)
		if !ok || photo == nil {
			return "image", text, &MediaInfo{Mime: "image/jpeg", HasThumbnail: false}, nil
		}
		var fullSize, thumbSize string
		var w, h int
		var sz int64
		for _, s := range photo.Sizes {
			switch ps := s.(type) {
			case *tg.PhotoSize:
				if thumbSize == "" {
					thumbSize = ps.Type
				}
				fullSize = ps.Type
				w, h, sz = ps.W, ps.H, int64(ps.Size)
			case *tg.PhotoSizeProgressive:
				if thumbSize == "" {
					thumbSize = ps.Type
				}
				fullSize = ps.Type
				w, h = ps.W, ps.H
				if len(ps.Sizes) > 0 {
					sz = int64(ps.Sizes[len(ps.Sizes)-1])
				}
			}
		}
		meta := tgMediaMeta{
			Kind:       "photo",
			ID:         photo.ID,
			AccessHash: photo.AccessHash,
			FileRef:    photo.FileReference,
			DCID:       photo.DCID,
			ThumbSize:  thumbSize,
			PhotoSize:  fullSize,
			Mime:       "image/jpeg",
		}
		rawMeta, _ := json.Marshal(meta)
		return "image", text, &MediaInfo{
			Mime:         "image/jpeg",
			Size:         sz,
			Width:        w,
			Height:       h,
			HasThumbnail: thumbSize != "",
		}, rawMeta
	case *tg.MessageMediaDocument:
		doc, ok := med.Document.(*tg.Document)
		if !ok || doc == nil {
			return "file", text, &MediaInfo{}, nil
		}
		kind = "file"
		var filename string
		var w, h int
		var durMS int64
		for _, attr := range doc.Attributes {
			switch a := attr.(type) {
			case *tg.DocumentAttributeSticker:
				kind = "sticker"
			case *tg.DocumentAttributeVideo:
				kind = "video"
				w, h = a.W, a.H
				durMS = int64(a.Duration * 1000)
			case *tg.DocumentAttributeAudio:
				if a.Voice {
					kind = "voice"
				} else {
					kind = "audio"
				}
				durMS = int64(a.Duration * 1000)
			case *tg.DocumentAttributeImageSize:
				w, h = a.W, a.H
			case *tg.DocumentAttributeFilename:
				filename = a.FileName
			}
		}
		var thumbSize string
		for _, th := range doc.Thumbs {
			if ps, ok := th.(*tg.PhotoSize); ok && ps != nil && ps.Type != "" {
				thumbSize = ps.Type
				break
			}
		}
		meta := tgMediaMeta{
			Kind:       "document",
			ID:         doc.ID,
			AccessHash: doc.AccessHash,
			FileRef:    doc.FileReference,
			DCID:       doc.DCID,
			ThumbSize:  thumbSize,
			Mime:       doc.MimeType,
		}
		rawMeta, _ := json.Marshal(meta)
		return kind, text, &MediaInfo{
			Mime:         doc.MimeType,
			Filename:     filename,
			Size:         doc.Size,
			Width:        w,
			Height:       h,
			DurationMS:   durMS,
			HasThumbnail: thumbSize != "",
		}, rawMeta
	default:
		return "unsupported", text, nil, nil
	}
}

func (t *tgManager) downloadMedia(chatID, msgID string, thumbnail bool) (string, string, error) {
	stored, ok, err := t.store.GetMessageMediaMeta(chatID, msgID)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", errors.New("message not found")
	}
	if thumbnail && stored.ThumbPath != "" {
		if _, serr := os.Stat(stored.ThumbPath); serr == nil {
			return stored.ThumbPath, stored.ThumbMime, nil
		}
	}
	if !thumbnail && stored.MediaPath != "" {
		if _, serr := os.Stat(stored.MediaPath); serr == nil {
			return stored.MediaPath, stored.MediaMime, nil
		}
	}
	if len(stored.MediaMeta) == 0 {
		return "", "", errors.New("message has no downloadable media")
	}
	var meta tgMediaMeta
	if err := json.Unmarshal(stored.MediaMeta, &meta); err != nil {
		return "", "", fmt.Errorf("decode telegram media metadata: %w", err)
	}
	cli, _, err := t.connectedClient()
	if err != nil {
		return "", "", err
	}

	data, mime, dlErr := t.fetchTGMediaBytes(cli.API(), meta, thumbnail)
	if dlErr != nil && tgerr.Is(dlErr, "FILE_REFERENCE_EXPIRED") {
		if refreshed, rerr := t.refreshMediaMeta(cli.API(), chatID, msgID); rerr == nil {
			meta = refreshed
			data, mime, dlErr = t.fetchTGMediaBytes(cli.API(), meta, thumbnail)
		}
	}
	if dlErr != nil {
		return "", "", dlErr
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	path, err := writeMediaCache(t.dataDir, chatID, msgID, thumbnail, mime, data)
	if err != nil {
		return "", "", err
	}
	_ = t.store.SaveMessageMediaCache(chatID, msgID, thumbnail, path, mime)
	return path, mime, nil
}

func (t *tgManager) fetchTGMediaBytes(api *tg.Client, meta tgMediaMeta, thumbnail bool) ([]byte, string, error) {
	var loc tg.InputFileLocationClass
	mime := meta.Mime
	switch meta.Kind {
	case "photo":
		size := meta.PhotoSize
		if thumbnail && meta.ThumbSize != "" {
			size = meta.ThumbSize
		}
		loc = &tg.InputPhotoFileLocation{
			ID:            meta.ID,
			AccessHash:    meta.AccessHash,
			FileReference: meta.FileRef,
			ThumbSize:     size,
		}
		if mime == "" {
			mime = "image/jpeg"
		}
	case "document":
		thumb := ""
		if thumbnail {
			if meta.ThumbSize == "" {
				return nil, "", errors.New("thumbnail unavailable")
			}
			thumb = meta.ThumbSize
			mime = "image/jpeg"
		}
		loc = &tg.InputDocumentFileLocation{
			ID:            meta.ID,
			AccessHash:    meta.AccessHash,
			FileReference: meta.FileRef,
			ThumbSize:     thumb,
		}
	default:
		return nil, "", errors.New("unsupported media kind")
	}

	var buf bytes.Buffer
	_, err := downloader.NewDownloader().Download(api, loc).Stream(t.ctx, &buf)
	if err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mime, nil
}

func (t *tgManager) refreshMediaMeta(api *tg.Client, chatID, msgIDStr string) (tgMediaMeta, error) {
	peer, parsed, err := t.resolveInputPeer(chatID)
	if err != nil {
		return tgMediaMeta{}, err
	}
	msgID, err := strconv.Atoi(msgIDStr)
	if err != nil {
		return tgMediaMeta{}, err
	}
	var res tg.MessagesMessagesClass
	if parsed.TGKind == TGPeerChannel {
		chPeer := peer.(*tg.InputPeerChannel)
		res, err = api.ChannelsGetMessages(t.ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: chPeer.ChannelID, AccessHash: chPeer.AccessHash},
			ID:      []tg.InputMessageClass{&tg.InputMessageID{ID: msgID}},
		})
	} else {
		res, err = api.MessagesGetMessages(t.ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: msgID}})
	}
	if err != nil {
		return tgMediaMeta{}, err
	}
	var msgs []tg.MessageClass
	switch v := res.(type) {
	case *tg.MessagesMessages:
		msgs = v.Messages
	case *tg.MessagesMessagesSlice:
		msgs = v.Messages
	case *tg.MessagesChannelMessages:
		msgs = v.Messages
	}
	for _, mc := range msgs {
		if m, ok := mc.(*tg.Message); ok && m.ID == msgID {
			_, _, _, metaBytes := extractTGMessageContent(m)
			if len(metaBytes) > 0 {
				var meta tgMediaMeta
				if json.Unmarshal(metaBytes, &meta) == nil {
					_ = t.store.UpdateMessageMediaMeta(chatID, msgIDStr, metaBytes)
					return meta, nil
				}
			}
		}
	}
	return tgMediaMeta{}, errors.New("could not refresh telegram file reference")
}

func (t *tgManager) downloadAvatar(chatID string) (string, string, error) {
	path, mime, _, hasAvatar, err := t.store.GetChatAvatar(chatID)
	if err != nil {
		return "", "", err
	}
	if path != "" {
		if _, serr := os.Stat(path); serr == nil {
			return path, mime, nil
		}
	}

	peer, parsed, err := t.resolveInputPeer(chatID)
	if err != nil {
		return "", "", err
	}
	accessHash, _, photoID, _, _, err := t.store.GetTGPeer(parsed.TGKind, parsed.TGPeerID)
	if err != nil {
		return "", "", err
	}
	if photoID == 0 && !hasAvatar {
		return "", "", nil
	}

	cli, _, err := t.connectedClient()
	if err != nil {
		return "", "", err
	}
	if photoID == 0 {
		photoID = t.fetchPeerPhotoID(cli.API(), parsed, accessHash)
		if photoID == 0 {
			_ = t.store.SetChatAvatar(chatID, "", "", "", false)
			return "", "", nil
		}
	}

	var buf bytes.Buffer
	_, err = downloader.NewDownloader().Download(cli.API(), &tg.InputPeerPhotoFileLocation{
		Peer:    peer,
		PhotoID: photoID,
		Big:     false,
	}).Stream(t.ctx, &buf)
	if err != nil {
		return "", "", err
	}
	avatarPath, err := writeAvatarCache(t.dataDir, chatID, "image/jpeg", buf.Bytes())
	if err != nil {
		return "", "", err
	}
	_ = t.store.SetChatAvatar(chatID, avatarPath, "image/jpeg", strconv.FormatInt(photoID, 10), true)
	return avatarPath, "image/jpeg", nil
}

func (t *tgManager) fetchPeerPhotoID(api *tg.Client, parsed ParsedChatID, accessHash int64) int64 {
	switch parsed.TGKind {
	case TGPeerUser:
		users, err := api.UsersGetUsers(t.ctx, []tg.InputUserClass{
			&tg.InputUser{UserID: parsed.TGPeerID, AccessHash: accessHash},
		})
		if err == nil && len(users) > 0 {
			if u, ok := users[0].(*tg.User); ok {
				t.cacheSliceEntities(users, nil)
				pid, _ := extractUserPhoto(u.Photo)
				return pid
			}
		}
	case TGPeerChat:
		res, err := api.MessagesGetChats(t.ctx, []int64{parsed.TGPeerID})
		if err == nil {
			var chats []tg.ChatClass
			if mc, ok := res.(*tg.MessagesChats); ok {
				chats = mc.Chats
			} else if mcs, ok := res.(*tg.MessagesChatsSlice); ok {
				chats = mcs.Chats
			}
			t.cacheSliceEntities(nil, chats)
			if len(chats) > 0 {
				if c, ok := chats[0].(*tg.Chat); ok {
					pid, _ := extractChatPhoto(c.Photo)
					return pid
				}
			}
		}
	case TGPeerChannel:
		res, err := api.ChannelsGetChannels(t.ctx, []tg.InputChannelClass{
			&tg.InputChannel{ChannelID: parsed.TGPeerID, AccessHash: accessHash},
		})
		if err == nil {
			var chats []tg.ChatClass
			if mc, ok := res.(*tg.MessagesChats); ok {
				chats = mc.Chats
			} else if mcs, ok := res.(*tg.MessagesChatsSlice); ok {
				chats = mcs.Chats
			}
			t.cacheSliceEntities(nil, chats)
			if len(chats) > 0 {
				if ch, ok := chats[0].(*tg.Channel); ok {
					pid, _ := extractChatPhoto(ch.Photo)
					return pid
				}
			}
		}
	}
	return 0
}

func (t *tgManager) resolveSender(m *tg.Message, fallback string) (string, string) {
	if m.FromID != nil {
		switch p := m.FromID.(type) {
		case *tg.PeerUser:
			uid := strconv.FormatInt(p.UserID, 10)
			_, name, _, _, _, _ := t.store.GetTGPeer(TGPeerUser, p.UserID)
			if name == "" {
				name = uid
			}
			return uid, name
		case *tg.PeerChannel:
			cid := strconv.FormatInt(p.ChannelID, 10)
			_, name, _, _, _, _ := t.store.GetTGPeer(TGPeerChannel, p.ChannelID)
			if name == "" {
				name = cid
			}
			return cid, name
		case *tg.PeerChat:
			cid := strconv.FormatInt(p.ChatID, 10)
			_, name, _, _, _, _ := t.store.GetTGPeer(TGPeerChat, p.ChatID)
			if name == "" {
				name = cid
			}
			return cid, name
		}
	}
	t.mu.Lock()
	selfID := t.selfID
	selfName := t.selfName
	t.mu.Unlock()
	if m.Out {
		idStr := ""
		if selfID != 0 {
			idStr = strconv.FormatInt(selfID, 10)
		}
		return idStr, selfName
	}
	if p, ok := m.PeerID.(*tg.PeerUser); ok {
		return strconv.FormatInt(p.UserID, 10), fallback
	}
	return "", fallback
}

func formatTGUser(u *tg.User) string {
	if u == nil {
		return ""
	}
	full := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if full != "" {
		return full
	}
	if u.Username != "" {
		return "@" + u.Username
	}
	if u.Phone != "" {
		return "+" + strings.TrimPrefix(u.Phone, "+")
	}
	return strconv.FormatInt(u.ID, 10)
}

type mentionReplacement struct {
	start int
	end   int
	text  string
}

func (t *tgManager) resolveTGMentions(text string, entities []tg.MessageEntityClass, users map[int64]*tg.User) string {
	if text == "" || len(entities) == 0 {
		return text
	}
	runes := []rune(text)
	repls := make([]mentionReplacement, 0, len(entities))
	for _, entity := range entities {
		userID := tgMentionUserID(entity)
		if userID == 0 {
			continue
		}
		offset, length := tgMentionSpan(entity)
		if length <= 0 || offset < 0 {
			continue
		}
		start := utf16ToRuneIndex(runes, offset)
		end := utf16ToRuneIndex(runes, offset+length)
		if start < 0 || end > len(runes) || start >= end {
			continue
		}
		name := t.mentionDisplayName(userID, users)
		if name == "" {
			continue
		}
		repls = append(repls, mentionReplacement{start: start, end: end, text: name})
	}
	repls = append(repls, tgTextLinkReplacements(runes, entities)...)
	return applyMentionReplacements(runes, repls)
}

func appendTGTextLinks(text string, entities []tg.MessageEntityClass) string {
	if text == "" || len(entities) == 0 {
		return text
	}
	runes := []rune(text)
	return applyMentionReplacements(runes, tgTextLinkReplacements(runes, entities))
}

func tgTextLinkReplacements(runes []rune, entities []tg.MessageEntityClass) []mentionReplacement {
	var repls []mentionReplacement
	for _, entity := range entities {
		link, ok := entity.(*tg.MessageEntityTextURL)
		if !ok || link == nil || link.Length <= 0 || link.Offset < 0 {
			continue
		}
		if !strings.HasPrefix(link.URL, "http://") && !strings.HasPrefix(link.URL, "https://") {
			continue
		}
		start := utf16ToRuneIndex(runes, link.Offset)
		end := utf16ToRuneIndex(runes, link.Offset+link.Length)
		if start < 0 || end > len(runes) || start >= end || string(runes[start:end]) == link.URL {
			continue
		}
		repls = append(repls, mentionReplacement{start: end, end: end, text: " (" + link.URL + ")"})
	}
	return repls
}

func applyMentionReplacements(runes []rune, repls []mentionReplacement) string {
	if len(repls) == 0 {
		return string(runes)
	}
	sort.SliceStable(repls, func(i, j int) bool {
		if repls[i].start != repls[j].start {
			return repls[i].start > repls[j].start
		}
		return repls[i].end > repls[j].end
	})
	for _, r := range repls {
		runes = append(runes[:r.start], append([]rune(r.text), runes[r.end:]...)...)
	}
	return string(runes)
}

func (t *tgManager) mentionDisplayName(userID int64, users map[int64]*tg.User) string {
	if u := users[userID]; u != nil {
		if u.Username != "" {
			return "@" + u.Username
		}
		name := formatTGUser(u)
		if name != "" && name != strconv.FormatInt(userID, 10) {
			return "@" + name
		}
	}
	if t.store != nil {
		if _, name, _, _, _, _ := t.store.GetTGPeer(TGPeerUser, userID); name != "" && name != strconv.FormatInt(userID, 10) {
			return "@" + name
		}
	}
	return ""
}

func tgMentionUserID(entity tg.MessageEntityClass) int64 {
	switch e := entity.(type) {
	case *tg.MessageEntityMentionName:
		if e != nil {
			return e.UserID
		}
	case *tg.MessageEntityTextURL:
		if e == nil || !strings.HasPrefix(e.URL, "tg://user?id=") {
			return 0
		}
		raw := strings.TrimPrefix(e.URL, "tg://user?id=")
		if idx := strings.IndexAny(raw, "&#?"); idx >= 0 {
			raw = raw[:idx]
		}
		userID, err := strconv.ParseInt(raw, 10, 64)
		if err == nil {
			return userID
		}
	}
	return 0
}

func tgMentionSpan(entity tg.MessageEntityClass) (int, int) {
	switch e := entity.(type) {
	case *tg.MessageEntityMentionName:
		if e != nil {
			return e.Offset, e.Length
		}
	case *tg.MessageEntityTextURL:
		if e != nil {
			return e.Offset, e.Length
		}
	}
	return 0, 0
}

func utf16ToRuneIndex(runes []rune, units int) int {
	if units <= 0 {
		return 0
	}
	count := 0
	for i, r := range runes {
		if count >= units {
			return i
		}
		if r > 0xffff {
			count += 2
		} else {
			count++
		}
	}
	return len(runes)
}

func utf16Length(s string) int {
	count := 0
	for _, r := range s {
		if r > 0xffff {
			count += 2
		} else {
			count++
		}
	}
	return count
}

func (t *tgManager) stop() {
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	runCancel := t.runCancel
	t.mu.Unlock()

	t.cancel()
	if runCancel != nil {
		runCancel()
	}
	t.wg.Wait()
}
