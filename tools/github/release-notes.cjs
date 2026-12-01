const fs = require('node:fs');

function validateReleaseNotes(version, content) {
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
  return path;
}

if (require.main === module) {
  try {
    const version = process.argv[2];
    const path = validateReleaseNotes(version, fs.readFileSync(`release-notes/${version}.md`, 'utf8'));
    console.log(path);
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

module.exports = { validateReleaseNotes };
