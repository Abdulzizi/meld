package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

type Engine struct {
	ctx     context.Context
	cancel  context.CancelFunc
	onEvent EventFunc
	wa      *waManager
	tg      *tgManager

	mu      sync.Mutex
	stopped bool
}

func Start(configJSON string, onEvent EventFunc) (*Engine, error) {
	cfg, err := ParseConfig(configJSON)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data_dir: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		ctx:     ctx,
		cancel:  cancel,
		onEvent: onEvent,
	}

	wa, err := newWAManager(ctx, cfg.DataDir, e.emit)
	if err != nil {
		cancel()
		return nil, err
	}
	e.wa = wa
	e.tg = newTGManager(ctx, cfg.DataDir, cfg.TgAPIID, cfg.TgAPIHash, e.emit)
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
		e.wa.login()
	case "wa_logout":
		e.wa.logout()
	case "tg_login":
		e.tg.login(cmd.Phone)
	case "tg_code":
		e.tg.submitCode(cmd.Code)
	case "tg_password":
		e.tg.submitPassword(cmd.Password)
	case "tg_logout":
		e.tg.logout()
	case "send":
		if cmd.Network == "whatsapp" {
			e.wa.send(cmd.ChatID, cmd.Text)
		} else {
			e.tg.send(cmd.ChatID, cmd.Text)
		}
	case "status":
		e.wa.emitState()
		e.tg.emitState()
	}
	return nil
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
}
