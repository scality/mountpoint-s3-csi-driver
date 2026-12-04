//go:build mage

package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func mustSemver(t *testing.T, s string) *semver {
	t.Helper()
	v, err := parseSemver(s)
	if err != nil {
		t.Fatal(err)
	}
	return &v
}

func TestDecideRelease(t *testing.T) {
	const head, tagCommit = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	all := releaseArtifacts{driverImage: true, chart: true, testImage: true, githubRelease: true}
	// 2.2.0 was released before the test image existed: its tagged commit has
	// no tests/e2e/Dockerfile, so it is complete without a test image; HEAD has one.
	released220 := func() releaseState {
		return releaseState{
			version: *mustSemver(t, "2.2.0"), head: head, versionTagCommit: tagCommit,
			lastRelease: mustSemver(t, "2.1.1"), highestRelease: mustSemver(t, "2.1.1"),
			published: releaseArtifacts{driverImage: true, chart: true, githubRelease: true},
		}
	}
	notReleased := func(v, last, highest string) releaseState {
		s := releaseState{version: *mustSemver(t, v), head: head, tagHasTestImage: true}
		if last != "" {
			s.lastRelease = mustSemver(t, last)
		}
		if highest != "" {
			s.highestRelease = mustSemver(t, highest)
		}
		return s
	}

	tests := []struct {
		name        string
		state       releaseState
		wantAction  string
		wantSummary string
		want        releasePlan // checked when wantAction is not stop
	}{
		{
			name:  "full patch release",
			state: notReleased("2.2.1", "2.2.0", "2.2.0"), wantAction: "full", wantSummary: "Full release 2.2.1",
			want: releasePlan{
				gitTag: "2.2.1", docsVersion: "2.2", latest: true,
				driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name:  "full minor release",
			state: notReleased("2.3.0", "2.2.0", "2.2.0"), wantAction: "full", wantSummary: "Full release 2.3.0",
			want: releasePlan{
				gitTag: "2.3.0", docsVersion: "2.3", latest: true,
				driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name:  "full major release",
			state: notReleased("3.0.0", "2.2.0", "2.2.0"), wantAction: "full", wantSummary: "Full release 3.0.0",
			want: releasePlan{
				gitTag: "3.0.0", docsVersion: "3.0", latest: true,
				driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name:  "hotfix on an older line keeps latest",
			state: notReleased("2.1.2", "2.1.1", "2.2.0"), wantAction: "full", wantSummary: "Full release 2.1.2",
			want: releasePlan{
				gitTag: "2.1.2", docsVersion: "2.1", latest: false,
				driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name:  "first release",
			state: notReleased("1.0.0", "", ""), wantAction: "full", wantSummary: "Full release 1.0.0",
			want: releasePlan{
				gitTag: "1.0.0", docsVersion: "1.0", latest: true,
				driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name: "full release of a commit without the test image",
			state: func() releaseState {
				s := notReleased("2.2.1", "2.2.0", "2.2.0")
				s.tagHasTestImage = false
				return s
			}(),
			wantAction: "full", wantSummary: "Full release 2.2.1 from 111111111111: git tag, driver image, Helm chart, docs 2.2 (latest), GitHub release.",
			want: releasePlan{
				gitTag: "2.2.1", docsVersion: "2.2", latest: true,
				driverImage: true, chart: true, docs: true, githubRelease: true,
			},
		},
		{
			name:  "skipped version",
			state: notReleased("2.2.2", "2.2.0", "2.2.0"), wantAction: "stop",
			wantSummary: "2.2.2 is not one step after the last release 2.2.0 on this branch (expected 2.2.1, 2.3.0 or 3.0.0)",
		},
		{
			name:  "version lower than the last release",
			state: notReleased("2.1.2", "2.2.0", "2.2.0"), wantAction: "stop",
			wantSummary: "2.1.2 is not one step after the last release 2.2.0",
		},
		{
			name: "published without a git tag",
			state: func() releaseState {
				s := notReleased("2.2.1", "2.2.0", "2.2.0")
				s.published.driverImage = true
				return s
			}(),
			wantAction: "stop", wantSummary: "2.2.1 is partly published (driver image) but has no git tag 2.2.1",
		},
		{
			name: "resume on the tagged commit",
			state: releaseState{
				version: *mustSemver(t, "2.2.1"), head: tagCommit, versionTagCommit: tagCommit, tagHasTestImage: true,
				lastRelease: mustSemver(t, "2.2.0"), highestRelease: mustSemver(t, "2.2.0"),
				published: releaseArtifacts{driverImage: true},
			},
			wantAction: "resume", wantSummary: "Resume release 2.2.1: publish the missing test image, Helm chart, GitHub release from tag 2.2.1; docs 2.2 (latest).",
			want: releasePlan{
				docsVersion: "2.2", latest: true,
				chart: true, testImage: true, docs: true, githubRelease: true,
			},
		},
		{
			name: "resume on tag 2.2.1",
			state: releaseState{
				version: *mustSemver(t, "2.2.1"), head: tagCommit, onTag: "2.2.1", versionTagCommit: tagCommit, tagHasTestImage: true,
				lastRelease: mustSemver(t, "2.2.0"), highestRelease: mustSemver(t, "2.2.0"),
				published: releaseArtifacts{driverImage: true, chart: true, testImage: true},
			},
			wantAction: "resume", wantSummary: "publish the missing GitHub release",
			want: releasePlan{docsVersion: "2.2", latest: true, docs: true, githubRelease: true},
		},
		{
			name: "resume an older patch leaves its docs to the newer one",
			state: releaseState{
				version: *mustSemver(t, "2.2.1"), head: tagCommit, versionTagCommit: tagCommit, tagHasTestImage: true,
				lastRelease: mustSemver(t, "2.2.0"), highestRelease: mustSemver(t, "2.3.0"), highestInMinor: mustSemver(t, "2.2.2"),
				published: releaseArtifacts{driverImage: true, chart: true, testImage: true},
			},
			wantAction: "resume", wantSummary: "publish the missing GitHub release from tag 2.2.1; no docs (2.2.2 is newer in 2.2).",
			want: releasePlan{docsVersion: "2.2", githubRelease: true},
		},
		{
			name: "partly released, run from another commit",
			state: releaseState{
				version: *mustSemver(t, "2.2.1"), head: head, versionTagCommit: tagCommit, tagHasTestImage: true,
				published: releaseArtifacts{driverImage: true, chart: true, githubRelease: true},
			},
			wantAction: "stop", wantSummary: "2.2.1 is partly released (missing: test image): run Release on tag 2.2.1",
		},
		{
			name: "driver files changed since the release",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{".github/workflows/release.yaml", ".lychee.toml", "Makefile", "magefiles/release.go", "tests/e2e/README.md"}
				return s
			}(),
			wantAction: "stop", wantSummary: "driver files changed since 2.2.0 (3 files: Makefile, magefiles/release.go, tests/e2e/README.md): bump the version first",
		},
		{
			name: "docs and CI changes need no release",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{"docs/README.md", ".github/workflows/e2e-tests.yaml", "mkdocs.yml", "RELEASING.md"}
				return s
			}(),
			wantAction: "stop", wantSummary: "nothing to release: 2.2.0 is released and no driver file changed since 2.2.0",
		},
		{
			name: "files no artifact contains give nothing to release",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{".golangci.yaml", "tests/sanity/x_test.go", "tests/controller/y_test.go", "LICENSE", "codecov.yml"}
				return s
			}(),
			wantAction: "stop", wantSummary: "nothing to release: 2.2.0 is released and no driver file changed since 2.2.0",
		},
		{
			name: "test files next to files no artifact contains",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{".golangci.yaml", "tests/sanity/x_test.go", "tests/e2e/e2e_test.go"}
				return s
			}(),
			wantAction: "stop", wantSummary: "driver files changed since 2.2.0 (1 file: tests/e2e/e2e_test.go)",
		},
		{
			name: "tooling config alone gives nothing to release",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{".lychee.toml"}
				return s
			}(),
			wantAction: "stop", wantSummary: "nothing to release: 2.2.0 is released and no driver file changed since 2.2.0",
		},
		{
			name: "chart change is a driver change",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{"charts/scality-mountpoint-s3-csi-driver/values.yaml", "tests/e2e/go.mod"}
				return s
			}(),
			wantAction: "stop", wantSummary: "driver files changed since 2.2.0",
		},
		{
			name: "only test image inputs changed",
			state: func() releaseState {
				s := released220()
				s.changedSinceVersion = []string{"tests/e2e/customsuites/cache.go", "magefiles/e2e.go"}
				return s
			}(),
			wantAction: "stop", wantSummary: "driver files changed since 2.2.0 (2 files: tests/e2e/customsuites/cache.go, magefiles/e2e.go)",
		},
		{
			name:       "nothing changed",
			state:      released220(),
			wantAction: "stop", wantSummary: "nothing to release: 2.2.0 is released and no driver file changed since 2.2.0",
		},
		{
			name: "complete release with a test image",
			state: func() releaseState {
				s := released220()
				s.tagHasTestImage, s.published = true, all
				return s
			}(),
			wantAction: "stop", wantSummary: "nothing to release",
		},
		{
			name: "tag and Chart.yaml disagree",
			state: func() releaseState {
				s := notReleased("2.2.1", "2.2.0", "2.2.0")
				s.onTag = "2.2.0"
				return s
			}(),
			wantAction: "stop", wantSummary: "the run is on tag 2.2.0 but its Chart.yaml version is 2.2.1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decideRelease(tt.state)
			if got.action != tt.wantAction {
				t.Fatalf("action = %q, want %q (summary %q)", got.action, tt.wantAction, got.summary)
			}
			if !strings.Contains(got.summary, tt.wantSummary) {
				t.Errorf("summary = %q, want it to contain %q", got.summary, tt.wantSummary)
			}
			if got.version != tt.state.version.String() {
				t.Errorf("version = %q, want %q", got.version, tt.state.version)
			}
			if tt.wantAction == "stop" {
				want := releasePlan{action: "stop", version: got.version, docsVersion: got.docsVersion, latest: got.latest, summary: got.summary}
				if got != want {
					t.Errorf("a stop publishes nothing: got %+v", got)
				}
				return
			}
			tt.want.action, tt.want.version, tt.want.summary = tt.wantAction, tt.state.version.String(), got.summary
			if got != tt.want {
				t.Errorf("plan = %+v\nwant   %+v", got, tt.want)
			}
		})
	}
}

