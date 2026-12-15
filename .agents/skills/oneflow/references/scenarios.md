# Tình huống thực chiến

Căn cứ: slide "Modern Release Architecture" (thực chiến #1–#3), PPAC OneFlow §5. Phần lớn các tình huống được giải quyết
bằng Feature Flags; thao tác Git đặc biệt là ngoại lệ, chỉ dùng khi người dùng đã cân nhắc và yêu cầu.

## 1. Tính năng đã vào `main` nhưng chưa được phát hành

Tình huống: tính năng A và B đều đã merge vào `main`. Sát giờ phát hành, Product Owner chỉ muốn phát hành A.

| Ưu tiên | Phương án | Cách làm | Khi nào dùng |
|---|---|---|---|
| **1 (mặc định)** | **Feature Flag** | Cắt release bình thường. Code B lên production nhưng cờ B = OFF | Gần như mọi trường hợp. Không thao tác Git |
| 2 | **Selective cherry-pick** | Cắt `release/vX.Y.Z` từ tag cũ (ví dụ `v1.0.0`) thay vì từ `main`, rồi cherry-pick riêng các commit của A qua PR | Khi artifact **BẮT BUỘC** không chứa mã B (yêu cầu bảo mật, bản quyền) |
| 3 | **Git revert** | PR `fix/*` vào `main` chạy `git revert -m 1 <merge-commit-của-B>` (hoặc `git revert <sha>` nếu B được squash) | Chỉ khi B bị hủy vĩnh viễn hoặc sai kiến trúc nghiêm trọng |

- Phương án 2 lệch khỏi luật "`release/*` tách từ `main`" (OneFlow §4): **BẮT BUỘC** có người dùng xác nhận và ghi lý
  do trong mô tả PR. Sau khi phát hành vẫn sync-back về `main` bằng merge commit.
- Phương án 3 là thay đổi trên `main`: muốn đưa B trở lại thì revert chính commit revert, qua PR.
- B chưa có cờ: đó là vi phạm luật feature (OneFlow §4). Báo người dùng và đề xuất thêm cờ trước khi cắt release.

## 2. Phụ thuộc chéo giữa tính năng

Tình huống: F1 gọi F3, F3 gọi F4. Cần phát hành F1, F3 nhưng **BẮT BUỘC** chặn F4. Tách bằng Git sẽ vỡ biên dịch.

Giải pháp hai tầng:

| Tầng | Nội dung |
|---|---|
| Binary | F1, F3, F4 cùng nằm trong một bản build để thỏa ràng buộc biên dịch |
| Gatekeeper | Cờ F1 = ON, cờ F3 = ON, cờ F4 = OFF. Endpoint công khai của F4 trả `403`; F4 chỉ chạy nội bộ cho F3 |

Không cần thao tác Git đặc biệt. Kiểm tra: test phủ trường hợp cờ F4 OFF mà F3 vẫn chạy đúng.

## 3. Loại trừ tính năng cùng sửa shared model

Tình huống: F6, F7, F8 cùng sửa một model lõi. Cần phát hành F6, F7 nhưng **BẮT BUỘC** loại F8 khỏi dữ liệu trả về,
và cờ không che được (ví dụ field của F8 lộ ra trong response).

1. Giải quyết xung đột ở `main`: chấp nhận cả ba thay đổi model vào `main` để code biên dịch được.
2. Cắt `release/v1.6.0` từ `main` (đang chứa cả ba).
3. Tạo `chore/v1.6.0-exclude-f8` từ `release/v1.6.0`, sửa trực tiếp để vô hiệu hóa phần F8 (gán rỗng, bỏ field khỏi
   serialization như `json:"…,omitempty"`), PR vào `release/v1.6.0`.
4. Chốt tag như bình thường. F8 không xuất hiện trên production nhưng vẫn nằm trên `main` chờ ngày ra mắt.
5. Sau sync-back, **BẮT BUỘC** revert commit loại trừ trên `main` ([release.md §6](release.md#6-điều-chỉnh-riêng-cho-bản-phát-hành-chorevxyz-)).

Feature Flag vẫn cho phép tắt F6 hoặc F7 trên production nếu có sự cố.

## 4. Lỗi trên production

Theo thứ tự:

1. Lỗi nằm trong tính năng có cờ: **Toggle OFF** trên dashboard. Không `git revert`, không deploy lại.
2. Bản phát hành trước đó ổn: rollback bằng PR revert ở repo GitOps (đưa manifest `prod` về digest của tag cũ).
3. Cần sửa code: [hotfix.md](hotfix.md).
