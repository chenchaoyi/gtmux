import {test} from 'node:test';
import assert from 'node:assert/strict';
import {generateKeyPairSync, sign, webcrypto} from 'node:crypto';
import {assetNames} from '../src/service.mjs';
import worker, {reconcile} from '../retention.mjs';

globalThis.crypto ??= webcrypto;
const {privateKey, publicKey} = generateKeyPairSync('rsa', {
  modulusLength: 3072, publicKeyEncoding: {type: 'spki', format: 'pem'},
});
const stable = 'gtmux/stable.json';
const sha256 = 'aa'.repeat(32);
const old = 'gtmux/v1.0.2/';
const targets = assetNames('1.0.2').slice(0, 5).map(n => old + n);

function fixture() {
  const objects = new Map();
  const deleted = [];
  // v2 and v4..23 are complete, v3 is partial and v24 is ahead of stable.
  for (let i = 24; i >= 2; i--) {
    const version = '1.0.' + i;
    const names = assetNames(version);
    const payload = Buffer.from(JSON.stringify({
      schema: 1, version, source_commit: 'a'.repeat(40), installer_source: 'b'.repeat(40),
      published_at: '2026-12-01T00:00:00Z',
      assets: Object.fromEntries(names.map(n => [n, {size: 11, sha256}])),
    }));
    const bytes = Buffer.from(JSON.stringify({
      payload: payload.toString('base64'), signature: sign('RSA-SHA256', payload, privateKey).toString('base64'),
    }));
    const prefix = 'gtmux/v' + version + '/';
    objects.set(prefix + 'manifest.json', {etag: version, size: bytes.length, arrayBuffer: async () => bytes});
    for (const name of names) objects.set(prefix + name, {etag: name, size: 11, checksums: {sha256: Buffer.from(sha256,'hex')}});
  }
  objects.set(stable, objects.get('gtmux/v1.0.23/manifest.json'));
  objects.delete('gtmux/v1.0.3/manifest.json');
  objects.set(old + 'other.zip', {size: 12});
  const bucket = {
    list: async ({cursor = 0}) => {
      const sorted = [...objects.keys()].sort();
      const page = sorted.slice(cursor,cursor+30);
      return {objects: page.map(key => ({key, ...objects.get(key)})), cursor: cursor+30, truncated: cursor+30 < sorted.length};
    },
    head: async key => objects.get(key),
    get: async key => objects.get(key),
    delete: async keys => {deleted.push(...keys); for (const k of keys) objects.delete(k);},
  };
  const release = {
    tag_name: 'v1.0.2', draft: false, prerelease: false, published_at: '2026-12-01T00:00:00Z',
    assets: targets.map(k => ({name: k.slice(old.length), size: 11, digest: 'sha256:' + sha256, state:'uploaded'})),
  };
  const request = async (url, init) => {
    assert.equal(url,'https://api.github.com/repos/chenchaoyi/gtmux/releases/tags/v1.0.2');
    assert.equal(init.redirect, 'error');
    return Response.json(release);
  };
  const run = (options = {}) => reconcile(bucket, {publicKey, request, apply:true, ...options});
  return {objects, bucket, release, deleted, run};
}

test('retention keeps twenty numeric versions and preserves metadata across pages', async () => {
  const {objects, deleted, run} = fixture();
  const expected = [...objects.keys()].filter(k => !targets.includes(k));
  assert.equal((await run()).target, '1.0.2');
  assert.equal((await run()).pending, 0);
  assert.deepEqual(deleted, targets);
  assert.deepEqual([...objects.keys()], expected);
});

test('retention refuses invalid signatures and missing or mismatched archives', async () => {
  const {release, objects, deleted, run} = fixture();
  for (const patch of [{draft:true}, {prerelease:true}, {tag_name:'v1.0.3'}, {assets:[]},
    ...[{digest:'sha256:'+'0'.repeat(64)}, {size:12}, {state:'open'}].map(fields => ({
      assets: [{...release.assets[0], ...fields}, ...release.assets.slice(1)],
    }))]) {
    await assert.rejects(run({request:async () => Response.json({...release, ...patch})}), /GitHub|published/);
  }
  await assert.rejects(run({request:async () => new Response(null,{status:403})}), /unavailable/);
  objects.get(targets[0]).checksums = {};
  await assert.rejects(run(), /Archive changed/);
  objects.get(old + 'manifest.json').arrayBuffer = async () => Buffer.from('bad');
  await assert.rejects(run(), /metadata/);
  objects.get(stable).arrayBuffer = async () => Buffer.from('{"payload":"YQ==","signature":"YQ=="}');
  await assert.rejects(run(), /signature/);
  assert.deepEqual(deleted, []);
});

test('retention fails closed on pointer or cursor changes and resumes partial cleanup', async () => {
  assert.equal(worker.fetch, undefined);
  const {objects, bucket, deleted, run} = fixture();
  objects.delete(targets[0]);
  assert.equal((await run({apply:false})).files, 4);
  const head = bucket.head;
  bucket.head = path => path === stable ? {etag:'next'} : head(path);
  await assert.rejects(run(), /Stable changed/);
  bucket.head = head;
  const list = bucket.list;
  bucket.list = () => ({truncated:true, cursor:'same', objects:[]});
  await assert.rejects(run(), /Incomplete R2/);
  bucket.list = list;
  assert.deepEqual(deleted, []);
  await run();
  assert.deepEqual(deleted, targets.slice(1));
});

test('retention rechecks candidates after GitHub and verifies the delete result', async () => {
  for (const path of [targets[0], old + 'manifest.json']) {
    const {run, objects, release, deleted} = fixture();
    await assert.rejects(run({request: async () => {
      objects.set(path, {...objects.get(path), etag: 'different'});
      return Response.json(release);
    }}), /changed/i);
    assert.deepEqual(deleted, []);
  }
  const missing = fixture();
  delete missing.objects.get(targets[0]).etag;
  await assert.rejects(missing.run(), /changed/i);
  assert.deepEqual(missing.deleted, []);

  const {bucket, run, deleted} = fixture();
  const remove = bucket.delete;
  bucket.delete = keys => remove(keys.slice(0, 2));
  await assert.rejects(run(), /incomplete removal/i);
  assert.deepEqual(deleted, targets.slice(0, 2));
  bucket.delete = remove;
  assert.equal((await run()).files, 3);
  assert.deepEqual(deleted, targets);
  assert.equal((await run()).pending, 0);
});
