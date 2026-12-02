//go:build !windows

package main

func toANSI(s string) ([]byte, error) { return []byte(s), nil }
func fromANSI(b []byte) string        { return string(b) }

func activeANSI() int { return 936 }
