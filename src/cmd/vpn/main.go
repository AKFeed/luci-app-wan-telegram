package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"local/wan-telegram/internal/wire"

	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/sagernet/sing-vmess/vless"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
)

type Node = wire.Node
type BotResult = wire.BotResult

const telegram = "api.telegram.org"
const address = telegram + ":443"
const sec = time.Second

func resolve(ctx context.Context, host, dns string) string {
	if addr := net.ParseIP(host); addr != nil {
		return host
	}
	r := net.Resolver{PreferGo: true, Dial: func(c context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(c, "tcp", dns+":53")
	}}
	ips, e := r.LookupIP(ctx, "ip4", host+".")
	if e == nil && len(ips) > 0 {
		return ips[0].String()
	}
	return ""
}
func connect(node *Node, deadline time.Time) (inner *tls.Conn, raw net.Conn, failed string) {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var conn net.Conn
	var e error
	defer func() {
		if failed != "" && raw != nil {
			raw.Close()
		}
	}()
	n := node
	if n.Type != "vless" || n.Flow != "xtls-rprx-vision" || !n.TLS.Enabled || n.TLS.Insecure || n.TLS.Name == "" || (n.TLS.Reality != nil && n.TLS.Reality.Enabled) || (n.Transport != nil && n.Transport.Type != "") {
		return nil, nil, "config"
	}
	client, e := vless.NewClient(n.UUID, n.Flow, logger.NOP())
	if e != nil {
		return nil, nil, "client"
	}
	ip := ""
	for _, resolver := range []string{"77.88.8.8", "77.88.8.1"} {
		c, stop := context.WithTimeout(ctx, 1100*time.Millisecond)
		ip = resolve(c, n.Server, resolver)
		stop()
		if ip != "" {
			break
		}
	}
	if ip == "" {
		return nil, nil, "dns"
	}
	raw, e = (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort(ip, strconv.Itoa(n.Port)))
	if e != nil {
		return nil, nil, "socket"
	}
	raw.SetDeadline(deadline)
	outer := tls.Client(raw, &tls.Config{ServerName: n.TLS.Name, NextProtos: n.TLS.ALPN, MinVersion: tls.VersionTLS12})
	if outer.HandshakeContext(ctx) != nil {
		return nil, raw, "outer"
	}
	conn, e = client.DialEarlyConn(outer, M.ParseSocksaddr(address))
	if e != nil {
		return nil, raw, "tunnel"
	}
	inner = tls.Client(conn, &tls.Config{ServerName: telegram, MinVersion: tls.VersionTLS12})
	if inner.HandshakeContext(ctx) != nil {
		return nil, raw, "inner"
	}
	return inner, raw, ""
}

func request(n *Node, method, token, chat, text string, budget time.Duration) (int, string) {
	inner, raw, fail := connect(n, time.Now().Add(budget))
	if fail != "" {
		return 0, fail
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(4 * sec))
	var req *http.Request
	if method == "probe" {
		req, _ = http.NewRequest("GET", "https://"+telegram+"/", nil)
	} else {
		v := url.Values{}
		if method != "getMe" {
			v.Set("chat_id", chat)
		}
		if method == "sendMessage" {
			v.Set("parse_mode", "HTML")
			v.Set("text", text)
		}
		req, _ = http.NewRequest("POST", "https://"+telegram+"/bot"+token+"/"+method, strings.NewReader(v.Encode()))
		if req == nil {
			return 400, "invalid"
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Close = true
	if req.Write(inner) != nil {
		return 0, "uncertain"
	}
	resp, err := http.ReadResponse(bufio.NewReader(inner), req)
	if err != nil {
		return 0, "uncertain"
	}
	defer resp.Body.Close()
	if method == "probe" {
		return resp.StatusCode, "probe"
	}
	if resp.StatusCode != 200 {
		return resp.StatusCode, "response"
	}
	var b BotResult
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&b) != nil || !b.OK {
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

func main() {
	debug.SetTraceback("none")
	debug.SetMemoryLimit(10 << 20)
	if !serve(os.Stdin, os.Stdout, request) {
		os.Exit(2)
	}
}

// Each line starts a fresh tunnel. Only credential-free Telegram probes
// may share a helper process. Delivery and validation stay single-use.
func serve(input io.Reader, output io.Writer, run func(*Node, string, string, string, string, time.Duration) (int, string)) bool {
	scanner := bufio.NewScanner(input)
	out := json.NewEncoder(output)
	streaming := false
	for scanner.Scan() {
		var q wire.Query
		if json.Unmarshal(scanner.Bytes(), &q) != nil || q.TimeoutMS < 100 || q.TimeoutMS > 6000 {
			return false
		}
		if streaming || q.Stream {
			if !q.Stream || q.Method != "probe" || q.Token != "" || q.Chat != "" || q.Text != "" {
				return false
			}
			streaming = true
		} else if q.Method != "getChat" && q.Method != "sendMessage" && q.Method != "probe" {
			return false
		}
		code, stage := run(&q.Node, q.Method, q.Token, q.Chat, q.Text, time.Duration(q.TimeoutMS)*time.Millisecond)
		if out.Encode(wire.Result{Code: code, Stage: stage, Stream: streaming}) != nil {
			return false
		}
		if !streaming {
			return true
		}
	}
	return streaming && scanner.Err() == nil
}
