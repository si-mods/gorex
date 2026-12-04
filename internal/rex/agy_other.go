//go:build !darwin && !linux

package rex

func openFilePaths(int) []string { return nil }
