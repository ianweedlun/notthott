package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/fcgi"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ServeFastCGI serves handler speaking the FastCGI binary record protocol
// (net/http/fcgi) on addr, for Nginx fastcgi_pass. Nginx terminates HTTP and
// handles compression (zstd/gzip); Go never binds an HTTP server. addr is
// either "unix:/path/to.sock" for a Unix socket or "host:port" for TCP.
// net/http is used only for handler types, not HTTP wire framing.
//
// On ctx cancellation it stops accepting new connections, waits up to 5s for
// in-flight connections to drain, force-closes any remaining connections,
// and returns nil.
func ServeFastCGI(ctx context.Context, handler http.Handler, addr string) error {
	if ctx == nil {
		return errors.New("nil context")
	}

	var ln net.Listener
	var err error
	if strings.HasPrefix(addr, "unix:") {
		sockPath := strings.TrimPrefix(addr, "unix:")
		if sockPath == "" {
			return errors.New("empty unix socket path")
		}
		if err := os.MkdirAll(filepath.Dir(sockPath), 0750); err != nil {
			return fmt.Errorf("create socket directory: %w", err)
		}
		if fi, err := os.Lstat(sockPath); err == nil {
			if fi.Mode()&os.ModeSocket == 0 {
				return fmt.Errorf("refusing to remove non-socket path %s", sockPath)
			}
			if err := os.Remove(sockPath); err != nil {
				return fmt.Errorf("remove stale socket: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		ln, err = net.Listen("unix", sockPath)
		if err != nil {
			return fmt.Errorf("listen unix %s: %w", sockPath, err)
		}
		if ul, ok := ln.(*net.UnixListener); ok {
			ul.SetUnlinkOnClose(true)
		}
		if err := os.Chmod(sockPath, 0660); err != nil {
			_ = ln.Close()
			return fmt.Errorf("chmod socket %s: %w", sockPath, err)
		}
	} else {
		ln, err = net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("listen tcp %s: %w", addr, err)
		}
	}

	tl := &trackedListener{
		Listener: ln,
		conns:    make(map[net.Conn]struct{}),
		notify:   make(chan struct{}, 1),
	}

	errCh := make(chan error, 1)
	go func() { errCh <- fcgi.Serve(tl, handler) }()

	select {
	case err := <-errCh:
		if ctx.Err() == nil {
			if err != nil {
				return fmt.Errorf("fastcgi serve: %w", err)
			}
			return nil
		}
		// Context was cancelled concurrently; fall through to graceful drain.
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting, drain in-flight up to 5s.
	_ = tl.Listener.Close()
	deadline := time.Now().Add(5 * time.Second)
	for tl.count() > 0 && time.Now().Before(deadline) {
		select {
		case <-tl.notify:
		case <-time.After(25 * time.Millisecond):
		}
	}
	if tl.count() > 0 {
		tl.closeAll()
	}
	return nil
}

type trackedListener struct {
	net.Listener
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	notify chan struct{}
}

func (l *trackedListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	tc := &trackedConn{Conn: c, parent: l}
	l.mu.Lock()
	l.conns[tc] = struct{}{}
	l.mu.Unlock()
	l.signal()
	return tc, nil
}

func (l *trackedListener) signal() {
	select {
	case l.notify <- struct{}{}:
	default:
	}
}

func (l *trackedListener) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.conns)
}

func (l *trackedListener) closeAll() {
	l.mu.Lock()
	conns := make([]net.Conn, 0, len(l.conns))
	for c := range l.conns {
		conns = append(conns, c)
	}
	l.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

type trackedConn struct {
	net.Conn
	parent *trackedListener
	once   sync.Once
}

// closeLinger bounds how long Close() keeps the read side open after
// half-closing writes so a peer finishing trailing/zero-byte record writes
// never observes EPIPE from an abrupt full-duplex close.
const closeLinger = 50 * time.Millisecond

func (c *trackedConn) Close() error {
	var err error
	c.once.Do(func() {
		// Mark closed for shutdown-drain accounting immediately: the response
		// records have already been written to the socket at this point.
		c.parent.mu.Lock()
		delete(c.parent.conns, c)
		c.parent.mu.Unlock()
		c.parent.signal()

		cw, canHalfClose := c.Conn.(interface{ CloseWrite() error })
		if canHalfClose {
			if cwErr := cw.CloseWrite(); cwErr == nil {
				// Keep the read side open briefly (bounded) so trailing client
				// writes land on a live socket instead of a closed one. Drain
				// stops early as soon as the peer closes its side (EOF).
				_ = c.Conn.SetReadDeadline(time.Now().Add(closeLinger))
				var buf [512]byte
				for {
					if _, rErr := c.Conn.Read(buf[:]); rErr != nil {
						break
					}
				}
			}
		}
		err = c.Conn.Close()
	})
	return err
}
