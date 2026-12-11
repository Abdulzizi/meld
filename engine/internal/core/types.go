package core

import (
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

type Command struct {
	Cmd      string `json:"cmd"`
	Phone    string `json:"phone,omitempty"`
	Code     string `json:"code,omitempty"`
	Password string `json:"password,omitempty"`
	Network  string `json:"network,omitempty"`
	ChatID   string `json:"chat_id,omitempty"`
	Text     string `json:"text,omitempty"`
}

type EventFunc func(jsonPayload []byte)

type EventWAQR struct {
	Type string `json:"type"`
	Code string `json:"code"`
}

type EventWAState struct {
	Type  string `json:"type"`
	State string `json:"state"`
	JID   string `json:"jid"`
}

type EventTGState struct {
	Type  string `json:"type"`
	State string `json:"state"`
	User  string `json:"user"`
}

type EventMessage struct {
	Type      string `json:"type"`
	Network   string `json:"network"`
	ChatID    string `json:"chat_id"`
	ChatName  string `json:"chat_name"`
	Sender    string `json:"sender"`
	Text      string `json:"text"`
	Timestamp int64  `json:"timestamp"`
	FromMe    bool   `json:"from_me"`
}

type EventError struct {
	Type    string `json:"type"`
	Network string `json:"network"`
	Message string `json:"message"`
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
	case "wa_login", "wa_logout", "tg_logout", "status":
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
		if cmd.Network != "whatsapp" && cmd.Network != "telegram" {
			return Command{}, errors.New("send requires network whatsapp or telegram")
		}
		if strings.TrimSpace(cmd.ChatID) == "" {
			return Command{}, errors.New("send requires chat_id")
		}
		if cmd.Text == "" {
			return Command{}, errors.New("send requires text")
		}
		return cmd, nil
	default:
		return Command{}, fmt.Errorf("unknown command: %q", cmd.Cmd)
	}
}
