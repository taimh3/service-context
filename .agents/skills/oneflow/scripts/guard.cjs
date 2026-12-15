#!/usr/bin/env node
'use strict';
/*
 * PPAC OneFlow guard: lớp chặn tất định cho các lệnh shell mà agent sắp chạy.
 *
 * Cách dùng:
 *   - Hook PreToolUse của Claude Code: nhận JSON qua stdin, chặn bằng exit code 2 + stderr.
 *   - Agent khác hoặc kiểm tra tay:   node guard.cjs --check "<lệnh>" [--cwd <thư mục>]
 *
 * Luật (căn cứ: PPAC OneFlow §4, §4.1, §8; Versioning §2.2):
 *   G1  commit trực tiếp trên main
 *   G2  push vào main
 *   G3  force-push vào main hoặc release/*
 *   G4  tạo, đẩy, xóa tag phiên bản (tag chỉ pipeline release tạo)
 *   G5  tạo hotfix/* từ điểm không phải tag production
 *   G6  squash/rebase PR của release/* hoặc hotfix/*
 *
 * Giới hạn: script phân tích chuỗi lệnh nên không thấy alias, script gián tiếp, biến chưa mở rộng.
 * Chốt chặn thật là branch/tag protection trên GitHub. Khi không phân tích được, script cho qua.
 */

const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { git, gitOk, repoRoot, loadConfig } = require('./lib.cjs');

const VERSION_TAG = /^(?:.+\/)?v\d/; // khớp các mẫu được bảo vệ `v*` và `*/v*`
const PROD_TAG = /^(?:[A-Za-z0-9][A-Za-z0-9._-]*\/)?v\d+\.\d+\.\d+$/;
const WORK_BRANCH = /^(?:feature|fix|release|hotfix|chore)\//;
const KEEP_HISTORY = /^(?:release|hotfix)\//;
const MAX_DEPTH = 3;

// ---------------------------------------------------------------------------
// Tách lệnh shell

function tokenize(input) {
  const tokens = [];
  let cur = '';
  let has = false;
  const flush = () => {
    if (has) tokens.push({ type: 'word', value: cur });
    cur = '';
    has = false;
  };
  let i = 0;
  while (i < input.length) {
    const c = input[i];
    if (c === "'") {
      const end = input.indexOf("'", i + 1);
      const stop = end === -1 ? input.length : end;
      cur += input.slice(i + 1, stop);
      has = true;
      i = stop + 1;
    } else if (c === '"') {
      i += 1;
      while (i < input.length && input[i] !== '"') {
        if (input[i] === '\\' && i + 1 < input.length && '"\\$`'.includes(input[i + 1])) i += 1;
        cur += input[i];
        i += 1;
      }
      has = true;
      i += 1;
    } else if (c === '\\') {
      if (i + 1 < input.length && input[i + 1] !== '\n') {
        cur += input[i + 1];
        has = true;
      }
      i += 2;
    } else if (c === ' ' || c === '\t') {
      flush();
      i += 1;
    } else if (c === '\n' || c === ';' || c === '(' || c === ')' || c === '`') {
      flush();
      tokens.push({ type: 'op', value: c });
      i += 1;
    } else if (c === '&' || c === '|') {
      flush();
      const double = input[i + 1] === c;
      tokens.push({ type: 'op', value: double ? c + c : c });
      i += double ? 2 : 1;
    } else if (c === '#' && !has) {
      while (i < input.length && input[i] !== '\n') i += 1;
    } else {
      cur += c;
      has = true;
      i += 1;
    }
  }
  flush();
  return tokens;
}

