package bree

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/lib/linux_amd64
#cgo linux,arm64 LDFLAGS: -L${SRCDIR}/lib/linux_arm64
#cgo LDFLAGS: -lbree
#cgo linux LDFLAGS: -lstdc++ -lm -ldl -lpthread -lrt -lutil
#include <stdlib.h>
#include <string.h>
#include "bree.h"

static const char *bree_header_version(void) { return BREE_VERSION; }
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

type enginePtr = *C.BreeEngine

// take copies a string the library returned and frees it.
func take(ptr *C.char) []byte {
	if ptr == nil {
		return nil
	}
	defer C.bree_free(ptr)
	return C.GoBytes(unsafe.Pointer(ptr), C.int(C.strlen(ptr)))
}

func libraryVersion() string {
	return C.GoString(C.bree_version())
}

func headerVersion() string {
	return C.GoString(C.bree_header_version())
}

func cOpen(options []byte) (*C.BreeEngine, []byte) {
	opts := C.CString(string(options))
	defer C.free(unsafe.Pointer(opts))
	var failure *C.char
	ptr := C.bree_open(opts, &failure)
	if ptr == nil {
		return nil, take(failure)
	}
	return ptr, nil
}

func cEvaluate(engine *C.BreeEngine, rule, fingerprint string, input []byte) []byte {
	name := C.CString(rule)
	defer C.free(unsafe.Pointer(name))
	var print *C.char
	if fingerprint != "" {
		print = C.CString(fingerprint)
		defer C.free(unsafe.Pointer(print))
	}
	var data *C.uint8_t
	if len(input) > 0 {
		data = (*C.uint8_t)(unsafe.Pointer(&input[0]))
	}
	return take(C.bree_evaluate(engine, name, print, data, C.size_t(len(input))))
}

func cRules(engine *C.BreeEngine) []byte      { return take(C.bree_rules(engine)) }
func cTakeEvents(engine *C.BreeEngine) []byte { return take(C.bree_take_events(engine)) }
func cClose(engine *C.BreeEngine)             { C.bree_close(engine) }

func cCheck(request any) []byte {
	return callJSON(request, func(s *C.char) *C.char { return C.bree_check(s) })
}

func cGenerateGo(request any) []byte {
	return callJSON(request, func(s *C.char) *C.char { return C.bree_generate_go(s) })
}

func callJSON(request any, call func(*C.char) *C.char) []byte {
	body, err := json.Marshal(request)
	if err != nil {
		panic(err) // only maps of strings are passed
	}
	s := C.CString(string(body))
	defer C.free(unsafe.Pointer(s))
	return take(call(s))
}
