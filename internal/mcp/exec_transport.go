package mcp

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// execGracePeriod is how long Close waits for the subprocess to exit after
// closing stdin before killing it. Tests may lower it.
var execGracePeriod = 2 * time.Second

type execTransport struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	done      chan struct{}
	closeOnce sync.Once
}

// NewExecTransport starts a subprocess MCP server connected through its
// stdin/stdout pipes. It never invokes a shell; command and args are passed
// directly to exec.Command. An empty command defaults to "msoutlook-mcp".
func NewExecTransport(command string, args ...string) (io.ReadWriteCloser, error) {
	if command == "" {
		command = "msoutlook-mcp"
	}
	cmd := exec.Command(command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp: create stdin pipe for %q: %w", command, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("mcp: create stdout pipe for %q: %w", command, err)
	}
	// The real server writes logs to stderr. Wiring it directly to os.Stderr
	// keeps the pipe drained while never mixing diagnostics into protocol
	// traffic on stdout.
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("mcp: start %q failed (is %s installed and on PATH?): %w", command, command, err)
	}
	tr := &execTransport{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		done:   make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(tr.done)
	}()
	return tr, nil
}

func (t *execTransport) Read(p []byte) (int, error) {
	return t.stdout.Read(p)
}

func (t *execTransport) Write(p []byte) (int, error) {
	return t.stdin.Write(p)
}

// Close closes the subprocess stdin, gives it a short grace period to exit,
// kills it if needed, and waits for the process to be reaped.
func (t *execTransport) Close() error {
	t.closeOnce.Do(func() {
		_ = t.stdin.Close()
		select {
		case <-t.done:
		case <-time.After(execGracePeriod):
			if t.cmd.Process != nil {
				_ = t.cmd.Process.Kill()
			}
			<-t.done
		}
	})
	return nil
}
