package extend

import (
	"slices"
	"strings"
)

// Entry is a file of a directory of the PATH.
type Entry struct {
	Name string
	// Exec reports whether the user may execute it; ignored on windows,
	// where PATHEXT decides.
	Exec bool
}

// Listing is the files of one directory of the PATH.
type Listing struct {
	Dir     string
	Entries []Entry
}

// ExternalCommand is an external command found on the PATH.
type ExternalCommand struct {
	Name string // the <x> of wt-<x>
	Path string
}

// DefaultPathExt is what windows uses when PATHEXT is empty.
var DefaultPathExt = []string{".com", ".exe", ".bat", ".cmd"}

// Externals returns the external commands of listings, given in the order
// of the PATH: the first program of each name, for every file wt-<x> whose
// <x> is a valid name (so no launcher plugin), executable on macOS and
// Linux, and with an extension of pathext, compared ignoring case and
// left out of the name, on windows. They are sorted by name.
func Externals(listings []Listing, goos string, pathext []string) []ExternalCommand {
	if goos == "windows" && len(pathext) == 0 {
		pathext = DefaultPathExt
	}
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	seen := map[string]bool{}
	var out []ExternalCommand
	for _, l := range listings {
		for _, e := range l.Entries {
			name, ok := externalName(e, goos, pathext)
			if !ok || seen[name] {
				continue
			}
			seen[name] = true
			dir := strings.TrimRight(l.Dir, `/\`)
			if dir == "" {
				dir = l.Dir
			}
			out = append(out, ExternalCommand{Name: name, Path: dir + sep + e.Name})
		}
	}
	slices.SortFunc(out, func(a, b ExternalCommand) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// externalName returns the <x> of a file named wt-<x>, when the file is an
// external command.
func externalName(e Entry, goos string, pathext []string) (string, bool) {
	base := e.Name
	if goos == "windows" {
		lower := strings.ToLower(base)
		found := false
		for _, ext := range pathext {
			if ext != "" && strings.HasSuffix(lower, strings.ToLower(ext)) {
				base, found = base[:len(base)-len(ext)], true
				break
			}
		}
		if !found {
			return "", false
		}
	} else if !e.Exec {
		return "", false
	}
	name, ok := strings.CutPrefix(base, Prefix)
	if !ok || !ValidName(name) {
		return "", false
	}
	return name, true
}
