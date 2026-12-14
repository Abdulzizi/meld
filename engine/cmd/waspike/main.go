package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"
)

type account struct {
	number int
	jid    string
	client *whatsmeow.Client
}

func main() {
	dataDir := flag.String("data-dir", "", "directory holding whatsapp.db")
	pair := flag.Bool("pair", false, "pair new devices with QR codes")
	count := flag.Int("count", 2, "number of devices to pair")
	flag.Parse()

	if strings.TrimSpace(*dataDir) == "" {
		fatal(2, "-data-dir is required")
	}
	if *count < 1 {
		fatal(2, "-count must be at least 1")
	}
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		fatal(1, "create data dir: %v", err)
	}

	ctx := context.Background()
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", filepath.ToSlash(filepath.Join(*dataDir, "whatsapp.db")))
	container, err := sqlstore.New(ctx, "sqlite", dsn, waLog.Noop)
	if err != nil {
		fatal(1, "open whatsapp store: %v", err)
	}
	defer container.Close()

	if *pair {
		pairDevices(ctx, container, *count)
		return
	}
	runClients(ctx, container)
}

func pairDevices(ctx context.Context, container *sqlstore.Container, count int) {
	fmt.Fprintln(os.Stderr, "render every QR line as a QR code with the WhatsApp app; the payload is raw QR data, not a URL")
	for {
		devices, err := container.GetAllDevices(ctx)
		if err != nil {
			fatal(1, "list devices: %v", err)
		}
		if len(devices) >= count {
			fmt.Printf("DONE %d/%d devices paired; rerun without -pair\n", len(devices), count)
			return
		}

		client := whatsmeow.NewClient(container.NewDevice(), waLog.Noop)
		qrChan, err := client.GetQRChannel(ctx)
		if err != nil {
			fatal(1, "get QR channel: %v", err)
		}
		if err := client.Connect(); err != nil {
			fatal(1, "connect for pairing: %v", err)
		}
		for item := range qrChan {
			switch {
			case item.Event == whatsmeow.QRChannelEventCode:
				fmt.Printf("QR %s\n", item.Code)
			case item.Event == whatsmeow.QRChannelSuccess.Event:
			case item.Event == whatsmeow.QRChannelTimeout.Event:
				fatal(1, "pairing timed out; rerun with -pair")
			case item.Event == whatsmeow.QRChannelEventError:
				fatal(1, "pairing error: %v; rerun with -pair", item.Error)
			default:
				fatal(1, "pairing ended: %s; rerun with -pair", item.Event)
			}
		}
		if client.Store.ID == nil {
			fatal(1, "pairing ended without a device ID; rerun with -pair")
		}
		fmt.Printf("PAIRED %s %s\n", client.Store.ID.ToNonAD().String(), client.Store.PushName)
		client.Disconnect()
	}
}

func runClients(ctx context.Context, container *sqlstore.Container) {
	devices, err := container.GetAllDevices(ctx)
	if err != nil {
		fatal(1, "list devices: %v", err)
	}
	if len(devices) == 0 {
		fatal(1, "no paired devices; run with -pair")
	}

	accounts := make([]*account, 0, len(devices))
	for i, device := range devices {
		acc := &account{number: i + 1, jid: device.ID.ToNonAD().String(), client: whatsmeow.NewClient(device, waLog.Noop)}
		acc.client.AddEventHandler(func(evt any) { printEvent(acc, evt) })
		if err := acc.client.Connect(); err != nil {
			fmt.Fprintf(os.Stderr, "connect device %d: %v\n", acc.number, err)
		}
		accounts = append(accounts, acc)
		fmt.Printf("device %d jid=%s push_name=%s state=%s\n", acc.number, acc.jid, acc.client.Store.PushName, acc.state())
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Fprintln(os.Stderr, "interrupt")
		disconnectAll(accounts)
		os.Exit(0)
	}()

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "list":
			for _, acc := range accounts {
				fmt.Printf("device %d jid=%s push_name=%s state=%s\n", acc.number, acc.jid, acc.client.Store.PushName, acc.state())
			}
		case "logout":
			if len(fields) < 2 {
				fmt.Fprintln(os.Stderr, "usage: logout <jid>")
				continue
			}
			var target *account
			for _, acc := range accounts {
				if acc.jid == fields[1] {
					target = acc
				}
			}
			if target == nil {
				fmt.Fprintf(os.Stderr, "unknown jid %s\n", fields[1])
				continue
			}
			if err := target.client.Logout(ctx); err != nil {
				fmt.Printf("logout jid=%s error=%v\n", target.jid, err)
			} else {
				fmt.Printf("logout jid=%s ok\n", target.jid)
			}
		case "quit":
			disconnectAll(accounts)
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q; use list, logout <jid>, quit\n", fields[0])
		}
	}
	disconnectAll(accounts)
}

func (acc *account) state() string {
	if acc.client.Store.ID == nil {
		return "logged_out"
	}
	if acc.client.IsConnected() {
		return "connected"
	}
	return "disconnected"
}

func disconnectAll(accounts []*account) {
	for _, acc := range accounts {
		acc.client.Disconnect()
	}
}

func fatal(code int, format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(code)
}

func printEvent(acc *account, evt any) {
	prefix := fmt.Sprintf("[%d %s]", acc.number, acc.jid)
	switch ev := evt.(type) {
	case *events.Message:
		text := ev.Message.GetConversation()
		if text == "" {
			text = ev.Message.GetExtendedTextMessage().GetText()
		}
		fmt.Printf("%s message chat=%s sender=%s text=%q\n", prefix, ev.Info.Chat, ev.Info.Sender, text)
	case *events.UndecryptableMessage:
		fmt.Printf("%s undecryptable chat=%s sender=%s unavailable=%t type=%s\n", prefix, ev.Info.Chat, ev.Info.Sender, ev.IsUnavailable, ev.UnavailableType)
	case *events.Receipt:
		fmt.Printf("%s receipt chat=%s sender=%s type=%s ids=%v\n", prefix, ev.Chat, ev.Sender, ev.Type, ev.MessageIDs)
	case *events.Connected:
		fmt.Printf("%s connected\n", prefix)
	case *events.Disconnected:
		fmt.Printf("%s disconnected\n", prefix)
	case *events.PushName:
		fmt.Printf("%s push_name jid=%s old=%s new=%s\n", prefix, ev.JID, ev.OldPushName, ev.NewPushName)
	case *events.HistorySync:
		fmt.Printf("%s history_sync type=%v progress=%d\n", prefix, ev.Data.GetSyncType(), ev.Data.GetProgress())
	case *events.LoggedOut:
		fmt.Printf("%s logged_out on_connect=%t reason=%v\n", prefix, ev.OnConnect, ev.Reason)
	default:
		fmt.Printf("%s event %T\n", prefix, evt)
	}
}
