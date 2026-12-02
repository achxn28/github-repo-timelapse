package gitstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// RemoteHead resolves the public repository's default branch and tip without cloning.
func RemoteHead(ctx context.Context, id Identifier) (branch, tip string, err error) {
	if id.owner == "" || id.name == "" {
		return "", "", errors.New("missing GitHub repository identifier")
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "timelapse-head-")
	if err != nil {
		return "", "", err
	}
	defer os.Remove(dir)
	cmd, stderr := gitCommand(ctx, dir, "ls-remote", "--exit-code", "--symref", "--", id.cloneURL(), "HEAD")
	cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+dir)
	out, err := cmd.Output()
	if err != nil {
		return "", "", gitError("ls-remote", stderr, contextError(ctx, err))
	}
	for _, line := range strings.Split(string(out), "\n") {
		value, ref, valid := strings.Cut(line, "\t")
		if !valid || ref != "HEAD" {
			continue
		}
		if name, ok := strings.CutPrefix(value, "ref: refs/heads/"); ok {
			branch = name
		} else if isObjectID(value) {
			tip = value
		}
	}
	if branch == "" || tip == "" {
		return "", "", fmt.Errorf("could not resolve default branch and tip for %s", id)
	}
	return branch, tip, nil
}
