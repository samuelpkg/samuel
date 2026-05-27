#!/usr/bin/env bash
# Samuel v2 release checklist runner.
#
# Runs every preflight gate before a tag is cut. Does NOT mutate
# state — no tag, no push, no force-push. Reports green / red and
# exits non-zero on any failure.
#
# Usage:
#   scripts/release-checklist.sh                       # auto-detect version
#   scripts/release-checklist.sh --version v2.4.0-rc.1
#
# Version resolution: `--version <tag>` if given, else the newest
# released section in CHANGELOG.md (the first `## [v...]` heading).
#
# After this exits 0, the operator runs (manually):
#   git tag -a <version> -m "<version>"
#   git push origin <version>
# and goreleaser publishes the signed artifacts.

set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

VERSION=""
if [ "${1:-}" = "--version" ]; then
    VERSION="${2:-}"
fi
if [ -z "$VERSION" ]; then
    VERSION="$(grep -oE '^## \[v[0-9][^]]*\]' CHANGELOG.md | head -1 | sed -E 's/^## \[(v[^]]*)\]/\1/')"
fi
if [ -z "$VERSION" ]; then
    echo "could not resolve a version — pass --version vX.Y.Z[-rc.N]" >&2
    exit 2
fi

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

ok()    { printf "${GREEN}OK${NC}    %s\n" "$1"; }
fail()  { printf "${RED}FAIL${NC}  %s\n" "$1"; FAILURES=$((FAILURES + 1)); }
warn()  { printf "${YELLOW}WARN${NC}  %s\n" "$1"; }
step()  { printf "\n${YELLOW}==>${NC} %s\n" "$1"; }

FAILURES=0

step "Working tree is clean"
if [ -z "$(git status --porcelain)" ]; then
    ok "no uncommitted changes"
else
    fail "uncommitted changes present"
    git status --short
fi

step "Build succeeds"
if go build ./... 2>/dev/null; then
    ok "go build ./..."
else
    fail "go build ./... failed"
fi

step "Tests pass"
if go test -race ./... > /tmp/samuel-release-test.log 2>&1; then
    ok "go test -race ./..."
else
    fail "tests failed (see /tmp/samuel-release-test.log)"
fi

step "Lint clean (if golangci-lint installed)"
if command -v golangci-lint >/dev/null 2>&1; then
    if golangci-lint run ./... > /tmp/samuel-release-lint.log 2>&1; then
        ok "golangci-lint run ./..."
    elif grep -qi "configuration file for golangci-lint v2 with golangci-lint v1" /tmp/samuel-release-lint.log; then
        warn "local golangci-lint is v1 but the config is v2 — CI runs v2 (see /tmp/samuel-release-lint.log)"
    else
        fail "golangci-lint run failed (see /tmp/samuel-release-lint.log)"
    fi
else
    warn "golangci-lint not installed — CI will run it"
fi

step "AGENTS.md template ≤ 150 lines (source)"
LINES=$(wc -l < template/AGENTS.md.tmpl)
if [ "$LINES" -le 150 ]; then
    ok "template/AGENTS.md.tmpl is $LINES lines"
else
    fail "template/AGENTS.md.tmpl is $LINES lines (budget: 150)"
fi

step "Agnostic-by-design grep clean"
# CLAUDE.md is an allowed carve-out (internal/translator/claude/), so it
# is NOT forbidden — match CI's agnostic-check.yml, which bans only the
# tool *directories* (.claude/, .cursor/, .codex/) and tool names.
PATTERNS='\.claude/|\.cursor/|\.codex/|Cursor|Codex CLI'
LEAKS=$(grep -RInE "$PATTERNS" internal/ cmd/ 2>/dev/null \
    | grep -v -E '_test\.go:' \
    | grep -v 'agnostic-allow' \
    || true)
if [ -z "$LEAKS" ]; then
    ok "no tool-specific leaks in internal/ or cmd/"
else
    fail "tool-specific references found:"
    echo "$LEAKS"
fi

step "RFD index up to date"
if bash scripts/gen-rfd-index.sh > /tmp/samuel-rfd-gen.log 2>&1; then
    if [ -z "$(git status --porcelain docs/rfd/index.md)" ]; then
        ok "docs/rfd/index.md matches rfd-index.toml"
    else
        fail "docs/rfd/index.md is stale (run scripts/gen-rfd-index.sh and commit)"
    fi
else
    fail "gen-rfd-index.sh failed (see /tmp/samuel-rfd-gen.log)"
fi

step "CHANGELOG has an entry for ${VERSION}"
if grep -q "^## \[${VERSION}\]" CHANGELOG.md; then
    ok "CHANGELOG has ## [${VERSION}] entry"
else
    fail "CHANGELOG.md missing entry for ${VERSION}"
fi

step "goreleaser config validates"
if command -v goreleaser >/dev/null 2>&1; then
    if goreleaser check --config .goreleaser.yaml > /tmp/samuel-goreleaser.log 2>&1; then
        ok "goreleaser check"
    elif grep -qi "deprecated" /tmp/samuel-goreleaser.log; then
        # `goreleaser check` fails on deprecations, but `goreleaser
        # release` still runs them. Don't block a tag on a warning.
        warn "goreleaser config uses deprecated properties — non-fatal for release (see /tmp/samuel-goreleaser.log)"
    else
        fail "goreleaser check failed (see /tmp/samuel-goreleaser.log)"
    fi
else
    warn "goreleaser not installed locally — CI will run it on tag"
fi

step "Required artifacts exist"
for f in CHANGELOG.md README.md LICENSE install.sh .goreleaser.yaml \
         mkdocs.yml docs/index.md docs/rfd/index.md \
         scripts/v1-deprecation/README-v1-final.md \
         scripts/v1-deprecation/Formula-samuel.rb \
         template/AGENTS.md.tmpl rfd-index.toml; do
    if [ -f "$f" ]; then
        ok "$f"
    else
        fail "missing: $f"
    fi
done

step "Summary"
if [ "$FAILURES" -eq 0 ]; then
    printf "${GREEN}ALL GREEN${NC}  — preflight passed for ${VERSION}\n"
    cat <<EOF

Next steps (manual):
  1. Tag and push:
       git tag -a ${VERSION} -m "${VERSION}"
       git push origin ${VERSION}
  2. CI / goreleaser publishes the signed artifacts.
EOF
    exit 0
else
    printf "${RED}${FAILURES} FAILURE(S)${NC} — fix before tagging\n"
    exit 1
fi
