---
name: arch-from-graph
description: "Builds code-accurate Archify diagram specs from graphify evidence (query/path/affected/explain) plus source reads, so diagrams reflect the real code instead of memory. Use ONLY when a diagram was explicitly requested (by the user or via a `make arch-*` target) for a repo that has .graphify-out/ (GRAPHIFY_OUT); pairs with the archify skill for rendering (vẽ sơ đồ kiến trúc, sequence, trước/sau thay đổi từ mã nguồn)."
license: Internal (PPAC)
metadata:
  source: system-design-ppac/ai-agent/skills/arch-from-graph
---

# arch-from-graph

Archify render và kiểm tra sơ đồ; skill này cung cấp **dữ kiện**. **KHÔNG ĐƯỢC** vẽ từ trí nhớ hay từ quy ước đặt
tên: mọi node và cạnh phải truy được về một kết quả Graphify hoặc một dòng mã đã đọc.

Cần: skill `graphify` (`.agents/skills/graphify/`, graph ở `.graphify-out/graph.json`) và skill `archify`
(`.agents/skills/archify/`, CLI `node .agents/skills/archify/bin/archify.mjs`). Chưa có graph thì dựng bằng
`make graph-build`. Mọi lệnh `graphify` chạy với `GRAPHIFY_OUT=.graphify-out` (Claude Code và `make` đã tự đặt; agent
khác thì thêm vào đầu lệnh).

## 1. Câu hỏi → loại sơ đồ

| Câu hỏi | Loại |
|---|---|
| Có những thành phần nào, nối với nhau ra sao | `architecture` |
| Thứ tự gọi chính xác của một request (kể cả trả về, async) | `sequence` |
| Các bước, cổng, retry của một quy trình | `workflow` |
| Dữ liệu, token, bản ghi đi đâu và lưu ở đâu | `dataflow` |
| Chuyển trạng thái | `lifecycle` |

Giữ **một** luồng chính: 8–12 node cho architecture, ≤ 10 participant cho sequence. Chi tiết đưa vào card, không thêm
cạnh.

## 2. Thu thập bằng chứng (có giới hạn)

Chạy trong repo (hoặc thêm `--graph <đường-dẫn>` cho graph gộp nhiều repo):

```bash
graphify query "<chủ đề>" --budget 1500          # thành phần và cạnh ứng viên
graphify path "<EntryPoint>" "<Target>"           # chuỗi gọi cụ thể cho sequence
graphify affected "<Symbol>" --depth 2            # phạm vi ảnh hưởng của thay đổi dự kiến
graphify explain "<Node>"                         # vai trò của node chưa rõ
```

Xác nhận từng bước bằng cách đọc dòng `src=file:Lnn` được trích (`rg -n`, đọc ±20 dòng). Cạnh trong graph có thể cũ
hoặc suy diễn: mã nguồn khác graph thì mã nguồn đúng và bỏ cạnh đó.

Luồng qua nhiều service: xác nhận cả ranh giới HTTP/RPC: nơi đăng ký route, lời gọi client (URL hoặc tên biến môi
trường như `CONFIG_AUTH_SERVICE_URL`), và handler ở phía bên kia.

## 3. Sổ bằng chứng (nằm trong spec)

Với mỗi node/participant và cạnh/message, ghi file nguồn và dòng vào trường evidence/source của spec theo
`references/repository-authoring.md` của archify, để `finalize --repo-root` kiểm tra được nguồn gốc. Điều gì chưa xác
minh trong mã thì ghi `assumed` trong card, **KHÔNG ĐƯỢC** trình bày như sự thật.

## 4. Chuyển cho archify

Ghi spec ứng viên vào đường dẫn được giao (mặc định `docs/architecture/specs/<tên>.json`), rồi chạy archify `finalize`
với `--repo-root <root repo>` và `--quality showcase`, output `docs/architecture/diagrams/<tên>.html` (commit cùng
spec), thư mục kiểm tra `--out-dir` đặt trong `.archify/` (nháp). Sửa theo delivery contract của archify (có giới hạn
số lần). Báo lại: đường dẫn HTML, các file bằng chứng đã dùng, các mục `assumed`.

## 5. Trước/sau một thay đổi dự kiến

- **before**: trạng thái hiện tại, bằng chứng từ mã như trên.
- **after**: bản sao của before, CHỈ áp dụng thay đổi đề xuất; ghi rõ mục mới/đổi/bỏ trong mô tả. Giữ nguyên id của
  thành phần không đổi để `archify compare architecture before.json after.json` so được.

## 6. Target make

`assets/ai-tooling.mk` gói các lệnh trên thành target `make graph-*` và `make arch-*` (kể cả `arch-current`,
`arch-plan`, `arch-sequence` chạy Claude Code không tương tác). Repo dùng bằng một dòng trong `Makefile`:

```make
include .agents/skills/arch-from-graph/assets/ai-tooling.mk
```

## 7. Không bao giờ

Vẽ khi không được yêu cầu. Sửa mã nguồn. In bí mật từ file cấu hình hay env (chỉ dùng **tên** biến).
