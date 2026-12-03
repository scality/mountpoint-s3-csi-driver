//go:build mage

package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Release versions: the places in the repository that hold the current driver
// version, rewritten by release:bump and verified by release:check
// (see RELEASING.md). Chart.yaml is the source of truth.

const (
	chartFile        = "charts/scality-mountpoint-s3-csi-driver/Chart.yaml"
	versionTableFile = "docs/README.md"
	releaseNotesFile = "docs/release-notes.md"
	releaseTagURL    = "https://github.com/scality/mountpoint-s3-csi-driver/releases/tag/"
	// todoMarker marks release notes that are not written yet; release:check
	// refuses it in the section of the current version.
	todoMarker = "TODO"
)

// semver is a release version X.Y.Z.
type semver struct{ major, minor, patch int }

var semverPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

func parseSemver(s string) (semver, error) {
	m := semverPattern.FindStringSubmatch(s)
	if m == nil {
		return semver{}, fmt.Errorf("%q is not a release version (X.Y.Z)", s)
	}
	var n [3]int
	for i := range n {
		v, err := strconv.Atoi(m[i+1])
		if err != nil {
			return semver{}, fmt.Errorf("%q is not a release version: %w", s, err)
		}
		n[i] = v
	}
	return semver{n[0], n[1], n[2]}, nil
}

func (v semver) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

// majorMinor is the docs version of v (the docs site has one version per X.Y).
func (v semver) majorMinor() string { return fmt.Sprintf("%d.%d", v.major, v.minor) }

func (v semver) compare(o semver) int {
	switch {
	case v.major != o.major:
		return v.major - o.major
	case v.minor != o.minor:
		return v.minor - o.minor
	default:
		return v.patch - o.patch
	}
}

// next returns the version one patch, minor or major step after v.
func (v semver) next(level string) (semver, error) {
	switch level {
	case "patch":
		return semver{v.major, v.minor, v.patch + 1}, nil
	case "minor":
		return semver{v.major, v.minor + 1, 0}, nil
	case "major":
		return semver{v.major + 1, 0, 0}, nil
	}
	return semver{}, fmt.Errorf("bump level %q: want patch, minor or major", level)
}

// nextVersions lists the versions one patch, minor or major step after v.
func (v semver) nextVersions() []semver {
	var out []semver
	for _, level := range []string{"patch", "minor", "major"} {
		n, _ := v.next(level)
		out = append(out, n)
	}
	return out
}

// isNextVersion reports whether v is exactly one patch, minor or major step after prev.
func isNextVersion(prev, v semver) bool {
	return slices.Contains(prev.nextVersions(), v)
}

// versionPlace is a place in the repository that holds the current version.
type versionPlace struct {
	file string
	// pattern matches the place; every capture group holds a version.
	pattern *regexp.Regexp
	// history lists versions that pattern also matches in file but that are
	// history (an older upgrade path): never bumped, never checked.
	history []string
}

const versionGroup = `(\d+\.\d+\.\d+)`

var helmVersionFlag = regexp.MustCompile(`--version ` + versionGroup)

// versionPlaces is the one list of version places, shared by release:bump and
// release:check. History is left alone: older rows of the docs/README.md
// "Previous Images" table, older release notes, older upgrade paths.
var versionPlaces = []versionPlace{
	{file: chartFile, pattern: regexp.MustCompile(`(?m)^version: *(\S+) *$`)},
	{
		file:    "charts/scality-mountpoint-s3-csi-driver/values.yaml",
		pattern: regexp.MustCompile(`(?m)^image:\n(?:  .*\n)*?  tag: "([^"]*)"`),
	},
	{
		// The current row; previous rows are indented under "Previous Images".
		file:    versionTableFile,
		pattern: regexp.MustCompile("(?m)^\\| " + versionGroup + " +\\| `ghcr\\.io/scality/mountpoint-s3-csi-driver:" + versionGroup + "`"),
	},
	{
		file:    "docs/concepts-and-reference/helm-chart-configuration-reference.md",
		pattern: regexp.MustCompile("(?m)^\\| `image\\.tag` +\\|[^|\\n]*\\| `" + versionGroup + "`"),
	},
	{
		file:    "docs/driver-deployment/prerequisites.md",
		pattern: regexp.MustCompile(`ghcr\.io/scality/mountpoint-s3-csi-driver:` + versionGroup),
	},
	{file: "docs/driver-deployment/quick-start.md", pattern: helmVersionFlag},
	{file: "docs/driver-deployment/installation-guide.md", pattern: helmVersionFlag},
	{
		// Upgrades from before 1.2.0 go through 1.2.0 first.
		file:    "docs/driver-deployment/upgrade-guide.md",
		pattern: helmVersionFlag,
		history: []string{"1.2.0"},
	},
	{
		file:    "tests/e2e/README.md",
		pattern: regexp.MustCompile("ghcr\\.io/scality/mountpoint-s3-csi-driver/e2e-tests:" + versionGroup + "(?:[\\s`]|$)"),
	},
}

