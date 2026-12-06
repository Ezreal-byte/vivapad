const { test } = require('node:test');
const assert = require('node:assert/strict');
const { formatGroupAnnouncement } = require('./group-notes.cjs');
const { summarizeStats, formatMarkdown } = require('./stats.cjs');
const { validateReleaseNotes, validateBetaSoak } = require('./release-notes.cjs');

test('validateBetaSoak enforces >= 3 days for stable releases and skips beta', () => {
  const now = new Date('2026-12-16T08:00:00Z');
  assert.equal(validateBetaSoak('v1.2.0-beta.1', '# VivaPad v1.2.0-beta.1\n', now), null);

  const ok = [
    '# VivaPad v1.2.0',
    '',
    'Beta soak: v1.2.0-beta.1 since 2026-12-12',
    '',
    '## 中文',
    '### 功能',
    '- 新增崩溃兜底与紧急快照。',
    '',
    '## English',
    '### Features',
    '- Added crash guard and emergency recovery snapshot.',
    '',
  ].join('\n');
  assert.equal(validateReleaseNotes('v1.2.0', ok, { requireSoak: true, now }), 'release-notes/v1.2.0.md');

  const tooShort = ok.replace('2026-12-12', '2026-12-15');
  assert.throws(() => validateReleaseNotes('v1.2.0', tooShort, { requireSoak: true, now }), /minimum is 3 days/);

  const missing = ok.replace('Beta soak: v1.2.0-beta.1 since 2026-12-12\n', '');
  assert.throws(() => validateReleaseNotes('v1.2.0', missing, { requireSoak: true, now }), /soak line/);

  const wrongVersion = ok.replace('v1.2.0-beta.1', 'v1.1.0-beta.3');
  assert.throws(() => validateReleaseNotes('v1.2.0', wrongVersion, { requireSoak: true, now }), /does not match target stable/);
});

test('formatGroupAnnouncement produces concise <= 10 line Chinese summary', () => {
  const notes = [
    '# VivaPad v1.2.0-beta.1',
    '',
    '## 中文',
    '### 功能',
    '- **崩溃兜底**：异常退出前同步保存未保存草稿，重启一键恢复。',
    '- **性能门禁**：新增 `perfbench` 独立基准测试与 CI 回归检查。',
    '- **菜单瘦身**：顶部菜单从 12 个精简到 7 个，高频入口一目了然。',
    '- 第四条不会进入三条亮点。',
    '',
    '## English',
    '### Features',
    '- Crash guard.',
  ].join('\n');
  const out = formatGroupAnnouncement('v1.2.0-beta.1', notes);
  const lines = out.trim().split('\n');
  assert.ok(lines.length <= 10, `expected <= 10 lines, got ${lines.length}`);
  assert.match(lines[0], /VivaPad v1\.2\.0-beta\.1 Beta 尝鲜版/);
  assert.match(out, /1\. 崩溃兜底/);
  assert.match(out, /3\. 菜单瘦身/);
  assert.doesNotMatch(out, /第四条/);
});

test('summarizeStats aggregates platform downloads and external issue ratio', () => {
  const summary = summarizeStats({
    now: new Date('2026-12-16T00:00:00Z'),
    releases: [
      {
        tag_name: 'v1.2.0',
        prerelease: false,
        published_at: '2026-12-16T00:00:00Z',
        assets: [
          { name: 'vivapad-macos-arm64.zip', download_count: 12 },
          { name: 'vivapad-windows-setup.exe', download_count: 20 },
          { name: 'vivapad-linux-amd64.deb', download_count: 5 },
        ],
      },
      {
        tag_name: 'v1.2.0-beta.1',
        prerelease: true,
        published_at: '2026-12-12T00:00:00Z',
        assets: [{ name: 'vivapad-darwin-arm64.zip', download_count: 8 }],
      },
    ],
    issues: [
      { user: { login: 'caichangqing1120' } },
      { user: { login: 'alice' } },
      { user: { login: 'bob' } },
      { user: { login: 'alice' }, pull_request: {} },
    ],
  });
  assert.equal(summary.stableDownloads, 37);
  assert.equal(summary.betaDownloads, 8);
  assert.equal(summary.byPlatform.macOS, 20);
  assert.equal(summary.externalIssues, 2);
  assert.equal(summary.totalIssues, 3);
  assert.equal(summary.externalAuthors, 2);
  const md = formatMarkdown(summary);
  assert.match(md, /66\.7%/);
});
