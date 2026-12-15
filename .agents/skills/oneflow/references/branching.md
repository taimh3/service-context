# Quy ước nhánh, tag, merge, commit và PR

Căn cứ: PPAC OneFlow §2, §4, §4.1; GitSecOps §4.3–§4.5.

## 1. Nhánh và tag

`<ticket-id>` là mã ticket trên công cụ quản lý công việc của đội (Jira, GitHub Issues, Linear…), ví dụ `BE-4723`.
Mẫu ticket của repo nằm ở `ticketPattern` trong `.oneflow.json`. `<mô-tả>` là kebab-case chữ thường, ngắn.

| Nhánh / Tag | Tách từ | Kết thúc tại | Phương thức merge | Quy tắc |
|---|---|---|---|---|
| `main` | — | — | — | Nhánh sống duy nhất. Protected: cấm push trực tiếp, cấm force-push, chỉ thay đổi qua PR |
| `feature/<ticket-id>-<mô-tả>` | `main` | `main` | Squash (tùy chọn) | Sống ngắn: **NÊN ≤ 2 ngày**, tối đa 1 tuần. Code chưa xong **BẮT BUỘC** nằm sau Feature Flag mặc định OFF |
| `fix/<ticket-id>-<mô-tả>` | `main` | `main` | Squash (tùy chọn) | Như feature |
| `release/vX.Y.Z` | `main` | `main` | **Merge commit** | Đóng băng phạm vi phát hành, chạy trên `uat`. Chỉ nhận sửa lỗi phát hành (PR vào nhánh release) |
| `hotfix/<ticket-id>-<mô-tả>` | **Tag production** đang chạy | `main` | **Merge commit** | **KHÔNG ĐƯỢC** tách từ `main`. Vẫn qua PR và pipeline; được rút gọn còn 1 reviewer |
| `chore/vX.Y.Z-<mô-tả>` | `release/vX.Y.Z` | `release/vX.Y.Z` | Squash (tùy chọn) | Chỉ dùng cho điều chỉnh riêng của một bản phát hành |
| Tag `vMAJOR.MINOR.PATCH` | Commit cuối của `release/*` hoặc `hotfix/*` | — | — | Protected; chỉ pipeline release tạo. Là **trigger duy nhất** để deploy production |
| Tag `vX.Y.Z-rc.N` | Commit trên `release/*` hoặc `hotfix/*` | — | — | Protected; pipeline Tier 2 tạo khi deploy lên `uat` (Versioning §2.1) |

Ví dụ hợp lệ: `feature/BE-4723-vip-discount`, `fix/BE-4810-null-token`, `release/v1.1.0`,
`hotfix/BE-5010-fix-auth`, `chore/v1.6.0-exclude-f8`.

Ví dụ sai: `feature/vip-discount` (thiếu ticket), `feat/BE-1-x` (sai tiền tố), `release/1.1.0` (thiếu `v`),
`hotfix/v1.1.1` (hotfix đặt tên theo ticket, phiên bản do pipeline quyết định).

Không có nhánh tích hợp trung gian (`develop`, `staging`…). Trạng thái phát hành được xác định bằng tag, không bằng
nhánh.

## 2. Squash hay merge commit

| Phương thức | Nghĩa là gì | Dùng cho |
|---|---|---|
| **Merge commit** | Giữ nguyên các commit của nhánh, thêm 1 commit merge | **Bắt buộc** cho `release/*`, `hotfix/*` |
| **Squash** | Gộp mọi commit của nhánh thành **1 commit** trên nhánh đích | **Tùy chọn** cho `feature/*`, `fix/*`, `chore/*` |

- **Vì sao release/hotfix phải dùng merge commit:** commit đã gắn tag phải nằm trong lịch sử `main`. Squash hoặc rebase
  tạo commit mới, tag sẽ bị "mồ côi".
- **Khi nào nên squash:** nhánh có nhiều commit vụn ("fix typo", "fix lint"). Mỗi tính năng thành 1 commit, dễ
  `revert` / `cherry-pick` hơn.
- Đã squash thì xóa nhánh sau khi merge, **KHÔNG ĐƯỢC** commit tiếp trên nhánh đó.
- Lệnh: `gh pr merge --merge` (merge commit), `gh pr merge --squash --delete-branch` (squash).

## 3. Commit: Conventional Commits

**BẮT BUỘC** theo [Conventional Commits](https://www.conventionalcommits.org/): `<type>(<scope>): <mô tả>`.

| `type` | Ảnh hưởng phiên bản (Versioning §2.2) |
|---|---|
| `feat` | MINOR |
| `fix`, `perf` | PATCH |
| `feat!:` / `fix!:` hoặc footer `BREAKING CHANGE:` | MAJOR |
| `refactor`, `test`, `docs`, `build`, `ci`, `chore`, `security` | Không tạo bản phát hành |

- Mỗi commit là một thay đổi logic nhỏ, build được, liên kết ticket khi có.
- **KHÔNG ĐƯỢC** commit bí mật (mật khẩu, API key, token, private key, file `.env` thật).
- Khi squash, tiêu đề PR trở thành commit message trên `main`, nên tiêu đề PR cũng **BẮT BUỘC** theo Conventional
  Commits.

## 4. Pull Request

| Quy tắc | Yêu cầu |
|---|---|
| Kích thước | **NÊN** ≤ 400 dòng thay đổi (không tính file sinh tự động) |
| Mô tả | Mục đích, ticket, cách kiểm thử, ảnh hưởng bảo mật, cách rollback (tắt cờ nào) |
| Pipeline | Mọi job bắt buộc phải pass trước khi merge |
| Reviewer | ≥ 1 approval từ người không phải tác giả; ≥ 2 với thay đổi về xác thực/phân quyền, IaC, pipeline, secrets; hotfix được rút gọn còn 1 |
| Draft | Mở Draft PR sớm để chạy Tier 1 và có môi trường `preview` |
| Phản hồi review | ≤ 1 ngày làm việc |

## 5. Giữ nhánh mới

Slide gốc của OneFlow nhấn mạnh "rebase hằng ngày"; tài liệu chuẩn không biến nó thành luật. Áp dụng ở mức **NÊN**:

- Rebase nhánh `feature/*`/`fix/*` **của chính mình** lên `origin/main` hằng ngày để giải quyết xung đột ở máy cá nhân:
  `git fetch origin && git rebase origin/main`, rồi `git push --force-with-lease` (chỉ cho nhánh của mình).
- **KHÔNG ĐƯỢC** rebase `release/*`, `hotfix/*` hay nhánh người khác đang dùng chung.
