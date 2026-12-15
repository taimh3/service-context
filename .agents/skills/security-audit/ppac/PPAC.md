# Security Audit tại PPAC

Lớp quy ước PPAC cho skill `security-audit` (thư mục cha, upstream `cloudflare/security-audit-skill` ở commit ghim).
Skill upstream là nguồn cho phương pháp 6 pha; file này chỉ thêm quy ước của PPAC. Khi hai bên khác nhau, file này
thắng.

| Thuộc tính | Giá trị |
|---|---|
| Output của một lần audit | `.security-audit/run-<N>/` trong repo (đã gitignore), thay cho mặc định upstream `~/security-audit-skill/<repo>/run-<N>` |
| Validator | `node .agents/skills/security-audit/validate-findings.cjs .security-audit/run-<N>/findings.json` và `validate-coverage-ledger.cjs` tương tự (không cần npm) |
| Chia sẻ kết quả | Chỉ finding đã `confirmed`, qua kênh bảo mật hạn chế; **KHÔNG** qua Git, PR hay issue công khai |

## 1. Hai chế độ

| Chế độ | Khi nào | Ghi file |
|---|---|---|
| Guidance (mặc định) | Câu hỏi bảo mật, review một thay đổi, điều tra một finding | Không tạo thư mục output |
| Full audit | Người dùng yêu cầu rõ "kiểm toán toàn repo", "pen test", "báo cáo" | `.security-audit/run-<N>/` |

## 2. Quy tắc

- Full audit chạy theo pha của upstream; **Hunter và Verifier ở hai phiên agent riêng** (mở phiên mới hoặc `/clear`)
  để Verifier không thừa hưởng giả định của Hunter.
- Trước khi ghi output vào `.security-audit/`, xác nhận thư mục này đã được gitignore
  (`git check-ignore -q .security-audit/ && echo ok`); không thì dừng, theo đúng điều kiện của upstream.
- Mức độ nghiêm trọng tính theo `Likelihood × Impact` thực tế. Lớp ngoài đã chặn thì thiếu lớp trong chỉ là
  *hardening note*. Không chứng minh được từ mã nguồn thì xếp `needs_validation`, không bịa.
- **KHÔNG ĐƯỢC** đọc hoặc trích nội dung `.env*`, `*.pem`, `*.key`, file credentials; chỉ nêu tên biến.
- Không chạy mã của repo đích khi không cô lập được (điều kiện sandbox của upstream).

## 3. Chọn hunting class cho stack PPAC

| Stack / vùng | Class nên bật |
|---|---|
| API Go/Node, JWT/OAuth, API Gateway | `WEB-PROTOCOL-AND-AUTH.md` |
| Dữ liệu định danh, sinh trắc học, multi-tenant, RBAC | `DATA-ISOLATION-AND-LIFECYCLE.md` |
| Terraform, Nomad job, Dockerfile, Lambda/Serverless | `CLOUD-AND-DEPLOYMENT.md` |
| Dependency, pipeline release, image signing | `SUPPLY-CHAIN-AND-RELEASE.md` |
| Kafka/Redpanda, gRPC, webhook | `PROTOCOLS-RPC-AND-MESSAGING.md` |
| Tích hợp LLM, agent, MCP | `AI-AND-LLM.md` |
| Frontend web | `CLIENT-SIDE.md` |
| Chỉ bật khi có C/C++, Rust, CGO | `MEMORY-SAFETY-AND-BINARY.md` |

Các class còn lại (`RESOURCE-EXHAUSTION-AND-AVAILABILITY.md`, `DESKTOP-MOBILE-AND-LOCAL-IPC.md`) chỉ bật khi
Reconnaissance cho thấy bề mặt tương ứng.
