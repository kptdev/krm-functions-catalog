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

# Print the exact image tags to publish for a canonical Go function release.
# Requires a complete local tag list (checkout with fetch-depth: 0).
set -euo pipefail

function_name=${1:?function name is required}
version=${2:?release version is required}
number='0|[1-9][0-9]*'
release_pattern="^v($number)\.($number)\.($number)$"
prerelease_pattern="^v($number)\.($number)\.($number)-pre\.([1-9][0-9]*)$"

if [[ ! "$function_name" =~ ^[a-z0-9][a-z0-9_-]*$ ]]; then
  echo "Invalid function name: $function_name" >&2
  exit 1
fi
if [[ "$version" =~ $prerelease_pattern ]]; then
  printf '%s\n' "$version"
  exit 0
fi
if [[ ! "$version" =~ $release_pattern ]]; then
  echo "Expected vX.Y.Z or vX.Y.Z-pre.N, got: $version" >&2
  exit 1
fi
major=${BASH_REMATCH[1]}
minor=${BASH_REMATCH[2]}
prefix="functions/go/$function_name/"
all_tags=$(git tag -l "${prefix}v*")
releases=("$version")
major_releases=("$version")
minor_releases=("$version")
while IFS= read -r tag; do
  candidate=${tag#"$prefix"}
  if [[ "$candidate" =~ $release_pattern ]]; then
    releases+=("$candidate")
    if [[ "${BASH_REMATCH[1]}" == "$major" ]]; then
      major_releases+=("$candidate")
      if [[ "${BASH_REMATCH[2]}" == "$minor" ]]; then
        minor_releases+=("$candidate")
      fi
    fi
  fi
done <<< "$all_tags"

tags=("$version")
if [[ $(printf '%s\n' "${minor_releases[@]}" | sort -V | tail -n 1) == "$version" ]]; then
  tags+=("v$major.$minor")
fi
if [[ $(printf '%s\n' "${major_releases[@]}" | sort -V | tail -n 1) == "$version" ]]; then
  tags+=("v$major")
fi
if [[ $(printf '%s\n' "${releases[@]}" | sort -V | tail -n 1) == "$version" ]]; then
  tags+=(stable)
fi
(IFS=,; printf '%s\n' "${tags[*]}")
