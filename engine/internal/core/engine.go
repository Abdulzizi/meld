package core

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/tgerr"
)

var ErrNotConnected = errors.New("network is not connected")

var sendRetryInitialBackoff = 2 * time.Second

const (
	sendRetryMaxBackoff = 30 * time.Second
	pendingSendMaxAge   = 7 * 24 * time.Hour
)

type NetworkSender interface {
	SendText(chatID, text, replyTo, netID string, mentions []Mention) (realID string, tsMS int64, sortOrder int64, err error)
	SendMedia(chatID, path, filename, mime, caption string, voice bool, durationMS int64, replyTo, netID string) (realID string, tsMS int64, sortOrder int64, cachedPath string, meta []byte, err error)
	React(chatID, msgID, key string) error
	Edit(chatID, msgID, text string) error
	Delete(chatID, msgID string) error
	MarkRead(chatID, msgID string) error
	Typing(chatID string, active bool) error
	LoadHistory(chatID, beforeID string) error
}

type sendPayload struct {
	Kind       string    `json:"kind"`
	NetID      string    `json:"net_id,omitempty"`
	Text       string    `json:"text,omitempty"`
	ReplyTo    string    `json:"reply_to,omitempty"`
	Path       string    `json:"path,omitempty"`
	Filename   string    `json:"filename,omitempty"`
	Mime       string    `json:"mime,omitempty"`
	Caption    string    `json:"caption,omitempty"`
	Voice      bool      `json:"voice,omitempty"`
	DurationMS int64     `json:"duration_ms,omitempty"`
	Mentions   []Mention `json:"mentions,omitempty"`
}

func (pl sendPayload) fileName() string {
	if pl.Filename != "" {
		return pl.Filename
	}
	return filepath.Base(pl.Path)
}

func validateUploadPath(dataDir, rawPath string) (string, error) {
	uploadDir := filepath.Join(filepath.Dir(dataDir), "upload_tmp")
	canonDir, err := filepath.EvalSymlinks(uploadDir)
	if err != nil {
		return "", fmt.Errorf("invalid upload directory: %w", err)
	}
	canonPath, err := filepath.EvalSymlinks(rawPath)
	if err != nil {
		return "", fmt.Errorf("invalid upload path: %w", err)
	}
	info, err := os.Stat(canonPath)
	if err != nil {
		return "", fmt.Errorf("invalid upload path: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("upload path must be a regular file")
	}
	rel, err := filepath.Rel(canonDir, canonPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("upload path outside upload_tmp")
	}
	return canonPath, nil
}

func removeUpload(dataDir, path string) {
	if path == "" {
		return
	}
	uploadDir := filepath.Join(filepath.Dir(dataDir), "upload_tmp")
	if canonDir, err := filepath.EvalSymlinks(uploadDir); err == nil {
		uploadDir = canonDir
	}
	if filepath.Dir(filepath.Clean(path)) == uploadDir {
		_ = os.Remove(path)
	}
}

func removeUploadPayload(dataDir, payload string) {
	var pl sendPayload
	if json.Unmarshal([]byte(payload), &pl) == nil {
		removeUpload(dataDir, pl.Path)
	}
}

type Engine struct {
	ctx     context.Context
	cancel  context.CancelFunc
	dataDir string
	store   *Store
	batcher *eventBatcher
	typing  *typingTracker
	flight  *downloadFlight
	onEvent EventFunc

	wa       *waManagerSet
	tg       *tgManager
	waSender NetworkSender
	tgSender NetworkSender

	wg        sync.WaitGroup
	mu        sync.Mutex
	sendMu    sync.Mutex
	sendLoops map[string]chan struct{}
	stopped   bool
	logCloser io.Closer
}

func Start(configJSON string, onEvent EventFunc) (*Engine, error) {
	cfg, err := ParseConfig(configJSON)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data_dir: %w", err)
	}
	_ = os.MkdirAll(filepath.Join(cfg.DataDir, "media"), 0o700)
	_ = os.MkdirAll(filepath.Join(cfg.DataDir, "avatars"), 0o700)

	logs, logErr := setupLogging(cfg.DataDir)
	if logErr == nil {
		slog.Info("engine starting", "data_dir", cfg.DataDir)
	}
	store, err := OpenStore(cfg.DataDir)
	if err != nil {
		if logs != nil {
			_ = logs.Close()
		}
		return nil, err
	}
	_, _ = store.RepairTelegramMentions()
	_, _ = store.RepairWhatsAppMentions()

	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		ctx:       ctx,
		cancel:    cancel,
		dataDir:   cfg.DataDir,
		store:     store,
		flight:    newDownloadFlight(),
		onEvent:   onEvent,
		logCloser: logs,
	}
	e.batcher = newEventBatcher(e.emit, 100*time.Millisecond)
	e.typing = newTypingTracker(e.emit, 6*time.Second)
	e.startMediaCacheSweep()

	wa, err := newWAManagerSet(ctx, cfg.DataDir, store, e.batcher, e.typing, e.emit)
	if err != nil {
		e.batcher.stop()
		e.typing.stop()
		_ = store.Close()
		_ = logs.Close()
		cancel()
		return nil, err
	}
	tg := newTGManager(ctx, cfg.DataDir, cfg.TgAPIID, cfg.TgAPIHash, store, e.batcher, e.typing, e.emit)
	e.wa = wa
	e.tg = tg
	e.tgSender = tg
	e.resumePendingSends()
	return e, nil
}

