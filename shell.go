package main

import (
	"bufio"
	"fmt"
	"golang.org/x/term"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

var history []string
var sessionHistoryStart int
var shellVariables = make(map[string]string)

// fetches the current working directory and formats it for the command prompt
func getPrompt() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "$ "
	}

	home, err := os.UserHomeDir()
	if err == nil && (cwd == home || strings.HasPrefix(cwd, home+string(filepath.Separator))) {
		cwd = "~" + strings.TrimPrefix(cwd, home)
	}

	cwd = strings.ReplaceAll(cwd, "\\", "/")

	return cwd + " $ "
}

// starts the main interactive shell loop to read and execute commands
func runShell() {
	initHistoryFromEnv()

	// Ctrl+C should stop the running program, not the shell. the signal is received
	// and thrown away here. programs started by the shell still get it as usual
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)

	for {
		reportJobs(os.Stdout, true)
		command, err := readCommandFromPrompt()
		if err != nil {
			// checks if the user pressed ctrl+d to signal end of file and exit
			if err == io.EOF {
				fmt.Println("exit")
				saveHistoryToEnv()
				os.Exit(0)
			}
			fmt.Fprintln(os.Stderr, "Error reading input:", err)
			os.Exit(1)
		}

		handleCommand(command)
	}
}

// writes all command history items into the local tracking file
func saveHistoryToEnv() {
	histFile := getHistoryPath()
	if histFile == "" {
		return
	}

	file, err := os.OpenFile(histFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, cmd := range history {
		_, _ = writer.WriteString(cmd + "\n")
	}
	_ = writer.Flush()
}

// returns the file for the history: HISTFILE, or a file in the home folder.
// it must not depend on the current folder, because cd changes that
func getHistoryPath() string {
	if path := os.Getenv("HISTFILE"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".go_shell_history")
}

// reads saved commands from the history file at shell startup
func initHistoryFromEnv() {
	histFile := getHistoryPath()
	file, err := os.Open(histFile)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) != "" {
			history = append(history, line)
		}
	}
	sessionHistoryStart = len(history)
}

// reads one command. raw mode is only on while the user types, so that the
// programs started by the shell find a normal terminal
func readCommandFromPrompt() (string, error) {
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return "", err
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width < 2 {
		width = 80
	}

	e := editor{in: os.Stdin, out: os.Stdout, prompt: getPrompt(), width: width}
	line, err := e.readLine()
	if strings.TrimSpace(line) != "" {
		history = append(history, line)
	}
	return line, err
}
