package skillinstall_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/skillinstall"
)

const manifestPath = ".agents/skills/.tdle-manifest.json"

func readFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func requireMissing(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Fatalf("%s should be missing, got %v", name, err)
	}
}

func manifest(t *testing.T, root string) skillinstall.Manifest {
	t.Helper()
	var value skillinstall.Manifest
	if err := json.Unmarshal([]byte(readFile(t, root, manifestPath)), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func requireConflict(t *testing.T, result skillinstall.Result, want skillinstall.Conflict) {
	t.Helper()
	if !reflect.DeepEqual(result.Conflicts, []skillinstall.Conflict{want}) {
		t.Fatalf("conflicts = %+v, want %+v", result.Conflicts, want)
	}
}

func TestInstallAndRepeat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix symlinks")
	}
	root := t.TempDir()
	opts := skillinstall.Options{Root: root, Version: "1.2.3", LinkDirs: []string{".claude/skills"}}
	src := fstest.MapFS{"ssot/SKILL.md": {Data: []byte("hello\n")}}
	first, err := skillinstall.Install(src, opts)
	if err != nil || len(first.Written) != 1 || len(first.Linked) != 1 {
		t.Fatalf("install: %+v, %v", first, err)
	}
	if got := readFile(t, root, ".claude/skills/ssot/SKILL.md"); got != "hello\n" {
		t.Fatalf("Claude file = %q", got)
	}
	link, err := os.Readlink(filepath.Join(root, ".claude/skills/ssot"))
	if err != nil || link != "../../.agents/skills/ssot" {
		t.Fatalf("Claude link = %q, %v", link, err)
	}
	m := manifest(t, root)
	if m.Version != "1.2.3" || m.Files["ssot/SKILL.md"] != "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03" {
		t.Fatalf("manifest = %+v", m)
	}

	stamp := time.Unix(1_000_000_000, 0)
	files := []string{manifestPath, ".agents/skills/ssot/SKILL.md"}
	for _, name := range files {
		if err := os.Chtimes(filepath.Join(root, name), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	again, err := skillinstall.Install(src, opts)
	if err != nil || !reflect.DeepEqual(again.Unchanged, []string{"ssot/SKILL.md", ".claude/skills/ssot"}) || len(again.Written)+len(again.Deleted)+len(again.Linked) != 0 {
		t.Fatalf("repeat: %+v, %v", again, err)
	}
	for _, name := range files {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Fatalf("%s was rewritten", name)
		}
	}
}

func TestInstallConflictsBeforeAnyWrite(t *testing.T) {
	for _, reason := range []string{"modified", "unmanaged"} {
		t.Run(reason, func(t *testing.T) {
			root := t.TempDir()
			opts := skillinstall.Options{Root: root, Version: "1"}
			old := fstest.MapFS{"ssot/SKILL.md": {Data: []byte("old")}}
			if reason == "modified" {
				if _, err := skillinstall.Install(old, opts); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(filepath.Join(root, manifestPath))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			writeFile(t, root, ".agents/skills/ssot/SKILL.md", "mine")
			opts.Version = "2"
			src := fstest.MapFS{
				"new/SKILL.md":  {Data: []byte("new skill")},
				"ssot/SKILL.md": {Data: []byte("update")},
			}
			result, err := skillinstall.Install(src, opts)
			if err == nil || len(result.Written) != 0 {
				t.Fatalf("install: %+v, %v", result, err)
			}
			requireConflict(t, result, skillinstall.Conflict{Path: "ssot/SKILL.md", Reason: reason})
			requireMissing(t, root, ".agents/skills/new")
			if got := readFile(t, root, ".agents/skills/ssot/SKILL.md"); got != "mine" {
				t.Fatalf("user file = %q", got)
			}
			if reason == "modified" {
				if got := readFile(t, root, manifestPath); got != string(before) {
					t.Fatalf("manifest changed to %s", got)
				}
			} else {
				requireMissing(t, root, manifestPath)
			}

			opts.Force = true
			if _, err := skillinstall.Install(src, opts); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, root, ".agents/skills/ssot/SKILL.md"); got != "update" {
				t.Fatalf("forced update = %q", got)
			}
			if got := manifest(t, root).Version; got != "2" {
				t.Fatalf("manifest version = %q", got)
			}
		})
	}
}

func TestInstallPrunesRetiredSkills(t *testing.T) {
	for _, modified := range []bool{false, true} {
		name := "managed"
		if modified {
			name = "modified"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			opts := skillinstall.Options{Root: root, Version: "1", LinkDirs: []string{".claude/skills"}, Windows: runtime.GOOS == "windows"}
			old := fstest.MapFS{
				"ssot/SKILL.md":        {Data: []byte("old")},
				"retired/ref/guide.md": {Data: []byte("remove me")},
			}
			if _, err := skillinstall.Install(old, opts); err != nil {
				t.Fatal(err)
			}
			const stale = ".agents/skills/retired/ref/guide.md"
			if modified {
				writeFile(t, root, stale, "mine")
			}
			opts.Version = "2"
			src := fstest.MapFS{"ssot/SKILL.md": {Data: []byte("new")}}
			result, err := skillinstall.Install(src, opts)
			if modified {
				if err == nil {
					t.Fatalf("modified removal succeeded: %+v", result)
				}
				requireConflict(t, result, skillinstall.Conflict{Path: "retired/ref/guide.md", Reason: "modified"})
				if readFile(t, root, stale) != "mine" || readFile(t, root, ".agents/skills/ssot/SKILL.md") != "old" || manifest(t, root).Version != "1" {
					t.Fatal("conflicting removal changed the prior installation")
				}
				opts.Force = true
				result, err = skillinstall.Install(src, opts)
			}
			if err != nil || len(result.Deleted) == 0 {
				t.Fatalf("upgrade: %+v, %v", result, err)
			}
			requireMissing(t, root, ".agents/skills/retired")
			requireMissing(t, root, ".claude/skills/retired")
			m := manifest(t, root)
			if m.Version != "2" || m.Files["retired/ref/guide.md"] != "" || readFile(t, root, ".agents/skills/ssot/SKILL.md") != "new" {
				t.Fatalf("upgrade manifest = %+v", m)
			}
		})
	}
}

