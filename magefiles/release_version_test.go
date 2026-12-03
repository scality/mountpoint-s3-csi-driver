//go:build mage

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releaseFixture returns the version places and release notes of a tree at
// version 2.2.0, in the same shapes as the real files.
func releaseFixture() map[string]string {
	return map[string]string{
		chartFile: "apiVersion: v2\nname: scality-mountpoint-s3-csi-driver\nversion: 2.2.0\nkubeVersion: \">=1.30.0-0\"\n",
		"charts/scality-mountpoint-s3-csi-driver/values.yaml": "image:\n" +
			"  repository: ghcr.io/scality/mountpoint-s3-csi-driver\n" +
			"  pullPolicy: IfNotPresent\n" +
			"  # Overrides the image tag whose default is the chart appVersion.\n" +
			"  tag: \"2.2.0\"\n\n" +
			"sidecars:\n  nodeDriverRegistrar:\n    image:\n      tag: v2.14.0\n",
		versionTableFile: "## Container Images\n\n" +
			"| Driver Version | Image URL                                                                 |\n" +
			"|---------------|----------------------------------------------------------------------------|\n" +
			"| 2.2.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.0`                           |\n\n" +
			"Review [release notes](release-notes.md).\n\n" +
			"??? note \"Previous Images\"\n" +
			"    | Driver Version | Image URL                                                                 |\n" +
			"    |---------------|----------------------------------------------------------------------------|\n" +
			"    | 2.1.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.1.1`                           |\n" +
			"    | 2.1.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.1.0`                           |\n",
		"docs/concepts-and-reference/helm-chart-configuration-reference.md": "| Parameter | Description | Default | Required |\n" +
			"|---|---|---|---|\n" +
			"| `image.repository`   | The container image repository. | `ghcr.io/scality/mountpoint-s3-csi-driver` | No |\n" +
			"| `image.tag`          | The image tag for the CSI driver. | `2.2.0`                                    | No |\n",
		"docs/driver-deployment/prerequisites.md": "| **Scality CSI Driver for S3** | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.0` | GitHub Container Registry (GHCR) | Main |\n",
		"docs/driver-deployment/quick-start.md":   "helm install scality-mountpoint-s3-csi-driver \\\n  --version 2.2.0 \\\n  --namespace kube-system\n",
		"docs/driver-deployment/installation-guide.md": "helm install a \\\n  --version 2.2.0 \\\n  --values values.yaml\n\n" +
			"helm upgrade a \\\n  --version 2.2.0 \\\n  --values values.yaml\n",
		"docs/driver-deployment/upgrade-guide.md": "If running a version earlier than v1.2.0, upgrade to v1.2.0 first:\n\n" +
			"helm upgrade a \\\n  --version 1.2.0 \\\n  --reuse-values\n\n" +
			"helm upgrade a \\\n  --version 2.2.0 \\\n  --dry-run\n",
		"tests/e2e/README.md": "```bash\ndocker run --rm \\\n  ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:2.2.0\n```\n\n" +
			"- Image: `ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:<tag>`\n",
		releaseNotesFile: "# Release Notes\n\n" +
			"## [2.2.0](https://github.com/scality/mountpoint-s3-csi-driver/releases/tag/2.2.0)\n\n" +
			"April 1, 2026\n\n### What's New\n\n- **TLS**: custom CA certificates.\n\n" +
			"## [2.1.1](https://github.com/scality/mountpoint-s3-csi-driver/releases/tag/2.1.1)\n\n" +
			"- TODO left in an old section is history.\n",
	}
}

func withFile(files map[string]string, name, old, new string) map[string]string {
	out := make(map[string]string, len(files))
	for k, v := range files {
		out[k] = v
	}
	out[name] = strings.Replace(out[name], old, new, 1)
	return out
}

