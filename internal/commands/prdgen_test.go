package commands

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samuelpkg/samuel/internal/agents"
	"github.com/samuelpkg/samuel/internal/methodology/ralph/prd"
)

// fakePRDRunner is an agents.CommandRunner that writes a fixture PRD to a
// fixed path instead of spawning a real agent, so the one-shot pipeline
// can be tested without claude/codex on PATH.
type fakePRDRunner struct {
	path   string
	body   string
	called bool
}

func (f *fakePRDRunner) Run(_ context.Context, _ string, _ []string, _ agents.CommandOptions) (agents.Result, error) {
	f.called = true
	if f.path != "" {
		_ = os.MkdirAll(filepath.Dir(f.path), 0o755)
		_ = os.WriteFile(f.path, []byte(f.body), 0o644)
	}
	return agents.Result{ExitCode: 0, Stdout: "wrote PRD"}, nil
}

const fixturePRD = `# Login e2e

## Overview
Add an end-to-end test for the login API.

## Tasks
### 1.1 Happy-path login test
Add a test asserting a valid credential returns 200 + token.

### 1.2 Invalid-credential test
Add a test asserting a bad password returns 401.
`

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"build an e2e test for the login API": "build-an-e2e-test-for-the-login-api",
		"  Trim & punctuation!! ":             "trim-punctuation",
		"":                                    "feature",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNextPRDPath_Sequences(t *testing.T) {
	dir := t.TempDir()
	// First PRD in an empty project is 0001.
	first := nextPRDPath(dir, "build login test")
	if base := filepath.Base(first); base != "0001-prd-build-login-test.md" {
		t.Fatalf("first PRD = %q, want 0001-prd-build-login-test.md", base)
	}
	// With an existing 0001 + 0003, the next is 0004 (max+1, never reuse).
	td := tasksDir(dir)
	_ = os.MkdirAll(td, 0o755)
	_ = os.WriteFile(filepath.Join(td, "0001-prd-a.md"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(td, "0003-prd-b.md"), nil, 0o644)
	if base := filepath.Base(nextPRDPath(dir, "next thing")); base != "0004-prd-next-thing.md" {
		t.Errorf("next PRD = %q, want 0004-prd-next-thing.md", base)
	}
}

func TestBuildPRDPrompt_Shape(t *testing.T) {
	p := buildPRDPrompt("build login e2e", "/proj/.samuel/tasks/0001-prd-x.md")
	for _, want := range []string{
		"/proj/.samuel/tasks/0001-prd-x.md", // exact target path
		"## Tasks",
		"### 1.1",
		"build login e2e", // the task
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	// Must instruct plan-only (no implementation yet).
	if !strings.Contains(strings.ToLower(p), "do not") {
		t.Errorf("prompt should forbid implementing in this phase")
	}
}

// generatePRD + initFromPRD are the two phases the prompt pipeline adds.
// Exercise them directly (the loop itself is covered by run start tests)
// so no real agent or loop runs here.
func TestGenerateAndInit_Pipeline(t *testing.T) {
	proj := setupProject(t) // writes samuel.toml
	prompt := "build an e2e test for the login API"
	prdPath := nextPRDPath(proj, prompt)

	fake := &fakePRDRunner{path: prdPath, body: fixturePRD}
	testAgentRunner = fake
	defer func() { testAgentRunner = nil }()

	if _, err := generatePRD(context.Background(), proj, "claude", prompt, prdPath, "host"); err != nil {
		t.Fatalf("generatePRD: %v", err)
	}
	if !fake.called {
		t.Fatal("agent runner was not invoked")
	}
	if _, err := os.Stat(prdPath); err != nil {
		t.Fatalf("PRD not written at %s: %v", prdPath, err)
	}

	cfg := prd.AutoConfig{AITool: "claude", Sandbox: "host", Methodology: "ralph"}
	p, err := initFromPRD(proj, prdPath, cfg)
	if err != nil {
		t.Fatalf("initFromPRD: %v", err)
	}
	if len(p.Tasks) != 2 {
		t.Fatalf("expected 2 tasks parsed, got %d", len(p.Tasks))
	}
	if _, err := os.Stat(prd.PRDPath(proj)); err != nil {
		t.Errorf("prd.toon not written: %v", err)
	}
}

func TestRunFromPrompt_RequiresInit(t *testing.T) {
	defer pinTestEnv(t)()
	dir := t.TempDir() // no samuel.toml
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	rootCmd.SetArgs([]string{"run", "build a login test", "--yes"})
	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("expected 'not initialized' error, got %v", err)
	}
}

func TestRunFromPrompt_DryRunWritesNothing(t *testing.T) {
	defer pinTestEnv(t)()
	proj := setupProject(t)
	if err := os.Chdir(proj); err != nil {
		t.Fatal(err)
	}
	rootCmd.SetArgs([]string{"run", "build a login test", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("dry-run run: %v", err)
	}
	// No PRD markdown and no prd.toon should be created on dry-run.
	if entries, _ := os.ReadDir(tasksDir(proj)); len(entries) != 0 {
		t.Errorf("dry-run wrote PRD files: %v", entries)
	}
	if _, err := os.Stat(prd.PRDPath(proj)); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote prd.toon (err=%v)", err)
	}
}
