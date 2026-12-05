//go:build !unix

package procx

import "os/exec"

// killGroup keeps the default behaviour (kill the process itself) on systems
// without Unix process groups.
func killGroup(*exec.Cmd) {}
