package main

import (
	"bytes"
	"strings"
)

// Fixed-format checks in short-lived CLI and RPC processes.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func validPair(token, chat string) bool {
	if len(chat) > 16 || !digits(chat) || chat[0] == '0' {
		return false
	}
	id, secret, ok := strings.Cut(token, ":")
	if !ok || len(id) < 5 || len(id) > 16 || !digits(id) || len(secret) < 25 || len(secret) > 96 {
		return false
	}
	for _, c := range secret {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validBootID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

func panicHeader(data []byte) bool {
	line, _, ok := bytes.Cut(data, []byte{'\n'})
	if !ok {
		return false
	}
	first, second, ok := strings.Cut(strings.TrimSuffix(string(line), "\r"), " Part")
	id, hasPrefix := strings.CutPrefix(first, "Panic#")
	return ok && hasPrefix && digits(id) && digits(second)
}