func TestInstallKeepsBlockedLinkDirectoryWithForce(t *testing.T) {
	root := t.TempDir()
	opts := skillinstall.Options{Root: root, Version: "1", LinkDirs: []string{".claude/skills"}}
	src := fstest.MapFS{"ssot/SKILL.md": {Data: []byte("embedded")}}
	writeFile(t, root, ".claude/skills/ssot/SKILL.md", "mine")
	result, err := skillinstall.Install(src, opts)
	if err == nil {
		t.Fatalf("blocked installation succeeded: %+v", result)
	}
	want := skillinstall.Conflict{Path: ".claude/skills/ssot", Reason: "link-blocked"}
	requireConflict(t, result, want)
	requireMissing(t, root, ".agents")

	opts.Force = true
	result, err = skillinstall.Install(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	requireConflict(t, result, want)
	if readFile(t, root, ".claude/skills/ssot/SKILL.md") != "mine" || readFile(t, root, ".agents/skills/ssot/SKILL.md") != "embedded" {
		t.Fatal("force did not preserve the Claude skill and install the shared skill")
	}
}

func TestInstallWindowsCopiesAndTracksFiles(t *testing.T) {
	root := t.TempDir()
	opts := skillinstall.Options{Root: root, Version: "1", LinkDirs: []string{".claude/skills"}, Windows: true}
	src := fstest.MapFS{"ssot/SKILL.md": {Data: []byte("windows\r\n")}}
	result, err := skillinstall.Install(src, opts)
	if err != nil || len(result.Written) != 2 || len(result.Linked) != 0 {
		t.Fatalf("windows install: %+v, %v", result, err)
	}
	info, err := os.Lstat(filepath.Join(root, ".claude/skills/ssot"))
	if err != nil || info.Mode().Type() != fs.ModeDir {
		t.Fatalf("Claude skill is not a real directory: %v, %v", info, err)
	}
	if got := readFile(t, root, ".claude/skills/ssot/SKILL.md"); got != "windows\r\n" {
		t.Fatalf("Claude copy = %q", got)
	}
	files := manifest(t, root).Files
	const copyKey = ".claude/skills/ssot/SKILL.md"
	if files[copyKey] == "" || files[copyKey] != files["ssot/SKILL.md"] {
		t.Fatalf("manifest files = %+v", files)
	}
	writeFile(t, root, copyKey, "windows\n")
	result, err = skillinstall.Install(src, opts)
	if err == nil {
		t.Fatal("modified Windows copy installed successfully")
	}
	requireConflict(t, result, skillinstall.Conflict{Path: copyKey, Reason: "modified"})
}

func TestInstallSelfCopiesOnlyOnce(t *testing.T) {
	binDir := filepath.Join(t.TempDir(), "bin")
	dst, changed, err := skillinstall.InstallSelf(binDir)
	if err != nil || !changed {
		t.Fatalf("InstallSelf = %q, %v, %v", dst, changed, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := readFile(t, filepath.Dir(exe), filepath.Base(exe))
	if got := readFile(t, binDir, filepath.Base(dst)); got != want {
		t.Fatalf("installed executable content differs from %s", exe)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0755 {
		t.Fatalf("executable permissions = %o", info.Mode().Perm())
	}
	again, changed, err := skillinstall.InstallSelf(binDir)
	if err != nil || changed || again != dst {
		t.Fatalf("repeat InstallSelf = %q, %v, %v", again, changed, err)
	}
}
