package internal

import (
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// conn is nil in tests, so the close signal is a no-op. Set once in init, not in
// the test: a close goroutine from an earlier run may still read emitClose.
func init() {
	emitClose = func(id uint32, reason uint32) {}
}

func TestConcurrentNotifyDoesNotRace(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "hypr.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// Reply right away, like Hyprland, so HyprCtl does not wait out its read deadline.
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				io.CopyN(io.Discard, c, 1)
				c.Write([]byte("ok"))
				c.Close()
			}()
		}
	}()
	hyprsock.addr = sock

	var wg sync.WaitGroup
	n := DBusNotify(PACKAGE)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, _ := n.Notify("app", 0, "", "summary", "body", nil, map[string]dbus.Variant{}, 60000)
			// Close the id this call got back while other Notify calls are still running.
			_ = n.CloseNotification(id)
		}()
	}
	wg.Wait()
	// id 0 must return instead of looping forever.
	if err := n.CloseNotification(0); err != nil {
		t.Fatal(err)
	}
}
