'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { generateManifests, parseSha256Sums } = require('./generate.cjs');
const { syncPackageRepos } = require('./sync-tap.cjs');

test('generateManifests writes Cask, Scoop, Winget, install.sh, and install.ps1', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'vivapad-pkgmgr-'));
  try {
    const version = '1.0.0';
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

    for (const name of ['vivapad.rb', 'vivapad.json', 'vivapad-winget.yaml', 'install.sh', 'install.ps1']) {
      assert.ok(fs.existsSync(path.join(dir, name)), `missing ${name}`);
    }

    assert.match(outputs['vivapad.rb'], /cask "vivapad" do/);
    assert.match(outputs['vivapad.rb'], /com\.apple\.quarantine/);
    assert.match(outputs['vivapad.rb'], /target: "vp"/);

    const scoop = JSON.parse(outputs['vivapad.json']);
    assert.equal(scoop.version, version);
    assert.equal(scoop.architecture['64bit'].hash, '3'.repeat(64));
    assert.deepEqual(scoop.bin, [
      ['vivapad.exe', 'vivapad'],
      ['vivapad.exe', 'vp'],
    ]);

    assert.match(outputs['vivapad-winget.yaml'], /InstallerType: nullsoft/);
    assert.match(outputs['vivapad-winget.yaml'], new RegExp('4'.repeat(64)));

    // One-line installers pin SHA-256 digests and remove quarantine / Zone.Identifier.
    assert.match(outputs['install.sh'], /com\.apple\.quarantine/);
    assert.match(outputs['install.sh'], new RegExp('1'.repeat(64)));
    assert.match(outputs['install.sh'], new RegExp('5'.repeat(64)));
    assert.match(outputs['install.ps1'], /Unblock-File/);
    assert.match(outputs['install.ps1'], new RegExp('3'.repeat(64)));

    // Verify syncPackageRepos pushes Casks/vivapad.rb and bucket/vivapad.json via Contents API.
    const calls = [];
    const mockFetch = async (url, init) => {
      calls.push({ url, method: init.method, body: init.body ? JSON.parse(init.body) : null });
      if (init.method === 'GET') {
        return { status: 200, json: async () => ({ sha: 'oldsha123' }) };
      }
      return { status: 200, json: async () => ({}) };
    };
    const res = await syncPackageRepos({
      dir,
      version,
      token: 'ghs_test_token',
      tapRepo: 'caichangqing1120/homebrew-tap',
      scoopRepo: 'caichangqing1120/scoop-bucket',
      fetchImpl: mockFetch,
    });
    assert.deepEqual(res.synced, [
      'caichangqing1120/homebrew-tap:Casks/vivapad.rb',
      'caichangqing1120/scoop-bucket:bucket/vivapad.json',
    ]);
    assert.equal(calls.length, 4);
    assert.equal(calls[1].body.sha, 'oldsha123');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('parseSha256Sums rejects malformed checksum lines', () => {
  assert.throws(() => parseSha256Sums('not-a-valid-sha256  file.zip\n'), /Invalid SHA256SUMS/);
});
