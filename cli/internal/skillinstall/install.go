package skillinstall

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	sharedDir    = ".agents/skills"
	manifestName = ".tdle-manifest.json"
)

type Manifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

type Conflict struct{ Path, Reason string }

type Result struct {
	Written, Deleted, Linked, Unchanged []string
	Conflicts                           []Conflict
}

type Options struct {
	Root     string
	Version  string
	LinkDirs []string
	Force    bool
	Windows  bool
}

type fileWrite struct {
	key, name string
	data      []byte
}

type fileRemoval struct {
	key, name, base string
}

type skillLink struct{ name, target string }

func Install(src fs.FS, opts Options) (Result, error) {
	var result Result
	linkDirs, err := normalizeLinkDirs(opts.LinkDirs)
	if err != nil {
		return result, err
	}
	root, err := os.OpenRoot(opts.Root)
	if err != nil {
		return result, err
	}
	defer root.Close()

	manifestPath := filepath.FromSlash(path.Join(sharedDir, manifestName))
	old, err := readManifest(root, manifestPath)
	if err != nil {
		return result, err
	}
	for key := range old.Files {
		if !validFileKey(key) {
			return result, fmt.Errorf("invalid path %q in skill manifest", key)
		}
	}

	next := Manifest{Version: opts.Version, Files: make(map[string]string)}
	skills := make(map[string]bool)
	var writes []fileWrite
	err = fs.WalkDir(src, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		skill, _, nested := strings.Cut(name, "/")
		if !nested || !validFileKey(name) || !entry.Type().IsRegular() {
			return fmt.Errorf("invalid embedded skill file %q", name)
		}
		data, err := fs.ReadFile(src, name)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(data)
		hash := hex.EncodeToString(digest[:])
		skills[skill] = true
		if err := planFile(root, old, &next, &result, &writes, name, filepath.FromSlash(path.Join(sharedDir, name)), hash, data); err != nil {
			return err
		}
		if opts.Windows {
			for _, dir := range linkDirs {
				key := path.Join(dir, name)
				if err := planFile(root, old, &next, &result, &writes, key, filepath.FromSlash(key), hash, data); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return result, err
	}

	var removals []fileRemoval
	retired := make(map[string]bool)
	for _, key := range slices.Sorted(maps.Keys(old.Files)) {
		if _, current := next.Files[key]; current {
			continue
		}
		base := sharedDir
		name := path.Join(base, key)
		for _, dir := range linkDirs {
			if strings.HasPrefix(key, dir+"/") {
				base, name = dir, key
				break
			}
		}
		if base == sharedDir {
			skill, _, _ := strings.Cut(key, "/")
			if !skills[skill] {
				retired[skill] = true
			}
		}
		name = filepath.FromSlash(name)
		hash, exists, err := regularHash(root, name)
		if err != nil {
			return result, err
		}
		if exists && hash != old.Files[key] {
			result.Conflicts = append(result.Conflicts, Conflict{key, "modified"})
		}
		removals = append(removals, fileRemoval{key, name, filepath.FromSlash(base)})
	}

	var links []skillLink
	if !opts.Windows {
		for _, dir := range linkDirs {
			for _, skill := range slices.Sorted(maps.Keys(skills)) {
				link, err := makeLink(dir, skill)
				if err != nil {
					return result, err
				}
				exists, matches, err := linkState(root, link)
				if err != nil {
					return result, err
				}
				switch {
				case matches:
					result.Unchanged = append(result.Unchanged, filepath.ToSlash(link.name))
				case exists:
					result.Conflicts = append(result.Conflicts, Conflict{filepath.ToSlash(link.name), "link-blocked"})
				default:
					links = append(links, link)
				}
			}
		}
	}
	if len(result.Conflicts) > 0 && !opts.Force {
		return result, fmt.Errorf("%d skill installation conflicts", len(result.Conflicts))
	}

	for _, write := range writes {
		if err := writeAtomic(root, write.name, 0644, bytes.NewReader(write.data)); err != nil {
			return result, err
		}
		result.Written = append(result.Written, write.key)
	}
	for _, removal := range removals {
		if info, err := root.Lstat(removal.name); err == nil && info.IsDir() {
			return result, fmt.Errorf("无法删除已替换为目录的技能文件 %q", removal.name)
		}
		err := root.Remove(removal.name)
		if err == nil {
			result.Deleted = append(result.Deleted, removal.key)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return result, err
		}
		if err := pruneEmpty(root, filepath.Dir(removal.name), removal.base); err != nil {
			return result, err
		}
	}
	if err := removeRetiredLinks(root, linkDirs, retired); err != nil {
		return result, err
	}
	for _, link := range links {
		if err := root.MkdirAll(filepath.Dir(link.name), 0755); err != nil {
			return result, err
		}
		if err := root.Symlink(link.target, link.name); err != nil {
			return result, err
		}
		result.Linked = append(result.Linked, filepath.ToSlash(link.name))
	}

	if old.Files != nil && old.Version == next.Version && maps.Equal(old.Files, next.Files) {
		return result, nil
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return result, err
	}
	return result, writeAtomic(root, manifestPath, 0644, bytes.NewReader(append(data, '\n')))
}

func readManifest(root *os.Root, name string) (Manifest, error) {
	var manifest Manifest
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return manifest, nil
	}
	if err != nil {
		return manifest, err
	}
	if !info.Mode().IsRegular() {
		return manifest, fmt.Errorf("skill manifest %q is not a regular file", name)
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("read skill manifest %q: %w", name, err)
	}
	if manifest.Files == nil {
		return manifest, fmt.Errorf("skill manifest %q has no file records", name)
	}
	return manifest, nil
}

func validFileKey(key string) bool {
	_, err := filepath.Localize(key)
	return err == nil && strings.Contains(key, "/") && !strings.Contains(key, "\\")
}

func normalizeLinkDirs(dirs []string) ([]string, error) {
	normalized := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = filepath.ToSlash(filepath.Clean(dir))
		_, err := filepath.Localize(dir)
		if err != nil || dir == "." || strings.Contains(dir, "\\") || dir == sharedDir || strings.HasPrefix(dir, sharedDir+"/") || strings.HasPrefix(sharedDir, dir+"/") {
			return nil, fmt.Errorf("invalid skill link directory %q", dir)
		}
		normalized = append(normalized, dir)
	}
	slices.Sort(normalized)
	return slices.Compact(normalized), nil
}

