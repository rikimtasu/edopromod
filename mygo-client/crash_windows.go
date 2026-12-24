//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"
)

var (
	modKernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procSetUnhandledExceptFilt  = modKernel32.NewProc("SetUnhandledExceptionFilter")
	unhandledCrashLogPath       string
	unhandledFilterCallbackKeep uintptr
)

type exceptionRecord struct {
	ExceptionCode    uint32
	ExceptionFlags   uint32
	ExceptionRecord  uintptr
	ExceptionAddress uintptr
	NumberParameters uint32
	_                uint32
	ExceptionInfo    [15]uintptr
}

type exceptionPointers struct {
	ExceptionRecord *exceptionRecord
	ContextRecord   uintptr
}

func winPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func installNativeCrashLogger(crashLogPath string) {
	unhandledCrashLogPath = crashLogPath
	cb := syscall.NewCallback(func(ep uintptr) uintptr {
		var code uint32
		var addr uintptr
		if ep != 0 {
			ptrs := (*exceptionPointers)(winPtr(ep))
			if ptrs != nil && ptrs.ExceptionRecord != nil {
				code = ptrs.ExceptionRecord.ExceptionCode
				addr = ptrs.ExceptionRecord.ExceptionAddress
			}
		}
		if unhandledCrashLogPath != "" {
			if f, err := os.OpenFile(unhandledCrashLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				_, _ = fmt.Fprintf(f, "\n[%s] NATIVE UNHANDLED EXCEPTION code=0x%08X addr=0x%X\n%s\n",
					time.Now().Format(time.RFC3339), code, addr, debug.Stack())
				_ = f.Sync()
				_ = f.Close()
			}
		}
		return 0 // EXCEPTION_CONTINUE_SEARCH
	})
	unhandledFilterCallbackKeep = cb
	_, _, _ = procSetUnhandledExceptFilt.Call(cb)
}
