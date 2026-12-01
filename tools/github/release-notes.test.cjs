const { test } = require('node:test');
const assert = require('node:assert/strict');
const { validateReleaseNotes } = require('./release-notes.cjs');

test('requires a versioned title and concrete changes', () => {
  assert.equal(validateReleaseNotes('0.1.0-beta.5', '# VivaPad 0.1.0-beta.5\n\n## Changes\n\n- Finder can open extensionless files.\n'), 'release-notes/0.1.0-beta.5.md');
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', '# VivaPad 0.1.0-beta.4\n\n- Fixed a bug.\n'), /title/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', '# VivaPad 0.1.0-beta.5\n'), /changes/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', '# VivaPad 0.1.0-beta.5\n\n- TBD\n'), /placeholder/);
});

test('rejects unexpected version paths', () => {
  assert.throws(() => validateReleaseNotes('../private', '# VivaPad ../private\n- Changes\n'), /version/);
  assert.equal(validateReleaseNotes('v0.1.1', '# VivaPad v0.1.1\n\n- Fixed file opening.\n'), 'release-notes/v0.1.1.md');
});
