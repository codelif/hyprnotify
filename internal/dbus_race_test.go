package internal

import (
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestConcurrentNotifyDoesNotRace(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "hypr.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(io.Discard, c); c.Close() }()
		}
	}()
	hyprsock.addr = sock

	var wg sync.WaitGroup
	n := DBusNotify(PACKAGE)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = n.Notify("app", 0, "", "summary", "body", nil, map[string]dbus.Variant{}, 60000)
		}()
	}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id uint32) {
			defer wg.Done()
			_ = n.CloseNotification(id)
		}(uint32(i))
	}
	wg.Wait()
	// id 0 must return instead of looping forever.
	if err := n.CloseNotification(0); err != nil {
		t.Fatal(err)
	}
}
