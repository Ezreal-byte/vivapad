'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { generateUIPreviewReport } = require('./ui-preview-report.cjs');

test('generateUIPreviewReport renders HTML gallery and markdown table', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ui-preview-pass-'));
  fs.writeFileSync(path.join(dir, '01.png'), 'pngbytes');
  fs.writeFileSync(
    path.join(dir, 'manifest.json'),
    JSON.stringify({
      generated_at: '2026-12-05T00:00:00Z',
      scenes: [
        {
          id: 'launchpad-light',
          title: 'Empty Launchpad (Light)',
          theme: 'Classic Light',
          file: '01.png',
          width: 2560,
          height: 1600,
          distinct_colors: 142,
          layout_issues: 0,
          elapsed_ms: 48,
          status: 'pass',
        },
      ],
    }),
  );

  const md = generateUIPreviewReport(dir);
  assert.match(md, /Empty Launchpad \(Light\)/);
  assert.match(md, /PASS \(0 issues\)/);
  const html = fs.readFileSync(path.join(dir, 'index.html'), 'utf8');
  assert.match(html, /VivaPad Automated UI Preview/);
  assert.match(html, /src="01\.png"/);
});

test('generateUIPreviewReport rejects scenes with layout issues', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ui-preview-fail-'));
  fs.writeFileSync(path.join(dir, '01.png'), 'pngbytes');
  fs.writeFileSync(
    path.join(dir, 'manifest.json'),
    JSON.stringify({
      scenes: [
        {
          id: 'broken',
          title: 'Broken',
          theme: 'Modern Dark',
          file: '01.png',
          width: 1280,
          height: 800,
          distinct_colors: 50,
          layout_issues: 2,
          elapsed_ms: 20,
          status: 'fail',
        },
      ],
    }),
  );

  assert.throws(() => generateUIPreviewReport(dir), /failed visual or layout verification/);
  assert.equal(fs.existsSync(path.join(dir, 'index.html')), true);
});
