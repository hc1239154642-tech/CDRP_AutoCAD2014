//go:build windows

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestWindowsConsoleGBK(t *testing.T) {
	if err := validateConsoleCodePage(936); err != nil {
		t.Fatal(err)
	}
	for _, codePage := range []int{1252, 65001} {
		if err := validateConsoleCodePage(codePage); err == nil {
			t.Fatalf("unsafe ACP %d accepted", codePage)
		}
	}
	encoded, err := toANSI("中文")
	if err != nil || !bytes.Equal(encoded, []byte{0xd6, 0xd0, 0xce, 0xc4}) || fromANSI(encoded) != "中文" {
		t.Fatalf("GBK round trip failed: %x, %v", encoded, err)
	}
	if _, err := toANSI("😀"); err == nil {
		t.Fatal("GBK accepted an unrepresentable character")
	}
	if activeANSI() != 936 {
		_, err := runConsole(context.Background(), "", "", "SCAN", "", nil)
		if err == nil || !strings.Contains(err.Error(), "GBK 936") {
			t.Fatalf("real Windows ACP guard did not run before Console validation: %v", err)
		}
	}
}
