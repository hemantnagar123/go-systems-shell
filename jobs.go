package main

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

// the background jobs that the shell has not reported as done yet
var jobsList []*Job

// each job is watched by its own goroutine, so every use of jobsList or of a
// job in it needs this lock
var jobsMutex sync.Mutex

// finds the lowest free job number. the caller must hold jobsMutex
func getNextJobID() int {
	used := make(map[int]bool)
	for _, job := range jobsList {
		used[job.ID] = true
	}

	id := 1
	for used[id] {
		id++
	}
	return id
}

// prints the jobs and forgets the finished ones.
// if onlyDone is true, the running jobs are kept but not printed
func reportJobs(out io.Writer, onlyDone bool) {
	jobsMutex.Lock()
	defer jobsMutex.Unlock()

	var remaining []*Job
	for i, job := range jobsList {
		// + marks the newest job and - the one before it
		marker := " "
		if i == len(jobsList)-1 {
			marker = "+"
		} else if i == len(jobsList)-2 {
			marker = "-"
		}

		if job.Done {
			fmt.Fprintf(out, "[%d]%s  %-24s%s\n", job.ID, marker, "Done", strings.TrimSuffix(job.Command, " &"))
			continue
		}
		remaining = append(remaining, job)
		if !onlyDone {
			fmt.Fprintf(out, "[%d]%s  %-24s%s\n", job.ID, marker, "Running", job.Command)
		}
	}
	jobsList = remaining
}
