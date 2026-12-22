package main

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// keys that are not a letter. they are negative, so they can't be mixed up with one
const (
	keyUp rune = -1 - iota
	keyDown
	keyLeft
	keyRight
	keyHome
	keyEnd
	keyDelete
	keyUnknown
)

// the line that the user is typing. in raw mode the terminal only passes on the
// keys, so the editor has to draw the line and move the cursor itself
type editor struct {
	in     io.Reader
	out    io.Writer
	prompt string
	// number of letters that fit in one row of the terminal
	width int

	line   []rune
	cursor int
	// the row of the cursor on the screen, counted from the prompt
	row int

	// position in the history, and the new line that was typed before going up
	historyIndex int
	draft        []rune
	// the line at the last Tab, to notice when Tab is pressed twice
	tabLine string
}

// reads keys until Enter and returns the line. returns io.EOF for Ctrl+D
func (e *editor) readLine() (string, error) {
	e.historyIndex = len(history)
	e.startOnNewRow()
	e.draw()

	for {
		key, err := e.readKey()
		if err != nil {
			return "", err
		}

		switch key {
		case '\r', '\n':
			e.finish("")
			return string(e.line), nil

		case 3: // Ctrl+C throws the line away
			e.finish("^C")
			return "", nil

		case 4: // Ctrl+D ends the shell, but only on an empty line
			if len(e.line) == 0 {
				e.finish("")
				return "", io.EOF
			}

		case '\t':
			e.complete()
			continue

		case '\b', 127:
			if e.cursor > 0 {
				e.replace(e.cursor-1, "")
			}
		case keyDelete:
			if e.cursor < len(e.line) {
				e.cursor++
				e.replace(e.cursor-1, "")
			}
		case 21: // Ctrl+U deletes everything before the cursor
			e.replace(0, "")

		case keyLeft:
			e.cursor = max(e.cursor-1, 0)
		case keyRight:
			e.cursor = min(e.cursor+1, len(e.line))
		case keyHome, 1: // also Ctrl+A
			e.cursor = 0
		case keyEnd, 5: // also Ctrl+E
			e.cursor = len(e.line)

		case keyUp:
			e.showHistory(e.historyIndex - 1)
		case keyDown:
			e.showHistory(e.historyIndex + 1)

		case 12: // Ctrl+L clears the screen
			fmt.Fprint(e.out, "\x1b[H\x1b[2J")
			e.row = 0

		default:
			if key < 0 || !unicode.IsPrint(key) {
				continue
			}
			e.replace(e.cursor, string(key))
		}
		e.draw()
	}
}

// replaces the text between start and the cursor. the cursor ends up behind the new text
func (e *editor) replace(start int, text string) {
	added := []rune(text)
	rest := append(added, e.line[e.cursor:]...)
	e.line = append(e.line[:start:start], rest...)
	e.cursor = start + len(added)
}

// shows an older or newer command. the last position is the line being typed
func (e *editor) showHistory(index int) {
	if index < 0 || index > len(history) {
		return
	}
	if e.historyIndex == len(history) {
		e.draft = e.line
	}
	e.historyIndex = index
	if index == len(history) {
		e.line = e.draft
	} else {
		e.line = []rune(history[index])
	}
	e.cursor = len(e.line)
}

// reads one key. letters outside of English and the arrow keys are several bytes long
func (e *editor) readKey() (rune, error) {
	b, err := e.readByte()
	if err != nil {
		return 0, err
	}

	if b == 27 {
		b, err = e.readByte()
		if err != nil {
			return 0, err
		}
		if b == '[' || b == 'O' {
			return e.readSpecialKey()
		}
		// Esc was pressed alone, so this byte is already the next key
	}

	if b < utf8.RuneSelf {
		return rune(b), nil
	}
	letter := []byte{b}
	for !utf8.FullRune(letter) {
		if b, err = e.readByte(); err != nil {
			return 0, err
		}
		letter = append(letter, b)
	}
	r, _ := utf8.DecodeRune(letter)
	if r == utf8.RuneError {
		return keyUnknown, nil
	}
	return r, nil
}

