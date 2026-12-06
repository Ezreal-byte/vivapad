const fs = require('node:fs');

const SOAK_DAYS_MIN = 3;
const SOAK_LINE_RE = /^Beta soak:\s+(v?\d+\.\d+\.\d+-beta\.[1-9]\d*)\s+since\s+(\d{4}-\d{2}-\d{2})\s*$/m;

function isBetaVersion(version) {
  return /-beta\.[1-9]\d*$/.test(version);
}

function validateBetaSoak(version, content, now = new Date(), minDays = SOAK_DAYS_MIN) {
  if (isBetaVersion(version)) {
    return null;
  }
  const match = content.match(SOAK_LINE_RE);
  if (!match) {
    throw new Error(
      `Stable release notes require a soak line: "Beta soak: ${version}-beta.1 since YYYY-MM-DD"`,
    );
  }
  const [, betaVersion, sinceDate] = match;
  const baseStable = version.replace(/^v/, '');
  const baseBeta = betaVersion.replace(/^v/, '');
  if (!baseBeta.startsWith(`${baseStable}-beta.`)) {
    throw new Error(
      `Beta soak version ${betaVersion} does not match target stable release ${version}`,
    );
  }
  const parsed = new Date(`${sinceDate}T00:00:00Z`);
  if (Number.isNaN(parsed.getTime()) || parsed.toISOString().slice(0, 10) !== sinceDate) {
    throw new Error(`Invalid Beta soak date: ${sinceDate}`);
  }
  const todayUTC = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const elapsedDays = Math.floor((todayUTC - parsed.getTime()) / 86_400_000);
  if (elapsedDays < minDays) {
    throw new Error(
      `Beta soak for ${betaVersion} is only ${elapsedDays} day(s) (since ${sinceDate}); minimum is ${minDays} days`,
    );
  }
  return { betaVersion, sinceDate, elapsedDays };
}

function validateReleaseNotes(version, content, options = {}) {
  if (!/^v?\d+\.\d+\.\d+(?:-beta\.[1-9]\d*)?$/.test(version)) {
    throw new Error('Invalid release version');
  }
  const path = `release-notes/${version}.md`;
  if (!content.startsWith(`# VivaPad ${version}\n`)) {
    throw new Error(`Release notes must start with the versioned title: ${path}`);
  }
  const changes = content.match(/^-\s+\S.+$/gm) || [];
  if (changes.length === 0) {
    throw new Error(`Release notes must include concrete changes: ${path}`);
  }
  if (changes.some(change => /\b(?:TBD|TODO|placeholder)\b/i.test(change))) {
    throw new Error(`Release notes contain a placeholder: ${path}`);
  }
  const chinese = content.indexOf('\n## 中文\n');
  if (chinese < 0) throw new Error(`Release notes require a 中文 section: ${path}`);
  const english = content.indexOf('\n## English\n');
  if (english < 0) throw new Error(`Release notes require an English section: ${path}`);
  if (chinese > english) throw new Error(`Release notes must be in Chinese then English order: ${path}`);
  for (const [section, headings, label] of [
    [content.slice(chinese + '\n## 中文\n'.length, english), /^### (?:功能|优化|修复|验证与注意)$/gm, '分类'],
    [content.slice(english + '\n## English\n'.length), /^### (?:Features|Improvements|Fixes|Validation and notes)$/gm, 'category'],
  ]) {
    const categories = [...section.matchAll(headings)];
    if (categories.length === 0) throw new Error(`Release notes require a ${label}: ${path}`);
    for (const [index, category] of categories.entries()) {
      const next = categories[index + 1]?.index ?? section.length;
      if (!/^[-*] .+/m.test(section.slice(category.index + category[0].length, next))) {
        throw new Error(`Release notes require changes under each ${label}: ${path}`);
      }
    }
  }
  if (options.requireSoak) {
    validateBetaSoak(version, content, options.now, options.minSoakDays);
  }
  return path;
}

if (require.main === module) {
  try {
    const args = process.argv.slice(2);
    const requireSoak = args.includes('--require-soak');
    const version = args.find(a => !a.startsWith('--'));
    const path = validateReleaseNotes(version, fs.readFileSync(`release-notes/${version}.md`, 'utf8'), { requireSoak });
    console.log(path);
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

module.exports = { SOAK_DAYS_MIN, validateBetaSoak, validateReleaseNotes };
