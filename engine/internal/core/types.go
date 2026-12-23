package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Config struct {
	DataDir   string `json:"data_dir"`
	TgAPIID   int    `json:"tg_api_id"`
	TgAPIHash string `json:"tg_api_hash"`
}

type Chat struct {
	ID            string `json:"id"`
	Network       string `json:"network"`
	Account       string `json:"account"`
	AccountLabel  string `json:"account_label"`
	Name          string `json:"name"`
	IsGroup       bool   `json:"is_group"`
	HasAvatar     bool   `json:"has_avatar"`
	IsPinned      bool   `json:"is_pinned"`
	IsArchived    bool   `json:"is_archived"`
	IsMuted       bool   `json:"is_muted"`
	UnreadCount   int    `json:"unread_count"`
	MentionCount  int    `json:"mention_count"`
	LastPreview   string `json:"last_preview,omitempty"`
	LastTS        int64  `json:"last_ts"`
	LastMessageID string `json:"last_message_id,omitempty"`
}

type MediaInfo struct {
	Mime         string `json:"mime,omitempty"`
	Filename     string `json:"filename,omitempty"`
	Size         int64  `json:"size,omitempty"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	DurationMS   int64  `json:"duration_ms,omitempty"`
	HasThumbnail bool   `json:"has_thumbnail"`
}

type ReplyTo struct {
	ID         string `json:"id"`
	SenderName string `json:"sender_name,omitempty"`
	Preview    string `json:"preview,omitempty"`
}

type Reaction struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

type Mention struct {
	ID     string `json:"id"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
}

type Member struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
}

type Message struct {
	ID         string     `json:"id"`
	ChatID     string     `json:"chat_id"`
	SenderID   string     `json:"sender_id"`
	SenderName string     `json:"sender_name,omitempty"`
	FromMe     bool       `json:"from_me"`
	TS         int64      `json:"ts"`
	Kind       string     `json:"kind"`
	Text       string     `json:"text,omitempty"`
	Media      *MediaInfo `json:"media,omitempty"`
	ReplyTo    *ReplyTo   `json:"reply_to,omitempty"`
	Reactions  []Reaction `json:"reactions,omitempty"`
	Edited     bool       `json:"edited"`
	Status     string     `json:"status,omitempty"`
	Error      string     `json:"error,omitempty"`
	ClientID   string     `json:"client_id,omitempty"`
}

