package git

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// StatusCounts are the uncommitted changes of a worktree as git status
// lists them, and its branch's upstream as git status reports it.
type StatusCounts struct {
	Staged, Modified, Untracked, Conflicted int

	// Upstream is the configured upstream, "" when there is none. HasAB is
	// false when the upstream is configured but its reference is gone.
	Upstream      string
	HasAB         bool
	Ahead, Behind int
}

// StatusV2 reads `git status --porcelain=v2 --branch -z` in dir. It runs
// with --no-optional-locks, so that it does not refresh the index, and
// honors status.showUntrackedFiles, as a user's own git status does.
func StatusV2(ctx context.Context, r Runner, dir string) (StatusCounts, error) {
	out, err := r.Run(ctx, dir, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-z")
	if err != nil {
		return StatusCounts{}, err
	}
	return ParseStatusV2(out)
}

// ParseStatusV2 parses the output of StatusV2.
func ParseStatusV2(out []byte) (StatusCounts, error) {
	var s StatusCounts
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		e := fields[i]
		switch {
		case e == "":
		case strings.HasPrefix(e, "# branch.upstream "):
			s.Upstream = strings.TrimPrefix(e, "# branch.upstream ")
		case strings.HasPrefix(e, "# branch.ab "):
			var a, b int
			if _, err := fmt.Sscanf(strings.TrimPrefix(e, "# branch.ab "), "+%d -%d", &a, &b); err != nil {
				return s, fmt.Errorf("git status: bad branch.ab line %q", e)
			}
			s.HasAB, s.Ahead, s.Behind = true, a, b
		case strings.HasPrefix(e, "#"):
		case strings.HasPrefix(e, "1 "), strings.HasPrefix(e, "2 "):
			if len(e) < 4 {
				return s, fmt.Errorf("git status: bad entry %q", e)
			}
			if e[2] != '.' {
				s.Staged++
			}
			if e[3] != '.' {
				s.Modified++
			}
			if e[0] == '2' {
				i++ // a rename or copy: its original path is the next field
			}
		case strings.HasPrefix(e, "u "):
			s.Conflicted++
		case strings.HasPrefix(e, "? "):
			s.Untracked++
		}
	}
	return s, nil
}

// AheadBehind counts the commits of a that b does not contain (ahead) and
// those of b that a does not contain (behind).
func AheadBehind(ctx context.Context, r Runner, dir, a, b string) (ahead, behind int, err error) {
	out, err := r.Run(ctx, dir, "rev-list", "--left-right", "--count", a+"..."+b)
	if err != nil {
		return 0, 0, err
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d %d", &ahead, &behind); err != nil {
		return 0, 0, fmt.Errorf("git rev-list --count: bad output %q", out)
	}
	return ahead, behind, nil
}

// LastCommit returns the committer time and the subject of rev.
func LastCommit(ctx context.Context, r Runner, dir, rev string) (time.Time, string, error) {
	out, err := r.Run(ctx, dir, "log", "-1", "--format=%ct%x00%s", rev, "--")
	if err != nil {
		return time.Time{}, "", err
	}
	ts, subject, ok := strings.Cut(strings.TrimRight(string(out), "\r\n"), "\x00")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if !ok || err != nil {
		return time.Time{}, "", fmt.Errorf("git log: bad output %q", out)
	}
	return time.Unix(sec, 0).UTC(), subject, nil
}

var shortstat = regexp.MustCompile(`(\d+) insertions?\(\+\)|(\d+) deletions?\(-\)`)

// DiffStat counts the lines added and deleted by the commits of head that
// base does not contain, compared with their merge base.
func DiffStat(ctx context.Context, r Runner, dir, base, head string) (added, deleted int, err error) {
	out, err := r.Run(ctx, dir, "diff", "--shortstat", base+"..."+head, "--")
	if err != nil {
		return 0, 0, err
	}
	for _, m := range shortstat.FindAllStringSubmatch(string(out), -1) {
		if m[1] != "" {
			added, _ = strconv.Atoi(m[1])
		}
		if m[2] != "" {
			deleted, _ = strconv.Atoi(m[2])
		}
	}
	return added, deleted, nil
}

// GitVersion is a parsed `git version`.
type GitVersion struct {
	Major, Minor, Patch int
	Text                string // as git printed it, without "git version "
}

// AtLeast reports whether v is major.minor or newer.
func (v GitVersion) AtLeast(major, minor int) bool {
	return v.Major > major || (v.Major == major && v.Minor >= minor)
}

var versionRE = regexp.MustCompile(`^git version (\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion parses the output of `git version`, as in "git version
// 2.43.0", "git version 2.45.1.windows.1" or "git version 2.39.3 (Apple
// Git-146)".
func ParseVersion(out string) (GitVersion, error) {
	out = strings.TrimSpace(out)
	m := versionRE.FindStringSubmatch(out)
	if m == nil {
		return GitVersion{}, fmt.Errorf("cannot parse %q", out)
	}
	v := GitVersion{Text: strings.TrimPrefix(out, "git version ")}
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		v.Patch, _ = strconv.Atoi(m[3])
	}
	return v, nil
}

// Versions remembers `git version` per Runner, so that a command asks git
// once however many repositories it reads.
type Versions struct {
	once sync.Once
	v    GitVersion
	err  error
}

// Get runs `git version` the first time and returns its result every time.
func (vs *Versions) Get(ctx context.Context, r Runner, dir string) (GitVersion, error) {
	vs.once.Do(func() {
		out, err := r.Run(ctx, dir, "version")
		if err != nil {
			vs.err = err
			return
		}
		vs.v, vs.err = ParseVersion(string(out))
	})
	return vs.v, vs.err
}

// Integrated reports whether merging tip into base would leave base's files
// exactly as they are: tip's changes are already in base, through whatever
// commits. A merge that would conflict is not integrated. It needs git
// 2.38 (merge-tree --write-tree), which merges without a worktree or an
// index: it only writes the resulting objects, which no reference keeps.
// base and tip are full commit ids.
func Integrated(ctx context.Context, r Runner, dir, base, tip string) (bool, error) {
	trees, err := r.Run(ctx, dir, "rev-parse", base+"^{tree}", tip+"^{tree}")
	if err != nil {
		return false, err
	}
	ts := lines(trees)
	if len(ts) != 2 {
		return false, fmt.Errorf("git rev-parse: bad output %q", trees)
	}
	if ts[0] == ts[1] {
		return true, nil
	}
	out, err := r.Run(ctx, dir, "merge-tree", "--write-tree", "--no-messages", base, tip)
	if exitCode(err) == 1 {
		return false, nil // conflicts
	}
	if err != nil {
		return false, err
	}
	first, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(first) == ts[0], nil
}
