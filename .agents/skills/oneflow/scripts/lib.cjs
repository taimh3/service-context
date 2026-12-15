'use strict';
// Phần dùng chung của guard.cjs và context.cjs. Node thuần, không phụ thuộc npm.

const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const CONFIG_FILE = '.oneflow.json';

const DEFAULTS = Object.freeze({
  version: 1,
  mainBranch: 'main',
  remote: 'origin',
  ticketPattern: '[A-Z][A-Z0-9]*-[0-9]+',
  repoType: 'single',
  services: [],
  release: Object.freeze({ tagWorkflow: 'release-tag.yml' }),
  environments: Object.freeze({ staging: 'uat' }),
  gitopsRepo: '',
});

const DESCRIPTION = '[a-z0-9]+(?:-[a-z0-9]+)*';
const TAG_RE = /^(?:(.+)\/)?v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/;

/** Chạy git, trả về stdout đã trim; trả về null nếu lệnh lỗi. */
function git(cwd, args) {
  try {
    return execFileSync('git', args, {
      cwd,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      timeout: 5000,
    }).trim();
  } catch {
    return null;
  }
}

function gitOk(cwd, args) {
  return git(cwd, args) !== null;
}

function repoRoot(cwd) {
  if (!cwd || !fs.existsSync(cwd)) return null;
  return git(cwd, ['rev-parse', '--show-toplevel']);
}

/** Đọc .oneflow.json ở root repo; thiếu hoặc lỗi thì dùng giá trị mặc định. */
function loadConfig(root) {
  const cfg = {
    ...DEFAULTS,
    services: [],
    release: { ...DEFAULTS.release },
    environments: { ...DEFAULTS.environments },
    source: null,
    error: null,
  };
  if (!root) return cfg;
  const file = path.join(root, CONFIG_FILE);
  if (!fs.existsSync(file)) return cfg;
  try {
    const raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    cfg.source = CONFIG_FILE;
    for (const key of ['mainBranch', 'remote', 'ticketPattern', 'gitopsRepo']) {
      if (typeof raw[key] === 'string' && raw[key].trim() !== '') cfg[key] = raw[key].trim();
    }
    if (raw.repoType === 'single' || raw.repoType === 'monorepo') cfg.repoType = raw.repoType;
    if (Array.isArray(raw.services)) cfg.services = raw.services.filter((s) => typeof s === 'string' && s !== '');
    if (raw.release && typeof raw.release.tagWorkflow === 'string') cfg.release.tagWorkflow = raw.release.tagWorkflow;
    if (raw.environments && typeof raw.environments.staging === 'string') {
      cfg.environments.staging = raw.environments.staging;
    }
    try {
      new RegExp(cfg.ticketPattern);
    } catch {
      cfg.error = `ticketPattern không phải regex hợp lệ: ${cfg.ticketPattern}`;
      cfg.ticketPattern = DEFAULTS.ticketPattern;
    }
  } catch (e) {
    cfg.error = `${CONFIG_FILE} không đọc được: ${e.message}`;
  }
  return cfg;
}

function branchPatterns(cfg) {
  const ticket = `(?:${cfg.ticketPattern})`;
  return {
    feature: new RegExp(`^feature/${ticket}-${DESCRIPTION}$`),
    fix: new RegExp(`^fix/${ticket}-${DESCRIPTION}$`),
    hotfix: new RegExp(`^hotfix/${ticket}-${DESCRIPTION}$`),
    release: /^release\/v\d+\.\d+\.\d+$/,
    chore: new RegExp(`^chore/v\\d+\\.\\d+\\.\\d+-${DESCRIPTION}$`),
  };
}

const EXPECTED = {
  feature: 'feature/<ticket-id>-<mô-tả>',
  fix: 'fix/<ticket-id>-<mô-tả>',
  hotfix: 'hotfix/<ticket-id>-<mô-tả>',
  release: 'release/vX.Y.Z',
  chore: 'chore/vX.Y.Z-<mô-tả>',
};

/** Phân loại nhánh theo tiền tố và kiểm tra tên theo mẫu của PPAC OneFlow §4. */
function classifyBranch(name, cfg) {
  if (name === null || name === undefined) return { kind: 'detached', nameValid: false, expected: null };
  if (name === cfg.mainBranch) return { kind: 'main', nameValid: true, expected: cfg.mainBranch };
  const patterns = branchPatterns(cfg);
  for (const kind of Object.keys(patterns)) {
    if (name.startsWith(`${kind}/`)) {
      return { kind, nameValid: patterns[kind].test(name), expected: EXPECTED[kind] };
    }
  }
  return { kind: 'unknown', nameValid: false, expected: Object.values(EXPECTED).join(' | ') };
}

/** Tách tag phiên bản: `[<service>/]vMAJOR.MINOR.PATCH[-rc.N]`. Trả về null nếu không khớp. */
function parseTag(name) {
  const m = TAG_RE.exec(name);
  if (!m) return null;
  return {
    name,
    service: m[1] || null,
    major: Number(m[2]),
    minor: Number(m[3]),
    patch: Number(m[4]),
    rc: m[5] === undefined ? null : Number(m[5]),
  };
}

/** So sánh SemVer; bản chính thức lớn hơn mọi rc cùng số. */
function compareTags(a, b) {
  for (const key of ['major', 'minor', 'patch']) {
    if (a[key] !== b[key]) return a[key] - b[key];
  }
  if (a.rc === b.rc) return 0;
  if (a.rc === null) return 1;
  if (b.rc === null) return -1;
  return a.rc - b.rc;
}

function listVersionTags(cwd) {
  const out = git(cwd, ['tag', '--list']);
  if (!out) return [];
  return out.split('\n').map(parseTag).filter(Boolean);
}

function latestTag(tags, { service = null, rc = false } = {}) {
  const candidates = tags.filter((t) => t.service === service && (rc ? t.rc !== null : t.rc === null));
  if (!candidates.length) return null;
  return candidates.sort(compareTags)[candidates.length - 1];
}

function formatVersion({ service, major, minor, patch }) {
  return `${service ? `${service}/` : ''}v${major}.${minor}.${patch}`;
}

module.exports = {
  CONFIG_FILE,
  DEFAULTS,
  EXPECTED,
  git,
  gitOk,
  repoRoot,
  loadConfig,
  branchPatterns,
  classifyBranch,
  parseTag,
  compareTags,
  listVersionTags,
  latestTag,
  formatVersion,
};
