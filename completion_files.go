package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// finds files or folders that match the partial path and can filter out non-directories
func findFileMatches(partial string, dirOnly bool) []string {
	dir := "."
	prefix := partial

	// locates the last slash character to separate the directory path from the file prefix
	lastSlash := strings.LastIndex(partial, "/")
	var leadingPath string
	if lastSlash != -1 {
		leadingPath = partial[:lastSlash+1]
		dir = expandHome(leadingPath)
		prefix = partial[lastSlash+1:]
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var matches []string

	for _, entry := range entries {
		name := entry.Name()

		if strings.HasPrefix(name, prefix) {
			// a link to a folder counts as a folder too
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				info, err := os.Stat(filepath.Join(dir, name))
				isDir = err == nil && info.IsDir()
			}

			// skips files if the command only accepts directories like cd
			if dirOnly && !isDir {
				continue
			}

			// rebuilds the full path by combining the parent directory structure with the matching item name
			full := leadingPath + name

			if isDir {
				matches = append(matches, full+"/")
			} else {
				matches = append(matches, full)
			}
		}
	}

	sort.Strings(matches)
	return matches
}

// compares a list of text strings to extract the longest common starting prefix among them
func longestCommonPrefix(matches []string) string {
	if len(matches) == 0 {
		return ""
	}

	prefix := matches[0]
	for _, s := range matches[1:] {
		for !strings.HasPrefix(s, prefix) {
			prefix = prefix[:len(prefix)-1]
			if prefix == "" {
				return ""
			}
		}
	}

	// do not stop in the middle of a letter that has several bytes
	for !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}

	return prefix
}
