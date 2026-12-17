//go:build unix

package tunnel

import (
	"os/exec"
	"testing"
	"time"
)

func TestStopShellConnector(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "(echo ready; exec /bin/sleep 20) & wait")
	prepareProcess(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err = pipe.Read(make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	stopProcess(cmd)
	done := make(chan struct{})
	go func() { pipe.Read(make([]byte, 1)); cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("child still holds connector output open")
	}
}
