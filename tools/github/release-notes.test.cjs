const { test } = require('node:test');
const assert = require('node:assert/strict');
const { validateReleaseNotes } = require('./release-notes.cjs');

test('requires a versioned title and concrete changes', () => {
  const notes = '# VivaPad 0.1.0-beta.5\n\n## 中文\n\n### 修复\n\n- 修复无扩展名文件的打开方式。\n\n## English\n\n### Fixes\n\n- Fixed opening files without extensions.\n';
  assert.equal(validateReleaseNotes('0.1.0-beta.5', notes), 'release-notes/0.1.0-beta.5.md');
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('0.1.0-beta.5', '0.1.0-beta.4')), /title/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', '# VivaPad 0.1.0-beta.5\n'), /changes/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('Fixed opening files without extensions.', 'TBD')), /placeholder/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('## 中文', '## 中文版')), /中文/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('## English', '## 英文')), /English/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('### 修复', '### 未分类')), /分类/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('### Fixes', '### Uncategorized')), /categor/);
  assert.throws(() => validateReleaseNotes('0.1.0-beta.5', notes.replace('## 中文', '## TEMP').replace('## English', '## 中文').replace('## TEMP', '## English')), /order/);
});

test('rejects unexpected version paths', () => {
  assert.throws(() => validateReleaseNotes('../private', '# VivaPad ../private\n- Changes\n'), /version/);
  assert.equal(validateReleaseNotes('v0.1.1', '# VivaPad v0.1.1\n\n## 中文\n\n### 功能\n\n- 增加文件关联。\n\n## English\n\n### Features\n\n- Added file associations.\n'), 'release-notes/v0.1.1.md');
});
