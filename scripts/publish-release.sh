#!/usr/bin/env bash
# Release publication is resumable. Never overwrite an existing asset/tag.
set -euo pipefail

: "${GH_REPO:?}" "${REF_TYPE:?}" "${REF_NAME:?}" "${HEAD_SHA:?}" "${APP_VERSION:?}" "${RUN_NUMBER:?}"
shopt -s nullglob
files=(release/*)
[[ "${#files[@]}" -eq 7 ]] || { echo 'Expected six packages and SHA256SUMS' >&2; exit 1; }

# Echo the resolved commit, or an empty string for a genuinely absent tag.
tag_commit() {
  local tag="$1" value type sha
  if ! value=$(gh api "repos/$GH_REPO/git/ref/tags/$tag" --jq '.object | [.type,.sha] | @tsv' 2>&1); then
    if grep -q 'HTTP 404' <<<"$value"; then return 0; fi
    echo "$value" >&2
    return 1
  fi
  read -r type sha <<<"$value"
  for _ in 1 2 3 4; do
    if [[ "$type" == commit ]]; then printf '%s\n' "$sha"; return 0; fi
    [[ "$type" == tag ]] || return 1
    value=$(gh api "repos/$GH_REPO/git/tags/$sha" --jq '.object | [.type,.sha] | @tsv') || return 1
    read -r type sha <<<"$value"
  done
  return 1
}

if [[ "$REF_TYPE" == tag ]]; then
  tag="$REF_NAME"
else
  tag="v$APP_VERSION"
  existing=$(tag_commit "$tag")
  # A previous failed publication may have already created our exact tag.
  # Reuse it; only a tag belonging to another commit needs the fallback.
  if [[ -n "$existing" && "$existing" != "$HEAD_SHA" ]]; then
    tag="v$APP_VERSION-build.$RUN_NUMBER"
  fi
fi

view_release() {
  gh release view "$tag" --json tagName,targetCommitish,isDraft,assets
}

# Verify every asset against the locally checked artifact, not just its name.
verify_assets() {
  local json="$1" file filename digest
  for file in "${files[@]}"; do
    filename="${file##*/}"
    digest="sha256:$(sha256sum "$file" | awk '{print $1}')"
    jq -e --arg name "$filename" --arg digest "$digest" \
      '([.assets[] | select(.name == $name and .digest == $digest and .state == "uploaded")] | length) == 1' \
      <<<"$json" >/dev/null || { echo "Missing or unverified asset: $filename" >&2; return 1; }
  done
}

publish_once() {
  local existing json draft target_commit file filename digest
  local -a target missing=()
  existing=$(tag_commit "$tag") || return 1
  if [[ -n "$existing" ]]; then
    [[ "$existing" == "$HEAD_SHA" ]] || { echo "Tag $tag points to another commit" >&2; return 1; }
    target=(--verify-tag)
  else
    [[ "$REF_TYPE" != tag ]] || return 1
    target=(--target "$HEAD_SHA")
  fi
  if ! json=$(view_release 2>/dev/null); then
    # Draft first, so incomplete assets never become the public latest release.
    gh release create "$tag" "${target[@]}" --draft --generate-notes --title "dir-serve $tag" || return 1
    json=$(view_release) || return 1
  fi
  target_commit=$(jq -r '.targetCommitish' <<<"$json") || return 1
  if [[ -z "$existing" && "$target_commit" != "$HEAD_SHA" ]]; then
    echo "Release $tag targets a different commit: $target_commit" >&2
    return 1
  fi
  draft=$(jq -r '.isDraft' <<<"$json") || return 1
  if [[ "$draft" == true ]]; then
    for file in "${files[@]}"; do
      filename="${file##*/}"
      digest="sha256:$(sha256sum "$file" | awk '{print $1}')"
      if jq -e --arg name "$filename" '[.assets[] | select(.name == $name)] | length > 0' <<<"$json" >/dev/null; then
        # Do not clobber partially uploaded or mismatched assets.
        jq -e --arg name "$filename" --arg digest "$digest" \
          '([.assets[] | select(.name == $name and .digest == $digest and .state == "uploaded")] | length) == 1' \
          <<<"$json" >/dev/null || { echo "Existing asset needs inspection: $filename" >&2; return 1; }
      else
        missing+=("$file")
      fi
    done
    if (( ${#missing[@]} )); then gh release upload "$tag" "${missing[@]}" || return 1; fi
    json=$(view_release) || return 1
    verify_assets "$json" || return 1
    gh release edit "$tag" --draft=false --latest || return 1
    json=$(view_release) || return 1
  fi
  [[ "$(jq -r '.isDraft' <<<"$json")" == false ]] || return 1
  verify_assets "$json" || return 1
  existing=$(tag_commit "$tag") || return 1
  [[ "$existing" == "$HEAD_SHA" ]] || return 1
  echo "Released $tag"
}

for attempt in 1 2 3 4; do
  if publish_once; then exit 0; fi
  echo "Publication attempt $attempt not confirmed; rechecking release state." >&2
  sleep "$((attempt * 3))"
done
echo "Release $tag could not be verified; existing assets were not overwritten." >&2
exit 1
