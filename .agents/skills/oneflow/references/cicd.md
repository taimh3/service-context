# CI/CD 3 tầng trên GitHub Actions

Căn cứ: PPAC OneFlow §6, §10; Versioning §3–§6; 2.3 CI/CD §5, §6, §8; 2.4 IaC và GitOps §12.

## 1. Ba tầng và workflow mẫu

| Tầng | Trigger | Môi trường | Workflow mẫu (`assets/workflows/`) |
|---|---|---|---|
| Tier 1 | PR (kể cả Draft) vào `main` hoặc `release/*` | `preview` (tùy chọn) | `ci.yml`: validate, build, Trivy; chỉ push `pr-<số>-<sha7>` khi `PREVIEW_ENABLED=true` |
| Tier 1 | Merge vào `main` | `dev` | `ci.yml`: build **một lần**, tag `dev-<YYYYMMDD>-<sha7>` + `sha-<sha7>`, SBOM, provenance, Cosign, ghi `envs/dev` |
| Tier 2 | Đẩy `release/vX.Y.Z` hoặc `hotfix/*` | `uat` / `stag` | `release.yml`: tính `vX.Y.Z-rc.N`, re-tag hoặc build, gắn Git tag rc, ghi `envs/<staging>` |
| Cổng vào Tier 3 | Chạy tay trên nhánh release/hotfix | — | `release-tag.yml`: kiểm tra staging chạy đúng rc của commit cuối, gắn tag `vX.Y.Z` |
| Tier 3 | Tag `vX.Y.Z` | `prod` | `deploy-prod.yml`: duyệt qua Environment `prod`, `cosign verify`, re-tag digest sang `vX.Y.Z`, PR vào `envs/prod`, PR sync-back |

Hai script dùng chung đi kèm, cài vào `.github/scripts/`:

| Script | Việc |
|---|---|
| `oneflow-version.sh` | Từ tên nhánh tính `version`, `released`, `head_rc`, `next_rc`. Hotfix lấy PATCH + 1 từ tag production gốc; từ chối hotfix tách từ tag cũ hơn production |
| `ecr-retag.sh` | Gắn thêm tag cho digest có sẵn trên ECR, giữ nguyên media type nên digest không đổi; chạy lại an toàn |

Luồng một bản phát hành:

```text
merge PR → main ─(ci)→ image sha-3f9c2a1 + dev-… ──────────────→ envs/dev
release/v1.2.0 ─(release)→ re-tag v1.2.0-rc.1, Git tag rc.1 ────→ envs/uat
PR fix → release/v1.2.0 ─(release)→ build mới v1.2.0-rc.2 ──────→ envs/uat
gh workflow run release-tag.yml --ref release/v1.2.0 → Git tag v1.2.0
tag v1.2.0 ─(deploy-prod, chờ duyệt)→ re-tag digest rc.2 → v1.2.0 → PR envs/prod; PR sync-back → main
```

## 2. Quy tắc bắt buộc khi sửa workflow

- Ghim mọi action theo **commit SHA đầy đủ** kèm comment phiên bản. Lấy SHA từ release chính thức
  (`git ls-remote --tags https://github.com/<owner>/<repo> refs/tags/<tag>` hoặc `gh api`), kiểm tra security advisory
  của action, để Dependabot cập nhật về sau.
- Giá trị từ `${{ }}` đi qua `env:` rồi mới dùng trong `run:` (chống script injection).
- `permissions` tối thiểu ở cấp workflow (`contents: read`); job cần thêm quyền tự khai báo.
- Xác thực AWS bằng OIDC (`id-token: write`), không dùng access key dài hạn.
- **KHÔNG ĐƯỢC** `docker build` ở bước lên `prod`. Production chỉ re-tag digest đã pass staging.
- **KHÔNG ĐƯỢC** thêm trigger `push: tags` nào khác ngoài `deploy-prod.yml`, và không cho deploy production từ nhánh.
- Tag `v*` do pipeline đẩy bằng **GitHub App token**. Tag hoặc PR do `GITHUB_TOKEN` tạo không kích hoạt workflow khác,
  nên `deploy-prod` và CI trên PR sync-back sẽ không chạy.

## 3. Biến và secret của repo dịch vụ

