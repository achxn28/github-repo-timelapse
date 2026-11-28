//go:build !unix

package gitstore

import "os/exec"

func configureCancellation(_ *exec.Cmd) {}
