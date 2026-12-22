package main

import (
	"slices"
	"sort"
	"strings"
)

// the word that Tab should complete
type partialWord struct {
	// where the word starts in the line
	start int
	// the word without quotes and backslashes
	text string
	// the quote that is still open at the end, or 0
	quote byte
	// the finished words before it in the same command
	before []string
	// true if the word is the file name of a redirection
	isFile bool
}

// finds the word at the end of a line that is still being typed
func lastWord(line string) partialWord {
	var w partialWord
	var text strings.Builder
	started := false

	endWord := func(next int) {
		if started && !w.isFile {
			w.before = append(w.before, text.String())
		}
		if started {
			w.isFile = false
		}
		text.Reset()
		started = false
		w.start = next
	}

	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case w.quote == '\'' && c != '\'':
			text.WriteByte(c)
		case c == '\\' && i+1 < len(line) && (w.quote == 0 || strings.IndexByte(`"\$`, line[i+1]) >= 0):
			i++
			text.WriteByte(line[i])
			started = true
		case c == w.quote:
			w.quote = 0
		case w.quote == 0 && (c == '\'' || c == '"'):
			w.quote = c
			started = true
		case w.quote != 0:
			text.WriteByte(c)
		case c == ' ' || c == '\t':
			endWord(i + 1)
		case c == '|' || c == '&':
			// a new command starts here
			endWord(i + 1)
			w.before, w.isFile = nil, false
		case c == '>' || c == '<':
			endWord(i + 1)
			w.isFile = true
		default:
			text.WriteByte(c)
			started = true
		}
	}

	// a word that starts with a quote keeps it. otherwise backslashes are used
	if w.quote != 0 && line[w.start] != w.quote {
		w.quote = 0
	}
	w.text = text.String()
	return w
}

// writes a completed word so that the shell reads it as one word again
func (w partialWord) quoted(text string, complete bool) string {
	special := " \t\\'\"$|&<>"
	switch w.quote {
	case '\'':
		special = ""
	case '"':
		special = `"\$`
	}

	var b strings.Builder
	if w.quote != 0 {
		b.WriteByte(w.quote)
	}
	for _, r := range text {
		if strings.ContainsRune(special, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}

	// a folder stays open, because a file name can follow
	if complete && !strings.HasSuffix(text, "/") {
		if w.quote != 0 {
			b.WriteByte(w.quote)
		}
		b.WriteByte(' ')
	}
	return b.String()
}

// finds everything that could be meant by the word. folders end with /
func findMatches(w partialWord, line string) []string {
	if w.isFile {
		return findFileMatches(w.text, false)
	}

	// the first word is a command
	if len(w.before) == 0 {
		if strings.Contains(w.text, "/") {
			return slices.DeleteFunc(findFileMatches(w.text, false), func(m string) bool {
				return !strings.HasSuffix(m, "/") && !isExecutablePath(expandHome(m))
			})
		}
		if w.text == "" {
			return nil
		}
		matches := findExecutableMatches(w.text)
		for _, name := range builtins {
			if strings.HasPrefix(name, w.text) {
				matches = append(matches, name)
			}
		}
		sort.Strings(matches)
		return slices.Compact(matches)
	}

	// the user can register a script that knows the options of a command
	command := w.before[0]
	if script, ok := completions[command]; ok {
		previous := w.before[len(w.before)-1]
		if matches, ok := runCompleter(script, command, w.text, previous, line); ok {
			return matches
		}
	}

	return findFileMatches(w.text, command == "cd")
}
