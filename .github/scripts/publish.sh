#!/usr/bin/env bash
# Run on the protected runner, from a fresh main checkout with dist/ beside candidate/.
set -euo pipefail

pin=.github/release.pub

check_heads() {
  local refs
  refs=$(git -C dist ls-remote origin refs/heads/main refs/heads/dist)
  if [[ $(git -C dist rev-parse HEAD) != "$BASELINE" ||
        $(awk '$2 == "refs/heads/dist" {print $1}' <<<"$refs") != "$BASELINE" ||
        $(awk '$2 == "refs/heads/main" {print $1}' <<<"$refs") != "$GITHUB_SHA" ]]; then
    echo "main or dist moved since preflight. Run CI on the current main." >&2
    exit 1
  fi
}

verify_signed() {
  cmp candidate/index.json signed/index.json
  cp "$pin" signed/repo.pub
  "$RUNNER_TEMP/pluginctl" verify --dir signed --public-key "$pin"
}

case "$1" in
  prepare)
    check_heads
    go build -o "$RUNNER_TEMP/pluginctl" ./cmd/pluginctl
    "$RUNNER_TEMP/pluginctl" verify --dir dist --public-key "$pin"
    printf '%s  candidate/index.json\n' "$INDEX_SHA" | shasum -a 256 -c -
    "$RUNNER_TEMP/pluginctl" verify --dir candidate --public-key candidate/repo.pub

    # Compile only the pinned signing tool here. Never run plugin tests with the release key.
    version=$(jq -er .version shiki.lock.json)
    module=$(go mod download -json "github.com/MERURUXD/shiki@$version")
    runtime=$(jq -er --slurpfile lock shiki.lock.json '
      select(.Sum == $lock[0].sum and .GoModSum == $lock[0].goModSum) | .Dir' <<<"$module")
    go -C "$runtime" build -mod=readonly -o "$RUNNER_TEMP/shiki-repo" ./cmd/shiki-repo
    ;;
  sign)
    : "${SHIKI_SIGNING_KEY:?Configure the existing signing key in the plugin-release environment}"
    [[ ! -e signed && ! -L signed ]] || { echo "Signing requires a fresh output directory." >&2; exit 1; }
    umask 077
    key=$(mktemp "$RUNNER_TEMP/shiki-key.XXXXXXXX")
    trap 'rm -f "$key"' EXIT
    printf '%s\n' "$SHIKI_SIGNING_KEY" > "$key"
    unset SHIKI_SIGNING_KEY
    modules=()
    while IFS= read -r file; do
      modules+=("candidate/$file")
    done < <(jq -r '.plugins[].url' candidate/index.json)
    "$RUNNER_TEMP/shiki-repo" build -key "$key" -name "$(jq -r .name candidate/index.json)" -out signed "${modules[@]}"
    ;;
  verify)
    verify_signed
    cmp dist/index.json signed/index.json
    cmp dist/index.json.sig signed/index.json.sig
    check_heads
    changes=$(git -C dist status --porcelain)
    [[ -z "$changes" ]] || { echo "The dist checkout changed during verification." >&2; exit 1; }
    echo "Verified the published index and signature at $BASELINE without modifying dist."
    ;;
  publish)
    verify_signed
    jq -er '.plugins[] | .url, (.icon.url // empty)' signed/index.json > "$RUNNER_TEMP/assets"
    printf '%s\n' index.json index.json.sig >> "$RUNNER_TEMP/assets"
    while IFS= read -r file; do
      asset="signed/$file"
      case "$file" in
        index.json|index.json.sig) ;;
        *)
          if [[ -e dist/$file || -L dist/$file ]]; then
            cmp "$asset" "dist/$file" || { echo "Refusing to replace $file. Bump the plugin version." >&2; exit 1; }
            continue
          fi ;;
      esac
      cp "$asset" "dist/$file"
      git -C dist add -- "$file"
    done < "$RUNNER_TEMP/assets"
    "$RUNNER_TEMP/pluginctl" verify --dir dist --public-key "$pin"
    check_heads
    git -C dist -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
      commit -m "chore(dist): publish plugins from $GITHUB_SHA"
    git -C dist push origin HEAD:refs/heads/dist
    ;;
  *) exit 2 ;;
esac
