# OpenCodeReview tại PPAC

Lớp quy ước PPAC cho skill `open-code-review` và `open-code-review-delegate` (upstream `alibaba/open-code-review`
ở tag ghim). Skill upstream là nguồn cho cách chạy `ocr`; file này chỉ thêm quy ước của PPAC.

| Thuộc tính | Giá trị |
|---|---|
| CLI | `ocr` 1.14.6 (`npm install -g @alibaba-group/open-code-review@1.14.6`) |
| Quy tắc review (commit) | `.opencodereview/rule.json`, mẫu khung ở `rule.example.json` cùng thư mục này |
| Cấu hình LLM cá nhân | `~/.opencodereview/config.json` (`ocr config provider`), **KHÔNG** commit |
| Lệnh Claude Code | `/open-code-review` (native), `/open-code-review-delegate` (dùng model của agent, không cần API key riêng) |
| Workflow trên PR | mẫu `ocr-review.yml` cùng thư mục này, chép vào `.github/workflows/` khi được duyệt |

## 1. Quy tắc

- Review của AI chỉ là **tư vấn**: **KHÔNG ĐƯỢC** thay approval của người review theo GitSecOps §4 (≥ 1 approval,
  ≥ 2 với thay đổi auth/IaC/pipeline/secrets). Job OCR trên PR **KHÔNG ĐƯỢC** là required status check cho tới khi
  nhóm chấp nhận tỷ lệ false positive.
- `rule.json` xuất phát từ quy ước và rủi ro có thật của repo (ngôn ngữ, thư mục, lỗi từng gặp), xếp **từ cụ thể đến
  tổng quát** (mục khớp đầu tiên thắng), **NÊN** giữ `merge_system_rule: true`. Kiểm tra bằng `ocr rules check <file>`.
- Các vùng PPAC luôn có quy tắc riêng: xử lý dữ liệu cá nhân và sinh trắc học (không log PII/biometric), xác thực và
  phân quyền, truy vấn DB, handler API (validate input, lỗi theo chuẩn 1.2 Design API).
- **KHÔNG ĐƯỢC** ghi API key, token, endpoint nội bộ vào file commit. Trên CI dùng Secrets/Variables; với AWS Bedrock
  **NÊN** dùng OIDC.
- Mặc định chạy chế độ delegate (`/open-code-review-delegate`) khi đang làm việc với agent: không cần cấu hình provider
  riêng và không gửi diff tới thêm một bên thứ ba.

## 2. Lệnh thường dùng

```bash
ocr review --preview           # file nào được review và vì sao bị loại, không tốn token
ocr review                     # thay đổi chưa commit
ocr review --from main         # nhánh hiện tại so với main
ocr scan --path <module>       # rà toàn bộ file của một module lạ
ocr rules check <file>         # quy tắc nào áp dụng cho file
```

## 3. Workflow `ocr-review.yml`

Mẫu đã sửa theo 2.3 CI/CD §6 so với ví dụ upstream: trigger `pull_request` (không dùng `pull_request_target`),
action ghim theo commit SHA của tag `v1.14.6` và `ocr_version` cố định, `permissions` tối thiểu, bỏ chế độ re-review
qua comment. PR từ fork không có secret nên job bỏ qua. Biến cần tạo: Secrets `OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN`;
Variables `OCR_LLM_MODEL`, `OCR_LLM_USE_ANTHROPIC`.
