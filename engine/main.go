package main

/*
#include <stdlib.h>

typedef void (*meld_event_cb)(const char* json);

static inline void meld_invoke_cb(meld_event_cb cb, const char* json) {
	if (cb != NULL) {
		cb(json);
	}
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"meld/engine/internal/core"
)

var (
	engineMu       sync.Mutex
	activeEngine   *core.Engine
	nextGen        atomic.Uint64
	activeGen      atomic.Uint64
	lastStartError string
)

func setLastStartError(msg string) {
	engineMu.Lock()
	lastStartError = msg
	engineMu.Unlock()
}

func lastStartErrorText() string {
	engineMu.Lock()
	defer engineMu.Unlock()
	return lastStartError
}

//export meld_engine_start
func meld_engine_start(configJSON *C.char, cb C.meld_event_cb) C.int {
	if configJSON == nil {
		setLastStartError("config_json is null")
		return 1
	}
	setLastStartError("")
	cfgStr := C.GoString(configJSON)

	engineMu.Lock()
	prev := activeEngine
	activeEngine = nil
	engineMu.Unlock()
	activeGen.Store(0)
	if prev != nil {
		prev.Stop()
	}

	gen := nextGen.Add(1)
	activeGen.Store(gen)

	eng, err := core.Start(cfgStr, func(payload []byte) {
		if activeGen.Load() != gen {
			return
		}
		cStr := C.CString(string(payload))
		C.meld_invoke_cb(cb, cStr)
		C.free(unsafe.Pointer(cStr))
	})
	if err != nil {
		activeGen.CompareAndSwap(gen, 0)
		setLastStartError(err.Error())
		return 1
	}

	engineMu.Lock()
	activeEngine = eng
	engineMu.Unlock()
	return 0
}

//export meld_engine_command
func meld_engine_command(commandJSON *C.char) (res *C.char) {
	defer func() {
		if r := recover(); r != nil {
			res = C.CString(fmt.Sprintf("panic: %v", r))
		}
	}()
	if commandJSON == nil {
		return C.CString("command_json is null")
	}
	cmdStr := C.GoString(commandJSON)

	engineMu.Lock()
	eng := activeEngine
	engineMu.Unlock()
	if eng == nil {
		return C.CString("engine is not started")
	}
	if err := eng.Command(cmdStr); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

func cQueryError(msg string) *C.char {
	b, err := json.Marshal(core.QueryResponse{OK: false, Error: msg})
	if err != nil {
		return C.CString(`{"ok":false,"error":"query error"}`)
	}
	return C.CString(string(b))
}

//export meld_engine_query
func meld_engine_query(queryJSON *C.char) (res *C.char) {
	defer func() {
		if r := recover(); r != nil {
			res = cQueryError(fmt.Sprintf("panic: %v", r))
		}
	}()
	if queryJSON == nil {
		return cQueryError("query_json is null")
	}
	qStr := C.GoString(queryJSON)

	engineMu.Lock()
	eng := activeEngine
	engineMu.Unlock()
	if eng == nil {
		return cQueryError("engine is not started")
	}
	return C.CString(eng.Query(qStr))
}

//export meld_engine_free
func meld_engine_free(p *C.char) {
	if p != nil {
		C.free(unsafe.Pointer(p))
	}
}

//export meld_engine_last_error
func meld_engine_last_error() *C.char {
	return C.CString(lastStartErrorText())
}

//export meld_engine_stop
func meld_engine_stop() {
	engineMu.Lock()
	eng := activeEngine
	activeEngine = nil
	engineMu.Unlock()
	activeGen.Store(0)
	if eng != nil {
		eng.Stop()
	}
}

func main() {}
