//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")

	pCreateMutexW      = kernel32.NewProc("CreateMutexW")
	pGetLogicalDrives  = kernel32.NewProc("GetLogicalDrives")
	pGetDriveTypeW     = kernel32.NewProc("GetDriveTypeW")
	pExpandEnvStringsW = kernel32.NewProc("ExpandEnvironmentStringsW")

	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pFindWindowW         = user32.NewProc("FindWindowW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
	pSystemParametersW   = user32.NewProc("SystemParametersInfoW")

	advapi32         = syscall.NewLazyDLL("advapi32.dll")
	pRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	pRegDeleteTreeW  = advapi32.NewProc("RegDeleteTreeW")
	pShellExecuteW   = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
)

const (
	createNoWindow = 0x08000000
	keyWow64_64    = 0x0100
	keyWow64_32    = 0x0200
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// ---- Registre ----

func expandEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	buf := make([]uint16, 1024)
	n, _, _ := pExpandEnvStringsW.Call(uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) > len(buf) {
		return s
	}
	return syscall.UTF16ToString(buf)
}

func regGet(hive, path, name string) string {
	var root syscall.Handle
	var flags uint32
	switch hive {
	case "HKCU":
		root = syscall.HKEY_CURRENT_USER
	case "HKCR":
		root = syscall.HKEY_CLASSES_ROOT
	case "HKLM":
		root, flags = syscall.HKEY_LOCAL_MACHINE, keyWow64_64
	case "HKLM32":
		root, flags = syscall.HKEY_LOCAL_MACHINE, keyWow64_32
	default:
		return ""
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ|flags, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var np *uint16
	if name != "" {
		np = u16(name)
	}
	var typ, size uint32
	if syscall.RegQueryValueEx(h, np, nil, &typ, nil, &size) != nil || size < 2 || size > 1<<16 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(h, np, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return ""
	}
	s := syscall.UTF16ToString(buf)
	if typ == syscall.REG_EXPAND_SZ {
		s = expandEnv(s)
	}
	return strings.TrimSpace(s)
}

// ---- Disques ----

var (
	drivesOnce sync.Once
	drives     []string
)

func fixedDrives() []string {
	drivesOnce.Do(func() {
		mask, _, _ := pGetLogicalDrives.Call()
		for i := 0; i < 26; i++ {
			if mask&(1<<uint(i)) == 0 {
				continue
			}
			root := string(rune('A'+i)) + `:\`
			t, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(u16(root))))
			if t == 3 { // DRIVE_FIXED
				drives = append(drives, root)
			}
		}
	})
	return drives
}

// ---- Version d'un exécutable (ressource VERSIONINFO) ----

var (
	versionDLL      = syscall.NewLazyDLL("version.dll")
	pGetFVISize     = versionDLL.NewProc("GetFileVersionInfoSizeW")
	pGetFVI         = versionDLL.NewProc("GetFileVersionInfoW")
	pVerQueryValueW = versionDLL.NewProc("VerQueryValueW")
)

func fileVersion(path string) string {
	n, _, _ := pGetFVISize.Call(uintptr(unsafe.Pointer(u16(path))), 0)
	if n == 0 || n > 1<<20 {
		return ""
	}
	buf := make([]byte, n)
	if r, _, _ := pGetFVI.Call(uintptr(unsafe.Pointer(u16(path))), 0, n, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	var info *struct {
		Sig, StrucVer, MS, LS, PMS, PLS uint32
	}
	var l uint32
	if r, _, _ := pVerQueryValueW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(u16(`\`))),
		uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&l))); r == 0 || info == nil || info.Sig != 0xFEEF04BD {
		return ""
	}
	a, b, c, d := info.MS>>16, info.MS&0xffff, info.LS>>16, info.LS&0xffff
	if a == 0 && b == 0 && c == 0 && d == 0 {
		return ""
	}
	v := fmt.Sprintf("%d.%d.%d", a, b, c)
	if d != 0 {
		v += fmt.Sprintf(".%d", d)
	}
	return v
}

// ---- Instance unique ----

// singleInstance prend le verrou « une seule copie de Nox ». Si une autre copie
// le tient déjà, on rend aussitôt notre poignée : sinon le verrou resterait
// en vie après la fermeture de l'autre copie (cas du redémarrage après une
// mise à jour, où la nouvelle version attend que l'ancienne se ferme).
func singleInstance(name string) bool {
	h, _, err := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\`+name))))
	if h == 0 {
		return true
	}
	if err == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		syscall.CloseHandle(syscall.Handle(h))
		return false
	}
	return true
}

func focusExisting(title string) {
	h, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(u16(title))))
	if h != 0 {
		pShowWindow.Call(h, 5) // SW_SHOW (fenêtre rangée près de l'horloge)
		pShowWindow.Call(h, 9) // SW_RESTORE
		pSetForegroundWindow.Call(h)
	}
}

func alert(title, text string) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x30|0x40000)
}

// ---- Fenêtre (Edge en mode application) ----

var (
	winMu  sync.Mutex
	winCmd *exec.Cmd
)

func findBrowser() string {
	for _, exe := range []string{"msedge.exe", "chrome.exe"} {
		for _, hive := range []string{"HKLM32", "HKLM", "HKCU"} {
			if p := regGet(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, ""); p != "" && exists(strings.Trim(p, `"`)) {
				return strings.Trim(p, `"`)
			}
		}
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			var p string
			if exe == "msedge.exe" {
				p = filepath.Join(base, "Microsoft", "Edge", "Application", exe)
			} else {
				p = filepath.Join(base, "Google", "Chrome", "Application", exe)
			}
			if exists(p) {
				return p
			}
		}
	}
	return ""
}

