package main

import (
	"bufio"
	"fmt"
	"golang.org/x/term"
	"io"
	"os"
	"strings"
)

var history []string
var historyIndex int
var sessionHistoryStart int
var shellVariables = make(map[string]string)

// fetches the current working directory and formats it for the command prompt
func getPrompt() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "$ "
	}

	home, err := os.UserHomeDir()
	if err == nil && strings.HasPrefix(cwd, home) {
		cwd = "~" + strings.TrimPrefix(cwd, home)
	}

	cwd = strings.ReplaceAll(cwd, "\\", "/")

	return cwd + " $ "
}

// starts the main interactive shell loop to read and execute commands
func runShell() {
	initHistoryFromEnv()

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

// determines the storage file path using environment variables or fallback defaults
func getHistoryPath() string {
	path := os.Getenv("HISTFILE")
	if path == "" {
		return "my_shell_history.txt"
	}
	return path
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

// puts the terminal into raw mode and prints the prompt to capture user input
func readCommandFromPrompt() (string, error) {
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return "", err
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	fmt.Print(getPrompt())
	return readCommandWithAutocomplete()
}
