package updater

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/vivaui/viva/update"
)

// Fixed synthetic seeds are test fixtures, never release signing keys.
func rotationTestKey(seed byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
	return private.Public().(ed25519.PublicKey), private
}

func TestUpdatePublicKeyLists(t *testing.T) {
	primary, _ := rotationTestKey(1)
	backup, _ := rotationTestKey(2)
	first := base64.StdEncoding.EncodeToString(primary)
	second := hex.EncodeToString(backup)
	for _, constructor := range []string{"New", "NewForChannel"} {
		t.Run(constructor, func(t *testing.T) {
			for _, scenario := range []struct {
				name, keys string
				invalid    bool
				missing    bool
			}{
				{name: "single", keys: first},
				{name: "single hex", keys: second},
				{name: "single unpadded base64", keys: base64.RawStdEncoding.EncodeToString(primary)},
				{name: "dual", keys: first + "," + second},
				{name: "empty segments and spaces", keys: " , \t" + first + ",, " + second + " , "},
				{name: "duplicate", keys: first + "," + first},
				{name: "bad", keys: "not-a-key", invalid: true},
				{name: "bad backup", keys: first + ",not-a-key", invalid: true},
				{name: "bad primary", keys: "not-a-key," + second, invalid: true},
				{name: "short key", keys: base64.StdEncoding.EncodeToString(primary[:31]), invalid: true},
				{name: "empty", missing: true},
				{name: "only separators", keys: ", ,\t,", missing: true},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					var engine *Engine
					var err error
					if constructor == "New" {
						engine, err = New(t.TempDir(), "1.0.0", "stable", "https://example.invalid/latest.json", scenario.keys, nil)
					} else {
						engine, err = NewForChannel(t.TempDir(), "1.0.0", "stable", "beta", "https://example.invalid/latest.json", scenario.keys, nil)
					}
					if scenario.missing {
						if engine != nil || !errors.Is(err, ErrNotConfigured) {
							t.Fatalf("missing keys = %v, %v", engine, err)
						}
					} else if scenario.invalid {
						if engine != nil || err == nil || errors.Is(err, ErrNotConfigured) {
							t.Fatalf("invalid key = %v, %v", engine, err)
						}
					} else if err != nil || engine == nil {
						t.Fatalf("valid keys = %v, %v", engine, err)
					}
				})
			}
		})
	}
}

func TestFeedSigningKeyRotation(t *testing.T) {
	primary, primaryPrivate := rotationTestKey(1)
	backup, backupPrivate := rotationTestKey(2)
	_, strangerPrivate := rotationTestKey(3)
	first := base64.StdEncoding.EncodeToString(primary)
	second := hex.EncodeToString(backup)
	for _, channel := range []string{"stable", "beta"} {
		t.Run(channel, func(t *testing.T) {
			for _, scenario := range []struct {
				name, keys string
				signer     ed25519.PrivateKey
				reject     bool
			}{
				{"single primary", first, primaryPrivate, false},
				{"dual primary", first + "," + second, primaryPrivate, false},
				{"dual backup", first + "," + second, backupPrivate, false},
				{"empty segments backup", ", " + first + ",, " + second + ",", backupPrivate, false},
				{"duplicate primary", first + "," + first, primaryPrivate, false},
				{"backup absent", first, backupPrivate, true},
				{"stranger", first + "," + second, strangerPrivate, true},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					var body, signature []byte
					server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						switch r.URL.Path {
						case "/latest.json":
							_, _ = w.Write(body)
						case "/latest.json.sig":
							_, _ = w.Write(signature)
						default:
							t.Error("unexpected request: " + r.URL.Path)
							http.NotFound(w, r)
						}
					}))
					defer server.Close()
					format := update.FormatZIP
					if runtime.GOOS == "linux" {
						format = update.FormatTarGz
					}
					current, next := "1.0.0", "1.1.0"
					if channel == "beta" {
						current, next = "1.1.0-beta.1", "1.1.0-beta.2"
					}
					var err error
					body, err = json.Marshal(update.Feed{
						Schema: update.SchemaVersion, App: AppID, Channel: channel,
						Latest: update.Release{Version: next, Assets: []update.Asset{{
							OS: runtime.GOOS, Arch: runtime.GOARCH, Format: format,
							URL: server.URL + "/full", Size: 1, SHA256: digest([]byte("x")),
						}}},
					})
					if err != nil {
						t.Fatal(err)
					}
					signature = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(scenario.signer, body)))
					engine, err := NewForChannel(t.TempDir(), current, channel, channel, server.URL+"/latest.json", scenario.keys, server.Client())
					if err != nil {
						t.Fatal(err)
					}
					engine.managed = func() bool { return false }
					candidate, err := engine.Check(t.Context())
					if scenario.reject {
						if candidate != nil || !errors.Is(err, update.ErrSignature) {
							t.Fatalf("untrusted signer = %v, %v", candidate, err)
						}
					} else if err != nil || candidate == nil || candidate.Version() != next {
						t.Fatalf("trusted signer = %v, %v", candidate, err)
					}
				})
			}
		})
	}
}
