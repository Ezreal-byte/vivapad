cask "vivapad" do
  arch arm: "arm64", intel: "amd64"

  version "0.5.0"
  sha256 :no_check # Update per GitHub Release asset checksum before publishing tap

  url "https://github.com/caichangqing1120/vivapad/releases/download/v#{version}/VivaPad-#{version}-darwin-#{arch}.zip",
      verified: "github.com/caichangqing1120/vivapad/"
  name "VivaPad"
  desc "Fast, native, lightweight cross-platform Notepad++ alternative built with Go & Viva"
  homepage "https://github.com/caichangqing1120/vivapad"

  app "VivaPad.app"

  zap trash: [
    "~/Library/Application Support/VivaPad",
    "~/Library/Preferences/dev.vivapad.app.plist",
    "~/Library/Saved Application State/dev.vivapad.app.savedState",
  ]
end
