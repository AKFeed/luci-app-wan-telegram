package main

import (
	"encoding/json"
	"io"
	"local/wan-telegram/internal/wire"
	"os/exec"
	"time"
)

// Owned by one worker for the duration of a scan. The helper acknowledges
// streaming in its first response. Older helpers simply exit after one probe.
type probeWorker struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	send    *json.Encoder
	receive *json.Decoder
}

func (w *probeWorker) start(cmd *exec.Cmd) bool {
	in, err := cmd.StdinPipe()
	if err != nil {
		return false
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return false
	}
	if cmd.Start() != nil {
		in.Close()
		out.Close()
		return false
	}
	w.cmd, w.input = cmd, in
	w.send, w.receive = json.NewEncoder(in), json.NewDecoder(out)
	return true
}

func (w *probeWorker) close() {
	if w.cmd != nil {
		w.input.Close()
		w.cmd.Wait()
		*w = probeWorker{}
	}
}

func (w *probeWorker) probe(n Node) int {
	if w.cmd == nil && !w.start(exec.Command(helper)) {
		return 0
	}
	// Bound both pipe operations and teardown, including a stalled helper.
	proc := w.cmd.Process
	timer := time.AfterFunc(probeTimeoutMS*time.Millisecond+5*time.Second, func() { proc.Kill() })
	defer timer.Stop()
	var result wire.Result
	if w.send.Encode(wire.Query{Node: n, Method: "probe", TimeoutMS: probeTimeoutMS, Stream: true}) != nil ||
		w.receive.Decode(&result) != nil {
		proc.Kill()
		w.close()
		return 0
	}
	if !result.Stream {
		w.close()
	}
	return result.Code
}
