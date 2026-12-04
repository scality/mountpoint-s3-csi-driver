//go:build mage

package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/magefile/mage/mg"
)

// Release groups the release targets; RELEASING.md describes the flow.
type Release mg.Namespace

// Bump sets the next version (patch, minor or major) in every version place and adds a release-notes stub.
func (Release) Bump(level string) error {
	files, err := readReleaseFiles()
	if err != nil {
		return err
	}
	from, to, changed, err := bumpRelease(files, level)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(changed))
	for name := range changed {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(name, []byte(changed[name]), info.Mode().Perm()); err != nil {
			return err
		}
		fmt.Printf("  updated %s\n", name)
	}
	fmt.Printf("Bumped %s -> %s. Next: write the %s release notes in %s (replace every %s), then open the pull request.\n",
		from, to, to, releaseNotesFile, todoMarker)
	return nil
}

// Check verifies that every version place equals the Chart.yaml version and that its release notes are written.
func (Release) Check() error {
	files, err := readReleaseFiles()
	if err != nil {
		return err
	}
	v, problems := checkRelease(files)
	if len(problems) > 0 {
		return fmt.Errorf("release check failed (Chart.yaml version %s):\n  %s", v, strings.Join(problems, "\n  "))
	}
	fmt.Printf("Release check passed: %d version places hold %s and the %s release notes are written.\n", len(versionPlaces), v, v)
	return nil
}

// readReleaseFiles reads the version places and the release notes, from the repository root.
func readReleaseFiles() (map[string]string, error) {
	files := map[string]string{}
	for _, name := range releaseFileNames() {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("%w (run mage from the repository root)", err)
		}
		files[name] = string(data)
	}
	return files, nil
}
