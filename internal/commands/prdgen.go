package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/samuelpkg/samuel/internal/agents"
	"github.com/samuelpkg/samuel/internal/sandbox"
)

// testAgentRunner, when non-nil, replaces the production sandbox runner
// for the one-shot PRD-generation agent call. Tests set it to inject a
// fake that writes a fixture PRD without spawning a real agent. Mirrors
// the testOciEngine / testPrompt seams in plugins.go.
var testAgentRunner agents.CommandRunner

func agentRunner(cwd string) agents.CommandRunner {
	if testAgentRunner != nil {
		return testAgentRunner
	}
	return sandbox.New(cwd)
}

// tasksDir is <cwd>/.samuel/tasks, where markdown PRDs live.
func tasksDir(cwd string) string { return filepath.Join(cwd, ".samuel", "tasks") }

var prdSeqRE = regexp.MustCompile(`^(\d{4})-prd-`)

// nextPRDPath returns the path for a fresh markdown PRD,
// .samuel/tasks/NNNN-prd-<slug>.md, where NNNN is one past the highest
// existing PRD sequence (0001 when none exist). Re-runs never overwrite
// a prior PRD.
func nextPRDPath(cwd, prompt string) string {
	dir := tasksDir(cwd)
	maxSeq := 0
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if m := prdSeqRE.FindStringSubmatch(e.Name()); m != nil {
				n := 0
				_, _ = fmt.Sscanf(m[1], "%d", &n)
				if n > maxSeq {
					maxSeq = n
				}
			}
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%04d-prd-%s.md", maxSeq+1, slugify(prompt)))
}

var nonSlugRE = regexp.MustCompile(`[^a-z0-9]+`)

// slugify reduces a freeform prompt to a filesystem-safe slug.
func slugify(s string) string {
	s = nonSlugRE.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-")
	s = strings.Trim(s, "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	if s == "" {
		s = "feature"
	}
	return s
}

// buildPRDPrompt returns the built-in, tool-agnostic instruction that
// asks the agent to turn a freeform task into a Markdown PRD with an
// inline, parseable task breakdown. The "## Tasks" + "### N.M Title"
// shape matches what prd.ConvertMarkdownToPRD reads, so the result feeds
// straight into the loop. The agent must plan only — not implement.
func buildPRDPrompt(task, prdPath string) string {
	return fmt.Sprintf(`You are operating inside Samuel's autonomous-loop bootstrap. Right now your ONLY job is to PLAN — do not implement anything.

Task to plan:
%s

Write a Product Requirements Document as Markdown to this exact path:
%s

The PRD MUST contain, in order:
1. A top-level "# <title>" line.
2. A "## Overview" paragraph stating the goal in plain language and the definition of done.
3. A "## Tasks" section that breaks the work into the smallest sensible, independently testable steps. Format EVERY task as a level-3 heading followed by a short description:

   ### 1.1 <short imperative title>
   One or two sentences: what to do and how to verify it.

   ### 1.2 <next task>
   ...

   Number sequentially (1.1, 1.2, 1.3, ...). Aim for 2-8 tasks. Each task should be completable in one focused iteration and carry its own test or verification step.

Hard rules:
- Write ONLY that one file. Do not modify source files, run builds, or implement anything yet.
- Keep the "### N.M" heading format exactly — it is parsed mechanically to seed the task queue.
- Prefer concrete, verifiable steps ("add a test asserting X") over vague ones.

After writing the file, stop.`, strings.TrimSpace(task), prdPath)
}

// generatePRD runs a single agent invocation to write the Markdown PRD
// at prdPath from the freeform task. The caller validates the resulting
// file and its task count afterward.
func generatePRD(ctx context.Context, cwd, aiTool, task, prdPath, sandboxMode string) (agents.Result, error) {
	adapter, ok := agents.Get(aiTool)
	if !ok {
		return agents.Result{}, fmt.Errorf("unknown agent %q", aiTool)
	}
	return adapter.Invoke(ctx, agents.Options{
		ProjectDir:    cwd,
		PromptContent: buildPRDPrompt(task, prdPath),
		Sandbox:       sandboxMode,
		CommandRunner: agentRunner(cwd),
	})
}
