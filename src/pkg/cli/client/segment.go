package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"time"

	"github.com/DefangLabs/defang/src/pkg"
	"github.com/DefangLabs/defang/src/pkg/types"
	"github.com/golang-jwt/jwt/v5"
)

const segmentTrackTimeout = 2 * time.Second

var (
	// segmentWriteKey is the public Segment write key for the CLI source. Like
	// the write keys shipped in our frontends it only allows sending events, so
	// it is not a secret. Release builds set it with -X (see .goreleaser.yml);
	// tracking is a no-op when it is empty, as in local builds.
	segmentWriteKey = ""

	segmentEndpoint = pkg.Getenv("DEFANG_SEGMENT_ENDPOINT", "https://api.segment.io/v1/track")
)

// segmentTracker sends tracking events straight to the Segment HTTP Tracking
// API, see https://segment.com/docs/connections/sources/catalog/libraries/server/http-api/#track
type segmentTracker struct {
	anonID   string
	userID   string
	tenant   string
	endpoint string
	writeKey string
	client   *http.Client
}

func newSegmentTracker(anonID, accessToken string, requestedTenant types.TenantNameOrID) segmentTracker {
	return segmentTracker{
		anonID:   anonID,
		userID:   subjectFromToken(accessToken),
		tenant:   string(requestedTenant),
		endpoint: segmentEndpoint,
		writeKey: pkg.Getenv("DEFANG_SEGMENT_WRITE_KEY", segmentWriteKey),
		client:   http.DefaultClient,
	}
}

// subjectFromToken returns the "sub" claim of the JWT access token, without
// verifying it (we only use it to attribute events to the logged-in user).
func subjectFromToken(accessToken string) string {
	if accessToken == "" {
		return ""
	}
	var claims jwt.RegisteredClaims
	if _, _, err := new(jwt.Parser).ParseUnverified(accessToken, &claims); err != nil {
		return ""
	}
	return claims.Subject
}

type segmentOS struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

type segmentContext struct {
	OS segmentOS `json:"os"`
}

type segmentTrack struct {
	UserID      string            `json:"userId,omitempty"`
	AnonymousID string            `json:"anonymousId,omitempty"`
	Event       string            `json:"event"`
	Properties  map[string]string `json:"properties"`
	Context     segmentContext    `json:"context"`
	Timestamp   time.Time         `json:"timestamp"`
}

func (s segmentTracker) Track(event string, properties ...Property) error {
	if s.writeKey == "" {
		return nil // analytics not available
	}

	userID := s.userID
	if userID == "" {
		userID = s.anonID // same fallback as Fabric used
	}

	// Property values are sent as strings, like they were through Fabric
	props := make(map[string]string, len(properties)+1)
	props["tenant"] = s.tenant
	for _, p := range properties {
		props[p.Name] = fmt.Sprint(p.Value)
	}

	body, err := json.Marshal(segmentTrack{
		UserID:      userID,
		AnonymousID: s.anonID,
		Event:       event,
		Properties:  props,
		Context: segmentContext{
			OS: segmentOS{Name: runtime.GOOS, Version: runtime.GOARCH},
		},
		Timestamp: time.Now().UTC(),
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), segmentTrackTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(s.writeKey, "") // the write key is the username; no password
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body) // drain so the connection can be reused
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("segment: unexpected status %s", resp.Status)
	}
	return nil
}
