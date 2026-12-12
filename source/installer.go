package main

// Mode installation : le même exe, nommé « NoxLauncher-Setup.exe » (ou lancé
// avec --install), affiche un installateur au lieu du launcher. Il se copie
// dans %LOCALAPPDATA%\Programs\Nox Launcher (pas besoin des droits
// administrateur, et les mises à jour automatiques peuvent remplacer l'exe),
// crée les raccourcis et l'entrée « Applications installées » de Windows.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func isSetupMode() bool {
	for _, a := range os.Args[1:] {
		if a == "--install" {
			return true
		}
	}
	return strings.Contains(strings.ToLower(filepath.Base(exePath())), "setup")
}

func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if a == name {
			return true
		}
	}
	return false
}

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Programs", "Nox Launcher")
}

func installedExe() string { return filepath.Join(installDir(), "NoxLauncher.exe") }

type SetupInfo struct {
	Version   string `json:"version"`
	Dir       string `json:"dir"`
	Installed string `json:"installed,omitempty"` // version déjà installée
	Startup   bool   `json:"startup"`
}

func setupInfo() SetupInfo {
	return SetupInfo{
		Version:   appVersion,
		Dir:       installDir(),
		Installed: installedVersion(),
		Startup:   runAtStartup(),
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// install copie Nox, crée les raccourcis et l'inscrit dans Windows.
func install(desktop, startup bool) error {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("Impossible de créer le dossier d'installation : " + err.Error())
	}
	src, dst := exePath(), installedExe()
	if !strings.EqualFold(filepath.Clean(src), filepath.Clean(dst)) {
		// Un Nox déjà ouvert garde son exe verrouillé : on lui demande de se
		// fermer, et on écarte l'ancien fichier (Windows autorise à renommer
		// un exe en cours d'exécution).
		quitRunningNox()
		if exists(dst) {
			_ = os.Remove(dst + ".old")
			if err := os.Rename(dst, dst+".old"); err != nil {
				return errors.New("Ferme Nox Launcher (clic droit sur son icône près de l'horloge › Quitter), puis réessaie.")
			}
		}
		if err := copyFile(src, dst); err != nil {
			_ = os.Rename(dst+".old", dst)
			return errors.New("Copie impossible : " + err.Error())
		}
	}
	if err := createShortcuts(dst, desktop); err != nil {
		return errors.New("Raccourcis impossibles à créer : " + err.Error())
	}
	if err := registerUninstall(dst); err != nil {
		return errors.New("Inscription dans Windows impossible : " + err.Error())
	}
	setRunAtStartup(dst, startup)
	return nil
}

func launchInstalled() error {
	cmd := exec.Command(installedExe())
	cmd.Dir = installDir()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func setupAPI(mux *http.ServeMux, guard func(func(http.ResponseWriter, *http.Request)) http.HandlerFunc) {
	mux.HandleFunc("/api/setup/info", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, setupInfo())
	}))
	mux.HandleFunc("/api/setup/install", guard(func(w http.ResponseWriter, r *http.Request) {
		var o struct{ Desktop, Startup bool }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&o)
		start := time.Now()
		err := install(o.Desktop, o.Startup)
		if d := time.Since(start); d < 1800*time.Millisecond { // laisse l'animation respirer
			time.Sleep(1800*time.Millisecond - d)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, setupInfo())
	}))
	mux.HandleFunc("/api/setup/launch", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := launchInstalled(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); quit <- struct{}{} }()
	}))
}

// uninstall : appelé par Windows (« Applications installées ») avec --uninstall.
func uninstall() {
	if !confirm(appName, "Désinstaller Nox Launcher de cet ordinateur ?\n\nTes réglages et tes serveurs favoris seront aussi effacés.") {
		return
	}
	quitRunningNox()
	removeShortcuts()
	unregisterUninstall()
	setRunAtStartup("", false)
	appdata := os.Getenv("APPDATA")
	extra := []string{}
	if appdata != "" {
		extra = append(extra, filepath.Join(appdata, "NoxLauncher"), filepath.Join(appdata, "NoxLauncher.exe"), filepath.Join(appdata, "NoxLauncher-Setup.exe"))
	}
	scheduleRemoval(installDir(), extra)
	alert(appName, "Nox Launcher a été désinstallé.")
}
