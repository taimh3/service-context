#!/usr/bin/env node
'use strict';
/*
 * PPAC OneFlow preflight: in ra JSON mô tả vị trí hiện tại trong quy trình và luật áp dụng.
 * Chỉ đọc, không gọi mạng. Chạy `git fetch origin --tags` trước nếu cần dữ liệu mới nhất.
 *
 *   node context.cjs [--cwd <thư mục>]
 */

const {
  git,
  gitOk,
  repoRoot,
  loadConfig,
  classifyBranch,
  listVersionTags,
  latestTag,
  formatVersion,
} = require('./lib.cjs');

const DAY = 24 * 60 * 60;

/** Luật theo loại nhánh (PPAC OneFlow §4, §4.1). */
function rulesFor(kind, branch, cfg, prodTag) {
  const main = cfg.mainBranch;
  const optional = { required: null, allowed: ['squash', 'merge'] };
  const mergeCommit = { required: 'merge', allowed: ['merge'] };
  switch (kind) {
    case 'main':
      return {
        base: null,
        prTarget: null,
        merge: null,
        notes: [`KHÔNG ĐƯỢC commit hay push trực tiếp vào \`${main}\`; tạo nhánh làm việc trước.`],
      };
    case 'feature':
    case 'fix':
      return {
        base: main,
        prTarget: main,
        merge: optional,
        notes: [
          'Sống ngắn: NÊN ≤ 2 ngày, tối đa 1 tuần.',
          'Code chưa xong BẮT BUỘC nằm sau Feature Flag mặc định OFF.',
          'Nếu squash thì xóa nhánh sau khi merge, không commit tiếp trên nhánh đó.',
        ],
      };
    case 'release':
      return {
        base: main,
        prTarget: main,
        merge: mergeCommit,
        notes: [
          `Chỉ nhận sửa lỗi phát hành, qua PR vào \`${branch}\`.`,
          'Tag do pipeline gắn trên commit cuối của nhánh; KHÔNG ĐƯỢC gắn tay.',
          `Sau khi phát hành: PR \`${branch}\` → \`${main}\` bằng merge commit, rồi xóa nhánh.`,
        ],
      };
    case 'hotfix':
      return {
        base: prodTag || '<tag production đang chạy>',
        prTarget: main,
        merge: mergeCommit,
        notes: [
          `KHÔNG ĐƯỢC tách từ \`${main}\`; tách từ tag production đang chạy.`,
          'Vẫn qua PR và pipeline; được rút gọn còn 1 reviewer.',
          `Luôn sync-back về \`${main}\` bằng merge commit.`,
        ],
      };
    case 'chore': {
      const m = /^chore\/(v\d+\.\d+\.\d+)-/.exec(branch);
      const release = m ? `release/${m[1]}` : 'release/vX.Y.Z';
      return {
        base: release,
        prTarget: release,
        merge: optional,
        notes: [
          'Chỉ dùng cho điều chỉnh riêng của một bản phát hành (ví dụ loại trừ một tính năng).',
          `Commit loại trừ phải được revert trên \`${main}\` sau khi sync-back.`,
        ],
      };
    }
    default:
      return { base: null, prTarget: null, merge: null, notes: [] };
  }
}

/** Mức tăng SemVer suy ra từ Conventional Commits (Versioning §2.2). */
function bumpFromCommits(messages) {
  const counts = { breaking: 0, feat: 0, fix: 0, other: 0 };
  for (const message of messages) {
    const subject = message.split('\n')[0];
    const m = /^(\w+)(?:\([^)]*\))?(!)?:/.exec(subject);
    if ((m && m[2]) || /^BREAKING[ -]CHANGE:/m.test(message)) counts.breaking += 1;
    else if (m && m[1] === 'feat') counts.feat += 1;
    else if (m && (m[1] === 'fix' || m[1] === 'perf')) counts.fix += 1;
    else counts.other += 1;
  }
  const bump = counts.breaking ? 'major' : counts.feat ? 'minor' : counts.fix ? 'patch' : 'none';
  return { bump, counts };
}

