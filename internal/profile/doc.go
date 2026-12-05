// Package profile decides what a profile of the configuration does to a
// session: which profile a session has, which agent it runs, and which
// launchers open it. It decides only; the configuration layer of a profile
// is config.Config.WithProfile, and the commands apply it.
package profile