func newTestEngine(dataDir string, waSender, tgSender NetworkSender, onEvent EventFunc) (*Engine, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	store, err := OpenStore(dataDir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		ctx:      ctx,
		cancel:   cancel,
		dataDir:  dataDir,
		store:    store,
		flight:   newDownloadFlight(),
		onEvent:  onEvent,
		waSender: waSender,
		tgSender: tgSender,
	}
	e.batcher = newEventBatcher(e.emit, 20*time.Millisecond)
	e.typing = newTypingTracker(e.emit, 6*time.Second)
	return e, nil
}

func (e *Engine) emit(v any) {
	if e.onEvent == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	e.onEvent(data)
}

func (e *Engine) senderFor(parsed ParsedChatID) (NetworkSender, error) {
	switch parsed.Network {
	case NetworkWhatsApp:
		if e.waSender != nil {
			return e.waSender, nil
		}
		if e.wa == nil {
			return nil, errors.New("whatsapp sender unavailable")
		}
		return e.wa.sender(parsed.WAAccount)
	case NetworkTelegram:
		if e.tgSender == nil {
			return nil, errors.New("telegram sender unavailable")
		}
		return e.tgSender, nil
	default:
		return nil, fmt.Errorf("unknown network: %s", parsed.Network)
	}
}

func (e *Engine) selfIdentity(parsed ParsedChatID) (string, string) {
	switch parsed.Network {
	case NetworkWhatsApp:
		if e.wa == nil {
			return "", ""
		}
		w, err := e.wa.forAccount(parsed.WAAccount)
		if err != nil {
			return "", ""
		}
		a := w.accountInfo()
		return a.ID, a.Name
	case NetworkTelegram:
		if e.tg != nil {
			a := e.tg.accountInfo()
			return a.ID, a.Name
		}
	}
	return "", ""
}