// workArea renvoie la zone de travail (sans la barre des tâches) en pixels
// indépendants de la résolution.
func workArea() (x, y, w, h int) {
	var r struct{ L, T, R, B int32 }
	ok, _, _ := pSystemParametersW.Call(0x0030, 0, uintptr(unsafe.Pointer(&r)), 0) // SPI_GETWORKAREA
	if ok == 0 {
		cw, _, _ := pGetSystemMetrics.Call(0)
		ch, _, _ := pGetSystemMetrics.Call(1)
		r.R, r.B = int32(cw), int32(ch)
	}
	scale := 1.0
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}
	return int(float64(r.L) / scale), int(float64(r.T) / scale), int(float64(r.R-r.L) / scale), int(float64(r.B-r.T) / scale)
}

func openWindow(url string, w, h int) func() {
	br := findBrowser()
	if br == "" {
		alert(appName, "Microsoft Edge est introuvable : le launcher va s'ouvrir dans ton navigateur par défaut.")
		openURL(url)
		return nil
	}
	ax, ay, aw, ah := workArea()
	if aw > 0 && w > aw-32 {
		w = aw - 32
	}
	if ah > 0 && h > ah-32 {
		h = ah - 32
	}
	x, y := ax+(aw-w)/2, ay+(ah-h)/2
	profile := filepath.Join(os.Getenv("LOCALAPPDATA"), "NoxLauncher", "Fenetre")
	_ = os.MkdirAll(profile, 0o755)
	cmd := exec.Command(br,
		"--app="+url,
		"--user-data-dir="+profile,
		"--window-size="+strconv.Itoa(w)+","+strconv.Itoa(h),
		"--window-position="+strconv.Itoa(x)+","+strconv.Itoa(y),
		"--no-first-run", "--no-default-browser-check", "--disable-extensions",
		"--disable-sync", "--hide-crash-restore-bubble", "--disable-background-networking",
		"--disable-features=Translate,msEdgeSidebarV2,msHubApps,msUndersideButton,EdgeCollections,msImplicitSignin",
	)
	if err := cmd.Start(); err != nil {
		alert(appName, "Impossible d'ouvrir la fenêtre : "+err.Error())
		openURL(url)
		return nil
	}
	winMu.Lock()
	winCmd = cmd
	winMu.Unlock()
	return func() { _ = cmd.Wait() }
}

func closeWindow() {
	winMu.Lock()
	defer winMu.Unlock()
	if winCmd != nil && winCmd.Process != nil {
		_ = winCmd.Process.Kill()
	}
}

// ---- Ouvrir des choses ----

