//go:build windows

package cli

import "os"

func writeControllingTTY(seq string) bool {
	f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.WriteString(seq)
	return err == nil
}

func parentProcessInfo(int) (int, string, bool) {
	return 0, "", false
}