func TestParseSemver(t *testing.T) {
	tests := []struct {
		in      string
		want    semver
		wantErr bool
	}{
		{in: "2.2.0", want: semver{2, 2, 0}},
		{in: "10.20.30", want: semver{10, 20, 30}},
		{in: "v2.2.0", wantErr: true},
		{in: "2.2", wantErr: true},
		{in: "2.2.0-e2e.1", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseSemver(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseSemver(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseSemver(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSemverNext(t *testing.T) {
	tests := []struct {
		level   string
		want    string
		wantErr bool
	}{
		{level: "patch", want: "2.2.1"},
		{level: "minor", want: "2.3.0"},
		{level: "major", want: "3.0.0"},
		{level: "Patch", wantErr: true},
		{level: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			got, err := semver{2, 2, 0}.next(tt.level)
			if (err != nil) != tt.wantErr {
				t.Fatalf("next(%q) error = %v, wantErr %v", tt.level, err, tt.wantErr)
			}
			if !tt.wantErr && got.String() != tt.want {
				t.Errorf("next(%q) = %s, want %s", tt.level, got, tt.want)
			}
		})
	}
}

func TestIsNextVersion(t *testing.T) {
	tests := []struct {
		prev, v string
		want    bool
	}{
		{"2.2.0", "2.2.1", true},
		{"2.2.0", "2.3.0", true},
		{"2.2.0", "3.0.0", true},
		{"2.2.0", "2.2.0", false},
		{"2.2.0", "2.2.2", false},
		{"2.2.0", "2.3.1", false},
		{"2.2.0", "2.1.9", false},
		{"2.2.3", "2.3.0", true},
	}
	for _, tt := range tests {
		t.Run(tt.prev+"->"+tt.v, func(t *testing.T) {
			prev, _ := parseSemver(tt.prev)
			v, _ := parseSemver(tt.v)
			if got := isNextVersion(prev, v); got != tt.want {
				t.Errorf("isNextVersion(%s, %s) = %v, want %v", tt.prev, tt.v, got, tt.want)
			}
		})
	}
}

func TestCheckRelease(t *testing.T) {
	base := releaseFixture()
	tests := []struct {
		name  string
		files map[string]string
		want  []string // substrings, one per expected problem
	}{
		{name: "consistent", files: base},
		{
			name:  "values tag differs",
			files: withFile(base, "charts/scality-mountpoint-s3-csi-driver/values.yaml", `tag: "2.2.0"`, `tag: "2.1.1"`),
			want:  []string{"values.yaml:5: version 2.1.1, want 2.2.0"},
		},
		{
			name:  "one docs command left behind",
			files: withFile(base, "docs/driver-deployment/installation-guide.md", "--version 2.2.0", "--version 2.1.1"),
			want:  []string{"installation-guide.md:2: version 2.1.1, want 2.2.0"},
		},
		{
			name:  "version table row left behind",
			files: withFile(base, versionTableFile, "| 2.2.0         |", "| 2.1.1         |"),
			want:  []string{"docs/README.md:5: version 2.1.1, want 2.2.0"},
		},
		{
			name:  "place no longer matches",
			files: withFile(base, "docs/driver-deployment/prerequisites.md", "mountpoint-s3-csi-driver:2.2.0", "mountpoint-s3-csi-driver:latest"),
			want:  []string{"prerequisites.md: no version found"},
		},
		{
			name: "missing file",
			files: func() map[string]string {
				f := withFile(base, chartFile, "", "")
				delete(f, "docs/driver-deployment/quick-start.md")
				return f
			}(),
			want: []string{"quick-start.md: file not read"},
		},
		{
			name:  "no release notes section",
			files: withFile(base, releaseNotesFile, "## [2.2.0]", "## [2.1.2]"),
			want:  []string{`no section "## [2.2.0]"`},
		},
		{
			name:  "release notes not written",
			files: withFile(base, releaseNotesFile, "April 1, 2026", "TODO: release date"),
			want:  []string{"release-notes.md:5: the 2.2.0 release notes still have a TODO marker"},
		},
		{
			name:  "invalid chart version",
			files: withFile(base, chartFile, "version: 2.2.0", "version: 2.2"),
			want:  []string{`Chart.yaml: "2.2" is not a release version`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, problems := checkRelease(tt.files)
			if len(problems) != len(tt.want) {
				t.Fatalf("checkRelease() problems = %q, want %d matching %q", problems, len(tt.want), tt.want)
			}
			for i, want := range tt.want {
				if !strings.Contains(problems[i], want) {
					t.Errorf("problem %d = %q, want it to contain %q", i, problems[i], want)
				}
			}
		})
	}
}

func TestBumpRelease(t *testing.T) {
	from, to, changed, err := bumpRelease(releaseFixture(), "patch")
	if err != nil {
		t.Fatalf("bumpRelease() error = %v", err)
	}
	if from.String() != "2.2.0" || to.String() != "2.2.1" {
		t.Fatalf("bumpRelease() = %s -> %s, want 2.2.0 -> 2.2.1", from, to)
	}

	files := releaseFixture()
	for name, content := range changed {
		files[name] = content
	}
	// Every place now holds 2.2.1; the only problem left is the stub's TODO.
	v, problems := checkRelease(files)
	if v.String() != "2.2.1" {
		t.Errorf("version after bump = %s, want 2.2.1", v)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "TODO marker") {
		t.Errorf("checkRelease() after bump = %q, want only the TODO marker problem", problems)
	}

	for _, want := range []struct{ file, text string }{
		// The previous current row becomes the first previous row; history stays.
		{versionTableFile, "| 2.2.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.1`                           |\n\n"},
		{versionTableFile, "----|\n    | 2.2.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.0`                           |\n    | 2.1.1 "},
		{"docs/driver-deployment/upgrade-guide.md", "--version 1.2.0"},
		{"docs/driver-deployment/upgrade-guide.md", "--version 2.2.1"},
		{"charts/scality-mountpoint-s3-csi-driver/values.yaml", "tag: v2.14.0"},
		{"tests/e2e/README.md", "e2e-tests:2.2.1\n"},
		{"tests/e2e/README.md", "e2e-tests:<tag>"},
		{releaseNotesFile, "# Release Notes\n\n## [2.2.1](https://github.com/scality/mountpoint-s3-csi-driver/releases/tag/2.2.1)\n\nTODO"},
		{releaseNotesFile, "## [2.2.0](https://github.com/scality/mountpoint-s3-csi-driver/releases/tag/2.2.0)\n\nApril 1, 2026"},
	} {
		if !strings.Contains(files[want.file], want.text) {
			t.Errorf("%s after bump does not contain %q:\n%s", want.file, want.text, files[want.file])
		}
	}
	if n := strings.Count(files[versionTableFile], "2.2.0"); n != 2 {
		t.Errorf("docs/README.md holds 2.2.0 %d times after bump, want 2 (one previous row)", n)
	}

	// Writing the notes (no TODO left) makes the check pass.
	notes := files[releaseNotesFile]
	start, end, _ := releaseNotesSection(notes, to)
	files[releaseNotesFile] = notes[:start] + "## [2.2.1](x)\n\nDecember 3, 2026\n\n### Bug Fixes\n\n- Fixed.\n\n" + notes[end:]
	if _, problems := checkRelease(files); len(problems) != 0 {
		t.Errorf("checkRelease() after writing the notes = %q, want none", problems)
	}
}

func TestBumpReleaseErrors(t *testing.T) {
	base := releaseFixture()
	tests := []struct {
		name  string
		files map[string]string
		level string
		want  string
	}{
		{name: "bad level", files: base, level: "hotfix", want: "want patch, minor or major"},
		{
			name:  "places disagree",
			files: withFile(base, "docs/driver-deployment/quick-start.md", "--version 2.2.0", "--version 2.1.0"),
			level: "patch",
			want:  "the version places disagree",
		},
		{
			name:  "notes section exists",
			files: withFile(base, releaseNotesFile, "# Release Notes\n\n", "# Release Notes\n\n## [2.3.0](x)\n\n"),
			level: "minor",
			want:  `already has a section "## [2.3.0]"`,
		},
		{
			name:  "no previous images table",
			files: withFile(base, versionTableFile, `"Previous Images"`, `"Older"`),
			level: "patch",
			want:  "Previous Images",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := bumpRelease(tt.files, tt.level)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("bumpRelease() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// TestBumpRealFiles bumps the repository's own files in memory: the patterns
// must match the real shapes, and a bump must leave every place consistent.
func TestBumpRealFiles(t *testing.T) {
	files := map[string]string{}
	for _, name := range releaseFileNames() {
		data, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		files[name] = string(data)
	}
	from, problems := checkVersionPlaces(files)
	if len(problems) != 0 {
		t.Fatalf("version places of the repository disagree: %q", problems)
	}
	_, to, changed, err := bumpRelease(files, "patch")
	if err != nil {
		t.Fatalf("bumpRelease() error = %v", err)
	}
	for name, content := range changed {
		files[name] = content
	}
	got, problems := checkVersionPlaces(files)
	if len(problems) != 0 || got != to {
		t.Errorf("after bumping %s: version %s, problems %q; want %s and none", from, got, problems, to)
	}
}
