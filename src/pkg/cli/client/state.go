package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/uuid"
)

var (
	stateDir, _ = userStateDir()
	// StateDir is the directory where the state file is stored
	StateDir  = filepath.Join(stateDir, "defang")
	statePath = filepath.Join(StateDir, "state.json")
	state     State
	stateOnce sync.Once
)

type State struct {
	AnonID string
}

func initState(path string) State {
	state := State{AnonID: uuid.NewString()}
	if bytes, err := os.ReadFile(path); err == nil {
		json.Unmarshal(bytes, &state)
	} else { // could be not found or path error
		state.write(path)
	}
	return state
}

func ensureState() {
	stateOnce.Do(func() {
		state = initState(statePath)
	})
}

func (state State) write(path string) error {
	if bytes, err := json.MarshalIndent(state, "", "  "); err != nil {
		return err
	} else {
		os.MkdirAll(StateDir, 0700)
		return os.WriteFile(path, bytes, 0600)
	}
}

func GetAnonID() string {
	ensureState()
	return state.AnonID
}
