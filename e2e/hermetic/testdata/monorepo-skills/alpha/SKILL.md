---
name: monorepo-alpha
description: Hermetic-e2e fixture for the subpath/monorepo install path (alpha subtree). Not a real plugin; do not publish.
---

# monorepo-alpha

Used by `e2e/hermetic/install_monorepo_test.go` to assert that the
install pipeline materializes the `alpha/` subtree (and only that
subtree) when a registry entry sets `subpath = "alpha"` against a
shared monorepo source. The body is intentionally distinctive so the
test can verify it didn't pick up `beta/`'s SKILL.md by accident.

Marker: ALPHA-SUBPATH-FIXTURE
