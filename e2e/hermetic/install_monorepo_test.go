//go:build e2e

package hermetic

import (
	"strings"
	"testing"
)

// Monorepo / subpath install block — covers the v2.4 path documented
// in RFD 0012. Two registry [[plugins]] entries point at the same
// upstream source repo with different `subpath` values; each install
// must materialize only the relevant subtree at .samuel/plugins/<name>/.
//
// LIMITATION (mirrors install_test.go's note): the file:// transport
// routes through source.fetchFile, not fetchGit. That's deliberate —
// we want to exercise the subpath-scoping logic that lives in
// internal/plugin/source/source.go's tail copy, not the git fetcher's
// behavior. Live monorepo coverage (git clone + subpath) belongs in
// e2e/live once samuelpkg/skills exists.

func TestInstall_MonorepoSubpath_LandsRequestedSubtree(t *testing.T) {
	p := newProject(t)
	p.setupMonorepoRegistry()

	out := p.mustSamuel("install", "monorepo-alpha")
	assertContains(t, out, "Installed monorepo-alpha@1.0.0", "subpath install must succeed")
	if !p.fileExists(".samuel/plugins/monorepo-alpha/SKILL.md") {
		t.Fatal("SKILL.md missing from installed alpha subtree")
	}
	skill := p.readFile(".samuel/plugins/monorepo-alpha/SKILL.md")
	if !strings.Contains(skill, "ALPHA-SUBPATH-FIXTURE") {
		t.Errorf("alpha install picked up wrong SKILL.md (no ALPHA marker):\n%s", skill)
	}
	if strings.Contains(skill, "BETA-SUBPATH-FIXTURE") {
		t.Errorf("alpha install leaked beta SKILL.md content:\n%s", skill)
	}
}

func TestInstall_MonorepoSubpath_SiblingsResolveIndependently(t *testing.T) {
	// Both plugins live in the same upstream tree. Installing both
	// must produce two distinct plugin dirs, each scoped to its own
	// subpath. This is the property that makes the
	// anthropics/skills-style layout actually work for samuel.
	p := newProject(t)
	p.setupMonorepoRegistry()

	p.mustSamuel("install", "monorepo-alpha")
	p.mustSamuel("install", "monorepo-beta")

	alpha := p.readFile(".samuel/plugins/monorepo-alpha/SKILL.md")
	beta := p.readFile(".samuel/plugins/monorepo-beta/SKILL.md")
	if !strings.Contains(alpha, "ALPHA-SUBPATH-FIXTURE") {
		t.Errorf("alpha plugin dir lost its marker:\n%s", alpha)
	}
	if !strings.Contains(beta, "BETA-SUBPATH-FIXTURE") {
		t.Errorf("beta plugin dir lost its marker:\n%s", beta)
	}

	// Neither install should have dropped the sibling's manifest into
	// its own tree (a regression mode where subpath scoping is
	// implemented as a no-op).
	if p.fileExists(".samuel/plugins/monorepo-alpha/beta") {
		t.Error("alpha plugin tree contains a beta/ subdir — subpath scoping leaked")
	}
	if p.fileExists(".samuel/plugins/monorepo-beta/alpha") {
		t.Error("beta plugin tree contains an alpha/ subdir — subpath scoping leaked")
	}
}

func TestInstall_MonorepoSubpath_UninstallScopedToName(t *testing.T) {
	// Uninstalling one subpath-installed plugin must not touch the
	// other. The shared upstream repo is irrelevant — the install
	// state is per-plugin-name on the project side.
	p := newProject(t)
	p.setupMonorepoRegistry()

	p.mustSamuel("install", "monorepo-alpha")
	p.mustSamuel("install", "monorepo-beta")
	p.mustSamuel("uninstall", "monorepo-alpha")

	if p.fileExists(".samuel/plugins/monorepo-alpha") {
		t.Error("uninstall did not remove alpha plugin dir")
	}
	if !p.fileExists(".samuel/plugins/monorepo-beta/SKILL.md") {
		t.Error("uninstall of alpha removed beta — subpath siblings not isolated")
	}
	toml := p.readFile("samuel.toml")
	if strings.Contains(toml, "monorepo-alpha") {
		t.Errorf("samuel.toml still references monorepo-alpha after uninstall:\n%s", toml)
	}
	if !strings.Contains(toml, "monorepo-beta") {
		t.Errorf("samuel.toml lost monorepo-beta after uninstalling alpha:\n%s", toml)
	}
}
