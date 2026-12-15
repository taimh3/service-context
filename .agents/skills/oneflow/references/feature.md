# Playbook: tính năng và sửa lỗi thường (`feature/*`, `fix/*`)

Căn cứ: PPAC OneFlow §4, §5.1, §7 (bước 1–3).

## 1. Trước khi bắt đầu

Cần có:

- **Ticket id** (ví dụ `BE-4723`). Không có thì hỏi người dùng; **KHÔNG ĐƯỢC** bịa.
- Nếu tính năng chưa thể xong trong một PR: **tên cờ** (`<TICKET-ID>-<MÔ-TẢ>`, ví dụ `BE-4723-VIP-DISCOUNT`), **owner**
  và **ngày gỡ cờ** đã ghi trong ticket (OneFlow §5.1).

Chọn tiền tố: `feature/` cho chức năng mới, `fix/` cho lỗi không khẩn cấp. Lỗi đang ảnh hưởng production và không
chờ được bản phát hành kế tiếp thì dùng [hotfix.md](hotfix.md).

## 2. Tạo nhánh từ `main` mới nhất

```bash
git fetch origin
git switch -c feature/BE-4723-vip-discount origin/main
```

Working tree đang có thay đổi dở trên `main`: `git switch -c <nhánh>` mang thay đổi theo; không commit trên `main`.

## 3. Lập trình

- Code chưa hoàn thiện, hoặc chưa được phép tới tay người dùng, **BẮT BUỘC** nằm sau Feature Flag có giá trị mặc
  định **OFF** (kể cả khi không đọc được cấu hình). Kiểm tra cờ ở **một điểm vào** (route, handler, use case).
- Khi cờ OFF, endpoint công khai của tính năng trả lỗi chuẩn (`403`/`404`).
- Unit test **BẮT BUỘC** phủ cả hai nhánh ON và OFF.
- Commit theo Conventional Commits ([branching.md §3](branching.md#3-commit-conventional-commits)).

## 4. Mở Draft PR sớm

```bash
git push -u origin HEAD
gh pr create --base main --draft --title "feat(checkout): add VIP discount behind BE-4723-VIP-DISCOUNT" --body-file <file>
```

Draft PR chạy **Tier 1**: lint, typecheck, unit test, security scan, môi trường `preview` dùng một lần. Mô tả PR gồm
mục đích, ticket, cách kiểm thử, ảnh hưởng bảo mật và cách rollback (cờ nào cần tắt).

Nhánh **NÊN** sống ≤ 2 ngày, tối đa 1 tuần. Việc lớn hơn thì tách nhiều PR nhỏ cùng nằm sau một cờ.

## 5. Sẵn sàng merge

1. Rebase lên `origin/main` nếu nhánh tụt lại (`context.cjs` cảnh báo), chạy lại test.
2. `gh pr ready` khi đủ điều kiện review.
3. Sau khi pipeline pass và đủ approval, người dùng (hoặc agent khi được yêu cầu rõ) merge:

```bash
gh pr merge --squash --delete-branch   # nhánh nhiều commit vụn
gh pr merge --merge --delete-branch    # muốn giữ nguyên từng commit
```

Merge vào `main` chạy Tier 1 trên `main`: build image một lần, deploy lên `dev`. Cờ vẫn OFF. Code **không** lên
production cho tới khi có bản phát hành ([release.md](release.md)).

## 6. Sau khi phát hành

Product Owner bật cờ dần (nội bộ → một phần → toàn bộ). Khi cờ đã ON 100%, **NÊN** gỡ cờ và nhánh code chết trong vòng
**2 sprint**, bằng một ticket và nhánh `feature/*` hoặc `fix/*` mới (OneFlow §5.1, §7 bước 8).
