//go:build mage

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/magefile/mage/sh"
)

// Release plan: what the Release workflow does for the Chart.yaml version V,
// from the git tags, the files changed since them and the published artifacts
// of V (see RELEASING.md).

const (
	defaultRepository   = "scality/mountpoint-s3-csi-driver"
	chartName           = "scality-mountpoint-s3-csi-driver"
	testImageDockerfile = "tests/e2e/Dockerfile"
	maxListedFiles      = 5
)

// Release tags; the upstream v* and helm-chart-* tags are not ours.
var releaseTagPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Changed files fall in two classes:
//   - neutral files (neutralPaths and unshippedPaths): the files that need no e2e
//     run, as listed in the paths-ignore of .github/workflows/e2e-tests.yaml,
//     plus .github/, plus the files no shipped artifact contains. They need no
//     version bump (the docs site is published with the next release).
//   - driver files: everything else, magefiles/ and tests/e2e/ included (they
//     build the test image). They need a version bump.
var (
	// A pattern ending in "/" matches every file under that folder ("docs/**" in
	// paths-ignore); any other pattern is matched with path.Match, whose "*" does
	// not cross "/", as in GitHub path filters ("*.md" is the root Markdown files).
	neutralPaths = []string{
		"docs/", ".github/", "*.md", "mkdocs.yml", "requirements.txt", "NOTICE",
		".lychee.toml", ".markdownlint.yaml", "CLAUDE.md",
	}
	// Files and folders that no shipped artifact contains, whatever the e2e
	// workflow runs for them (unlike neutralPaths, this list is not tied to the
	// e2e triggers). The driver image copies only the build outputs, LICENSES and
	// NOTICE from its builder stage; the test image build context is the
	// allowlist of tests/e2e/Dockerfile.dockerignore (go.mod, go.sum, magefiles/,
	// charts/, tests/e2e/); the chart is charts/.
	unshippedPaths = []string{
		".golangci.yaml",          // lint configuration
		".pre-commit-config.yaml", // pre-commit hooks
		"codecov.yml",             // coverage service configuration
		".claude/",                // assistant settings and skills
		"LICENSE",                 // the images carry LICENSES and NOTICE, not this file
		"tests/controller/",       // controller tests: run in CI, in no image
		"tests/sanity/",           // CSI sanity tests: run in CI, in no image
		"tests/upgrade/",          // upgrade tests: run in CI, in no image
		"tests/helm/",             // chart tests: run in CI; the chart itself is charts/
	}
)

func isNeutral(f string) bool {
	match := func(p string) bool {
		if strings.HasSuffix(p, "/") {
			return strings.HasPrefix(f, p)
		}
		ok, _ := path.Match(p, f)
		return ok
	}
	return slices.ContainsFunc(neutralPaths, match) || slices.ContainsFunc(unshippedPaths, match)
}

// splitChanges returns the driver files among changed files; neutral files are
// left out.
func splitChanges(files []string) (driver []string) {
	for _, f := range files {
		if !isNeutral(f) {
			driver = append(driver, f)
		}
	}
	return driver
}

// releaseVersions returns the versions of the release tags among tags.
func releaseVersions(tags []string) []semver {
	var out []semver
	for _, t := range tags {
		if releaseTagPattern.MatchString(t) {
			if v, err := parseSemver(t); err == nil {
				out = append(out, v)
			}
		}
	}
	return out
}

// highestVersion returns the highest of versions other than exclude, or nil.
func highestVersion(versions []semver, exclude semver) *semver {
	var best *semver
	for i := range versions {
		if versions[i] != exclude && (best == nil || versions[i].compare(*best) > 0) {
			best = &versions[i]
		}
	}
	return best
}

// releaseArtifacts says which artifacts of V are published.
type releaseArtifacts struct{ driverImage, chart, testImage, githubRelease bool }

// releaseState is everything decideRelease needs, read from git and the registries.
type releaseState struct {
	version          semver // Chart.yaml version V
	head             string // commit of HEAD
	onTag            string // the tag the run is on; empty on a branch
	versionTagCommit string // commit of git tag V; empty when there is none
	// tagHasTestImage: the commit of tag V (or HEAD, without the tag) has the
	// test image Dockerfile, so V has a test image. 2.2.0 and older have none.
	tagHasTestImage     bool
	lastRelease         *semver // highest release tag merged into HEAD, V excluded
	highestRelease      *semver // highest release tag of the repository, V excluded
	highestInMinor      *semver // highest release tag X.Y.* of V's X.Y, V excluded
	published           releaseArtifacts
	changedSinceVersion []string // files changed between tag V and HEAD
}

