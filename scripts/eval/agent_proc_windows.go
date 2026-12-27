//go:build windows

package main

import "os/exec"

func configureAgentCommand(cmd *exec.Cmd) {}

func killAgentCommand(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
