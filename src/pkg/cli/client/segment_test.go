package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"

	"github.com/aws/smithy-go/ptr"
	"github.com/golang-jwt/jwt/v5"
)

func TestSegmentTrackerTrack(t *testing.T) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "user-123"}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		token      string
		wantUserID string
	}{
		{name: "logged in", token: token, wantUserID: "user-123"},
		{name: "anonymous", token: "", wantUserID: "anon-1"},
		{name: "invalid token", token: "not-a-jwt", wantUserID: "anon-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]any
			var user, path string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				user, _, _ = r.BasicAuth()
				path = r.URL.Path
				body, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(body, &got); err != nil {
					t.Error(err)
				}
				w.Write([]byte(`{"success":true}`))
			}))
			defer server.Close()

			tracker := newSegmentTracker("anon-1", tt.token, "my-tenant")
			tracker.endpoint = server.URL + "/v1/track"
			tracker.writeKey = "write-key"

			if err := tracker.Track("Test Event", Property{"count", 3}, Property{"flag", true}); err != nil {
				t.Fatal(err)
			}

			if user != "write-key" {
				t.Errorf("expected write key as basic auth user, got %q", user)
			}
			if path != "/v1/track" {
				t.Errorf("unexpected path %q", path)
			}
			if got["userId"] != tt.wantUserID {
				t.Errorf("userId = %v, want %q", got["userId"], tt.wantUserID)
			}
			if got["anonymousId"] != "anon-1" {
				t.Errorf("anonymousId = %v", got["anonymousId"])
			}
			if got["event"] != "Test Event" {
				t.Errorf("event = %v", got["event"])
			}
			props, _ := got["properties"].(map[string]any)
			if props["count"] != "3" || props["flag"] != "true" || props["tenant"] != "my-tenant" {
				t.Errorf("unexpected properties: %v", props)
			}
			os, _ := got["context"].(map[string]any)["os"].(map[string]any)
			if os["name"] != runtime.GOOS || os["version"] != runtime.GOARCH {
				t.Errorf("unexpected context.os: %v", os)
			}
		})
	}
}

func TestSegmentTrackerNoWriteKey(t *testing.T) {
	tracker := newSegmentTracker("anon-1", "", "")
	tracker.endpoint = "http://127.0.0.1:1" // would fail if used
	tracker.writeKey = ""
	if err := tracker.Track("Test Event"); err != nil {
		t.Errorf("expected no-op without write key, got %v", err)
	}
}

func TestSegmentTrackerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	tracker := newSegmentTracker("anon-1", "", "")
	tracker.endpoint = server.URL
	tracker.writeKey = "write-key"
	if err := tracker.Track("Test Event"); err == nil {
		t.Error("expected error for non-2xx response")
	}
}

func TestSegmentTrackerWriteKeySelection(t *testing.T) {
	tests := []struct {
		name     string
		buildKey string
		envKey   *string // nil means unset
		want     string
	}{
		{name: "no key", want: ""},
		{name: "build-time key", buildKey: "build-key", want: "build-key"},
		{name: "env overrides build-time key", buildKey: "build-key", envKey: ptr.String("env-key"), want: "env-key"},
		{name: "empty env disables tracking", buildKey: "build-key", envKey: ptr.String(""), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldKey := segmentWriteKey
			t.Cleanup(func() { segmentWriteKey = oldKey })
			segmentWriteKey = tt.buildKey
			if tt.envKey == nil {
				t.Setenv("DEFANG_SEGMENT_WRITE_KEY", "") // registers restore of the ambient value
				os.Unsetenv("DEFANG_SEGMENT_WRITE_KEY")
			} else {
				t.Setenv("DEFANG_SEGMENT_WRITE_KEY", *tt.envKey)
			}

			if got := newSegmentTracker("anon-1", "", "").writeKey; got != tt.want {
				t.Errorf("writeKey = %q, want %q", got, tt.want)
			}
		})
	}
}
