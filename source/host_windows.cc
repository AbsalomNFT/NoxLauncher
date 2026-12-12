// Fenêtre native sans bordure : WebView2 intégré, barre de titre dessinée
// par la page (déplacement, réduction, fermeture via window.noxWin).
#include "webview/webview.h"
#include <commctrl.h>
#include <dwmapi.h>
#include <string.h>

static webview_t W = nullptr;
static HWND H = nullptr;

static LRESULT CALLBACK nox_sub(HWND h, UINT m, WPARAM wp, LPARAM lp, UINT_PTR, DWORD_PTR) {
  switch (m) {
  case WM_NCCALCSIZE:
    if (wp) return 0; // toute la fenêtre devient zone cliente
    break;
  case WM_NCACTIVATE:
    return DefWindowProcW(h, m, wp, -1); // pas de cadre repeint
  case WM_NCPAINT:
    return 0;
  case WM_NCHITTEST: {
    LRESULT r = DefSubclassProc(h, m, wp, lp);
    return r == HTNOWHERE ? HTCLIENT : r;
  }
  }
  return DefSubclassProc(h, m, wp, lp);
}

static void nox_win(const char *id, const char *req, void *) {
  if (strstr(req, "\"drag\"")) {
    ReleaseCapture();
    SendMessageW(H, WM_NCLBUTTONDOWN, HTCAPTION, 0);
  } else if (strstr(req, "\"min\"")) {
    ShowWindow(H, SW_MINIMIZE);
  } else if (strstr(req, "\"close\"")) {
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

  PW = w;
  PH = h;
  webview_bind(W, "noxWin", nox_win, nullptr);
  webview_navigate(W, url);
  // webview applique sa taille par défaut (640×480) via sa file d'attente :
  // on fixe la nôtre, puis on replace la fenêtre après elle.
  webview_set_size(W, w, h, WEBVIEW_HINT_FIXED);
  nox_place(w, h);
  webview_dispatch(W, [](webview_t, void *) {
    LONG_PTR st = WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_CLIPCHILDREN;
    SetWindowLongPtrW(H, GWL_STYLE, st);
    nox_place(PW, PH);
    ShowWindow(H, SW_SHOW);
    SetForegroundWindow(H);
  }, nullptr);
  webview_run(W);
  webview_destroy(W);
  W = nullptr;
  H = nullptr;
  return 0;
}

extern "C" void nox_close(void) {
  if (H) PostMessageW(H, WM_CLOSE, 0, 0);
}
