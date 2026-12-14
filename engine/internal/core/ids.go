package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

const (
	NetworkWhatsApp  = "whatsapp"
	NetworkTelegram  = "telegram"
	DefaultWAAccount = "wa1"
)

var waAccountPattern = regexp.MustCompile(`^[a-z0-9]{1,32}$`)

type TGPeerKind string

const (
	TGPeerUser    TGPeerKind = "user"
	TGPeerChat    TGPeerKind = "chat"
	TGPeerChannel TGPeerKind = "channel"
)

type ParsedChatID struct {
	Raw       string
	Network   string
	WAJID     types.JID
	WAAccount string
	TGKind    TGPeerKind
	TGPeerID  int64
}

func ParseChatID(chatID string) (ParsedChatID, error) {
	chatID = strings.TrimSpace(chatID)
	if strings.HasPrefix(chatID, "wa:") {
		parts := strings.SplitN(strings.TrimPrefix(chatID, "wa:"), ":", 2)
		if len(parts) != 2 || !waAccountPattern.MatchString(parts[0]) {
			return ParsedChatID{}, fmt.Errorf("invalid whatsapp chat_id %q", chatID)
		}
		jid, err := types.ParseJID(parts[1])
		if err != nil || jid.User == "" || jid.Server == "" {
			return ParsedChatID{}, fmt.Errorf("invalid whatsapp chat_id %q", chatID)
		}
		jid = jid.ToNonAD()
		return ParsedChatID{
			Raw:       FormatWAChatID(parts[0], jid),
			Network:   NetworkWhatsApp,
			WAJID:     jid,
			WAAccount: parts[0],
		}, nil
	}
	if strings.HasPrefix(chatID, "tg:") {
		parts := strings.Split(chatID, ":")
		if len(parts) != 3 {
			return ParsedChatID{}, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		kind := TGPeerKind(parts[1])
		switch kind {
		case TGPeerUser, TGPeerChat, TGPeerChannel:
		default:
			return ParsedChatID{}, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		peerID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || peerID == 0 {
			return ParsedChatID{}, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		return ParsedChatID{
			Raw:      FormatTGChatID(kind, peerID),
			Network:  NetworkTelegram,
			TGKind:   kind,
			TGPeerID: peerID,
		}, nil
	}
	return ParsedChatID{}, fmt.Errorf("unknown chat_id prefix %q", chatID)
}

func FormatWAChatID(slug string, jid types.JID) string {
	return "wa:" + slug + ":" + jid.ToNonAD().String()
}

func FormatTGChatID(kind TGPeerKind, peerID int64) string {
	return fmt.Sprintf("tg:%s:%d", kind, peerID)
}

func NormalizeLegacyChatID(network, chatID string) (string, int64, error) {
	if strings.HasPrefix(chatID, "wa:") || strings.HasPrefix(chatID, "tg:") {
		parsed, err := ParseChatID(chatID)
		if err == nil {
			return parsed.Raw, 0, nil
		}
		if !strings.HasPrefix(chatID, "wa:") {
			return "", 0, err
		}
		chatID = strings.TrimPrefix(chatID, "wa:")
		network = NetworkWhatsApp
	}
	switch network {
	case NetworkWhatsApp:
		parsed, err := ParseChatID("wa:" + DefaultWAAccount + ":" + chatID)
		if err != nil {
			return "", 0, err
		}
		return parsed.Raw, 0, nil
	case NetworkTelegram:
		parts := strings.Split(chatID, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return "", 0, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		peerID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || peerID == 0 {
			return "", 0, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		var accessHash int64
		if len(parts) == 3 {
			accessHash, err = strconv.ParseInt(parts[2], 10, 64)
			if err != nil {
				return "", 0, fmt.Errorf("invalid telegram chat_id %q", chatID)
			}
		}
		kind := TGPeerKind(parts[0])
		switch kind {
		case TGPeerUser, TGPeerChat, TGPeerChannel:
		default:
			return "", 0, fmt.Errorf("invalid telegram chat_id %q", chatID)
		}
		return FormatTGChatID(kind, peerID), accessHash, nil
	default:
		return "", 0, fmt.Errorf("unknown chat_id %q", chatID)
	}
}

func BuildPreviewText(kind, text string) string {
	if t := strings.TrimSpace(text); t != "" {
		return t
	}
	switch kind {
	case "image":
		return "[Photo]"
	case "video":
		return "[Video]"
	case "audio":
		return "[Audio]"
	case "voice":
		return "[Voice message]"
	case "file":
		return "[File]"
	case "sticker":
		return "[Sticker]"
	case "location":
		return "[Location]"
	case "deleted":
		return "[Deleted]"
	case "unsupported":
		return "[Unsupported]"
	default:
		return ""
	}
}
