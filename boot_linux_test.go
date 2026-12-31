package main

import (
	"strings"
	"testing"
)

func TestLinuxHookContents(t *testing.T) {
	exe := "/opt/local folder/swipe"
	unit := userUnit(exe)
	if !strings.Contains(unit, `ExecStart=:"/opt/local folder/swipe" restore`) || !strings.Contains(unit, "WantedBy=default.target") || !strings.Contains(unit, "RemainAfterExit=yes") {
		t.Fatal(unit)
	}
	if !strings.Contains(desktopEntry(exe), `Exec="/opt/local folder/swipe" restore`) {
		t.Fatal(desktopEntry(exe))
	}
}
