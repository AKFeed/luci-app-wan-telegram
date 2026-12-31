package main

import (
	"encoding/json"
	"local/wan-telegram/internal/wire"
	"os"
	"runtime/debug"
)

type Node = wire.Node

const configDir = "/etc/wan-telegram/"
const runtimeDir = "/var/run/wan-telegram/"

func routes(f string) []Node {
	var list struct{ Outbounds []Node }
	b, err := os.ReadFile(f)
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil
	}
	return list.Outbounds
}
func main() {
	debug.SetTraceback("none")
	debug.SetMemoryLimit(10 << 20)
	if len(os.Args) < 2 {
		return
	}
	dispatch()
}
