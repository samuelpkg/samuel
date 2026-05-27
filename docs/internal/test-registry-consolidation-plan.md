# Test-registry & test-fixture consolidation plan

> **Status:** Plan, not RFD. Companion to [RFD 0013](../rfd/0013.md).
> Author: ar4mirez. Date: 2026-05-15.

## TL;DR

The user's instinct after RFD 0012's success was: do the same thing for
the test registry and test plugins. The honest answer is **the
RFD 0012 monorepo pattern doesn't apply cleanly here**. Four of the
eight fixtures test repo-level behaviors that subpath fetches can't
exercise; three more are explicitly carved out by RFD 0012 §3
("non-negotiable"). The right consolidation is **not** a monorepo —
it's a *reproducible publication pipeline* (RFD 0013) that treats the
framework tree's [`samuel-test-registry/fixtures/`](https://github.com/samuelpkg/samuel-test-registry/tree/main/fixtures/)
as the single source of truth and the per-repo published artifacts as
generated outputs.

This document walks through why, fixture by fixture, and what
"consolidation" means here in practice.

## What "consolidation" looked like for the production registry

[RFD 0012](../rfd/0012.md) consolidated 70 first-party
`samuelpkg/samuel-*` skill repos into subpaths of
`samuelpkg/skills`. The protocol path that made it work is in
[`internal/plugin/source/source.go`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/source/source.go):
the fetcher honors `req.Subpath` on both git-clone and file://
transports, so a registry entry can say `repo = "github.com/samuelpkg/skills",
subpath = "<name>", latest = "main"` and the install pipeline pulls
only the relevant subtree at the requested ref.

That works for skills because the only thing being tested at install
time is "is the right tree on disk?" — which is exactly what
subpath-scoping produces.

## Why test fixtures are different

Each fixture in `samuel-test-registry/fixtures/` exists to exercise a
specific behavior in the install pipeline. The behavior under test
constrains the publication shape.

| Fixture | What it tests | Why subpath doesn't fit |
|---|---|---|
| `samuel-test-skill-basic` | Happy-path install + manifest + lockfile | OK — could in principle migrate. But moving it alone provides no consolidation win. |
| `samuel-test-skill-tagged-v` | rc.6: registry says `1.0.0`, repo tags `v1.0.0` | The `v`-prefix fallback in [`source.go:170-180`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/source/source.go) runs on **repo tags**, not subpath. A monorepo's tags would apply to the whole tree, not one subpath. |
| `samuel-test-skill-tagged-bare` | rc.6 fallback: registry says `1.0.0`, repo tags `1.0.0` | Same as above. Plus this fixture exists *specifically* because the repo's only tag is bare-semver — incompatible with a monorepo where some siblings are tagged `vX.Y.Z`. |
| `samuel-test-skill-with-git` | rc.9: `.git/` is stripped on install | Tests `fetchGit`'s post-clone cleanup at [`source.go:200`](https://github.com/samuelpkg/samuel/blob/main/internal/plugin/source/source.go). Subpath fetch goes through a different code path (the clone happens once, then the subpath is selected from the cloned tree). The bug being protected against can't be exercised. |
| `samuel-test-skill-updatable` | 1.0.0 → 1.1.0 upgrade path | Requires two tagged commits on the same repo. A monorepo's tags can't isolate a single subpath's version history — tagging `vX.Y.Z` on the monorepo implies "every subpath is at vX.Y.Z," which breaks the other fixtures' tag-shape contracts. |
| `samuel-test-skill-signed` | PRD 0008: signed bundle, matching OIDC | **RFD 0012 §3 non-negotiable.** Cosign identity is keyed to the workflow path; consolidating into one repo would flatten the trust boundary the test is built to verify. |
| `samuel-test-skill-unsigned` | PRD 0008: fail-closed without `--allow-unsigned` | Same as above (the "no bundle" case must coexist alongside "real bundle" with no contamination between identity assertions). |
| `samuel-test-skill-wrong-identity` | PRD 0008: real bundle, identity outside allowlist | Lives in `samuelpkg-fixtures` (a *separate org*) specifically so the cosign OIDC subject doesn't match the default allowlist. Putting it inside a `samuelpkg/*` monorepo defeats the test. |

## What this means in practice

**4 of 8 cannot migrate** (tagged-v, tagged-bare, with-git, updatable).
The bugs being protected against literally cannot be expressed through
a subpath fetch.

**3 of 8 must not migrate** (signed, unsigned, wrong-identity) per
RFD 0012 §3. The whole point of these fixtures is per-repo identity.

**1 of 8 could migrate** (basic). But moving it alone provides zero
consolidation win and would just split the fixture set across two
hosting models.

