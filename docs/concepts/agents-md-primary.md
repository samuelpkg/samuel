# AGENTS.md primary

`AGENTS.md` is canonical. Every other tool-specific file Samuel emits — `CLAUDE.md`, `.cursor/rules/*.mdc`, `.codex/<rel>/context.md`, `.gemini/AGENTS.md`, future entries — is downstream output of a translator plugin.

## Why one canonical file

If the framework writes to `CLAUDE.md` directly, then "Samuel" and "Claude Code" are coupled. The day someone wants to use Cursor or Codex or Aider or a tool that doesn't exist yet, the framework either grows another hard-coded path or forks. v1 had `CLAUDE.md` baked in and we hit exactly that wall.

`AGENTS.md` is also a [community convention](https://agents.md) for cross-tool context — it's not Samuel-specific. Picking the community name means Samuel-managed projects are still legible to tools that don't know what Samuel is.

## Why tool-specific files are a plugin concern (with one carve-out)

Same argument as the [plugin format](plugin-format.md): if the framework knows about every tool's file format, it can't *not* know about them. Keeping that knowledge out of core means:

- The framework's surface stays small (and testable for the agnostic invariant — see [Agnostic by design](agnostic-by-design.md)).
- A new tool that needs its own file can get support via a translator plugin, without a framework release.

In practice **most tools read `AGENTS.md` natively** (Codex, Aider, Cursor, Gemini, Cline), so no translation step is needed. The one exception is **Claude Code**, which reads `CLAUDE.md` — and because it's the *only* major assistant that doesn't read `AGENTS.md`, the trivial `AGENTS.md → CLAUDE.md` mirror is **built into core** (`internal/translator/claude`) rather than shipped as a plugin everyone must install. No translator plugins ship today; the `sync.after` hook remains the extension point if a future tool ever needs one (see [Cross-tool generation](../reference/cross-tool.md)).

## What "canonical" buys you

- **One file to edit.** Run `samuel sync`; every tool gets the same context.
- **One file to diff in PRs.** Reviewers see one source of truth, not five sibling files drifting out of sync.
- **One CI gate.** The ≤150-line gate runs on `AGENTS.md` only; downstream files are regenerable.
- **One template to override.** `.samuel/templates/AGENTS.md.tmpl` shadows the embedded default; everything downstream cascades.

See [RFD 0002](../rfd/0002.md) for the full decision, including the rejected alternatives (write all the files; write a manifest that other tools opt-in to; write nothing and have plugins do everything).
