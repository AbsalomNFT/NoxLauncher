package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appName   = "Nox Launcher"
	appStudio = "Absalom Studio"
)

// appVersion est remplacée à la compilation par la version de la release
// (-ldflags "-X main.appVersion=1.2.3").
var appVersion = "1.0.0"

//go:embed ui
var uiFS embed.FS

//go:embed servers.default.json
var defaultServers []byte

// ---------------------------------------------------------------------------
// Serveurs (servers.json, à côté de l'exe)
// ---------------------------------------------------------------------------

type Server struct {
	ID          string   `json:"id"`
	Game        string   `json:"game"`
	Name        string   `json:"name"`
	Tagline     string   `json:"tagline,omitempty"`
	Description string   `json:"description,omitempty"`
	Address     string   `json:"address,omitempty"`
	Password    string   `json:"password,omitempty"`
	Status      string   `json:"status,omitempty"` // open | soon | maintenance | closed
	Tags        []string `json:"tags,omitempty"`
	Discord     string   `json:"discord,omitempty"`
	Website     string   `json:"website,omitempty"`
	Featured    bool     `json:"featured,omitempty"`
	Logo        string   `json:"logo,omitempty"` // « servers/lumos.png » (dans le launcher) ou une adresse https
}

type ServerFile struct {
	Remote  string   `json:"remote,omitempty"`
	Servers []Server `json:"servers"`
}

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Dir(p)
}

func serversPath() string { return filepath.Join(exeDir(), "servers.json") }

func loadServers() ServerFile {
	var sf ServerFile
	b, err := os.ReadFile(serversPath())
	if err != nil {
		_ = os.WriteFile(serversPath(), defaultServers, 0o644)
		b = defaultServers
	}
	if json.Unmarshal(stripBOM(b), &sf) != nil {
		_ = json.Unmarshal(defaultServers, &sf)
	}
	if sf.Remote != "" {
		if rs, ok := fetchRemote(sf.Remote); ok {
			sf.Servers = rs
		}
	}
	return sf
}

func stripBOM(b []byte) []byte {
	return []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
}

// Liste distante facultative : permet de mettre à jour les serveurs sans
// redistribuer l'exe. Dernière copie gardée pour le mode hors ligne.
var (
	remoteMu   sync.Mutex
	remoteAt   time.Time
	remoteURL  string
	remoteList []Server
	remoteOK   bool
)

func fetchRemote(u string) ([]Server, bool) {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if u == remoteURL && time.Since(remoteAt) < 5*time.Minute {
		return remoteList, remoteOK
	}
	remoteURL, remoteAt = u, time.Now()
	remoteList, remoteOK = fetchRemoteNow(u)
	return remoteList, remoteOK
}

func fetchRemoteNow(u string) ([]Server, bool) {
	cache := filepath.Join(dataDir(), "servers.remote.json")
	c := http.Client{Timeout: 4 * time.Second}
	var sf ServerFile
	if resp, err := c.Get(u); err == nil {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode == 200 && json.Unmarshal(stripBOM(b), &sf) == nil && len(sf.Servers) > 0 {
			_ = os.WriteFile(cache, b, 0o644)
			return sf.Servers, true
		}
	}
	if b, err := os.ReadFile(cache); err == nil && json.Unmarshal(b, &sf) == nil && len(sf.Servers) > 0 {
		return sf.Servers, true
	}
	return nil, false
}

// ---------------------------------------------------------------------------
// Réglages du joueur (%APPDATA%\NoxLauncher\settings.json)
// ---------------------------------------------------------------------------

type Settings struct {
	Paths         map[string]string `json:"paths"`
	CloseOnLaunch bool              `json:"closeOnLaunch"`
	TrayOnClose   bool              `json:"trayOnClose"`
	LastGame      string            `json:"lastGame,omitempty"`
	Played        map[string]int64  `json:"played"`
	// Dernière version du client (Arcane MP…) vue au lancement d'une partie.
	ClientSeen map[string]string `json:"clientSeen,omitempty"`
}

