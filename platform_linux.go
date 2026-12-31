package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func systemLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "POSIX" && !strings.HasPrefix(v, "C.") {
			return v
		}
	}
	return "en_US"
}

func userDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "wolmuti-blacklist-monitor")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "wolmuti-blacklist-monitor")
}

func openPath(p string) error {
	c := exec.Command("xdg-open", p)
	detach(c)
	return c.Start()
}

func browsers() []string {
	return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "vivaldi"}
}

func desktopNotify(title, text string) error {
	return exec.Command("notify-send", "-a", appName, "-i", "wolmuti-blacklist-monitor", "--", title, text).Run()
}

func setAutostart(on bool) error {
	d, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	p := filepath.Join(d, "autostart", "wolmuti-blacklist-monitor.desktop")
	if !on {
		if err = os.Remove(p); os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(exePath())
	return os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nName=Wolmuti Blacklist Monitor\nExec=\""+q+"\" -background\nIcon=wolmuti-blacklist-monitor\nX-GNOME-Autostart-enabled=true\n"), 0o644)
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
