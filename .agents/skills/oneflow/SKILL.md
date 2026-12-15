---
name: oneflow
description: "PPAC OneFlow Git workflow: one long-lived branch (main), short-lived feature/fix branches, release/vX.Y.Z cut from main, hotfix/* cut from the production tag, merge-commit sync-back, SemVer tags created only by the release pipeline, and the 3-tier CI/CD (PR → preview, main → dev, release/* → uat, tag → prod). Use before creating a branch, committing, pushing, opening or merging a PR, cutting a release, shipping a hotfix, choosing squash vs merge commit, computing the next version, or scaffolding GitHub Actions for this flow (tạo nhánh, mở PR, merge, cắt release, hotfix, sync-back, gắn tag, phiên bản, CI/CD 3 tầng)."
license: Internal (PPAC)
metadata:
  source: system-design-ppac/system-design/GitOps (ppac-oneflow.md v1, ppac-versioning-and-image-tagging.md v1)
---

# PPAC OneFlow

Skill này áp dụng **PPAC OneFlow** cho repo hiện tại: Git chỉ có một nhánh sống (`main`), Feature Flags tách
Deploy khỏi Release, và Git Tag SemVer do pipeline tạo là trigger duy nhất để lên production.

Các từ khóa **BẮT BUỘC**, **KHÔNG ĐƯỢC**, **NÊN**, **CÓ THỂ** tương ứng MUST, MUST NOT, SHOULD, MAY (RFC 2119).
Các tham chiếu dạng "OneFlow §4" và "Versioning §2.2" trỏ tới hai tài liệu chuẩn trong repo `system-design-ppac`.

## 1. Bắt đầu: chạy preflight

Trước khi tạo nhánh, push, mở/merge PR, cắt release hoặc hotfix (một lần mỗi phiên hoặc sau khi đổi nhánh; không cần chạy lại trước mỗi `git commit` cục bộ trên nhánh làm việc đã kiểm tra), chạy từ root repo:

```bash
git fetch origin --tags --prune
node .agents/skills/oneflow/scripts/context.cjs
```

Script chỉ đọc. Nó in JSON gồm: loại nhánh hiện tại, gốc bắt buộc (`rules.base`), đích PR (`rules.prTarget`), phương
thức merge (`rules.merge`), tag production mới nhất, phiên bản kế tiếp đề xuất (`versions.nextRelease`,
`versions.nextHotfix`), các nhánh `release/*`/`hotfix/*` đang mở, và `warnings`. Đọc `warnings` trước và báo cho
người dùng những điểm liên quan.

Tham số theo repo (nhánh chính, mẫu ticket, single/monorepo, tên workflow gắn tag) nằm trong `.oneflow.json` ở root
repo. Không có file này thì script dùng mặc định: `main`, `origin`, repo một dịch vụ.

## 2. Bất biến

Bảng dưới là các luật không có ngoại lệ. Luật G1–G6 còn được `scripts/guard.cjs` chặn tự động (hook của Claude Code;
agent khác tự chạy `node .agents/skills/oneflow/scripts/guard.cjs --check "<lệnh>"` trước lệnh Git có ghi).

| # | Luật | Căn cứ |
|---|---|---|
| G1 | **KHÔNG ĐƯỢC** commit trực tiếp trên `main` | OneFlow §8, Golden Rule 1 |
| G2 | **KHÔNG ĐƯỢC** push vào `main`. Mọi thay đổi vào `main` đi qua PR, pipeline pass và approval | OneFlow §4 |
| G3 | **KHÔNG ĐƯỢC** force-push vào `main` hoặc `release/*` | OneFlow §4, §4.1 |
| G4 | **KHÔNG ĐƯỢC** tự tạo, đẩy hay xóa tag `v*` / `<service>/v*`, kể cả qua `gh release create`. Chỉ pipeline release tạo tag | OneFlow §4; Versioning §2.2 |
| G5 | `hotfix/*` **BẮT BUỘC** tách từ **tag production** đang chạy, **KHÔNG ĐƯỢC** tách từ `main` | OneFlow §4, Golden Rule 2 |
| G6 | `release/*` và `hotfix/*` **BẮT BUỘC** merge về `main` bằng **merge commit**, không squash, không rebase | OneFlow §4.1 |
| — | Code chưa xong **BẮT BUỘC** nằm sau Feature Flag mặc định **OFF** trước khi merge vào `main` | OneFlow §4, §5.1 |
| — | **KHÔNG ĐƯỢC** deploy production bằng merge code. Merge vào `main` chỉ tới `dev`; production chỉ chạy từ tag | OneFlow §6 |

