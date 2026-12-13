package main

import (
	"os"
	"sync"
	"testing"
)

func TestPinnedWindowsCodecVerifiesExactRelease(t *testing.T) {
	f := os.Getenv("ZG_TEST_WINDOWS_CODEC")
	if f == "" {
		t.Skip("provide the official bundled Windows CLI fixture")
	}
	oldCLI, was := cli, bundled
	cli, bundled = f, true
	verifyOnce = sync.Once{}
	verifyErr = nil
	defer func() { cli, bundled = oldCLI, was; verifyOnce = sync.Once{}; verifyErr = nil }()
	if e := verifyBundled(); e != nil {
		t.Fatalf("pinned release fixture rejected: %v", e)
	}
}
