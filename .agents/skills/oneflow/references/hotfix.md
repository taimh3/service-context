# Playbook: hotfix lỗi production (`hotfix/*`)

Căn cứ: PPAC OneFlow §4, §8 (Golden Rule 2); Versioning §3.1, §3.2 (luồng hotfix).

```text
main ──●────────●────────●────────●────────M──►
        │ (tag v1.1.0)                    ▲  (sync-back bắt buộc)
        └── hotfix/BE-5010-fix-auth ──●───┘
                                     (rc.1 → uat, tag v1.1.1 → prod)
```

## 0. Hotfix có thật sự cần không?

Lỗi nằm trong tính năng còn sau Feature Flag: **tắt cờ trên dashboard** là rollback tức thì, không cần `git revert`,
không cần deploy lại (OneFlow §5). Báo người dùng phương án này trước. Chỉ làm hotfix khi lỗi nằm ngoài cờ hoặc tắt cờ
không đủ.

## 1. Tìm tag production đang chạy

```bash
git fetch origin --tags --prune
node .agents/skills/oneflow/scripts/context.cjs
```

`versions.latestProd` là tag production mới nhất; `versions.nextHotfix` là phiên bản hotfix (PATCH + 1). Nếu
production không chạy tag mới nhất (đã rollback), hỏi người dùng tag đang chạy thật; nguồn sự thật là manifest
`prod` trong repo GitOps.

## 2. Tách nhánh từ tag

```bash
git switch -c hotfix/BE-5010-fix-auth v1.1.0
```

- **KHÔNG ĐƯỢC** tách từ `main`: `main` chứa code mới chưa phát hành (guard chặn, luật G5).
- Tên nhánh theo ticket, không theo phiên bản.

## 3. Sửa và kiểm thử

- Sửa tối thiểu đủ để khắc phục; không gộp thêm tính năng hay refactor.
- Thêm test tái hiện lỗi; chạy test cục bộ.
- Commit `fix(<scope>): …`.

## 4. Đẩy nhánh và mở PR về `main`

```bash
git push -u origin hotfix/BE-5010-fix-auth     # kích hoạt Tier 2: build mới, tag v1.1.1-rc.1 → uat
gh pr create --base main --title "fix(auth): <mô tả>" --body-file <file>
```

- Đẩy nhánh là chạy pipeline lên `uat`: cần người dùng xác nhận (SKILL.md §4).
- PR vẫn qua pipeline; được rút gọn còn **1 reviewer**.
- Image hotfix được build mới từ nhánh hotfix (Versioning §3.1) và **BẮT BUỘC** qua `uat` trước khi lên `prod`.

## 5. Chốt và deploy

Khi bản `-rc.N` đã kiểm thử trên `uat` và người dùng yêu cầu chốt:

```bash
gh workflow run release-tag.yml --ref hotfix/BE-5010-fix-auth
```

Workflow gắn tag `v1.1.1` trên commit cuối của nhánh hotfix, tag kích hoạt deploy `prod`. **KHÔNG ĐƯỢC** gắn tag tay.

## 6. Sync-back về `main` (bắt buộc)

Nếu quên bước này, lỗi sẽ "hồi sinh" ở bản phát hành kế tiếp.

```bash
gh pr merge hotfix/BE-5010-fix-auth --merge --delete-branch    # PR đã mở ở bước 4, sau khi đủ approval
```

- **BẮT BUỘC** merge commit (không squash) để tag `v1.1.1` nằm trong lịch sử `main`.
- Đang có `release/*` mở song song: bản sửa **NÊN** được đưa vào nhánh release đó bằng PR `fix/*` tách từ nhánh
  release (cherry-pick commit hotfix), để bản phát hành kế tiếp không mất bản vá trước khi nó sync-back.

## 7. Kiểm tra cuối

- [ ] `hotfix/*` tách từ tag production, không từ `main`.
- [ ] Tag do pipeline gắn; image đã qua `uat`.
- [ ] Đã merge về `main` bằng merge commit; đã xóa nhánh hotfix.
- [ ] Nhánh `release/*` đang mở (nếu có) cũng đã có bản vá.
