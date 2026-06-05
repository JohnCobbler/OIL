package main

import (
	"flag"
	"os"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	// Mock args
	os.Args = []string{"oil", "--version"}

	cfg := LoadConfig()

	if !cfg.Version {
		t.Error("Expected Version to be true")
	}
}