func planFile(root *os.Root, old Manifest, next *Manifest, result *Result, writes *[]fileWrite, key, name, hash string, data []byte) error {
	if _, duplicate := next.Files[key]; duplicate {
		return fmt.Errorf("duplicate skill manifest path %q", key)
	}
	current, exists, err := regularHash(root, name)
	if err != nil {
		return err
	}
	next.Files[key] = hash
	if current == hash {
		result.Unchanged = append(result.Unchanged, key)
		return nil
	}
	previous, managed := old.Files[key]
	if exists && (!managed || current != previous) {
		reason := "unmanaged"
		if managed {
			reason = "modified"
		}
		result.Conflicts = append(result.Conflicts, Conflict{key, reason})
	}
	*writes = append(*writes, fileWrite{key, name, data})
	return nil
}

func regularHash(root *os.Root, name string) (hash string, exists bool, err error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", true, nil
	}
	file, err := root.Open(name)
	if err != nil {
		return "", true, err
	}
	defer file.Close()
	hash, err = streamHash(file)
	return hash, true, err
}

func streamHash(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func makeLink(dir, skill string) (skillLink, error) {
	base := filepath.FromSlash(dir)
	target, err := filepath.Rel(base, filepath.FromSlash(path.Join(sharedDir, skill)))
	return skillLink{filepath.Join(base, skill), target}, err
}

func linkState(root *os.Root, link skillLink) (exists, matches bool, err error) {
	info, err := root.Lstat(link.name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return err == nil, false, err
	}
	target, err := root.Readlink(link.name)
	if err != nil {
		return true, false, err
	}
	if filepath.IsAbs(target) {
		base, err := filepath.Abs(filepath.Join(root.Name(), filepath.Dir(link.name)))
		if err != nil {
			return true, false, err
		}
		target, err = filepath.Rel(base, target)
		if err != nil {
			return true, false, nil
		}
	}
	return true, filepath.Clean(target) == link.target, nil
}

func pruneEmpty(root *os.Root, dir, base string) error {
	for dir != base {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			dir = filepath.Dir(dir)
			continue
		}
		if err != nil || !info.IsDir() {
			return err
		}
		f, err := root.Open(dir)
		if err != nil {
			return err
		}
		_, err = f.ReadDir(1)
		f.Close()
		if err == nil {
			return nil
		}
		if !errors.Is(err, io.EOF) {
			return err
		}
		if err := root.Remove(dir); err != nil {
			return err
		}
		dir = filepath.Dir(dir)
	}
	return nil
}

func removeRetiredLinks(root *os.Root, dirs []string, retired map[string]bool) error {
	for _, skill := range slices.Sorted(maps.Keys(retired)) {
		_, err := root.Lstat(filepath.FromSlash(path.Join(sharedDir, skill)))
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, dir := range dirs {
			link, err := makeLink(dir, skill)
			if err != nil {
				return err
			}
			_, matches, err := linkState(root, link)
			if err != nil {
				return err
			}
			if matches {
				if err := root.Remove(link.name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
