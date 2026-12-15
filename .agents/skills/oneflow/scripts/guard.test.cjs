'use strict';

const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { makeRepo, makeOneflowRepo, ENV } = require('./fixture.cjs');
const { check, stripHeredocs } = require('./guard.cjs');

let repo;
before(() => {
  repo = makeOneflowRepo();
});
after(() => repo.cleanup());

const on = (branch) => repo.g('switch', '-q', branch);
const blocked = (command, rule, cwd = repo.dir) => {
  const verdict = check(command, cwd);
  assert.equal(verdict.blocked, true, `phải bị chặn: ${command}`);
  assert.equal(verdict.rule, rule, `sai luật cho: ${command}`);
  assert.match(verdict.message, new RegExp(`\\[OneFlow ${rule}\\]`));
};
const allowed = (command, cwd = repo.dir) => {
  const verdict = check(command, cwd);
  assert.equal(verdict.blocked, false, `không được chặn: ${command}\n${verdict.message || ''}`);
};

test('G1: commit trên main bị chặn, trên nhánh làm việc thì không', () => {
  on('main');
  blocked('git commit -m "feat: x"', 'G1');
  blocked('git add -A && git commit -m "feat: x"', 'G1');
  blocked('git -c user.name=x commit --amend --no-edit', 'G1');
  allowed('git switch -c feature/BE-2-new && git commit -m "feat: x"');
  allowed('git checkout -b fix/BE-3-bug && git add . && git commit -m "fix: y"');
  on('feature/BE-1-demo');
  allowed('git commit -m "feat: x"');
  blocked('git switch main && git commit -m "feat: x"', 'G1');
  on('main');
});

test('G1: commit đầu tiên của repo mới được phép', () => {
  const fresh = makeRepo();
  try {
    allowed('git commit -m "chore: init"', fresh.dir);
  } finally {
    fresh.cleanup();
  }
});

test('G1: nội dung trong chuỗi và heredoc không bị coi là lệnh', () => {
  on('feature/BE-1-demo');
  allowed('git commit -m "docs: explain why git push origin main is forbidden"');
  allowed('echo "git tag v1.0.0"');
  allowed("cat > NOTES.md <<'EOF'\ngit push origin main\ngit tag v9.9.9\nEOF");
  allowed('git commit -m "$(cat <<\'EOF\'\nfeat: x\n\ngit tag v2.0.0\nEOF\n)"');
  assert.equal(stripHeredocs("a <<EOF\nbody\nEOF\nb"), 'a <<EOF\nb');
  assert.equal(stripHeredocs('grep x <<< "git tag v1.0.0"\nb'), 'grep x <<< "git tag v1.0.0"\nb');
  on('main');
});

test('G2: push vào main', () => {
  on('main');
  blocked('git push', 'G2');
  blocked('git push origin', 'G2');
  blocked('git push origin main', 'G2');
  blocked('git push -u origin main', 'G2');
  blocked('git push origin HEAD', 'G2');
  blocked('git push origin HEAD:main', 'G2');
  blocked('git push origin feature/BE-1-demo:refs/heads/main', 'G2');
  blocked('git push --all origin', 'G2');
  blocked('git push origin --delete main', 'G2');
  blocked('bash -c "git push origin main"', 'G2');
  blocked('git status; git push origin main', 'G2');
  on('feature/BE-1-demo');
  blocked('git push origin main', 'G2');
  allowed('git push');
  allowed('git push -u origin HEAD');
  allowed('git push origin feature/BE-1-demo');
  allowed('git push origin --delete feature/BE-1-demo');
  allowed('git push origin --delete release/v1.0.0');
  on('main');
});

test('G2: theo dõi cd và git -C', () => {
  on('main');
  const elsewhere = os.tmpdir();
  blocked(`cd ${repo.dir} && git push`, 'G2', elsewhere);
  blocked(`git -C ${repo.dir} push`, 'G2', elsewhere);
  blocked('git push origin main', 'G2', elsewhere); // đích nêu rõ thì không cần biết repo
  allowed('git push', elsewhere); // không phải repo: không đủ dữ kiện, cho qua
});

