package launch

import "golang.org/x/sys/windows/registry"

// URISchemeRegistered reports whether a URI scheme is registered for the
// user or for the machine: the key of the scheme exists under the user's
// Software\Classes or under HKEY_CLASSES_ROOT, which is how Windows finds
// the program that opens warp://.
func URISchemeRegistered(scheme string) bool {
	for _, k := range []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Classes\` + scheme},
		{registry.CLASSES_ROOT, scheme},
	} {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err == nil {
			key.Close()
			return true
		}
	}
	return false
}