var (
	mu       sync.Mutex
	settings = Settings{Paths: map[string]string{}, Played: map[string]int64{}, CloseOnLaunch: true, TrayOnClose: true}
)

func dataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	d := filepath.Join(base, "NoxLauncher")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func loadSettings() {
	b, err := os.ReadFile(filepath.Join(dataDir(), "settings.json"))
	if err == nil {
		_ = json.Unmarshal(b, &settings)
	}
	if settings.Paths == nil {
		settings.Paths = map[string]string{}
	}
	if settings.Played == nil {
		settings.Played = map[string]int64{}
	}
}

func saveSettings() {
	b, _ := json.MarshalIndent(settings, "", "  ")
	_ = os.WriteFile(filepath.Join(dataDir(), "settings.json"), b, 0o644)
}

// ---------------------------------------------------------------------------
// État envoyé à l'interface
// ---------------------------------------------------------------------------

type ClientState struct {
	Name       string `json:"name"`
	InstallURL string `json:"installUrl,omitempty"`
	Note       string `json:"note,omitempty"`
	Version    string `json:"version,omitempty"`
	Found
}

type GameState struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Short   string      `json:"short"`
	Soon    bool        `json:"soon"`
	Game    Found       `json:"game"`
	Client  ClientState `json:"client"`
	Servers []Server    `json:"servers"`
	Ready   bool        `json:"ready"`
}

type State struct {
	App      string      `json:"app"`
	Studio   string      `json:"studio"`
	Version  string      `json:"version"`
	Games    []GameState `json:"games"`
	Settings Settings    `json:"settings"`
	Startup  bool        `json:"startup"`
	Servers  string      `json:"serversFile"`
}

var (
	cacheState *State
	cacheAt    time.Time
)

func buildState(force bool) State {
	mu.Lock()
	defer mu.Unlock()
	if !force && cacheState != nil && time.Since(cacheAt) < 20*time.Second {
		s := *cacheState
		s.Settings = settings
		return s
	}
	sf := loadServers()
	st := State{App: appName, Studio: appStudio, Version: appVersion, Settings: settings, Servers: serversPath(), Startup: runAtStartup()}
	var wg sync.WaitGroup
	gs := make([]GameState, len(games))
	for i := range games {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			g := &games[i]
			cl := detectClient(g, settings.Paths[g.ID+".client"])
			gm := detectGame(g, settings.Paths[g.ID+".game"])
			if !gm.Found && cl.Found && !g.Soon {
				gm = gameFromClient(g, cl.Path)
			}
			list := []Server{}
			for _, s := range sf.Servers {
				if s.Game == g.ID {
					s.Password = "" // jamais renvoyé à la page
					if s.Logo != "" && !strings.HasPrefix(s.Logo, "https://") && (strings.Contains(s.Logo, "..") || strings.Contains(s.Logo, ":")) {
						s.Logo = ""
					}
					list = append(list, s)
				}
			}
			gs[i] = GameState{
				ID: g.ID, Name: g.Name, Short: g.Short, Soon: g.Soon,
				Game:    gm,
				Client:  ClientState{Name: g.Client.Name, InstallURL: g.Client.InstallURL, Note: g.Client.Note, Found: cl, Version: clientVersion(cl.Path)},
				Servers: list,
				Ready:   cl.Found && !g.Soon,
			}
		}(i)
	}
	wg.Wait()
	st.Games = gs
	cacheState, cacheAt = &st, time.Now()
	return st
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

// clientVersion lit la version d'Arcane MP / FiveM (ressource de l'exe, ou
// à défaut celle de la DLL du client posée à côté).
func clientVersion(exe string) string {
	if exe == "" {
		return ""
	}
	if v := fileVersion(exe); v != "" {
		return v
	}
	for _, dll := range []string{"ArcaneMPClient.dll"} {
		if p := filepath.Join(filepath.Dir(exe), dll); exists(p) {
			if v := fileVersion(p); v != "" {
				return v
			}
		}
	}
	return ""
}

