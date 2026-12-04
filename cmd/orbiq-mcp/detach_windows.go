//go:build windows

package main

import (
	"os/exec"
	"syscall"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
)

type engineStatus = engine.Status

const (
	detachedProcess        = 0x00000008
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
)

// startDetached launches the daemon outside the MCP host's console and, when allowed,
// outside its job object, so closing the chat app does not kill the warm engine.
func startDetached(c *exec.Cmd) error {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: detachedProcess | createNewProcessGroup | createBreakawayFromJob}
	if err := c.Start(); err == nil {
		return nil
	}
	c2 := exec.Command(c.Path, c.Args[1:]...)
	c2.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess | createNewProcessGroup}
	*c = *c2
	return c.Start()
}
