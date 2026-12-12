//go:build windows

package main

/*
#cgo CXXFLAGS: -std=c++17 -O2 -I${SRCDIR}/native/include
#cgo LDFLAGS: -static -lole32 -lshell32 -lshlwapi -luser32 -lversion -ladvapi32 -ldwmapi -lcomctl32 -luuid
#include <stdlib.h>
int nox_run(const char* url, const char* title, int w, int h);
void nox_close(void);
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// La fenêtre native doit tourner sur le fil principal.
func init() { runtime.LockOSThread() }

var nativeUp bool

// nativeWindow ouvre la fenêtre WebView2 sans bordure et bloque jusqu'à sa
// fermeture. Renvoie false si WebView2 est indisponible.
func nativeWindow(url string, w, h int) bool {
	cu, ct := C.CString(url), C.CString(appName)
	defer C.free(unsafe.Pointer(cu))
	defer C.free(unsafe.Pointer(ct))
	nativeUp = true
	ok := C.nox_run(cu, ct, C.int(w), C.int(h)) == 0
	nativeUp = false
	return ok
}

func nativeClose() { C.nox_close() }