func TestSplitChanges(t *testing.T) {
	driver := splitChanges([]string{
		"tests/e2e/Dockerfile", "tests/e2e/Dockerfile.dockerignore", "magefiles/e2e.go", "tests/e2e/customsuites/cache.go",
		"tests/e2e/README.md", "magefiles/README.md",
		"charts/scality-mountpoint-s3-csi-driver/Chart.yaml", "go.mod", "go.sum", "pkg/driver/driver.go",
		"tests/e2e-old/x", "Makefile", "Dockerfile", "kustomization.yaml", "cmd/scality-csi-driver/main.go",
		"charts/scality-mountpoint-s3-csi-driver/README.md", "pkg/driver/NOTICE",
		// Neutral: the e2e paths-ignore, .github/ and the files no artifact contains.
		"docs/README.md", ".github/workflows/release.yaml", "mkdocs.yml", "README.md", "RELEASING.md", "CLAUDE.md",
		"requirements.txt", "NOTICE", ".lychee.toml", ".markdownlint.yaml",
		".golangci.yaml", ".pre-commit-config.yaml", "codecov.yml", ".claude/settings.json", "LICENSE",
		"tests/controller/x_test.go", "tests/sanity/x_test.go", "tests/upgrade/x.go", "tests/helm/x.go",
	})
	wantDriver := []string{
		"tests/e2e/Dockerfile", "tests/e2e/Dockerfile.dockerignore", "magefiles/e2e.go", "tests/e2e/customsuites/cache.go",
		"tests/e2e/README.md", "magefiles/README.md",
		"charts/scality-mountpoint-s3-csi-driver/Chart.yaml", "go.mod", "go.sum", "pkg/driver/driver.go",
		"tests/e2e-old/x", "Makefile", "Dockerfile", "kustomization.yaml", "cmd/scality-csi-driver/main.go",
		"charts/scality-mountpoint-s3-csi-driver/README.md", "pkg/driver/NOTICE",
	}
	if !slices.Equal(driver, wantDriver) {
		t.Errorf("splitChanges() = %q\nwant %q", driver, wantDriver)
	}
}

