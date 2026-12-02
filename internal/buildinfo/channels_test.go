package buildinfo

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"strings"
	"testing"

	"github.com/vivaui/viva/update"
)

func TestStableUpdateKeyAndIndependentChannels(t *testing.T) {
	if _, err := update.ParsePublicKey(StablePublicKey); err != nil {
		t.Fatalf("stable public key: %v", err)
	}
	if configured := os.Getenv("VIVAPAD_UPDATE_PUBLIC_KEY"); configured != "" {
		pinned, _ := update.ParsePublicKey(StablePublicKey)
		found := false
		for _, key := range checkedPublicKeys(t, configured) {
			found = found || bytes.Equal(key, pinned)
		}
		if !found {
			t.Fatal("stable build keys do not include the pinned stable signing key")
		}
	}
	if Channel == "development" {
		if url, key := UpdateSource("stable"); url != "" || key != "" {
			t.Fatal("development build unexpectedly enabled updates")
		}
		return
	}
	if Channel == "stable" {
		checkedPublicKeys(t, BetaPublicKey)
	}
	stableURL, stableKey := UpdateSource("stable")
	betaURL, betaKey := UpdateSource("beta")
	if stableURL == betaURL || stableKey == betaKey || stableURL == "" || betaURL == "" {
		t.Fatal("update channels share a feed or a signing key")
	}
}

func checkedPublicKeys(t *testing.T, encoded string) []ed25519.PublicKey {
	t.Helper()
	var keys []ed25519.PublicKey
	for _, part := range strings.Split(encoded, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		key, err := update.ParsePublicKey(part)
		if err != nil {
			t.Fatalf("invalid update public key: %v", err)
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		t.Fatal("missing update public keys")
	}
	return keys
}

func TestUpdateSourcePreservesKeyLists(t *testing.T) {
	oldChannel, oldFeed, oldKey, oldBetaKey := Channel, FeedURL, PublicKey, BetaPublicKey
	t.Cleanup(func() {
		Channel, FeedURL, PublicKey, BetaPublicKey = oldChannel, oldFeed, oldKey, oldBetaKey
	})
	for _, channel := range []string{"stable", "beta"} {
		t.Run(channel, func(t *testing.T) {
			Channel, FeedURL = channel, "https://example.invalid/"+channel+"/latest.json"
			PublicKey, BetaPublicKey = "primary,backup", "beta-primary,beta-backup"
			if url, keys := UpdateSource(channel); url != FeedURL || keys != PublicKey {
				t.Fatalf("current source = %q, %q", url, keys)
			}
			if channel == "stable" {
				if url, keys := UpdateSource("beta"); url != BetaFeedURL || keys != BetaPublicKey {
					t.Fatalf("beta source = %q, %q", url, keys)
				}
			}
		})
	}
}
