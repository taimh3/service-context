# Phiên bản, tag và image tag

Căn cứ: Versioning §1, §2, §3, §7.

## 1. Ba lớp định danh

| Lớp | Ví dụ | Vai trò |
|---|---|---|
| Git Version Tag | `v1.2.0`, `v1.2.0-rc.1` | Mốc phát hành theo SemVer 2.0 trên Git |
| Container Image Tag | `dev-20261126-3f9c2a1`, `v1.2.0` | Nhãn đọc được trên ECR, dùng cho lifecycle policy |
| Image Digest | `@sha256:4a7f…` | Định danh bất biến, là thứ thật sự được deploy |

Manifest GitOps **BẮT BUỘC** dùng dạng kết hợp `<registry>/<service>:<image-tag>@sha256:<digest>`.

## 2. Định dạng Git tag

| Loại repo | `uat` / `stag` (release candidate) | `prod` (release / hotfix) |
|---|---|---|
| Một dịch vụ | `vMAJOR.MINOR.PATCH-rc.<N>` | `vMAJOR.MINOR.PATCH` |
| Monorepo (Nx) | `<service>/vMAJOR.MINOR.PATCH-rc.<N>` | `<service>/vMAJOR.MINOR.PATCH` |

- Monorepo: Git tag có tiền tố `<service>/`; image tag trên ECR vẫn gọn (`v1.2.0`) vì mỗi service có ECR repository
  riêng. `repoType` và `services` khai báo trong `.oneflow.json`.
- **KHÔNG ĐƯỢC** gắn Git tag cho commit trên `main` khi deploy `dev`; `dev` định danh bằng image tag ngày + SHA.
- Tag `v*` và `*/v*` là protected; chỉ pipeline (GitHub App / OIDC workflow được ủy quyền) tạo.

## 3. Tăng phiên bản

| Commit kể từ tag production gần nhất | Phiên bản kế tiếp |
|---|---|
| Có `feat!:` hoặc footer `BREAKING CHANGE:` | MAJOR (`v1.3.0` → `v2.0.0`) |
| Có `feat:` | MINOR (`v1.2.1` → `v1.3.0`) |
| Chỉ có `fix:`, `perf:` | PATCH (`v1.2.0` → `v1.2.1`) |
| Chỉ có `docs`, `chore`, `ci`, `test`, `refactor`… | Không phát hành |
| Hotfix | PATCH + 1 từ tag production đang chạy |

`scripts/context.cjs` tính sẵn (`versions.nextRelease`, `versions.nextHotfix`). Thay đổi MAJOR của API công khai
**BẮT BUỘC** theo chính sách phiên bản API của PPAC (1.2 Design API §9): hỏi người dùng trước khi cắt MAJOR.

### Release candidate `-rc.N`

- `N` bắt đầu từ `1` khi cắt `release/vX.Y.Z` và tăng mỗi lần có PR sửa lỗi merge vào nhánh release.
- Sau khi `vX.Y.Z` lên `prod` và đã sync-back, **KHÔNG ĐƯỢC** dùng lại chuỗi `-rc.N` của phiên bản đó.

## 4. Image tag theo môi trường

| Môi trường | Trigger | Git tag | Image tag | Cách tạo image |
|---|---|---|---|---|
| `preview` (tùy chọn) | Mở/cập nhật PR vào `main` | Không | `pr-<số-PR>-<sha7>` | Build trên CI; chỉ push nếu có môi trường preview |
| `dev` | Merge PR vào `main` | Không | `dev-<YYYYMMDD>-<sha7>` (+ alias `sha-<sha7>`) | Build **một lần**, Trivy, SBOM, provenance, ký Cosign |
| `uat` / `stag` | Tạo `release/vX.Y.Z` hoặc merge fix vào nó; đẩy `hotfix/*` | `vX.Y.Z-rc.<N>` | `vX.Y.Z-rc.<N>` | Re-tag digest nếu commit đã có image; ngược lại build mới |
| `prod` | Pipeline gắn tag `vX.Y.Z` | `vX.Y.Z` | `vX.Y.Z` | **Re-tag** đúng digest đã pass `uat`, **KHÔNG ĐƯỢC** build lại |

`<sha7>` là 7 ký tự đầu của commit SHA (`git rev-parse --short=7 HEAD`).

## 5. Anti-pattern

| Không làm | Lý do |
|---|---|
| Deploy bằng `:latest`, `:dev`, `:staging`, `:prod` | Không tái lập được, không rollback chính xác |
| `docker build` lại cho từng môi trường | Đổi digest, vô hiệu kết quả test và chữ ký Cosign |
| Manifest chỉ có `@sha256:` hoặc chỉ có `:tag` | Mất khả năng đọc hoặc mất tính toàn vẹn |
| Gắn Git tag cho mọi commit trên `main` | Nhiễu lịch sử, dễ trigger nhầm pipeline production |
| Developer tự tạo tag `v*` từ máy cá nhân | Bỏ qua quality gate và quét bảo mật |
