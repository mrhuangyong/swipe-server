package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestMacLaunchAgentContents(t *testing.T) {
	p := launchAgent("/Users/me/素材 & 文件/swipe", "/tmp/restore.log")
	d := xml.NewDecoder(strings.NewReader(p))
	for {
		_, e := d.Token()
		if e != nil {
			if e.Error() != "EOF" {
				t.Fatal(e)
			}
			break
		}
	}
	for _, s := range []string{"/Users/me/素材 &amp; 文件/swipe", "<string>restore</string>", "<key>RunAtLoad</key><true/>", "<key>AbandonProcessGroup</key><true/>"} {
		if !strings.Contains(p, s) {
			t.Fatal(p)
		}
	}
}
