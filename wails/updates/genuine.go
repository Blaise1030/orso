package updates

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
)

// orsoSignature is a Developer ID certificate (Apple's two OIDs) of Orso's team, on an app with Orso's
// identifier. The team's development certificates don't count.
const orsoSignature = `=anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] exists and certificate leaf[field.1.2.840.113635.100.6.1.13] exists` +
	` and identifier "io.github.blaise1030.orso" and certificate leaf[subject.OU] = "AXS6M3D9AK"`

// signedByOrso fails unless app is unchanged since Orso's team signed it. Apple's tools are named by
// full path: PATH also has folders other programs can write to.
func signedByOrso(app string) error {
	out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", "-R", orsoSignature, app).CombinedOutput()
	if err != nil {
		return fmt.Errorf("not signed by Orso: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// hasVersion fails unless app says it is version: a genuine but older app could be offered as a newer one.
func hasVersion(app, version string) error {
	got, err := info(app, "CFBundleShortVersionString")
	if err == nil && got != version {
		err = fmt.Errorf("the app inside is v%s", got)
	}
	return err
}

// opensHere fails when app needs a newer macOS than this Mac's. Wails' helper wouldn't notice that the new
// app can't open, and deletes the old one.
func opensHere(app string) error {
	needs, err := info(app, "LSMinimumSystemVersion")
	if err != nil {
		return err
	}
	out, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return fmt.Errorf("can't read this Mac's version: %w", err)
	}
	has := strings.TrimSpace(string(out))
	if !semver.IsValid("v"+needs) || semver.Compare("v"+has, "v"+needs) < 0 {
		return fmt.Errorf("it needs macOS %s, and this Mac has %s", needs, has)
	}
	return nil
}

// info reads key from app's Info.plist.
func info(app, key string) (string, error) {
	out, err := exec.Command("/usr/bin/plutil", "-extract", key, "raw", "-o", "-",
		filepath.Join(app, "Contents", "Info.plist")).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("can't read its %s: %w: %s", key, err, text)
	}
	return text, nil
}