test('G2: push.default=upstream với upstream là main', () => {
  const bare = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'oneflow-remote-')));
  try {
    spawnSync('git', ['init', '-q', '--bare', bare], { env: ENV });
    repo.g('remote', 'add', 'origin', bare);
    repo.g('push', '-q', 'origin', 'main');
    repo.g('switch', '-q', '-c', 'feature/BE-7-track', 'origin/main');
    allowed('git push');
    repo.g('config', 'push.default', 'upstream');
    blocked('git push', 'G2');
  } finally {
    repo.g('config', '--unset', 'push.default');
    on('main');
    repo.g('branch', '-q', '-D', 'feature/BE-7-track');
    repo.g('remote', 'remove', 'origin');
    fs.rmSync(bare, { recursive: true, force: true });
  }
});

test('G3: force-push vào main và release/*', () => {
  on('feature/BE-1-demo');
  blocked('git push --force origin main', 'G3');
  blocked('git push -f origin release/v1.1.0', 'G3');
  blocked('git push --force-with-lease origin release/v1.1.0', 'G3');
  blocked('git push origin +release/v1.1.0', 'G3');
  blocked('git push -fu origin HEAD:release/v1.1.0', 'G3');
  allowed('git push --force-with-lease');
  allowed('git push -f origin feature/BE-1-demo');
  allowed('git push origin release/v1.1.0');
  on('release/v1.1.0');
  blocked('git push --force', 'G3');
  allowed('git push');
  on('main');
});

test('G4: tạo, đẩy, xóa tag phiên bản', () => {
  on('feature/BE-1-demo');
  blocked('git tag v1.2.0', 'G4');
  blocked('git tag -a v1.2.0 -m "release"', 'G4');
  blocked('git tag -am "release" v1.2.0', 'G4');
  blocked('git tag -a v1.2.0 -m "-d"', 'G4');
  blocked('git tag v1.2.0-rc.1', 'G4');
  blocked('git tag graph-api/v1.2.0', 'G4');
  blocked('git tag -f v1.0.0 HEAD', 'G4');
  blocked('git push --tags', 'G4');
  blocked('git push origin --follow-tags', 'G4');
  blocked('git push origin v1.2.0', 'G4');
  blocked('git push origin tag v1.2.0', 'G4');
  blocked('git push origin refs/tags/v1.2.0', 'G4');
  blocked('git push origin HEAD:refs/tags/graph-api/v1.2.0', 'G4');
  blocked('git push origin :refs/tags/v1.0.0', 'G4');
  blocked('git push origin --delete v1.0.0', 'G4');
  blocked('gh release create v1.2.0 --generate-notes', 'G4');
  blocked('gh release delete v1.0.0 --cleanup-tag', 'G4');
  allowed('git tag');
  allowed("git tag -l 'v*'");
  allowed('git tag --list --sort=-v:refname');
  allowed('git tag --points-at HEAD');
  allowed('git tag -d v1.2.0'); // xóa tag cục bộ lỡ tạo
  allowed('git tag backup-before-rebase');
  allowed('git fetch origin --tags');
  allowed('git push origin release/v1.2.0'); // nhánh release, không phải tag
  allowed('gh release view v1.0.0');
  allowed('gh release list');
  on('main');
});

