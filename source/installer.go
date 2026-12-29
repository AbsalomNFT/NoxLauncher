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

// Le dossier proposé par défaut : pas besoin des droits administrateur.
func defaultInstallDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Programs", "Nox Launcher")
}

// installDir : là où Nox est installé (choisi par le joueur à l'installation,
// retenu par Windows dans « Applications installées »), sinon le dossier par défaut.
func installDir() string {
	if loc := installedLocation(); loc != "" && isDir(loc) {
		return filepath.Clean(loc)
	}
	return defaultInstallDir()
}

const installFolderName = "Nox Launcher"

// ownFolder : le dossier porte le nom de Nox, on peut donc l'effacer en entier à
// la désinstallation sans risquer les fichiers du joueur.
func ownFolder(dir string) bool {
	return strings.EqualFold(filepath.Base(filepath.Clean(dir)), installFolderName)
}

// normalizeInstallDir : le joueur choisit un emplacement (D:\Jeux) ; Nox s'installe
// dans son propre sous-dossier (D:\Jeux\Nox Launcher).
func normalizeInstallDir(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return installDir(), nil
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return "", errors.New("Choisis un dossier complet, par exemple D:\\Jeux.")
	}
	if !ownFolder(p) {
		p = filepath.Join(p, installFolderName)
	}
	return p, nil
}

// writable vérifie qu'on peut écrire dans le dossier (Program Files demande les
// droits administrateur, que Nox ne demande pas).
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".nox-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func installedExe() string { return filepath.Join(installDir(), "NoxLauncher.exe") }

func exeIn(dir string) string { return filepath.Join(dir, "NoxLauncher.exe") }

type SetupInfo struct {
	Version   string `json:"version"`
	Dir       string `json:"dir"`
	Default   string `json:"default"`
	Installed string `json:"installed,omitempty"` // version déjà installée
	Startup   bool   `json:"startup"`
}

func setupInfo() SetupInfo {
	return SetupInfo{
		Version:   appVersion,
		Dir:       installDir(),
		Default:   defaultInstallDir(),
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

// install copie Nox dans le dossier choisi, crée les raccourcis et l'inscrit dans Windows.
func install(chosen string, desktop, startup bool) error {
	dir, err := normalizeInstallDir(chosen)
	if err != nil {
		return err
	}
	if err := writable(dir); err != nil {
		return errors.New("Nox ne peut pas écrire dans « " + dir + " » (ce dossier demande peut-être les droits administrateur). Choisis un autre emplacement.")
	}
	previous := ""
	if old := installedLocation(); old != "" && !strings.EqualFold(filepath.Clean(old), filepath.Clean(dir)) {
		previous = filepath.Clean(old)
	}
	src, dst := exePath(), exeIn(dir)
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
	// Nox a changé de dossier : l'ancienne copie est retirée (le dossier aussi s'il est vide).
	if previous != "" && exists(exeIn(previous)) {
		_ = os.Remove(exeIn(previous))
		_ = os.Remove(exeIn(previous) + ".old")
		_ = os.Remove(previous)
	}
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
		var o struct {
			Dir              string
			Desktop, Startup bool
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&o)
		start := time.Now()
		err := install(o.Dir, o.Desktop, o.Startup)
		if d := time.Since(start); d < 1800*time.Millisecond { // laisse l'animation respirer
			time.Sleep(1800*time.Millisecond - d)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, setupInfo())
	}))
	// « Changer » : choisir l'emplacement d'installation.
	mux.HandleFunc("/api/setup/pick", guard(func(w http.ResponseWriter, r *http.Request) {
		var o struct{ Dir string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&o)
		start := filepath.Dir(filepath.Clean(o.Dir))
		if !isDir(start) {
			start = ""
		}
		picked, err := pickFolder("Où installer Nox Launcher ?", start)
		if err != nil {
			fail(w, errors.New("La fenêtre de choix du dossier n'a pas pu s'ouvrir."))
			return
		}
		if picked == "" {
			writeJSON(w, map[string]string{"dir": ""})
			return
		}
		dir, err := normalizeInstallDir(picked)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]string{"dir": dir})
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
	dir := installDir() // lu avant d'effacer l'inscription Windows, qui le retient
	removeShortcuts()
	unregisterUninstall()
	setRunAtStartup("", false)
	appdata := os.Getenv("APPDATA")
	extra := []string{}
	if appdata != "" {
		extra = append(extra, filepath.Join(appdata, "NoxLauncher"), filepath.Join(appdata, "NoxLauncher.exe"), filepath.Join(appdata, "NoxLauncher-Setup.exe"))
	}
	if ownFolder(dir) {
		scheduleRemoval(dir, extra)
	} else {
		// Dossier qui n'appartient pas qu'à Nox : on n'efface que ses fichiers.
		scheduleRemoval("", append([]string{exeIn(dir), exeIn(dir) + ".old", exeIn(dir) + ".new", exeIn(dir) + ".new.version"}, extra...))
	}
	alert(appName, "Nox Launcher a été désinstallé.")
}
