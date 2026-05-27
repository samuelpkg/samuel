# CLI reference

Every command is a Cobra subcommand of `samuel`. Every command supports `--json` for machine-readable output; the envelope is `{ok, data, error}`.

## Global flags

| Flag | Type | Description |
| --- | --- | --- |
| `--json` | bool | Emit JSON envelope to stdout; human-readable output to stderr. |
| `--no-color` | bool | Disable ANSI colour. |
| `--config <path>` | string | Override `samuel.toml` path. |
| `-h, --help` | bool | Show command help. |

## `samuel version`

Show the CLI version, commit, build time, and Go version.

```text
Use:   samuel version
Short: Show CLI version information
```

No flags beyond the global set.

### JSON output

```json
{
  "ok": true,
  "data": {
    "version": "v2.0.0",
    "commit": "abcd123",
    "built": "2026-05-13T10:00:00Z",
    "go": "go1.22.0"
  }
}
```

## `samuel init [project-name]`

Initialise Samuel in the current directory (or `project-name` if given). Writes `samuel.toml`, creates `.samuel/{tasks,builtins,plugins}/`, installs built-in skills, and renders the root `AGENTS.md`.

```text
Use:   samuel init [project-name]
Short: Initialize Samuel in a project
```

| Flag | Description |
| --- | --- |
| `--force` | Re-initialise even if `samuel.toml` already exists. |
| `--minimal` | Skip the default starter plugins. |
| `--yes` | Auto-grant requested capabilities. |
| `--non-interactive` | Fail-closed on prompts (CI use). |

Refuses to run inside the Samuel source repo. Smart bare invocation: already-initialised projects print status and exit 0.

## `samuel doctor`

Check framework + plugin health. Per-plugin pass/fail rendering with summary counts. Suggests translator plugins for assistants found on `PATH`. Detects unmanaged v1 `~/.claude/skills/` content.

```text
Use:   samuel doctor
Short: Check framework + plugin health
```

| Flag | Description |
| --- | --- |
| `--fix` | Re-install plugins whose `Check` reports unhealthy. |

## `samuel sync`

Regenerate per-folder `AGENTS.md`. Walks the project tree, writes one per directory matching `[sync.include]`.

```text
Use:   samuel sync
Short: Regenerate per-folder AGENTS.md
```

| Flag | Description |
| --- | --- |
| `--dry-run` | Print rendered output without writing. |
| `--force` | Overwrite user-customised sections. |
| `--max-depth <n>` | Cap tree walk depth. |

## `samuel install [plugin][@version-range]`

Resolve, fetch, verify, and install a plugin. Bare invocation lists installed plugins and points to `samuel search`.

```text
Use:   samuel install [plugin][@version-range]
Short: Install a plugin
```

| Flag | Description |
| --- | --- |
| `--yes` | Auto-grant requested capabilities. |
| `--allow-unsigned` | Bypass cryptographic signature verification. Use for local plugin development or when installing from a registry whose `signature_bundle` is not yet published. The install line records `Reason: --allow-unsigned` in the lockfile for audit. Note: in v2.1+ this flag now overrides real sigstore-go verification, not a stub. |
| `--allow-prerelease` | Allow prerelease versions during resolution. |
| `--force` | Force reinstall even when already installed. |
| `--dry-run` | Resolve + verify but do not write. |
| `--non-interactive` | Fail-closed on prompts (CI use). |
| `--verbose` | Verbose resolver + fetch logs. |

## `samuel uninstall <plugin>`

Reverse a plugin's mutation log and remove its files.

```text
Use:   samuel uninstall <plugin>
Short: Uninstall a plugin
```

## `samuel ls [plugin]`

List installed plugins. With `--all`, lists everything in the registry the framework can resolve.

```text
Use:   samuel ls [plugin]
Short: List installed plugins
```

| Flag | Description |
| --- | --- |
| `--all` | Include available-but-not-installed plugins. |
| `--type <kind>` | Filter by tier: `skill`, `wasm`, `oci`, `meta`. |

## `samuel search <query>`

Search the registry (cached at `~/.samuel/cache/registries/`, 24h TTL).

```text
Use:   samuel search <query>
Short: Search the plugin registry
```

## `samuel info <plugin>`

Show full manifest detail for a plugin (capabilities, hooks, version range, source).

```text
Use:   samuel info <plugin>
Short: Show plugin manifest detail
```

## `samuel update [plugin]`

Refresh registry caches and update plugins. Without arguments and without `--all`, reports available updates without applying them. With a plugin name, an explicit `--all`, or `--agents`, performs writes.

```text
Use:   samuel update [plugin]
Short: Refresh registry / update plugins
```

| Flag | Description |
| --- | --- |
| `--all` | Update every plugin to its latest compatible version. |
| `--agents` | Re-pin each registered agent's default container image digest in `samuel.lock` (PRD 0010 §Functional 7.7). Disjoint from per-plugin update — runs alone, does not touch `[[plugins]]` entries. |
| `--allow-unsigned` | Skip signature verification (matches `samuel install`). Honors the `SAMUEL_VERIFY_ALLOW_UNSIGNED` env hook. |
| `--allow-prerelease` | Allow prerelease versions during resolution. |
| `--non-interactive` | Fail-closed on prompts (CI use). |
| `--dry-run` | Resolve + verify but do not write. |

