package main

// Mise à jour automatique depuis les releases GitHub du launcher.
// Une release « vX.Y.Z » contenant NoxLauncher.exe (et NoxLauncher.exe.sha256)
// est téléchargée en arrière-plan, puis installée au prochain démarrage ou
// tout de suite si le joueur clique sur « Redémarrer ».

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const updateRepo = "AbsalomNFT/NoxLauncher"

type UpdateState struct {
	State    string  `json:"state"` // idle | checking | uptodate | downloading | ready | error
	Version  string  `json:"version,omitempty"`
	Notes    string  `json:"notes,omitempty"`
	Progress float64 `json:"progress,omitempty"`
	Error    string  `json:"error,omitempty"`
}

var (
	updMu sync.Mutex
	upd   = UpdateState{State: "idle"}
)

func setUpd(f func(u *UpdateState)) {
	updMu.Lock()
	f(&upd)
	updMu.Unlock()
}

func getUpd() UpdateState {
	updMu.Lock()
	defer updMu.Unlock()
	return upd
}

func parseVer(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

func newer(a, b string) bool { // a > b ?
	x, y := parseVer(a), parseVer(b)
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

// pendingFile : la mise à jour téléchargée et sa version (fichier .new.version).
func pending() (string, string) {
	p := exePath()
	b, err := os.ReadFile(p + ".new.version")
	if err != nil {
		return "", ""
	}
	if st, err := os.Stat(p + ".new"); err != nil || st.Size() < 1<<20 {
		return "", ""
	}
	return p + ".new", strings.TrimSpace(string(b))
}

// cleanupOld supprime l'ancien exe laissé par la dernière mise à jour.
func cleanupOld() {
	p := exePath()
	for i := 0; i < 10; i++ {
		if err := os.Remove(p + ".old"); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// applyPending remplace l'exe par la version téléchargée et la relance.
func applyPending() error {
	p := exePath()
	newf, ver := pending()
	if newf == "" {
		return errors.New("Aucune mise à jour prête.")
	}
	if !newer(ver, appVersion) {
		_ = os.Remove(newf)
		_ = os.Remove(p + ".new.version")
		return errors.New("Cette version est déjà installée.")
	}
	_ = os.Remove(p + ".old")
	if err := os.Rename(p, p+".old"); err != nil {
		return fmt.Errorf("Impossible de remplacer le launcher : %v", err)
	}
	if err := os.Rename(newf, p); err != nil {
		_ = os.Rename(p+".old", p)
		return fmt.Errorf("Impossible d'installer la mise à jour : %v", err)
	}
	_ = os.Remove(p + ".new.version")
	cmd := exec.Command(p, "--updated")
	cmd.Dir = exeDir()
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Body   string `json:"body"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

func ghGet(url string, timeout time.Duration) (*http.Response, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "NoxLauncher/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	c := http.Client{Timeout: timeout}
	return c.Do(req)
}

// checkUpdate interroge GitHub et télécharge la nouvelle version si besoin.
func checkUpdate() {
	if s := getUpd().State; s == "checking" || s == "downloading" {
		return
	}
	if _, ver := pending(); ver != "" && newer(ver, appVersion) {
		setUpd(func(u *UpdateState) { *u = UpdateState{State: "ready", Version: ver} })
		return
	}
	setUpd(func(u *UpdateState) { *u = UpdateState{State: "checking"} })
	fail := func(msg string) { setUpd(func(u *UpdateState) { *u = UpdateState{State: "error", Error: msg} }) }

	resp, err := ghGet("https://api.github.com/repos/"+updateRepo+"/releases/latest", 8*time.Second)
	if err != nil {
		fail("Hors ligne")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		// Pas encore de release publique : rien à faire.
		setUpd(func(u *UpdateState) { *u = UpdateState{State: "uptodate"} })
		return
	}
	if resp.StatusCode != 200 {
		fail("GitHub a répondu " + resp.Status)
		return
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		fail("Réponse GitHub illisible")
		return
	}
	if rel.Draft || rel.Pre || !newer(rel.Tag, appVersion) {
		setUpd(func(u *UpdateState) { *u = UpdateState{State: "uptodate"} })
		return
	}
	var exeURL, sumURL string
	var size int64
	for _, a := range rel.Assets {
		switch strings.ToLower(a.Name) {
		case "noxlauncher.exe":
			exeURL, size = a.URL, a.Size
		case "noxlauncher.exe.sha256":
			sumURL = a.URL
		}
	}
	if exeURL == "" {
		fail("La release " + rel.Tag + " ne contient pas NoxLauncher.exe")
		return
	}
	ver := strings.TrimPrefix(rel.Tag, "v")
	notes := rel.Body
	if len(notes) > 600 {
		notes = notes[:600] + "…"
	}
	setUpd(func(u *UpdateState) { *u = UpdateState{State: "downloading", Version: ver, Notes: notes} })

	want := ""
	if sumURL != "" {
		if r, err := ghGet(sumURL, 15*time.Second); err == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
			r.Body.Close()
			if f := strings.Fields(string(b)); len(f) > 0 && len(f[0]) == 64 {
				want = strings.ToLower(f[0])
			}
		}
	}

	r, err := ghGet(exeURL, 10*time.Minute)
	if err != nil || r.StatusCode != 200 {
		fail("Téléchargement impossible")
		return
	}
	defer r.Body.Close()
	if size <= 0 {
		size = r.ContentLength
	}
	p := exePath()
	tmp := p + ".download"
	f, err := os.Create(tmp)
	if err != nil {
		fail("Dossier du launcher protégé en écriture")
		return
	}
	h := sha256.New()
	var got int64
	buf := make([]byte, 64<<10)
	for {
		n, er := r.Body.Read(buf)
		if n > 0 {
			_, _ = f.Write(buf[:n])
			h.Write(buf[:n])
			got += int64(n)
			if size > 0 {
				pr := float64(got) / float64(size)
				setUpd(func(u *UpdateState) { u.Progress = pr })
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			f.Close()
			_ = os.Remove(tmp)
			fail("Téléchargement interrompu")
			return
		}
	}
	f.Close()
	if want != "" && hex.EncodeToString(h.Sum(nil)) != want {
		_ = os.Remove(tmp)
		fail("Fichier téléchargé corrompu")
		return
	}
	_ = os.Remove(p + ".new")
	if err := os.Rename(tmp, p+".new"); err != nil {
		fail("Impossible d'enregistrer la mise à jour")
		return
	}
	_ = os.WriteFile(p+".new.version", []byte(ver), 0o644)
	setUpd(func(u *UpdateState) { *u = UpdateState{State: "ready", Version: ver, Notes: notes} })
	nativeNotify("Mise à jour prête : Nox Launcher "+ver, "Elle s'installera au prochain lancement, ou tout de suite avec « Redémarrer ».")
}
