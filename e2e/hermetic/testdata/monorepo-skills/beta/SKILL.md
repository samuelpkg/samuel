---
name: monorepo-beta
description: Hermetic-e2e fixture for the subpath/monorepo install path (beta subtree). Not a real plugin; do not publish.
---

# monorepo-beta

Sibling of monorepo-alpha. The test installs both from the same
upstream tree and asserts each landed with its own SKILL.md, proving
the subpath scoping doesn't leak across subtrees.

Marker: BETA-SUBPATH-FIXTURE