func (e *Engine) Command(commandJSON string) error {
	cmd, err := ParseCommand(commandJSON)
	if err != nil {
		return err
	}

	e.mu.Lock()
	stopped := e.stopped
	e.mu.Unlock()
	if stopped {
		return errors.New("engine is stopped")
	}

	switch cmd.Cmd {
	case "wa_login":
		if e.wa != nil {
			e.wa.login(cmd.Account)
		}
	case "wa_logout":
		if e.wa != nil {
			e.wa.logout(cmd.Account)
		}
	case "tg_login":
		if e.tg != nil {
			e.tg.login(cmd.Phone)
		}
	case "tg_qr_login":
		if e.tg != nil {
			e.tg.loginQR()
		}
	case "tg_code":
		if e.tg != nil {
			e.tg.submitCode(cmd.Code)
		}
	case "tg_password":
		if e.tg != nil {
			e.tg.submitPassword(cmd.Password)
		}
	case "tg_logout":
		if e.tg != nil {
			e.tg.logout()
		}
	case "status":
		if e.wa != nil {
			e.wa.emitStates()
		}
		if e.tg != nil {
			e.tg.emitState()
		}
	case "send":
		return e.handleSendCommand(cmd)
	case "send_media":
		return e.handleSendMediaCommand(cmd)
	case "react":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.React(cmd.ChatID, cmd.ID, cmd.Key)
		})
	case "edit":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.Edit(cmd.ChatID, cmd.ID, cmd.Text)
		})
	case "delete":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.Delete(cmd.ChatID, cmd.ID)
		})
	case "mark_read":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.MarkRead(cmd.ChatID, cmd.ID)
		})
	case "typing":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.Typing(cmd.ChatID, cmd.Active)
		})
	case "set_chat":
		if err := e.store.SetChatFlags(cmd.ChatID, cmd.Pinned, cmd.Archived, cmd.Muted); err != nil {
			return err
		}
		e.batcher.markChat(cmd.ChatID)
	case "set_wa_label":
		if err := e.store.SetWAAccountLabel(cmd.Account, cmd.Label); err != nil {
			return err
		}
		chats, _ := e.store.ListChats()
		for _, c := range chats {
			if c.Account == cmd.Account {
				e.batcher.markChat(c.ID)
			}
		}
		if e.wa != nil {
			e.wa.emitStates()
		}
	case "load_history":
		return e.dispatchAsync(cmd.ChatID, func(s NetworkSender) error {
			return s.LoadHistory(cmd.ChatID, cmd.BeforeID)
		})
	case "retry":
		return e.handleRetryCommand(cmd)
	case "clear_media_cache":
		_, err := e.store.ClearMediaCache()
		return err
	case "cancel":
		stored, found, _ := e.store.GetPendingByClientID(cmd.ChatID, cmd.ClientID)
		id, err := e.store.CancelPending(cmd.ChatID, cmd.ClientID)
		if err != nil {
			return err
		}
		if found {
			removeUploadPayload(e.dataDir, stored.SendPayload)
		}
		e.batcher.markMessage(cmd.ChatID, id)
		e.batcher.markChat(cmd.ChatID)
		e.nudgeSendLoop(cmd.ChatID, cmd.ClientID)
	}
	return nil
}

func (e *Engine) dispatchAsync(chatID string, fn func(NetworkSender) error) error {
	parsed, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	sender, err := e.senderFor(parsed)
	if err != nil {
		return err
	}
	e.mu.Lock()
	if e.stopped {
		e.mu.Unlock()
		return errors.New("engine is stopped")
	}
	e.wg.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.wg.Done()
		if err := fn(sender); err != nil && e.ctx.Err() == nil {
			e.emit(EventError{Type: "error", Network: parsed.Network, Account: parsed.WAAccount, Message: err.Error()})
		}
	}()
	return nil
}

func (e *Engine) buildReplyTo(chatID, replyToID string) *ReplyTo {
	if replyToID == "" {
		return nil
	}
	rt := &ReplyTo{ID: replyToID}
	if qm, ok, _ := e.store.GetMessage(chatID, replyToID); ok {
		rt.SenderName = qm.SenderName
		rt.Preview = BuildPreviewText(qm.Kind, qm.Text)
	}
	return rt
}

func (e *Engine) handleSendCommand(cmd Command) error {
	parsed, err := ParseChatID(cmd.ChatID)
	if err != nil {
		return err
	}
	if parsed.Network == NetworkTelegram && cmd.LegacyTGAccessHash != 0 {
		_ = e.store.UpsertTGPeer(parsed.TGKind, parsed.TGPeerID, cmd.LegacyTGAccessHash, "", 0, 0, false)
	}
	sender, err := e.senderFor(parsed)
	if err != nil {
		return err
	}

	selfID, selfName := e.selfIdentity(parsed)
	pendingID := "pending:" + cmd.ClientID
	pl := sendPayload{
		Kind:     "text",
		Text:     cmd.Text,
		ReplyTo:  cmd.ReplyTo,
		Mentions: cmd.Mentions,
	}
	ensurePayloadNetID(parsed.Network, cmd.ClientID, &pl)
	plBytes, _ := json.Marshal(pl)

	msg := StoredMessage{
		Message: Message{
			ID:         pendingID,
			ChatID:     parsed.Raw,
			SenderID:   selfID,
			SenderName: selfName,
			FromMe:     true,
			TS:         time.Now().UnixMilli(),
			Kind:       "text",
			Text:       cmd.Text,
			ReplyTo:    e.buildReplyTo(parsed.Raw, cmd.ReplyTo),
			Status:     "pending",
			ClientID:   cmd.ClientID,
		},
		SendPayload: string(plBytes),
	}
	if err := e.store.InsertPendingMessage(msg); err != nil {
		return err
	}
	e.batcher.markMessage(parsed.Raw, pendingID)
	e.batcher.markChat(parsed.Raw)

	e.launchSend(sender, parsed, cmd.ClientID, pl, false)
	return nil
}

