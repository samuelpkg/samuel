package session

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/samuelpkg/samuel/internal/plugin/oci/policy"
)

// shortTempDir returns a short tempdir under /tmp so the resulting
// Unix-socket path stays under macOS's 104-byte limit.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "ps")
	if err != nil {
		t.Fatalf("tempdir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestNewSession_BindsSocketAndServes(t *testing.T) {
	dir := shortTempDir(t)
	store := policy.NewStore(dir)
	sess, err := NewSession(SessionOptions{
		Plugin:       "fixture",
		SocketDir:    dir,
		AllowedHosts: []string{"api.example.com"},
		Mode:         policy.ModeDenyAll,
		Store:        store,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer func() { _ = sess.Stop() }()

	if _, err := os.Stat(sess.SocketPath); err != nil {
		t.Errorf("socket not created at %s: %v", sess.SocketPath, err)
	}

	// Confirm the proxy is actually listening by dialing.
	conn, err := net.DialTimeout("unix", sess.SocketPath, 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	_ = conn.Close()

	if sess.Engine == nil || sess.Engine.Plugin != "fixture" {
		t.Errorf("engine not initialized: %+v", sess.Engine)
	}
}

func TestNewSession_RequiresPluginAndSocketDir(t *testing.T) {
	if _, err := NewSession(SessionOptions{SocketDir: shortTempDir(t)}); err == nil {
		t.Error("expected error without Plugin")
	}
	if _, err := NewSession(SessionOptions{Plugin: "foo"}); err == nil {
		t.Error("expected error without SocketDir")
	}
}

func TestSessionStop_IsIdempotent(t *testing.T) {
	dir := shortTempDir(t)
	sess, err := NewSession(SessionOptions{
		Plugin:    "foo",
		SocketDir: dir,
		Store:     policy.NewStore(dir),
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := sess.Stop(); err != nil {
		t.Errorf("first Stop: %v", err)
	}
	if err := sess.Stop(); err != nil {
		t.Errorf("second Stop should be a no-op: %v", err)
	}
}

func TestModeFromEnvOrDefault(t *testing.T) {
	t.Setenv("SAMUEL_POLICY", "")
	if got := ModeFromEnvOrDefault(); got != policy.ModeInteractive {
		t.Errorf("empty env should yield interactive, got %v", got)
	}
	t.Setenv("SAMUEL_POLICY", "deny-all")
	if got := ModeFromEnvOrDefault(); got != policy.ModeDenyAll {
		t.Errorf("deny-all env should yield ModeDenyAll, got %v", got)
	}
	t.Setenv("SAMUEL_POLICY", "yolo")
	if got := ModeFromEnvOrDefault(); got != policy.ModeInteractive {
		t.Errorf("malformed env should fall back to interactive, got %v", got)
	}
}

// silence unused-import when only the filepath helpers run in
// future expansions of this test file.
var _ = filepath.Join
