//go:build !windows

package launch

// URISchemeRegistered is a Windows question: elsewhere no preset opens
// through a registered URI scheme.
func URISchemeRegistered(string) bool { return false }