func (e *Engine) handleSendMediaCommand(cmd Command) error {
	parsed, err := ParseChatID(cmd.ChatID)
	if err != nil {
		return err
	}
	validPath, err := validateUploadPath(e.dataDir, cmd.Path)
	if err != nil {
		return err
	}
	cmd.Path = validPath
	sender, err := e.senderFor(parsed)
	if err != nil {
		return err
	}

	kind := mediaKindFromMime(cmd.Mime, cmd.Voice)
	var size int64
	if info, serr := os.Stat(cmd.Path); serr == nil {
		size = info.Size()
	}

	selfID, selfName := e.selfIdentity(parsed)
	pendingID := "pending:" + cmd.ClientID
	pl := sendPayload{
		Kind:       "media",
		Path:       cmd.Path,
		Filename:   cmd.Filename,
		Mime:       cmd.Mime,
		Caption:    cmd.Caption,
		Voice:      cmd.Voice,
		DurationMS: cmd.DurationMS,
		ReplyTo:    cmd.ReplyTo,
	}
	ensurePayloadNetID(parsed.Network, cmd.ClientID, &pl)
	plBytes, _ := json.Marshal(pl)

	msg := StoredMessage{
		Message: Message{
			ID:         pendingID,
			ChatID:     parsed.Raw,
			SenderID:   selfID,
			SenderName: selfName,
			FromMe:     true,
			TS:         time.Now().UnixMilli(),
			Kind:       kind,
			Text:       cmd.Caption,
			Media: &MediaInfo{
				Mime:       cmd.Mime,
				Filename:   pl.fileName(),
				Size:       size,
				DurationMS: cmd.DurationMS,
			},
			ReplyTo:  e.buildReplyTo(parsed.Raw, cmd.ReplyTo),
			Status:   "pending",
			ClientID: cmd.ClientID,
		},
		SendPayload: string(plBytes),
	}
	if err := e.store.InsertPendingMessage(msg); err != nil {
		return err
	}
	e.batcher.markMessage(parsed.Raw, pendingID)
	e.batcher.markChat(parsed.Raw)

	e.launchSend(sender, parsed, cmd.ClientID, pl, false)
	return nil
}

func (e *Engine) handleRetryCommand(cmd Command) error {
	parsed, err := ParseChatID(cmd.ChatID)
	if err != nil {
		return err
	}
	stored, ok, err := e.store.GetPendingByClientID(parsed.Raw, cmd.ClientID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("pending message not found for client_id %s", cmd.ClientID)
	}
	if stored.Status != "pending" && stored.Status != "failed" {
		return fmt.Errorf("message %s is already %s", cmd.ClientID, stored.Status)
	}
	if e.nudgeSendLoop(parsed.Raw, cmd.ClientID) {
		return nil
	}
	sender, err := e.senderFor(parsed)
	if err != nil {
		return err
	}

	var pl sendPayload
	if stored.SendPayload != "" {
		if err := json.Unmarshal([]byte(stored.SendPayload), &pl); err != nil {
			return err
		}
	} else {
		pl = sendPayload{Kind: "text", Text: stored.Text}
		if stored.ReplyTo != nil {
			pl.ReplyTo = stored.ReplyTo.ID
		}
	}

	id, err := e.store.ResetPendingForRetry(parsed.Raw, cmd.ClientID)
	if err != nil {
		return err
	}
	e.batcher.markMessage(parsed.Raw, id)
	e.launchSend(sender, parsed, cmd.ClientID, pl, true)
	return nil
}

func sendLoopKey(chatID, clientID string) string {
	return chatID + "\x00" + clientID
}

func (e *Engine) registerSendLoop(chatID, clientID string) (chan struct{}, bool) {
	e.sendMu.Lock()
	defer e.sendMu.Unlock()
	key := sendLoopKey(chatID, clientID)
	if _, exists := e.sendLoops[key]; exists {
		return nil, false
	}
	if e.sendLoops == nil {
		e.sendLoops = make(map[string]chan struct{})
	}
	nudge := make(chan struct{}, 1)
	e.sendLoops[key] = nudge
	return nudge, true
}