function applyBump(tag, bump) {
  const next = { service: tag.service, major: tag.major, minor: tag.minor, patch: tag.patch };
  if (bump === 'major') Object.assign(next, { major: tag.major + 1, minor: 0, patch: 0 });
  else if (bump === 'minor') Object.assign(next, { minor: tag.minor + 1, patch: 0 });
  else if (bump === 'patch') next.patch = tag.patch + 1;
  else return null;
  return formatVersion(next);
}

function commitsSince(cwd, fromTag, toRef) {
  const out = git(cwd, ['log', '--no-merges', '--format=%B%x00', `${fromTag}..${toRef}`]);
  if (!out) return [];
  return out.split('\0').map((s) => s.trim()).filter(Boolean);
}

function versionPlan(cwd, tags, mainRef, service) {
  const prod = latestTag(tags, { service });
  const rc = latestTag(tags, { service, rc: true });
  const plan = {
    latestProd: prod ? prod.name : null,
    latestRc: rc ? rc.name : null,
    nextRelease: null,
    nextHotfix: prod ? applyBump(prod, 'patch') : null,
  };
  if (!prod) {
    plan.nextRelease = { version: null, bump: 'initial', reason: 'Chưa có tag production; chọn phiên bản đầu tiên cùng Tech Lead.' };
    return plan;
  }
  const { bump, counts } = bumpFromCommits(commitsSince(cwd, prod.name, mainRef));
  plan.nextRelease = {
    version: applyBump(prod, bump),
    bump,
    reason:
      bump === 'none'
        ? `Không có commit feat/fix/perf trên ${mainRef} kể từ ${prod.name}; chưa cần bản phát hành mới.`
        : `Suy ra từ Conventional Commits trên ${mainRef} kể từ ${prod.name}.`,
    counts,
  };
  return plan;
}

function openBranches(cwd, remote) {
  const out = git(cwd, ['for-each-ref', '--format=%(refname:short)', 'refs/heads', `refs/remotes/${remote}`]) || '';
  const names = new Set();
  for (const ref of out.split('\n').filter(Boolean)) {
    names.add(ref.startsWith(`${remote}/`) ? ref.slice(remote.length + 1) : ref);
  }
  const pick = (prefix) => [...names].filter((n) => n.startsWith(prefix)).sort();
  return { release: pick('release/'), hotfix: pick('hotfix/') };
}

function collectWarnings({ cwd, cfg, branch, info, mainRef, tags }) {
  const warnings = [];
  const main = cfg.mainBranch;
  if (cfg.error) warnings.push(`Cấu hình: ${cfg.error} Đang dùng giá trị mặc định.`);
  if (!cfg.source) warnings.push('Chưa có .oneflow.json ở root repo; đang dùng giá trị mặc định (main, origin, repo một dịch vụ).');
  if (!mainRef) warnings.push(`Không tìm thấy nhánh \`${main}\` (cục bộ hoặc ${cfg.remote}/${main}). Kiểm tra mainBranch trong .oneflow.json.`);

  if (info.kind === 'detached') warnings.push('Đang ở detached HEAD; tạo nhánh trước khi commit.');
  if (info.kind === 'main') warnings.push(`Đang đứng trên \`${main}\`: KHÔNG ĐƯỢC commit ở đây. Tạo nhánh làm việc trước.`);
  if (info.kind === 'unknown') warnings.push(`Nhánh \`${branch}\` không thuộc loại nào của OneFlow. Mẫu hợp lệ: ${info.expected}.`);
  if (info.kind !== 'unknown' && info.kind !== 'detached' && !info.nameValid) {
    warnings.push(`Tên nhánh \`${branch}\` sai mẫu \`${info.expected}\` (ticket theo /${cfg.ticketPattern}/, mô tả kebab-case chữ thường).`);
  }

  if ((info.kind === 'feature' || info.kind === 'fix') && mainRef) {
    const first = git(cwd, ['log', '--reverse', '--format=%ct', `${mainRef}..HEAD`]);
    if (first) {
      const age = Math.floor((Date.now() / 1000 - Number(first.split('\n')[0])) / DAY);
      if (age > 7) warnings.push(`Nhánh đã sống ${age} ngày, vượt mức tối đa 1 tuần. Tách nhỏ và merge sau Feature Flag.`);
      else if (age > 2) warnings.push(`Nhánh đã sống ${age} ngày; NÊN ≤ 2 ngày.`);
    }
    const behind = Number(git(cwd, ['rev-list', '--count', `HEAD..${mainRef}`]) || 0);
    if (behind > 0) warnings.push(`Nhánh đang sau ${mainRef} ${behind} commit; NÊN rebase để giải quyết xung đột sớm ở máy cá nhân.`);
  }

  if (info.kind === 'hotfix' && mainRef) {
    const nearest = git(cwd, ['describe', '--tags', '--abbrev=0', '--match', 'v[0-9]*', '--match', '*/v[0-9]*', '--exclude', '*-rc.*', 'HEAD']);
    const mergeBase = git(cwd, ['merge-base', 'HEAD', mainRef]);
    if (!nearest) {
      warnings.push('Nhánh hotfix không chứa tag production nào; hotfix BẮT BUỘC tách từ tag production đang chạy.');
    } else if (mergeBase) {
      const tagCommit = git(cwd, ['rev-parse', `${nearest}^{commit}`]);
      const forkedFromMain = tagCommit !== mergeBase && gitOk(cwd, ['merge-base', '--is-ancestor', tagCommit, mergeBase]);
      if (forkedFromMain) warnings.push(`Nhánh hotfix có vẻ tách từ \`${main}\` sau tag ${nearest}, không phải từ tag. Tạo lại nhánh từ tag production.`);
    }
  }

  if (cfg.repoType === 'monorepo' && !cfg.services.length) {
    warnings.push('repoType là monorepo nhưng `services` rỗng; khai báo tên các service trong .oneflow.json.');
  }
  if (cfg.repoType === 'single' && tags.some((t) => t.service)) {
    warnings.push('Có tag dạng `<service>/v…` nhưng repoType là single; kiểm tra lại .oneflow.json.');
  }
  return warnings;
}