// releasePlan is what the Release workflow does; a stop publishes nothing.
type releasePlan struct {
	action  string // full, resume or stop
	version string
	gitTag  string // the git tag the run creates; empty for none
	// Publish steps to run.
	driverImage, chart, testImage, docs, githubRelease bool
	docsVersion                                        string // X.Y of V
	// latest: V is the highest release, so the docs move latest and the
	// default to it and its GitHub release is the latest one.
	latest  bool
	summary string // one line in plain words
}

// stopPlan is a plan that publishes nothing, with the reason in plain words.
func stopPlan(version, docsVersion, format string, args ...any) releasePlan {
	return releasePlan{action: "stop", version: version, docsVersion: docsVersion, summary: "Stop: " + fmt.Sprintf(format, args...)}
}

// decideRelease decides what Release does for the Chart.yaml version V.
func decideRelease(s releaseState) releasePlan {
	v := s.version.String()
	p := releasePlan{version: v, docsVersion: s.version.majorMinor()}
	stop := func(format string, args ...any) releasePlan { return stopPlan(v, p.docsVersion, format, args...) }
	if s.onTag != "" && s.onTag != v {
		return stop("the run is on tag %s but its Chart.yaml version is %s", s.onTag, v)
	}

	// In publishing order.
	var published, missing []string
	for _, a := range []struct {
		name                string
		published, required bool
	}{
		{"driver image", s.published.driverImage, true},
		{"test image", s.published.testImage, s.tagHasTestImage},
		{"Helm chart", s.published.chart, true},
		{"GitHub release", s.published.githubRelease, true},
	} {
		switch {
		case a.published:
			published = append(published, a.name)
		case a.required:
			missing = append(missing, a.name)
		}
	}
	latest := s.highestRelease == nil || s.version.compare(*s.highestRelease) >= 0
	// The docs site has one version per X.Y: never deploy an older patch over a newer one.
	docs := s.highestInMinor == nil || s.version.compare(*s.highestInMinor) > 0
	docsNote := "docs " + p.docsVersion
	switch {
	case !docs:
		docsNote = fmt.Sprintf("no docs (%s is newer in %s)", s.highestInMinor, p.docsVersion)
	case latest:
		docsNote += " (latest)"
	}

	switch {
	case s.versionTagCommit == "" && len(published) == 0:
		if s.lastRelease != nil && !isNextVersion(*s.lastRelease, s.version) {
			n := s.lastRelease.nextVersions()
			return stop("%s is not one step after the last release %s on this branch (expected %s, %s or %s): set the version with mage release:bump",
				v, s.lastRelease, n[0], n[1], n[2])
		}
		p.action, p.gitTag, p.latest = "full", v, latest
		p.driverImage, p.testImage, p.chart, p.docs, p.githubRelease = true, s.tagHasTestImage, true, docs, true
		steps := []string{"git tag", "driver image"}
		if p.testImage {
			steps = append(steps, "test image")
		}
		steps = append(steps, "Helm chart", docsNote, "GitHub release")
		p.summary = fmt.Sprintf("Full release %s from %s: %s.", v, shortSHA(s.head), strings.Join(steps, ", "))

	case s.versionTagCommit == "":
		return stop("%s is partly published (%s) but has no git tag %s, so this workflow did not publish it: abandon %s and release the next version (mage release:bump patch)",
			v, strings.Join(published, ", "), v, v)

	case len(missing) > 0:
		if s.head != s.versionTagCommit {
			return stop("%s is partly released (missing: %s): run Release on tag %s to publish the missing parts from the tagged commit",
				v, strings.Join(missing, ", "), v)
		}
		p.action, p.latest, p.docs = "resume", latest, docs
		p.driverImage, p.chart, p.githubRelease = !s.published.driverImage, !s.published.chart, !s.published.githubRelease
		p.testImage = s.tagHasTestImage && !s.published.testImage
		p.summary = fmt.Sprintf("Resume release %s: publish the missing %s from tag %s; %s.",
			v, strings.Join(missing, ", "), v, docsNote)

	default:
		if driver := splitChanges(s.changedSinceVersion); len(driver) > 0 {
			return stop("driver files changed since %s (%s): bump the version first (mage release:bump patch), merge it, then run Release",
				v, fileList(driver))
		}
		return stop("nothing to release: %s is released and no driver file changed since %s", v, v)
	}
	return p
}

