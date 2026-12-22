package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// runs one command line
func handleCommand(line string) {
	stages, background, err := parseLine(line)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if len(stages) == 0 {
		return
	}

	var running []*exec.Cmd

	// a background command must not take the keys that are meant for the shell
	input := os.Stdin
	if background {
		input = nil
	}

	for i, stage := range stages {
		output := os.Stdout
		var nextInput *os.File

		// every command except the last writes into a pipe that the next one reads
		if i < len(stages)-1 {
			r, w, err := os.Pipe()
			if err != nil {
				fmt.Fprintln(os.Stderr, "pipe:", err)
				break
			}
			nextInput, output = r, w
		}

		cmd := startStage(stage, input, output, len(stages) == 1)
		if cmd != nil {
			running = append(running, cmd)
		}

		// the started program has its own copy of the read end. a pipe only ends
		// when every copy is closed, so the shell must not keep one
		if input != os.Stdin {
			closeFiles(input)
		}
		input = nextInput
	}

	if background && len(running) > 0 {
		addJob(running, line)
		return
	}
	for _, cmd := range running {
		_ = cmd.Wait()
	}
}

// starts one command of a line and returns it without waiting for its end.
// returns nil for a builtin, or if the command could not be started.
// it closes output if that is a pipe
func startStage(tokens []token, input, output *os.File, alone bool) *exec.Cmd {
	closeOutput := func() {
		if output != os.Stdout {
			output.Close()
		}
	}

	args, files, err := parseRedirection(tokens)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		closeOutput()
		return nil
	}
	defer files.close()

	stdout, stderr := output, os.Stderr
	if files.stdin != nil {
		input = files.stdin
	}
	if files.stdout != nil {
		stdout = files.stdout
	}
	if files.stderr != nil {
		stderr = files.stderr
	}

	// a line such as "> file" only creates the file
	if len(args) == 0 {
		closeOutput()
		return nil
	}

	if isBuiltin(args[0]) {
		// like in other shells, cd and exit do nothing inside a pipe
		if !alone && (args[0] == "cd" || args[0] == "exit") {
			closeOutput()
			return nil
		}
		if stdout == os.Stdout || files.stdout != nil {
			runBuiltin(args, stdout, stderr)
			closeOutput()
			return nil
		}
		// a pipe holds only a little data, and its reader has not started yet.
		// so the text is collected first and written in the background
		var text bytes.Buffer
		runBuiltin(args, &text, stderr)
		go func() {
			_, _ = io.Copy(output, &text)
			output.Close()
		}()
		return nil
	}

	defer closeOutput()

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if input != nil {
		cmd.Stdin = input
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintf(stderr, "%s: command not found\n", args[0])
		} else {
			fmt.Fprintf(stderr, "%s: %v\n", args[0], err)
		}
		return nil
	}
	return cmd
}

// saves started programs as a background job and waits for them in a goroutine
func addJob(cmds []*exec.Cmd, line string) {
	command := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "&"))

	jobsMutex.Lock()
	job := &Job{
		ID:      getNextJobID(),
		PID:     cmds[len(cmds)-1].Process.Pid,
		Command: command + " &",
	}
	jobsList = append(jobsList, job)
	jobsMutex.Unlock()

	fmt.Printf("[%d] %d\n", job.ID, job.PID)

	go func() {
		// Wait also tells the system that the ended program can be removed
		for _, cmd := range cmds {
			_ = cmd.Wait()
		}
		jobsMutex.Lock()
		job.Done = true
		jobsMutex.Unlock()
	}()
}
