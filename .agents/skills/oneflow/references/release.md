# Playbook: bản phát hành (`release/vX.Y.Z`)

Căn cứ: PPAC OneFlow §4, §6, §7 (bước 4–6), §10; Versioning §2.2, §3.

```text
main ──●──────●──────●───────────────────────M──►
        \                                    /
         release/v1.1.0 ──●(rc.1)──●(rc.2, tag v1.1.0)
```

Mọi bước dưới đây chỉ thực hiện khi người dùng yêu cầu rõ (SKILL.md §4).

## 1. Chọn phiên bản

```bash
git fetch origin --tags --prune
node .agents/skills/oneflow/scripts/context.cjs
```

Lấy `versions.nextRelease.version`. Script suy ra từ Conventional Commits trên `main` kể từ tag production mới nhất
(`feat` → MINOR, `fix`/`perf` → PATCH, `!`/`BREAKING CHANGE` → MAJOR). `bump: "none"` nghĩa là chưa có gì cần phát
hành. `bump: "initial"` nghĩa là repo chưa có tag production; hỏi người dùng phiên bản đầu tiên.

Báo người dùng phiên bản đề xuất kèm lý do và chờ xác nhận. Kiểm tra không còn `release/*` khác đang mở (`open.release`).

## 2. Cắt nhánh release

```bash
git switch -c release/v1.1.0 origin/main
git push -u origin release/v1.1.0       # kích hoạt Tier 2 → uat, tag v1.1.0-rc.1
```

Pipeline Tier 2 re-tag image đã build trên `main` (hoặc build mới nếu chưa có), tạo `v1.1.0-rc.1` và deploy lên `uat`.
Từ lúc này nhánh release **đóng băng phạm vi**: không thêm tính năng mới.

## 3. Sửa lỗi phát hành

Lỗi QA tìm thấy được sửa **trực tiếp trên nhánh release, qua PR**:

```bash
git switch -c fix/BE-4801-rounding origin/release/v1.1.0
# sửa, commit
git push -u origin HEAD
gh pr create --base release/v1.1.0 --title "fix(checkout): round VIP discount" --body-file <file>
```

- Nhánh sửa tách từ `release/v1.1.0` và PR vào `release/v1.1.0`; tên vẫn theo mẫu `fix/<ticket-id>-<mô-tả>`.
- Mỗi PR merge vào nhánh release tạo `-rc.N` mới (`rc.2`, `rc.3`…) và deploy lại `uat`.
- Bản sửa về `main` qua bước sync-back ở §5; không cần PR riêng vào `main`.

## 4. Chốt bản phát hành (Tier 3)

Khi QA duyệt bản rc mới nhất trên `uat`, người dùng yêu cầu chốt. Kích hoạt workflow gắn tag (tên trong
`.oneflow.json` → `release.tagWorkflow`, mặc định `release-tag.yml`):

```bash
gh workflow run release-tag.yml --ref release/v1.1.0
gh run watch "$(gh run list --workflow release-tag.yml --limit 1 --json databaseId -q '.[0].databaseId')"
```

Workflow kiểm tra digest trên `uat` khớp rc mới nhất của nhánh, gắn tag `v1.1.0` trên commit cuối của nhánh. Tag kích
hoạt deploy `prod`: re-tag đúng digest đã pass `uat` (không build lại), chờ reviewer qua GitHub Environment `prod`.

- **KHÔNG ĐƯỢC** chạy `git tag v1.1.0` hay `gh release create`. Repo chưa có workflow gắn tag thì dừng lại, báo người
  dùng, và trỏ tới [cicd.md](cicd.md).
- Tag là trigger duy nhất lên production. Merge code không deploy production.

## 5. Sync-back về `main`

Ngay sau khi tag `vX.Y.Z` được tạo:

```bash
gh pr create --base main --head release/v1.1.0 --title "chore(release): sync-back v1.1.0" --body "Sync-back release/v1.1.0 (tag v1.1.0) về main."
gh pr merge release/v1.1.0 --merge --delete-branch     # sau khi đủ approval
```

- **BẮT BUỘC** dùng **merge commit** để commit đã gắn tag nằm trong lịch sử `main` (OneFlow §4.1).
- Xung đột khi sync-back: giải quyết bằng một commit merge ngay trong PR sync-back (`gh pr checkout <số-PR>`,
  `git merge origin/main`, sửa xung đột, `git push`). Workflow Tier 2 bỏ qua nhánh release đã có tag chính thức, nên
  lần đẩy này không sinh rc mới. **KHÔNG ĐƯỢC** rebase nhánh release.
- Nhánh release có commit loại trừ từ `chore/vX.Y.Z-*` thì làm thêm §6.

## 6. Điều chỉnh riêng cho bản phát hành (`chore/vX.Y.Z-*`)

Dùng khi phải sửa code chỉ cho bản phát hành này, ví dụ loại trừ một tính năng khỏi kết quả trả về
([scenarios.md §3](scenarios.md#3-loại-trừ-tính-năng-cùng-sửa-shared-model)):

```bash
git switch -c chore/v1.6.0-exclude-f8 origin/release/v1.6.0
# sửa, commit: "chore(release): exclude F8 from v1.6.0"
git push -u origin HEAD
gh pr create --base release/v1.6.0 --title "chore(release): exclude F8 from v1.6.0" --body-file <file>
```

Sau sync-back (§5), commit loại trừ đã vào `main` và sẽ tắt luôn F8 trên `main`. **BẮT BUỘC** mở PR riêng revert nó:

```bash
git switch -c fix/BE-4900-restore-f8 origin/main
git revert <sha-commit-loại-trừ>      # hoặc -m 1 <sha> nếu PR chore được merge bằng merge commit
git push -u origin HEAD
gh pr create --base main --title "revert: restore F8 on main after v1.6.0" --body-file <file>
```

## 7. Kiểm tra cuối

- [ ] `release/*` tách từ `main`; tag do pipeline gắn; production dùng đúng digest đã pass `uat`.
- [ ] Đã merge ngược `release/*` về `main` bằng merge commit; đã xóa nhánh release.
- [ ] Commit loại trừ (nếu có) đã được revert trên `main`.
- [ ] Cờ của các tính năng trong bản phát hành vẫn OFF cho tới khi Product Owner bật.
