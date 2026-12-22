package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// one piece of a command line: a word, or a symbol such as | or >
type token struct {
	text string
	// true for a symbol typed without quotes, so "|" in quotes stays a word
	symbol bool
}

// matches $name or ${name} at the start of the text
var varRegex = regexp.MustCompile(`^\$(?:\{([a-zA-Z_][a-zA-Z0-9_]*)\}|([a-zA-Z_][a-zA-Z0-9_]*))`)

// splits a command line into words and symbols.
// quotes, backslashes and variables are handled in the same pass, because each
// of them changes what the next character means
func tokenize(line string) []token {
	var tokens []token
	var word strings.Builder

	// tells an empty word in quotes ("") apart from no word at all
	hasWord := false
	inSingle := false
	inDouble := false

	// saves the word read so far, if there is one
	endWord := func() {
		if hasWord {
			tokens = append(tokens, token{text: word.String()})
			word.Reset()
			hasWord = false
		}
	}

	for i := 0; i < len(line); i++ {
		c := line[i]

		switch {
		case inSingle:
			// everything between single quotes is kept exactly as typed
			if c == '\'' {
				inSingle = false
			} else {
				word.WriteByte(c)
			}

		case c == '"':
			inDouble = !inDouble
			hasWord = true

		case c == '\\' && i+1 < len(line):
			next := line[i+1]
			// between double quotes a backslash only works before these characters
			if inDouble && next != '"' && next != '\\' && next != '$' {
				word.WriteByte(c)
			} else {
				word.WriteByte(next)
				i++
			}
			hasWord = true

		case c == '$' && varRegex.MatchString(line[i:]):
			match := varRegex.FindStringSubmatch(line[i:])
			value := lookupVariable(match[1] + match[2])
			word.WriteString(value)
			// a variable that is not set leaves no word behind
			if value != "" {
				hasWord = true
			}
			i += len(match[0]) - 1

		case inDouble:
			word.WriteByte(c)

		case c == '~' && !hasWord && (i+1 == len(line) || strings.IndexByte("/ \t|&<>", line[i+1]) >= 0):
			// ~ at the start of a word is the home folder
			word.WriteString(expandHome("~"))
			hasWord = true

		case c == '\'':
			inSingle = true
			hasWord = true

		case c == ' ' || c == '\t':
			endWord()

		case c == '|' || c == '&':
			endWord()
			tokens = append(tokens, token{text: string(c), symbol: true})

		case c == '<':
			endWord()
			tokens = append(tokens, token{text: "<", symbol: true})

		case c == '>':
			// "1>" and "2>" choose normal output or errors, a plain ">" means "1>"
			symbol := "1>"
			if w := word.String(); (w == "1" || w == "2") && line[i-1] == w[0] {
				symbol = w + ">"
				word.Reset()
				hasWord = false
			}
			endWord()
			if i+1 < len(line) && line[i+1] == '>' {
				symbol += ">"
				i++
			}
			tokens = append(tokens, token{text: symbol, symbol: true})

		default:
			word.WriteByte(c)
			hasWord = true
		}
	}

	endWord()
	return tokens
}

// finds the value of a variable, first in the shell and then in the environment
func lookupVariable(name string) string {
	if value, ok := shellVariables[name]; ok {
		return value
	}
	return os.Getenv(name)
}

// splits a command line at each | and checks for & at the end.
// returns one list of tokens for each command
func parseLine(line string) (stages [][]token, background bool, err error) {
	tokens := tokenize(line)

	if n := len(tokens); n > 0 && tokens[n-1] == (token{"&", true}) {
		background = true
		tokens = tokens[:n-1]
		if len(tokens) == 0 {
			return nil, false, fmt.Errorf("syntax error near '&'")
		}
	}
	if len(tokens) == 0 {
		return nil, false, nil
	}

	var stage []token
	for _, t := range tokens {
		switch t {
		case token{"&", true}:
			return nil, false, fmt.Errorf("syntax error near '&'")

		case token{"|", true}:
			if len(stage) == 0 {
				return nil, false, fmt.Errorf("syntax error near '|'")
			}
			stages = append(stages, stage)
			stage = nil

		default:
			stage = append(stage, t)
		}
	}
	if len(stage) == 0 {
		return nil, false, fmt.Errorf("syntax error near '|'")
	}
	return append(stages, stage), background, nil
}

// replaces a ~ at the start of a path with the home folder
func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return home + path[1:]
		}
	}
	return path
}
