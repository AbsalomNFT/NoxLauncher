// Fenêtre native sans bordure : WebView2 intégré, barre de titre dessinée
// par la page (déplacement, réduction, fermeture via window.noxWin).
#include "webview/webview.h"
#include <commctrl.h>
#include <dwmapi.h>
#include <shellapi.h>
#include <string.h>
#include <string>

static webview_t W = nullptr;
static HWND H = nullptr;

// ---- Icône de la zone de notification (à côté de l'horloge) ----
static const UINT WM_NOXTRAY = WM_APP + 42;
static const UINT WM_NOXHIDE = WM_APP + 43;
static const UINT WM_NOXQUIT = WM_APP + 44; // envoyé par l'installateur / le désinstalleur
static bool startHidden = false;           // lancé avec Windows : directement près de l'horloge
static UINT WM_TASKBARCREATED = 0;
static NOTIFYICONDATAW nid;
static HICON trayIcon = nullptr;
static bool trayOnClose = true; // la croix range Nox au lieu de le quitter
static bool quitting = false;
static bool hintShown = false;
static bool trayDisabled = false; // installateur : pas d'icône près de l'horloge

static void tray_add() {
  if (trayDisabled) return;
  memset(&nid, 0, sizeof(nid));
  nid.cbSize = sizeof(nid);
  nid.hWnd = H;
  nid.uID = 1;
  nid.uFlags = NIF_ICON | NIF_MESSAGE | NIF_TIP;
  nid.uCallbackMessage = WM_NOXTRAY;
  nid.hIcon = trayIcon;
  wcsncpy(nid.szTip, L"Nox Launcher", 127);
  Shell_NotifyIconW(NIM_ADD, &nid);
}

static void tray_balloon(const wchar_t *title, const wchar_t *text) {
  nid.uFlags = NIF_INFO;
  wcsncpy(nid.szInfoTitle, title, 63);
  wcsncpy(nid.szInfo, text, 255);
  nid.dwInfoFlags = NIIF_USER | NIIF_LARGE_ICON;
  Shell_NotifyIconW(NIM_MODIFY, &nid);
  nid.uFlags = NIF_ICON | NIF_MESSAGE | NIF_TIP;
}

static void win_show() {
  ShowWindow(H, SW_SHOW);
  if (IsIconic(H)) ShowWindow(H, SW_RESTORE);
  SetForegroundWindow(H);
}

static void tray_menu() {
  HMENU m = CreatePopupMenu();
  AppendMenuW(m, MF_STRING, 1, L"Ouvrir Nox Launcher");
  AppendMenuW(m, MF_SEPARATOR, 0, nullptr);
  AppendMenuW(m, MF_STRING, 2, L"Quitter");
  SetMenuDefaultItem(m, 1, FALSE);
  POINT p;
  GetCursorPos(&p);
  SetForegroundWindow(H);
  int c = TrackPopupMenu(m, TPM_RETURNCMD | TPM_RIGHTBUTTON | TPM_BOTTOMALIGN, p.x, p.y, 0, H, nullptr);
  PostMessageW(H, WM_NULL, 0, 0);
  DestroyMenu(m);
  if (c == 1) win_show();
  if (c == 2) {
    quitting = true;
    PostMessageW(H, WM_CLOSE, 0, 0);
  }
}

static LRESULT CALLBACK nox_sub(HWND h, UINT m, WPARAM wp, LPARAM lp, UINT_PTR, DWORD_PTR) {
  switch (m) {
  case WM_NCCALCSIZE:
    if (wp) return 0; // toute la fenêtre devient zone cliente
    break;
  case WM_NCACTIVATE:
    return DefWindowProcW(h, m, wp, -1); // pas de cadre repeint
  case WM_NCPAINT:
    return 0;
  case WM_CLOSE:
    if (trayOnClose && !quitting) {
      ShowWindow(h, SW_HIDE);
      if (!hintShown) {
        hintShown = true;
        tray_balloon(L"Nox Launcher continue en arrière-plan",
                     L"Retrouve-le à côté de l'horloge. Clic droit pour quitter.");
      }
      return 0;
    }
    break;
  case WM_DESTROY:
    Shell_NotifyIconW(NIM_DELETE, &nid);
    break;
  case WM_NOXQUIT:
    quitting = true;
    PostMessageW(h, WM_CLOSE, 0, 0);
    return 0;
  case WM_NOXHIDE: // jeu lancé : Nox se range près de l'horloge
    ShowWindow(h, SW_HIDE);
    return 0;
  case WM_NOXTRAY:
    switch (LOWORD(lp)) {
    case WM_LBUTTONUP:
    case WM_LBUTTONDBLCLK:
    case NIN_BALLOONUSERCLICK:
      win_show();
      return 0;
    case WM_RBUTTONUP:
    case WM_CONTEXTMENU:
      tray_menu();
      return 0;
    }
    return 0;
  case WM_NCHITTEST: {
    LRESULT r = DefSubclassProc(h, m, wp, lp);
    return r == HTNOWHERE ? HTCLIENT : r;
  }
  }
  if (m == WM_TASKBARCREATED && WM_TASKBARCREATED) tray_add(); // l'Explorateur a redémarré
  return DefSubclassProc(h, m, wp, lp);
}