// TestNeutralPathsMatchE2EPathsIgnore keeps the neutral files in step with the
// files the repository already runs no e2e test for.
func TestNeutralPathsMatchE2EPathsIgnore(t *testing.T) {
	data, err := os.ReadFile("../.github/workflows/e2e-tests.yaml")
	if err != nil {
		t.Fatal(err)
	}
	item := regexp.MustCompile(`^\s+- *['"]?([^'"\s#]+)['"]?`)
	var ignored []string
	inList := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "paths-ignore:" {
			inList = true
			continue
		}
		m := item.FindStringSubmatch(line)
		if !inList || m == nil {
			inList = false
			continue
		}
		ignored = append(ignored, strings.TrimSuffix(m[1], "**"))
	}
	if len(ignored) == 0 {
		t.Fatal("no paths-ignore entry found in e2e-tests.yaml")
	}
	want := append(ignored, ".github/")
	got := slices.Clone(neutralPaths)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("neutralPaths = %q; the e2e-tests.yaml paths-ignore plus .github/ give %q: update neutralPaths", got, want)
	}
}

// TestUnshippedPathsExist keeps unshippedPaths free of stale entries: each one
// is a file or folder of the repository.
func TestUnshippedPathsExist(t *testing.T) {
	for _, p := range unshippedPaths {
		if _, err := os.Stat("../" + strings.TrimSuffix(p, "/")); err != nil {
			t.Errorf("unshippedPaths has %q: %v", p, err)
		}
	}
}

