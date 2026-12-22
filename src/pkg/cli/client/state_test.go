package client

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestStateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("TestStateDir() not implemented for Windows")
	}
	t.Setenv("HOME", "/home/user")
	stateDir, err := userStateDir()
	if err != nil {
		t.Fatalf("userStateDir() returned error: %v", err)
	}
	if stateDir != "/home/user/.local/state" {
		t.Errorf("userStateDir() returned unexpected directory: %v", stateDir)
	}
}

func TestInitState(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	state := initState(tmp)
	if state.AnonID == "" {
		t.Errorf("initState() returned empty AnonID")
	}
	// 2nd call should read from same file
	state2 := initState(tmp)
	if state2.AnonID != state.AnonID {
		t.Errorf("initState() returned different AnonID on 2nd call")
	}
}
