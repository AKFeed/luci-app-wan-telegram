package main

import (
	"strings"
	"testing"
	"time"
)

func TestTelegramFindings(t *testing.T) {
	x := snapshot{network: defaultNetwork()}
	for _, tc := range []struct {
		lang           alertLocale
		codes, heading string
		lines          []string
	}{
		{"ru", "slow proxy gateway dns", "В начале сбоя", []string{
			"Скорость порта ниже нормы", "Локальный прокси Tachyon не отвечает",
			"Шлюз ответил на ping", "DNS роутера не вернул адрес Telegram",
		}},
		{"en", "gateway ignored dns", "At the start of the outage", []string{
			"Gateway responded to ping", "Router DNS did not resolve Telegram",
		}},
		{"ru", "carrier", "В начале сбоя", []string{"Нет физического соединения"}},
		{"en", "ignored", "", nil},
	} {
		var m monitor
		var c changes
		m.Findings[0] = tc.codes
		c.notifyLink("message", 0)
		m.inspect(&c, monitor{}, x, nil, Settings{Alerts: tc.lang})
		want := "message"
		if len(tc.lines) > 0 {
			want += "\n\n🔎 <b>" + tc.heading + "</b>"
			for _, line := range tc.lines {
				want += "\n• " + line
			}
		}
		if got := c.bodies[0]; got != want {
			t.Errorf("%s: got %q, want %q", tc.codes, got, want)
		}
		if got := tc.lang.explain(tc.codes); got != strings.Join(tc.lines, " · ") {
			t.Errorf("journal detail: %q", got)
		}
	}
}

func TestTelegramBurstSummary(t *testing.T) {
	x := snapshot{network: defaultNetwork()}
	end := time.Date(2027, 1, 2, 18, 17, 0, 0, moscow).UTC()
	b := burst{Count: [maxChannels]int{3, 2}, Duration: [maxChannels]int64{84000, 42000}}
	got := b.report(x, "ru", end)
	want := "🟡 <b>Краткие сбои связи</b>\n<b>5 сбоев</b> за 30 минут" +
		"\n\n<b>WAN</b> · 3 сбоя\nНа резерве — <b>1\u00a0мин 24\u00a0с</b>" +
		"\n\n<b>LAN2</b> · 2 сбоя\nПростой резерва — <b>42\u00a0с</b>" +
		"\n\n<i>02.01 · 17:47–18:17 МСК</i>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if e := deliveryEntry(200, "tachyon", false, "Router", got); !strings.Contains(e.Text, "\n\nLAN2 · 2 сбоя\n") {
		t.Errorf("unexpected Telegram history preview: %q", e.Text)
	}
	b.Count[1] = 0
	if got := b.report(x, "ru", end); strings.Contains(got, "LAN2") || strings.Count(got, "3 сбоя") != 1 || !strings.Contains(got, "3 сбоя за 30 минут") {
		t.Errorf("primary only: %q", got)
	}
}

func TestTelegramBurstOverMidnight(t *testing.T) {
	x := snapshot{network: defaultNetwork()}
	x.Ports[1].Label = "DSL & LTE"
	end := time.Date(2027, 1, 2, 0, 10, 0, 0, moscow).UTC()
	b := burst{Count: [maxChannels]int{0, 3}, Duration: [maxChannels]int64{0, 42000}}
	got := b.report(x, "en", end)
	want := "🟡 <b>Brief interruptions</b>\n\n<b>DSL &amp; LTE</b> · 3 interruptions in 30 minutes" +
		"\nBackup downtime — <b>42\u00a0s</b>\n\n<i>01 Jan 23:40 – 02 Jan 00:10 MSK</i>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
