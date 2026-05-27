package claude

import (
	"os"
	"path/filepath"
	"testing"
)

// installSkill writes a minimal skill plugin under
// <root>/.samuel/plugins/<name>/SKILL.md and returns the plugin dir.
func installSkill(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, ".samuel", "plugins", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + name + "\ndescription: test skill\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func skillLink(root, name string) string {
	return filepath.Join(root, ".claude", "skills", name)
}

// resolves reports whether <skillsDir>/<name> resolves to a SKILL.md
// (i.e. the projection is usable by a loader that follows symlinks).
func resolves(t *testing.T, root, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(skillLink(root, name), "SKILL.md"))
	return err == nil
}

func TestProjectSkills_LinksInstalledSkill(t *testing.T) {
	root := t.TempDir()
	installSkill(t, root, "go-guide")

	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatalf("ProjectSkills: %v", err)
	}
	if len(res.Linked) != 1 {
		t.Fatalf("expected 1 linked, got %d (%v)", len(res.Linked), res.Linked)
	}
	if !resolves(t, root, "go-guide") {
		t.Errorf("projected skill does not resolve to SKILL.md")
	}
	// It must be a symlink on this platform (CI is linux/macOS).
	fi, err := os.Lstat(skillLink(root, "go-guide"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("expected a symlink, got mode %v", fi.Mode())
	}
}

func TestProjectSkills_Idempotent(t *testing.T) {
	root := t.TempDir()
	installSkill(t, root, "go-guide")

	if _, err := ProjectSkills(SkillOptions{RootDir: root}); err != nil {
		t.Fatal(err)
	}
	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Linked) != 0 || len(res.Pruned) != 0 {
		t.Errorf("second run should be a no-op, got linked=%v pruned=%v", res.Linked, res.Pruned)
	}
}

func TestProjectSkills_PrunesRemovedSkill(t *testing.T) {
	root := t.TempDir()
	dir := installSkill(t, root, "go-guide")
	if _, err := ProjectSkills(SkillOptions{RootDir: root}); err != nil {
		t.Fatal(err)
	}
	// Uninstall the plugin, then reconcile.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pruned) != 1 {
		t.Fatalf("expected 1 pruned, got %d (%v)", len(res.Pruned), res.Pruned)
	}
	if _, err := os.Lstat(skillLink(root, "go-guide")); !os.IsNotExist(err) {
		t.Errorf("stale link should be gone, got err=%v", err)
	}
}

func TestProjectSkills_LeavesUserEntryAlone(t *testing.T) {
	root := t.TempDir()
	// A hand-authored skill in .claude/skills that Samuel didn't create.
	userDir := filepath.Join(root, ".claude", "skills", "my-own")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userDir, "SKILL.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	installSkill(t, root, "go-guide")

	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pruned) != 0 {
		t.Errorf("user entry must not be pruned, got %v", res.Pruned)
	}
	if _, err := os.Stat(filepath.Join(userDir, "SKILL.md")); err != nil {
		t.Errorf("user skill was disturbed: %v", err)
	}
	if !resolves(t, root, "go-guide") {
		t.Errorf("installed skill should still be projected alongside the user one")
	}
}

func TestProjectSkills_IgnoresNonSkillPluginDir(t *testing.T) {
	root := t.TempDir()
	// A plugin dir with no SKILL.md (e.g. a wasm/oci plugin).
	if err := os.MkdirAll(filepath.Join(root, ".samuel", "plugins", "some-wasm"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Linked) != 0 {
		t.Errorf("non-skill plugin must not be projected, got %v", res.Linked)
	}
}

func TestProjectSkills_DryRunWritesNothing(t *testing.T) {
	root := t.TempDir()
	installSkill(t, root, "go-guide")

	res, err := ProjectSkills(SkillOptions{RootDir: root, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Linked) != 1 {
		t.Errorf("dry-run should report 1 would-link, got %v", res.Linked)
	}
	if _, err := os.Lstat(skillLink(root, "go-guide")); !os.IsNotExist(err) {
		t.Errorf("dry-run must not create the link, got err=%v", err)
	}
}

func TestProjectSkills_NoPluginsDir(t *testing.T) {
	root := t.TempDir()
	res, err := ProjectSkills(SkillOptions{RootDir: root})
	if err != nil {
		t.Fatalf("missing plugins dir must not error: %v", err)
	}
	if len(res.Linked)+len(res.Pruned)+len(res.Errors) != 0 {
		t.Errorf("expected empty result, got %+v", res)
	}
}
