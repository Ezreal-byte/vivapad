'use strict';

const fs = require('node:fs');
const path = require('node:path');

function parseSha256Sums(content) {
  const sums = new Map();
  for (const rawLine of String(content).split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    const match = /^([0-9a-fA-F]{64})\s+\*?([^\s/\\]+)$/.exec(line);
    if (!match) {
      throw new Error(`Invalid SHA256SUMS entry: ${line}`);
    }
    sums.set(match[2], match[1].toLowerCase());
  }
  return sums;
}

function requireDigest(sums, assetName) {
  const digest = sums.get(assetName);
  if (!digest) {
    throw new Error(`Missing SHA-256 digest for release asset: ${assetName}`);
  }
  return digest;
}

function generateHomebrewCask({ version, repo, darwinArm64Sha, darwinAmd64Sha }) {
  return `cask "vivapad" do
  version "${version}"

  on_arm do
    sha256 "${darwinArm64Sha}"
    url "https://github.com/${repo}/releases/download/v#{version}/vivapad-#{version}-darwin-arm64.zip"
  end
  on_intel do
    sha256 "${darwinAmd64Sha}"
    url "https://github.com/${repo}/releases/download/v#{version}/vivapad-#{version}-darwin-amd64.zip"
  end

  name "VivaPad"
  desc "Fast, lightweight cross-platform native text and log editor"
  homepage "https://github.com/${repo}"

  depends_on macos: ">= :ventura"

  app "VivaPad.app"
  binary "#{appdir}/VivaPad.app/Contents/MacOS/vivapad", target: "vp"

  postflight do
    system_command "/usr/bin/xattr",
                   args: ["-dr", "com.apple.quarantine", "#{appdir}/VivaPad.app"],
                   sudo: false
  end

  zap trash: [
    "~/Library/Application Support/VivaPad",
    "~/Library/Preferences/dev.vivapad.app.plist",
  ]
end
`;
}

function generateScoopManifest({ version, repo, windowsZipSha }) {
  const manifest = {
    version,
    description: 'Fast, lightweight cross-platform native text and log editor',
    homepage: `https://github.com/${repo}`,
    license: 'MIT',
    architecture: {
      '64bit': {
        url: `https://github.com/${repo}/releases/download/v${version}/vivapad-${version}-windows-amd64.zip`,
        hash: windowsZipSha,
      },
    },
    bin: [
      ['vivapad.exe', 'vivapad'],
      ['vivapad.exe', 'vp'],
    ],
    shortcuts: [['vivapad.exe', 'VivaPad']],
    checkver: 'github',
    autoupdate: {
      architecture: {
        '64bit': {
          url: `https://github.com/${repo}/releases/download/v$version/vivapad-$version-windows-amd64.zip`,
        },
      },
    },
  };
  return JSON.stringify(manifest, null, 2) + '\n';
}

function generateWingetManifest({ version, repo, windowsSetupSha }) {
  const publisher = repo.split('/')[0] || 'VivaPad';
  return `# yaml-language-server: $schema=https://aka.ms/winget-manifest.singleton.1.6.0.schema.json
PackageIdentifier: ${publisher}.VivaPad
PackageVersion: ${version}
PackageLocale: en-US
Publisher: ${publisher}
PackageName: VivaPad
PackageUrl: https://github.com/${repo}
License: MIT
ShortDescription: Fast, lightweight cross-platform native text and log editor
Commands:
  - vivapad
  - vp
Installers:
  - Architecture: x64
    InstallerType: nullsoft
    InstallerUrl: https://github.com/${repo}/releases/download/v${version}/vivapad-${version}-windows-amd64-setup.exe
    InstallerSha256: ${windowsSetupSha.toUpperCase()}
ManifestType: singleton
ManifestVersion: 1.6.0
`;
}

function generateManifests({ dir, version, repo }) {
  if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(version)) {
    throw new Error(`Expected stable semver X.Y.Z, got: ${version}`);
  }
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repo)) {
    throw new Error(`Expected owner/repo slug, got: ${repo}`);
  }
  const sumsPath = path.join(dir, 'SHA256SUMS');
  const sums = parseSha256Sums(fs.readFileSync(sumsPath, 'utf8'));

  const darwinArm64Sha = requireDigest(sums, `vivapad-${version}-darwin-arm64.zip`);
  const darwinAmd64Sha = requireDigest(sums, `vivapad-${version}-darwin-amd64.zip`);
  const windowsZipSha = requireDigest(sums, `vivapad-${version}-windows-amd64.zip`);
  const windowsSetupSha = requireDigest(sums, `vivapad-${version}-windows-amd64-setup.exe`);
  requireDigest(sums, `vivapad-${version}-linux-amd64.tar.gz`);
  requireDigest(sums, `vivapad_${version}_amd64.deb`);

  const outputs = {
    'vivapad.rb': generateHomebrewCask({ version, repo, darwinArm64Sha, darwinAmd64Sha }),
    'vivapad.json': generateScoopManifest({ version, repo, windowsZipSha }),
    'vivapad-winget.yaml': generateWingetManifest({ version, repo, windowsSetupSha }),
  };

  for (const [filename, content] of Object.entries(outputs)) {
    fs.writeFileSync(path.join(dir, filename), content, 'utf8');
  }
  return outputs;
}

function parseCliArgs(argv) {
  const opts = { dir: '', version: '', repo: '' };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--dir') opts.dir = argv[++i] || '';
    else if (arg === '--version') opts.version = (argv[++i] || '').replace(/^v/, '');
    else if (arg === '--repo') opts.repo = argv[++i] || '';
    else throw new Error(`Unknown argument: ${arg}`);
  }
  if (!opts.dir || !opts.version || !opts.repo) {
    throw new Error('Usage: node tools/pkgmanagers/generate.cjs --dir <releaseDir> --version <X.Y.Z> --repo <owner/repo>');
  }
  return opts;
}

if (require.main === module) {
  try {
    const opts = parseCliArgs(process.argv.slice(2));
    generateManifests(opts);
  } catch (err) {
    console.error(err.message);
    process.exitCode = 1;
  }
}

module.exports = {
  parseSha256Sums,
  generateHomebrewCask,
  generateScoopManifest,
  generateWingetManifest,
  generateManifests,
};
