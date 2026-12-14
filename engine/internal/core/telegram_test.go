package core

import (
	"context"
	"testing"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
)

func TestParseCommandTGQrLogin(t *testing.T) {
	cmd, err := ParseCommand(`{"cmd":"tg_qr_login"}`)
	if err != nil {
		t.Fatalf("tg_qr_login should parse: %v", err)
	}
	if cmd.Cmd != "tg_qr_login" {
		t.Fatalf("unexpected cmd: %q", cmd.Cmd)
	}

	if _, err := ParseCommand(`{"cmd":"tg_login"}`); err == nil {
		t.Fatal("tg_login without phone should fail")
	}
}

func TestHasLoginToken(t *testing.T) {
	login := &tg.UpdateLoginToken{}
	msg := &tg.UpdateNewMessage{}
	tests := []struct {
		name string
		u    tg.UpdatesClass
		want bool
	}{
		{"updates with login token", &tg.Updates{Updates: []tg.UpdateClass{login}}, true},
		{"updates with message", &tg.Updates{Updates: []tg.UpdateClass{msg}}, false},
		{"updates combined with login token", &tg.UpdatesCombined{Updates: []tg.UpdateClass{login}}, true},
		{"updates combined with message", &tg.UpdatesCombined{Updates: []tg.UpdateClass{msg}}, false},
		{"short with login token", &tg.UpdateShort{Update: login}, true},
		{"short with message", &tg.UpdateShort{Update: msg}, false},
		{"short message", &tg.UpdateShortMessage{}, false},
		{"updates too long", &tg.UpdatesTooLong{}, false},
	}
	for _, tt := range tests {
		if got := hasLoginToken(tt.u); got != tt.want {
			t.Errorf("%s: hasLoginToken = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestTGLoginTokenRouter(t *testing.T) {
	dispatcher := tg.NewUpdateDispatcher()
	var msgCalled, gapsCalled int

	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewMessage) error {
		msgCalled++
		return nil
	})

	gaps := telegram.UpdateHandlerFunc(func(ctx context.Context, u tg.UpdatesClass) error {
		gapsCalled++
		return nil
	})

	router := &tgLoginTokenRouter{gaps: gaps, dispatcher: &dispatcher}
	loggedIn := qrlogin.OnLoginToken(router)
	ctx := context.Background()

	loginContainer := &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateLoginToken{}}}
	if err := router.Handle(ctx, loginContainer); err != nil {
		t.Fatalf("handle login token: %v", err)
	}
	select {
	case <-loggedIn:
	default:
		t.Fatal("login token did not reach the router latch")
	}
	if msgCalled != 0 || gapsCalled != 0 {
		t.Fatalf("login token: msg=%d gaps=%d", msgCalled, gapsCalled)
	}

	normalContainer := &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateNewMessage{}}}
	if err := router.Handle(ctx, normalContainer); err != nil {
		t.Fatalf("handle normal update: %v", err)
	}
	if msgCalled != 0 || gapsCalled != 1 {
		t.Fatalf("normal update: msg=%d gaps=%d", msgCalled, gapsCalled)
	}
	select {
	case <-loggedIn:
		t.Fatal("normal update signaled the login latch")
	default:
	}
}
