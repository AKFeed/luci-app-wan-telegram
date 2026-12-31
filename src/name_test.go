package main

import (
	"strings"
	"testing"
)

func TestHeaders(t *testing.T) {
	for _, pair := range [][2]string{{"🟠", "Переход на резерв"}, {"🟢", "Основной канал снова в сети"}, {"✅", "Проверка уведомлений"}} {
		in := pair[0] + " <b>" + pair[1] + "</b>\nСостояние\n\nAX3000T · <i>10:23 МСК</i>"
		for _, b := range []bool{false, true} {
			got := withName("AX3000T (Лаборатория)", in, b)
			if !strings.HasPrefix(got, pair[0]+" <b>AX3000T (Лаборатория)</b>\n<b>"+pair[1]+"</b>") || strings.Count(got, "AX3000T") != 1 || strings.Contains(got, "без Tachyon") != (b && pair[0] == "✅") {
				t.Error(got)
			}
		}
	}
	if strings.Contains(withName("<tag> & офис", "🟢 hello", false), "<tag>") {
		t.Fatal("unescaped")
	}
}
func TestValidate(t *testing.T) {
	for _, s := range []string{"", "!", "a\npaused", "a\tb", strings.Repeat("Я", 49), "x\u202e1"} {
		if goodName(s) {
			t.Error("allowed invalid name")
		}
	}
	if !goodName("AX3000T (Лаборатория)") || !goodName("Роутер №2") {
		t.Fatal("valid name")
	}
}
func TestSameBot(t *testing.T) {
	a := Settings{Token: "1234567:" + strings.Repeat("a", 35), Chat: "1234567", Label: "Дом"}
	b := a
	b.Label = "Дача"
	if a.pairID() == "" || a.pairID() != b.pairID() {
		t.Error("different pair")
	}
	b.Chat = "1234568"
	if a.pairID() == b.pairID() {
		t.Error("chat changed")
	}
	b.Chat = a.Chat
	b.Token += "x"
	if a.pairID() == b.pairID() {
		t.Error("token changed")
	}
}
