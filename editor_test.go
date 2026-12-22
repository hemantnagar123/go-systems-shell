package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

const (
	up, down, right, left = "\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D"
	home, end, del        = "\x1b[H", "\x1b[F", "\x1b[3~"
)

// screen is a small terminal. It understands only what the editor sends.
type screen struct {
	width    int
	rows     [][]rune
	row, col int
	bells    int
}

func (s *screen) Write(p []byte) (int, error) {
	text := []rune(string(p))
	for i := 0; i < len(text); i++ {
		switch r := text[i]; r {
		case '\r':
			s.col = 0
		case '\n':
			s.row++
		case '\a':
			s.bells++
		case 27:
			n := 0
			for i += 2; text[i] >= '0' && text[i] <= '9'; i++ {
				n = n*10 + int(text[i]-'0')
			}
			switch text[i] {
			case 'A':
				s.row -= n
			case 'C':
				s.col += n
			case 'H':
				s.row, s.col = 0, 0
			case 'J':
				if n == 2 {
					s.rows = nil
				} else if s.row < len(s.rows) {
					s.rows = s.rows[:s.row+1]
					s.rows[s.row] = s.rows[s.row][:min(s.col, len(s.rows[s.row]))]
				}
			}
		default:
			if unicode.Is(unicode.Mn, r) {
				continue
			}
			// A full row waits for the next letter before it wraps.
			if s.col == s.width {
				s.row, s.col = s.row+1, 0
			}
			for len(s.rows) <= s.row {
				s.rows = append(s.rows, nil)
			}
			for len(s.rows[s.row]) <= s.col {
				s.rows[s.row] = append(s.rows[s.row], ' ')
			}
			s.rows[s.row][s.col] = r
			s.col++
		}
	}
	return len(p), nil
}