static void nox_win(const char *id, const char *req, void *) {
  if (strstr(req, "\"drag\"")) {
    ReleaseCapture();
    SendMessageW(H, WM_NCLBUTTONDOWN, HTCAPTION, 0);
  } else if (strstr(req, "\"min\"")) {
    ShowWindow(H, SW_MINIMIZE);
  } else if (strstr(req, "\"close\"")) {
    PostMessageW(H, WM_CLOSE, 0, 0); // rangé dans la zone de notification
  } else if (strstr(req, "\"quit\"")) {
    quitting = true;
    PostMessageW(H, WM_CLOSE, 0, 0);
  }
  webview_return(W, id, 0, "true");
}

static int PW = 1280, PH = 800;

static void nox_place(int w, int h) {
  UINT dpi = 96;
  HMODULE u = GetModuleHandleW(L"user32.dll");
  typedef UINT(WINAPI * GetDpiForWindowFn)(HWND);
  auto gdfw = (GetDpiForWindowFn)GetProcAddress(u, "GetDpiForWindow");
  POINT pt;
  GetCursorPos(&pt);
  HMONITOR mon = MonitorFromPoint(pt, MONITOR_DEFAULTTOPRIMARY);
  MONITORINFO mi = {sizeof(mi)};
  GetMonitorInfoW(mon, &mi);
  if (gdfw) dpi = gdfw(H);
  RECT a = mi.rcWork;
  int aw = a.right - a.left, ah = a.bottom - a.top;
  int pw = MulDiv(w, dpi, 96), ph = MulDiv(h, dpi, 96);
  // Taille confortable : la taille voulue, sans dépasser 94 % de l'écran,
  // et jamais moins de 70 % sur les grands écrans.
  int maxw = aw * 94 / 100, maxh = ah * 94 / 100;
  if (pw > maxw) pw = maxw;
  if (ph > maxh) ph = maxh;
  SetWindowPos(H, nullptr, a.left + (aw - pw) / 2, a.top + (ah - ph) / 2, pw, ph,
               SWP_FRAMECHANGED | SWP_NOZORDER | SWP_NOACTIVATE);
}

