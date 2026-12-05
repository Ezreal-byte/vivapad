'use strict';

const fs = require('node:fs');
const path = require('node:path');

function escapeHtml(value) {
  return String(value ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function generateUIPreviewReport(dir) {
  if (!dir) {
    throw new Error('Missing preview directory argument');
  }
  const manifestPath = path.join(dir, 'manifest.json');
  if (!fs.existsSync(manifestPath)) {
    throw new Error(`Preview manifest not found: ${manifestPath}`);
  }
  const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'));
  const scenes = Array.isArray(manifest.scenes) ? manifest.scenes : [];
  if (scenes.length === 0) {
    throw new Error(`No preview scenes recorded in ${manifestPath}`);
  }

  let failed = 0;
  for (const scene of scenes) {
    if (!scene.file || !fs.existsSync(path.join(dir, scene.file))) {
      throw new Error(`Missing screenshot file for scene "${scene.id}": ${scene.file}`);
    }
    if (scene.status !== 'pass' || (scene.layout_issues ?? 0) > 0) {
      failed++;
    }
  }

  const cardsHtml = scenes
    .map((scene) => {
      const pass = scene.status === 'pass' && (scene.layout_issues ?? 0) === 0;
      const badgeClass = pass ? 'badge pass' : 'badge fail';
      const badgeText = pass ? 'PASS' : 'FAIL';
      return `<article class="card">
  <header>
    <div>
      <h2>${escapeHtml(scene.title || scene.id)}</h2>
      <p class="meta">${escapeHtml(scene.theme)} · ${escapeHtml(scene.width)}×${escapeHtml(scene.height)} · ${escapeHtml(scene.distinct_colors)} colors · ${escapeHtml(scene.elapsed_ms)} ms</p>
    </div>
    <span class="${badgeClass}">${badgeText}</span>
  </header>
  <a href="${escapeHtml(scene.file)}" target="_blank" rel="noopener">
    <img src="${escapeHtml(scene.file)}" alt="${escapeHtml(scene.title || scene.id)}" loading="lazy" />
  </a>
</article>`;
    })
    .join('\n');

  const html = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>VivaPad Automated UI Preview Gallery</title>
<style>
  :root { color-scheme: light dark; --bg: #0f172a; --card: #1e293b; --border: #334155; --text: #f1f5f9; --muted: #94a3b8; }
  body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: var(--bg); color: var(--text); padding: 28px; }
  .wrap { max-width: 1440px; margin: 0 auto; }
  h1 { margin: 0 0 6px; font-size: 22px; }
  .sub { margin: 0 0 22px; color: var(--muted); font-size: 13px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(520px, 1fr)); gap: 20px; }
  .card { background: var(--card); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }
  .card header { display: flex; align-items: center; justify-content: space-between; padding: 12px 16px; border-bottom: 1px solid var(--border); gap: 12px; }
  .card h2 { margin: 0; font-size: 14px; font-weight: 600; }
  .meta { margin: 3px 0 0; font-size: 12px; color: var(--muted); }
  .badge { font-size: 11px; font-weight: 700; padding: 3px 8px; border-radius: 999px; }
  .badge.pass { background: rgba(16, 185, 129, 0.16); color: #34d399; border: 1px solid rgba(52, 211, 153, 0.35); }
  .badge.fail { background: rgba(239, 68, 68, 0.18); color: #f87171; border: 1px solid rgba(248, 113, 113, 0.4); }
  .card img { display: block; width: 100%; height: auto; background: #000; }
</style>
</head>
<body>
<div class="wrap">
  <h1>VivaPad Automated UI Preview &amp; Layout Verification</h1>
  <p class="sub">${scenes.length} rendered scenes verified · ${failed} failed · generated ${escapeHtml(manifest.generated_at || '')}</p>
  <div class="grid">
${cardsHtml}
  </div>
</div>
</body>
</html>
`;

  fs.writeFileSync(path.join(dir, 'index.html'), html, 'utf8');

  const lines = [
    '## Automated UI Preview & Layout Verification',
    '',
    '| Scene | Theme | Resolution | Distinct Colors | Layout Check | Elapsed |',
    '| :--- | :--- | :--- | ---: | :---: | ---: |',
  ];
  for (const scene of scenes) {
    const pass = scene.status === 'pass' && (scene.layout_issues ?? 0) === 0;
    const badge = pass ? 'PASS (0 issues)' : `FAIL (${scene.layout_issues ?? 0} issues)`;
    lines.push(
      `| ${scene.title || scene.id} | ${scene.theme} | ${scene.width}×${scene.height} | ${scene.distinct_colors} | ${badge} | ${scene.elapsed_ms} ms |`,
    );
  }
  lines.push('');

  if (failed > 0) {
    throw new Error(`${failed} UI preview scene(s) failed visual or layout verification`);
  }
  return lines.join('\n');
}

if (require.main === module) {
  try {
    const markdown = generateUIPreviewReport(process.argv[2]);
    process.stdout.write(markdown);
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

module.exports = { generateUIPreviewReport };
