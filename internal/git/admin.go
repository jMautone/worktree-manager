package git

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// AdminEntry is one directory of <git-common-dir>/worktrees: a linked
// worktree's administrative id and the path of the worktree it belongs to.
type AdminEntry struct {
	ID   string
	Path string // absolute, with forward slashes, symbolic links resolved when it exists
}

// AdminEntries reads the administrative entries of the linked worktrees of
// the repository whose common git directory is common: for each
// <common>/worktrees/<id>, the file gitdir, which holds the path of the
// worktree's .git file (absolute, or relative to <common>/worktrees/<id>
// when the repository sets worktree.useRelativePaths). git prints no id in
// any format of "git worktree list", and this is the same file git reads to
// tell that a worktree is prunable. An entry without a readable gitdir is
// left out; a repository without linked worktrees has none.
func AdminEntries(common string) ([]AdminEntry, error) {
	dir := filepath.Join(common, "worktrees")
	des, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []AdminEntry
	for _, de := range des {
		if !de.IsDir() {
			continue
		}
		admin := filepath.Join(dir, de.Name())
		data, err := os.ReadFile(filepath.Join(admin, "gitdir"))
		if err != nil {
			continue
		}
		p := strings.TrimSpace(string(data))
		if p == "" {
			continue
		}
		p = filepath.FromSlash(p)
		if !filepath.IsAbs(p) {
			p = filepath.Join(admin, p)
		}
		p = filepath.Clean(p)
		if filepath.Base(p) == ".git" {
			p = filepath.Dir(p)
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		out = append(out, AdminEntry{ID: de.Name(), Path: filepath.ToSlash(p)})
	}
	return out, nil
}

// AdminIDs are the ids of every directory of <common>/worktrees, also of
// those AdminEntries leaves out: the ids git still knows.
func AdminIDs(common string) ([]string, error) {
	des, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, de := range des {
		if de.IsDir() {
			ids = append(ids, de.Name())
		}
	}
	return ids, nil
}
