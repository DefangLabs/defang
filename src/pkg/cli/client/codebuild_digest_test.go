package client

import "testing"

func TestGetCodeBuildImage(t *testing.T) {
	tests := []struct {
		name            string
		preferCdVersion string
		expectedImage   string
		expectError     bool
	}{
		{
			name:            "CD image with sidecar digest",
			preferCdVersion: "defanglabs/defang-cd@sha256:d8e81699a137b28db107888b43415abdbe3722e3f1f738bcebc90502a8415160",
			expectedImage:   "defanglabs/defang-cd@sha256:a8765ab07e5b9f508176b9f28493ed799fa8eaf704ea0dc3e1c94c39770495b3",
			expectError:     false,
		},
		{
			name:            "CD image with tag and sidecar digest",
			preferCdVersion: "defanglabs/defang-cd:blah@sha256:d8e81699a137b28db107888b43415abdbe3722e3f1f738bcebc90502a8415160",
			expectedImage:   "defanglabs/defang-cd@sha256:a8765ab07e5b9f508176b9f28493ed799fa8eaf704ea0dc3e1c94c39770495b3",
			expectError:     false,
		},
		{
			name:            "CD image with CodeBuild digest",
			preferCdVersion: "defanglabs/defang-cd@sha256:notfound",
			expectedImage:   "",
			expectError:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			image, err := codeBuildImage(tt.preferCdVersion)
			if tt.expectError {
				if err == nil {
					t.Errorf("expected an error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if image != tt.expectedImage {
					t.Errorf("expected image %s but got %s", tt.expectedImage, image)
				}
			}
		})
	}
}
