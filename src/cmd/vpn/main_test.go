package main

import (
	"bytes"
	"encoding/json"
	"local/wan-telegram/internal/wire"
	"strings"
	"testing"
	"time"
)

func TestHelperProtocol(t *testing.T) {
	const probe = "{\"Method\":\"probe\",\"Stream\":true,\"TimeoutMS\":3400}\n"
	const single = "{\"Method\":\"getChat\",\"TimeoutMS\":3400}"
	for _, tc := range []struct {
		name, input string
		valid       bool
		replies     int
		stream      bool
	}{
		{"single without newline", single, true, 1, false},
		{"legacy probe", strings.Replace(probe, "true", "false", 1), true, 1, false},
		{"one validation only", single + "\n" + single, true, 1, false},
		{"stream", strings.Repeat(probe, 63), true, 63, true},
		{"mixed methods", probe + single, false, 1, true},
		{"reject token", strings.Replace(probe, "{", "{\"Token\":\"invalid\",", 1), false, 0, true},
		{"reject message", strings.Replace(probe, "probe", "sendMessage", 1), false, 0, true},
		{"bad timeout", strings.Replace(probe, "3400", "6400", 1), false, 0, true},
		{"bad JSON", probe + "{", false, 1, true},
		{"oversize", strings.Repeat(" ", 65536) + probe, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			calls := 0
			ok := serve(strings.NewReader(tc.input), &output, func(_ *Node, method, token, chat, text string, budget time.Duration) (int, string) {
				calls++
				if budget != 3400*time.Millisecond || token+chat+text != "" || tc.stream && method != "probe" {
					t.Fatal("unexpected invocation")
				}
				return 200, "ok"
			})
			if ok != tc.valid || calls != tc.replies || bytes.Count(output.Bytes(), []byte{'\n'}) != calls {
				t.Fatal(ok, calls)
			}
			decoder := json.NewDecoder(&output)
			for i := 0; i < calls; i++ {
				var reply wire.Result
				if decoder.Decode(&reply) != nil || reply.Code != 200 || reply.Stream != tc.stream {
					t.Fatal(reply)
				}
			}
		})
	}
}