extern "C" int nox_run(const char *url, const char *title, int w, int h) {
  SetEnvironmentVariableW(L"WEBVIEW2_DEFAULT_BACKGROUND_COLOR", L"FF07070D");
  W = webview_create(0, nullptr);
  if (!W) return 1;
  H = (HWND)webview_get_window(W);
  if (!H) return 1;
  ShowWindow(H, SW_HIDE);
  webview_set_title(W, title);

  LONG_PTR st = WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_CLIPCHILDREN;
  SetWindowLongPtrW(H, GWL_STYLE, st);
  SetWindowSubclass(H, nox_sub, 1, 0);

  // Ombre + coins arrondis (Windows 11) + thème sombre.
  MARGINS mg = {1, 1, 1, 1};
  DwmExtendFrameIntoClientArea(H, &mg);
  BOOL dark = TRUE;
  DwmSetWindowAttribute(H, 20, &dark, sizeof(dark)); // DWMWA_USE_IMMERSIVE_DARK_MODE
  int corner = 2;                                    // DWMWCP_ROUND
  DwmSetWindowAttribute(H, 33, &corner, sizeof(corner));
  COLORREF border = RGB(28, 26, 40);
  DwmSetWindowAttribute(H, 34, &border, sizeof(border)); // DWMWA_BORDER_COLOR

  // Icône de la fenêtre et de la barre des tâches (ressource 1 de l'exe).
  HICON big = (HICON)LoadImageW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(1), IMAGE_ICON,
                                GetSystemMetrics(SM_CXICON), GetSystemMetrics(SM_CYICON), 0);
  HICON small = (HICON)LoadImageW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(1), IMAGE_ICON,
                                  GetSystemMetrics(SM_CXSMICON), GetSystemMetrics(SM_CYSMICON), 0);
  if (big) SendMessageW(H, WM_SETICON, ICON_BIG, (LPARAM)big);
  if (small) SendMessageW(H, WM_SETICON, ICON_SMALL, (LPARAM)small);
  trayIcon = small ? small : LoadIcon(nullptr, IDI_APPLICATION);
  WM_TASKBARCREATED = RegisterWindowMessageW(L"TaskbarCreated");
  tray_add();

  PW = w;
  PH = h;
  webview_bind(W, "noxWin", nox_win, nullptr);
  webview_navigate(W, url);
  // webview applique sa taille par défaut (640×480) via sa file d'attente :
  // on fixe la nôtre, puis on replace la fenêtre après elle.
  webview_set_size(W, w, h, WEBVIEW_HINT_FIXED);
  if (startHidden) ShowWindow(H, SW_HIDE);
  nox_place(w, h);
  webview_dispatch(W, [](webview_t, void *) {
    LONG_PTR st = WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_CLIPCHILDREN;
    SetWindowLongPtrW(H, GWL_STYLE, st);
    nox_place(PW, PH);
    if (!startHidden) {
      ShowWindow(H, SW_SHOW);
      SetForegroundWindow(H);
    } else {
      ShowWindow(H, SW_HIDE);
    }
  }, nullptr);
  webview_run(W);
  webview_destroy(W);
  W = nullptr;
  H = nullptr;
  return 0;
}

extern "C" void nox_close(void) {
  quitting = true;
  if (H) PostMessageW(H, WM_CLOSE, 0, 0);
}

extern "C" void nox_hide(void) {
  if (H) PostMessageW(H, WM_NOXHIDE, 0, 0);
}

extern "C" void nox_start_hidden(int on) { startHidden = on != 0; }

extern "C" void nox_set_tray(int on) {
  if (on < 0) {
    trayDisabled = true;
    trayOnClose = false;
    return;
  }
  trayOnClose = on != 0;
}

static std::wstring widen(const char *s) {
  int n = MultiByteToWideChar(CP_UTF8, 0, s, -1, nullptr, 0);
  std::wstring w(n > 0 ? n - 1 : 0, L'\0');
  if (n > 1) MultiByteToWideChar(CP_UTF8, 0, s, -1, &w[0], n);
  return w;
}

struct NoxNote { std::wstring title, text; };

// Notification Windows depuis n'importe quel fil : exécutée sur le fil de la fenêtre.
extern "C" void nox_notify(const char *title, const char *text) {
  if (!W) return;
  auto *n = new NoxNote{widen(title), widen(text)};
  webview_dispatch(W, [](webview_t, void *arg) {
    auto *n = (NoxNote *)arg;
    tray_balloon(n->title.c_str(), n->text.c_str());
    delete n;
  }, n);
}

// ---- Boîtes « Ouvrir », raccourcis : les API de Windows, sans script ----
#include <shobjidl.h>
#include <shlobj.h>
#include <knownfolders.h>
#include <vector>

static std::string narrow(const wchar_t *w) {
  int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, nullptr, 0, nullptr, nullptr);
  std::string s(n > 0 ? n - 1 : 0, '\0');
  if (n > 1) WideCharToMultiByte(CP_UTF8, 0, w, -1, &s[0], n, nullptr, nullptr);
  return s;
}

