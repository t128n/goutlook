// Package inprocess runs the vendored msoutlook-mcp tool layer inside the
// goutlook process. It connects the MCP client to a vendored server session
// over an in-memory newline-delimited JSON-RPC 2.0 pipe pair, so real mode
// needs no external msoutlook-mcp binary while preserving the exact protocol,
// tool catalog, error envelope, guardrails and auth-refresh behavior.
package inprocess

import (
	"io"
	"sync"

	"goutlook/internal/mcp"
	"goutlook/internal/msoutlook/server"
)

// NewServerTransport returns the client end of an in-memory pipe pair
// connected to a session of srv. A nil srv uses server.NewOutlookServer().
// Closing the returned transport closes the pipes, cancels in-flight tool
// calls and waits for the server reader goroutine to exit.
func NewServerTransport(srv *server.OutlookServer) io.ReadWriteCloser {
	if srv == nil {
		srv = server.NewOutlookServer()
	}
	clientToServerR, clientToServerW := io.Pipe()
	serverToClientR, serverToClientW := io.Pipe()
	session := srv.NewSession(serverToClientW)
	tr := &transport{
		readR:        serverToClientR,
		writeW:       clientToServerW,
		serverReadR:  clientToServerR,
		serverWriteW: serverToClientW,
		session:      session,
		done:         make(chan struct{}),
	}
	go func() {
		defer close(tr.done)
		// ProcessReader runs each request line concurrently like the stdio
		// server does, and waits for in-flight handlers before returning.
		_ = session.ProcessReader(clientToServerR)
		session.Close()
		_ = serverToClientW.Close()
	}()
	return tr
}

// NewClient returns an MCP client wired to an in-process vendored server.
// Closing the client closes the transport.
func NewClient() *mcp.Client {
	return mcp.NewClient(NewServerTransport(nil))
}

type transport struct {
	readR        *io.PipeReader
	writeW       *io.PipeWriter
	serverReadR  *io.PipeReader
	serverWriteW *io.PipeWriter
	session      *server.Session
	done         chan struct{}

	closeOnce sync.Once
}

func (t *transport) Read(p []byte) (int, error) {
	return t.readR.Read(p)
}

func (t *transport) Write(p []byte) (int, error) {
	return t.writeW.Write(p)
}

func (t *transport) Close() error {
	t.closeOnce.Do(func() {
		// Signal EOF to the server reader, unblock any response writer, and
		// cancel in-flight tool handlers before waiting for the reader.
		_ = t.writeW.Close()
		_ = t.readR.Close()
		_ = t.serverWriteW.Close()
		t.session.Close()
		_ = t.serverReadR.Close()
		<-t.done
	})
	return nil
}
