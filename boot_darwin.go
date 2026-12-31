package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const launchLabel = "io.github.mrhuangyong.swipe.boot"

func launchAgentPath() (string, error) {
	h, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(h, "Library", "LaunchAgents", launchLabel+".plist"), nil
}
func xmlString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func launchAgent(exe, logPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array><string>%s</string><string>restore</string></array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><false/>
<key>AbandonProcessGroup</key><true/>
<key>StandardOutPath</key><string>%s</string>
<key>StandardErrorPath</key><string>%s</string>
</dict></plist>
`, launchLabel, xmlString(exe), xmlString(logPath), xmlString(logPath))
}
func installBootHook(exe string) error {
	p, e := launchAgentPath()
	if e != nil {
		return e
	}
	d, e := bootDir()
	if e != nil {
		return e
	}
	// The LaunchAgent is loaded at the next GUI login. Do not bootstrap it now:
	// the services have already started and must not be interrupted.
	return writeAtomic(p, []byte(launchAgent(exe, filepath.Join(d, "restore.log"))), 0600)
}
func removeBootHook() error {
	p, e := launchAgentPath()
	if e != nil {
		return e
	}
	if e = os.Remove(p); e != nil && !os.IsNotExist(e) {
		return e
	}
	// A dispatcher already loaded this login is not a persistent server.
	// Remove that dispatcher, if present, without stopping its detached children.
	domain := fmt.Sprintf("gui/%d/%s", os.Getuid(), launchLabel)
	if exec.Command("launchctl", "print", domain).Run() == nil {
		if b, e := exec.Command("launchctl", "bootout", domain).CombinedOutput(); e != nil {
			return fmt.Errorf("%v: %s", e, b)
		}
	}
	return nil
}