// checkBinaryVersion stops a full or resumed release whose driver binary does
// not report V (the 2.2.0 binaries report 2.1.1).
func checkBinaryVersion(p releasePlan, reported string) releasePlan {
	if reported == p.version {
		return p
	}
	return stopPlan(p.version, p.docsVersion, "the driver binary reports %s, not %s: make the build stamp the Chart.yaml version (Makefile VERSION)",
		reported, p.version)
}

const driverBinary = "bin/scality-s3-csi-driver"

var stampedVersionPattern = regexp.MustCompile(`version\.driverVersion=([^\s"']+)`)

// parseVersionOutput reads driverVersion from the JSON that -version prints.
func parseVersionOutput(out string) (string, error) {
	var info struct {
		DriverVersion string `json:"driverVersion"`
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil || info.DriverVersion == "" {
		return "", fmt.Errorf("no driverVersion in the -version output %q", out)
	}
	return info.DriverVersion, nil
}

// parseStampedVersion reads the driverVersion that the build stamped, from
// the output of go version -m.
func parseStampedVersion(out string) (string, error) {
	m := stampedVersionPattern.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("no driverVersion in the build flags of %s", driverBinary)
	}
	return m[1], nil
}

// driverBinaryVersion builds the binaries with make bin, as the driver image
// does, and returns the version the driver binary reports.
func driverBinaryVersion() (string, error) {
	if err := sh.RunV("make", "bin"); err != nil {
		return "", err
	}
	if runtime.GOOS == "linux" {
		out, err := sh.Output("./"+driverBinary, "-version")
		if err != nil {
			return "", err
		}
		return parseVersionOutput(out)
	}
	// make bin builds Linux binaries: elsewhere, read the stamped version.
	out, err := sh.Output("go", "version", "-m", driverBinary)
	if err != nil {
		return "", err
	}
	return parseStampedVersion(out)
}

func shortSHA(sha string) string { return sha[:min(len(sha), 12)] }

// fileList names a few files: "2 files: a, b" or "9 files: a, b, c, d, e, ...".
func fileList(files []string) string {
	noun := "files"
	if len(files) == 1 {
		noun = "file"
	}
	shown := strings.Join(files[:min(len(files), maxListedFiles)], ", ")
	if len(files) > maxListedFiles {
		shown += ", ..."
	}
	return fmt.Sprintf("%d %s: %s", len(files), noun, shown)
}

// outputs returns the plan as GitHub Actions step outputs (key=value).
func (p releasePlan) outputs() []string {
	b := strconv.FormatBool
	return []string{
		"action=" + p.action,
		"version=" + p.version,
		"git_tag=" + p.gitTag,
		"driver_image=" + b(p.driverImage),
		"chart=" + b(p.chart),
		"test_image=" + b(p.testImage),
		"docs=" + b(p.docs),
		"github_release=" + b(p.githubRelease),
		"docs_version=" + p.docsVersion,
		"latest=" + b(p.latest),
	}
}

// writeGitHubPlan appends the plan to the step outputs and the job summary
// when the target runs in GitHub Actions.
func writeGitHubPlan(p releasePlan) error {
	appendTo := func(env, text string) error {
		path := os.Getenv(env)
		if path == "" {
			return nil
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			return err
		}
		if _, err := f.WriteString(text); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	}
	if err := appendTo("GITHUB_OUTPUT", strings.Join(p.outputs(), "\n")+"\n"); err != nil {
		return err
	}
	return appendTo("GITHUB_STEP_SUMMARY", "### Release plan\n\n"+p.summary+"\n")
}

// artifactReader tells whether published artifacts exist.
type artifactReader interface {
	imageExists(repo, tag string) (bool, error) // ghcr.io/<repo>:<tag>
	releaseExists(repo, tag string) (bool, error)
}

