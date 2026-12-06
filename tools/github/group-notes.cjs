const fs = require('node:fs');

function shortenBullet(line, maxChars = 64) {
  const plain = line
    .replace(/^[-*]\s+/, '')
    .replace(/\*\*(.+?)\*\*/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/\s+/g, ' ')
    .trim();
  if (plain.length <= maxChars) return plain;
  const firstClause = plain.split(/[：:。；;]/)[0].trim();
  if (firstClause.length >= 10 && firstClause.length <= maxChars) {
    return firstClause;
  }
  return `${plain.slice(0, maxChars - 1).trimEnd()}…`;
}

function extractHighlights(content, limit = 3) {
  const zhStart = content.indexOf('\n## 中文\n');
  const enStart = content.indexOf('\n## English\n');
  const section =
    zhStart >= 0
      ? content.slice(zhStart + '\n## 中文\n'.length, enStart > zhStart ? enStart : content.length)
      : content;
  const bullets = section.match(/^[-*]\s+\S.+$/gm) || [];
  return bullets.slice(0, limit).map(b => shortenBullet(b));
}

function formatGroupAnnouncement(version, content, options = {}) {
  if (!/^v?\d+\.\d+\.\d+(?:-beta\.[1-9]\d*)?$/.test(version)) {
    throw new Error(`Invalid version: ${version}`);
  }
  const repo = options.repo || 'caichangqing1120/vivapad';
  const isBeta = /-beta\.[1-9]\d*$/.test(version);
  const tagLabel = isBeta ? 'Beta 尝鲜版' : '稳定版';
  const highlights = extractHighlights(content, 3);
  if (highlights.length === 0) {
    throw new Error(`No highlights found for ${version}`);
  }
  const downloadURL = isBeta
    ? `https://github.com/${repo}/releases/tag/${version}`
    : `https://github.com/${repo}/releases/latest`;
  const lines = [
    `【VivaPad ${version} ${tagLabel}】打开任何文本的最快方式`,
    ...highlights.map((item, idx) => `${idx + 1}. ${item}`),
    isBeta
      ? '更新：偏好设置 → 关于与更新 → 切换到 Beta 通道自动增量升级'
      : '更新：已安装用户可在「关于与更新」一键增量升级',
    `下载：${downloadURL}`,
    '反馈：菜单「帮助 → 反馈问题…」一键复制诊断信息发群里即可（不含任何文件内容）',
  ];
  return `${lines.join('\n')}\n`;
}

if (require.main === module) {
  try {
    const version = process.argv[2];
    const file = process.argv[3] || `release-notes/${version}.md`;
    const content = fs.readFileSync(file, 'utf8');
    process.stdout.write(formatGroupAnnouncement(version, content));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

module.exports = { extractHighlights, formatGroupAnnouncement, shortenBullet };
