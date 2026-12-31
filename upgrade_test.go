package main

import (
	"strings"
	"testing"
)

func TestUpgradeReleaseVersion(t *testing.T) {
	a, err := releaseVersion("v0.10.0-build.55")
	if err != nil {
		t.Fatal(err)
	}
	b, err := releaseVersion("0.9.99")
	if err != nil || compareReleaseVersions(a, b) != 1 {
		t.Fatalf("numeric version comparison: %v %v", b, err)
	}
	for _, invalid := range []string{"v0.1", "v0.1.2-beta", "../../v0.1.2", "v99999999999999999999999.1.0"} {
		if _, err := releaseVersion(invalid); err == nil {
			t.Errorf("accepted invalid version %q", invalid)
		}
	}
}

func TestUpgradeChecksum(t *testing.T) {
	asset := "swipe-linux-amd64.tar.gz"
	sum := strings.Repeat("a", 64)
	line := sum + "  " + asset + "\n"
	if got, err := upgradeChecksum([]byte(line), asset); err != nil || got != sum {
		t.Fatalf("%q %v", got, err)
	}
	for _, manifest := range []string{"", sum + "  other.zip", line + line, "oops  " + asset} {
		if _, err := upgradeChecksum([]byte(manifest), asset); err == nil {
			t.Errorf("accepted invalid manifest: %q", manifest)
		}
	}
}
