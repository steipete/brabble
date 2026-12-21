package service

import "os"

// Status returns whether the plist exists.
func Status(label string) (string, bool) {
	path := LaunchdPath(label)
	_, err := os.Stat(path)
	return path, err == nil
}