// steamNeeded indique si le lancement de ce serveur passe par l'API Steam :
// le jeu doit être la version Steam (pas Epic ni Xbox).
func steamNeeded(serverID string) bool {
	sf := loadServers()
	for _, s := range sf.Servers {
		if s.ID != serverID {
			continue
		}
		g := gameByID(s.Game)
		if g == nil || !g.NeedsSteam {
			return false
		}
		mu.Lock()
		saved := settings.Paths[g.ID+".game"]
		mu.Unlock()
		gm := detectGame(g, saved)
		if !gm.Found {
			return false
		}
		return isSteamCopy(gm) && steamExe() != ""
	}
	return false
}

// isSteamCopy : le jeu est la version Steam. Trouvé dans une bibliothèque Steam,
// ou choisi à la main mais avec les fichiers de l'API Steam (pas Epic ni Xbox).
func isSteamCopy(gm Found) bool {
	if gm.Source == "Steam" || strings.Contains(strings.ToLower(gm.Path), "steamapps") {
		return true
	}
	for _, rel := range []string{
		`Phoenix\Binaries\Win64\steam_api64.dll`,
		`Engine\Binaries\ThirdParty\Steamworks`,
		`steam_appid.txt`,
	} {
		if exists(filepath.Join(gm.Path, rel)) {
			return true
		}
	}
	return false
}

// waitSteam lance Steam s'il est fermé puis attend qu'un compte soit connecté.
func waitSteam(timeout time.Duration) error {
	if steamReady() {
		return nil
	}
	exe := steamExe()
	if exe == "" {
		return errors.New("Steam est introuvable sur ce PC. Installe Steam puis réessaie.")
	}
	started := time.Now()
	if !steamRunning() {
		if err := startSteam(exe); err != nil {
			return errors.New("Impossible de démarrer Steam : " + err.Error())
		}
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(700 * time.Millisecond)
		if steamReady() {
			// Steam vient d'ouvrir : il lui faut encore quelques secondes pour ouvrir
			// son API (sinon Arcane MP la trouve fermée). On attend au moins 12 s
			// après le démarrage de Steam, et toujours 4 s après la connexion.
			if wait := 12*time.Second - time.Since(started); wait > 0 {
				time.Sleep(wait)
			}
			time.Sleep(4 * time.Second)
			if steamReady() {
				return nil
			}
		}
	}
	if steamRunning() {
		return errors.New("Steam est ouvert mais aucun compte n'est connecté. Connecte-toi à Steam, puis clique à nouveau sur Jouer.")
	}
	return errors.New("Steam n'a pas démarré à temps. Ouvre Steam, puis clique à nouveau sur Jouer.")
}

