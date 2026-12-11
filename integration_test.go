package limedrv

import (
	"testing"

	"github.com/myriadrf/limedrv/limewrap"
)

func TestLimeSuiteLibraryLinkAndEnumerate(t *testing.T) {
	ver := limewrap.LMS_GetLibraryVersion()
	if ver == "" {
		t.Fatal("LMS_GetLibraryVersion returned empty string")
	}
	t.Logf("Linked LimeSuite version: %s", ver)

	devices := GetDevices()
	t.Logf("Detected %d LimeSDR device(s)", len(devices))
}
