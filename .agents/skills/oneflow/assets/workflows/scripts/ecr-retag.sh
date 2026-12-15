#!/usr/bin/env bash
# PPAC OneFlow: gắn thêm tag cho một image đã có trên ECR mà không đổi digest (không pull, không build lại).
# Cài vào repo dịch vụ tại .github/scripts/ecr-retag.sh.
#
#   ecr-retag.sh <ecr-repository> <sha256:digest> <tag-mới>
#
# Chạy lại an toàn: tag đã trỏ đúng digest thì bỏ qua. Tag đã trỏ digest khác thì dừng với lỗi (ECR IMMUTABLE,
# KHÔNG ĐƯỢC tắt IMMUTABLE để ghi đè). Căn cứ: Versioning §1.1, §4.
set -euo pipefail

repository="${1:?Thiếu tên ECR repository}"
digest="${2:?Thiếu digest sha256:…}"
tag="${3:?Thiếu tag mới}"

[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::Digest không hợp lệ: $digest" >&2; exit 1; }

existing=$(aws ecr describe-images --repository-name "$repository" --image-ids imageTag="$tag" \
  --query 'imageDetails[0].imageDigest' --output text 2>/dev/null || true)
if [[ "$existing" == "$digest" ]]; then
  echo "Tag $tag đã trỏ vào $digest, bỏ qua."
  exit 0
fi
if [[ -n "$existing" && "$existing" != "None" ]]; then
  echo "::error::Tag $tag đã tồn tại và trỏ vào $existing, khác $digest." >&2
  exit 1
fi

# Lấy manifest nguyên bản (kể cả OCI image index do buildx tạo khi bật provenance/SBOM) và giữ đúng media type,
# để digest của tag mới trùng digest cũ.
image=$(aws ecr batch-get-image --repository-name "$repository" --image-ids imageDigest="$digest" \
  --accepted-media-types \
    application/vnd.oci.image.index.v1+json \
    application/vnd.oci.image.manifest.v1+json \
    application/vnd.docker.distribution.manifest.list.v2+json \
    application/vnd.docker.distribution.manifest.v2+json \
  --output json)
manifest=$(jq -r '.images[0].imageManifest // empty' <<<"$image")
media_type=$(jq -r '.images[0].imageManifestMediaType // empty' <<<"$image")
[[ -n "$manifest" ]] || { echo "::error::Không tìm thấy image $repository@$digest." >&2; exit 1; }

aws ecr put-image --repository-name "$repository" --image-tag "$tag" \
  --image-manifest "$manifest" ${media_type:+--image-manifest-media-type "$media_type"} >/dev/null

echo "Đã gắn $repository:$tag → $digest."