// releaseFileNames lists the files release:bump and release:check read.
func releaseFileNames() []string {
	var names []string
	for _, p := range versionPlaces {
		if !slices.Contains(names, p.file) {
			names = append(names, p.file)
		}
	}
	return append(names, releaseNotesFile)
}

// versionMatch is one version found in a place.
type versionMatch struct {
	line       int // 1-based
	start, end int // byte offsets of the version
	value      string
}

// find returns the versions place p holds in content, history excluded.
func (p versionPlace) find(content string) []versionMatch {
	var out []versionMatch
	for _, m := range p.pattern.FindAllStringSubmatchIndex(content, -1) {
		for g := 1; 2*g+1 < len(m); g++ {
			start, end := m[2*g], m[2*g+1]
			if start < 0 || slices.Contains(p.history, content[start:end]) {
				continue
			}
			out = append(out, versionMatch{
				line:  1 + strings.Count(content[:start], "\n"),
				start: start,
				end:   end,
				value: content[start:end],
			})
		}
	}
	return out
}

// checkVersionPlaces returns the Chart.yaml version and a problem for every
// place that does not hold it.
func checkVersionPlaces(files map[string]string) (semver, []string) {
	chart := versionPlaces[0].find(files[chartFile])
	if len(chart) != 1 {
		return semver{}, []string{fmt.Sprintf("%s: want one version line, found %d", chartFile, len(chart))}
	}
	v, err := parseSemver(chart[0].value)
	if err != nil {
		return semver{}, []string{fmt.Sprintf("%s: %v", chartFile, err)}
	}
	var problems []string
	for _, p := range versionPlaces[1:] {
		content, ok := files[p.file]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: file not read", p.file))
			continue
		}
		found := p.find(content)
		if len(found) == 0 {
			problems = append(problems, fmt.Sprintf("%s: no version found (update versionPlaces in magefiles/release_version.go if the file changed)", p.file))
		}
		for _, m := range found {
			if m.value != v.String() {
				problems = append(problems, fmt.Sprintf("%s:%d: version %s, want %s (Chart.yaml)", p.file, m.line, m.value, v))
			}
		}
	}
	return v, problems
}

// checkRelease returns the Chart.yaml version and every problem that would
// make a release of it wrong: a version place that differs, or release notes
// that are missing or still have a TODO marker.
func checkRelease(files map[string]string) (semver, []string) {
	v, problems := checkVersionPlaces(files)
	if v == (semver{}) { // no valid Chart.yaml version: nothing more to check
		return v, problems
	}
	notes := files[releaseNotesFile]
	start, end, ok := releaseNotesSection(notes, v)
	switch {
	case !ok:
		problems = append(problems, fmt.Sprintf("%s: no section \"## [%s]\": add the release notes of %s", releaseNotesFile, v, v))
	case strings.Contains(notes[start:end], todoMarker):
		at := start + strings.Index(notes[start:end], todoMarker)
		problems = append(problems, fmt.Sprintf("%s:%d: the %s release notes still have a %s marker: write them",
			releaseNotesFile, 1+strings.Count(notes[:at], "\n"), v, todoMarker))
	}
	return v, problems
}

var releaseNotesHeading = regexp.MustCompile(`(?m)^## `)