func (s *screen) String() string {
	var lines []string
	for _, row := range s.rows {
		lines = append(lines, strings.TrimRight(string(row), " "))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func typeKeys(keys string, width int) (string, *screen, error) {
	s := &screen{width: width}
	e := editor{in: strings.NewReader(keys), out: s, prompt: "$ ", width: width}
	line, err := e.readLine()
	return line, s, err
}

func TestEditor_Keys(t *testing.T) {
	old := history
	defer func() { history = old }()
	history = []string{"first", "second"}

	for _, test := range []struct{ name, keys, want string }{
		{"letters", "abc", "abc"},
		{"backspace", "abx\x7fc", "abc"},
		{"backspace at the start", "\x7fabc", "abc"},
		{"insert", "helo" + left + "l", "hello"},
		{"delete", "abxc" + left + left + del, "abc"},
		{"delete at the end", "abc" + del, "abc"},
		{"home and end", "bc" + home + "a" + end + "d", "abcd"},
		{"right", "ac" + left + left + right + "b", "abc"},
		{"Ctrl+U", "abc\x15d", "d"},
		{"Ctrl+U in the middle", "abcd" + left + "\x15", "d"},
		{"Esc alone", "\x1babc", "abc"},
		{"unknown key", "ab\x1b[15~c", "abc"},
		{"other letters", "café नमस्ते 日本", "café नमस्ते 日本"},
		{"backspace deletes a whole letter", "caféé\x7f", "café"},
		{"broken letter", "a\xffb", "ab"},
		{"Ctrl+C", "abc\x03", ""},
		{"up", up, "second"},
		{"up twice", up + up, "first"},
		{"up too often", up + up + up + up, "first"},
		{"down", up + up + down, "second"},
		{"new line is kept", "new" + up + down, "new"},
		{"change an old command", up + "!", "second!"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, _, err := typeKeys(test.keys+"\r", 80)
			if err != nil || got != test.want {
				t.Errorf("got %q, %v, want %q", got, err, test.want)
			}
		})
	}
	if history[0] != "first" || history[1] != "second" {
		t.Errorf("editing changed the history: %q", history)
	}
	if _, _, err := typeKeys("\x04", 80); err != io.EOF {
		t.Errorf("Ctrl+D: got %v, want EOF", err)
	}
	if got, _, _ := typeKeys("a\x04b\r", 80); got != "ab" {
		t.Errorf("Ctrl+D in a line: got %q", got)
	}
}

// What is on the screen must always be the prompt and the line, also if the line
// needs several rows.
func TestEditor_Screen(t *testing.T) {
	for _, keys := range []string{
		"abc",
		"abcdefgh",
		"abcdefghi",
		"abcdefghijklmnopqrstuvwxyz",
		"abcdefghijklmnopqrstuvwxyz" + strings.Repeat("\x7f", 20),
		"abcdefghijklmnopqr" + home + "123" + end + "4",
		"abcdefghijklmnop" + strings.Repeat(left, 9) + "XY" + strings.Repeat(right, 4) + del,
		"é नमस्ते abc",
	} {
		for width := 2; width < 14; width++ {
			line, s, err := typeKeys(keys+"\r", width)
			if err != nil {
				t.Fatal(err)
			}
			var want screen
			want.width = width
			want.Write([]byte("$ " + line))
			if s.String() != want.String() {
				t.Errorf("%q in width %d:\n%s\nwant:\n%s", keys, width, s, &want)
			}
		}
	}
}

func TestEditor_KeepsOutputWithoutNewline(t *testing.T) {
	s := &screen{width: 20}
	s.Write([]byte("result"))
	e := editor{in: strings.NewReader("ls\r"), out: s, prompt: "$ ", width: 20}
	if _, err := e.readLine(); err != nil {
		t.Fatal(err)
	}
	if want := "result%\n$ ls"; s.String() != want {
		t.Errorf("got %q, want %q", s, want)
	}
}

func TestTab(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"apple.txt", "apricot.txt", "my file.txt", "it's.txt", "docs/read me.md", "bin/tool.exe", "über1", "ülk"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0755)
		if err := os.WriteFile(p, nil, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)

	for _, test := range []struct{ name, keys, want string }{
		{"file", "cat app\t", "cat apple.txt "},
		{"shared part", "cat a\t", "cat ap"},
		{"space in the name", "cat my\t", `cat my\ file.txt `},
		{"after a backslash", `cat my\ f` + "\t", `cat my\ file.txt `},
		{"open double quote", `cat "my` + "\t", `cat "my file.txt" `},
		{"open single quote", `cat 'my f` + "\t", `cat 'my file.txt' `},
		{"quote in the name", "cat it\t", `cat it\'s.txt `},
		{"folder", "cat do\t", "cat docs/"},
		{"file in a folder", "cat docs/r\t", `cat docs/read\ me.md `},
		{"home folder", "cat ~/app\t", "cat ~/apple.txt "},
		{"cd only takes folders", "cd \t\tdo\t", "cd docs/"},
		{"cursor in the middle", "cat app x" + left + left + "\t", "cat apple.txt  x"},
		{"after >", "echo a > app\t", "echo a > apple.txt "},
		{"builtin", "ech\t", "echo "},
		{"several builtins", "e\t", "e"},
		{"program", "too\t", "tool.exe "},
		{"program after |", "echo a | too\t", "echo a | tool.exe "},
		{"program with a path", "bin/t\t", "bin/tool.exe "},
		{"no match", "cat zzz\t", "cat zzz"},
		{"not half a letter", "cat ü\t", "cat ü"},
		{"empty line", "\t", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, _, err := typeKeys(test.keys+"\r", 80)
			if err != nil || got != test.want {
				t.Errorf("got %q, %v, want %q", got, err, test.want)
			}
		})
	}

	_, s, _ := typeKeys("cat ap\t\t\r", 80)
	if want := "$ cat ap\napple.txt  apricot.txt\n$ cat ap"; s.String() != want || s.bells != 1 {
		t.Errorf("second Tab: got %q and %d bells, want %q and 1", s, s.bells, want)
	}
}

// A completed name must mean the same file when the shell reads the line.
func TestTab_ReadsBackAsOneWord(t *testing.T) {
	for _, name := range []string{"a b", `q"uote`, "it's", "a$HOME", "x|y&z", "<a>", `back\slash`} {
		for _, start := range []string{"", `"`} {
			w := lastWord("cat " + start)
			got := tokenize("cat " + w.quoted(name, true))
			if len(got) != 2 || got[1].text != name {
				t.Errorf("%q after %q became %v", name, start, got)
			}
		}
	}
}

func FuzzEditor(f *testing.F) {
	f.Add("abc" + left + "\x7f" + up + "\t\t" + home + del)
	f.Add("cat \"a\\ 'é\t")
	f.Fuzz(func(t *testing.T, keys string) {
		if strings.ContainsAny(keys, "\f") {
			t.Skip() // Ctrl+L starts at the top again
		}
		line, s, err := typeKeys(strings.ReplaceAll(keys, "\t", "")+"\r", 7)
		if err != nil || strings.Contains(keys, "\x03") {
			return
		}
		want := screen{width: 7}
		want.Write([]byte("$ " + line))
		if s.String() != want.String() {
			t.Errorf("%q: screen shows %q, want %q", keys, s, &want)
		}
	})
}
