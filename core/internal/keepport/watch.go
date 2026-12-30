// FenOsa · 2026-12-30 · GPL-3.0

package keepport

import (
	"io"
	"sync"
	"time"
)

// A program that is closed and opened again wants its port back, and macOS refuses it as long as the core has the same one on some address.
// Without a look at the sockets of the system that would last until the connection counts as idle, which takes minutes.
const checks = time.Second

var kept = &watch{ports: udpPorts}

type watch struct {
	ports func() (others, own map[uint16]bool, err error)

	mu    sync.Mutex
	conns map[io.Closer]uint16
}

func (w *watch) add(conn io.Closer, port uint16) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.conns) == 0 {
		w.conns = make(map[io.Closer]uint16)
		go w.run()
	}
	w.conns[conn] = port
}

func (w *watch) run() {
	ticker := time.NewTicker(checks)
	defer ticker.Stop()
	for range ticker.C {
		if !w.check() {
			return
		}
	}
}

// check closes the connections whose program is gone, forgets those that are over, and says whether others are left.
//
// Only the system knows which are over: Tun goes on with a copy of the socket and closes the first one, so that one says nothing.
func (w *watch) check() (goOn bool) {
	w.mu.Lock()
	known := make(map[io.Closer]uint16, len(w.conns))
	for conn, port := range w.conns {
		known[conn] = port
	}
	w.mu.Unlock()

	// Those that came meanwhile are not in known, so an old look at the system cannot be wrong about them.
	others, own, err := w.ports()
	for conn, port := range known {
		switch {
		case err != nil: // then they end when they are idle, as all others do
		case !own[port]:
		case !others[port]:
			_ = conn.Close()
		default:
			delete(known, conn)
		}
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	for conn := range known {
		delete(w.conns, conn)
	}
	return len(w.conns) > 0
}