func (e *Engine) deregisterSendLoop(chatID, clientID string) {
	e.sendMu.Lock()
	delete(e.sendLoops, sendLoopKey(chatID, clientID))
	e.sendMu.Unlock()
}

func (e *Engine) nudgeSendLoop(chatID, clientID string) bool {
	e.sendMu.Lock()
	nudge, active := e.sendLoops[sendLoopKey(chatID, clientID)]
	e.sendMu.Unlock()
	if !active {
		return false
	}
	select {
	case nudge <- struct{}{}:
	default:
	}
	return true
}

func (e *Engine) launchSend(sender NetworkSender, parsed ParsedChatID, clientID string, pl sendPayload, allowStale bool) {
	e.mu.Lock()
	if e.stopped {
		e.mu.Unlock()
		return
	}
	e.wg.Add(1)
	e.mu.Unlock()
	nudge, started := e.registerSendLoop(parsed.Raw, clientID)
	if !started {
		e.wg.Done()
		return
	}
	go func() {
		defer e.wg.Done()
		defer e.deregisterSendLoop(parsed.Raw, clientID)
		backoff := sendRetryInitialBackoff
		for {
			if e.ctx.Err() != nil {
				return
			}
			stored, ok, err := e.store.GetPendingByClientID(parsed.Raw, clientID)
			if err != nil || !ok || stored.Status != "pending" {
				return
			}
			if !allowStale && stored.TS > 0 && stored.TS < time.Now().Add(-pendingSendMaxAge).UnixMilli() {
				if id, ferr := e.store.MarkPendingFailed(parsed.Raw, clientID, "expired while offline"); ferr == nil && id != "" {
					e.batcher.markMessage(parsed.Raw, id)
					e.batcher.markChat(parsed.Raw)
				}
				return
			}
			if stored.SendPayload != "" {
				var latest sendPayload
				if json.Unmarshal([]byte(stored.SendPayload), &latest) == nil {
					pl = latest
				}
			}
			ensurePayloadNetID(parsed.Network, clientID, &pl)

			var realID string
			var tsMS, sortOrder int64
			var cachedPath string
			var meta []byte
			var sendErr error

			if pl.Kind == "media" {
				realID, tsMS, sortOrder, cachedPath, meta, sendErr = sender.SendMedia(parsed.Raw, pl.Path, pl.fileName(), pl.Mime, pl.Caption, pl.Voice, pl.DurationMS, pl.ReplyTo, pl.NetID)
			} else {
				realID, tsMS, sortOrder, sendErr = sender.SendText(parsed.Raw, pl.Text, pl.ReplyTo, pl.NetID, pl.Mentions)
			}

			if cur, ok, _ := e.store.GetPendingByClientID(parsed.Raw, clientID); ok && cur.ChatID != parsed.Raw {
				if moved, perr := ParseChatID(cur.ChatID); perr == nil {
					parsed = moved
				}
			}

			if sendErr != nil {
				if e.ctx.Err() != nil {
					return
				}
				if tgerr.Is(sendErr, "RANDOM_ID_DUPLICATE") {
					if id, cerr := e.store.CancelPending(parsed.Raw, clientID); cerr == nil {
						removeUpload(e.dataDir, pl.Path)
						e.batcher.markMessage(parsed.Raw, id)
						e.batcher.markChat(parsed.Raw)
					}
					return
				}
				if !isRetryableSendError(sendErr) {
					e.failPending(parsed, clientID, sendErr)
					return
				}
				if id, ferr := e.store.MarkPendingRetry(parsed.Raw, clientID, sendErr.Error()); ferr == nil && id != "" {
					e.batcher.markMessage(parsed.Raw, id)
				}
				timer := time.NewTimer(backoff)
				select {
				case <-e.ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				case <-nudge:
					timer.Stop()
					backoff = sendRetryInitialBackoff
				}
				if backoff < sendRetryMaxBackoff {
					backoff *= 2
					if backoff > sendRetryMaxBackoff {
						backoff = sendRetryMaxBackoff
					}
				}
				continue
			}

			finalID, perr := e.store.PromotePendingMessage(parsed.Raw, clientID, realID, tsMS, sortOrder)
			if perr == nil {
				removeUpload(e.dataDir, pl.Path)
				if cachedPath != "" {
					_ = e.store.SaveMessageMediaCache(parsed.Raw, finalID, false, cachedPath, pl.Mime)
				}
				if len(meta) > 0 {
					_ = e.store.UpdateMessageMediaMeta(parsed.Raw, finalID, meta)
				}
				e.batcher.markMessage(parsed.Raw, finalID)
				e.batcher.markChat(parsed.Raw)
			}
			return
		}
	}()
}

