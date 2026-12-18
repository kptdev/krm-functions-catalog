#!/usr/bin/env bash

# Copyright 2026 The kpt Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -euo pipefail
scripts_dir=$(cd "$(dirname "$0")" && pwd)
temp_root=$(cd "${TMPDIR:-/tmp}" && pwd -P)
test_dir=$(mktemp -d "$temp_root/catalog-release-tags.XXXXXX")
cleanup() {
  # Delete only the resolved temporary directory created by this test.
  if [[ "$test_dir" == "$temp_root"/catalog-release-tags.* ]]; then
    rm -rf -- "$test_dir"
  fi
}
trap cleanup EXIT

git init -q "$test_dir/repo"
cd "$test_dir/repo"
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit --allow-empty -qm fixture

check_tags() {
  local function_name=$1 version=$2 expected=$3 actual
  actual=$(bash "$scripts_dir/release-image-tags.sh" "$function_name" "$version")
  if [[ "$actual" != "$expected" ]]; then
    printf 'FAIL %s %s: expected %s, got %s\n' "$function_name" "$version" "$expected" "$actual" >&2
    exit 1
  fi
}
check_tags set-namespace v0.1.0 v0.1.0,v0.1,v0,stable
for version in v1.2.3 v1.9.0 v2.0.0 v2.1.0-pre.1; do
  git tag "functions/go/set-namespace/$version"
done
git tag functions/go/another-function/v99.0.0
git tag set-namespace/v99.0.0
check_tags set-namespace v2.1.0 v2.1.0,v2.1,v2,stable
check_tags set-namespace v1.2.4 v1.2.4,v1.2
check_tags set-namespace v1.10.0 v1.10.0,v1.10,v1
check_tags set-namespace v1.2.2 v1.2.2
check_tags set-namespace v2.0.0 v2.0.0,v2.0,v2,stable
check_tags set-namespace v2.1.0-pre.2 v2.1.0-pre.2
for invalid in v1.2 v01.2.3 v1.2.3-beta.1 v1.2.3-pre.0 v1.2.3+build; do
  if bash "$scripts_dir/release-image-tags.sh" set-namespace "$invalid" >/dev/null 2>&1; then
    echo "Accepted invalid release version: $invalid" >&2
    exit 1
  fi
done

# Exercise the actual Docker build entry point without a daemon or publishing.
mkdir "$test_dir/bin"
cat > "$test_dir/bin/docker" <<'DOCKER'
#!/usr/bin/env bash
printf '%s\n' "$@" > "$DOCKER_ARGS"
DOCKER
chmod +x "$test_dir/bin/docker"
export PATH="$test_dir/bin:$PATH"
export DOCKER_ARGS="$test_dir/docker-args"
export CURRENT_FUNCTION=set-namespace
export EXPAND_TAGS=false
for version in v1.2.4-pre.1 v1.2.4; do
  TAG=$(bash "$scripts_dir/release-image-tags.sh" "$CURRENT_FUNCTION" "$version")
  export TAG
  bash "$scripts_dir/go-function-release.sh" push >/dev/null
  actual=$(grep '^ghcr.io/kptdev/krm-functions-catalog/set-namespace:' "$DOCKER_ARGS" | sed 's/.*://')
  expected=${TAG//,/$'\n'}
  if [[ "$actual" != "$expected" ]]; then
    echo "Docker publish expanded the exact release plan" >&2
    exit 1
  fi
done
# The legacy command generator must also use the canonical module tag prefix.
cat > "$test_dir/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' 'set-namespace v1.2.3 set-namespace/v1.2.3 2026-12-01'
GH
chmod +x "$test_dir/bin/gh"
command=$(bash "$scripts_dir/release-krm-functions.sh" set-namespace)
if [[ "$command" != 'gh release create functions/go/set-namespace/v1.2.4 '* ]]; then
  echo "Release command generator did not use the canonical Go module prefix" >&2
  exit 1
fi
printf 'PASS: release aliases, backports, prerelease isolation, canonical Git tags, and exact Docker tags\n'
