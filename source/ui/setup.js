(function () {
  'use strict';
  const token = location.hash.slice(1);
  const $ = s => document.querySelector(s);
  const native = typeof window.noxWin === 'function';

  async function call(path, body) {
    const r = await fetch('/api/' + path, {
      method: 'POST',
      headers: { 'X-Nox': token, 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {}),
    });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || 'Erreur inattendue.');
    return j;
  }

  function show(id) {
    document.querySelectorAll('.step').forEach(s => s.classList.toggle('on', s.id === id));
  }

  // Fenêtre : déplacement, réduction, fermeture
  document.addEventListener('mousedown', e => {
    if (native && e.button === 0 && e.target.closest('[data-drag]') && !e.target.closest('button')) { e.preventDefault(); window.noxWin('drag'); }
  });
  $('#w-min').onclick = () => native && window.noxWin('min');
  const close = () => native ? window.noxWin('quit') : window.close();
  $('#w-close').onclick = close;
  $('#b-close').onclick = close;
  addEventListener('contextmenu', e => e.preventDefault());
  addEventListener('keydown', e => { if (e.key === 'F5' || (e.ctrlKey && 'rpfu'.includes(e.key.toLowerCase()))) e.preventDefault(); });
  $('#year').textContent = new Date().getFullYear();

  function cmpVer(a, b) {
    const p = v => String(v || '').replace(/^v/, '').split(/[.-]/).slice(0, 3).map(n => parseInt(n, 10) || 0);
    const x = p(a), y = p(b);
    for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i];
    return 0;
  }

  let info = null;
  let chosenDir = '';
  function setDir(dir) {
    chosenDir = dir || '';
    $('#dir').textContent = chosenDir || '—';
    $('#dir').title = chosenDir;
  }
  // « Changer » : la boîte « Choisir un dossier » de Windows. Nox s'installe dans
  // son propre sous-dossier « Nox Launcher » à l'endroit choisi.
  $('#b-pick').onclick = async () => {
    const btn = $('#b-pick');
    btn.disabled = true;
    try {
      const r = await call('setup/pick', { dir: chosenDir });
      if (r.dir) setDir(r.dir);
    } catch (e) {
      $('#already').hidden = false;
      $('#already').textContent = e.message;
    } finally {
      btn.disabled = false;
    }
  };
  (async () => {
    try {
      info = await call('setup/info');
      $('#ver').textContent = 'v' + info.version;
      setDir(info.dir);
      $('#o-startup').checked = !!info.startup;
      if (info.installed) {
        const c = cmpVer(info.version, info.installed);
        $('#b-label').textContent = c > 0 ? 'Mettre à jour' : 'Réinstaller';
        $('#already').hidden = false;
        $('#already').textContent = c > 0
          ? `La version ${info.installed} est installée : elle sera remplacée par la ${info.version}.`
          : c < 0
            ? `Une version plus récente (${info.installed}) est déjà installée. Nox se met à jour tout seul : tu peux simplement le lancer.`
            : `Nox ${info.installed} est déjà installé sur cet ordinateur.`;
      }
    } catch (e) { /* l'écran reste utilisable */ }
  })();

  async function install() {
    show('s-progress');
    const items = [...document.querySelectorAll('.tasks li')];
    items.forEach(li => li.className = '');
    let k = 0;
    const tick = () => {
      if (k > 0) items[k - 1].className = 'ok';
      if (k < items.length) items[k].className = 'run';
      $('#meter').style.width = Math.min(92, (k / items.length) * 100 + 10) + '%';
      k++;
    };
    tick();
    const timer = setInterval(() => { if (k < items.length) tick(); }, 480);
    try {
      await call('setup/install', { dir: chosenDir, desktop: $('#o-desktop').checked, startup: $('#o-startup').checked });
      clearInterval(timer);
      while (k <= items.length) { tick(); await new Promise(r => setTimeout(r, 160)); }
      $('#meter').style.width = '100%';
      await new Promise(r => setTimeout(r, 350));
      $('#done-desk').hidden = !$('#o-desktop').checked;
      show('s-done');
    } catch (e) {
      clearInterval(timer);
      $('#err-msg').textContent = e.message;
      show('s-error');
    }
  }
  $('#b-install').onclick = install;
  $('#b-retry').onclick = () => show('s-welcome');
  $('#b-launch').onclick = async () => {
    try { await call('setup/launch'); } catch (e) { $('#err-msg').textContent = e.message; show('s-error'); }
  };
})();
