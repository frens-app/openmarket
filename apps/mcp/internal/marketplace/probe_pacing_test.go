package marketplace

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	probeGap      = 15 * time.Second
	probeCooldown = 10 * time.Minute
)

// Reserve a single slot across opt-in Go probes, including separate go test
// processes. Keep no request data. A killed probe leaves a bounded cooldown.
func reserveProbe(path string, now time.Time) error {
	info, err := os.Lstat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("unexpected probe marker")
		}
		if wait := info.ModTime().Add(probeCooldown).Sub(now); wait > 0 {
			return fmt.Errorf("live probe cooldown: %s remaining", wait.Round(time.Second))
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Mkdir(path, 0700)
}

func startLiveProbe(t *testing.T) {
	t.Helper()
	path := filepath.Join(os.TempDir(), fmt.Sprintf("openmarket-mcp-probe-%d", os.Getuid()))
	if err := reserveProbe(path, time.Now()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			t.Errorf("recording probe cooldown: %v", err)
		}
	})
}

func TestProbeCooldown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slot")
	if err := reserveProbe(path, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := reserveProbe(path, time.Now()); err == nil {
		t.Fatal("second probe admitted during cooldown")
	}
	if err := reserveProbe(path, time.Now().Add(probeCooldown+time.Second)); err != nil {
		t.Fatal(err)
	}
}
