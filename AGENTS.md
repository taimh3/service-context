# AGENTS.md

<!-- ppac:ai-tooling:start -->
## PPAC AI Tooling

- **OneFlow**: Once per session before branching, pushing, opening/merging a PR, cutting a release, or hotfixing, read `.agents/skills/oneflow/SKILL.md` and run `node .agents/skills/oneflow/scripts/context.cjs` (plus `guard.cjs --check "<cmd>"` if no hooks; exit 2 = forbidden). Never commit/push directly to `main` or push `v*` tags; `release/*` & `hotfix/*` (from prod tag) merge to `main` via merge commit; use Conventional Commits.
- **Graphify**: Before refactoring shared code, run `GRAPHIFY_OUT=.graphify-out graphify affected "<Symbol>" --depth 2` (or `query`/`path`/`explain`) and verify `src=file:Lnn` in source. Read `.agents/skills/graphify/ppac/PPAC.md` when needed; skip the 50 KB upstream `SKILL.md` and never run `/graphify <path>`. Run `graphify update .` after code edits (`.graphify-out/`, gitignored).
- **Archify** (`[archify explainer: on-demand]`): Draw diagrams or explainer pages **only when explicitly requested**. Commit `docs/architecture/specs/<name>.json` and finalized `docs/architecture/diagrams/<name>.html` (`.archify/` is gitignored; reinstall missing skill via `install.cjs --tools archify`).
- **Arch-from-Graph**: On explicit diagram requests (`make arch-current|arch-plan|arch-sequence`), gather Graphify evidence, verify in code, and render via `archify`. For cross-service PRs, suggest `make arch-plan CHANGE="..." NAME=...` without drawing.
- **Code Review**: Before opening a PR, run `ocr review --from main` (rules: `.opencodereview/rule.json`; advisory only).
- **Security Audit**: Answer regular questions in guidance mode (no files). Run full audit only when explicitly requested (`.security-audit/run-<N>/`, separate Hunter/Verifier sessions; never commit unverified findings).
<!-- ppac:ai-tooling:end -->

## Repo này

- `service-context` là **Go library** (`github.com/taimaifika/service-context/v2`, từ v2; v1 chỉ nhận hotfix): root package `sctx` (ServiceContext, Component interface), `core/` (error/response helpers), `component/<name>c/` (mỗi component tự `ID/InitFlags/Activate/Stop`), `examples/` (ví dụ dùng, không phải mã thư viện).
- Không có deploy. Phát hành = Go module tag `vX.Y.Z` do workflow `release-tag.yml` tạo từ `release/vX.Y.Z` (OneFlow); không tự tạo tag.
- Mã ticket nhánh: GitHub Issue dạng `GH-<số>` (ví dụ `feature/GH-42-redis-sentinel`).
- Trước khi mở PR: `go build ./... && go vet ./... && go test -race ./...` (`make test`).
- Dòng `go` trong `go.mod` là phiên bản tối thiểu áp cho mọi người dùng thư viện; chỉ nâng có chủ đích.