// Choisir un fichier (folder = 0, filter = « Nom|*.exe;*.x|Nom2|*.y ») ou un dossier (folder = 1).
// Écrit le chemin choisi (UTF-8) dans out ; renvoie 1 si choisi, 0 si annulé, -1 en cas d'erreur.
extern "C" int nox_pick(int folder, const char *title, const char *filter, const char *start, char *out, int outlen) {
  HRESULT init = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
  int ret = -1;
  IFileOpenDialog *d = nullptr;
  if (SUCCEEDED(CoCreateInstance(CLSID_FileOpenDialog, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&d)))) {
    DWORD opts = 0;
    d->GetOptions(&opts);
    d->SetOptions(opts | FOS_FORCEFILESYSTEM | FOS_PATHMUSTEXIST | (folder ? FOS_PICKFOLDERS : FOS_FILEMUSTEXIST));
    std::wstring t = widen(title ? title : "");
    if (!t.empty()) d->SetTitle(t.c_str());
    std::vector<std::wstring> parts;
    if (!folder && filter && *filter) {
      std::wstring f = widen(filter), cur;
      for (wchar_t c : f) { if (c == L'|') { parts.push_back(cur); cur.clear(); } else cur += c; }
      parts.push_back(cur);
    }
    std::vector<COMDLG_FILTERSPEC> specs;
    for (size_t i = 0; i + 1 < parts.size(); i += 2) specs.push_back({parts[i].c_str(), parts[i + 1].c_str()});
    if (!specs.empty()) d->SetFileTypes((UINT)specs.size(), specs.data());
    if (start && *start) {
      IShellItem *si = nullptr;
      std::wstring s = widen(start);
      if (SUCCEEDED(SHCreateItemFromParsingName(s.c_str(), nullptr, IID_PPV_ARGS(&si)))) { d->SetFolder(si); si->Release(); }
    }
    HWND owner = (H && IsWindow(H) && IsWindowVisible(H)) ? H : GetForegroundWindow();
    HRESULT hr = d->Show(owner);
    if (hr == HRESULT_FROM_WIN32(ERROR_CANCELLED)) ret = 0;
    else if (SUCCEEDED(hr)) {
      IShellItem *r = nullptr;
      if (SUCCEEDED(d->GetResult(&r))) {
        PWSTR p = nullptr;
        if (SUCCEEDED(r->GetDisplayName(SIGDN_FILESYSPATH, &p))) {
          std::string s = narrow(p);
          if ((int)s.size() < outlen) { memcpy(out, s.c_str(), s.size() + 1); ret = 1; }
          CoTaskMemFree(p);
        }
        r->Release();
      }
    }
    d->Release();
  }
  if (SUCCEEDED(init)) CoUninitialize();
  return ret;
}

static bool known_folder(REFKNOWNFOLDERID id, std::wstring &out) {
  PWSTR p = nullptr;
  if (FAILED(SHGetKnownFolderPath(id, 0, nullptr, &p))) return false;
  out = p;
  CoTaskMemFree(p);
  return true;
}

static bool make_link(const std::wstring &lnk, const std::wstring &target, const std::wstring &dir, const std::wstring &desc) {
  IShellLinkW *l = nullptr;
  if (FAILED(CoCreateInstance(CLSID_ShellLink, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&l)))) return false;
  l->SetPath(target.c_str());
  l->SetWorkingDirectory(dir.c_str());
  l->SetIconLocation(target.c_str(), 0);
  l->SetDescription(desc.c_str());
  IPersistFile *f = nullptr;
  bool ok = false;
  if (SUCCEEDED(l->QueryInterface(IID_PPV_ARGS(&f)))) { ok = SUCCEEDED(f->Save(lnk.c_str(), TRUE)); f->Release(); }
  l->Release();
  return ok;
}

// Raccourcis « Nox Launcher » : menu Démarrer (toujours) et Bureau (si desktop).
// target vide : on les retire. Renvoie 0 si tout va bien.
extern "C" int nox_shortcuts(const char *target, int desktop) {
  HRESULT init = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
  int ret = 0;
  std::wstring programs, bureau;
  known_folder(FOLDERID_Programs, programs);
  known_folder(FOLDERID_Desktop, bureau);
  std::wstring t = widen(target ? target : "");
  std::wstring dir = t.substr(0, t.find_last_of(L"\\/") == std::wstring::npos ? 0 : t.find_last_of(L"\\/"));
  const std::wstring nom = L"\\Nox Launcher.lnk";
  if (t.empty()) {
    if (!programs.empty()) DeleteFileW((programs + nom).c_str());
    if (!bureau.empty()) DeleteFileW((bureau + nom).c_str());
  } else {
    if (programs.empty() || !make_link(programs + nom, t, dir, L"Nox Launcher, Absalom Studio")) ret = -1;
    if (desktop) { if (bureau.empty() || !make_link(bureau + nom, t, dir, L"Nox Launcher, Absalom Studio")) ret = -1; }
    else if (!bureau.empty()) DeleteFileW((bureau + nom).c_str());
  }
  if (SUCCEEDED(init)) CoUninitialize();
  return ret;
}
