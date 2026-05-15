# Plugin author guide

You're here because you want to ship a Samuel plugin. This page is the landing — pick the tier that fits your plugin and walk the rest in order.

## Pick a tier

| Tier | Build with | Ship as | Sandbox | Use when |
| --- | --- | --- | --- | --- |
| **skill** | Markdown + shell | `.tar.gz` blob on a GitHub release | host shell | Static prompts, conventions, snippets |
| **wasm** | TinyGo (Go subset) | `.wasm` blob, cosign-signed | wazero | Compute that needs to be cross-platform and trustworthy |
| **oci** | Any language, in a container | OCI image on GHCR | container + gRPC bridge | Native deps, language servers, GPUs |

Plus a fourth special case:

- **meta** — no executable; just a `samuel-plugin.toml` with `[requires]`. Used for starter packs like [samuel-starter](https://github.com/samuelpkg/samuel-starter).

## What every plugin needs

- A `samuel-plugin.toml` manifest (see [Manifest](manifest.md)).
- Source on GitHub. Skill-tier authors should prefer a subpath inside [`samuelpkg/skills`](#authoring-inside-samuelpkgskills); wasm/oci-tier plugins live in their own repo at `github.com/<owner>/samuel-<name>` (convention; not enforced).
- For wasm and oci: a release workflow that calls the reusable [`samuelpkg/samuel-plugin-release`](https://github.com/samuelpkg/samuel-plugin-release) action — handles cosign signing, GHCR push, tag-driven dispatch by tier. Skills hosted in the monorepo don't need their own workflow; the registry's `latest = "main"` resolves to the current `samuelpkg/skills` HEAD.
- A registry entry. Open a PR against [`samuelpkg/samuel-registry`](https://github.com/samuelpkg/samuel-registry)'s `index.toml`. The registry's `validate` workflow schema-checks the index, HEAD-checks the repo URL, and confirms the `latest` ref exists.

## Authoring inside `samuelpkg/skills`

[RFD 0012](../rfd/0012.md) makes [`samuelpkg/skills`](https://github.com/samuelpkg/skills) the canonical home for skill-tier plugins. The shape mirrors [`anthropics/skills`](https://github.com/anthropics/skills): one repo, one subdirectory per plugin.

```text
samuelpkg/skills/
├── my-skill/
│   ├── SKILL.md
│   ├── samuel-plugin.toml
│   └── (scripts, references, assets as needed)
├── other-skill/
│   └── ...
└── README.md
```

To add a new skill:

1. Fork `samuelpkg/skills` and create a new top-level directory matching your plugin's `name` (kebab-case).
2. Add `SKILL.md` and `samuel-plugin.toml`. The manifest's `kind` must be `"skill"`.
3. Open a PR. CODEOWNERS scopes review to the affected subpath.
4. Once merged, open a second PR against `samuelpkg/samuel-registry` adding:

   ```toml
   [[plugins]]
   name        = "my-skill"
   repo        = "github.com/samuelpkg/skills"
   subpath     = "my-skill"
   latest      = "main"
   upstream    = true
   kind        = "skill"
   description = "Short one-liner."
   ```

When is the monorepo wrong for you? Two cases: (a) your plugin needs versioned tagged releases (`v1.2.3`) — the monorepo's tag namespace is shared, so a versioned skill belongs in its own repo; (b) your plugin is wasm or oci tier — those keep the per-repo signing identity boundary until the follow-up RFD lands.

## Quickest path: scaffold a skill

```bash
samuel install samuel-create-skill
samuel run create-skill --name samuel-my-thing --kind skill
cd samuel-my-thing
$EDITOR SKILL.md
```

This builds:

```text
samuel-my-thing/
├── samuel-plugin.toml
├── SKILL.md
├── scripts/        (optional)
├── references/     (optional)
├── README.md
├── LICENSE         (MIT)
└── .github/
    └── workflows/
        └── release.yml   # calls samuelpkg/samuel-plugin-release@v1
```

Tag `v0.1.0` and push — the workflow signs the tarball, uploads it as a release asset, and your plugin is installable via `samuel install <user>/samuel-my-thing` even before the registry merges your PR.

## Where to read more

- [Manifest](manifest.md) — full `samuel-plugin.toml` schema.
- [Hooks](hooks.md) — every hook point and its payload.
- [Capabilities](capabilities.md) — risky vs safe-default; how install-time prompts work.
- [TinyGo + WASM](tinygo-wasm.md) — building the middle tier.
- [OCI + gRPC](oci-grpc.md) — building the heavy tier.
- [Signing](signing.md) — the Sigstore policy and `--allow-unsigned` for local dev.