Khi guard chặn một lệnh: **KHÔNG ĐƯỢC** tìm đường vòng (alias, script, đổi cú pháp, `--no-verify`). Làm theo dòng
"Làm đúng" trong thông báo, hoặc dừng lại và hỏi người dùng. Guard chỉ là lớp nhắc của agent; chốt chặn thật là branch
protection và tag ruleset trên GitHub.

## 3. Chọn playbook

| Việc người dùng yêu cầu | Đọc |
|---|---|
| Quy ước tên nhánh, tag, merge method, Conventional Commits, quy tắc PR | [references/branching.md](references/branching.md) |
| Làm tính năng hoặc sửa lỗi thường: tạo nhánh → Draft PR → merge | [references/feature.md](references/feature.md) |
| Cắt bản phát hành, sửa lỗi trên release, chốt tag, sync-back | [references/release.md](references/release.md) |
| Sửa khẩn cấp lỗi production | [references/hotfix.md](references/hotfix.md) |
| Chỉ phát hành một phần, phụ thuộc chéo, loại trừ tính năng khỏi release | [references/scenarios.md](references/scenarios.md) |
| Tính phiên bản kế tiếp, `-rc.N`, tag monorepo, image tag theo môi trường | [references/versioning.md](references/versioning.md) |
| Dựng hoặc sửa GitHub Actions cho 3 tầng CI/CD | [references/cicd.md](references/cicd.md) |

Chỉ đọc file cần cho việc đang làm.

## 4. Hành động cần người dùng xác nhận rõ

Các việc sau ảnh hưởng tới môi trường dùng chung hoặc production. Agent **KHÔNG ĐƯỢC** tự làm khi người dùng chưa yêu
cầu rõ trong phiên hiện tại; nêu lệnh sẽ chạy và chờ xác nhận:

- Kích hoạt workflow gắn tag production (`gh workflow run <tagWorkflow>`).
- Merge PR vào `main` hoặc vào `release/*`.
- Tạo hoặc đẩy nhánh `release/*`, `hotfix/*` (đẩy lên là chạy Tier 2 → `uat`).
- Xóa nhánh trên remote.

Mở Draft PR, đẩy nhánh `feature/*`/`fix/*` của chính tác vụ đang làm thì không cần hỏi lại, trừ khi người dùng đã
dặn khác.

## 5. Ngoài phạm vi

- Repo chưa theo OneFlow (còn `develop`, `master`, Gitflow): **KHÔNG ĐƯỢC** tự chuyển đổi. Báo khoảng cách và để Tech
  Lead quyết định. Repo dùng mô hình khác **BẮT BUỘC** ghi lý do trong `README.md` và được Tech Lead duyệt (OneFlow §4).
- Cấu hình repo trên GitHub (branch protection, ruleset, Environment): skill chỉ liệt kê việc cần bật trong
  [references/cicd.md](references/cicd.md#6-cấu-hình-github-cần-bật-tay); không tự gọi API để đổi.
- Lambda (Serverless Framework) và quy ước `release/*` theo từng service trong monorepo chưa được chuẩn hóa: báo
  người dùng thay vì tự suy diễn.
