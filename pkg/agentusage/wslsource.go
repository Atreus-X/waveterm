// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

package agentusage

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/wavetermdev/waveterm/pkg/util/utilfn"
)

// wslSource reads a distro's agent logs through wsl.exe, so nothing has to be installed in it.
type wslSource struct {
	home    string
	command func(script string) *exec.Cmd
}

// MakeWslSource returns a view of the distro's home directory for reading agent logs.
func MakeWslSource(ctx context.Context, distro string) (FileSource, error) {
	return makeShellSource(distro, func(script string) *exec.Cmd {
		return exec.CommandContext(ctx, "wsl.exe", "-d", distro, "--exec", "sh", "-c", script)
	})
}

func makeShellSource(name string, command func(script string) *exec.Cmd) (FileSource, error) {
	out, err := command(`printf %s "$HOME"`).Output()
	if err != nil {
		return nil, fmt.Errorf("running a command in WSL distro %q: %w", name, err)
	}
	home := strings.TrimSpace(string(out))
	if home == "" {
		return nil, fmt.Errorf("no home directory in WSL distro %q", name)
	}
	return &wslSource{home: home, command: command}, nil
}

func (w *wslSource) Home() string { return w.home }

func (w *wslSource) Exists(path string) bool {
	return w.command("test -e "+utilfn.ShellQuote(path, true, -1)).Run() == nil
}

func (w *wslSource) Walk(ctx context.Context, root string, fn func(path string, size int64, mod time.Time)) error {
	// stat -c works with both GNU and BusyBox, unlike find -printf
	script := "find " + utilfn.ShellQuote(root, true, -1) + " -type f -name '*.jsonl' -exec stat -c '%s %Y %n' {} +"
	out, err := w.command(script).Output()
	// find exits non-zero for an unreadable subfolder; keep what it did list
	if err != nil && len(out) == 0 {
		return fmt.Errorf("listing %s: %w", root, err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fields := strings.SplitN(scanner.Text(), " ", 3)
		if len(fields) != 3 {
			continue
		}
		size, sizeErr := strconv.ParseInt(fields[0], 10, 64)
		mod, modErr := strconv.ParseInt(fields[1], 10, 64)
		if sizeErr != nil || modErr != nil {
			continue
		}
		fn(fields[2], size, time.Unix(mod, 0))
	}
	return scanner.Err()
}

type cmdReader struct {
	io.ReadCloser
	cmd *exec.Cmd
}

func (r *cmdReader) Close() error {
	r.ReadCloser.Close()
	return r.cmd.Wait()
}

func (w *wslSource) Open(path string) (io.ReadCloser, error) {
	cmd := w.command("cat " + utilfn.ShellQuote(path, true, -1))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &cmdReader{ReadCloser: stdout, cmd: cmd}, nil
}
