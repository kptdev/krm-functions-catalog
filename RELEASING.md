# Release Process

This doc covers the release process for the functions in the
krm-functions-catalog repo.

1. Checking the [CI status](https://github.com/kptdev/krm-functions-catalog/actions/workflows/ci.yaml) of the main branch. 
   If the CI is failing on the main, we need to fix it before doing a release.
1. Go to the [releases pages] in your browser.
1. Click `Draft a new release` to create a new release for a function. The tag
   version format should be `functions/go/{function-name}/{semver}`. e.g.
   `functions/go/set-namespace/v0.1.0`. The release name should be
   `{function-name} {semver}` (see [VERSIONING.md](https://github.com/kptdev/governance/blob/main/VERSIONING.md) for the semver strategy).
   The release notes for this function should be in the body.
1. Click `Publish release` button.
1. Verify the new functions are released in ghcr.io/kptdev/krm-functions-catalog/{function-name}:{semver} or, if using the GitHub based CD flow, check
   the relevant [GitHub packages section](https://github.com/orgs/kptdev/packages?repo_name=krm-functions-catalog)
1. Send an announcement on the [kpt slack channel]

## Git tags and Go modules

The canonical release tag is `functions/go/<function-name>/vX.Y.Z`, or
`functions/go/<function-name>/vX.Y.Z-pre.N` for a pre-release. The prefix matches
the module directory in this repository and its `go.mod` module path. For example,
`functions/go/set-namespace/v0.4.0` releases
`github.com/kptdev/krm-functions-catalog/functions/go/set-namespace` at `v0.4.0`.

New releases do not create `<function-name>/vX.Y.Z` aliases. Existing aliases are
historical tags; do not delete or move them. Go modules use fully specified
versions and never use floating `vX` or `vX.Y` Git tags.

## Container image tags

Images use `ghcr.io/kptdev/krm-functions-catalog/<function-name>:<tag>`.
The automated workflows implement the governance versioning policy:

| Event | Tags published |
| --- | --- |
| Merge to `main`, including documentation-only changes | `latest` and the short commit SHA |
| Non-prerelease `vX.Y.Z` | Immutable `vX.Y.Z`; `vX.Y` if newest in that minor line; `vX` if newest in that major line; `stable` if newest overall |
| Pre-release `vX.Y.Z-pre.N` | Only immutable `vX.Y.Z-pre.N` |

A release never changes `latest`. A pre-release never changes `stable`, `latest`,
`vX.Y`, or `vX`. Before the first non-prerelease, an image has no `stable` tag.
Backport releases may advance their minor line without moving the major or
`stable` aliases backward. Only canonical Git release tags are considered when
selecting the newest version; legacy short aliases and pre-releases are excluded.

The tag workflow checks out the complete Git tag history and runs
`scripts/release-image-tags.sh` to select exact image tags. It disables the build
script's default abbreviation expansion so backports cannot accidentally move a
newer floating tag. Coordinate releases for the same function so they do not
publish concurrently. A rollback of a mutable tag requires maintainer review.

Preview a release plan without building or publishing:

```shell
git fetch origin --tags
bash scripts/release-image-tags.sh set-namespace v0.4.1
```

Run the release-policy regression tests, including a mock Docker publish that
checks pre-release isolation and backport aliases:

```shell
bash scripts/release-image-tags-test.sh
```

These tests create only local temporary Git tags and mock Docker; they do not
publish a real pre-release or modify GHCR. Maintainers should also verify tag
inventories and image digests after deployment of workflow changes. Existing
missing or incorrect aliases require a reviewed registry repair; merging these
workflow changes does not retroactively repair published images.

## Updating or creating function docs

After creating a release, open a new PR to update/create the docs:

1. Ensure you are on the `main` branch and it is up to date
2. Create a new branch for the doc update:
   ```shell
   git checkout -b docs/set-namespace-v0.4
   ```
3. Run the doc generation for the released function:
   ```shell
   make generate-docs FN=set-namespace
   ```
4. Preview the docs locally (see [documentation/README.md](documentation/README.md)):
   ```shell
   make serve-docs
   ```
5. Commit the generated docs and submit a PR

See `make help` for additional targets.

[repo]: https://github.com/kptdev/krm-functions-catalog
[releases pages]: https://github.com/kptdev/krm-functions-catalog/releases
[kpt slack channel]: https://kubernetes.slack.com/channels/kpt/