// reads the rest of a key such as an arrow. it can have a number and ends with a
// letter or ~, for example "A" for up and "3~" for Delete
func (e *editor) readSpecialKey() (rune, error) {
	var number string
	for {
		b, err := e.readByte()
		if err != nil {
			return 0, err
		}
		if b < '@' || b > '~' {
			number += string(rune(b))
			continue
		}
		switch b {
		case 'A':
			return keyUp, nil
		case 'B':
			return keyDown, nil
		case 'C':
			return keyRight, nil
		case 'D':
			return keyLeft, nil
		case 'H':
			return keyHome, nil
		case 'F':
			return keyEnd, nil
		case '~':
			switch number {
			case "1", "7":
				return keyHome, nil
			case "4", "8":
				return keyEnd, nil
			case "3":
				return keyDelete, nil
			}
		}
		return keyUnknown, nil
	}
}

// reads a single byte. reading more could take keys that the next program should get
func (e *editor) readByte() (byte, error) {
	var b [1]byte
	_, err := io.ReadFull(e.in, b[:])
	return b[0], err
}

// starts a new row if the last program did not end its output with one.
// the spaces fill exactly one row. they only reach the next row if the cursor was
// not at the start, and then the % stays visible
func (e *editor) startOnNewRow() {
	fmt.Fprint(e.out, "%", strings.Repeat(" ", e.width-1), "\r")
}

// draws the prompt and the line again and puts the cursor in its place
func (e *editor) draw() {
	if e.row > 0 {
		fmt.Fprintf(e.out, "\x1b[%dA", e.row)
	}
	fmt.Fprint(e.out, "\r", e.prompt, string(e.line))

	end := textWidth([]rune(e.prompt)) + textWidth(e.line)
	if end%e.width == 0 {
		// after the last letter of a row, the terminal waits for the next letter
		// before it goes to the next row. so go there now
		fmt.Fprint(e.out, "\r\n")
	}
	// delete what is left of a longer line
	fmt.Fprint(e.out, "\x1b[J")

	// the cursor is behind the line now. move it back
	target := end - textWidth(e.line[e.cursor:])
	e.row = target / e.width
	if up := end/e.width - e.row; up > 0 {
		fmt.Fprintf(e.out, "\x1b[%dA", up)
	}
	fmt.Fprint(e.out, "\r")
	if right := target % e.width; right > 0 {
		fmt.Fprintf(e.out, "\x1b[%dC", right)
	}
}

// moves behind the line and goes to a new row, so that other text can follow
func (e *editor) finish(mark string) {
	e.cursor = len(e.line)
	e.draw()
	fmt.Fprint(e.out, mark, "\r\n")
	e.row = 0
}

// counts the columns that a text needs on the screen.
// accents and some vowel signs are drawn on the letter before them
func textWidth(text []rune) int {
	n := 0
	for _, r := range text {
		if !unicode.Is(unicode.Mn, r) {
			n++
		}
	}
	return n
}

// handles the Tab key
func (e *editor) complete() {
	line := string(e.line[:e.cursor])
	word := lastWord(line)
	matches := findMatches(word, line)

	if len(matches) == 0 {
		fmt.Fprint(e.out, "\a")
		return
	}

	// one match is filled in. from several, the part that they share is filled in
	text := longestCommonPrefix(matches)
	if len(matches) == 1 || len(text) > len(word.text) {
		e.replace(len([]rune(line[:word.start])), word.quoted(text, len(matches) == 1))
		e.tabLine = ""
		e.draw()
		return
	}

	// nothing more to fill in. the second Tab shows the list
	if e.tabLine != line {
		e.tabLine = line
		fmt.Fprint(e.out, "\a")
		return
	}
	e.tabLine = ""
	cursor := e.cursor
	e.finish("")
	fmt.Fprint(e.out, strings.Join(matches, "  "), "\r\n")
	e.cursor = cursor
	e.draw()
}
