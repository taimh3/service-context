'use strict';

const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { makeRepo, makeOneflowRepo, ENV } = require('./fixture.cjs');
const { buildContext, bumpFromCommits, applyBump } = require('./context.cjs');
const { classifyBranch, loadConfig, parseTag, compareTags, latestTag } = require('./lib.cjs');

let repo;
before(() => {
  repo = makeOneflowRepo();
});
after(() => repo.cleanup());

const on = (branch) => repo.g('switch', '-q', branch);
const hasWarning = (ctx, pattern) => ctx.warnings.some((w) => pattern.test(w));

test('phân loại nhánh và kiểm tra tên', () => {
  const cfg = loadConfig(null);
  const kind = (name) => classifyBranch(name, cfg);
  assert.deepEqual([kind('main').kind, kind('main').nameValid], ['main', true]);
  assert.deepEqual([kind('feature/BE-4723-vip-discount').kind, kind('feature/BE-4723-vip-discount').nameValid], ['feature', true]);
  assert.equal(kind('fix/BE-10-null-token').nameValid, true);
  assert.equal(kind('hotfix/BE-5010-fix-auth').nameValid, true);
  assert.equal(kind('release/v1.2.0').nameValid, true);
  assert.equal(kind('chore/v1.6.0-exclude-f8').nameValid, true);
  assert.equal(kind('feature/vip-discount').nameValid, false); // thiếu ticket
  assert.equal(kind('feature/BE-4723_VIP').nameValid, false);
  assert.equal(kind('release/1.2.0').nameValid, false);
  assert.equal(kind('hotfix/v1.1.1').nameValid, false); // kiểu đặt tên của slide, không theo chuẩn
  assert.equal(kind('feat/setup').kind, 'unknown');
  assert.equal(kind('develop').kind, 'unknown');
  assert.equal(kind(null).kind, 'detached');
});

test('so sánh tag: bản chính thức lớn hơn rc, monorepo tách theo service', () => {
  const tags = ['v1.0.0', 'v1.2.0-rc.2', 'v1.2.0-rc.10', 'v1.10.0', 'v1.9.3', 'graph-api/v2.0.0', 'not-a-tag'].map(parseTag).filter(Boolean);
  assert.equal(latestTag(tags).name, 'v1.10.0');
  assert.equal(latestTag(tags, { rc: true }).name, 'v1.2.0-rc.10');
  assert.equal(latestTag(tags, { service: 'graph-api' }).name, 'graph-api/v2.0.0');
  assert.equal(latestTag(tags, { service: 'missing' }), null);
  assert.ok(compareTags(parseTag('v1.2.0'), parseTag('v1.2.0-rc.9')) > 0);
});

test('mức tăng SemVer từ Conventional Commits', () => {
  assert.equal(bumpFromCommits(['docs: x', 'chore: y', 'refactor: z']).bump, 'none');
  assert.equal(bumpFromCommits(['fix(auth): x', 'docs: y']).bump, 'patch');
  assert.equal(bumpFromCommits(['perf: faster']).bump, 'patch');
  assert.equal(bumpFromCommits(['fix: x', 'feat(api): y']).bump, 'minor');
  assert.equal(bumpFromCommits(['feat(api)!: drop v1']).bump, 'major');
  assert.equal(bumpFromCommits(['feat: x\n\nBREAKING CHANGE: removed field']).bump, 'major');
  const tag = parseTag('v1.9.3');
  assert.equal(applyBump(tag, 'patch'), 'v1.9.4');
  assert.equal(applyBump(tag, 'minor'), 'v1.10.0');
  assert.equal(applyBump(tag, 'major'), 'v2.0.0');
  assert.equal(applyBump(tag, 'none'), null);
  assert.equal(applyBump(parseTag('graph-api/v1.2.0'), 'patch'), 'graph-api/v1.2.1');
});

test('trên main: phiên bản kế tiếp và cảnh báo', () => {
  on('main');
  const ctx = buildContext(repo.dir);
  assert.equal(ctx.branch.kind, 'main');
  assert.equal(ctx.versions.latestProd, 'v1.0.0');
  assert.equal(ctx.versions.latestRc, 'v1.0.0-rc.2');
  assert.equal(ctx.versions.nextRelease.version, 'v1.1.0'); // có feat kể từ v1.0.0
  assert.equal(ctx.versions.nextRelease.bump, 'minor');
  assert.deepEqual(ctx.versions.nextRelease.counts, { breaking: 0, feat: 1, fix: 1, other: 0 });
  assert.equal(ctx.versions.nextHotfix, 'v1.0.1');
  assert.deepEqual(ctx.open.release, ['release/v1.1.0']);
  assert.ok(hasWarning(ctx, /KHÔNG ĐƯỢC commit/));
  assert.ok(hasWarning(ctx, /Chưa có \.oneflow\.json/));
});

