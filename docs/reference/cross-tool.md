# Cross-tool generation

Samuel writes one canonical file (`AGENTS.md`). Most coding assistants read it natively, so there's nothing else to do. The lone exception is Claude Code, which reads `CLAUDE.md` instead — and that mirror is **built into core**, so it just works with no plugin to install.

## What you get out of the box

| Tool | How it reads project context | What Samuel does |
| --- | --- | --- |
| Codex, Aider, Cursor, Gemini, Cline, … | Reads `AGENTS.md` natively | Nothing extra — `samuel sync` already wrote it |
| Claude Code | Reads `CLAUDE.md` | Built-in carve-out mirrors `AGENTS.md → CLAUDE.md` on every `samuel init` / `samuel sync` |

The Claude mirror lives in core (`internal/translator/claude`) and runs automatically. See [AGENTS.md](../core/agents-md.md#claude-translator) for the opt-out.

## Why only Claude is special-cased

Samuel is [agnostic by design](../concepts/agnostic-by-design.md): the framework emits `AGENTS.md` and nothing tool-specific. The one scoped exception is the `AGENTS.md → CLAUDE.md` mirror, because Claude Code is the only major assistant that doesn't read `AGENTS.md` natively — requiring every user to install a plugin just to get a `CLAUDE.md` was friction without payoff.

Every other major tool reads `AGENTS.md` directly, so no translation step is needed for them. (Earlier v2 previews shipped this mirror, plus an experimental Codex one, as separate WASM plugins; those repos are archived — the Claude mirror moved into core in v2.0.0-rc.4, and the Codex one was redundant since Codex reads `AGENTS.md` natively.)

## Extension point: translator plugins

If a *future* tool appears that needs a tool-specific file **and** doesn't read `AGENTS.md` natively, the translator-plugin hook is the place to add it — no framework changes required.

1. Build a WASM plugin (see [TinyGo + WASM](../plugin-authors/tinygo-wasm.md)).
2. Declare:

   ```toml
   [hooks]
   "sync.after" = "render"

   [capabilities]
   filesystem = [
     { read  = "/workspace/**/AGENTS.md" },
     { write = "/workspace/<your tool's path>/**" },
   ]
   ```

3. In the `render` function, walk the `sync.after` payload (`FilesWritten`), transform each `AGENTS.md`, and call `samuel.fs_write` for each target.
4. Release via the `samuelpkg/samuel-plugin-release` workflow.
5. Open a PR against `samuelpkg/samuel-registry`'s `index.toml`.

### How the hook fires

The `sync.after` hook runs **after** the framework has finished writing `AGENTS.md`, once, with the list of files written. Translators are stateless and idempotent — re-running with the same input produces the same output — and never read `samuel.toml` directly; the framework hands them everything in the payload. `samuel uninstall` replays the mutation log to remove a translator's files.
