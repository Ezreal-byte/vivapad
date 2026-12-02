package buildinfo

const (
	StableFeedURL   = "https://github.com/caichangqing1120/vivapad/releases/latest/download/latest.json"
	BetaFeedURL     = "https://github.com/caichangqing1120/vivapad/releases/download/beta-channel/latest.json"
	StablePublicKey = "gZyVDus6Vt+Uvr2wij0eOBDVY9K4aVh+YV5MrtKv8R0="
)

var (
	Version       = "0.1.0"
	Commit        = "unknown"
	Channel       = "development"
	FeedURL       = ""
	PublicKey     = ""
	BetaPublicKey = ""
)

// UpdateSource returns a feed URL and comma-separated Ed25519 public keys,
// with the primary key first and optional backup keys after it.
func UpdateSource(channel string) (string, string) {
	if Channel != "beta" && Channel != "stable" {
		return "", ""
	}
	switch channel {
	case Channel:
		return FeedURL, PublicKey
	case "stable":
		return StableFeedURL, StablePublicKey
	case "beta":
		return BetaFeedURL, BetaPublicKey
	default:
		return "", ""
	}
}
