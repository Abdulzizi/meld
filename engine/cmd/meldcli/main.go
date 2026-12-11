package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"meld/engine/internal/core"
)

func main() {
	dataDir := flag.String("data-dir", "", "path to engine data directory")
	flag.Parse()

	if strings.TrimSpace(*dataDir) == "" {
		fmt.Fprintln(os.Stderr, "-data-dir is required")
		os.Exit(1)
	}

	var apiID int
	if rawID := strings.TrimSpace(os.Getenv("MELD_TG_API_ID")); rawID != "" {
		parsed, err := strconv.Atoi(rawID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid MELD_TG_API_ID: %v\n", err)
			os.Exit(1)
		}
		apiID = parsed
	}
	apiHash := strings.TrimSpace(os.Getenv("MELD_TG_API_HASH"))

	cfgBytes, err := json.Marshal(core.Config{
		DataDir:   *dataDir,
		TgAPIID:   apiID,
		TgAPIHash: apiHash,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal config: %v\n", err)
		os.Exit(1)
	}

	var outMu sync.Mutex
	writeLine := func(b []byte) {
		outMu.Lock()
		_, _ = os.Stdout.Write(b)
		_, _ = os.Stdout.Write([]byte("\n"))
		outMu.Unlock()
	}

	eng, err := core.Start(string(cfgBytes), writeLine)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start engine: %v\n", err)
		os.Exit(1)
	}
	defer eng.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		eng.Stop()
		os.Exit(0)
	}()

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "?") {
			qStr := strings.TrimSpace(strings.TrimPrefix(line, "?"))
			res := eng.Query(qStr)
			writeLine([]byte(res))
			continue
		}
		if err := eng.Command(line); err != nil {
			errBytes, mErr := json.Marshal(core.EventError{
				Type:    "error",
				Network: "engine",
				Message: err.Error(),
			})
			if mErr == nil {
				writeLine(errBytes)
			}
		}
	}
}
