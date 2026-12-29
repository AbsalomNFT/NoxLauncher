//go:build !windows

package main

// Version de test (Linux) : pas de registre, la fenêtre est ouverte à la main.

import (
	"fmt"
	"os"
)

func regGet(hive, path, name string) string { return "" }
func fixedDrives() []string {
	if d := os.Getenv("NOX_FAKE_DRIVE"); d != "" {
		return []string{d}
	}
	return nil
}

func focusExisting(title string)           {}
func alert(title, text string)             { fmt.Println(title+":", text) }
func openURL(u string)                     { fmt.Println("open url", u) }
func openFolder(p string)                  { fmt.Println("open folder", p) }
func openFile(p string)                    { fmt.Println("open file", p) }
func closeWindow()                         {}
func pickFile(t, f string) (string, error) { return os.Getenv("NOX_PICK"), nil }

var nativeUp bool

func nativeWindow(url, title string, w, h int) bool { return false }
func nativeClose()                                  {}
func nativeHide()                                   {}
func nativeSetTray(on bool)                         {}
func fileVersion(path string) string                { return "" }
func nativeNotify(title, text string)               {}

func openWindow(url string, w, h int) func() {
	fmt.Println("URL", url)
	return nil
}

func singleInstance(name string) bool        { return true }
func installedVersion() string               { return os.Getenv("NOX_INSTALLED") }
func installedLocation() string              { return os.Getenv("NOX_INSTALL_DIR") }
func pickFolder(t, s string) (string, error) { return os.Getenv("NOX_PICK_DIR"), nil }
func runAtStartup() bool                     { return false }
func setRunAtStartup(exe string, on bool)    {}
func registerUninstall(exe string) error     { return nil }
func unregisterUninstall()                   {}
func createShortcuts(t string, d bool) error { return nil }
func removeShortcuts()                       {}
func quitRunningNox()                        {}
func confirm(t, x string) bool               { return false }
func scheduleRemoval(d string, e []string)   {}
func nativeStartHidden(on bool)              {}
func nativeNoTray()                          {}

// Steam (tests Linux) : NOX_STEAM=chemin, NOX_STEAM_READY=1 si connecté.
func steamExe() string   { return os.Getenv("NOX_STEAM") }
func steamRunning() bool { return os.Getenv("NOX_STEAM_RUN") == "1" || steamReady() }
func steamReady() bool   { return os.Getenv("NOX_STEAM_READY") == "1" }
func startSteam(exe string) error {
	fmt.Println("start steam", exe)
	os.Setenv("NOX_STEAM_RUN", "1")
	return nil
}
