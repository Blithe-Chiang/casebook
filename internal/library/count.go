package library

import (
	"os"
	"path/filepath"
)

func CountSupported(root string) int {
	count := 0
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == hiddenDirName && filepath.Clean(path) == filepath.Join(root, hiddenDirName) {
				return filepath.SkipDir
			}
			return nil
		}
		if supportedKind(path) != "" {
			count++
		}
		return nil
	})
	return count
}
