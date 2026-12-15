'use strict';
// Test cho script dùng trong workflow (assets/workflows/scripts/oneflow-version.sh) trên repo Git thật có remote.

const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const { execFileSync, spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { makeRepo, ENV } = require('./fixture.cjs');

const SCRIPT = path.join(__dirname, '..', 'assets', 'workflows', 'scripts', 'oneflow-version.sh');

let repo;
let bare;

before(() => {
  repo = makeRepo();
  bare = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'oneflow-remote-')));
  execFileSync('git', ['init', '-q', '--bare', bare], { env: ENV });
  const { g, commit } = repo;
  g('remote', 'add', 'origin', bare);
  commit('chore: init');
  // Bản phát hành v1.0.0 đã chốt và sync-back
  g('switch', '-q', '-c', 'release/v1.0.0');
  commit('fix: tweak');
  g('tag', 'v1.0.0-rc.1');
  g('tag', 'v1.0.0');
  g('switch', '-q', 'main');
  g('merge', '-q', '--no-ff', '-m', 'Merge release/v1.0.0', 'release/v1.0.0');
  g('branch', '-q', '-D', 'release/v1.0.0');
  commit('feat: next');
  g('push', '-q', 'origin', 'main', '--tags');
});

after(() => {
  repo.cleanup();
  fs.rmSync(bare, { recursive: true, force: true });
});

function version(branch) {
  repo.g('fetch', '-q', 'origin', '--tags', '--prune');
  const res = spawnSync('bash', [SCRIPT, branch], { cwd: repo.dir, env: ENV, encoding: 'utf8' });
  if (res.status !== 0) return { error: res.stderr.trim(), status: res.status };
  return Object.fromEntries(res.stdout.trim().split('\n').map((l) => l.split('=')));
}

test('release: phiên bản lấy từ tên nhánh, rc tăng dần, nhận biết đã chốt', () => {
  const { g, commit } = repo;
  g('switch', '-q', '-c', 'release/v1.1.0', 'main');
  g('push', '-q', '-u', 'origin', 'release/v1.1.0');
  assert.deepEqual(version('release/v1.1.0'), {
    kind: 'release', version: 'v1.1.0', released: 'false', head_rc: '', next_rc: 'v1.1.0-rc.1',
  });
  g('tag', 'v1.1.0-rc.1');
  assert.equal(version('release/v1.1.0').head_rc, 'v1.1.0-rc.1');
  commit('fix: qa bug');
  assert.equal(version('release/v1.1.0').head_rc, '');
  assert.equal(version('release/v1.1.0').next_rc, 'v1.1.0-rc.2');
  g('tag', 'v1.1.0-rc.2');
  g('tag', 'v1.1.0');
  assert.equal(version('release/v1.1.0').released, 'true');
  g('push', '-q', 'origin', 'release/v1.1.0', '--tags');
  g('switch', '-q', 'main');
});

test('release: tên nhánh sai mẫu bị từ chối', () => {
  const out = version('release/1.1.0');
  assert.equal(out.status, 1);
  assert.match(out.error, /sai mẫu release\/vX\.Y\.Z/);
});

test('hotfix: PATCH + 1 từ tag gốc, nhận biết đã chốt, chặn tag gốc cũ', () => {
  const { g, commit } = repo;
  g('switch', '-q', '-c', 'hotfix/BE-9-auth', 'v1.1.0');
  commit('fix: urgent');
  g('push', '-q', '-u', 'origin', 'hotfix/BE-9-auth');
  assert.deepEqual(version('hotfix/BE-9-auth'), {
    kind: 'hotfix', version: 'v1.1.1', released: 'false', head_rc: '', next_rc: 'v1.1.1-rc.1',
  });

  // Nhánh fix phụ tách từ hotfix không làm script nhầm tag gốc
  g('tag', 'v1.1.1-rc.1');
  g('tag', 'v1.1.1');
  g('push', '-q', 'origin', '--tags');
  g('push', '-q', 'origin', 'hotfix/BE-9-auth:fix/BE-10-followup');
  const released = version('hotfix/BE-9-auth');
  assert.equal(released.version, 'v1.1.1');
  assert.equal(released.released, 'true');

  // Hotfix thứ hai lại tách từ v1.1.0 trong khi production đã ở v1.1.1
  g('switch', '-q', '-c', 'hotfix/BE-11-late', 'v1.1.0');
  commit('fix: late');
  g('push', '-q', '-u', 'origin', 'hotfix/BE-11-late');
  const stale = version('hotfix/BE-11-late');
  assert.equal(stale.status, 1);
  assert.match(stale.error, /Tag v1\.1\.1 đã tồn tại.*mới nhất: v1\.1\.1/);

  // Hotfix tách từ tag của hotfix trước (chưa sync-back) vẫn tính đúng
  g('switch', '-q', '-c', 'hotfix/BE-12-next', 'v1.1.1');
  commit('fix: another');
  g('push', '-q', '-u', 'origin', 'hotfix/BE-12-next');
  assert.equal(version('hotfix/BE-12-next').version, 'v1.1.2');
  g('switch', '-q', 'main');
});

test('hotfix tách từ main (không có tag) bị từ chối', () => {
  const fresh = makeRepo();
  try {
    fresh.commit('chore: init');
    fresh.g('switch', '-q', '-c', 'hotfix/BE-1-x');
    const res = spawnSync('bash', [SCRIPT, 'hotfix/BE-1-x'], { cwd: fresh.dir, env: ENV, encoding: 'utf8' });
    assert.equal(res.status, 1);
    assert.match(res.stderr, /không chứa tag production/);
  } finally {
    fresh.cleanup();
  }
});

test('nhánh khác bị từ chối', () => {
  const out = version('feature/BE-1-demo');
  assert.equal(out.status, 1);
  assert.match(out.error, /không phải release\/\* hoặc hotfix\/\*/);
});
