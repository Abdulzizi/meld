package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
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

type tgPeerInfo struct {
	accessHash int64
	name       string
}

type tgManager struct {
	ctx         context.Context
	cancel      context.CancelFunc
	emit        func(any)
	apiID       int
	apiHash     string
	sessionPath string

	mu        sync.Mutex
	state     string
	user      string
	selfID    int64
	selfName  string
	client    *telegram.Client
	runCancel context.CancelFunc
	runDone   chan struct{}
	codeCh    chan string
	passCh    chan string
	stopped   bool
	users     map[int64]tgPeerInfo
	chats     map[int64]string
	channels  map[int64]tgPeerInfo
	wg        sync.WaitGroup
}

func newTGManager(parentCtx context.Context, dataDir string, apiID int, apiHash string, emit func(any)) *tgManager {
	ctx, cancel := context.WithCancel(parentCtx)
	t := &tgManager{
		ctx:         ctx,
		cancel:      cancel,
		emit:        emit,
		apiID:       apiID,
		apiHash:     apiHash,
		sessionPath: filepath.Join(dataDir, "telegram.session"),
		state:       "logged_out",
		users:       make(map[int64]tgPeerInfo),
		chats:       make(map[int64]string),
		channels:    make(map[int64]tgPeerInfo),
	}

	if apiID > 0 && apiHash != "" {
		if info, err := os.Stat(t.sessionPath); err == nil && info.Size() > 0 {
			t.startClient("", true)
		}
	}

	return t
}

func (t *tgManager) setState(state, user string) {
	t.mu.Lock()
	t.state = state
	t.user = user
	t.mu.Unlock()
	t.emit(EventTGState{Type: "tg_state", State: state, User: user})
}

func (t *tgManager) emitState() {
	t.mu.Lock()
	state := t.state
	user := t.user
	t.mu.Unlock()
	t.emit(EventTGState{Type: "tg_state", State: state, User: user})
}

func (t *tgManager) login(phone string) {
	if t.apiID <= 0 || strings.TrimSpace(t.apiHash) == "" {
		t.emit(EventError{Type: "error", Network: "telegram", Message: "telegram api_id and api_hash are required"})
		return
	}
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.cancelRunAndWait()
		t.startClient(phone, false)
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

func (t *tgManager) startClient(phone string, autoOnly bool) {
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
		Handler: dispatcher,
	})
	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewMessage) error {
		t.handleMessage(e, update.Message)
		return nil
	})
	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewChannelMessage) error {
		t.handleMessage(e, update.Message)
		return nil
	})

	client := telegram.NewClient(t.apiID, t.apiHash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: t.sessionPath},
		UpdateHandler:  gaps,
	})

	t.client = client
	t.runCancel = runCancel
	t.runDone = done
	t.codeCh = codeCh
	t.passCh = passCh
	t.state = "connecting"
	t.user = ""
	t.mu.Unlock()

	t.emit(EventTGState{Type: "tg_state", State: "connecting", User: ""})

	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		defer close(done)
		defer runCancel()

		err := client.Run(runCtx, func(ctx context.Context) error {
			if autoOnly {
				status, err := client.Auth().Status(ctx)
				if err != nil {
					return err
				}
				if !status.Authorized {
					t.setState("logged_out", "")
					return nil
				}
			} else {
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
			}

			self, err := client.Self(ctx)
			if err != nil {
				return err
			}
			selfName := formatTGUser(self)
			t.mu.Lock()
			t.selfID = self.ID
			t.selfName = selfName
			t.users[self.ID] = tgPeerInfo{accessHash: self.AccessHash, name: selfName}
			t.mu.Unlock()

			t.setState("connected", selfName)

			return gaps.Run(ctx, client.API(), self.ID, updates.AuthOptions{
				Forget: true,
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
				t.emit(EventError{Type: "error", Network: "telegram", Message: err.Error()})
			} else if autoOnly {
				t.setState("logged_out", "")
			}
		}
	}()
}

func (t *tgManager) submitCode(code string) {
	t.mu.Lock()
	state := t.state
	ch := t.codeCh
	t.mu.Unlock()
	if state != "wait_code" || ch == nil {
		t.emit(EventError{Type: "error", Network: "telegram", Message: "telegram is not waiting for code"})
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
		t.emit(EventError{Type: "error", Network: "telegram", Message: "telegram is not waiting for password"})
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
		t.mu.Lock()
		t.selfID = 0
		t.selfName = ""
		if !t.stopped {
			t.state = "logged_out"
			t.user = ""
		}
		t.mu.Unlock()
		if t.ctx.Err() == nil {
			t.emit(EventTGState{Type: "tg_state", State: "logged_out", User: ""})
		}
	}()
}

