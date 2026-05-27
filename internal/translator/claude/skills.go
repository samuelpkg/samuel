// This file extends the Claude carve-out with skill projection: it
// surfaces installed skill plugins (which live under the agnostic
// <root>/.samuel/plugins/<name>/) in Claude Code's native skills folder
// so its loader discovers them with no extra command.
//
// Why this lives in core: same rationale as the CLAUDE.md mirror. Claude
// Code is the only major coding assistant with a native skills folder
// that doesn't read AGENTS.md, so a trivial projection ships built-in
// rather than as a plugin every user must install. Every literal tool
// path below is tagged "agnostic-allow" per the agnostic-check contract.
//
// Mechanism: a directory symlink per skill (zero-copy, zero-drift,
// trivial teardown), with a tree-copy fallback for filesystems that
// reject symlinks (e.g. Windows without developer mode). ProjectSkills
// reconciles the whole folder, so it is idempotent and self-healing —
// run it after install, uninstall, or sync.
package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// skillsRelDir is Claude Code's project-local skills root, relative to
// the project root. A skill is discovered from <skillsRelDir>/<name>/SKILL.md.
const skillsRelDir = ".claude/skills" // agnostic-allow: Claude skills carve-out (RFD 0002, samuel#38)

// pluginsRelDir is Samuel's canonical, agent-agnostic per-project plugin store.
const pluginsRelDir = ".samuel/plugins"

// skillManifestFile is the on-disk body filename a skill plugin carries.
const skillManifestFile = "SKILL.md"

// managedMarker is dropped inside a copied (symlink-fallback) skill
// directory so reconcile recognises it as Samuel-owned and prunes it
// safely. Symlinked entries are self-identifying — their target resolves
// under pluginsRelDir — and need no marker.
const managedMarker = ".samuel-managed-skill"

// SkillOptions configures a ProjectSkills run.
type SkillOptions struct {
	// RootDir is the project root.
	RootDir string
	// DryRun reports what would change without touching the filesystem.
	DryRun bool
}

// SkillResult records the outcome of a reconcile.
type SkillResult struct {
	Linked  []string // <skillsRelDir>/<name> created or refreshed
	Pruned  []string // stale Samuel-owned entries removed
	Skipped []string // pre-existing user-owned entries left untouched
	Errors  []error
}

// ProjectSkills reconciles the Claude skills folder (skillsRelDir) against
// the skill plugins installed under <root>/.samuel/plugins/. Every plugin dir that
// carries a SKILL.md gets a corresponding entry (symlink preferred, tree
// copy as fallback). Samuel-owned entries whose source plugin is gone are
// pruned. Pre-existing entries that Samuel did not create are left alone.
//
// It is idempotent: a second run with the same inputs produces no changes.
func ProjectSkills(opts SkillOptions) (*SkillResult, error) {
	res := &SkillResult{}
	pluginsDir := filepath.Join(opts.RootDir, pluginsRelDir)
	skillsDir := filepath.Join(opts.RootDir, skillsRelDir) // agnostic-allow: Claude skills carve-out

	desired, err := discoverSkillPlugins(pluginsDir)
	if err != nil {
		return res, err
	}

	// Prune first so a rename (old gone, new present) never orphans.
	pruneStaleSkills(skillsDir, pluginsDir, desired, opts, res)

	for _, name := range desired {
		linkSkill(skillsDir, pluginsDir, name, opts, res)
	}
	return res, nil
}

// discoverSkillPlugins returns the sorted names of plugin dirs that carry
// a SKILL.md. A missing plugins dir yields no names (not an error).
func discoverSkillPlugins(pluginsDir string) ([]string, error) {
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(pluginsDir, e.Name(), skillManifestFile)); err != nil {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// ownership classifies an existing <skillsDir>/<name> entry.
type ownership int

const (
	ownMissing   ownership = iota // nothing there
	ownSymlinkOK                  // symlink already pointing at our plugin
	ownManaged                    // ours but needs (re)creation: stale symlink or copy
	ownUser                       // exists and not ours — never touch
)

// classify inspects target without following it. A symlink resolving
// under pluginsDir is ours; a directory carrying managedMarker is ours;
// anything else is the user's.
func classify(target, pluginsDir string) ownership {
	fi, err := os.Lstat(target)
	if err != nil {
		return ownMissing
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		dest, err := os.Readlink(target)
		if err != nil {
			return ownUser
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(target), dest)
		}
		dest = filepath.Clean(dest)
		if !underDir(dest, pluginsDir) {
			return ownUser
		}
		if filepath.Base(dest) == filepath.Base(target) {
			return ownSymlinkOK
		}
		return ownManaged // ours but points at the wrong plugin → recreate
	}
	if fi.IsDir() {
		if _, err := os.Stat(filepath.Join(target, managedMarker)); err == nil {
			return ownManaged
		}
	}
	return ownUser
}

// underDir reports whether p sits inside dir.
func underDir(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// linkSkill ensures <skillsDir>/<name> points at <pluginsDir>/<name>.
func linkSkill(skillsDir, pluginsDir, name string, opts SkillOptions, res *SkillResult) {
	target := filepath.Join(skillsDir, name)
	pluginPath := filepath.Join(pluginsDir, name)
	// Relative target from the link's own directory (skillsRelDir, two
	// levels under the root) up to <root>/.samuel/plugins/<name>.
	relTarget := filepath.Join("..", "..", pluginsRelDir, name)

	switch classify(target, pluginsDir) {
	case ownUser:
		res.Skipped = append(res.Skipped, target)
		return
	case ownSymlinkOK:
		return // already correct — idempotent no-op
	}

	if opts.DryRun {
		res.Linked = append(res.Linked, target)
		return
	}
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		res.Errors = append(res.Errors, fmt.Errorf("create skills dir: %w", err))
		return
	}
	_ = os.RemoveAll(target) // clear any stale managed entry before recreating
	if err := os.Symlink(relTarget, target); err != nil {
		// Fallback: copy the tree and mark it Samuel-owned.
		if cpErr := copySkillTree(pluginPath, target); cpErr != nil {
			res.Errors = append(res.Errors, fmt.Errorf("project skill %q: symlink failed (%v) and copy failed: %w", name, err, cpErr))
			return
		}
		if mkErr := os.WriteFile(filepath.Join(target, managedMarker), nil, 0o644); mkErr != nil {
			res.Errors = append(res.Errors, fmt.Errorf("mark managed skill %q: %w", name, mkErr))
			return
		}
	}
	res.Linked = append(res.Linked, target)
}

// pruneStaleSkills removes Samuel-owned entries whose source plugin is no
// longer installed. User-owned entries are never removed.
func pruneStaleSkills(skillsDir, pluginsDir string, desired []string, opts SkillOptions, res *SkillResult) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return // no skills dir yet, or unreadable — nothing to prune
	}
	want := make(map[string]bool, len(desired))
	for _, n := range desired {
		want[n] = true
	}
	for _, e := range entries {
		if want[e.Name()] {
			continue
		}
		target := filepath.Join(skillsDir, e.Name())
		switch classify(target, pluginsDir) {
		case ownSymlinkOK, ownManaged:
			if opts.DryRun {
				res.Pruned = append(res.Pruned, target)
				continue
			}
			if err := os.RemoveAll(target); err != nil {
				res.Errors = append(res.Errors, fmt.Errorf("prune skill %q: %w", e.Name(), err))
				continue
			}
			res.Pruned = append(res.Pruned, target)
		}
	}
}

// copySkillTree recursively copies src into dst, preserving file perms.
// Used only on filesystems that reject symlinks.
func copySkillTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, info.Mode().Perm())
	})
}
