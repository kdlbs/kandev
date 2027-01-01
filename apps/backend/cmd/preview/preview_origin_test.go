package main

import "testing"

func TestPreviewOriginForSprite(t *testing.T) {
	tests := []struct {
		name       string
		previewURL string
		spriteName string
		want       string
		wantErr    bool
	}{
		{
			name:       "assigned sprite URL",
			previewURL: "https://kandev-pr-2115-abc123.sprites.app",
			spriteName: "kandev-pr-2115",
			want:       "https://kandev-pr-2115-abc123.sprites.app",
		},
		{
			name:       "assigned sprite URL without provider suffix",
			previewURL: "https://kandev-pr-2115.sprites.app",
			spriteName: "kandev-pr-2115",
			want:       "https://kandev-pr-2115.sprites.app",
		},
		{
			name:       "different sprite",
			previewURL: "https://kandev-pr-9999-abc123.sprites.app",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
		{
			name:       "unrelated host",
			previewURL: "https://preview.example",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
		{
			name:       "lookalike sprite prefix",
			previewURL: "https://kandev-pr-21151-abc123.sprites.app",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
		{
			name:       "nested provider domain",
			previewURL: "https://kandev-pr-2115-abc123.evil.sprites.app",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
		{
			name:       "custom port",
			previewURL: "https://kandev-pr-2115-abc123.sprites.app:8443",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
		{
			name:       "non-https url",
			previewURL: "http://kandev-pr-2115-abc123.sprites.app",
			spriteName: "kandev-pr-2115",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := previewOriginForSprite(tt.previewURL, tt.spriteName)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("previewOriginForSprite(%q, %q) = %q, want error", tt.previewURL, tt.spriteName, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("previewOriginForSprite(%q, %q) error = %v", tt.previewURL, tt.spriteName, err)
			}
			if got != tt.want {
				t.Fatalf("previewOriginForSprite(%q, %q) = %q, want %q", tt.previewURL, tt.spriteName, got, tt.want)
			}
		})
	}
}