func (t *tgManager) send(chatID, text string) {
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		peer, err := parseTGChatID(chatID)
		if err != nil {
			t.emit(EventError{Type: "error", Network: "telegram", Message: err.Error()})
			return
		}
		t.mu.Lock()
		cli := t.client
		state := t.state
		t.mu.Unlock()
		if cli == nil || state != "connected" {
			t.emit(EventError{Type: "error", Network: "telegram", Message: "telegram is not connected"})
			return
		}
		rnd, err := cli.RandInt64()
		if err != nil {
			rnd = time.Now().UnixNano()
		}
		_, err = cli.API().MessagesSendMessage(t.ctx, &tg.MessagesSendMessageRequest{
			Peer:     peer,
			Message:  text,
			RandomID: rnd,
		})
		if err != nil && t.ctx.Err() == nil {
			t.emit(EventError{Type: "error", Network: "telegram", Message: err.Error()})
		}
	}()
}

func (t *tgManager) cacheEntities(e tg.Entities) {
	t.mu.Lock()
	for id, u := range e.Users {
		if u != nil {
			name := formatTGUser(u)
			info := t.users[id]
			if u.AccessHash != 0 {
				info.accessHash = u.AccessHash
			}
			if name != "" {
				info.name = name
			}
			t.users[id] = info
		}
	}
	for id, c := range e.Chats {
		if c != nil && c.Title != "" {
			t.chats[id] = c.Title
		}
	}
	for id, ch := range e.Channels {
		if ch != nil {
			info := t.channels[id]
			if ch.AccessHash != 0 {
				info.accessHash = ch.AccessHash
			}
			if ch.Title != "" {
				info.name = ch.Title
			}
			t.channels[id] = info
		}
	}
	t.mu.Unlock()
}

func (t *tgManager) handleMessage(e tg.Entities, msgClass tg.MessageClass) {
	t.cacheEntities(e)

	m, ok := msgClass.(*tg.Message)
	if !ok || m == nil || m.Message == "" {
		return
	}
	if m.Media != nil {
		if _, isWebPage := m.Media.(*tg.MessageMediaWebPage); !isWebPage {
			return
		}
	}

	var chatID string
	var chatName string
	switch p := m.PeerID.(type) {
	case *tg.PeerUser:
		t.mu.Lock()
		info := t.users[p.UserID]
		t.mu.Unlock()
		chatID = fmt.Sprintf("user:%d:%d", p.UserID, info.accessHash)
		chatName = info.name
		if chatName == "" {
			chatName = strconv.FormatInt(p.UserID, 10)
		}
	case *tg.PeerChat:
		t.mu.Lock()
		name := t.chats[p.ChatID]
		t.mu.Unlock()
		chatID = fmt.Sprintf("chat:%d:0", p.ChatID)
		chatName = name
		if chatName == "" {
			chatName = strconv.FormatInt(p.ChatID, 10)
		}
	case *tg.PeerChannel:
		t.mu.Lock()
		info := t.channels[p.ChannelID]
		t.mu.Unlock()
		chatID = fmt.Sprintf("channel:%d:%d", p.ChannelID, info.accessHash)
		chatName = info.name
		if chatName == "" {
			chatName = strconv.FormatInt(p.ChannelID, 10)
		}
	default:
		return
	}

	sender := t.resolveSender(m, chatName)
	t.emit(EventMessage{
		Type:      "message",
		Network:   "telegram",
		ChatID:    chatID,
		ChatName:  chatName,
		Sender:    sender,
		Text:      m.Message,
		Timestamp: int64(m.Date),
		FromMe:    m.Out,
	})
}

func (t *tgManager) resolveSender(m *tg.Message, fallback string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if m.FromID != nil {
		switch p := m.FromID.(type) {
		case *tg.PeerUser:
			if info, ok := t.users[p.UserID]; ok && info.name != "" {
				return info.name
			}
			return strconv.FormatInt(p.UserID, 10)
		case *tg.PeerChannel:
			if info, ok := t.channels[p.ChannelID]; ok && info.name != "" {
				return info.name
			}
			return strconv.FormatInt(p.ChannelID, 10)
		case *tg.PeerChat:
			if name, ok := t.chats[p.ChatID]; ok && name != "" {
				return name
			}
			return strconv.FormatInt(p.ChatID, 10)
		}
	}
	if m.Out && t.selfName != "" {
		return t.selfName
	}
	return fallback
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

func parseTGChatID(chatID string) (tg.InputPeerClass, error) {
	parts := strings.Split(chatID, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return nil, fmt.Errorf("invalid telegram chat_id %q", chatID)
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid telegram peer id in %q: %w", chatID, err)
	}
	var accessHash int64
	if len(parts) == 3 {
		accessHash, err = strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid telegram access hash in %q: %w", chatID, err)
		}
	}
	switch parts[0] {
	case "user":
		return &tg.InputPeerUser{UserID: id, AccessHash: accessHash}, nil
	case "chat":
		return &tg.InputPeerChat{ChatID: id}, nil
	case "channel":
		return &tg.InputPeerChannel{ChannelID: id, AccessHash: accessHash}, nil
	default:
		return nil, fmt.Errorf("unknown telegram peer type %q", parts[0])
	}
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
