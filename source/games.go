package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// Définition des jeux pris en charge
// ---------------------------------------------------------------------------

type ClientDef struct {
	Name       string   // « Arcane MP », « FiveM »…
	ExeNames   []string // exécutables acceptés
	Protocols  []string // gestionnaires d'URL enregistrés dans Windows
	Folders    []string // noms de dossiers à chercher sur les disques
	InstallURL string   // page officielle pour l'installer
	Changelog  string   // page des versions, pour prévenir des mises à jour
	Note       string   // texte affiché quand rien n'existe encore
}

type GameDef struct {
	ID        string
	Name      string
	Short     string
	Soon      bool     // jeu pas encore disponible sur PC
	SteamIDs  []int    // appid Steam
	Epic      []string // DisplayName dans les manifestes Epic
	Xbox      []string // dossier XboxGames
	Rockstar  []string // clés HKLM\SOFTWARE\WOW6432Node\Rockstar Games\<clé> → InstallFolder
	Exes      []string // chemins relatifs qui prouvent que c'est bien le jeu
	Client    ClientDef
	DefPort   int
	Link      func(s Server) string
	ClientArg func(link string) []string
	// Le client multijoueur vérifie l'API Steam au lancement : Steam doit tourner.
	NeedsSteam bool
}

var games = []GameDef{
	{
		ID:       "hogwarts",
		Name:     "Hogwarts Legacy",
		Short:    "Hogwarts Legacy",
		SteamIDs: []int{990080},
		Epic:     []string{"Hogwarts Legacy"},
		Xbox:     []string{"Hogwarts Legacy"},
		Exes:     []string{"HogwartsLegacy.exe", `Phoenix\Binaries\Win64\HogwartsLegacy.exe`},
		Client: ClientDef{
			Name:       "Arcane MP",
			ExeNames:   []string{"ArcaneMPLauncher.exe", "HogwartsMPLauncher.exe"},
			Protocols:  []string{"arcanemp", "hogwartsmp"},
			Folders:    []string{"ArcaneMP", "Arcane MP", "HogwartsMP", "Hogwarts MP"},
			InstallURL: "https://arcane.mp/play",
			Changelog:  "https://arcane.mp/changelog",
		},
		DefPort: 27015,
		Link: func(s Server) string {
			l := "arcanemp://" + withPort(s.Address, 27015)
			if s.Password != "" {
				l += "?password=" + url.QueryEscape(s.Password)
			}
			return l
		},
		ClientArg:  func(link string) []string { return []string{link} },
		NeedsSteam: true,
	},
	{
		ID:       "gta5",
		Name:     "Grand Theft Auto V",
		Short:    "GTA V",
		SteamIDs: []int{271590, 3240220},
		Epic:     []string{"Grand Theft Auto V"},
		Rockstar: []string{"Grand Theft Auto V", "GTAV Enhanced", "Grand Theft Auto V Enhanced"},
		Exes:     []string{"GTA5.exe", "GTA5_Enhanced.exe", "PlayGTAV.exe"},
		Client: ClientDef{
			Name:       "FiveM",
			ExeNames:   []string{"FiveM.exe"},
			Protocols:  []string{"fivem"},
			Folders:    []string{"FiveM"},
			InstallURL: "https://fivem.net",
		},
		DefPort: 30120,
		Link: func(s Server) string {
			return "fivem://connect/" + withPort(s.Address, 30120)
		},
		ClientArg: func(link string) []string { return []string{link} },
	},
	{
		ID:    "gta6",
		Name:  "Grand Theft Auto VI",
		Short: "GTA VI",
		Soon:  true,
		Exes:  []string{"GTA6.exe", "GTAVI.exe"},
		Client: ClientDef{
			Name:      "SixM",
			ExeNames:  []string{"SixM.exe"},
			Protocols: []string{"sixm"},
			Folders:   []string{"SixM"},
			Note:      "GTA VI n'est pas encore sorti sur PC, et aucune plateforme RP (SixM ou autre) n'est officiellement annoncée.",
		},
		DefPort: 30120,
		Link: func(s Server) string {
			return "sixm://connect/" + withPort(s.Address, 30120)
		},
		ClientArg: func(link string) []string { return []string{link} },
	},
}

func gameByID(id string) *GameDef {
	for i := range games {
		if games[i].ID == id {
			return &games[i]
		}
	}
	return nil
}

func withPort(addr string, def int) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return addr
	}
	if strings.HasPrefix(addr, "[") || strings.Count(addr, ":") == 1 {
		return addr
	}
	return addr + ":" + strconv.Itoa(def)
}

// ---------------------------------------------------------------------------
// Détection
// ---------------------------------------------------------------------------

type Found struct {
	Found  bool   `json:"found"`
	Path   string `json:"path,omitempty"`
	Source string `json:"source,omitempty"`
}

