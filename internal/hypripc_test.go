package internal

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"testing"
)

func TestGetHyprSocketAddr(t *testing.T) {
	if os.Getenv("GO_WANT_HYPR_HELPER") == "1" {
		fmt.Print(GetHyprSocketAddr())
		os.Exit(0)
	}

	dir := t.TempDir()
	sig := fmt.Sprintf("hyprnotify-test-%d", os.Getpid())
	socket := path.Join(dir, "hypr", sig, ".socket.sock")
	if err := os.MkdirAll(path.Dir(socket), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(socket, nil, 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, dir, sig string
		stdout, stderr string
		exitCode       int
	}{
		{"explicit dir", dir, sig, socket, "", 0},
		{"missing signature", t.TempDir(), "", "", "Hyprland is not running!\n", 1},
		{"missing socket", t.TempDir(), sig, "", "Hyprland IPC path is not available!\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestGetHyprSocketAddr$")
			cmd.Env = append(os.Environ(),
				"GO_WANT_HYPR_HELPER=1",
				"XDG_RUNTIME_DIR="+tc.dir,
				"HYPRLAND_INSTANCE_SIGNATURE="+tc.sig,
			)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if _, ok := err.(*exec.ExitError); err != nil && !ok {
				t.Fatal(err)
			}
			if got := cmd.ProcessState.ExitCode(); got != tc.exitCode {
				t.Errorf("exit code = %d, want %d", got, tc.exitCode)
			}
			if string(stdout) != tc.stdout {
				t.Errorf("stdout = %q, want %q", stdout, tc.stdout)
			}
			if stderr.String() != tc.stderr {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.stderr)
			}
		})
	}
}
