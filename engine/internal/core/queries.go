package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type inflightCall struct {
	done chan struct{}
	path string
	mime string
	err  error
}

type downloadFlight struct {
	mu    sync.Mutex
	calls map[string]*inflightCall
}

func newDownloadFlight() *downloadFlight {
	return &downloadFlight{
		calls: make(map[string]*inflightCall),
	}
}

func (f *downloadFlight) do(key string, fn func() (string, string, error)) (string, string, error) {
	f.mu.Lock()
	if c, ok := f.calls[key]; ok {
		f.mu.Unlock()
		<-c.done
		return c.path, c.mime, c.err
	}
	c := &inflightCall{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()

	c.path, c.mime, c.err = fn()
	close(c.done)

	f.mu.Lock()
	delete(f.calls, key)
	f.mu.Unlock()
	return c.path, c.mime, c.err
}

func extFromMime(mimeType string) string {
	base := strings.TrimSpace(strings.Split(mimeType, ";")[0])
	switch base {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "application/pdf":
		return ".pdf"
	}
	if exts, err := mime.ExtensionsByType(base); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

func hashKey(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func writeAtomicFile(destPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func writeMediaCache(dataDir, chatID, msgID string, isThumb bool, mimeType string, data []byte) (string, error) {
	suffix := ""
	if isThumb {
		suffix = "_thumb"
	}
	name := hashKey(chatID, msgID) + suffix + extFromMime(mimeType)
	dest := filepath.Join(dataDir, "media", name)
	if err := writeAtomicFile(dest, data); err != nil {
		return "", err
	}
	return dest, nil
}

func writeAvatarCache(dataDir, chatID, mimeType string, data []byte) (string, error) {
	name := hashKey("avatar", chatID) + extFromMime(mimeType)
	dest := filepath.Join(dataDir, "avatars", name)
	if err := writeAtomicFile(dest, data); err != nil {
		return "", err
	}
	return dest, nil
}

func encodeQueryOK(data any) string {
	b, err := json.Marshal(QueryResponse{OK: true, Data: data})
	if err != nil {
		return encodeQueryError(err.Error())
	}
	return string(b)
}

func encodeQueryError(msg string) string {
	b, err := json.Marshal(QueryResponse{OK: false, Error: msg})
	if err != nil {
		return `{"ok":false,"error":"marshal error"}`
	}
	return string(b)
}

func (e *Engine) Query(queryJSON string) (res string) {
	defer func() {
		if r := recover(); r != nil {
			res = encodeQueryError(fmt.Sprintf("internal panic: %v", r))
		}
	}()

	if e == nil || e.store == nil {
		return encodeQueryError("engine is not started")
	}
	e.mu.Lock()
	stopped := e.stopped
	e.mu.Unlock()
	if stopped {
		return encodeQueryError("engine is stopped")
	}

	var q Query
	if err := json.Unmarshal([]byte(queryJSON), &q); err != nil {
		return encodeQueryError(fmt.Sprintf("invalid query json: %v", err))
	}

	switch q.Q {
	case "accounts":
		if e.wa != nil || e.tg != nil {
			infos := make([]AccountInfo, 0, 2)
			if e.wa != nil {
				infos = append(infos, e.wa.accountInfos()...)
			}
			if e.tg != nil {
				infos = append(infos, e.tg.accountInfo())
			}
			return encodeQueryOK(infos)
		}
		accts, err := e.store.ListAccounts()
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(accts)

	case "chats":
		chats, err := e.store.ListChats()
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(chats)

	case "chat":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		chat, ok, err := e.store.GetChat(parsed.Raw)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if !ok {
			return encodeQueryError("chat not found")
		}
		return encodeQueryOK(chat)

	case "members":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		var members []Member
		switch parsed.Network {
		case NetworkTelegram:
			if e.tg == nil {
				return encodeQueryError("telegram not initialized")
			}
			members, err = e.tg.chatMembers(parsed.Raw, q.Limit)
		case NetworkWhatsApp:
			w, werr := e.waAccount(parsed)
			if werr != nil {
				return encodeQueryError(werr.Error())
			}
			members, err = w.chatMembers(parsed.Raw, q.Limit)
		default:
			return encodeQueryError("unsupported network")
		}
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(members)

	case "messages":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		msgs, err := e.store.GetMessages(parsed.Raw, q.BeforeID, q.Limit)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(msgs)

	case "chat_media":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		msgs, err := e.store.GetChatMedia(parsed.Raw, q.Filter, q.Limit)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(msgs)

	case "messages_by_ids":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		msgs, err := e.store.GetMessagesByIDs(parsed.Raw, q.IDs)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(msgs)

	case "message":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if strings.TrimSpace(q.ID) == "" {
			return encodeQueryError("message query requires id")
		}
		msg, ok, err := e.store.GetMessage(parsed.Raw, q.ID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if !ok {
			return encodeQueryError("message not found")
		}
		return encodeQueryOK(msg)

	case "diagnostics":
		info, err := e.store.Diagnostics()
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(info)

	case "cache_info":
		info, err := e.store.CacheInfo()
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(info)

	case "around":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if strings.TrimSpace(q.ID) == "" {
			return encodeQueryError("around query requires id")
		}
		msgs, err := e.store.GetMessagesAround(parsed.Raw, q.ID, q.Limit)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(msgs)

	case "search":
		hits, err := e.store.SearchMessagesPage(q.Text, q.Network, q.ChatID, q.Limit, q.Offset)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(hits)

	case "media":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if strings.TrimSpace(q.ID) == "" {
			return encodeQueryError("media query requires id")
		}
		path, mimeType, err := e.queryMedia(parsed, q.ID, q.Thumbnail)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		return encodeQueryOK(MediaResult{Path: path, Mime: mimeType})

	case "avatar":
		parsed, err := ParseChatID(q.ChatID)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		path, mimeType, err := e.queryAvatar(parsed)
		if err != nil {
			return encodeQueryError(err.Error())
		}
		if path == "" {
			return encodeQueryOK(MediaResult{Path: ""})
		}
		return encodeQueryOK(MediaResult{Path: path, Mime: mimeType})

	default:
		return encodeQueryError(fmt.Sprintf("unknown query: %q", q.Q))
	}
}

func (e *Engine) waAccount(parsed ParsedChatID) (*waManager, error) {
	if e.wa == nil {
		return nil, errors.New("whatsapp not initialized")
	}
	return e.wa.forAccount(parsed.WAAccount)
}

const maxInlineMediaBytes int64 = 64 << 20

func (e *Engine) queryMedia(parsed ParsedChatID, msgID string, thumbnail bool) (string, string, error) {
	key := fmt.Sprintf("media:%s:%s:%v", parsed.Raw, msgID, thumbnail)
	return e.flight.do(key, func() (string, string, error) {
		stored, ok, err := e.store.GetMessageMediaMeta(parsed.Raw, msgID)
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
		if !thumbnail && stored.Media != nil && stored.Media.Size > maxInlineMediaBytes {
			return "", "", fmt.Errorf("media_too_large: %d", stored.Media.Size)
		}
		switch parsed.Network {
		case NetworkWhatsApp:
			w, werr := e.waAccount(parsed)
			if werr != nil {
				return "", "", werr
			}
			return w.downloadMedia(parsed.Raw, msgID, stored, thumbnail)
		case NetworkTelegram:
			if e.tg == nil {
				return "", "", errors.New("telegram not initialized")
			}
			return e.tg.downloadMedia(parsed.Raw, msgID, stored, thumbnail)
		default:
			return "", "", fmt.Errorf("unsupported network %s", parsed.Network)
		}
	})
}

func (e *Engine) queryAvatar(parsed ParsedChatID) (string, string, error) {
	key := "avatar:" + parsed.Raw
	return e.flight.do(key, func() (string, string, error) {
		path, mimeType, _, _, err := e.store.GetChatAvatar(parsed.Raw)
		if err != nil {
			return "", "", err
		}
		if path != "" {
			if _, serr := os.Stat(path); serr == nil {
				return path, mimeType, nil
			}
		}
		switch parsed.Network {
		case NetworkWhatsApp:
			w, werr := e.waAccount(parsed)
			if werr != nil {
				return "", "", werr
			}
			return w.downloadAvatar(parsed.Raw)
		case NetworkTelegram:
			if e.tg == nil {
				return "", "", errors.New("telegram not initialized")
			}
			return e.tg.downloadAvatar(parsed.Raw)
		default:
			return "", "", fmt.Errorf("unsupported network %s", parsed.Network)
		}
	})
}
