// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package blockcontroller

import (
	"testing"

	"github.com/wavetermdev/waveterm/pkg/waveobj"
)

func TestWslReconnectCmd(t *testing.T) {
	meta := waveobj.MetaMapType{waveobj.MetaKey_TermReconnectCmd: "htop"}
	shell := &ShellController{ControllerType: BlockController_Shell}
	if got := shell.wslReconnectCmd("", meta, "wsl://Ubuntu"); got != "htop" {
		t.Errorf("interactive shell: got %q, want %q", got, "htop")
	}
	if got := shell.wslReconnectCmd("ls", meta, "wsl://Ubuntu"); got != "" {
		t.Errorf("shell running a command: got %q, want none", got)
	}
	cmdBlock := &ShellController{ControllerType: BlockController_Cmd}
	if got := cmdBlock.wslReconnectCmd("", meta, "wsl://Ubuntu"); got != "" {
		t.Errorf("cmd block: got %q, want none", got)
	}
}
