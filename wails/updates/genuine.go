package updates

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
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
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(app, "Contents", "Info.plist")).CombinedOutput()
	if err != nil {
		return fmt.Errorf("can't read its version: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if got := strings.TrimSpace(string(out)); got != version {
		return fmt.Errorf("the app inside is v%s", got)
	}
	return nil
}
