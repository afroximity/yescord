package ipc

import (
	"bufio"
	"encoding/json"
	"net"
	"time"

	"github.com/Microsoft/go-winio"

	"github.com/afroximity/yescord/internal/brand"
)

// pipeSDDL: SYSTEM and Administrators full control, interactive users
// read/write. Remote (network) clients are denied.
const pipeSDDL = "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)"

// Listen creates the service pipe.
func Listen() (net.Listener, error) {
	return winio.ListenPipe(brand.Pipe(), &winio.PipeConfig{
		SecurityDescriptor: pipeSDDL,
		InputBufferSize:    4096,
		OutputBufferSize:   4096,
	})
}

// Serve answers requests until the listener is closed.
func Serve(ln net.Listener, handle func(Request) Response) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			var req Request
			if err := json.NewDecoder(bufio.NewReaderSize(c, 4096)).Decode(&req); err != nil {
				return
			}
			resp := handle(req)
			_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_ = json.NewEncoder(c).Encode(resp)
		}(conn)
	}
}

// Call sends one request. wait bounds the whole exchange.
func Call(req Request, wait time.Duration) (Response, error) {
	var resp Response
	dial := 2 * time.Second
	conn, err := winio.DialPipe(brand.Pipe(), &dial)
	if err != nil {
		return resp, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(wait))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return resp, err
	}
	err = json.NewDecoder(conn).Decode(&resp)
	return resp, err
}