type AccountInfo struct {
	Network string `json:"network"`
	Account string `json:"account"`
	State   string `json:"state"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Label   string `json:"label"`
}

type WAAccount struct {
	Slug      string `json:"slug"`
	JID       string `json:"jid"`
	Label     string `json:"label"`
	PushName  string `json:"push_name"`
	CreatedTS int64  `json:"created_ts"`
}

type SearchHit struct {
	ChatID       string  `json:"chat_id"`
	ChatName     string  `json:"chat_name"`
	Network      string  `json:"network"`
	Account      string  `json:"account,omitempty"`
	AccountLabel string  `json:"account_label,omitempty"`
	Message      Message `json:"message"`
}

type MediaResult struct {
	Path string `json:"path"`
	Mime string `json:"mime,omitempty"`
}

type TypingUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Query struct {
	Q         string   `json:"q"`
	ChatID    string   `json:"chat_id,omitempty"`
	ID        string   `json:"id,omitempty"`
	BeforeID  string   `json:"before_id,omitempty"`
	Limit     int      `json:"limit,omitempty"`
	Offset    int      `json:"offset,omitempty"`
	Text      string   `json:"text,omitempty"`
	Network   string   `json:"network,omitempty"`
	Filter    string   `json:"filter,omitempty"`
	IDs       []string `json:"ids,omitempty"`
	Thumbnail bool     `json:"thumbnail,omitempty"`
}

type QueryResponse struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type Command struct {
	Cmd        string `json:"cmd"`
	Account    string `json:"account,omitempty"`
	Label      string `json:"label,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Code       string `json:"code,omitempty"`
	Password   string `json:"password,omitempty"`
	Network    string `json:"network,omitempty"`
	ChatID     string `json:"chat_id,omitempty"`
	ID         string `json:"id,omitempty"`
	BeforeID   string `json:"before_id,omitempty"`
	Text       string `json:"text,omitempty"`
	ReplyTo    string `json:"reply_to,omitempty"`
	ClientID   string `json:"client_id,omitempty"`
	Path       string `json:"path,omitempty"`
	Filename   string `json:"filename,omitempty"`
	Mime       string `json:"mime,omitempty"`
	Caption    string `json:"caption,omitempty"`
	Voice      bool   `json:"voice,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Key        string `json:"key,omitempty"`
	Active     bool   `json:"active,omitempty"`
	Pinned     *bool  `json:"pinned,omitempty"`
	Archived   *bool  `json:"archived,omitempty"`
	Muted      *bool  `json:"muted,omitempty"`

	Mentions []Mention `json:"mentions,omitempty"`

	LegacyTGAccessHash int64 `json:"-"`
}

type EventFunc func(jsonPayload []byte)

type EventWAQR struct {
	Type    string `json:"type"`
	Account string `json:"account"`
	Code    string `json:"code"`
}

type EventTGQR struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type EventWAState struct {
	Type    string `json:"type"`
	Account string `json:"account"`
	State   string `json:"state"`
	JID     string `json:"jid"`
}

type EventTGState struct {
	Type  string `json:"type"`
	State string `json:"state"`
	User  string `json:"user"`
}

type EventChatsChanged struct {
	Type    string   `json:"type"`
	ChatIDs []string `json:"chat_ids"`
}

type EventMessagesChanged struct {
	Type   string   `json:"type"`
	ChatID string   `json:"chat_id"`
	IDs    []string `json:"ids"`
}

type EventMessage struct {
	Type       string     `json:"type"`
	ChatName   string     `json:"chat_name"`
	ID         string     `json:"id"`
	ChatID     string     `json:"chat_id"`
	SenderID   string     `json:"sender_id"`
	SenderName string     `json:"sender_name,omitempty"`
	FromMe     bool       `json:"from_me"`
	TS         int64      `json:"ts"`
	Kind       string     `json:"kind"`
	Text       string     `json:"text,omitempty"`
	Media      *MediaInfo `json:"media,omitempty"`
	ReplyTo    *ReplyTo   `json:"reply_to,omitempty"`
	Reactions  []Reaction `json:"reactions,omitempty"`
	Edited     bool       `json:"edited"`
	Status     string     `json:"status,omitempty"`
	Error      string     `json:"error,omitempty"`
	ClientID   string     `json:"client_id,omitempty"`
}

type EventTyping struct {
	Type   string       `json:"type"`
	ChatID string       `json:"chat_id"`
	Users  []TypingUser `json:"users"`
}

type EventError struct {
	Type    string `json:"type"`
	Network string `json:"network"`
	Account string `json:"account,omitempty"`
	Message string `json:"message"`
}

func newRandomClientID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "c0"
	}
	return "c-" + hex.EncodeToString(b[:])
}

func ParseConfig(raw string) (Config, error) {
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return Config{}, fmt.Errorf("invalid config json: %w", err)
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return Config{}, errors.New("data_dir is required")
	}
	return cfg, nil
}

func ParseCommand(raw string) (Command, error) {
	var cmd Command
	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		return Command{}, fmt.Errorf("invalid command json: %w", err)
	}
	switch cmd.Cmd {
	case "wa_login", "wa_logout", "tg_logout", "tg_qr_login", "status", "clear_media_cache":
		return cmd, nil
	case "tg_login":
		if strings.TrimSpace(cmd.Phone) == "" {
			return Command{}, errors.New("tg_login requires phone")
		}
		return cmd, nil
	case "tg_code":
		if strings.TrimSpace(cmd.Code) == "" {
			return Command{}, errors.New("tg_code requires code")
		}
		return cmd, nil
	case "tg_password":
		if cmd.Password == "" {
			return Command{}, errors.New("tg_password requires password")
		}
		return cmd, nil
	case "send":
		if strings.TrimSpace(cmd.ChatID) == "" {
			return Command{}, errors.New("send requires chat_id")
		}
		if cmd.Network != "" && cmd.Network != NetworkWhatsApp && cmd.Network != NetworkTelegram {
			return Command{}, errors.New("send requires network whatsapp or telegram")
		}
		norm, hash, err := NormalizeLegacyChatID(cmd.Network, cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = norm
		cmd.LegacyTGAccessHash = hash
		if cmd.Text == "" {
			return Command{}, errors.New("send requires text")
		}
		if strings.TrimSpace(cmd.ClientID) == "" {
			cmd.ClientID = newRandomClientID()
		}
		return cmd, nil
	case "send_media":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		if strings.TrimSpace(cmd.Path) == "" {
			return Command{}, errors.New("send_media requires path")
		}
		if strings.TrimSpace(cmd.Mime) == "" {
			return Command{}, errors.New("send_media requires mime")
		}
		if strings.TrimSpace(cmd.ClientID) == "" {
			cmd.ClientID = newRandomClientID()
		}
		return cmd, nil
	case "react":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		if strings.TrimSpace(cmd.ID) == "" {
			return Command{}, errors.New("react requires id")
		}
		return cmd, nil
	case "edit":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		if strings.TrimSpace(cmd.ID) == "" {
			return Command{}, errors.New("edit requires id")
		}
		if cmd.Text == "" {
			return Command{}, errors.New("edit requires text")
		}
		return cmd, nil
	case "delete":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		if strings.TrimSpace(cmd.ID) == "" {
			return Command{}, errors.New("delete requires id")
		}
		return cmd, nil
	case "mark_read":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		return cmd, nil
	case "typing":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		return cmd, nil
	case "set_chat":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		return cmd, nil
	case "set_wa_label":
		if strings.TrimSpace(cmd.Account) == "" {
			return Command{}, errors.New("set_wa_label requires account")
		}
		if !waAccountPattern.MatchString(cmd.Account) {
			return Command{}, fmt.Errorf("invalid whatsapp account slug: %q", cmd.Account)
		}
		return cmd, nil
	case "load_history":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		return cmd, nil
	case "retry", "cancel":
		parsed, err := ParseChatID(cmd.ChatID)
		if err != nil {
			return Command{}, err
		}
		cmd.ChatID = parsed.Raw
		if strings.TrimSpace(cmd.ClientID) == "" {
			return Command{}, fmt.Errorf("%s requires client_id", cmd.Cmd)
		}
		return cmd, nil
	default:
		return Command{}, fmt.Errorf("unknown command: %q", cmd.Cmd)
	}
}
