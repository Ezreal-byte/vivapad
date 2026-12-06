const { execFileSync } = require('node:child_process');

function classifyPlatform(assetName) {
  const lower = String(assetName || '').toLowerCase();
  if (lower.includes('darwin') || lower.includes('macos') || lower.endsWith('.dmg')) return 'macOS';
  if (lower.includes('windows') || lower.endsWith('.exe') || lower.includes('win64') || lower.includes('win-')) return 'Windows';
  if (lower.includes('linux') || lower.endsWith('.deb') || lower.endsWith('.appimage')) return 'Linux';
  if (lower.endsWith('.patch') || lower.endsWith('.bsdiff')) return 'Delta';
  return 'Other';
}

function summarizeStats({ releases = [], issues = [], maintainers = ['caichangqing1120'], now = new Date() }) {
  const maintainerSet = new Set(maintainers.map(m => String(m).toLowerCase()));
  const byPlatform = { macOS: 0, Windows: 0, Linux: 0, Delta: 0, Other: 0 };
  let stableDownloads = 0;
  let betaDownloads = 0;

  const recentReleases = releases.slice(0, 10).map(rel => {
    const isBeta = Boolean(rel.prerelease) || /-beta\./.test(rel.tag_name || '');
    let total = 0;
    for (const asset of rel.assets || []) {
      const count = Number(asset.download_count || 0);
      total += count;
      const plat = classifyPlatform(asset.name);
      byPlatform[plat] += count;
    }
    if (isBeta) betaDownloads += total;
    else stableDownloads += total;
    return {
      tag: rel.tag_name || 'unknown',
      channel: isBeta ? 'beta' : 'stable',
      downloads: total,
      publishedAt: (rel.published_at || '').slice(0, 10),
    };
  });

  const realIssues = issues.filter(it => !it.pull_request);
  let externalIssues = 0;
  const externalAuthors = new Set();
  for (const it of realIssues) {
    const login = String(it.user?.login || it.author?.login || '').toLowerCase();
    if (login && !maintainerSet.has(login)) {
      externalIssues++;
      externalAuthors.add(login);
    }
  }
  const totalIssues = realIssues.length;
  const externalRatio = totalIssues > 0 ? externalIssues / totalIssues : 0;

  return {
    date: now.toISOString().slice(0, 10),
    stableDownloads,
    betaDownloads,
    totalDownloads: stableDownloads + betaDownloads,
    byPlatform,
    totalIssues,
    externalIssues,
    externalAuthors: externalAuthors.size,
    externalRatio,
    recentReleases,
  };
}

function formatMarkdown(summary) {
  const pct = (summary.externalRatio * 100).toFixed(1);
  const lines = [
    `## ${summary.date} 周报（无遥测 GitHub 指标）`,
    '',
    `- 总下载量（近 10 版）：**${summary.totalDownloads}**（Stable: ${summary.stableDownloads} / Beta: ${summary.betaDownloads}）`,
    `- 平台分布：macOS ${summary.byPlatform.macOS} · Windows ${summary.byPlatform.Windows} · Linux ${summary.byPlatform.Linux} · 增量补丁 ${summary.byPlatform.Delta}`,
    `- 外部 Issue 占比：**${summary.externalIssues} / ${summary.totalIssues}（${pct}%）**，外部反馈人数：${summary.externalAuthors}`,
    '',
    '| 版本 | 通道 | 发布日期 | 下载量 |',
    '| :--- | :--- | :--- | ---: |',
    ...summary.recentReleases.map(r => `| ${r.tag} | ${r.channel} | ${r.publishedAt || '-'} | ${r.downloads} |`),
    '',
  ];
  return lines.join('\n');
}

function fetchViaGH(repo) {
  const releasesRaw = execFileSync('gh', ['api', `repos/${repo}/releases?per_page=10`], { encoding: 'utf8' });
  const issuesRaw = execFileSync('gh', ['api', `repos/${repo}/issues?state=all&per_page=100`], { encoding: 'utf8' });
  return {
    releases: JSON.parse(releasesRaw),
    issues: JSON.parse(issuesRaw),
  };
}

if (require.main === module) {
  try {
    const repo = process.argv[2] || 'caichangqing1120/vivapad';
    const data = fetchViaGH(repo);
    process.stdout.write(formatMarkdown(summarizeStats(data)));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

module.exports = { classifyPlatform, formatMarkdown, summarizeStats };
