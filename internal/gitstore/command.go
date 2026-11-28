package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	commandTimeout = 30 * time.Second
	maxOutputBytes = 64 << 20
	maxStderrBytes = 64 << 10
)

// Run executes a Git command against the bare repository and collects stdout.
func (r *Repository) Run(ctx context.Context, args ...string) ([]byte, error) {
	return r.RunInput(ctx, nil, args...)
}

// RunInput executes a Git command against the bare repository with the given stdin.
func (r *Repository) RunInput(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	var stdin io.Reader
	if len(input) > 0 {
		stdin = bytes.NewReader(input)
	}
	var output bytes.Buffer
	err := r.RunStream(ctx, stdin, func(stdout io.Reader) error {
		read, err := io.Copy(&output, io.LimitReader(stdout, maxOutputBytes+1))
		if err != nil {
			return err
		}
		if read > maxOutputBytes {
			return fmt.Errorf("stdout exceeds %d bytes", maxOutputBytes)
		}
		return nil
	}, args...)
	if err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// RunStream passes Git's stdout to consume. If consume reports an error, the
// process is stopped. A successful consumer can leave output to be discarded.
func (r *Repository) RunStream(ctx context.Context, input io.Reader, consume func(io.Reader) error, args ...string) error {
	if len(args) == 0 {
		return errors.New("missing Git command")
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd, stderr := gitCommand(ctx, r.path, append([]string{"--git-dir=" + r.path}, args...)...)
	cmd.Stdin = input
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return gitError(args[0], stderr, err)
	}
	if err := cmd.Start(); err != nil {
		return gitError(args[0], stderr, contextError(ctx, err))
	}

	readErr := consume(stdout)
	if readErr == nil {
		_, readErr = io.Copy(io.Discard, stdout)
	}
	if ctx.Err() == nil && readErr != nil {
		// Kill and wait before reading stderr, which the child can still write.
		cancel()
		waitErr := cmd.Wait()
		err := fmt.Errorf("read git %s output: %w", args[0], readErr)
		if waitErr != nil && stderr.data.Len() > 0 {
			return errors.Join(err, gitError(args[0], stderr, waitErr))
		}
		return err
	}
	if err := contextError(ctx, cmd.Wait()); err != nil {
		return gitError(args[0], stderr, err)
	}
	return nil
}

func gitCommand(ctx context.Context, dir string, args ...string) (*exec.Cmd, *stderrBuffer) {
	global := []string{
		"--no-pager", "--no-replace-objects", "--no-optional-locks",
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.fsmonitor=false",
		"-c", "core.askPass=",
		"-c", "credential.helper=",
		"-c", "protocol.allow=never",
		"-c", "protocol.https.allow=always",
		"-c", "http.followRedirects=false",
		"-c", "submodule.recurse=false",
		"-c", "maintenance.auto=false",
		"-c", "gc.auto=0",
	}
	cmd := exec.CommandContext(ctx, "git", append(global, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ATTR_NOSYSTEM=1",
	}
	for _, key := range []string{"PATH", "TMPDIR", "TMP", "TEMP", "SYSTEMROOT", "WINDIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	stderr := &stderrBuffer{}
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second
	configureCancellation(cmd)
	return cmd, stderr
}

func contextError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func gitError(operation string, stderr *stderrBuffer, err error) error {
	message := strings.TrimSpace(stderr.data.String())
	if message != "" {
		return fmt.Errorf("git %s: %w: %s", operation, err, message)
	}
	return fmt.Errorf("git %s: %w", operation, err)
}

type stderrBuffer struct{ data bytes.Buffer }

func (b *stderrBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if available := maxStderrBytes - b.data.Len(); available > 0 {
		_, _ = b.data.Write(p[:min(n, available)])
	}
	return n, nil
}
