//go:build !windows

package main

import (
	"os/exec"
	"syscall"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
)

type engineStatus = engine.Status

func startDetached(c *exec.Cmd) error {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}