test('G5: hotfix phải tách từ tag production', () => {
  on('main');
  blocked('git switch -c hotfix/BE-9-auth', 'G5');
  blocked('git switch -c hotfix/BE-9-auth main', 'G5');
  blocked('git checkout -b hotfix/BE-9-auth', 'G5');
  blocked('git branch hotfix/BE-9-auth', 'G5');
  blocked('git branch hotfix/BE-9-auth main', 'G5');
  blocked('git switch -c hotfix/BE-9-auth v1.0.0-rc.1', 'G5');
  blocked('git worktree add -b hotfix/BE-9-auth ../wt main', 'G5');
  blocked('git fetch origin && git switch -c hotfix/BE-9-auth feature/BE-1-demo', 'G5');
  allowed('git switch -c hotfix/BE-9-auth v1.0.0');
  allowed('git checkout -b hotfix/BE-9-auth v1.0.0');
  allowed('git branch hotfix/BE-9-auth refs/tags/v1.0.0');
  allowed('git checkout v1.0.0 && git switch -c hotfix/BE-9-auth');
  allowed('git worktree add -b hotfix/BE-9-auth ../wt v1.0.0');
  allowed(`git switch -c hotfix/BE-9-auth ${repo.g('rev-parse', 'v1.0.0')}`); // SHA của tag
  allowed('git fetch origin --tags && git switch -c hotfix/BE-9-auth v9.9.9'); // tag chưa có ở máy
  allowed('git switch -c feature/BE-5-thing');
  allowed('git branch -d hotfix/BE-9-auth');
  allowed('git branch --list "hotfix/*"');
});

test('G6: squash/rebase PR của release và hotfix', () => {
  on('release/v1.1.0');
  blocked('gh pr merge --squash', 'G6');
  blocked('gh pr merge --rebase --delete-branch', 'G6');
  blocked('gh pr merge -s', 'G6');
  allowed('gh pr merge --merge');
  allowed('gh pr merge 42 --squash'); // PR theo số: không biết nhánh nguồn nếu không gọi mạng
  on('feature/BE-1-demo');
  blocked('gh pr merge release/v1.1.0 --squash', 'G6');
  blocked('gh pr merge hotfix/BE-9-auth --rebase', 'G6');
  allowed('gh pr merge --squash --delete-branch');
  allowed('gh pr create --base main --draft --fill');
  on('main');
});

test('mainBranch đọc từ .oneflow.json', () => {
  const custom = makeRepo();
  try {
    custom.g('branch', '-m', 'trunk');
    fs.writeFileSync(path.join(custom.dir, '.oneflow.json'), JSON.stringify({ mainBranch: 'trunk' }));
    custom.commit('chore: init');
    const verdict = check('git push origin trunk', custom.dir);
    assert.equal(verdict.rule, 'G2');
    assert.equal(check('git commit -m "x"', custom.dir).rule, 'G1');
    assert.equal(check('git push origin main', custom.dir).blocked, false);
  } finally {
    custom.cleanup();
  }
});

test('lệnh không liên quan và đầu vào hỏng đều cho qua', () => {
  allowed('npm test');
  allowed('ls -la && cat package.json');
  allowed('git status && git log --oneline -5 && git diff');
  allowed('git fetch origin && git rebase origin/main');
  assert.equal(check(undefined, repo.dir).blocked, false);
  on('feature/BE-1-demo');
  assert.equal(check('git push "unterminated', repo.dir).blocked, false); // chuỗi hỏng không làm guard ném lỗi
  on('main');
});

test('chế độ hook: JSON qua stdin, chặn bằng exit code 2 + stderr', () => {
  on('main');
  const guard = path.join(__dirname, 'guard.cjs');
  const run = (input) => spawnSync(process.execPath, [guard], { input, env: ENV, encoding: 'utf8' });
  const hook = (command, extra = {}) =>
    JSON.stringify({ hook_event_name: 'PreToolUse', tool_name: 'Bash', tool_input: { command }, cwd: repo.dir, ...extra });

  const denied = run(hook('git push origin main'));
  assert.equal(denied.status, 2);
  assert.match(denied.stderr, /\[OneFlow G2\]/);
  assert.equal(denied.stdout, '');

  assert.equal(run(hook('git status')).status, 0);
  assert.equal(run(hook('git push origin main', { tool_name: 'Read' })).status, 0);
  assert.equal(run('không phải JSON').status, 0);
  assert.equal(run('').status, 0);

  const cli = spawnSync(process.execPath, [guard, '--check', 'git tag v3.0.0', '--cwd', repo.dir], { env: ENV, encoding: 'utf8' });
  assert.equal(cli.status, 2);
  assert.match(cli.stderr, /\[OneFlow G4\]/);
});
