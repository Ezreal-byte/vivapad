package buildinfo

import (
	"os"
	"testing"

	"github.com/vivaui/viva/update"
)

func TestStableUpdateKeyAndIndependentChannels(t *testing.T) {
	if _, err := update.ParsePublicKey(StablePublicKey); err != nil {
		t.Fatalf("stable public key: %v", err)
	}
	if configured := os.Getenv("VIVAPAD_UPDATE_PUBLIC_KEY"); configured != "" && configured != StablePublicKey {
		t.Fatal("stable build key differs from the stable signing key")
	}
	if Channel == "development" {
		if url, key := UpdateSource("stable"); url != "" || key != "" {
			t.Fatal("development build unexpectedly enabled updates")
		}
		return
	}
	if Channel == "stable" {
		if _, err := update.ParsePublicKey(BetaPublicKey); err != nil {
			t.Fatalf("stable build is missing beta public key: %v", err)
		}
	}
	stableURL, stableKey := UpdateSource("stable")
	betaURL, betaKey := UpdateSource("beta")
	if stableURL == betaURL || stableKey == betaKey || stableURL == "" || betaURL == "" {
		t.Fatal("update channels share a feed or a signing key")
	}
}
