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
	"sync"
	"sync/atomic"
	"unsafe"

	"meld/engine/internal/core"
)

var (
	engineMu     sync.Mutex
	activeEngine *core.Engine
	nextGen      atomic.Uint64
	activeGen    atomic.Uint64
)

//export meld_engine_start
func meld_engine_start(configJSON *C.char, cb C.meld_event_cb) C.int {
	if configJSON == nil {
		return 1
	}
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
		return 1
	}

	engineMu.Lock()
	activeEngine = eng
	engineMu.Unlock()
	return 0
}

//export meld_engine_command
func meld_engine_command(commandJSON *C.char) C.int {
	if commandJSON == nil {
		return 1
	}
	cmdStr := C.GoString(commandJSON)

	engineMu.Lock()
	eng := activeEngine
	engineMu.Unlock()
	if eng == nil {
		return 1
	}
	if err := eng.Command(cmdStr); err != nil {
		return 1
	}
	return 0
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
