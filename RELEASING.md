# Releasing

A release is two steps, and nobody types a version: a pull request that bumps the version, then one
click on the [Release workflow](https://github.com/scality/mountpoint-s3-csi-driver/actions/workflows/release.yaml).
The workflow reads the version from `charts/scality-mountpoint-s3-csi-driver/Chart.yaml` and decides
what to publish.

## Release a new driver version

1. On a branch from `main` (or from the `hotfix/*` branch of an older line), run:

   ```bash
   mage release:bump patch   # or minor, or major
   ```

   It writes the next version in every place that holds it (Chart.yaml, values.yaml `image.tag`, the
   docs install and upgrade commands, the docs image references and version table, the test image
   example) and adds a section for it at the top of [docs/release-notes.md](docs/release-notes.md),
   with `TODO` markers.

   A `hotfix/*` branch cut from 2.2.0 or older still has the old Release workflow, which asks for a
   typed tag and always moves the docs `latest` and default to it. It also lacks what this workflow
   needs: its build stamps 2.1.1 (Makefile `VERSION`), so the plan stops with "the driver binary
   reports 2.1.1", and its `tests/e2e/README.md` has no test image version, so `release:check` fails
   with "no version found". Before releasing from such a branch, backport the test image
   ([#388](https://github.com/scality/mountpoint-s3-csi-driver/pull/388)), the Makefile change
   ([#389](https://github.com/scality/mountpoint-s3-csi-driver/pull/389)), this workflow and the
   `release:*` targets; or release it with its old workflow, which moves the docs `latest` to it.

2. Write the release notes: replace every `TODO` of the new section (the release date, what changed
   for users). `mage release:check` passes once every version place holds the Chart.yaml version and
   the new section has no `TODO` left. The Release Check workflow runs it on every pull request.

3. Open the pull request, get it reviewed, merge it.

4. Run Release: **Actions > Release > Run workflow**, on `main` (or on the `hotfix/*` branch). There
   are no inputs.

The run summary says what it does. Before it publishes anything, a full release checks that the
driver binary reports the Chart.yaml version and builds both images (linux/amd64 and linux/arm64)
without pushing them. Then it publishes, in this order: the git tag `<version>`, the driver image
`ghcr.io/scality/mountpoint-s3-csi-driver:<version>`, the test image
`ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:<version>`, the Helm chart (once the published
driver image reports its version), the docs and the GitHub release. The docs and the GitHub release
become "latest" only when the version is the highest release; a release on an older line leaves them
alone.

## Changes that need no release

These files need no version bump, and Release stops on them with "nothing to release"; the docs site
gets them with the next release:

- the files that need no e2e run (the `paths-ignore` list of
  [e2e-tests.yaml](.github/workflows/e2e-tests.yaml): `docs/`, Markdown files at the repository root,
  `mkdocs.yml`, `requirements.txt`, `NOTICE`, `.lychee.toml`, `.markdownlint.yaml`) and `.github/`;
- the files that no shipped artifact contains (`unshippedPaths` in
  [magefiles/release_plan.go](magefiles/release_plan.go)): `.golangci.yaml`, `.pre-commit-config.yaml`,
  `codecov.yml`, `.claude/`, `LICENSE`, `tests/controller/`, `tests/sanity/`, `tests/upgrade/` and
  `tests/helm/`.

Any other change, `tests/e2e/` and `magefiles/` included (they build the test image), is a driver
change: bump the version first.

## What the run says

| Run summary or error | Meaning | What to do |
|----------------------|---------|------------|
| Full release V | V is new and one step after the last release | Nothing |
| Resume release V | An earlier run published part of V | Nothing: it publishes only what is missing |
| Stop: driver files changed since V | V is released and driver files changed | Bump the version (step 1) |
| Stop: nothing to release | V is released and no driver file changed since | Nothing |
| Stop: the driver binary reports X, not V | The build does not stamp the Chart.yaml version | Fix the build (Makefile `VERSION`), then run Release again |
| Stop: V is not one step after the last release L | Chart.yaml skips or goes back a version | Bump from L with `mage release:bump` |
| Stop: V is partly released ... run Release on tag V | An earlier run failed and the branch moved since | [Resume](#resume-a-failed-release) on tag V |
| Stop: V is partly published but has no git tag V | V was published outside this workflow | Abandon V: bump to the next version |
| Stop: the run is on tag T but its Chart.yaml version is V | Release ran on a tag whose Chart.yaml holds another version | Run Release on `main`, on the `hotfix/*` branch, or on the tag of the version to resume |
| `Release runs on main, hotfix/* or a release tag X.Y.Z (to resume it), not on '<ref>'` | Release was started on another branch or tag (Check the ref step) | Run it on `main`, on a `hotfix/*` branch, or on tag `<version>` to resume it |
| `cannot tell whether <image or release> exists: ...` | ghcr.io or the GitHub API gave an answer other than found or not found (outage, rate limit, permissions); nothing was published | Run Release again later; for a local preview, set `GITHUB_TOKEN` |
| The Fresh plan job failed | The attempt reused an earlier plan ("Re-run failed jobs"); nothing was published | Start a new run, or Re-run all jobs |
| `release:check` failed | A version place differs from Chart.yaml, or the notes have a `TODO` | Fix the listed lines |

## Resume a failed release

A full release tags the commit before it publishes anything. If a later job fails (for example an
image push), start a new run of Release, or use **Re-run all jobs** on the failed run. Never use
"Re-run failed jobs": it reuses the first plan, which may be stale, so the publish jobs skip and the
Fresh plan job fails. Run it:

- on `main` (or the `hotfix/*` branch), if nothing was merged since the release commit;
- otherwise on the tag: **Run workflow > Use workflow from > Tags > `<version>`**.

It publishes only what is missing, from the tagged commit, and never overwrites a published image or
chart. It redeploys the docs of that X.Y only if no newer X.Y.* release exists. If the build cannot
succeed from the tagged commit, abandon the version: bump to the next one (step 1) with the fix.

## Preview

`git fetch --tags origin && mage release:plan` prints the decision locally. It only reads git, ghcr.io
and the GitHub API (set `GITHUB_TOKEN` to avoid the API rate limit), and for a full release or a
resume it builds the binaries with `make bin` to check the driver version.

## Version places

The places that hold the version are listed once, in `versionPlaces` in
[magefiles/release_version.go](magefiles/release_version.go); `release:bump` and `release:check` both
use that list. When a document gains a version that must follow each release, add it there.
