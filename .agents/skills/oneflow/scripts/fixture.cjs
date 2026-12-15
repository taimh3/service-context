'use strict';
// Repo Git tạm dùng cho test. Không phải một phần của skill lúc chạy.

const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

// Cô lập khỏi cấu hình Git của máy (ký commit, push.default, hook…).
const ENV = {
  ...process.env,
  GIT_CONFIG_GLOBAL: os.devNull,
  GIT_CONFIG_SYSTEM: os.devNull,
  GIT_AUTHOR_NAME: 'OneFlow Test',
  GIT_AUTHOR_EMAIL: 'oneflow-test@example.com',
  GIT_COMMITTER_NAME: 'OneFlow Test',
  GIT_COMMITTER_EMAIL: 'oneflow-test@example.com',
};
process.env.GIT_CONFIG_GLOBAL = ENV.GIT_CONFIG_GLOBAL;
process.env.GIT_CONFIG_SYSTEM = ENV.GIT_CONFIG_SYSTEM;

function makeRepo() {
  const dir = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'oneflow-test-')));
  const g = (...args) => execFileSync('git', args, { cwd: dir, env: ENV, encoding: 'utf8' }).trim();
  let counter = 0;
  const commit = (message, date) => {
    counter += 1;
    fs.writeFileSync(path.join(dir, `file-${counter}.txt`), `${message}\n`);
    g('add', '-A');
    const env = date ? { ...ENV, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date } : ENV;
    execFileSync('git', ['commit', '-q', '-m', message], { cwd: dir, env });
    return g('rev-parse', 'HEAD');
  };
  g('init', '-q', '-b', 'main');
  return { dir, g, commit, cleanup: () => fs.rmSync(dir, { recursive: true, force: true }) };
}

/**
 * Lịch sử mẫu theo OneFlow:
 *   main:  c1 ─────────────── M(release/v1.0.0) ── feat ── fix
 *            \                /
 *   release:  r0(rc.1) ── r1(v1.0.0)
 * Nhánh có sẵn: feature/BE-1-demo (từ main), release/v1.1.0 (từ main). Kết thúc ở `main`.
 */
function makeOneflowRepo() {
  const repo = makeRepo();
  const { g, commit } = repo;
  commit('chore: init');
  g('switch', '-q', '-c', 'release/v1.0.0');
  commit('fix: first release tweak');
  g('tag', 'v1.0.0-rc.1');
  commit('fix: second release tweak');
  g('tag', 'v1.0.0-rc.2');
  g('tag', 'v1.0.0');
  g('switch', '-q', 'main');
  g('merge', '-q', '--no-ff', '-m', 'Merge release/v1.0.0', 'release/v1.0.0');
  g('branch', '-q', '-D', 'release/v1.0.0');
  commit('feat(checkout): add vip discount behind flag');
  commit('fix(auth): handle null token');
  g('branch', 'feature/BE-1-demo');
  g('branch', 'release/v1.1.0');
  return repo;
}

module.exports = { makeRepo, makeOneflowRepo, ENV };