func quiet(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

func openURL(u string) {
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(u))), 0, 0, 1) // SW_SHOWNORMAL
}
func openFolder(p string) { _ = exec.Command("explorer.exe", p).Start() }
func openFile(p string)   { _ = exec.Command("notepad.exe", p).Start() }

// pickFile ouvre la boîte « Ouvrir » de Windows (au premier plan).
// filter : « Nom|*.exe;*.x|Nom2|*.y ».
func pickFile(title, filter string) (string, error) { return nativePick(false, title, filter, "") }

// pickFolder ouvre la boîte « Choisir un dossier » de Windows.
func pickFolder(title, start string) (string, error) { return nativePick(true, title, "", start) }

// ---- Installation (mode Setup) ----

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\NoxLauncher`
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func installedVersion() string  { return regGet("HKCU", uninstallKey, "DisplayVersion") }
func installedLocation() string { return regGet("HKCU", uninstallKey, "InstallLocation") }
func runAtStartup() bool        { return regGet("HKCU", runKey, "Nox Launcher") != "" }

// Écriture du registre (HKCU seulement) par les fonctions de Windows, sans programme externe.
func regSet(path, name string, value interface{}) error {
	var h syscall.Handle
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(u16(path))), 0, 0, 0,
		uintptr(syscall.KEY_WRITE), 0, uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(h)
	switch v := value.(type) {
	case string:
		w, _ := syscall.UTF16FromString(v)
		r, _, _ = pRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(u16(name))), 0, uintptr(syscall.REG_SZ), uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2))
	case uint32:
		r, _, _ = pRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(u16(name))), 0, uintptr(syscall.REG_DWORD), uintptr(unsafe.Pointer(&v)), 4)
	}
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func regDeleteValue(path, name string) {
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_WRITE, &h) != nil {
		return
	}
	defer syscall.RegCloseKey(h)
	pRegDeleteValueW.Call(uintptr(h), uintptr(unsafe.Pointer(u16(name))))
}

func regDeleteKey(path string) { pRegDeleteTreeW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(u16(path)))) }

func setRunAtStartup(exe string, on bool) {
	if on && exe != "" {
		_ = regSet(runKey, "Nox Launcher", `"`+exe+`" --tray`)
	} else {
		regDeleteValue(runKey, "Nox Launcher")
	}
}

func registerUninstall(exe string) error {
	size := uint32(0)
	if st, err := os.Stat(exe); err == nil {
		size = uint32(st.Size() / 1024)
	}
	vals := []struct {
		n string
		v interface{}
	}{
		{"DisplayName", "Nox Launcher"},
		{"DisplayVersion", appVersion},
		{"Publisher", appStudio},
		{"DisplayIcon", exe + ",0"},
		{"InstallLocation", filepath.Dir(exe)},
		{"UninstallString", `"` + exe + `" --uninstall`},
		{"URLInfoAbout", "https://github.com/" + updateRepo},
		{"NoModify", uint32(1)},
		{"NoRepair", uint32(1)},
		{"EstimatedSize", size},
	}
	for _, x := range vals {
		if err := regSet(uninstallKey, x.n, x.v); err != nil {
			return err
		}
	}
	return nil
}

func unregisterUninstall() { regDeleteKey(uninstallKey) }

func createShortcuts(target string, desktop bool) error { return nativeShortcuts(target, desktop) }

func removeShortcuts() { _ = nativeShortcuts("", false) }

var (
	pPostMessageW = user32.NewProc("PostMessageW")
	pIsWindow     = user32.NewProc("IsWindow")
)

// quitRunningNox ferme pour de bon un Nox ouvert (même rangé près de l'horloge).
func quitRunningNox() {
	h, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(u16(appName))))
	if h == 0 {
		return
	}
	pPostMessageW.Call(h, 0x8000+44, 0, 0) // WM_APP+44 : quitter
	for i := 0; i < 40; i++ {
		if ok, _, _ := pIsWindow.Call(h); ok == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)
}

func confirm(title, text string) bool {
	r, _, _ := pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x4|0x20|0x40000)
	return r == 6 // IDYES
}

// scheduleRemoval efface le dossier d'installation (et les fichiers en plus).
// dir vide : seuls les éléments de extra sont effacés. Le programme en cours (le
// désinstalleur lui-même) ne peut pas s'effacer : il est d'abord déplacé dans le
// dossier temporaire de Windows, qui se vide de lui-même.
func scheduleRemoval(dir string, extra []string) {
	time.Sleep(800 * time.Millisecond) // laisse le temps à un Nox ouvert de se fermer
	self, _ := os.Executable()
	list := extra
	if dir != "" {
		list = append([]string{dir}, extra...)
	}
	for _, d := range list {
		if self != "" && (strings.EqualFold(d, self) || strings.HasPrefix(strings.ToLower(self), strings.ToLower(strings.TrimRight(d, `\`)+`\`))) {
			_ = os.Rename(self, filepath.Join(os.TempDir(), fmt.Sprintf("NoxLauncher-desinstalle-%d.exe", time.Now().UnixNano())))
		}
		for i := 0; i < 5; i++ {
			if err := os.RemoveAll(d); err == nil {
				break
			}
			time.Sleep(400 * time.Millisecond)
		}
	}
}

// ---- Steam ----
// Arcane MP passe par l'API Steam : il faut que Steam tourne, avec un compte
// connecté, avant de lancer le jeu.

var (
	pCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	pProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	pProcess32NextW           = kernel32.NewProc("Process32NextW")
)

type processEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// processIDs donne les identifiants des processus portant ce nom (ex. steam.exe).
func processIDs(name string) []uint32 {
	snap, _, _ := pCreateToolhelp32Snapshot.Call(0x2, 0) // TH32CS_SNAPPROCESS
	if snap == uintptr(syscall.InvalidHandle) || snap == 0 {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(snap))
	var ids []uint32
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	r, _, _ := pProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), name) {
			ids = append(ids, e.ProcessID)
		}
		r, _, _ = pProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e)))
	}
	return ids
}

// processRunning dit si un processus portant ce nom (ex. steam.exe) tourne.
func processRunning(name string) bool { return len(processIDs(name)) > 0 }

// regDword lit une valeur DWORD (0 si absente).
func regDword(path, name string) uint32 {
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_READ, &h) != nil {
		return 0
	}
	defer syscall.RegCloseKey(h)
	var typ, v uint32
	size := uint32(4)
	if syscall.RegQueryValueEx(h, u16(name), nil, &typ, (*byte)(unsafe.Pointer(&v)), &size) != nil || typ != syscall.REG_DWORD {
		return 0
	}
	return v
}

func steamExe() string {
	if p := regGet("HKCU", `Software\Valve\Steam`, "SteamExe"); p != "" {
		p = filepath.FromSlash(p)
		if exists(p) {
			return p
		}
	}
	for _, k := range []struct{ hive, path, name string }{
		{"HKCU", `Software\Valve\Steam`, "SteamPath"},
		{"HKLM32", `SOFTWARE\Valve\Steam`, "InstallPath"},
		{"HKLM", `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		if d := regGet(k.hive, k.path, k.name); d != "" {
			if p := filepath.Join(filepath.FromSlash(d), "steam.exe"); exists(p) {
				return p
			}
		}
	}
	return ""
}

func steamRunning() bool { return processRunning("steam.exe") }

// steamReady : Steam tourne et un compte est connecté.
// Steam laisse parfois dans le registre l'ActiveUser et le pid d'une session
// précédente : on vérifie que ce pid est bien celui d'un steam.exe vivant.
func steamReady() bool {
	ids := processIDs("steam.exe")
	if len(ids) == 0 {
		return false
	}
	const key = `Software\Valve\Steam\ActiveProcess`
	if regDword(key, "ActiveUser") == 0 {
		return false
	}
	pid := regDword(key, "pid")
	if pid == 0 {
		return true // ancienne version de Steam sans pid : on se fie à ActiveUser
	}
	for _, id := range ids {
		if id == pid {
			return true
		}
	}
	return false
}

// startSteam ouvre Steam réduit (sans sa grande fenêtre).
func startSteam(exe string) error {
	cmd := exec.Command(exe, "-silent")
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
