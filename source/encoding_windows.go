//go:build windows

package main

import (
	"errors"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var k32 = syscall.NewLazyDLL("kernel32.dll")
var procWtoM = k32.NewProc("WideCharToMultiByte")
var procMtoW = k32.NewProc("MultiByteToWideChar")
var procGetACP = k32.NewProc("GetACP")

func activeANSI() int { n, _, _ := procGetACP.Call(); return int(n) }

// Win32 CP936 strict conversion, no silent replacement of unsupported characters.
func toANSI(s string) ([]byte, error) {
	if s == "" {
		return []byte{}, nil
	}
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return []byte{}, nil
	}
	var defaultUsed int32
	flags := uintptr(0x400) // WC_NO_BEST_FIT_CHARS
	n, _, _ := procWtoM.Call(936, flags, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), 0, 0, 0, uintptr(unsafe.Pointer(&defaultUsed)))
	if n == 0 {
		return nil, errors.New("Windows GBK 编码失败")
	}
	out := make([]byte, int(n))
	defaultUsed = 0
	written, _, _ := procWtoM.Call(936, flags, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&out[0])), n, 0, uintptr(unsafe.Pointer(&defaultUsed)))
	if written == 0 || defaultUsed != 0 {
		return nil, errors.New("文字含 GBK 不可表示字符，拒绝写入")
	}
	return out, nil
}
func fromANSI(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	n, _, _ := procMtoW.Call(936, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if n == 0 {
		return string(b)
	}
	u := make([]uint16, int(n))
	m, _, _ := procMtoW.Call(936, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&u[0])), n)
	if m == 0 {
		return string(b)
	}
	return string(utf16.Decode(u))
}