// serverOnline vérifie que le serveur répond : Arcane MP ouvre un serveur web
// (TCP) sur le même port que le jeu, une simple connexion suffit à le savoir.
func serverOnline(g *GameDef, srv *Server) bool {
	addr := withPort(srv.Address, g.DefPort)
	if addr == "" {
		return false
	}
	c, err := net.DialTimeout("tcp", addr, 2500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func findServer(serverID string) (*Server, *GameDef) {
	sf := loadServers()
	for i := range sf.Servers {
		if sf.Servers[i].ID == serverID {
			return &sf.Servers[i], gameByID(sf.Servers[i].Game)
		}
	}
	return nil, nil
}

// ---- Mises à jour du client (Arcane MP) ----

var (
	latestMu    sync.Mutex
	latestCache = map[string]latestEntry{}
	reVersion   = regexp.MustCompile(`(?:#v|Version\s+|"version"\s*:\s*")(\d+\.\d+\.\d+(?:\.\d+)?)`)
)

type latestEntry struct {
	v  string
	at time.Time
}

// latestClient lit la page des versions et renvoie la plus récente (cache 20 min).
func latestClient(g *GameDef) string {
	if g.Client.Changelog == "" {
		return ""
	}
	latestMu.Lock()
	e, ok := latestCache[g.ID]
	latestMu.Unlock()
	if ok && time.Since(e.at) < 20*time.Minute {
		return e.v
	}
	c := http.Client{Timeout: 6 * time.Second}
	req, _ := http.NewRequest("GET", g.Client.Changelog, nil)
	req.Header.Set("User-Agent", "NoxLauncher/"+appVersion)
	resp, err := c.Do(req)
	if err != nil {
		return e.v
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	best := ""
	for _, mm := range reVersion.FindAllSubmatch(b, -1) {
		if v := string(mm[1]); best == "" || cmpVersion(v, best) > 0 {
			best = v
		}
	}
	if best != "" {
		latestMu.Lock()
		latestCache[g.ID] = latestEntry{best, time.Now()}
		latestMu.Unlock()
	}
	return best
}

// cmpVersion compare « 1.17.4 » et « 1.16.10 » chiffre par chiffre.
func cmpVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// clientUpdate dit si une version plus récente du client existe. On compare à
// la version installée quand on sait la lire ; sinon à la dernière version déjà
// vue au moment de jouer (le client se met à jour tout seul à son lancement).
func clientUpdate(g *GameDef) map[string]any {
	latest := latestClient(g)
	out := map[string]any{"latest": latest, "update": false, "url": g.Client.Changelog}
	if latest == "" {
		return out
	}
	mu.Lock()
	saved := settings.Paths[g.ID+".client"]
	seen := settings.ClientSeen[g.ID]
	mu.Unlock()
	cl := detectClient(g, saved)
	if !cl.Found {
		return out
	}
	inst := clientVersion(cl.Path)
	out["installed"] = inst
	// Même « famille » de numéros (1.x contre 1.x) : la comparaison est fiable.
	if inst != "" && strings.SplitN(inst, ".", 2)[0] == strings.SplitN(latest, ".", 2)[0] {
		out["update"] = cmpVersion(inst, latest) < 0
		return out
	}
	if seen == "" {
		rememberClient(g.ID, latest)
		return out
	}
	out["update"] = cmpVersion(seen, latest) < 0
	return out
}

func rememberClient(gameID, v string) {
	if v == "" {
		return
	}
	mu.Lock()
	if settings.ClientSeen == nil {
		settings.ClientSeen = map[string]string{}
	}
	settings.ClientSeen[gameID] = v
	saveSettings()
	mu.Unlock()
}

func play(serverID string) error {
	sf := loadServers()
	var srv *Server
	for i := range sf.Servers {
		if sf.Servers[i].ID == serverID {
			srv = &sf.Servers[i]
		}
	}
	if srv == nil {
		return errors.New("Serveur introuvable dans servers.json.")
	}
	g := gameByID(srv.Game)
	if g == nil {
		return errors.New("Jeu inconnu pour ce serveur.")
	}
	if g.Soon || srv.Status == "soon" {
		return errors.New("Ce serveur n'est pas encore ouvert.")
	}
	if srv.Status == "maintenance" || srv.Status == "closed" {
		return errors.New("Ce serveur est fermé pour le moment.")
	}
	if strings.TrimSpace(srv.Address) == "" {
		return errors.New("Aucune adresse n'est renseignée pour ce serveur dans servers.json.")
	}
	if !serverOnline(g, srv) {
		return errors.New(srv.Name + " est hors ligne pour le moment. Réessaie un peu plus tard.")
	}
	mu.Lock()
	saved := settings.Paths[g.ID+".client"]
	mu.Unlock()
	cl := detectClient(g, saved)
	if !cl.Found {
		return errors.New(g.Client.Name + " est introuvable. Installe-le ou indique son emplacement.")
	}
	link := g.Link(*srv)
	cmd := exec.Command(cl.Path, g.ClientArg(link)...)
	cmd.Dir = filepath.Dir(cl.Path)
	if err := cmd.Start(); err != nil {
		return errors.New("Impossible de lancer " + g.Client.Name + " : " + err.Error())
	}
	_ = cmd.Process.Release()
	// Le client télécharge sa mise à jour à ce lancement : version « vue ».
	latestMu.Lock()
	lv := latestCache[g.ID].v
	latestMu.Unlock()
	rememberClient(g.ID, lv)
	mu.Lock()
	settings.LastGame = g.ID
	if settings.Played == nil {
		settings.Played = map[string]int64{}
	}
	settings.Played[srv.ID] = time.Now().Unix()
	saveSettings()
	mu.Unlock()
	return nil
}

func locate(gameID, kind string) (string, error) {
	g := gameByID(gameID)
	if g == nil {
		return "", errors.New("Jeu inconnu.")
	}
	var title, filter string
	if kind == "client" {
		title = "Où se trouve " + g.Client.Name + " ?"
		filter = g.Client.Name + "|" + strings.Join(g.Client.ExeNames, ";") + "|Programmes (*.exe)|*.exe"
	} else {
		title = "Où se trouve " + g.Name + " ? (choisis l'exécutable du jeu)"
		names := []string{}
		for _, e := range g.Exes {
			names = append(names, filepath.Base(e))
		}
		filter = g.Short + "|" + strings.Join(names, ";") + "|Programmes (*.exe)|*.exe"
	}
	p, err := pickFile(title, filter)
	if err != nil || p == "" {
		return "", err
	}
	if kind == "client" {
		if !g.Client.validExe(p) {
			return "", errors.New("Ce fichier n'est pas " + strings.Join(g.Client.ExeNames, " ni ") + ".")
		}
	} else {
		r := g.rootFromExe(p)
		if r == "" {
			return "", errors.New("Ce dossier ne contient pas " + g.Name + ".")
		}
		p = r
	}
	mu.Lock()
	settings.Paths[g.ID+"."+kind] = p
	saveSettings()
	cacheState = nil
	mu.Unlock()
	return p, nil
}

// ---------------------------------------------------------------------------
// Serveur HTTP local (seulement 127.0.0.1, protégé par un jeton)
// ---------------------------------------------------------------------------

var (
	token    string
	lastPing = time.Now()
	pinged   bool
	byeAt    time.Time
	pingMu   sync.Mutex
	quit     = make(chan struct{}, 1)
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	w.WriteHeader(400)
	writeJSON(w, map[string]string{"error": err.Error()})
}

func api(addr string) http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFS, "ui")
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		static.ServeHTTP(w, r)
	})
	// Fonds personnalisés : fonds\<jeu>.jpg|png|webp à côté de l'exe.
	mux.HandleFunc("/custom-bg/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/custom-bg/")
		if gameByID(strings.TrimPrefix(id, "logo-")) == nil {
			http.NotFound(w, r)
			return
		}
		for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
			p := filepath.Join(exeDir(), "fonds", id+ext)
			if exists(p) {
				w.Header().Set("Cache-Control", "no-store")
				http.ServeFile(w, r, p)
				return
			}
		}
		http.NotFound(w, r)
	})
	guard := func(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host != addr || r.Header.Get("X-Nox") != token || r.Method != http.MethodPost {
				http.Error(w, "forbidden", 403)
				return
			}
			h(w, r)
		}
	}
	body := func(r *http.Request) map[string]any {
		m := map[string]any{}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&m)
		return m
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }

	setupAPI(mux, guard)
	mux.HandleFunc("/api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, buildState(false))
	}))
	mux.HandleFunc("/api/rescan", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, buildState(true))
	}))
	mux.HandleFunc("/api/ping", guard(func(w http.ResponseWriter, r *http.Request) {
		pingMu.Lock()
		lastPing, pinged = time.Now(), true
		pingMu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// Une mise à jour du client (Arcane MP) est-elle sortie ?
	mux.HandleFunc("/api/client-update", guard(func(w http.ResponseWriter, r *http.Request) {
		g := gameByID(str(body(r), "game"))
		if g == nil {
			writeJSON(w, map[string]bool{"update": false})
			return
		}
		writeJSON(w, clientUpdate(g))
	}))
	// Le serveur est-il allumé ? { "online": true|false }
	mux.HandleFunc("/api/online", guard(func(w http.ResponseWriter, r *http.Request) {
		srv, g := findServer(str(body(r), "server"))
		if srv == nil || g == nil || strings.TrimSpace(srv.Address) == "" {
			writeJSON(w, map[string]bool{"online": false})
			return
		}
		writeJSON(w, map[string]bool{"online": serverOnline(g, srv)})
	}))
	// Avant de jouer : Steam est-il nécessaire, et déjà prêt ?
	mux.HandleFunc("/api/steam", guard(func(w http.ResponseWriter, r *http.Request) {
		id := str(body(r), "server")
		if !steamNeeded(id) {
			writeJSON(w, map[string]string{"steam": "none"})
			return
		}
		if steamReady() {
			writeJSON(w, map[string]string{"steam": "ready"})
			return
		}
		writeJSON(w, map[string]string{"steam": "starting"})
	}))
	// Lance Steam si besoin et attend la connexion du compte (2 min maximum).
	mux.HandleFunc("/api/steam/wait", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := waitSteam(2 * time.Minute); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/play", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := play(str(body(r), "server")); err != nil {
			fail(w, err)
			return
		}
		mu.Lock()
		closeIt := settings.CloseOnLaunch
		mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true, "close": closeIt})
		if closeIt {
			// Fenêtre native : Nox se range près de l'horloge (il reste
			// disponible). Mode de secours Edge : il se ferme.
			go func() {
				time.Sleep(2500 * time.Millisecond)
				if nativeUp {
					nativeHide()
				} else {
					quit <- struct{}{}
				}
			}()
		}
	}))
	mux.HandleFunc("/api/locate", guard(func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		kind := str(m, "kind")
		if kind != "client" {
			kind = "game"
		}
		p, err := locate(str(m, "game"), kind)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"path": p, "state": buildState(true)})
	}))
	mux.HandleFunc("/api/forget", guard(func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		mu.Lock()
		delete(settings.Paths, str(m, "game")+"."+str(m, "kind"))
		saveSettings()
		cacheState = nil
		mu.Unlock()
		writeJSON(w, buildState(true))
	}))
	mux.HandleFunc("/api/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		mu.Lock()
		if v, ok := m["closeOnLaunch"].(bool); ok {
			settings.CloseOnLaunch = v
		}
		if v, ok := m["trayOnClose"].(bool); ok {
			settings.TrayOnClose = v
			nativeSetTray(v)
		}
		if v, ok := m["startup"].(bool); ok {
			setRunAtStartup(exePath(), v)
			cacheState = nil
		}
		if v, ok := m["lastGame"].(string); ok && gameByID(v) != nil {
			settings.LastGame = v
		}
		saveSettings()
		s := settings
		mu.Unlock()
		writeJSON(w, s)
	}))
	mux.HandleFunc("/api/open", guard(func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		what := str(m, "what")
		switch what {
		case "url":
			u := str(m, "url")
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				openURL(u)
			}
		case "servers":
			openFile(serversPath())
		case "folder":
			p := str(m, "path")
			mu.Lock()
			ok := false
			if cacheState != nil {
				for _, g := range cacheState.Games {
					if p == g.Game.Path || p == g.Client.Path {
						ok = true
					}
				}
			}
			mu.Unlock()
			if ok {
				if !isDir(p) {
					p = filepath.Dir(p)
				}
				openFolder(p)
			}
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// Fermeture de la fenêtre : sendBeacon ne peut pas poser d'en-tête, le
	// jeton voyage donc dans le corps.
	mux.HandleFunc("/api/bye", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 256))
		if r.Host == addr && r.Method == http.MethodPost && strings.TrimSpace(string(b)) == token {
			pingMu.Lock()
			byeAt = time.Now()
			pingMu.Unlock()
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("/api/update", guard(func(w http.ResponseWriter, r *http.Request) {
		if v, _ := body(r)["check"].(bool); v {
			go checkUpdate()
			time.Sleep(150 * time.Millisecond)
		}
		writeJSON(w, map[string]any{"current": appVersion, "repo": updateRepo, "update": getUpd()})
	}))
	mux.HandleFunc("/api/update/apply", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := applyPending(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); quit <- struct{}{} }()
	}))
	mux.HandleFunc("/api/quit", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
		go func() { time.Sleep(150 * time.Millisecond); quit <- struct{}{} }()
	}))
	return mux
}