| Tên | Loại | Ví dụ | Dùng ở |
|---|---|---|---|
| `ECR_REPOSITORY` | Variable | `graph-api` | Mọi workflow; cũng là tên file `envs/<env>/<service>.yaml` |
| `AWS_ACCOUNT_ID` | Variable | `123456789012` | Mọi workflow |
| `AWS_REGION` | Variable | `eu-west-2` (mặc định) | Mọi workflow |
| `STAGING_ENV` | Variable | `uat` (mặc định) hoặc `stag` | `release`, `release-tag` |
| `GITOPS_REPO` | Variable | `ppac-gitops` (tên repo, cùng organization) | Mọi workflow ghi GitOps |
| `GITOPS_APP_ID` / `GITOPS_APP_KEY` | Variable / Secret | — | GitHub App có quyền ghi repo GitOps |
| `RELEASE_APP_ID` / `RELEASE_APP_KEY` | Variable / Secret | — | GitHub App được bypass tag ruleset và tạo PR trong repo dịch vụ |
| `PREVIEW_ENABLED` | Variable | `true` | Tùy chọn, bật push image của PR |

Có thể dùng một GitHub App cho cả hai vai trò nếu nó được cài trên cả hai repo.

## 4. IAM role (OIDC)

| Role | Quyền ECR tối thiểu | Trust `sub` |
|---|---|---|
| `gha-ecr-push` | `GetAuthorizationToken`, `BatchCheckLayerAvailability`, `InitiateLayerUpload`, `UploadLayerPart`, `CompleteLayerUpload`, `PutImage`, `BatchGetImage`, `DescribeImages` | `repo:<org>/<repo>:ref:refs/heads/main`, `…:ref:refs/heads/release/*`, `…:ref:refs/heads/hotfix/*`, `…:pull_request` (chỉ khi bật preview) |
| `gha-ecr-promote` | `GetAuthorizationToken`, `BatchGetImage`, `DescribeImages`, `PutImage` | `repo:<org>/<repo>:environment:prod` |

Trust policy **BẮT BUỘC** ràng buộc `sub` theo repo và nhánh/môi trường, không dùng wildcard toàn organization
(2.3 CI/CD §6.2).

## 5. Repo GitOps

Workflow mẫu giả định mỗi môi trường có file `envs/<env>/<service>.yaml` với trường `.image` dạng
`<registry>/<service>:<image-tag>@sha256:<digest>`. `dev` và staging được commit thẳng; `prod` đi qua PR có
CODEOWNERS duyệt. Repo GitOps có cấu trúc khác (Helm values, Kustomize overlay, Nomad job) thì sửa biểu thức `yq` và
đường dẫn ở các bước "Bump image reference" và "Open promotion PR".

## 6. Cấu hình GitHub cần bật tay

Skill không tự đổi cấu hình repo. Liệt kê các mục dưới cho người dùng (người có quyền admin) bật:

| Mục | Cấu hình |
|---|---|
| Ruleset nhánh `main` | Bắt buộc PR, bắt buộc status check `ci` pass, ≥ 1 approval, reset approval khi có commit mới, cấm force-push, cấm xóa. **Không** bật *Require linear history* |
| Ruleset nhánh `release/*` | Bắt buộc PR, cấm force-push; cho GitHub App release bypass nếu cần |
| Ruleset tag `v*` (và `*/v*` cho monorepo) | Chỉ GitHub App release được tạo, cập nhật, xóa |
| Merge button | Cho phép **Squash** và **Create a merge commit**; tắt **Rebase merge** |
| Environment `prod` | Required reviewers, *Prevent self-review*, deployment branches and tags: chỉ tag `v*` |
| Environment `uat`/`stag` | Tùy chọn reviewer QA; deployment branches: `release/*`, `hotfix/*` |
| ECR repository | `image_tag_mutability = "IMMUTABLE"`, lifecycle policy `assets/ecr-lifecycle-policy.json` (Terraform) |

## 7. Chưa hỗ trợ

| Trường hợp | Cách xử lý |
|---|---|
| Monorepo (Nx) nhiều service | Workflow mẫu dành cho repo một dịch vụ. Tag `<service>/vX.Y.Z` và quy ước nhánh release theo service chưa được chuẩn hóa: báo người dùng, không tự suy diễn |
| AWS Lambda (Serverless Framework) | Đóng gói và deploy theo 2.3 CI/CD §5.4, không đi qua ECR/GitOps: báo "chưa hỗ trợ" |
| Đã có reusable workflow dùng chung (ví dụ `ppac-platform/.github/workflows/service-ci.yml`) | Sinh `ci.yml` gọi reusable workflow đó thay cho job build tự chứa; giữ nguyên Tier 2, Tier 3 |
