package mcp

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/term"
)

// KnowledgeBaseBaseURL is where the knowledge base files are published (built by
// the defang-docs CI and served by GitHub Pages). It is a var so tests can override it.
var KnowledgeBaseBaseURL = "https://docs.defang.io"
var KnowledgeBaseDir = client.StateDir

// knowledgeBaseFilenames is the ordered list of knowledge base files to download as a fixed-size array.
var knowledgeBaseFilenames = [...]string{"knowledge_base.json", "samples_examples.json"}

// SetupKnowledgeBase downloads the knowledge base files into KnowledgeBaseDir.
// A previously downloaded copy is left untouched if a download fails.
func SetupKnowledgeBase() error {
	term.Debug("Setting up knowledge base")
	term.Debugf("Attempting to download knowledge base files: %v", knowledgeBaseFilenames)

	// Create knowledge base directory if it doesn't exist
	term.Debugf("Creating knowledge base directory: %s", KnowledgeBaseDir)
	if err := os.MkdirAll(KnowledgeBaseDir, 0700); err != nil {
		term.Error("Failed to create knowledge base directory", "error", err)
		return err
	}

	for _, filename := range knowledgeBaseFilenames {
		term.Debugf("Downloading knowledge base file: %s", filename)
		if err := downloadKnowledgeBase(filepath.Join(KnowledgeBaseDir, filename), "/"+filename); err != nil {
			term.Error("Failed to download knowledge base file", "error", err, "filename", filename)
			return err
		}
	}

	term.Debug("Successfully downloaded knowledge base files")
	return nil
}

// downloadKnowledgeBase fetches path and atomically replaces dest with it.
func downloadKnowledgeBase(dest string, path string) (err error) {
	resp, err := http.Get(KnowledgeBaseBaseURL + path)
	term.Debugf("Downloading file: %s", path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	term.Debugf("Checking server response: %s", resp.Status)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	// Write to a temp file next to the target, then rename, so a failed or
	// partial download never clobbers a previously downloaded copy.
	out, err := os.CreateTemp(filepath.Dir(dest), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // no-op after a successful rename
	if _, err = io.Copy(out, resp.Body); err != nil {
		out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), dest)
}
