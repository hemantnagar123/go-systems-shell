package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"unicode"
)

// runs a builtin command and prints to the given outputs
func runBuiltin(fields []string, out io.Writer, errOut io.Writer) {
	args := fields[1:]

	switch fields[0] {
	case "exit":
		// saves the history before the shell ends
		saveHistoryToEnv()
		os.Exit(0)
	case "echo":
		fmt.Fprintln(out, strings.Join(args, " "))
	case "type":
		handleType(args, out)
	case "pwd":
		handlePwd(out, errOut)
	case "cd":
		handleCd(args, errOut)
	case "complete":
		handleComplete(args, out)
	case "jobs":
		reportJobs(out, false)
	case "history":
		handleHistory(args, out)
	case "declare":
		handleDeclare(args, out)
	}
}

// checks if a command name is one of the builtins
func isBuiltin(cmd string) bool {
	return slices.Contains(builtins, cmd)
}

// processes variable creation, listing, or updates for the shell
func handleDeclare(args []string, out io.Writer) {
	if len(args) == 0 {
		return
	}

	// prints the value of a variable if it is stored in the shell
	if args[0] == "-p" && len(args) >= 2 {
		varName := args[1]

		if value, exists := shellVariables[varName]; exists {
			fmt.Fprintf(out, "declare -- %s=\"%s\"\n", varName, value)
		} else {
			fmt.Fprintf(out, "declare: %s: not found\n", varName)
		}
		return
	}

	// stitches arguments with spaces to keep values together before assignment
	fullAssignment := strings.Join(args, " ")

	// splits the assignment string into a name and its value
	if strings.Contains(fullAssignment, "=") {
		parts := strings.SplitN(fullAssignment, "=", 2)
		varName := parts[0]
		varValue := parts[1]

		// stops the assignment if the variable name has illegal characters
		if !isValidIdentifier(varName) {
			fmt.Fprintf(out, "declare: `%s': not a valid identifier\n", fullAssignment)
			return
		}

		shellVariables[varName] = varValue
		return
	}
}

// verifies if a variable name follows standard shell naming rules
func isValidIdentifier(name string) bool {
	if len(name) == 0 {
		return false
	}

	// checks if the first character is a valid letter or an underscore
	first := rune(name[0])
	if !unicode.IsLetter(first) && first != '_' {
		return false
	}

	// checks if all remaining characters are letters, digits, or underscores
	for _, r := range name[1:] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}

	return true
}

// evaluates if a command is an internal builtin, an external system path, or missing
func handleType(args []string, out io.Writer) {
	if len(args) == 0 {
		return
	}

	target := args[0]

	if slices.Contains(builtins, target) {
		fmt.Fprintf(out, "%s is a shell builtin\n", target)
		return
	}

	if path, err := exec.LookPath(target); err == nil {
		fmt.Fprintf(out, "%s is %s\n", target, path)
		return
	}

	fmt.Fprintf(out, "%s: not found\n", target)
}

// fetches the current working directory from the system and prints it
func handlePwd(out io.Writer, errOut io.Writer) {
	pwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(errOut, "pwd: error getting current directory:", err)
		return
	}

	fmt.Fprintln(out, pwd)
}

// updates the current working directory of the shell process
func handleCd(args []string, errOut io.Writer) {
	// defaults to the home directory if no target path is supplied
	if len(args) == 0 {
		args = append(args, "~")
	}
	// finds and changes to the user home directory path if tilde is used
	if args[0] == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(errOut, "cd: %s: No such file or directory\n", args[0])
			return
		}
		err = os.Chdir(home)
		if err != nil {
			fmt.Fprintf(errOut, "cd: %s: No such file or directory\n", args[0])
		}
		return
	}

	err := os.Chdir(args[0])
	if err != nil {
		fmt.Fprintf(errOut, "cd: %s: No such file or directory\n", args[0])
	}
}

// registers, removes, or shows custom tab completion scripts for commands
func handleComplete(args []string, out io.Writer) {
	// registers a script to handle autocomplete for a specific command
	if len(args) >= 3 && args[0] == "-C" {
		script := args[1]
		command := args[2]
		completions[command] = script
		return
	}
	// removes a registered autocomplete configuration for a command
	if len(args) >= 2 && args[0] == "-r" {
		command := args[1]
		delete(completions, command)
		return
	}
	// lists the registered autocomplete configuration for a given command
	if len(args) >= 2 && args[0] == "-p" {
		command := args[1]

		if script, ok := completions[command]; ok {
			fmt.Fprintf(out, "complete -C '%s' %s\n", script, command)
		} else {
			fmt.Fprintf(out, "complete: %s: no completion specification\n", command)
		}
		return
	}
}

// loads, writes, appends, or displays the list of executed commands
func handleHistory(args []string, out io.Writer) {
	if len(args) >= 2 {
		// reads a history file and appends non-empty lines to the session history
		if args[0] == "-r" {
			filePath := args[1]
			file, err := os.Open(filePath)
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
			return
		}

		// overwrites a file with the entire current session history
		if args[0] == "-w" {
			filePath := args[1]
			file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if err != nil {
				return
			}
			defer file.Close()

			writer := bufio.NewWriter(file)
			for _, cmd := range history {
				_, _ = writer.WriteString(cmd + "\n")
			}
			_ = writer.Flush()
			return
		}

		// appends only newly executed commands from this session to a history file
		if args[0] == "-a" {
			filePath := args[1]

			file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
			if err != nil {
				return
			}
			defer file.Close()

			writer := bufio.NewWriter(file)

			for i := sessionHistoryStart; i < len(history); i++ {
				_, _ = writer.WriteString(history[i] + "\n")
			}
			_ = writer.Flush()

			sessionHistoryStart = len(history)
			return
		}
	}

	// checks if the user passed a number to limit the history display size
	start := 0
	if len(args) > 0 {
		var n int
		if _, err := fmt.Sscanf(args[0], "%d", &n); err == nil {
			if n < len(history) {
				start = len(history) - n
			}
		}
	}

	// loops through and prints the requested slice of command history entries
	for i := start; i < len(history); i++ {
		fmt.Fprintf(out, "%5d  %s\n", i+1, history[i])
	}
}