function buildContext(cwd) {
  const root = repoRoot(cwd);
  if (!root) return { error: `Không phải repo Git: ${cwd}` };
  const cfg = loadConfig(root);
  const branch = git(cwd, ['symbolic-ref', '--short', '-q', 'HEAD']);
  const info = classifyBranch(branch, cfg);
  const remoteMain = `${cfg.remote}/${cfg.mainBranch}`;
  const mainRef = gitOk(cwd, ['rev-parse', '-q', '--verify', `refs/remotes/${remoteMain}`])
    ? remoteMain
    : gitOk(cwd, ['rev-parse', '-q', '--verify', `refs/heads/${cfg.mainBranch}`])
      ? cfg.mainBranch
      : null;
  const tags = listVersionTags(cwd);

  const versions =
    cfg.repoType === 'monorepo'
      ? Object.fromEntries(cfg.services.map((s) => [s, mainRef ? versionPlan(cwd, tags, mainRef, s) : null]))
      : mainRef
        ? versionPlan(cwd, tags, mainRef, null)
        : null;
  const prodForRules = cfg.repoType === 'monorepo' ? null : versions && versions.latestProd;

  return {
    config: {
      source: cfg.source,
      mainBranch: cfg.mainBranch,
      remote: cfg.remote,
      repoType: cfg.repoType,
      services: cfg.services,
      tagWorkflow: cfg.release.tagWorkflow,
      stagingEnvironment: cfg.environments.staging,
    },
    branch: { name: branch, kind: info.kind, nameValid: info.nameValid, expected: info.expected },
    rules: rulesFor(info.kind, branch, cfg, prodForRules),
    comparedWith: mainRef,
    versions,
    open: openBranches(cwd, cfg.remote),
    warnings: collectWarnings({ cwd, cfg, branch, info, mainRef, tags }),
  };
}

function main(argv) {
  const flag = argv.indexOf('--cwd');
  const cwd = flag !== -1 ? argv[flag + 1] : process.cwd();
  const context = buildContext(cwd);
  process.stdout.write(`${JSON.stringify(context, null, 2)}\n`);
  return context.error ? 1 : 0;
}

if (require.main === module) {
  process.exitCode = main(process.argv.slice(2));
}

module.exports = { buildContext, bumpFromCommits, applyBump, rulesFor };
