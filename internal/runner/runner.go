// Package runner executes one object's command and returns its stdout.
//
// The only contract between nianlun and the outside world: a command that
// prints the current state of a thing. Everything else - curl, git, powershell,
// a headless browser, a python script, a shell one-liner - is somebody else's
// problem, which is exactly why this stays small.
package runner

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Result is one observation attempt.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
	TimedOut bool
}

// Run executes cmd via the shell prefix, with a hard timeout.
//
// A timeout is not just an error to retry: it is returned with TimedOut set so
// the caller can record it, because a source that silently started timing out
// must leave a trace instead of looking "stable".
func Run(ctx context.Context, shellPrefix []string, cmdStr string, timeout time.Duration, workdir string) (Result, error) {
	if len(shellPrefix) == 0 {
		return Result{}, fmt.Errorf("runner: empty shell prefix")
	}
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := append(append([]string{}, shellPrefix[1:]...), cmdStr)
	proc := exec.CommandContext(c, shellPrefix[0], args...)
	if workdir != "" {
		proc.Dir = workdir
	}
	var stdout, stderr bytes.Buffer
	proc.Stdout = &stdout
	proc.Stderr = &stderr
	// A closed stdin so a command that tries to prompt cannot hang the run.
	proc.Stdin = strings.NewReader("")

	start := time.Now()
	runErr := proc.Run()
	res := Result{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		Duration: time.Since(start),
	}
	if proc.ProcessState != nil {
		res.ExitCode = proc.ProcessState.ExitCode()
	}
	if c.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		return res, fmt.Errorf("超时（%s）", timeout)
	}
	if runErr != nil && res.ExitCode == 0 {
		// Launch failure (binary missing) rather than a non-zero exit.
		res.ExitCode = -1
		return res, runErr
	}
	return res, nil
}
