package main

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const noWindow = 0x08000000

var (
	kernel  = windows.NewLazySystemDLL("kernel32.dll")
	pLocale = kernel.NewProc("GetUserDefaultLocaleName")
	pUILang = kernel.NewProc("GetUserDefaultUILanguage")
)

func systemLocale() string {
	b := make([]uint16, 85)
	pLocale.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	loc := windows.UTF16ToString(b)
	// La lingua di Windows vince sul formato regionale; il paese resta quello regionale.
	id, _, _ := pUILang.Call()
	cc := ""
	if i := len(loc); i > 3 && loc[i-3] == '-' {
		cc = loc[i-2:]
	}
	l, ok := map[uintptr]string{0x10: "it", 0x09: "en", 0x0c: "fr", 0x16: "pt", 0x0a: "es"}[id&0x3ff]
	if !ok {
		l = "en"
	}
	return l + "-" + cc
}

func userDataDir() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		d, _ = os.UserConfigDir()
	}
	return filepath.Join(d, "Wolmuti Blacklist Monitor")
}

func openPath(p string) error {
	v, _ := windows.UTF16PtrFromString("open")
	f, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, v, f, nil, nil, windows.SW_SHOWNORMAL)
}

func browsers() []string {
	var out []string
	for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if d := os.Getenv(e); d != "" {
			out = append(out, filepath.Join(d, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(d, `Google\Chrome\Application\chrome.exe`), filepath.Join(d, `BraveSoftware\Brave-Browser\Application\brave.exe`))
		}
	}
	return out
}

// Il testo passa da variabili d'ambiente: non può diventare codice PowerShell.
const toastPS = `$ErrorActionPreference='Stop'
[void][Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]
$x=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$n=$x.GetElementsByTagName('text')
[void]$n.Item(0).AppendChild($x.CreateTextNode($env:WBM_T))
[void]$n.Item(1).AppendChild($x.CreateTextNode($env:WBM_B))
$id='{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($id).Show([Windows.UI.Notifications.ToastNotification]::new($x))`

func desktopNotify(title, text string) error {
	u := windows.StringToUTF16(toastPS)
	b := make([]byte, 0, len(u)*2)
	for _, c := range u[:len(u)-1] {
		b = append(b, byte(c), byte(c>>8))
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	c := exec.Command(filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.Env = append(os.Environ(), "WBM_T="+title, "WBM_B="+text)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	return c.Run()
}

func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err = k.DeleteValue("WolmutiBlacklistMonitor"); errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	return k.SetStringValue("WolmutiBlacklistMonitor", `"`+exePath()+`" -background`)
}

func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
}
