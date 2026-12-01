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
