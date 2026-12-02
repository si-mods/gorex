//go:build darwin || linux

package rex

// mergeRegistryEnv is a Windows affair (sessionenv_windows.go); a session
// elsewhere gets the server's environment alone.
func mergeRegistryEnv(env []string, _ bool) []string { return env }
