// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

package agentusage

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// runs the scripts meant for a distro against a local shell
func TestWslSourceScripts(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", "a project's dir")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "log $HOME `id` one.jsonl")
	if err := os.WriteFile(logPath, []byte("hello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := makeShellSource("test", func(script string) *exec.Cmd {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), "HOME="+home)
		return cmd
	})
	if err != nil {
		t.Fatal(err)
	}
	if src.Home() != home || !src.Exists(dir) || src.Exists(filepath.Join(home, "missing")) {
		t.Fatalf("home %q or existence checks are wrong", src.Home())
	}
	var found []string
	err = src.Walk(context.Background(), filepath.Join(home, ".claude", "projects"), func(p string, size int64, mod time.Time) {
		if size != 6 || time.Since(mod) > time.Hour {
			t.Errorf("size %d mod %v", size, mod)
		}
		found = append(found, p)
	})
	if err != nil || len(found) != 1 || found[0] != logPath {
		t.Fatalf("walk: %v %v", found, err)
	}
	r, err := src.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil || r.Close() != nil || string(data) != "hello\n" {
		t.Fatalf("read %q %v", data, err)
	}
}