func exists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// gameRoot vérifie qu'un dossier est bien celui du jeu.
func (g *GameDef) gameRoot(dir string) bool {
	if !isDir(dir) {
		return false
	}
	for _, e := range g.Exes {
		if exists(filepath.Join(dir, e)) {
			return true
		}
	}
	return false
}

// rootFromExe remonte d'un exécutable choisi à la main vers la racine du jeu.
func (g *GameDef) rootFromExe(p string) string {
	dir := p
	if !isDir(p) {
		dir = filepath.Dir(p)
	}
	for i := 0; i < 4 && dir != "" && dir != filepath.Dir(dir); i++ {
		if g.gameRoot(dir) {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

var (
	reVdfPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	reAcfDir  = regexp.MustCompile(`"installdir"\s+"([^"]+)"`)
)

func steamLibraries() []string {
	roots := []string{}
	for _, c := range [][3]string{
		{"HKCU", `Software\Valve\Steam`, "SteamPath"},
		{"HKLM32", `SOFTWARE\Valve\Steam`, "InstallPath"},
		{"HKLM", `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		if v := regGet(c[0], c[1], c[2]); v != "" {
			roots = append(roots, filepath.Clean(strings.ReplaceAll(v, "/", `\`)))
		}
	}
	roots = append(roots, `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`)
	libs := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		k := strings.ToLower(filepath.Clean(p))
		if !seen[k] && isDir(filepath.Join(p, "steamapps")) {
			seen[k] = true
			libs = append(libs, p)
		}
	}
	for _, r := range roots {
		add(r)
		b, err := os.ReadFile(filepath.Join(r, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, m := range reVdfPath.FindAllStringSubmatch(string(b), -1) {
			add(strings.ReplaceAll(m[1], `\\`, `\`))
		}
	}
	for _, d := range fixedDrives() {
		for _, s := range []string{`SteamLibrary`, `Steam`, `Games\Steam`, `Games\SteamLibrary`} {
			add(filepath.Join(d, s))
		}
	}
	return libs
}

func findSteam(g *GameDef) Found {
	for _, lib := range steamLibraries() {
		for _, id := range g.SteamIDs {
			b, err := os.ReadFile(filepath.Join(lib, "steamapps", "appmanifest_"+strconv.Itoa(id)+".acf"))
			if err != nil {
				continue
			}
			m := reAcfDir.FindStringSubmatch(string(b))
			if m == nil {
				continue
			}
			dir := filepath.Join(lib, "steamapps", "common", m[1])
			if g.gameRoot(dir) {
				return Found{true, dir, "Steam"}
			}
		}
	}
	return Found{}
}

func findEpic(g *GameDef) Found {
	if len(g.Epic) == 0 {
		return Found{}
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	files, _ := filepath.Glob(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests", "*.item"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var it struct{ DisplayName, InstallLocation string }
		if json.Unmarshal(b, &it) != nil {
			continue
		}
		for _, n := range g.Epic {
			if strings.EqualFold(strings.TrimSpace(it.DisplayName), n) && g.gameRoot(it.InstallLocation) {
				return Found{true, it.InstallLocation, "Epic Games"}
			}
		}
	}
	return Found{}
}

func findXbox(g *GameDef) Found {
	for _, d := range fixedDrives() {
		for _, n := range g.Xbox {
			for _, dir := range []string{filepath.Join(d, "XboxGames", n, "Content"), filepath.Join(d, "XboxGames", n)} {
				if g.gameRoot(dir) {
					return Found{true, dir, "Xbox / Game Pass"}
				}
			}
		}
	}
	return Found{}
}

func findRockstar(g *GameDef) Found {
	for _, k := range g.Rockstar {
		for _, hive := range []string{"HKLM32", "HKLM"} {
			v := regGet(hive, `SOFTWARE\Rockstar Games\`+k, "InstallFolder")
			if v != "" && g.gameRoot(v) {
				return Found{true, filepath.Clean(v), "Rockstar Games Launcher"}
			}
		}
	}
	return Found{}
}

func detectGame(g *GameDef, saved string) Found {
	if g.Soon && saved == "" {
		return Found{}
	}
	if saved != "" && g.gameRoot(saved) {
		return Found{true, saved, "Choisi à la main"}
	}
	for _, f := range []func(*GameDef) Found{findSteam, findEpic, findRockstar, findXbox} {
		if r := f(g); r.Found {
			return r
		}
	}
	return Found{}
}

// ---- Client multijoueur (Arcane MP, FiveM…) ----

var reCmdExe = regexp.MustCompile(`^\s*"([^"]+)"|^\s*(\S+\.exe)`)

func (c *ClientDef) exeIn(dir string) string {
	for _, sub := range []string{"", "client", "Client"} {
		for _, n := range c.ExeNames {
			p := filepath.Join(dir, sub, n)
			if exists(p) {
				return p
			}
		}
	}
	return ""
}

func (c *ClientDef) validExe(p string) bool {
	if !exists(p) || isDir(p) {
		return false
	}
	base := filepath.Base(p)
	for _, n := range c.ExeNames {
		if strings.EqualFold(base, n) {
			return true
		}
	}
	return false
}

func detectClient(g *GameDef, saved string) Found {
	c := &g.Client
	if saved != "" && c.validExe(saved) {
		return Found{true, saved, "Choisi à la main"}
	}
	// 1. Gestionnaire d'URL enregistré (arcanemp://, fivem://)
	for _, proto := range c.Protocols {
		for _, k := range [][2]string{
			{"HKCU", `Software\Classes\` + proto + `\shell\open\command`},
			{"HKCR", proto + `\shell\open\command`},
			{"HKLM", `SOFTWARE\Classes\` + proto + `\shell\open\command`},
		} {
			v := regGet(k[0], k[1], "")
			if v == "" {
				continue
			}
			m := reCmdExe.FindStringSubmatch(v)
			if m == nil {
				continue
			}
			p := m[1]
			if p == "" {
				p = m[2]
			}
			if c.validExe(p) {
				return Found{true, p, "Enregistré dans Windows"}
			}
		}
	}
	// 2. Emplacements habituels
	home, _ := os.UserHomeDir()
	local := os.Getenv("LOCALAPPDATA")
	cands := []string{}
	for _, f := range c.Folders {
		if local != "" {
			cands = append(cands, filepath.Join(local, f), filepath.Join(local, "Programs", f))
		}
		if home != "" {
			cands = append(cands, filepath.Join(home, "Desktop", f), filepath.Join(home, "Downloads", f), filepath.Join(home, "Documents", f))
		}
		for _, d := range fixedDrives() {
			cands = append(cands, filepath.Join(d, f), filepath.Join(d, "Games", f), filepath.Join(d, "Jeux", f),
				filepath.Join(d, "Program Files", f), filepath.Join(d, "Program Files (x86)", f))
		}
	}
	if local != "" && g.ID == "gta5" {
		cands = append([]string{filepath.Join(local, "FiveM")}, cands...)
	}
	for _, d := range cands {
		if p := c.exeIn(d); p != "" {
			return Found{true, p, "Trouvé sur le disque"}
		}
	}
	// 3. Balayage léger : dossiers dont le nom évoque le client, à la racine
	//    des disques et dans Téléchargements / Bureau (2 niveaux).
	roots := append([]string{}, fixedDrives()...)
	if home != "" {
		roots = append(roots, filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"))
	}
	keys := []string{}
	for _, f := range c.Folders {
		keys = append(keys, strings.ToLower(strings.ReplaceAll(f, " ", "")))
	}
	match := func(name string) bool {
		n := strings.ToLower(strings.ReplaceAll(name, " ", ""))
		for _, k := range keys {
			if strings.Contains(n, k) {
				return true
			}
		}
		return false
	}
	for _, r := range roots {
		ents, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			full := filepath.Join(r, e.Name())
			if match(e.Name()) {
				if p := c.exeIn(full); p != "" {
					return Found{true, p, "Trouvé sur le disque"}
				}
				sub, _ := os.ReadDir(full)
				for _, s := range sub {
					if s.IsDir() {
						if p := c.exeIn(filepath.Join(full, s.Name())); p != "" {
							return Found{true, p, "Trouvé sur le disque"}
						}
					}
				}
			} else if strings.EqualFold(e.Name(), "Games") || strings.EqualFold(e.Name(), "Jeux") {
				sub, _ := os.ReadDir(full)
				for _, s := range sub {
					if s.IsDir() && match(s.Name()) {
						if p := c.exeIn(filepath.Join(full, s.Name())); p != "" {
							return Found{true, p, "Trouvé sur le disque"}
						}
					}
				}
			}
		}
	}
	return Found{}
}

// gameFromClient : Arcane MP mémorise le dossier du jeu dans ses fichiers
// JSON ; on s'en sert en dernier recours.
func gameFromClient(g *GameDef, clientExe string) Found {
	if clientExe == "" {
		return Found{}
	}
	dir := filepath.Dir(clientExe)
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	more, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*.json"))
	files = append(files, more...)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil || len(b) > 1<<20 {
			continue
		}
		var v any
		if json.Unmarshal(b, &v) != nil {
			continue
		}
		var hit string
		var walk func(any)
		walk = func(x any) {
			if hit != "" {
				return
			}
			switch t := x.(type) {
			case map[string]any:
				for _, y := range t {
					walk(y)
				}
			case []any:
				for _, y := range t {
					walk(y)
				}
			case string:
				if len(t) > 3 && len(t) < 400 && !strings.Contains(t, "://") && (strings.Contains(t, `\`) || strings.Contains(t, "/")) {
					if r := g.rootFromExe(filepath.Clean(t)); r != "" {
						hit = r
					}
				}
			}
		}
		walk(v)
		if hit != "" {
			return Found{true, hit, g.Client.Name}
		}
	}
	return Found{}
}