## `samuel run`

The methodology runner. Bare `samuel run` is a dispatcher — most flags live on the subcommands below. `samuel auto` is a permanent alias for `samuel run start`.

### `samuel run "<task>"` (one-shot from a prompt)

Pass a freeform task as the positional argument and Samuel does the whole pipeline in one command: it asks the agent to write a PRD (`.samuel/tasks/NNNN-prd-<slug>.md`), breaks it into tasks, converts them into `prd.toon`, then — after a confirmation, unless `--yes` — runs the Ralph loop.

```bash
samuel run "build an e2e test for the login API"
samuel run "add pagination to the users endpoint" --yes      # unattended
samuel run "refactor the auth middleware" --dry-run           # show the PRD-gen prompt only
```

A positional argument that is **not** a known methodology (`ralph`/`rw`) is treated as a task prompt; `samuel run` (no args) and `samuel run ralph` keep their existing behaviour.

| Flag | Default | Description |
| --- | --- | --- |
| `--ai-tool <name>` | `claude` | Agent adapter: `claude`, `codex`, `copilot`, `gemini`, `kiro`. |
| `--sandbox <mode>` | `host` | `host` or `oci`. |
| `--max-iterations <n>` | `50` | Maximum loop iterations. |
| `--iterations <n>` | – | Override max iterations for this run. |
| `-y`, `--yes` | `false` | Skip the confirmation before the loop starts (fully unattended). |
| `--dry-run` | `false` | Print the PRD-generation prompt + planned path, then stop. No agent call, no writes. |

If the generated PRD has no recognised `### N.M` task headings, Samuel stops and points you at `samuel run init --prd <path>` — the markdown is preserved for editing.

### `samuel run init`

Initialise `.samuel/run/` and convert a PRD if provided.

| Flag | Default | Description |
| --- | --- | --- |
| `--prd <path>` | – | Path to PRD markdown to convert into `prd.toon`. |
| `--ai-tool <name>` | `claude` | Agent adapter: `claude`, `codex`, `copilot`, `gemini`, `kiro`. |
| `--max-iterations <n>` | `50` | Maximum loop iterations. |
| `--sandbox <mode>` | `host` | `host` (v2.3 default), `oci`. Flips to `oci` in v2.4 after soak. |
| `--sandbox-image <ref>` | – | Container image when `--sandbox=oci`. Defaults to the adapter's `DefaultImage`. |
| `--methodology <name>` | `ralph` | Methodology to run. |

### `samuel run start`

Begin or resume the autonomous loop.

| Flag | Default | Description |
| --- | --- | --- |
| `--iterations <n>` | `0` | Override `max_iterations` for this run (`0` = use config). |
| `-y`, `--yes` | `false` | Skip confirmation prompt. |
| `--dry-run` | `false` | Render prompt + invoke adapter in dry-run mode. |
| `--profile` | `false` | Emit `[hooks.timing]` entries to `progress.md`. |
| `--discover-only` | `false` | Run discovery iterations only — requires that `samuel run pilot` initialised the run first. |

### `samuel run pilot`

Initialise pilot mode and start (discovery-aware loop).

| Flag | Default | Description |
| --- | --- | --- |
| `--focus <area>` | – | Focus area: `testing`, `docs`, `security`, `performance`, `refactoring`. |
| `--discover-interval <n>` | `5` | Iterations between discovery passes. |
| `--max-discovery-tasks <n>` | `10` | Max tasks generated per discovery iteration. |

### `samuel run status`

Show loop status.

| Flag | Default | Description |
| --- | --- | --- |
| `--tail <n>` | `0` | Show last N entries from `progress.md` (`0` = full summary only). |

### `samuel run convert <prd-path>`

Convert a markdown PRD to `prd.toon`.

### `samuel run tasks`

List every task.

| Flag | Description |
| --- | --- |
| `--status <state>` | Filter by `pending`, `in-progress`, `done`, `skipped`, or `blocked`. |

### `samuel run done <task-id>`

Mark a task complete.

| Flag | Description |
| --- | --- |
| `--commit-sha <sha>` | Commit SHA associated with the completion. |
| `--iteration <n>` | Iteration number that completed this task. |

### `samuel run skip <task-id>`

Mark a task skipped.

| Flag | Description |
| --- | --- |
| `--reason <text>` | Required — explanation surfaced in `progress.md`. |

### `samuel run reset <task-id>`

Reset a task to `pending`.

### `samuel run enqueue <title>`

Add a task with auto-generated id.

| Flag | Default | Description |
| --- | --- | --- |
| `--priority <level>` | `medium` | Priority: `low`, `medium`, `high`. |
| `--complexity <level>` | `medium` | Complexity: `simple`, `medium`, `complex`. |
| `--source <origin>` | `manual` | Source: `manual`, `prd`, `pilot-discovery`. |