test('nhánh feature: luật, tuổi nhánh, tụt sau main', () => {
  on('feature/BE-1-demo');
  repo.commit('feat: old work', '2020-01-01T00:00:00Z');
  on('main');
  repo.commit('fix: something on main');
  on('feature/BE-1-demo');
  const ctx = buildContext(repo.dir);
  assert.equal(ctx.branch.kind, 'feature');
  assert.equal(ctx.branch.nameValid, true);
  assert.equal(ctx.rules.base, 'main');
  assert.equal(ctx.rules.prTarget, 'main');
  assert.deepEqual(ctx.rules.merge, { required: null, allowed: ['squash', 'merge'] });
  assert.ok(hasWarning(ctx, /vượt mức tối đa 1 tuần/));
  assert.ok(hasWarning(ctx, /NÊN rebase/));
  on('main');
});

test('nhánh release và chore: merge method', () => {
  on('release/v1.1.0');
  const release = buildContext(repo.dir);
  assert.equal(release.branch.kind, 'release');
  assert.deepEqual(release.rules.merge, { required: 'merge', allowed: ['merge'] });
  assert.equal(release.rules.prTarget, 'main');
  repo.g('switch', '-q', '-c', 'chore/v1.1.0-exclude-f8');
  const chore = buildContext(repo.dir);
  assert.equal(chore.rules.base, 'release/v1.1.0');
  assert.equal(chore.rules.prTarget, 'release/v1.1.0');
  on('main');
  repo.g('branch', '-q', '-D', 'chore/v1.1.0-exclude-f8');
});

test('nhánh hotfix: phát hiện tách sai gốc', () => {
  repo.g('switch', '-q', '-c', 'hotfix/BE-9-auth', 'v1.0.0');
  repo.commit('fix: urgent');
  const good = buildContext(repo.dir);
  assert.equal(good.branch.kind, 'hotfix');
  assert.equal(good.rules.base, 'v1.0.0');
  assert.deepEqual(good.rules.merge, { required: 'merge', allowed: ['merge'] });
  assert.ok(!hasWarning(good, /tách từ `main`/));
  assert.deepEqual(good.open.hotfix, ['hotfix/BE-9-auth']);

  repo.g('switch', '-q', '-c', 'hotfix/BE-8-wrong', 'main');
  repo.commit('fix: wrong base');
  assert.ok(hasWarning(buildContext(repo.dir), /Tạo lại nhánh từ tag production/));
  on('main');
  repo.g('branch', '-q', '-D', 'hotfix/BE-9-auth', 'hotfix/BE-8-wrong');
});

test('tên nhánh sai mẫu và nhánh ngoài OneFlow', () => {
  repo.g('switch', '-q', '-c', 'feature/vip-discount');
  assert.ok(hasWarning(buildContext(repo.dir), /sai mẫu `feature\/<ticket-id>-<mô-tả>`/));
  repo.g('switch', '-q', '-c', 'develop');
  assert.ok(hasWarning(buildContext(repo.dir), /không thuộc loại nào của OneFlow/));
  on('main');
  repo.g('branch', '-q', '-D', 'feature/vip-discount', 'develop');
});

test('repo chưa có tag và cấu hình monorepo', () => {
  const fresh = makeRepo();
  try {
    fresh.commit('chore: init');
    const empty = buildContext(fresh.dir);
    assert.equal(empty.versions.latestProd, null);
    assert.equal(empty.versions.nextRelease.bump, 'initial');
    assert.equal(empty.versions.nextHotfix, null);

    fs.writeFileSync(
      path.join(fresh.dir, '.oneflow.json'),
      JSON.stringify({ repoType: 'monorepo', services: ['graph-api', 'auth-api'], environments: { staging: 'stag' } }),
    );
    fresh.g('tag', 'graph-api/v2.3.0');
    fresh.commit('fix: after tag');
    const mono = buildContext(fresh.dir);
    assert.equal(mono.config.source, '.oneflow.json');
    assert.equal(mono.config.stagingEnvironment, 'stag');
    assert.equal(mono.versions['graph-api'].latestProd, 'graph-api/v2.3.0');
    assert.equal(mono.versions['graph-api'].nextRelease.version, 'graph-api/v2.3.1');
    assert.equal(mono.versions['auth-api'].latestProd, null);

    fs.writeFileSync(path.join(fresh.dir, '.oneflow.json'), '{ hỏng');
    assert.ok(hasWarning(buildContext(fresh.dir), /không đọc được/));
  } finally {
    fresh.cleanup();
  }
});

test('CLI: in JSON, thoát 1 khi không phải repo Git', () => {
  const script = path.join(__dirname, 'context.cjs');
  const ok = spawnSync(process.execPath, [script, '--cwd', repo.dir], { env: ENV, encoding: 'utf8' });
  assert.equal(ok.status, 0);
  assert.equal(JSON.parse(ok.stdout).branch.name, 'main');

  const outside = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'oneflow-norepo-')));
  try {
    const bad = spawnSync(process.execPath, [script, '--cwd', outside], { env: ENV, encoding: 'utf8' });
    assert.equal(bad.status, 1);
    assert.match(JSON.parse(bad.stdout).error, /Không phải repo Git/);
  } finally {
    fs.rmSync(outside, { recursive: true, force: true });
  }
});
