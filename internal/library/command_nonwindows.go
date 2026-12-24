//go:build !windows

package library

import "os/exec"

func hideCommandWindow(*exec.Cmd) {}
