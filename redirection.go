package main

import (
	"fmt"
	"os"
)

// the files that a command uses instead of the keyboard and the screen.
// a file is nil if that part is not redirected
type redirection struct {
	stdin, stdout, stderr *os.File
}

// closes all files of the redirection
func (r redirection) close() {
	closeFiles(r.stdin, r.stdout, r.stderr)
}

// takes the redirections out of a command, opens their files and returns the
// remaining words
func parseRedirection(tokens []token) (args []string, files redirection, err error) {
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if !t.symbol {
			args = append(args, t.text)
			continue
		}

		// the word after the symbol is the file name
		if i+1 >= len(tokens) || tokens[i+1].symbol {
			files.close()
			return nil, redirection{}, fmt.Errorf("missing file name after '%s'", t.text)
		}
		i++

		// ">" empties the file first, ">>" adds to its end
		target, mode := &files.stdout, os.O_CREATE|os.O_WRONLY|os.O_TRUNC
		switch t.text {
		case "<":
			target, mode = &files.stdin, os.O_RDONLY
		case "1>>":
			mode = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		case "2>":
			target = &files.stderr
		case "2>>":
			target, mode = &files.stderr, os.O_CREATE|os.O_WRONLY|os.O_APPEND
		}

		file, err := os.OpenFile(tokens[i].text, mode, 0644)
		if err != nil {
			files.close()
			return nil, redirection{}, err
		}
		// if something is redirected twice, the last file is used
		closeFiles(*target)
		*target = file
	}
	return args, files, nil
}

// closes the files that were opened
func closeFiles(files ...*os.File) {
	for _, f := range files {
		if f != nil {
			f.Close()
		}
	}
}