The publication model — one repo per fixture — is therefore correct
*as a published shape*. The pain the user is solving for ("we just
consolidated 70 repos to fix the sprawl problem") is real for
production skills (community contributors fan out across repos,
N-way CI, etc.) but is **not** the right model for test fixtures.

## Where the actual pain lives

Walking through the [`samuel-test-registry/README.md`](https://github.com/samuelpkg/samuel-test-registry/blob/main/README.md)
publication recipe with fresh eyes, the pain points are:

1. **Publication is undocumented past the README's bash recipe.** The
   recipe lives outside `make` or any tool the framework's CI knows
   about. Reviewers can't easily verify it ran correctly.
2. **The recipe is mutate-as-you-go.** Each fixture needs slightly
   different treatment (`tagged-bare` needs a force-retag,
   `updatable` needs two tagged commits, `signed` needs the workflow
   wired up). The bash recipe captures this in comments, not in code.
3. **Failures are silent.** If a fixture isn't published, the live
   tier *skips* — it doesn't fail. That's how three fixtures have
   been missing since PRD 0008 shipped without surfacing anywhere.
4. **The single source of truth (`samuel-test-registry/fixtures/`) is
   only loosely connected to the published artifacts.** A drift —
   manifest schema bump, capability rename, etc. — wouldn't fail any
   PR check that confirmed the published repos match the framework
   tree.

These pain points have the same shape as "70 repos with manually-edited
boilerplate" had for prod skills, but the *fix* is different. For
prod skills, fix = consolidate the artifacts. For test fixtures,
fix = scriptify the publish path so the artifact-per-repo shape
stays cheap to maintain.

## Recommendation — what to actually do

### 1. Build [RFD 0013](../rfd/0013.md)'s `scripts/publish-test-fixtures/` tool

RFD 0013 already specs this. Recap:

- `plan.toml` declares each fixture (org, source path, tag, sign).
- The tool is idempotent: re-running with no `plan.toml` changes makes
  zero network writes.
- The tool handles the special cases the bash recipe currently
  captures in comments (force-retag for `tagged-bare`, two-commit
  history for `updatable`, sign-workflow wire-up for the three
  signing fixtures).
- `--dry-run` for the publish step. `--update-index` for the
  registry-side bundle-URL rewrite.

Once this lands, "create a new fixture" becomes: add a block to
`plan.toml`, drop content under `samuel-test-registry/fixtures/<name>/`,
run the tool.

### 2. Add a PR-time drift check

A short script (or workflow) that runs on PRs touching
`samuel-test-registry/fixtures/**`: walk each fixture dir, compare its
`SKILL.md` + `samuel-plugin.toml` digests against the latest tag's
content in the corresponding published repo, fail if any drift. This
makes the "framework tree → published repo" link enforceable rather
than aspirational.

Cost: ~50 lines of bash + `gh release download`. Worth it for the
guarantee that what reviewers see in the framework tree is what the
nightly tests actually exercise.

### 3. Retire the README publish recipe

Once (1) and (2) are in, the
[`samuel-test-registry/README.md`](https://github.com/samuelpkg/samuel-test-registry/blob/main/README.md)
"Publishing" section becomes:

```markdown
## Publishing

Run `make publish-fixtures` (which delegates to
`scripts/publish-test-fixtures`). The matrix of what gets published
lives in `scripts/publish-test-fixtures/plan.toml`.
```

The 80-line bash recipe was the original source of truth for "how
fixtures get on GitHub" — making it inert content cleans up a real
trip-hazard.

### 4. Don't migrate test fixtures to a monorepo

Explicit non-goal. The reasons are in the table above; this is
codified in RFD 0012 §3 for the signing tier and follows from the
test design for the others. If a future change makes one of these
fixtures behave differently (e.g. the `with-git` rc.9 bug becomes
provably impossible to regress against), revisit per-fixture — don't
fold the whole set in one go.

## What about the test-registry index itself?

`samuel-test-registry/index.toml` is the framework-internal source of
truth for the public
`github.com/samuelpkg/samuel-test-registry/index.toml`. The relationship
is the same as `samuel-test-registry/fixtures/` → published fixture
repos: source-of-truth in the framework tree, published artifact on
GitHub, manual sync today.

This too can be folded into the `publish-test-fixtures` tool: when
`plan.toml` changes (new fixture, version bump), the tool also updates
the published `samuel-test-registry/index.toml`. That collapses the
two manual sync paths into one tool.

## Scope and effort

Estimate: **1–2 engineer-days total**, broken down as:

- 4–6h: `scripts/publish-test-fixtures/main.go` (Go tool, similar
  shape to `scripts/migrate-v1-skills/main.go`; the `plan.toml`
  walker + `gh repo create` / `git tag` / workflow-emit are
  mechanical).
- 1h: `plan.toml` matrix for the 8 fixtures.
- 1–2h: PR-time drift check script + GitHub Actions workflow.
- 0.5h: Update `samuel-test-registry/README.md` to point at the tool.
- 2–3h: Create the three missing fixture repos (one of which requires
  spinning up `samuelpkg-fixtures` org first).
- 0.5h: Flip `SAMUEL_LIVE_VERIFY_FIXTURES=1` in the nightly job.

Lands as part of the v2.4 cycle alongside RFD 0012 and RFD 0013.

## Decision

**Adopt the publish-fixtures generator + drift check; do not migrate
test fixtures to a monorepo.** The consolidation framing the user
asked for is the right instinct — the artifact-per-repo shape *does*
have maintenance pain — but the right collapse point is the
publication pipeline, not the published shape.
