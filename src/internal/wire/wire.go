package wire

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