/** Bỏ thân heredoc: đó là dữ liệu (nội dung file, commit message), không phải lệnh. */
function stripHeredocs(input) {
  const lines = input.split('\n');
  const out = [];
  for (let i = 0; i < lines.length; i += 1) {
    out.push(lines[i]);
    const re = /(?<!<)<<(?!<)-?\s*(['"]?)([A-Za-z_][A-Za-z0-9_]*)\1/g;
    const delimiters = [];
    let m;
    while ((m = re.exec(lines[i]))) delimiters.push(m[2]);
    for (const delimiter of delimiters) {
      i += 1;
      while (i < lines.length && lines[i].trim() !== delimiter) i += 1;
    }
  }
  return out.join('\n');
}

function toSegments(tokens) {
  const out = [];
  let cur = [];
  for (const t of tokens) {
    if (t.type === 'op') {
      if (cur.length) out.push(cur);
      cur = [];
    } else {
      cur.push(t.value);
    }
  }
  if (cur.length) out.push(cur);
  return out;
}

const PREFIX_WORDS = new Set([
  'sudo', 'command', 'exec', 'time', 'nohup', 'env', 'builtin', 'if', 'then', 'else', 'elif', 'do', 'while', '!', '{',
]);

function stripPrefix(words) {
  let i = 0;
  while (i < words.length && (/^[A-Za-z_][A-Za-z0-9_]*=/.test(words[i]) || PREFIX_WORDS.has(words[i]))) i += 1;
  return words.slice(i);
}

/** Tách option và tham số vị trí. `valueOpts` là các option nhận một giá trị đứng sau. */
function splitArgs(args, valueOpts) {
  const opts = [];
  const vals = {};
  const pos = [];
  let dd = false;
  for (let i = 0; i < args.length; i += 1) {
    const a = args[i];
    if (dd) {
      pos.push(a);
    } else if (a === '--') {
      dd = true;
    } else if (a.startsWith('--') && a.includes('=')) {
      const eq = a.indexOf('=');
      opts.push(a.slice(0, eq));
      vals[a.slice(0, eq)] = a.slice(eq + 1);
    } else if (a.startsWith('-') && a !== '-') {
      opts.push(a);
      const cluster = /^-[A-Za-z]{2,}$/.test(a) ? `-${a[a.length - 1]}` : null;
      if (valueOpts.has(a) || (cluster && valueOpts.has(cluster))) {
        i += 1;
        vals[cluster && !valueOpts.has(a) ? cluster : a] = args[i];
      }
    } else {
      pos.push(a);
    }
  }
  const long = (name) => opts.includes(name);
  const short = (ch) => opts.some((o) => /^-[A-Za-z]+$/.test(o) && o.includes(ch));
  return { opts, vals, pos, dd, long, short };
}

// ---------------------------------------------------------------------------
// Trạng thái repo, có mô phỏng `cd`, `switch`, `checkout` trong cùng một lệnh ghép

function createSession(startCwd) {
  const cache = new Map();
  return {
    cwd: startCwd || null, // null = không xác định được thư mục
    repo(dir) {
      const resolved = dir ? path.resolve(dir) : null;
      const root = resolved ? repoRoot(resolved) : null;
      const key = root || resolved || '<unknown>';
      if (!cache.has(key)) {
        cache.set(key, {
          known: Boolean(root),
          dir: root ? resolved : null,
          cfg: loadConfig(root),
          // chuỗi = đang ở nhánh đó; null = detached HEAD; undefined = không biết
          branch: root ? git(resolved, ['symbolic-ref', '--short', '-q', 'HEAD']) : undefined,
          head: 'HEAD',
        });
      }
      return cache.get(key);
    },
  };
}

// ---------------------------------------------------------------------------
// Thông báo chặn

function block(rule, title, law, fix) {
  const message = [
    `[OneFlow ${rule}] Bị chặn: ${title}.`,
    `Luật: ${law}`,
    `Làm đúng: ${fix}`,
    'Không tìm đường vòng (alias, script, đổi cú pháp). Nếu cần ngoại lệ, dừng lại và hỏi người dùng.',
  ].join('\n');
  return { blocked: true, rule, message };
}

const blockCommitOnMain = (main) =>
  block(
    'G1',
    `commit trực tiếp trên \`${main}\``,
    `\`${main}\` chỉ thay đổi qua Pull Request (PPAC OneFlow §8, Golden Rule 1).`,
    'tạo nhánh làm việc rồi commit ở đó: git switch -c feature/<ticket-id>-<mô-tả>   (hoặc fix/…)',
  );

const blockPushMain = (main, how) =>
  block(
    'G2',
    `${how} \`${main}\``,
    `\`${main}\` là nhánh protected: cấm push trực tiếp, chỉ thay đổi qua PR (PPAC OneFlow §4).`,
    `đẩy nhánh làm việc rồi mở PR: git push -u origin HEAD && gh pr create --base ${main}`,
  );

const blockForce = (target) =>
  block(
    'G3',
    `force-push vào \`${target}\``,
    'Cấm force-push vào nhánh sống và nhánh release: commit đã gắn tag rc/production phải giữ nguyên lịch sử (PPAC OneFlow §4, §4.1).',
    'thêm commit sửa mới qua PR vào nhánh đó; không viết lại lịch sử đã đẩy.',
  );

const blockTag = (what) =>
  block(
    'G4',
    what,
    'Tag `v*` và `*/v*` là protected, chỉ pipeline release được tạo; tag là trigger duy nhất để deploy production (PPAC OneFlow §4, Versioning §2.2).',
    'chốt bản phát hành bằng workflow gắn tag (xem references/release.md, bước "Chốt bản phát hành"), sau khi người dùng yêu cầu rõ.',
  );

const blockHotfixBase = (branch, start) =>
  block(
    'G5',
    `tạo \`${branch}\` từ \`${start}\`, không phải tag production`,
    'Hotfix KHÔNG ĐƯỢC tách từ `main`; bắt buộc tách từ tag production đang chạy (PPAC OneFlow §4, Golden Rule 2).',
    `git fetch origin --tags && git switch -c ${branch} <tag production, ví dụ v1.1.0>   (lấy tag bằng scripts/context.cjs)`,
  );

const blockMergeMethod = (branch) =>
  block(
    'G6',
    `squash/rebase PR của \`${branch}\``,
    '`release/*` và `hotfix/*` bắt buộc dùng merge commit: squash tạo commit mới làm tag bị "mồ côi" khỏi lịch sử `main` (PPAC OneFlow §4.1).',
    'gh pr merge --merge',
  );

// ---------------------------------------------------------------------------
// git

function parseGit(words) {
  const dirs = [];
  let i = 1;
  while (i < words.length) {
    const w = words[i];
    if (w === '-C') {
      dirs.push(words[i + 1]);
      i += 2;
    } else if (w === '-c' || w === '--git-dir' || w === '--work-tree' || w === '--namespace') {
      i += 2;
    } else if (w.startsWith('-')) {
      i += 1;
    } else {
      break;
    }
  }
  return { sub: words[i], args: words.slice(i + 1), dirs };
}

function hasCommits(repo) {
  return repo.known && gitOk(repo.dir, ['rev-parse', '-q', '--verify', 'HEAD']);
}

const PUSH_VALUE_OPTS = new Set(['-o', '--push-option', '--repo', '--receive-pack', '--exec']);

function checkPush(args, repo) {
  const main = repo.cfg.mainBranch;
  const a = splitArgs(args, PUSH_VALUE_OPTS);
  const force = a.long('--force') || a.long('--force-with-lease') || a.short('f');
  const del = a.long('--delete') || a.short('d');

  if (a.long('--mirror') || a.long('--all') || a.long('--branches')) {
    return blockPushMain(main, 'push toàn bộ nhánh (--all/--mirror), có thể gồm');
  }
  if (a.long('--tags') || a.long('--follow-tags')) return blockTag('đẩy tag lên remote (--tags/--follow-tags)');

  const refspecs = a.pos.slice(1); // pos[0] là remote
  const checkDest = (dst, { isTag, isBranch, plus, removes }) => {
    if (dst === undefined || dst === null || dst === '') return null;
    if (isTag || (!isBranch && !WORK_BRANCH.test(dst) && VERSION_TAG.test(dst))) {
      if (!VERSION_TAG.test(dst)) return null;
      return blockTag(`${removes ? 'xóa' : 'đẩy'} tag phiên bản \`${dst}\` trên remote`);
    }
    if (dst === main) {
      if (removes) return blockPushMain(main, 'xóa nhánh');
      return force || plus ? blockForce(main) : blockPushMain(main, 'push trực tiếp vào');
    }
    if ((force || plus) && /^release\//.test(dst)) return blockForce(dst);
    return null;
  };

  if (!refspecs.length) {
    if (del) return null;
    const verdict = checkDest(repo.branch, { isTag: false, isBranch: true, plus: false, removes: false });
    if (verdict) return verdict;
    // push.default=upstream: nhánh làm việc theo dõi origin/main sẽ đẩy thẳng vào main
    if (repo.known && typeof repo.branch === 'string') {
      const mode = git(repo.dir, ['config', '--get', 'push.default']);
      if (mode === 'upstream' || mode === 'tracking') {
        const upstream = git(repo.dir, ['rev-parse', '--abbrev-ref', `${repo.branch}@{upstream}`]);
        if (upstream && upstream.split('/').slice(1).join('/') === main) {
          return blockPushMain(main, `push từ \`${repo.branch}\` (push.default=upstream, upstream là) vào`);
        }
      }
    }
    return null;
  }

  for (let i = 0; i < refspecs.length; i += 1) {
    let spec = refspecs[i];
    let isTag = false;
    let isBranch = false;
    let plus = false;
    let removes = del;
    let dst;
    if (spec === 'tag' && i + 1 < refspecs.length) {
      i += 1;
      dst = refspecs[i];
      isTag = true;
    } else {
      if (spec.startsWith('+')) {
        plus = true;
        spec = spec.slice(1);
      }
      const colon = spec.indexOf(':');
      if (colon === 0) removes = true;
      dst = colon === -1 ? spec : spec.slice(colon + 1);
    }
    if (dst === 'HEAD' || dst === '@') {
      dst = repo.branch;
      isBranch = true;
    }
    if (typeof dst === 'string' && dst.startsWith('refs/tags/')) {
      isTag = true;
      dst = dst.slice('refs/tags/'.length);
    }
    if (typeof dst === 'string' && dst.startsWith('refs/heads/')) {
      isBranch = true;
      dst = dst.slice('refs/heads/'.length);
    }
    const verdict = checkDest(dst, { isTag, isBranch, plus, removes });
    if (verdict) return verdict;
  }
  return null;
}

const TAG_VALUE_OPTS = new Set(['-m', '--message', '-F', '--file', '-u', '--local-user', '--cleanup']);
const TAG_NOT_CREATE = /^(?:-l|--list|-v|--verify|-d|--delete|--contains|--no-contains|--merged|--no-merged|--points-at|--sort|--format|--column|-n\d*)$/;

function checkTag(args) {
  const a = splitArgs(args, TAG_VALUE_OPTS);
  if (a.opts.some((o) => TAG_NOT_CREATE.test(o))) return null; // liệt kê, verify, xóa cục bộ
  const name = a.pos[0];
  if (name && VERSION_TAG.test(name)) return blockTag(`tự tạo tag phiên bản \`${name}\``);
  return null;
}

function checkHotfixBase(branch, startRef, repo) {
  if (!branch || !/^hotfix\//.test(branch) || !repo.known) return null;
  const commit = git(repo.dir, ['rev-parse', '-q', '--verify', `${startRef}^{commit}`]);
  // Ref chưa có ở máy (ví dụ tag chưa fetch): git sẽ tự báo lỗi, ở đây chưa kiểm tra được.
  if (!commit) return null;
  const tags = (git(repo.dir, ['tag', '--points-at', commit]) || '').split('\n').filter(Boolean);
  if (tags.some((t) => PROD_TAG.test(t))) return null;
  return blockHotfixBase(branch, startRef === 'HEAD' ? `HEAD (${repo.branch || 'detached'})` : startRef);
}

function checkSwitch(args, repo, tool) {
  const createOpts = tool === 'switch' ? ['-c', '-C', '--create', '--force-create'] : ['-b', '-B'];
  const a = splitArgs(args, new Set([...createOpts, '--orphan', '--conflict', '--pathspec-from-file']));
  const created = createOpts.map((o) => a.vals[o]).find((v) => v !== undefined);

  if (created !== undefined) {
    const start = a.pos[0];
    const verdict = checkHotfixBase(created, start || repo.head, repo);
    if (verdict) return verdict;
    repo.branch = created;
    if (start) repo.head = start;
    return null;
  }
  if (a.vals['--orphan'] !== undefined) {
    repo.branch = a.vals['--orphan'];
    return null;
  }
  if (tool === 'checkout' && (a.dd || a.pos.length !== 1)) return null; // checkout file
  const target = a.pos[0];
  if (!target) return null;
  if (target === '-') {
    repo.branch = undefined;
    return null;
  }
  const detach = a.long('--detach') || a.short('d');
  const previousHead = repo.head;
  repo.head = target;
  if (!repo.known) {
    repo.branch = undefined;
  } else if (!detach && gitOk(repo.dir, ['show-ref', '--verify', '-q', `refs/heads/${target}`])) {
    repo.branch = target;
  } else if (gitOk(repo.dir, ['rev-parse', '-q', '--verify', `${target}^{commit}`])) {
    repo.branch = null; // tag, SHA hoặc ref remote: detached HEAD
  } else if (tool === 'checkout' && fs.existsSync(path.resolve(repo.dir, target))) {
    repo.head = previousHead; // `git checkout <file>`: không đổi nhánh
  } else {
    repo.branch = target; // nhánh sẽ được tạo từ remote hoặc ở bước trước của lệnh ghép
  }
  return null;
}

const BRANCH_VALUE_OPTS = new Set(['-u', '--set-upstream-to', '--sort', '--format', '--color', '--column', '--abbrev']);
const BRANCH_NOT_CREATE = /^(?:-d|-D|--delete|-m|-M|--move|-c|-C|--copy|-l|--list|-a|--all|-r|--remotes|--show-current|--contains|--no-contains|--merged|--no-merged|--points-at|--set-upstream-to|-u|--unset-upstream|--edit-description|-v|-vv|--verbose|--sort|--format)$/;

function checkBranch(args, repo) {
  const a = splitArgs(args, BRANCH_VALUE_OPTS);
  if (a.opts.some((o) => BRANCH_NOT_CREATE.test(o))) return null;
  if (!a.pos.length) return null;
  return checkHotfixBase(a.pos[0], a.pos[1] || repo.head, repo);
}

function checkWorktree(args, repo) {
  if (args[0] !== 'add') return null;
  const a = splitArgs(args.slice(1), new Set(['-b', '-B', '--reason']));
  const created = a.vals['-b'] !== undefined ? a.vals['-b'] : a.vals['-B'];
  if (created === undefined) return null;
  return checkHotfixBase(created, a.pos[1] || repo.head, repo);
}

function checkGit(words, sess) {
  const { sub, args, dirs } = parseGit(words);
  if (!sub) return null;
  let dir = sess.cwd;
  for (const d of dirs) {
    if (!d) continue;
    dir = path.isAbsolute(d) ? d : dir ? path.resolve(dir, d) : null;
  }
  const repo = sess.repo(dir);
  switch (sub) {
    case 'commit':
      return repo.branch === repo.cfg.mainBranch && hasCommits(repo) ? blockCommitOnMain(repo.cfg.mainBranch) : null;
    case 'push':
      return checkPush(args, repo);
    case 'tag':
      return checkTag(args);
    case 'switch':
      return checkSwitch(args, repo, 'switch');
    case 'checkout':
      return checkSwitch(args, repo, 'checkout');
    case 'branch':
      return checkBranch(args, repo);
    case 'worktree':
      return checkWorktree(args, repo);
    default:
      return null;
  }
}

// ---------------------------------------------------------------------------
// gh

const GH_MERGE_VALUE_OPTS = new Set([
  '-R', '--repo', '-b', '--body', '-F', '--body-file', '-t', '--subject', '-A', '--author-email', '--match-head-commit',
]);

function checkGh(words, sess) {
  const [, group, action, ...rest] = words;
  if (group === 'release' && action === 'create') return blockTag('tạo GitHub Release (lệnh này tự tạo tag)');
  if (group === 'release' && action === 'delete' && rest.includes('--cleanup-tag')) {
    return blockTag('xóa tag phiên bản qua `gh release delete --cleanup-tag`');
  }
  if (group === 'pr' && action === 'merge') {
    const a = splitArgs(rest, GH_MERGE_VALUE_OPTS);
    const rewrites = a.long('--squash') || a.long('--rebase') || a.short('s') || a.short('r');
    if (!rewrites) return null;
    const repo = sess.repo(sess.cwd);
    const head = a.pos[0] !== undefined ? a.pos[0] : repo.branch;
    // PR cho bằng số hoặc URL: không biết nhánh nguồn nếu không gọi mạng, nên cho qua.
    if (typeof head === 'string' && KEEP_HISTORY.test(head)) return blockMergeMethod(head);
  }
  return null;
}

// ---------------------------------------------------------------------------
// Điều phối

function changeDir(words, sess) {
  const target = words.slice(1).find((w) => !w.startsWith('-'));
  if (!target || target.includes('$')) {
    sess.cwd = null;
    return;
  }
  const expanded = target === '~' || target.startsWith('~/') ? path.join(os.homedir(), target.slice(1)) : target;
  const next = path.isAbsolute(expanded) ? expanded : sess.cwd ? path.resolve(sess.cwd, expanded) : null;
  sess.cwd = next && fs.existsSync(next) ? next : null;
}

function checkSegment(rawWords, sess, depth) {
  const words = stripPrefix(rawWords);
  if (!words.length) return null;
  const cmd = path.basename(words[0]);
  if (cmd === 'cd' || cmd === 'pushd') {
    changeDir(words, sess);
    return null;
  }
  if ((cmd === 'bash' || cmd === 'sh' || cmd === 'zsh') && depth < MAX_DEPTH) {
    const flag = words.findIndex((w, i) => i > 0 && /^-[a-z]*c$/.test(w));
    return flag !== -1 && words[flag + 1] ? checkCommand(words[flag + 1], sess, depth + 1) : null;
  }
  if (cmd === 'eval' && depth < MAX_DEPTH) return checkCommand(words.slice(1).join(' '), sess, depth + 1);
  if (cmd === 'git') return checkGit(words, sess);
  if (cmd === 'gh') return checkGh(words, sess);
  return null;
}

function checkCommand(command, sess, depth) {
  for (const words of toSegments(tokenize(stripHeredocs(command)))) {
    const verdict = checkSegment(words, sess, depth);
    if (verdict) return verdict;
  }
  return null;
}

/** Kiểm tra một lệnh shell. Trả về `{ blocked: false }` hoặc `{ blocked: true, rule, message }`. */
function check(command, cwd) {
  if (typeof command !== 'string' || !/\b(?:git|gh)\b/.test(command)) return { blocked: false };
  try {
    return checkCommand(command, createSession(cwd || process.cwd()), 0) || { blocked: false };
  } catch {
    return { blocked: false }; // lỗi của guard không được khóa agent
  }
}

function readStdin() {
  try {
    return fs.readFileSync(0, 'utf8');
  } catch {
    return '';
  }
}

function main(argv) {
  let command;
  let cwd;
  const flag = argv.indexOf('--check');
  if (flag !== -1) {
    command = argv[flag + 1];
    const cwdFlag = argv.indexOf('--cwd');
    cwd = cwdFlag !== -1 ? argv[cwdFlag + 1] : process.cwd();
  } else {
    let input;
    try {
      input = JSON.parse(readStdin());
    } catch {
      return 0;
    }
    if (!input || (input.tool_name && input.tool_name !== 'Bash')) return 0;
    command = input.tool_input && input.tool_input.command;
    cwd = input.cwd || process.cwd();
  }
  const verdict = check(command, cwd);
  if (!verdict.blocked) return 0;
  process.stderr.write(`${verdict.message}\n`);
  return 2;
}

if (require.main === module) {
  process.exitCode = main(process.argv.slice(2));
}

module.exports = { check, tokenize, toSegments, splitArgs, stripHeredocs };
