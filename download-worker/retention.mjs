// Separate scheduled entry point. This file stays outside the Pages bundle.
import {assetNames, verifyEnvelope} from './src/service.mjs';

const KEEP = 20;
const STABLE = 'gtmux/stable.json';
const PREFIX = 'gtmux/v';
const binary = name => name.endsWith('.tar.gz') || name.endsWith('.zip');
const key = (version, name) => PREFIX + version + '/' + name;

function compare(a, b) {
  const x = a.split('.'), y = b.split('.');
  return x[0] - y[0] || x[1] - y[1] || x[2] - y[2];
}

async function inventory(bucket, stable) {
  const files = new Map(), versions = new Set(), cursors = new Set();
  let cursor;
  // Bound storage operations even if the service repeats a cursor.
  for (let page = 0; page < 12; page++) {
    const result = await bucket.list({prefix: PREFIX, limit: 1000, cursor});
    for (const obj of result.objects) {
      if (files.has(obj.key)) throw Error('Inventory changed during listing');
      files.set(obj.key, obj);
      // Metadata remains forever. Only versions with archives can affect retention.
      if (!binary(obj.key)) continue;
      const match = /^gtmux\/v((?:0|[1-9]\d{0,8})(?:\.(?:0|[1-9]\d{0,8})){2})\/[^/]+$/.exec(obj.key);
      if (match) versions.add(match[1]);
    }
    if (result.truncated === false) {
      const mirrored = [...versions].filter(v => files.has(key(v, 'manifest.json')) && compare(v, stable) <= 0);
      return {files, versions: mirrored.sort((a,b) => compare(b,a))};
    }
    if (!result.cursor || cursors.has(result.cursor)) break;
    cursors.add(result.cursor);
    cursor = result.cursor;
  }
  throw Error('Incomplete R2 listing');
}

async function signed(bucket, path, publicKey) {
  const object = await bucket.get(path);
  if (!object?.etag || object.size > 65536) throw Error('Missing or oversized release metadata');
  const manifest = await verifyEnvelope(await object.arrayBuffer(), publicKey);
  return {manifest, etag: object.etag};
}

async function checkArchive(manifest, request) {
  const tag = 'v' + manifest.version;
  const res = await request('https://api.github.com/repos/chenchaoyi/gtmux/releases/tags/' + tag, {
    redirect: 'error', headers: {'User-Agent': 'gtmux-mirror-retention', Accept: 'application/vnd.github+json'},
  });
  if (res.status !== 200) throw Error('GitHub release unavailable for ' + tag);
  const release = await res.json();
  if (release.tag_name !== tag || release.draft !== false || release.prerelease !== false || !release.published_at)
    throw Error('Expected published release ' + tag);
  for (const name of assetNames(manifest.version).filter(binary)) {
    const matches = release.assets.filter(a => a.name === name);
    const a = matches[0], expected = manifest.assets[name];
    if (matches.length !== 1 || a.state !== 'uploaded' || a.size !== expected.size || a.digest !== 'sha256:' + expected.sha256)
      throw Error('GitHub archive mismatch for ' + name);
  }
}

export async function reconcile(bucket, {apply = false, request = fetch, publicKey, slot = 0} = {}) {
  const stable = await signed(bucket, STABLE, publicKey);
  const current = stable.manifest.version;
  const {files, versions} = await inventory(bucket, current);
  const complete = versions.filter(v => assetNames(v).every(name => files.has(key(v, name))));
  if (complete[0] !== current) throw Error('Stable mirror incomplete');
  const keep = complete.slice(0, KEEP);
  const eligible = versions.filter(v => compare(v, keep.at(-1)) < 0 &&
    assetNames(v).some(name => binary(name) && files.has(key(v, name))));
  if (keep.length < KEEP || !eligible.length) return {current, kept: keep.length, pending: 0};

  // Rotate across backlog so a missing upstream release cannot block every later one.
  const target = eligible[slot % eligible.length];
  const keys = [];
  for (const v of [...keep, target]) {
    const path = key(v, 'manifest.json');
    const {manifest, etag} = await signed(bucket, path, publicKey);
    if (manifest.version !== v || files.get(path).etag !== etag || (v === current && etag !== stable.etag))
      throw Error('Release metadata changed or misplaced');
    // Finish the external lookup before the last R2 checks. A slow GitHub
    // response must not authorize removal using an obsolete object identity.
    if (v === target) {
      await checkArchive(manifest, request);
      if ((await bucket.head(path))?.etag !== etag) throw Error('Release metadata changed during verification');
    }
    for (const name of assetNames(v)) {
      const path = key(v, name), file = files.get(path), expected = manifest.assets[name];
      if (!file && v === target && binary(name)) continue; // Retry partial deletion.
      if (file?.size !== expected.size) throw Error('Incomplete mirror for ' + v);
      if (v !== target || !binary(name)) continue;
      const head = await bucket.head(path);
      const sha = Array.from(new Uint8Array(head?.checksums?.sha256), n => n.toString(16).padStart(2, '0')).join('');
      if (!file.etag || head?.etag !== file.etag || head?.size !== expected.size || sha !== expected.sha256)
        throw Error('Archive changed for ' + v);
      keys.push(path);
    }
  }
  if ((await bucket.head(STABLE))?.etag !== stable.etag) throw Error('Stable changed during retention');
  if (apply === true) {
    await bucket.delete(keys);
    for (const path of keys) {
      if (await bucket.head(path)) throw Error('Incomplete removal for ' + target);
    }
  }
  return {current, kept: keep.length, pending: eligible.length, target, files: keys.length, applied: apply === true};
}

export default {
  async scheduled(event, env) {
    console.log(JSON.stringify(await reconcile(env.RELEASES, {
      apply: env.RETENTION_MODE === 'apply', slot: Math.floor(event.scheduledTime / 900000),
    })));
  },
};
