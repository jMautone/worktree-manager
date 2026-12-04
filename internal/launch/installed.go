package launch

import "path/filepath"

// InstallEnv is what Installed needs to know about the machine, so that
// the decision is tested without a filesystem, a PATH or a registry.
type InstallEnv struct {
	GOOS string
	Home string // the user's home directory
	// Exists reports whether a directory exists.
	Exists func(path string) bool
	// LookPath finds a program as a launch does.
	LookPath func(name string) (string, error)
	// URIScheme reports whether a URI scheme is registered (Windows); nil
	// elsewhere.
	URIScheme func(scheme string) bool
}

// Installed reports whether the terminal a preset opens is on this machine,
// looked for the way wt opens it, and where: what it found, or what it
// looked for when it found nothing. A preset that is not available on
// e.GOOS is not installed.
func Installed(preset string, e InstallEnv) (where string, ok bool) {
	if !Available(preset, e.GOOS) {
		return "", false
	}
	switch preset {
	case "terminal":
		// Terminal.app is part of macOS.
		return "Terminal", true
	case "warp":
		if e.GOOS == "windows" {
			if e.URIScheme != nil && e.URIScheme("warp") {
				return "warp://", true
			}
			return "the URI scheme warp://", false
		}
		dirs := []string{"/Applications/Warp.app"}
		if e.Home != "" {
			dirs = append(dirs, filepath.Join(e.Home, "Applications", "Warp.app"))
		}
		for _, d := range dirs {
			if e.Exists(d) {
				return d, true
			}
		}
		if len(dirs) == 2 {
			return dirs[0] + " or " + dirs[1], false
		}
		return dirs[0], false
	case "pwsh":
		if p, err := e.LookPath("pwsh"); err == nil {
			return p, true
		}
		return "pwsh", false
	}
	return "", false
}
