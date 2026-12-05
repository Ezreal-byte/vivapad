'use strict';

const fs = require('node:fs');
const path = require('node:path');

async function upsertGitHubFile({ repo, targetPath, content, message, token, fetchImpl = globalThis.fetch }) {
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repo)) {
    throw new Error(`Invalid target repository slug: ${repo}`);
  }
  const apiBase = `https://api.github.com/repos/${repo}/contents/${targetPath}`;
  const headers = {
    Accept: 'application/vnd.github+json',
    Authorization: `Bearer ${token}`,
    'User-Agent': 'vivapad-release-sync/1',
    'X-GitHub-Api-Version': '2022-11-28',
  };

  let existingSha = '';
  const getResp = await fetchImpl(apiBase, { method: 'GET', headers });
  if (getResp.status === 200) {
    const body = await getResp.json();
    if (body && typeof body.sha === 'string') {
      existingSha = body.sha;
    }
  } else if (getResp.status !== 404) {
    throw new Error(`GET ${repo}/${targetPath} failed with HTTP ${getResp.status}`);
  }

  const payload = {
    message,
    content: Buffer.from(content, 'utf8').toString('base64'),
  };
  if (existingSha) {
    payload.sha = existingSha;
  }

  const putResp = await fetchImpl(apiBase, {
    method: 'PUT',
    headers: { ...headers, 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (putResp.status !== 200 && putResp.status !== 201) {
    throw new Error(`PUT ${repo}/${targetPath} failed with HTTP ${putResp.status}`);
  }
}

async function syncPackageRepos({ dir, version, token, tapRepo, scoopRepo, fetchImpl = globalThis.fetch }) {
  if (!token) {
    return { synced: [] };
  }
  const synced = [];
  if (tapRepo) {
    const cask = fs.readFileSync(path.join(dir, 'vivapad.rb'), 'utf8');
    await upsertGitHubFile({
      repo: tapRepo,
      targetPath: 'Casks/vivapad.rb',
      content: cask,
      message: `chore(cask): update vivapad to v${version}`,
      token,
      fetchImpl,
    });
    synced.push(`${tapRepo}:Casks/vivapad.rb`);
  }
  if (scoopRepo) {
    const manifest = fs.readFileSync(path.join(dir, 'vivapad.json'), 'utf8');
    await upsertGitHubFile({
      repo: scoopRepo,
      targetPath: 'bucket/vivapad.json',
      content: manifest,
      message: `chore(scoop): update vivapad to v${version}`,
      token,
      fetchImpl,
    });
    synced.push(`${scoopRepo}:bucket/vivapad.json`);
  }
  return { synced };
}

if (require.main === module) {
  const argv = process.argv.slice(2);
  let dir = '';
  let version = '';
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--dir') dir = argv[++i] || '';
    else if (argv[i] === '--version') version = (argv[++i] || '').replace(/^v/, '');
  }
  syncPackageRepos({
    dir,
    version,
    token: process.env.PACKAGEMGR_TAP_TOKEN || '',
    tapRepo: process.env.HOMEBREW_TAP_REPO || '',
    scoopRepo: process.env.SCOOP_BUCKET_REPO || '',
  }).then(
    ({ synced }) => {
      if (synced.length > 0) {
        console.log(`Synced package manifests: ${synced.join(', ')}`);
      } else {
        console.log('Package tap sync skipped (PACKAGEMGR_TAP_TOKEN or target repos not configured).');
      }
    },
    (err) => {
      console.error(err.message);
      process.exitCode = 1;
    }
  );
}

module.exports = { upsertGitHubFile, syncPackageRepos };
