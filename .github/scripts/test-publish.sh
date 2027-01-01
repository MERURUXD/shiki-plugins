#!/usr/bin/env bash
# Run from the repository root. All refs, keys and artifacts stay in the scratch directory.
set -euo pipefail
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP="$scratch"
export GIT_AUTHOR_NAME=Fixture GIT_AUTHOR_EMAIL=fixture@example.invalid
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"

git clone -q --no-local . "$scratch/source"
cd "$scratch/source"
git init -q --bare "$scratch/remote"
git remote set-url origin "$scratch/remote"
git push -q origin HEAD:main
export GITHUB_SHA
GITHUB_SHA=$(git rev-parse HEAD)

version=$(jq -er .version shiki.lock.json)
runtime=$(go mod download -json "github.com/MERURUXD/shiki@$version" | jq -er .Dir)
go -C "$runtime" run ./cmd/shiki-repo keygen "$scratch/key" > .github/release.pub
go -C "$runtime" run ./cmd/shiki-repo keygen "$scratch/wrong" > /dev/null
go build -o "$scratch/pluginctl" ./cmd/pluginctl
"$scratch/pluginctl" package --first-release --key "$scratch/key" --public-key .github/release.pub --name Previous
echo historical > dist/retired-1.0.0.wasm
git -C dist init -q -b dist
git -C dist remote add origin "$scratch/remote"
git -C dist add .
git -C dist commit -qm baseline
git -C dist push -q origin dist
export BASELINE INDEX_SHA
BASELINE=$(git -C dist rev-parse HEAD)
"$scratch/pluginctl" preflight --baseline dist --public-key .github/release.pub --out candidate
INDEX_SHA=$(shasum -a 256 candidate/index.json | cut -d' ' -f1)

script=.github/scripts/publish.sh
bash "$script" prepare
SHIKI_SIGNING_KEY=$(cat "$scratch/wrong") bash "$script" sign
if bash "$script" verify; then exit 1; fi
if bash "$script" publish; then exit 1; fi
mv signed "$scratch/rejected"
SHIKI_SIGNING_KEY=$(cat "$scratch/key") bash "$script" sign
if bash "$script" verify; then exit 1; fi
echo unrelated > signed/extra
if BASELINE=stale bash "$script" publish; then exit 1; fi
test "$(git --git-dir="$scratch/remote" rev-parse dist)" = "$BASELINE"
bash "$script" publish
git clone -q -b dist "$scratch/remote" "$scratch/published"
"$scratch/pluginctl" verify --dir "$scratch/published" --public-key .github/release.pub
test ! -e "$scratch/published/extra"
test "$(cat "$scratch/published/retired-1.0.0.wasm")" = historical
cmp candidate/index.json "$scratch/published/index.json"

mv signed "$scratch/first-signature"
mv candidate "$scratch/first-candidate"
BASELINE=$(git -C dist rev-parse HEAD)
"$scratch/pluginctl" preflight --reproduce --baseline dist --public-key .github/release.pub --out candidate
INDEX_SHA=$(shasum -a 256 candidate/index.json | cut -d' ' -f1)
bash "$script" prepare
cmp dist/index.json candidate/index.json
SHIKI_SIGNING_KEY=$(cat "$scratch/key") bash "$script" sign
bash "$script" verify
test "$(git --git-dir="$scratch/remote" rev-parse dist)" = "$BASELINE"
