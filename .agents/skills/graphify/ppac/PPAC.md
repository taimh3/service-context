# Graphify tại PPAC

Lớp quy ước PPAC cho skill `graphify` (thư mục cha, do `graphify install --project --platform agents` sinh). Skill
upstream là nguồn cho cách dùng CLI; file này chỉ thêm quy ước của PPAC. Khi hai bên khác nhau, file này thắng.

| Thuộc tính | Giá trị |
|---|---|
| CLI | `graphify` 0.9.108 (`uv tool install "graphifyy[mcp]==0.9.108"`); phiên bản ghim trong `.agents/ppac-skills.lock.json` |
| Output | `.graphify-out/` ở root repo, đặt bằng biến môi trường `GRAPHIFY_OUT=.graphify-out`; **KHÔNG ĐƯỢC** commit |
| Nơi đặt `GRAPHIFY_OUT` | `env` trong `.claude/settings.json` (Claude Code), `env` của server MCP, `export` trong `ai-tooling.mk` (`make graph-*`, `make arch-*`) |
| MCP | `graphify-mcp .graphify-out/graph.json` (stdio), khai báo trong `.mcp.json` và `.cursor/mcp.json` |

## 0. Thư mục output: `.graphify-out/`, không phải `graphify-out/`

Skill upstream (thư mục cha) ghi `graphify-out/` ở nhiều chỗ. Tại PPAC, **mọi** chỗ đó hiểu là `.graphify-out/`:

- Lệnh CLI (`graphify update`, `extract`, `query`, `path`, `affected`, `explain`, `tree`…) đọc `GRAPHIFY_OUT` và tự
  dùng `.graphify-out/`. Agent nào không nhận `env` từ `.claude/settings.json` (Codex, Cursor, Gemini…) thì
  **BẮT BUỘC** chạy kèm biến: `GRAPHIFY_OUT=.graphify-out graphify <lệnh>`, hoặc dùng `make graph-*`.
- Đường dẫn file ghi trong skill (ví dụ `graphify-out/graph.json`, `graphify-out/GRAPH_REPORT.md`) thì đọc ở
  `.graphify-out/…`.
- Pipeline dựng graph bằng LLM của skill upstream (`/graphify <path>` dựng mới, các mục Step 1 trở đi) ghi cứng
  `graphify-out/` trong các đoạn Python và sẽ tách output ra hai thư mục. **KHÔNG ĐƯỢC** dùng pipeline đó trong repo
  dịch vụ; dựng và cập nhật graph bằng `make graph-build` / `graphify update .`.
- Thấy thư mục `graphify-out/` xuất hiện ở root là dấu hiệu một lệnh đã chạy thiếu `GRAPHIFY_OUT`: xóa nó và chạy lại
  đúng cách (cả hai tên đều đã được gitignore).

## 1. Khi nào dùng

| Việc | Lệnh |
|---|---|
| Trước khi sửa hoặc refactor một hàm/module dùng chung: phạm vi ảnh hưởng | `graphify affected "<Symbol>" --depth 2` |
| Hiểu một luồng: ai gọi ai | `graphify path "<Entry>" "<Target>"`, `graphify query "<câu hỏi>" --budget 1500` |
| Vai trò của một thành phần lạ | `graphify explain "<Node>"` |
| Sau khi code thay đổi | `graphify update .` (tăng dần); dựng lại toàn bộ bằng `make graph-build` |

Repo có `include .agents/skills/arch-from-graph/assets/ai-tooling.mk` trong Makefile thì dùng các target
`make graph-*` tương ứng.

## 2. Quy tắc

- Graph là **gợi ý**: cạnh có thể cũ hoặc suy diễn. Trước khi kết luận hoặc sửa code, **BẮT BUỘC** đọc lại dòng mã
  nguồn mà kết quả trích (`src=file:Lnn`). Mã nguồn và graph khác nhau thì mã nguồn đúng.
- **KHÔNG ĐƯỢC** commit `.graphify-out/`: nó chứa cấu trúc mã nguồn và có thể lộ tên nội bộ. Chia sẻ kết quả bằng
  trích dẫn ngắn trong PR, không gửi `graph.json`.
- Mặc định dựng graph **chỉ từ mã nguồn** (`--code-only`, AST tại máy, không cần API key). Dùng chế độ trích xuất bằng
  LLM (tài liệu, ảnh, video) thì nội dung được gửi ra model bên ngoài: **KHÔNG ĐƯỢC** chạy trên thư mục có dữ liệu
  cá nhân, sinh trắc học hay bí mật.
- **KHÔNG ĐƯỢC** đổi `GRAPHIFY_OUT` sang giá trị khác `.graphify-out` (MCP, Makefile và tài liệu đều trỏ tới tên này).
- Nâng phiên bản CLI là việc của repo `system-design-ppac` (sửa `ai-agent/skills/manifest.json` qua PR), không tự
  `uv tool upgrade` rồi cài lại skill trong từng repo.
