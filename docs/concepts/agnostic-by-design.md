# Agnostic by design

"Agnostic" here is a CI invariant, not a marketing word. **No code path inside the Samuel framework writes to a tool-specific path.** No `CLAUDE.md`, no `.claude/`, no `~/.claude/`, no `.cursor/`, no `.codex/`. The framework writes `AGENTS.md`, `samuel.toml`, `samuel.lock`, and files under `.samuel/`. That's it.

## The invariant

There is an automated check (`.github/workflows/agnostic-check.yml`) that runs on every PR. It:

1. Runs `samuel init <tmpdir>` in a clean directory.
2. Runs `samuel sync` and a few `samuel install` flows.
3. Walks the resulting tree and `$HOME` looking for any path matching `**/CLAUDE.md`, `**/.claude/**`, `**/.cursor/**`, `**/.codex/**`.
4. Fails the build if it finds one.

The check is also baked into the v2.0 test suite (`internal/sync/agnostic_test.go`). Either failure mode blocks merge.

## What counts as a leak

- Code in `internal/` that opens a file whose path contains a tool name.
- A built-in skill (`~/.samuel/builtins/`) that writes one.
- A template under `template/` that emits one when rendered.

What doesn't count: a plugin you installed, because plugins are external code with declared capabilities. If a translator plugin writes `.cursor/rules/`, that's its job — its manifest declares `filesystem.write:/workspace/.cursor/**` and the user granted it on install.

> One scoped exception to the invariant lives in core: the `AGENTS.md → CLAUDE.md` mirror (`internal/translator/claude`), because Claude Code is the only major assistant that doesn't read `AGENTS.md` natively. The agnostic check allowlists exactly this path; everything else still fails the build. See [AGENTS.md](../core/agents-md.md#claude-translator).

## How the translator mechanism solves it

The framework emits `AGENTS.md` once. A translator plugin hooks `sync.after` and mirrors it into whatever shape its target tool needs — a one-trick WASM module with narrow capabilities, knowing nothing about other plugins or Samuel's internals beyond the authorised `samuel.api` host calls. For example, a future Cursor translator would read each `AGENTS.md` and write `.cursor/rules/*.mdc`.

No translator plugins ship today: most tools (Codex, Aider, Cursor, Gemini, Cline) read `AGENTS.md` natively, and Claude's mirror is the built-in carve-out above. The hook exists for the tool that doesn't fit either case. See [Cross-tool generation](../reference/cross-tool.md).

## Why this matters in practice

The framework lives a long time. Tools come and go — Cursor, Aider, Continue, Codex, Gemini Code, the next thing. If the framework knows about specific tools, it acquires permanent debt every time it adds one and breaks when it removes one. If the framework only knows about `AGENTS.md`, every tool integration is a self-contained plugin that ships, ages, and gets retired on its own clock without touching the core. See [RFD 0002](../rfd/0002.md) and [RFD 0009](../rfd/0008.md) (the `.claude/`-agnostic enforcement).
