package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestSetupKnowledgeBase covers happy path and HTTP error handling.
func TestSetupKnowledgeBase(t *testing.T) {
	// Spin up a mock server to serve the two JSON files.
	mux := http.NewServeMux()
	expected := map[string]string{
		"knowledge_base.json":   `{"sections":[{"title":"Intro","content":"KB"}]}`,
		"samples_examples.json": `{"samples":[{"name":"sample","desc":"Example"}]}`,
	}
	mux.HandleFunc("/knowledge_base.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, expected["knowledge_base.json"])
	})
	mux.HandleFunc("/samples_examples.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, expected["samples_examples.json"])
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Override globals
	oldBase := KnowledgeBaseBaseURL
	KnowledgeBaseBaseURL = srv.URL
	defer func() { KnowledgeBaseBaseURL = oldBase }()

	prevStateDir := KnowledgeBaseDir
	tmp := t.TempDir()
	KnowledgeBaseDir = tmp
	defer func() { KnowledgeBaseDir = prevStateDir }()

	if err := SetupKnowledgeBase(); err != nil {
		t.Fatalf("SetupKnowledgeBase() unexpected error: %v", err)
	}

	// Assert files created with exact expected content.
	for _, f := range []string{"knowledge_base.json", "samples_examples.json"} {
		path := filepath.Join(tmp, f)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("expected file %s to exist: %v", f, err)
		}
		if got, want := string(b), expected[f]; got != want {
			t.Fatalf("unexpected content for %s\nwant: %s\n got: %s", f, want, got)
		}
	}
}

func TestSetupKnowledgeBase_HTTPError(t *testing.T) {
	// Server returns 500 for first file to trigger error path.
	mux := http.NewServeMux()
	mux.HandleFunc("/knowledge_base.json", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "kb_error", http.StatusInternalServerError)
	})
	mux.HandleFunc("/samples_examples.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ok":true}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	oldBase := KnowledgeBaseBaseURL
	KnowledgeBaseBaseURL = srv.URL
	defer func() { KnowledgeBaseBaseURL = oldBase }()

	prevStateDir := KnowledgeBaseDir
	tmp := t.TempDir()
	KnowledgeBaseDir = tmp
	defer func() { KnowledgeBaseDir = prevStateDir }()

	if err := SetupKnowledgeBase(); err == nil {
		t.Fatalf("expected error when first file returns 500")
	}

	// The second file must not be attempted after the first one fails.
	if _, err := os.Stat(filepath.Join(tmp, "samples_examples.json")); err == nil {
		t.Fatalf("did not expect samples_examples.json to be created after failure on first file")
	}

	// A failed download must leave no file behind (not even a partial/temp one).
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no files after failed download, got %d", len(entries))
	}
}

// A failed download must not clobber a previously downloaded copy.
func TestSetupKnowledgeBase_KeepsCachedCopyOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	oldBase := KnowledgeBaseBaseURL
	KnowledgeBaseBaseURL = srv.URL
	defer func() { KnowledgeBaseBaseURL = oldBase }()

	prevStateDir := KnowledgeBaseDir
	tmp := t.TempDir()
	KnowledgeBaseDir = tmp
	defer func() { KnowledgeBaseDir = prevStateDir }()

	cached := filepath.Join(tmp, "knowledge_base.json")
	if err := os.WriteFile(cached, []byte(`["cached"]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetupKnowledgeBase(); err == nil {
		t.Fatal("expected error when server is down")
	}
	if b, _ := os.ReadFile(cached); string(b) != `["cached"]` {
		t.Fatalf("cached copy was clobbered: %q", b)
	}
}
