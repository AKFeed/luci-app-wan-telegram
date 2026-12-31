package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"local/wan-telegram/internal/wire"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const helper = "/usr/libexec/wan-tg-vless"

var directNode Node

func hasVPN() bool {
	f, err := os.Stat(helper)
	return err == nil && f.Mode().IsRegular() && f.Mode().Perm()&0111 != 0
}

func request(n *Node, method, token, chat, text string, budget time.Duration) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), budget+5*time.Second)
	defer cancel()
	if n != nil && n != &directNode {
		// Use a private stdin pipe. Never put credentials in the process list.
		cmd := exec.CommandContext(ctx, helper)
		in, _ := json.Marshal(wire.Query{Node: *n, Method: method, Token: token, Chat: chat, Text: text, TimeoutMS: budget.Milliseconds()})
		cmd.Stdin = bytes.NewReader(in)
		out, err := cmd.Output()
		var r wire.Result
		if err != nil || json.Unmarshal(out, &r) != nil {
			return 0, "uncertain"
		}
		return r.Code, r.Stage
	}
	if method != "getChat" && method != "sendMessage" || !validPair(token, chat) {
		return 400, "invalid"
	}
	data := url.Values{"chat_id": {chat}}
	if method == "sendMessage" {
		data.Set("text", text)
		data.Set("parse_mode", "HTML")
	}
	proxy := ""
	if n == nil {
		proxy = "http://127.0.0.1:4536"
	}
	args := []string{"-q", "--silent", "--ipv4", "--proto", "=https", "--max-filesize", "65536", "--connect-timeout", fmt.Sprintf("%.2f", budget.Seconds()), "--max-time", fmt.Sprintf("%.2f", budget.Seconds()+4), "--noproxy", "", "--proxy", proxy, "--write-out", "\n%{http_code}", "--config", "-"}
	cmd := exec.CommandContext(ctx, "/usr/bin/curl", args...)
	cmd.Stdin = strings.NewReader("url = \"https://api.telegram.org/bot" + token + "/" + method + "\"\ndata = \"" + data.Encode() + "\"\n")
	out, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			switch e.ExitCode() {
			case 5, 6, 7, 35, 60, 97:
				return 0, "connect"
			}
		}
		return 0, "uncertain"
	}
	k := bytes.LastIndexByte(out, '\n')
	if k < 0 {
		return 0, "uncertain"
	}
	code, _ := strconv.Atoi(string(out[k+1:]))
	if code != 200 {
		return code, "response"
	}
	var b wire.BotResult
	if json.Unmarshal(out[:k], &b) != nil || !b.OK {
		return 0, "uncertain"
	}
	if method == "getChat" && (b.Result.Type != "private" || strconv.FormatInt(b.Result.ID, 10) != chat) {
		return 400, "invalid"
	}
	if method == "sendMessage" && b.Result.MessageID == 0 {
		return 0, "uncertain"
	}
	return 200, "ok"
}
