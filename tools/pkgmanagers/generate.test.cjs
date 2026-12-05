'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { generateManifests, parseSha256Sums } = require('./generate.cjs');

test('generateManifests writes certificate-free Homebrew Cask, Scoop, and Winget manifests', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'vivapad-pkgmgr-'));
  try {
    const version = '0.9.0';
    const sums = [
      `${'1'.repeat(64)}  vivapad-${version}-darwin-arm64.zip`,
      `${'2'.repeat(64)}  vivapad-${version}-darwin-amd64.zip`,
      `${'3'.repeat(64)}  vivapad-${version}-windows-amd64.zip`,
      `${'4'.repeat(64)}  vivapad-${version}-windows-amd64-setup.exe`,
      `${'5'.repeat(64)}  vivapad-${version}-linux-amd64.tar.gz`,
      `${'6'.repeat(64)}  vivapad_${version}_amd64.deb`,
      `${'7'.repeat(64)}  latest.json`,
      `${'8'.repeat(64)}  latest.json.sig`,
    ].join('\n') + '\n';
    fs.writeFileSync(path.join(dir, 'SHA256SUMS'), sums, 'utf8');

    const outputs = generateManifests({
      dir,
      version,
      repo: 'caichangqing1120/vivapad',
    });

    assert.ok(fs.existsSync(path.join(dir, 'vivapad.rb')));
    assert.ok(fs.existsSync(path.join(dir, 'vivapad.json')));
    assert.ok(fs.existsSync(path.join(dir, 'vivapad-winget.yaml')));

    // Homebrew Cask removes quarantine attribute in postflight for ad-hoc signed bundle.
    assert.match(outputs['vivapad.rb'], /cask "vivapad" do/);
    assert.match(outputs['vivapad.rb'], /com\.apple\.quarantine/);
    assert.match(outputs['vivapad.rb'], /target: "vp"/);
    assert.match(outputs['vivapad.rb'], new RegExp('1'.repeat(64)));
    assert.match(outputs['vivapad.rb'], new RegExp('2'.repeat(64)));

    // Scoop manifest parses cleanly as JSON with exact sha256 and dual vivapad/vp shims.
    const scoop = JSON.parse(outputs['vivapad.json']);
    assert.equal(scoop.version, version);
    assert.equal(scoop.architecture['64bit'].hash, '3'.repeat(64));
    assert.deepEqual(scoop.bin, [
      ['vivapad.exe', 'vivapad'],
      ['vivapad.exe', 'vp'],
    ]);

    // Winget singleton manifest carries uppercase SHA256 and nullsoft installer type.
    assert.match(outputs['vivapad-winget.yaml'], /InstallerType: nullsoft/);
    assert.match(outputs['vivapad-winget.yaml'], new RegExp('4'.repeat(64)));
    assert.match(outputs['vivapad-winget.yaml'], /ManifestVersion: 1\.6\.0/);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('parseSha256Sums rejects malformed checksum lines', () => {
  assert.throws(() => parseSha256Sums('not-a-valid-sha256  file.zip\n'), /Invalid SHA256SUMS/);
});
