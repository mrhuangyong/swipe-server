package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const systemdUnit = "swipe-boot.service"
const desktopFile = "swipe-boot.desktop"

func systemdQuoted(s string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "%", "%%", "\t", "\\t").Replace(s) + "\""
}
func desktopQuoted(s string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`", "%", "%%").Replace(s) + "\""
}
func userUnit(exe string) string {
	return fmt.Sprintf(`[Unit]
Description=Restore saved Swipe file servers

[Service]
Type=oneshot
RemainAfterExit=yes
KillMode=process
ExecStart=:%s restore

[Install]
WantedBy=default.target
`, systemdQuoted(exe))
}
func desktopEntry(exe string) string {
	return fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Swipe Boot\nExec=%s restore\nTerminal=false\nX-GNOME-Autostart-enabled=true\n", desktopQuoted(exe))
}
func linuxPaths() (string, string, string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", "", "", e
	}
	unit := filepath.Join(d, "systemd", "user", systemdUnit)
	link := filepath.Join(d, "systemd", "user", "default.target.wants", systemdUnit)
	desktop := filepath.Join(d, "autostart", desktopFile)
	return unit, link, desktop, nil
}
func installBootHook(exe string) error {
	unit, link, desktop, e := linuxPaths()
	if e != nil {
		return e
	}
	// Systemd user units run on login; non-systemd desktops use XDG autostart.
	if _, e = os.Stat("/run/systemd/system"); e == nil {
		if e = writeAtomic(unit, []byte(userUnit(exe)), 0600); e != nil {
			return e
		}
		if e = os.MkdirAll(filepath.Dir(link), 0700); e != nil {
			return e
		}
		if old, e := os.Readlink(link); e == nil {
			if old != "../"+systemdUnit {
				return fmt.Errorf("已有非 Swipe 自启动链接：%s", link)
			}
		} else if os.IsNotExist(e) {
			if e = os.Symlink("../"+systemdUnit, link); e != nil {
				return e
			}
		} else {
			return e
		}
		_ = os.Remove(desktop)
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		return nil
	}
	return writeAtomic(desktop, []byte(desktopEntry(exe)), 0600)
}
func removeBootHook() error {
	unit, link, desktop, e := linuxPaths()
	if e != nil {
		return e
	}
	for _, p := range []string{link, unit, desktop} {
		if e = os.Remove(p); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	// Do not stop the unit: currently running Swipe instances stay alive.
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}