func (e *Engine) failPending(parsed ParsedChatID, clientID string, sendErr error) {
	id, ferr := e.store.MarkPendingFailed(parsed.Raw, clientID, sendErr.Error())
	if ferr == nil && id != "" {
		e.batcher.markMessage(parsed.Raw, id)
		e.batcher.markChat(parsed.Raw)
	}
	if e.ctx.Err() == nil {
		e.emit(EventError{Type: "error", Network: parsed.Network, Account: parsed.WAAccount, Message: sendErr.Error()})
	}
}

func isRetryableSendError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotConnected) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if _, ok := tgerr.AsFloodWait(err); ok {
		return true
	}
	return false
}

func ensurePayloadNetID(network, clientID string, pl *sendPayload) {
	if pl.NetID != "" || clientID == "" {
		return
	}
	sum := sha256.Sum256([]byte(clientID))
	switch network {
	case NetworkWhatsApp:
		pl.NetID = "3EB0" + strings.ToUpper(hex.EncodeToString(sum[:8]))
	case NetworkTelegram:
		pl.NetID = strconv.FormatInt(int64(binary.BigEndian.Uint64(sum[:8])>>1), 10)
	}
}

func (e *Engine) resumePendingSends() {
	pending, err := e.store.ListPending()
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-pendingSendMaxAge).UnixMilli()
	for _, row := range pending {
		if row.TS > 0 && row.TS < cutoff {
			_, _ = e.store.MarkPendingFailed(row.ChatID, row.ClientID, "expired while offline")
			e.batcher.markMessage(row.ChatID, row.ID)
			e.batcher.markChat(row.ChatID)
			continue
		}
		parsed, perr := ParseChatID(row.ChatID)
		if perr != nil {
			continue
		}
		sender, serr := e.senderFor(parsed)
		if serr != nil {
			_, _ = e.store.MarkPendingFailed(row.ChatID, row.ClientID, serr.Error())
			continue
		}
		var pl sendPayload
		if row.SendPayload != "" {
			_ = json.Unmarshal([]byte(row.SendPayload), &pl)
		}
		if pl.Kind == "" {
			pl = sendPayload{Kind: "text", Text: row.Text}
			if row.ReplyTo != nil {
				pl.ReplyTo = row.ReplyTo.ID
			}
		}
		e.launchSend(sender, parsed, row.ClientID, pl, false)
	}
}

const defaultMediaCacheCapBytes int64 = 2 << 30

func MediaCacheCapBytes() int64 {
	raw := strings.TrimSpace(os.Getenv("MELD_MEDIA_CACHE_MB"))
	if raw == "" {
		return defaultMediaCacheCapBytes
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb <= 0 {
		return defaultMediaCacheCapBytes
	}
	return mb << 20
}

func (e *Engine) startMediaCacheSweep() {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		_, _ = e.store.PruneMediaCache(MediaCacheCapBytes())
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-e.ctx.Done():
				return
			case <-ticker.C:
				_, _ = e.store.PruneMediaCache(MediaCacheCapBytes())
			}
		}
	}()
}

func mediaKindFromMime(mimeType string, voice bool) string {
	if voice {
		return "voice"
	}
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return "image"
	case strings.HasPrefix(mimeType, "video/"):
		return "video"
	case strings.HasPrefix(mimeType, "audio/"):
		return "audio"
	default:
		return "file"
	}
}

func (e *Engine) Stop() {
	e.mu.Lock()
	if e.stopped {
		e.mu.Unlock()
		return
	}
	e.stopped = true
	e.mu.Unlock()

	e.cancel()
	if e.wa != nil {
		e.wa.stop()
	}
	if e.tg != nil {
		e.tg.stop()
	}
	e.wg.Wait()
	if e.batcher != nil {
		e.batcher.stop()
	}
	if e.typing != nil {
		e.typing.stop()
	}
	if e.store != nil {
		_ = e.store.Close()
	}
	if e.logCloser != nil {
		_ = e.logCloser.Close()
		e.logCloser = nil
	}
}
