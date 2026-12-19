// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package wshserver

import (
	"context"
	"strings"
	"testing"
)

func TestEnsureConnectionWslNameIsNotParsedAsSsh(t *testing.T) {
	ctx, cancelFn := context.WithCancel(context.Background())
	cancelFn()
	err := ensureSshOrWslConnection(ctx, "wsl://example-distro")
	if err != nil && strings.Contains(err.Error(), "user@host") {
		t.Errorf("wsl name went to the ssh parser: %v", err)
	}
}