// gatherReleaseState reads the Chart.yaml version, the git tags and history,
// and which artifacts of the version exist.
func gatherReleaseState(repo, ref string, r artifactReader) (releaseState, error) {
	var s releaseState
	data, err := os.ReadFile(chartFile)
	if err != nil {
		return s, fmt.Errorf("%w (run mage from the repository root)", err)
	}
	found := versionPlaces[0].find(string(data))
	if len(found) != 1 {
		return s, fmt.Errorf("%s: want one version line, found %d", chartFile, len(found))
	}
	if s.version, err = parseSemver(found[0].value); err != nil {
		return s, fmt.Errorf("%s: %w", chartFile, err)
	}
	v := s.version.String()
	if tag, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
		s.onTag = tag
	}

	if shallow, err := sh.Output("git", "rev-parse", "--is-shallow-repository"); err != nil {
		return s, err
	} else if shallow == "true" {
		return s, errors.New("the clone is shallow: fetch the full history and tags (actions/checkout fetch-depth: 0)")
	}
	if s.head, err = sh.Output("git", "rev-parse", "HEAD"); err != nil {
		return s, err
	}
	allTags, err := gitLines("tag", "--list")
	if err != nil {
		return s, err
	}
	mergedTags, err := gitLines("tag", "--merged", "HEAD")
	if err != nil {
		return s, err
	}
	s.lastRelease = highestVersion(releaseVersions(mergedTags), s.version)
	s.highestRelease = highestVersion(releaseVersions(allTags), s.version)
	var inMinor []semver
	for _, r := range releaseVersions(allTags) {
		if r.major == s.version.major && r.minor == s.version.minor {
			inMinor = append(inMinor, r)
		}
	}
	s.highestInMinor = highestVersion(inMinor, s.version)

	if slices.Contains(allTags, v) {
		if s.versionTagCommit, err = sh.Output("git", "rev-parse", "refs/tags/"+v+"^{commit}"); err != nil {
			return s, err
		}
		inTag, err := sh.Output("git", "ls-tree", "--name-only", "refs/tags/"+v, "--", testImageDockerfile)
		if err != nil {
			return s, err
		}
		s.tagHasTestImage = inTag != ""
	} else {
		_, err = os.Stat(testImageDockerfile)
		s.tagHasTestImage = err == nil
	}

	for _, c := range []struct {
		dst   *bool
		exist func() (bool, error)
	}{
		{&s.published.driverImage, func() (bool, error) { return r.imageExists(repo, v) }},
		{&s.published.chart, func() (bool, error) { return r.imageExists(repo+"/helm-charts/"+chartName, v) }},
		{&s.published.testImage, func() (bool, error) { return r.imageExists(repo+"/e2e-tests", v) }},
		{&s.published.githubRelease, func() (bool, error) { return r.releaseExists(repo, v) }},
	} {
		if *c.dst, err = c.exist(); err != nil {
			return s, err
		}
	}
	if s.versionTagCommit == "" {
		return s, nil
	}

	// --no-renames lists both paths of a rename: moving a driver file into
	// tests/e2e/ is a driver change.
	if s.changedSinceVersion, err = gitLines("diff", "--no-renames", "--name-only", "refs/tags/"+v, "HEAD"); err != nil {
		return s, err
	}
	return s, nil
}

func gitLines(args ...string) ([]string, error) {
	out, err := sh.Output("git", args...)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// githubReader reads ghcr.io manifests and GitHub releases, with GITHUB_TOKEN
// when it is set, anonymously otherwise (enough for public packages).
type githubReader struct {
	client      *http.Client
	user, token string
}

func newGitHubReader() githubReader {
	user := os.Getenv("GITHUB_ACTOR")
	if user == "" {
		user = "token"
	}
	return githubReader{client: &http.Client{Timeout: 30 * time.Second}, user: user, token: os.Getenv("GITHUB_TOKEN")}
}

var manifestMediaTypes = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

func (g githubReader) imageExists(repo, tag string) (bool, error) {
	what := "ghcr.io/" + repo + ":" + tag
	req, err := http.NewRequest(http.MethodGet, "https://ghcr.io/token?scope=repository:"+repo+":pull&service=ghcr.io", nil)
	if err != nil {
		return false, err
	}
	if g.token != "" {
		req.SetBasicAuth(g.user, g.token)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("cannot tell whether %s exists: %w", what, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var token struct {
		Token string `json:"token"`
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("cannot tell whether %s exists: registry token: HTTP %s", what, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return false, fmt.Errorf("cannot tell whether %s exists: registry token: %w", what, err)
	}
	if token.Token == "" {
		return false, fmt.Errorf("cannot tell whether %s exists: registry token: empty token", what)
	}

	req, err = http.NewRequest(http.MethodHead, "https://ghcr.io/v2/"+repo+"/manifests/"+tag, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Accept", manifestMediaTypes)
	return g.exists(req, what)
}

func (g githubReader) releaseExists(repo, tag string) (bool, error) {
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/tags/"+tag, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	return g.exists(req, "GitHub release "+tag)
}

// exists maps 200 to true and 404 to false; anything else is an error, never a guess.
func (g githubReader) exists(req *http.Request, what string) (bool, error) {
	resp, err := g.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("cannot tell whether %s exists: %w", what, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("cannot tell whether %s exists: HTTP %s", what, resp.Status)
}