func main() {
	if hasArg("--uninstall") {
		uninstall()
		return
	}
	setup := isSetupMode()
	updated := hasArg("--updated")
	lock := "NoxLauncher.AbsalomStudio"
	if setup {
		lock = "NoxLauncher.Setup"
	}
	ok := singleInstance(lock)
	for i := 0; !ok && updated && i < 60; i++ { // l'ancienne version se ferme (15 s max)
		time.Sleep(250 * time.Millisecond)
		ok = singleInstance(lock)
	}
	if !ok {
		if setup {
			focusExisting("Installation de " + appName)
		} else {
			focusExisting(appName)
		}
		return
	}
	if !setup {
		go cleanupOld()
		// Une mise à jour téléchargée la dernière fois ? On l'installe d'abord.
		if _, ver := pending(); ver != "" && newer(ver, appVersion) && !updated {
			if applyPending() == nil {
				return
			}
		}
		loadSettings()
		go func() {
			time.Sleep(3 * time.Second)
			for {
				checkUpdate()
				time.Sleep(30 * time.Minute)
			}
		}()
		go buildState(true) // détection en arrière-plan pendant l'ouverture
	}

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token = hex.EncodeToString(b)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		alert(appName, "Impossible de démarrer : "+err.Error())
		return
	}
	addr := ln.Addr().String()
	srv := &http.Server{Handler: api(addr), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()

	page, title, w, h := "index.html", appName, 1280, 800
	if setup {
		page, title, w, h = "setup.html", "Installation de "+appName, 880, 560
	}
	url := "http://" + addr + "/" + page + "#" + token

	// 1. Fenêtre native sans bordure (WebView2 intégré).
	go func() {
		<-quit
		nativeClose()
	}()
	nativeSetTray(settings.TrayOnClose)
	if setup {
		nativeNoTray()
	}
	nativeStartHidden(hasArg("--tray") && !setup)
	if nativeWindow(url, title, w, h) {
		shutdown(srv)
		return
	}

	// 2. Secours : Edge en mode application. Un minuteur de page en arrière-plan
	// est ralenti par le navigateur, d'où une marge large pour le battement.
	win := openWindow(url, w, h)
	done := make(chan struct{})
	go func() {
		if win != nil {
			win()
			close(done)
		}
	}()
	quitEdge := make(chan struct{}, 1)
	go func() { <-quit; quitEdge <- struct{}{} }()
	tick := time.NewTicker(time.Second)
	start := time.Now()
	var gone time.Time
	for {
		select {
		case <-done:
			// Edge a pu confier la fenêtre à un autre processus : on ne quitte
			// que si la page s'est tue.
			gone = time.Now()
			done = nil
		case <-quitEdge:
			closeWindow()
			shutdown(srv)
			return
		case <-tick.C:
			pingMu.Lock()
			last, p, b := lastPing, pinged, byeAt
			pingMu.Unlock()
			idle := time.Since(last)
			silentSinceGone := !gone.IsZero() && time.Since(gone) > 3*time.Second && idle > 3*time.Second
			saidBye := !b.IsZero() && time.Since(b) > 3*time.Second && last.Before(b)
			if silentSinceGone || saidBye || (p && idle > 150*time.Second) || (!p && time.Since(start) > 90*time.Second) {
				closeWindow()
				shutdown(srv)
				return
			}
		}
	}
}

func shutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
