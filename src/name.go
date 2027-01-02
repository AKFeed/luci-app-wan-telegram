package main

import (
	"crypto/sha256"
	"fmt"
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep the label on a single line in the local settings and Telegram header.
func goodName(label string) bool {
	if !utf8.ValidString(label) || utf8.RuneCountInString(label) > 48 {
		return false
	}
	hasText := false
	for _, c := range label {
		if !unicode.IsPrint(c) {
			return false
		}
		if unicode.IsLetter(c) || unicode.IsNumber(c) {
			hasText = true
		}
	}
	return hasText
}

// Compare saved destinations without disclosing any portion of the token.
func (s Settings) pairID() string {
	if !s.valid() {
		return ""
	}
	id := sha256.Sum256([]byte("wan-telegram/binding/v1\x00" + s.Token + "\x00" + s.Chat))
	return fmt.Sprintf("%X-%X", id[:2], id[2:5])
}

func withName(label, body string, backup bool) string {
	if body == "" {
		return ""
	}
	if !goodName(label) {
		label = "AX3000T"
	}
	// Older versions left the model in the footer of pending events.
	body = strings.Replace(body, "\n\nAX3000T · ", "\n\n", 1)
	if backup && strings.HasPrefix(body, "✅ <b>Проверка уведомлений</b>") {
		body = strings.Replace(body, "\n\n<i>", "\nОтправлено через резервный VPN без Tachyon.\n\n<i>", 1)
	}
	if backup && strings.HasPrefix(body, "✅ <b>Notification test</b>") {
		body = strings.Replace(body, "\n\n<i>", "\nSent via the standalone VPN without Tachyon.\n\n<i>", 1)
	}
	icon, tail, ok := strings.Cut(body, " ")
	if !ok || (icon != "🟠" && icon != "🟢" && icon != "✅" && icon != "🔴" && icon != "🟡" && icon != "🔵" && icon != "🔄" && icon != "⚡" && icon != "🌅") {
		icon = "📡"
		tail = body
	}
	return icon + " <b>" + html.EscapeString(label) + "</b>\n" + tail
}
