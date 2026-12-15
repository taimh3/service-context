#!/usr/bin/env bash
# PPAC OneFlow: tính phiên bản cho nhánh release/* hoặc hotfix/* đang build.
# Cài vào repo dịch vụ tại .github/scripts/oneflow-version.sh. Cần lịch sử đầy đủ (checkout fetch-depth: 0).
#
#   oneflow-version.sh <tên-nhánh>
#
# In ra dạng key=value (ghi thẳng vào "$GITHUB_OUTPUT" được):
#   kind      release | hotfix
#   version   vX.Y.Z sẽ phát hành
#   released  true nếu tag vX.Y.Z đã tồn tại cho nhánh này (lần đẩy sau khi chốt, ví dụ khi giải quyết xung đột sync-back)
#   head_rc   tag rc đang trỏ vào HEAD (rỗng nếu chưa có)
#   next_rc   tag rc kế tiếp nếu HEAD chưa có rc
#
# Căn cứ: PPAC OneFlow §4; Versioning §2.2 (rc bắt đầu từ 1, tăng mỗi lần sửa), §3.1.
set -euo pipefail

branch="${1:?Thiếu tên nhánh}"
remote="${ONEFLOW_REMOTE:-origin}"
main="${ONEFLOW_MAIN_BRANCH:-main}"
semver='^v([0-9]+)\.([0-9]+)\.([0-9]+)$'

fail() {
  echo "::error::$1" >&2
  exit 1
}

released=false
case "$branch" in
  release/*)
    kind=release
    version="${branch#release/}"
    [[ "$version" =~ $semver ]] || fail "Nhánh '$branch' sai mẫu release/vX.Y.Z."
    if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then released=true; fi
    ;;
  hotfix/*)
    kind=hotfix
    # Tag production gần nhất mà HEAD chứa. Hotfix tách từ tag production nên đây là tag gốc, trừ khi chính nhánh
    # này đã được chốt (tag mới chỉ nằm trên nhánh này).
    nearest=$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude '*-rc.*' HEAD 2>/dev/null || true)
    [[ "$nearest" =~ $semver ]] || fail "Nhánh '$branch' không chứa tag production vX.Y.Z nào. Hotfix BẮT BUỘC tách từ tag production."
    nearest_commit=$(git rev-list -n 1 "$nearest")
    elsewhere=$(git branch -r --contains "$nearest_commit" --format='%(refname:short)' \
      | grep -E -x "$remote/($main|release/.+|hotfix/.+)" | grep -v -x -F "$remote/$branch" || true)
    if [[ -z "$elsewhere" ]]; then
      version="$nearest"
      released=true
    else
      version="v${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.$((BASH_REMATCH[3] + 1))"
      if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then
        latest=$(git tag -l 'v[0-9]*' | grep -E "$semver" | sort -V | tail -n 1)
        fail "Tag $version đã tồn tại: nhánh tách từ $nearest nhưng production đã ở bản mới hơn (mới nhất: $latest). Tạo lại nhánh hotfix từ tag production đang chạy."
      fi
    fi
    ;;
  *)
    fail "Nhánh '$branch' không phải release/* hoặc hotfix/*."
    ;;
esac

head_rc=$(git tag --points-at HEAD -l "${version}-rc.*" | sort -V | tail -n 1)
last_rc=$(git tag -l "${version}-rc.*" | sed -E 's/.*-rc\.([0-9]+)$/\1/' | grep -E '^[0-9]+$' | sort -n | tail -n 1 || true)
next_rc="${version}-rc.$(( ${last_rc:-0} + 1 ))"

printf 'kind=%s\nversion=%s\nreleased=%s\nhead_rc=%s\nnext_rc=%s\n' "$kind" "$version" "$released" "$head_rc" "$next_rc"
