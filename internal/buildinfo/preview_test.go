//go:build vivapad_preview

package buildinfo

import "testing"

func TestPreviewIdentity(t *testing.T) {
	if Version != "0.1.0-beta.1" || Channel != "beta" {
		t.Fatalf("preview identity = %q (%q), want 0.1.0-beta.1 (beta)", Version, Channel)
	}
	if FeedURL != "" || PublicKey != "" {
		t.Fatal("preview build must not use the stable update feed")
	}
}