// releaseNotesSection returns the byte range of the "## [v]" section of notes.
func releaseNotesSection(notes string, v semver) (start, end int, ok bool) {
	loc := regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(v.String()) + `\]`).FindStringIndex(notes)
	if loc == nil {
		return 0, 0, false
	}
	end = len(notes)
	if next := releaseNotesHeading.FindStringIndex(notes[loc[1]:]); next != nil {
		end = loc[1] + next[0]
	}
	return loc[0], end, true
}

// bumpRelease moves every version place from the Chart.yaml version to the
// next one, keeps the current version table row as the first previous row,
// and adds a release-notes stub with TODO markers. It returns the changed files.
func bumpRelease(files map[string]string, level string) (from, to semver, changed map[string]string, err error) {
	from, problems := checkVersionPlaces(files)
	if len(problems) > 0 {
		return from, to, nil, fmt.Errorf("the version places disagree; fix them first (mage release:check):\n  %s", strings.Join(problems, "\n  "))
	}
	if to, err = from.next(level); err != nil {
		return from, to, nil, err
	}

	out := make(map[string]string, len(files))
	for name, content := range files {
		out[name] = content
	}
	if out[versionTableFile], err = archiveCurrentRow(out[versionTableFile]); err != nil {
		return from, to, nil, err
	}
	for _, p := range versionPlaces {
		found := p.find(out[p.file])
		for i := len(found) - 1; i >= 0; i-- {
			out[p.file] = out[p.file][:found[i].start] + to.String() + out[p.file][found[i].end:]
		}
	}
	if out[releaseNotesFile], err = addReleaseNotesStub(out[releaseNotesFile], to); err != nil {
		return from, to, nil, err
	}

	changed = map[string]string{}
	for name, content := range out {
		if content != files[name] {
			changed[name] = content
		}
	}
	return from, to, changed, nil
}

var previousTableSeparator = regexp.MustCompile(`(?m)^    \|[-|: ]+\|\n`)

// archiveCurrentRow copies the current row of the docs/README.md version table
// to the top of its "Previous Images" table.
func archiveCurrentRow(table string) (string, error) {
	var tablePlace versionPlace
	for _, p := range versionPlaces {
		if p.file == versionTableFile {
			tablePlace = p
		}
	}
	loc := tablePlace.pattern.FindStringIndex(table)
	if loc == nil {
		return "", fmt.Errorf("%s: no current version row", versionTableFile)
	}
	rowEnd := strings.IndexByte(table[loc[0]:], '\n')
	if rowEnd < 0 {
		rowEnd = len(table) - loc[0]
	}
	row := table[loc[0] : loc[0]+rowEnd]

	marker := strings.Index(table, `"Previous Images"`)
	if marker < 0 {
		return "", fmt.Errorf(`%s: no "Previous Images" table to keep %q in`, versionTableFile, row)
	}
	sep := previousTableSeparator.FindStringIndex(table[marker:])
	if sep == nil {
		return "", fmt.Errorf(`%s: the "Previous Images" table has no header separator row`, versionTableFile)
	}
	at := marker + sep[1]
	return table[:at] + "    " + row + "\n" + table[at:], nil
}

// addReleaseNotesStub adds the section of v at the top of the release notes,
// with TODO markers for release:check.
func addReleaseNotesStub(notes string, v semver) (string, error) {
	if _, _, ok := releaseNotesSection(notes, v); ok {
		return "", fmt.Errorf("%s already has a section \"## [%s]\"", releaseNotesFile, v)
	}
	stub := fmt.Sprintf("## [%s](%s%s)\n\n%s: release date (for example April 1, 2026)\n\n", v, releaseTagURL, v, todoMarker) +
		"### What's New\n\n- " + todoMarker + ": new features for users, or remove this section\n\n" +
		"### Bug Fixes\n\n- " + todoMarker + ": fixes for users, or remove this section\n\n"
	if loc := releaseNotesHeading.FindStringIndex(notes); loc != nil {
		return notes[:loc[0]] + stub + notes[loc[0]:], nil
	}
	return strings.TrimRight(notes, "\n") + "\n\n" + strings.TrimRight(stub, "\n") + "\n", nil
}