### `samuel run task add <task-id> <title>`

Add a task with explicit id (for CI / scripts where deterministic ids matter). Same flags as `samuel run enqueue`.

## `samuel policy`

Manage the OCI tier's network-policy consent store (PRD 0010).
Consents live at `~/.samuel/policy/network.toml`; every decision is
recorded in `~/.samuel/policy/audit.log`.

### `samuel policy list`

List recorded `(plugin, host, decision)` tuples.

| Flag | Description |
| --- | --- |
| `--json` | Machine-readable envelope. |

### `samuel policy reset`

Clear consents. Without `--plugin`, every recorded consent is removed
(requires `--yes` confirmation). With `--plugin <name>`, only that
plugin's consents are cleared.

| Flag | Description |
| --- | --- |
| `--plugin <name>` | Scope reset to a single plugin. |
| `--yes` | Skip the confirmation prompt. |

### `samuel policy prompt`

Print the most recent decisions so an operator can verify what a
plugin asked for (CI debug aid).

### `samuel policy preauth`

Inject a consent without prompting. Used by CI flows that pre-allowlist
hosts.

| Flag | Description |
| --- | --- |
| `--plugin <name>` | Plugin name (required). |
| `--host <host>` | Host pattern (required). |
| `--allow` | Pre-allow the pair. |
| `--deny` | Pre-deny the pair. |

## `samuel plugin`

Plugin authoring + registry administration. Consumed by `samuelpkg/samuel-plugin-release`.

### `samuel plugin validate <path>`

Validate a `samuel-plugin.toml` manifest or a `samuel-registry` `index.toml`.

| Flag | Description |
| --- | --- |
| `--registry <path>` | Treat the argument as a registry index instead of a manifest. |

### `samuel plugin info <path>`

Print a single manifest field.

| Flag | Description |
| --- | --- |
| `--name` | Print `plugin.name`. |
| `--kind` | Print `plugin.kind`. |
| `--version` | Print `plugin.version`. |

## Environment variables

Every variable the binary reads, with the file that owns the read.

| Variable | Effect | Read at |
| --- | --- | --- |
| `SAMUEL_RUNTIME` | Override container-runtime detection: `podman`, `podman-root`, `docker`. Defaults to rootless Podman → root Podman → Docker. | [`internal/plugin/oci/runtime.go`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/oci/runtime.go) |
| `SAMUEL_POLICY` | OCI sandbox network-policy auto-resolve mode for the userspace proxy: `interactive` (default), `deny-all`, `allow-once`, `allow-all`. CI flows use `deny-all` + `samuel policy preauth`. | [`internal/plugin/oci/policy/session/session.go`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/oci/policy/session/session.go) |
| `SAMUEL_VERIFY_ALLOW_UNSIGNED` | Truthy (`1`, `true`, `yes`) is equivalent to passing `--allow-unsigned` to every `samuel install` / `samuel update`. CI escape hatch. | [`internal/commands/plugins.go`](https://github.com/samuelpkg/samuel/blob/main/internal/commands/plugins.go) |
| `SAMUEL_VERIFY_STUB` | Set to `1` to swap the production sigstore-go verifier for the test-mode stub. Doctor advisories reflect which is active. | [`internal/plugin/verify/verify.go`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/verify/verify.go) |
| `SAMUEL_LIVE_WASM_PLUGIN` | Set to `1` to enable the live wasm-reference e2e tier (gated until the reference plugin is published). | [`e2e/live/wasm_live_test.go`](https://github.com/samuelpkg/samuel/blob/main/e2e/live/wasm_live_test.go) |
| `SAMUEL_LIVE_OCI_PLUGIN` | Set to `1` to enable the live OCI-reference e2e tier. | [`e2e/live/oci_live_test.go`](https://github.com/samuelpkg/samuel/blob/main/e2e/live/oci_live_test.go) |
| `SAMUEL_LIVE_VERIFY_FIXTURES` | Set to `1` to enable the live signing-verify tier once the three fixture repos exist (RFD 0013). | [`e2e/live/verify_live_test.go`](https://github.com/samuelpkg/samuel/blob/main/e2e/live/verify_live_test.go) |
| `SAMUEL_LIVE_REGISTRY_URL` | Live-test override for the registry index URL. Empty falls back to the upstream `samuel-registry` default. | [`e2e/live/main_test.go`](https://github.com/samuelpkg/samuel/blob/main/e2e/live/main_test.go) |
| `SAMUEL_BENCH_NETWORK` | Set to `1` to enable verify-package network benchmarks. | [`internal/plugin/verify/verify_bench_test.go`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/verify/verify_bench_test.go) |

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success. |
| `1` | Generic error (see `--json.error.message`). |
| `2` | Validation error (config, manifest, args). |
| `3` | Capability denied. |
| `4` | Signature verification failed. |
| `5` | Lock contention (another `samuel` process holds the project lock). |

Structured errors carry an `error.code` (`SAM-XXX-NNN`) and `error.docs_url` pointing back to the relevant docs page.
