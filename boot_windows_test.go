package main

import (
	"strings"
	"testing"
)

func TestWindowsTaskContents(t *testing.T) {
	for _, s := range []string{"-AtLogOn", "-LogonType Interactive", "-RunLevel Limited", "$env:SWIPE_BOOT_EXE", "-Argument 'restore'", "$identity.User.Value"} {
		if !strings.Contains(registerTaskScript, s) {
			t.Fatal(s)
		}
	}
	if !strings.Contains(unregisterTaskScript, "Unregister-ScheduledTask") {
		t.Fatal(unregisterTaskScript)
	}
}
