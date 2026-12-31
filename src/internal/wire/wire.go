package wire

import "strconv"

type Node struct {
	Tag                      string
	Type, Server, UUID, Flow string
	Port                     int `json:"server_port"`
	TLS                      struct {
		Enabled, Insecure bool
		Name              string `json:"server_name"`
		ALPN              []string
		Reality           *struct{ Enabled bool }
	}
	Transport *struct{ Type string }
}

type BotResult struct {
	OK     bool
	Result struct {
		ID        int64
		MessageID int64 `json:"message_id"`
		Type      string
	}
}

type Query struct {
	Node                      Node
	Method, Token, Chat, Text string
	TimeoutMS                 int64
	Stream                    bool `json:",omitempty"`
}
type Result struct {
	Code   int
	Stage  string
	Stream bool `json:",omitempty"`
}

func (n Node) Compatible() bool {
	return n.Type == "vless" && n.Flow == "xtls-rprx-vision" && n.Server != "" && n.UUID != "" &&
		n.Port > 0 && n.Port <= 65535 && n.TLS.Enabled && !n.TLS.Insecure && n.TLS.Name != "" &&
		(n.Transport == nil || n.Transport.Type == "") && (n.TLS.Reality == nil || !n.TLS.Reality.Enabled)
}

// Report missing receipts consistently so the caller can avoid an
// immediate second send through a different transport.
func (b *BotResult) Confirm(method, chat string) (int, string) {
	if !b.OK {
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
