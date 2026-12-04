# Releasing

A release is two steps: a pull request that bumps the version, then a run of the
[Release workflow](https://github.com/scality/mountpoint-s3-csi-driver/actions/workflows/release.yaml)
with that version.

## Release a new driver version

1. On a branch from `main`, run:

   ```bash
   mage release:bump patch   # or minor, or major
   ```

   It writes the next version in every place that holds it (Chart.yaml, values.yaml `image.tag`, the
   docs install and upgrade commands, the docs image references and version table, the test image
   example) and adds a section for it at the top of [docs/release-notes.md](docs/release-notes.md),
   with `TODO` markers.

2. Write the release notes: replace every `TODO` of the new section (the release date, what changed
   for users). `mage release:check` passes once every version place holds the Chart.yaml version and
   the new section has no `TODO` left. The Release Check workflow runs it on every pull request.

3. Open the pull request, get it reviewed, merge it.

4. Run Release: **Actions > Release > Run workflow**, on `main`. Enter the version of
   `charts/scality-mountpoint-s3-csi-driver/Chart.yaml` as the tag (for example `2.2.1`).

The run publishes the docs, the driver image `ghcr.io/scality/mountpoint-s3-csi-driver:<tag>`, the test
image `ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:<tag>`, the Helm chart and the GitHub release.

## Version places

The places that hold the version are listed once, in `versionPlaces` in
[magefiles/release_version.go](magefiles/release_version.go); `release:bump` and `release:check` both
use that list. When a document gains a version that must follow each release, add it there.
