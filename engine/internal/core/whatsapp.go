package core

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
)

type waManager struct {
	ctx    context.Context
	cancel context.CancelFunc
	emit   func(any)

	container *sqlstore.Container

	mu          sync.Mutex
	client      *whatsmeow.Client
	state       string
	jid         string
	loginCancel context.CancelFunc
	stopped     bool
	groupNames  map[string]string
	wg          sync.WaitGroup
}

func newWAManager(parentCtx context.Context, dataDir string, emit func(any)) (*waManager, error) {
	ctx, cancel := context.WithCancel(parentCtx)
	dbPath := filepath.Join(dataDir, "whatsapp.db")
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
	container, err := sqlstore.New(ctx, "sqlite", dsn, waLog.Noop)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open whatsapp store: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		cancel()
		return nil, fmt.Errorf("get whatsapp device: %w", err)
	}

	w := &waManager{
		ctx:        ctx,
		cancel:     cancel,
		emit:       emit,
		container:  container,
		state:      "logged_out",
		groupNames: make(map[string]string),
	}
	client := whatsmeow.NewClient(device, waLog.Noop)
	client.AddEventHandler(w.handleEvent)
	w.client = client

	if device.ID != nil {
		w.state = "connecting"
		w.jid = device.ID.ToNonAD().String()
		w.emitState()
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			if err := client.Connect(); err != nil && ctx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: err.Error()})
			}
		}()
	}

	return w, nil
}

func (w *waManager) setState(state, jid string) {
	w.mu.Lock()
	w.state = state
	w.jid = jid
	w.mu.Unlock()
	w.emit(EventWAState{Type: "wa_state", State: state, JID: jid})
}

func (w *waManager) emitState() {
	w.mu.Lock()
	state := w.state
	jid := w.jid
	w.mu.Unlock()
	w.emit(EventWAState{Type: "wa_state", State: state, JID: jid})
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
			w.state = "connected"
			w.jid = jid
			w.mu.Unlock()
			w.emit(EventWAState{Type: "wa_state", State: "connected", JID: jid})
			return
		}
		w.state = "connecting"
		w.jid = jid
		w.mu.Unlock()
		w.emit(EventWAState{Type: "wa_state", State: "connecting", JID: jid})
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			if err := cli.Connect(); err != nil && w.ctx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: err.Error()})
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
	w.state = "pairing"
	w.jid = ""
	cli = w.client
	w.mu.Unlock()

	w.emit(EventWAState{Type: "wa_state", State: "pairing", JID: ""})

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()

		qrChan, err := cli.GetQRChannel(loginCtx)
		if err != nil {
			if loginCtx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: err.Error()})
			}
			return
		}
		if err := cli.Connect(); err != nil {
			if loginCtx.Err() == nil {
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: err.Error()})
			}
			return
		}
		for item := range qrChan {
			if loginCtx.Err() != nil {
				return
			}
			switch {
			case item.Event == "code":
				w.emit(EventWAQR{Type: "wa_qr", Code: item.Code})
			case item == whatsmeow.QRChannelSuccess:
				if cli.Store != nil && cli.Store.ID != nil {
					w.setState("connected", cli.Store.ID.ToNonAD().String())
				}
				return
			case item == whatsmeow.QRChannelTimeout:
				cli.Disconnect()
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: "QR pairing timed out"})
				return
			case item.Event == "error":
				cli.Disconnect()
				w.setState("logged_out", "")
				if item.Error != nil {
					w.emit(EventError{Type: "error", Network: "whatsapp", Message: item.Error.Error()})
				}
				return
			default:
				cli.Disconnect()
				w.setState("logged_out", "")
				w.emit(EventError{Type: "error", Network: "whatsapp", Message: fmt.Sprintf("pairing ended: %s", item.Event)})
				return
			}
		}
	}()
}

func (w *waManager) resetClientLocked() {
	dev, err := w.container.GetFirstDevice(w.ctx)
	if err != nil {
		return
	}
	cli := whatsmeow.NewClient(dev, waLog.Noop)
	cli.AddEventHandler(w.handleEvent)
	w.client = cli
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
			w.state = "logged_out"
			w.jid = ""
		}
		w.mu.Unlock()

		if w.ctx.Err() == nil {
			w.emit(EventWAState{Type: "wa_state", State: "logged_out", JID: ""})
		}
	}()
}

func (w *waManager) send(chatID, text string) {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		jid, err := types.ParseJID(chatID)
		if err != nil {
			w.emit(EventError{Type: "error", Network: "whatsapp", Message: fmt.Sprintf("invalid chat_id %q: %v", chatID, err)})
			return
		}
		w.mu.Lock()
		cli := w.client
		w.mu.Unlock()
		if cli == nil || cli.Store == nil || cli.Store.ID == nil || !cli.IsConnected() {
			w.emit(EventError{Type: "error", Network: "whatsapp", Message: "whatsapp is not connected"})
			return
		}
		_, err = cli.SendMessage(w.ctx, jid, &waE2E.Message{
			Conversation: proto.String(text),
		})
		if err != nil && w.ctx.Err() == nil {
			w.emit(EventError{Type: "error", Network: "whatsapp", Message: err.Error()})
		}
	}()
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
			w.state = "logged_out"
			w.jid = ""
		}
		w.mu.Unlock()
		w.emit(EventWAState{Type: "wa_state", State: "logged_out", JID: ""})
	case *events.Message:
		w.handleMessage(evt)
	}
}

func (w *waManager) handleMessage(evt *events.Message) {
	if evt == nil || evt.Message == nil {
		return
	}
	if evt.Info.Chat == types.StatusBroadcastJID || evt.Info.IsIncomingBroadcast() {
		return
	}
	var text string
	if evt.Message.Conversation != nil {
		text = evt.Message.GetConversation()
	} else if evt.Message.ExtendedTextMessage != nil {
		text = evt.Message.GetExtendedTextMessage().GetText()
	}
	if text == "" {
		return
	}

	chatJID := evt.Info.Chat.ToNonAD()
	chatID := chatJID.String()
	sender := w.resolveSender(evt)
	chatName := w.resolveChatName(evt, chatJID, sender)

	w.emit(EventMessage{
		Type:      "message",
		Network:   "whatsapp",
		ChatID:    chatID,
		ChatName:  chatName,
		Sender:    sender,
		Text:      text,
		Timestamp: evt.Info.Timestamp.Unix(),
		FromMe:    evt.Info.IsFromMe,
	})
}

func (w *waManager) resolveSender(evt *events.Message) string {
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
	senderJID := evt.Info.Sender.ToNonAD()
	if name := w.lookupContactName(senderJID); name != "" {
		return name
	}
	return senderJID.String()
}

func (w *waManager) resolveChatName(evt *events.Message, chatJID types.JID, sender string) string {
	chatID := chatJID.String()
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
		return chatID
	}
	if !evt.Info.IsFromMe && sender != "" {
		return sender
	}
	if name := w.lookupContactName(chatJID); name != "" {
		return name
	}
	return chatID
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
	if w.container != nil {
		_ = w.container.Close()
	}
}