func TestReleaseVersions(t *testing.T) {
	tags := []string{"2.2.0", "v2.10.0", "helm-chart-aws-mountpoint-s3-csi-driver-2.9.2", "0.3.0-dev", "2.2.0-e2e.1", "2.1.1", "10.0.0"}
	var got []string
	for _, v := range releaseVersions(tags) {
		got = append(got, v.String())
	}
	if want := []string{"2.2.0", "2.1.1", "10.0.0"}; !slices.Equal(got, want) {
		t.Errorf("releaseVersions() = %q, want %q", got, want)
	}

	versions := releaseVersions(tags)
	tests := []struct {
		exclude string
		want    string
	}{
		{exclude: "2.2.1", want: "10.0.0"},
		{exclude: "10.0.0", want: "2.2.0"},
	}
	for _, tt := range tests {
		if got := highestVersion(versions, *mustSemver(t, tt.exclude)); got == nil || got.String() != tt.want {
			t.Errorf("highestVersion(exclude %s) = %v, want %s", tt.exclude, got, tt.want)
		}
	}
	if got := highestVersion(nil, semver{}); got != nil {
		t.Errorf("highestVersion(nil) = %v, want nil", got)
	}
}

func TestReleasePlanOutputs(t *testing.T) {
	p := releasePlan{
		action: "full", version: "2.2.1", gitTag: "2.2.1",
		driverImage: true, chart: true, testImage: true, docs: true, githubRelease: true,
		docsVersion: "2.2", latest: true, summary: "Full release 2.2.1.",
	}
	want := []string{
		"action=full", "version=2.2.1", "git_tag=2.2.1",
		"driver_image=true", "chart=true", "test_image=true", "docs=true", "github_release=true",
		"docs_version=2.2", "latest=true",
	}
	if got := p.outputs(); !slices.Equal(got, want) {
		t.Errorf("outputs() = %q\nwant %q", got, want)
	}
}

func TestCheckBinaryVersion(t *testing.T) {
	full := releasePlan{action: "full", version: "2.2.1", gitTag: "2.2.1", driverImage: true, docsVersion: "2.2", summary: "Full release 2.2.1."}
	if got := checkBinaryVersion(full, "2.2.1"); got != full {
		t.Errorf("checkBinaryVersion(2.2.1) = %+v, want the plan unchanged", got)
	}
	got := checkBinaryVersion(full, "2.1.1")
	want := releasePlan{
		action: "stop", version: "2.2.1", docsVersion: "2.2",
		summary: "Stop: the driver binary reports 2.1.1, not 2.2.1: make the build stamp the Chart.yaml version (Makefile VERSION)",
	}
	if got != want {
		t.Errorf("checkBinaryVersion(2.1.1) = %+v\nwant %+v", got, want)
	}
}

func TestParseVersionOutput(t *testing.T) {
	tests := []struct {
		name, out, want string
		wantErr         bool
	}{
		{name: "driver -version", out: "{\n  \"driverVersion\": \"2.1.1\",\n  \"gitCommit\": \"612c16d\"\n}", want: "2.1.1"},
		{name: "empty version", out: `{"driverVersion": ""}`, wantErr: true},
		{name: "not JSON", out: "flag provided but not defined: -version", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVersionOutput(tt.out)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("parseVersionOutput() = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestParseStampedVersion(t *testing.T) {
	out := "bin/scality-s3-csi-driver: go1.25.14\n" +
		"\tbuild\t-ldflags=\"-X github.com/scality/mountpoint-s3-csi-driver/pkg/driver/version.driverVersion=2.1.1 -X github.com/scality/mountpoint-s3-csi-driver/pkg/driver/version.gitCommit=abc\"\n"
	if got, err := parseStampedVersion(out); err != nil || got != "2.1.1" {
		t.Errorf("parseStampedVersion() = %q, %v; want 2.1.1", got, err)
	}
	if _, err := parseStampedVersion("bin/scality-s3-csi-driver: go1.25.14\n"); err == nil {
		t.Error("parseStampedVersion() without the flag: want an error")
	}
}
