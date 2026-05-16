// Package session bundles the policy.Engine + proxy.Server lifecycle
// the OCI sandbox path consumes. Living in its own sub-package keeps
// the policy + proxy packages cycle-free: policy is the core types,
// proxy depends on policy, session depends on both.
package session

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/samuelpkg/samuel/internal/plugin/oci/policy"
	"github.com/samuelpkg/samuel/internal/plugin/oci/policy/proxy"
)

// Session bundles the per-launch network-policy lifecycle: a userspace
// proxy listening on a Unix socket, a policy.Engine that owns the
// consent decisions, and the persistent store + audit log under
// ~/.samuel/policy/.
//
// One Session per OCI container launch. Callers:
//
//	sess, err := policy.NewSession(policy.SessionOptions{
//	    Plugin:       "samuel-claude-code-oci",
//	    SocketDir:    runDir,
//	    AllowedHosts: m.Capabilities.Network.AllowedHosts,
//	    Mode:         policy.ModeFromEnvOrDefault(),
//	})
//	if err != nil { ... }
//	defer sess.Stop()
//	launch.ProxySocket = sess.SocketPath
//	... container.Run() ...
//
// The proxy goroutine survives the call; Stop is required to release
// the socket and let the goroutine exit.
type Session struct {
	SocketPath string
	Engine     *policy.Engine
	Store      *policy.Store

	proxy *proxy.Server
}

// SessionOptions configures a new Session. Plugin and SocketDir are
// required; the rest are optional with sensible deny-by-default
// behavior.
type SessionOptions struct {
	// Plugin identifies the (plugin, host) tuple in the consent store
	// + audit log. For agent-containerization use cases where no plugin
	// manifest exists, callers pass the adapter name (e.g. "claude").
	Plugin string
	// SocketDir is the directory the proxy socket lives in. Typically
	// the project's .samuel/run directory. The socket itself lands at
	// <SocketDir>/<Plugin>.proxy.sock.
	SocketDir string
	// AllowedHosts seeds the engine's manifest-derived allowlist
	// (auto-allow without prompting).
	AllowedHosts []string
	// Mode is the SAMUEL_POLICY-derived auto-resolution mode. Default
	// is policy.ModeInteractive but the helper ModeFromEnvOrDefault is
	// the canonical wiring for production callers.
	Mode policy.Mode
	// Prompt is the consent prompt; nil falls back to deny.
	Prompt policy.PromptFn
	// Store overrides the default user-scoped store at
	// ~/.samuel/policy/network.toml. Tests pin this; production leaves
	// it nil and the session loads the default.
	Store *policy.Store
}

// NewSession boots the proxy + engine for one container launch. The
// returned Session must be Stop'd to release the socket; callers
// should `defer sess.Stop()` immediately after a successful return.
func NewSession(opts SessionOptions) (*Session, error) {
	if opts.Plugin == "" {
		return nil, fmt.Errorf("policy: NewSession requires Plugin")
	}
	if opts.SocketDir == "" {
		return nil, fmt.Errorf("policy: NewSession requires SocketDir")
	}
	if err := os.MkdirAll(opts.SocketDir, 0o700); err != nil {
		return nil, fmt.Errorf("policy: prep socket dir: %w", err)
	}
	store := opts.Store
	if store == nil {
		s, err := policy.DefaultStore()
		if err != nil {
			return nil, fmt.Errorf("policy: resolve default store: %w", err)
		}
		if loadErr := s.Load(); loadErr != nil {
			return nil, fmt.Errorf("policy: load default store: %w", loadErr)
		}
		store = s
	}
	mode := opts.Mode
	if mode == "" {
		mode = policy.ModeInteractive
	}
	engine := &policy.Engine{
		Plugin:       opts.Plugin,
		AllowedHosts: opts.AllowedHosts,
		Store:        store,
		Mode:         mode,
		Prompt:       opts.Prompt,
	}
	// Unix-socket path length on macOS is capped at 104 bytes. We
	// keep the prefix short so per-plugin socket files fit comfortably
	// inside the default project's .samuel/run directory.
	sock := filepath.Join(opts.SocketDir, opts.Plugin+".proxy.sock")
	p := proxy.New(engine, sock)
	if _, err := p.Listen(); err != nil {
		return nil, fmt.Errorf("policy: bind proxy socket %s: %w", sock, err)
	}
	go func() { _ = p.Serve() }()
	return &Session{
		SocketPath: sock,
		Engine:     engine,
		Store:      store,
		proxy:      p,
	}, nil
}

// Stop closes the proxy listener and waits for in-flight handlers.
// Safe to call multiple times; subsequent calls are no-ops.
func (s *Session) Stop() error {
	if s == nil || s.proxy == nil {
		return nil
	}
	err := s.proxy.Stop()
	s.proxy = nil
	return err
}

// ModeFromEnvOrDefault resolves the SAMUEL_POLICY environment variable
// to a Mode, returning ModeInteractive when unset or malformed. This
// is the canonical wiring point for production callers; the existing
// ModeFromEnv stays around for callers that want the parse-error.
func ModeFromEnvOrDefault() policy.Mode {
	m, err := policy.ModeFromEnv(os.Getenv("SAMUEL_POLICY"))
	if err != nil {
		return policy.ModeInteractive
	}
	return m
}
