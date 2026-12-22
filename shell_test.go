package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The tests need small programs to run. The test program starts itself for that,
// so the tests work on every system.
func TestMain(m *testing.M) {
	// Go gives its own test options a name that starts with -test.
	if len(os.Args) < 2 || strings.HasPrefix(os.Args[1], "-test.") {
		os.Exit(m.Run())
	}
	switch os.Args[1] {
	case "upper":
		b, _ := io.ReadAll(os.Stdin)
		fmt.Print(strings.ToUpper(string(b)))
	case "count":
		n, _ := io.Copy(io.Discard, os.Stdin)
		fmt.Println(n)
	case "zeros":
		os.Stdout.Write(make([]byte, 5_000_000))
	case "firstline":
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Print(line)
	case "fail":
		fmt.Println("normal")
		fmt.Fprintln(os.Stderr, "problem")
		os.Exit(3)
	case "sleep":
		time.Sleep(time.Second)
	}
}

// run gives the lines to the shell and returns everything it printed. In the lines,
// PROG stands for the helper program and FILE for a file name.
func run(t *testing.T, stdin string, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	screen, err := os.Create(filepath.Join(dir, "screen"))
	if err != nil {
		t.Fatal(err)
	}
	keys := filepath.Join(dir, "keys")
	if err := os.WriteFile(keys, []byte(stdin), 0644); err != nil {
		t.Fatal(err)
	}
	keyboard, err := os.Open(keys)
	if err != nil {
		t.Fatal(err)
	}

	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = keyboard, screen, screen
	defer func() {
		os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr
		screen.Close()
		keyboard.Close()
	}()

	names := strings.NewReplacer(
		"PROG", "'"+os.Args[0]+"'",
		"FILE", "'"+filepath.Join(dir, "file")+"'",
	)
	for _, line := range lines {
		handleCommand(names.Replace(line))
	}
	b, err := os.ReadFile(screen.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCommands(t *testing.T) {
	t.Setenv("GREETING", "hi")
	cwd, _ := os.Getwd()
	homeDir, _ := os.UserHomeDir()

	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{"spaces", []string{`echo a    b`}, "a b\n"},
		{"single quotes", []string{`echo 'a    b'`}, "a    b\n"},
		{"double quotes", []string{`echo "say \"hi\""`}, "say \"hi\"\n"},
		{"quotes inside a word", []string{`echo a"b c"d`}, "ab cd\n"},
		{"empty word", []string{`echo a "" b`}, "a  b\n"},
		{"variable", []string{`echo $GREETING "${GREETING}!"`}, "hi hi!\n"},
		{"no variable in single quotes", []string{`echo '$GREETING'`}, "$GREETING\n"},
		{"no variable after a backslash", []string{`echo \$GREETING "\$GREETING"`}, "$GREETING $GREETING\n"},
		{"declared variable", []string{`declare N="a b"`, `echo $N`}, "a b\n"},
		{"symbols in quotes", []string{`echo "a|b" '>' "&"`}, "a|b > &\n"},
		{"pwd", []string{`pwd`}, cwd + "\n"},
		{"home folder", []string{`echo ~ ~/x "~" a~ ~a`}, homeDir + " " + homeDir + "/x ~ a~ ~a\n"},

		{"pipe", []string{`echo hello | PROG upper`}, "HELLO\n"},
		{"pipe without spaces", []string{`echo hello|PROG upper`}, "HELLO\n"},
		{"long pipe", []string{`echo hello | PROG upper | PROG count`}, "6\n"},
		{"much data in a pipe", []string{`PROG zeros | PROG count`}, "5000000\n"},
		{"reader ends early", []string{`PROG zeros | PROG upper | echo done`}, "done\n"},
		{"unknown command in a pipe", []string{`no-such-cmd | PROG count`}, "no-such-cmd: command not found\n0\n"},

		{"overwrite", []string{`echo one > FILE`, `echo two > FILE`}, ""},
		{"append", []string{`echo one > FILE`, `echo two >> FILE`}, ""},
		{"errors to a file", []string{`PROG fail 2> FILE`}, "normal\n"},
		{"output to a file", []string{`PROG fail > FILE`}, "problem\n"},
		{"error of a builtin to a file", []string{`cd /no/such/folder 2> FILE`}, ""},
		{"input from a file", []string{`echo hello > FILE`, `PROG upper < FILE`}, "HELLO\n"},
		{"input and pipe", []string{`echo hello > FILE`, `PROG upper < FILE | PROG count`}, "6\n"},
		{"only a redirection", []string{`> FILE`}, ""},
		{"no file name", []string{`echo a 2>>`}, "missing file name after '2>>'\n"},

		{"empty line", []string{``, `   `}, ""},
		{"variable that is not set", []string{`$NOT_SET_ANYWHERE`}, ""},
		{"only &", []string{`&`}, "syntax error near '&'\n"},
		{"& in the middle", []string{`echo a & echo b`}, "syntax error near '&'\n"},
		{"only |", []string{`|`}, "syntax error near '|'\n"},
		{"nothing after |", []string{`echo a |`}, "syntax error near '|'\n"},
		{"unknown command", []string{`no-such-cmd`}, "no-such-cmd: command not found\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := run(t, "", test.lines...); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestRedirection_FileContent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "out")
	for _, test := range []struct{ line, want string }{
		{`echo one > `, "one\n"},
		{`echo two >> `, "one\ntwo\n"},
		{`echo three 1>`, "three\n"},
		{`echo hello | PROG upper > `, "HELLO\n"},
		{`no-such-cmd 2>`, "no-such-cmd: command not found\n"},
	} {
		run(t, "", test.line+"'"+file+"'")
		b, _ := os.ReadFile(file)
		if string(b) != test.want {
			t.Errorf("%s: file has %q, want %q", test.line, b, test.want)
		}
	}
}

// A program that is started in the shell must get what the user types.
func TestProgramReadsKeyboard(t *testing.T) {
	if got := run(t, "typed\n", `PROG firstline`); got != "typed\n" {
		t.Errorf("got %q", got)
	}
}

func TestHistory_RedirectAndPipe(t *testing.T) {
	old := history
	defer func() { history = old }()

	// More text than a pipe can hold. This must not block the shell.
	history = nil
	for i := 0; i < 5000; i++ {
		history = append(history, "echo some command that was typed before")
	}
	want := fmt.Sprintln(5000 * len("    1  echo some command that was typed before\n"))
	if got := run(t, "", `history | PROG count`); got != want {
		t.Errorf("pipe: got %q, want %q", got, want)
	}
	if got := run(t, "", `history > FILE`); got != "" {
		t.Errorf("redirect: %d bytes went to the screen", len(got))
	}
}

func TestBackgroundJob(t *testing.T) {
	jobsList = nil
	start := time.Now()
	out := run(t, "", `PROG sleep &`, `jobs`)
	if time.Since(start) > 900*time.Millisecond {
		t.Error("the shell waited for the background job")
	}
	if !strings.HasPrefix(out, "[1] ") || !strings.Contains(out, "[1]+  Running") {
		t.Errorf("got %q, want a running job", out)
	}

	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(out, "Done") {
		if time.Now().After(deadline) {
			t.Fatalf("job never finished: %q", out)
		}
		time.Sleep(20 * time.Millisecond)
		out = run(t, "", `jobs`)
	}
	if out = run(t, "", `jobs`); out != "" {
		t.Errorf("finished job is still listed: %q", out)
	}
}

func TestTokenize(t *testing.T) {
	word := func(s string) token { return token{text: s} }
	symbol := func(s string) token { return token{s, true} }

	for _, test := range []struct {
		line string
		want []token
	}{
		{`a>b`, []token{word("a"), symbol("1>"), word("b")}},
		{`a 2>>b`, []token{word("a"), symbol("2>>"), word("b")}},
		{`a2>b`, []token{word("a2"), symbol("1>"), word("b")}},
		{`echo "2">b`, []token{word("echo"), word("2"), symbol("1>"), word("b")}},
		{`a|b&`, []token{word("a"), symbol("|"), word("b"), symbol("&")}},
		{`a\ b \| \>`, []token{word("a b"), word("|"), word(">")}},
		{`"a\b"`, []token{word(`a\b`)}},
		{`$ $1 a$`, []token{word("$"), word("$1"), word("a$")}},
	} {
		if got := tokenize(test.line); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.line, got, test.want)
		}
	}
}

// Whatever is typed, the parser must not crash.
func FuzzParseLine(f *testing.F) {
	for _, s := range []string{`a | b > c &`, `"`, `'`, `\`, `$`, `${`, `2>`, `>>`, `&|`, `~`, `<`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		stages, _, err := parseLine(line)
		if err != nil {
			return
		}
		for _, stage := range stages {
			if len(stage) == 0 {
				t.Errorf("empty command in %q", line)
			}
		}
	})
}
