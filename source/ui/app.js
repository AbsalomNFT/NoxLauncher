(function () {
  'use strict';
  const token = location.hash.slice(1);
  const $ = (s, r = document) => r.querySelector(s);
  const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const native = typeof window.noxWin === 'function';
  if (native) document.body.classList.add('native');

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

  // Battement de cœur (utile seulement en mode de secours Edge).
  if (!native) {
    setInterval(() => call('ping').catch(() => {}), 2000);
    call('ping').catch(() => {});
    addEventListener('pagehide', () => navigator.sendBeacon('/api/bye', new Blob([token], { type: 'text/plain' })));
  }

  // ---------- Barre de titre ----------
  document.addEventListener('mousedown', e => {
    if (!native || e.button !== 0) return;
    if (e.target.closest('[data-drag]') && !e.target.closest('button')) { e.preventDefault(); window.noxWin('drag'); }
  });
  $('#win-min').onclick = () => native && window.noxWin('min');
  $('#win-close').onclick = () => native ? window.noxWin('close') : call('quit');

  const ICON = {
    ok: '<svg viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-7" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    miss: '<svg viewBox="0 0 16 16"><path d="M8 4v5M8 11.6v.1" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
    soon: '<svg viewBox="0 0 16 16"><circle cx="8" cy="8" r="4.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M8 5.6V8l1.6 1" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
    folder: '<svg viewBox="0 0 16 16"><path d="M2 4.5h4l1.4 1.5H14v6.5H2Z" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"/></svg>',
    play: '<svg viewBox="0 0 16 16"><path d="M4.5 2.8v10.4L13 8Z" fill="currentColor"/></svg>',
    discord: '<svg viewBox="0 0 16 16"><path d="M5 4.5C6 4 7 3.8 8 3.8s2 .2 3 .7c1.2 1.6 1.8 3.5 1.7 6.1-.9.7-1.8 1-2.6 1.2l-.6-1M5.9 10.8l-.6 1c-.8-.2-1.7-.5-2.6-1.2-.1-2.6.5-4.5 1.7-6.1" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/><circle cx="6.2" cy="8.3" r="1" fill="currentColor"/><circle cx="9.8" cy="8.3" r="1" fill="currentColor"/></svg>',
    web: '<svg viewBox="0 0 16 16"><circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" stroke-width="1.2"/><path d="M2.6 8h10.8M8 2.4c1.8 1.6 1.8 9.6 0 11.2M8 2.4c-1.8 1.6-1.8 9.6 0 11.2" fill="none" stroke="currentColor" stroke-width="1.2"/></svg>',
  };
  const MONO = { hogwarts: 'HL', gta5: 'V', gta6: 'VI' };
  const PLATFORM = { hogwarts: 'Arcane MP', gta5: 'FiveM', gta6: 'à venir' };
  const SUB = { hogwarts: 'Le monde des sorciers, à plusieurs.', gta5: 'Los Santos, en roleplay.', gta6: 'Leonida vous attend, bientôt.' };
  // Décors : images des jeux, ou fond perso (dossier « fonds » à côté de l'exe).
  const custom = {};
  function probeCustom(ids) {
    const names = ids.flatMap(id => [id, 'logo-' + id]);
    return Promise.all(names.map(id => new Promise(res => {
      const im = new Image();
      im.onload = () => { custom[id] = '/custom-bg/' + id; res(); };
      im.onerror = () => res();
      im.src = '/custom-bg/' + id;
    })));
  }
  const LOGOS = { hogwarts: 'bg/logo-hogwarts.png', gta5: 'bg/logo-gta5.png', gta6: 'bg/logo-gta6.png' };
  function sceneHTML(id) {
    if (custom[id]) return `<div class="bgimg kb" data-d="6" style="background-image:url('${custom[id]}')"></div>`;
    if (id === 'gta5') return `<div class="bgimg blur" data-d="4" style="background-image:url('bg/gta5.jpg')"></div>
      <div class="bgimg gta5-right" data-d="10" style="background-image:url('bg/gta5.jpg')"></div>`;
    if (['hogwarts', 'gta5', 'gta6'].includes(id)) return `<div class="bgimg kb ${id}" data-d="8" style="background-image:url('bg/${id}.jpg')"></div>`;
    return '<div class="amb"></div>';
  }

  let state = null, current = null, artFlip = false;

  function toast(msg, err) {
    const t = document.createElement('div');
    t.className = 'toast' + (err ? ' err' : '');
    t.textContent = msg;
    $('#toasts').appendChild(t);
    setTimeout(() => { t.style.transition = '.3s'; t.style.opacity = '0'; }, err ? 6000 : 3200);
    setTimeout(() => t.remove(), err ? 6400 : 3600);
  }

  function ago(ts) {
    if (!ts) return '';
    const s = Date.now() / 1000 - ts;
    if (s < 3600) return 'il y a quelques minutes';
    if (s < 86400) return `il y a ${Math.round(s / 3600)} h`;
    const d = Math.round(s / 86400);
    return d === 1 ? 'hier' : `il y a ${d} jours`;
  }

  // ---------- Rail ----------
  function renderRail() {
    $('#games').innerHTML = state.games.map(g => {
      const pip = g.soon ? 'soon' : (g.ready ? 'ok' : 'miss');
      const tip = g.soon ? `${g.name} · bientôt` : g.ready ? `${g.name} · prêt` : `${g.name} · ${g.client.name} manquant`;
      return `<button class="game-btn${g.id === current ? ' on' : ''}" data-game="${g.id}" data-tip="${esc(tip)}">
        <i class="pip ${pip}"></i></button>`;
    }).join('');
  }

  // ---------- Jeu ----------
  function check(cls, icon, title, sub, acts, tipPath) {
    return `<div class="check ${cls}"><i class="ico">${ICON[icon]}</i><div class="txt"><b>${title}</b><small${tipPath ? ` title="${esc(tipPath)}"` : ''}><bdi>${sub}</bdi></small></div>${acts ? `<div class="acts">${acts}</div>` : ''}</div>`;
  }
  const folderBtn = p => `<button class="mini icon" data-act="folder" data-path="${esc(p)}" data-tip="Ouvrir le dossier">${ICON.folder}</button>`;

  function checksHTML(g) {
    let a, b;
    if (g.soon) {
      a = check('soon', 'soon', esc(g.short), 'Pas encore sorti sur PC');
      b = check('soon', 'soon', `${esc(g.client.name)} ?`, 'Plateforme pas encore annoncée');
      return a + b;
    }
    if (g.game.found) a = check('', 'ok', `${esc(g.short)} <span style="color:var(--muted);font-weight:500">· ${esc(g.game.source)}</span>`, esc(g.game.path), folderBtn(g.game.path), g.game.path);
    else if (g.client.found) a = check('soft', 'miss', `${esc(g.short)} non détecté`, `${esc(g.client.name)} le cherchera lui-même`, `<button class="mini" data-act="locate" data-kind="game">Localiser</button>`);
    else a = check('miss', 'miss', `${esc(g.short)} non détecté`, 'Installé ailleurs ? Indique où.', `<button class="mini" data-act="locate" data-kind="game">Localiser</button>`);
    const c = g.client;
    const up = clientUpd[g.id];
    if (c.found && up && up.update) b = check('soft', 'ok', `${esc(c.name)} <span style="color:var(--accent);font-weight:600">· mise à jour ${esc(up.latest)} disponible</span>`,
      `Elle s'installera toute seule en cliquant sur Jouer${c.version ? ' · installée : v' + esc(c.version) : ''}`,
      `<button class="mini" data-act="url" data-url="${esc(up.url)}">Nouveautés</button>${folderBtn(c.path)}`, c.path);
    else if (c.found) b = check('', 'ok', `${esc(c.name)} <span style="color:var(--muted);font-weight:500">· ${c.version ? 'v' + esc(c.version) + ' · ' : ''}${up && up.latest ? 'à jour' : 'prêt'}</span>`, esc(c.path), folderBtn(c.path), c.path)
      .replace('<div class="check ', `<div data-tip="${esc(c.name)} se met à jour tout seul à chaque lancement par Nox" class="check `);
    else b = check('miss', 'miss', `${esc(c.name)} introuvable`, 'Nécessaire pour rejoindre les serveurs',
      `${c.installUrl ? `<button class="mini accent" data-act="url" data-url="${esc(c.installUrl)}">Installer</button>` : ''}<button class="mini" data-act="locate" data-kind="client">Localiser</button>`);
    return a + b;
  }

  // Mises à jour du client (Arcane MP) : vérifiées au démarrage puis toutes les 30 min.
  const clientUpd = {};
  const updToasted = {};
  async function checkClientUpdates() {
    if (!state) return;
    await Promise.all(state.games.filter(g => !g.soon && g.client.found).map(async g => {
      try { clientUpd[g.id] = await call('client-update', { game: g.id }); } catch (e) { return; }
      const u = clientUpd[g.id];
      if (u.update && !updToasted[g.id] && g.id === current) {
        updToasted[g.id] = true;
        toast(`${g.client.name} ${u.latest} est sorti. La mise à jour s'installera toute seule en cliquant sur Jouer.`);
      }
    }));
    renderGame(false);
  }

  // État en direct des serveurs (le launcher tente une connexion au port du jeu).
  const online = {};
  async function checkOnline() {
    if (!state) return;
    const list = [];
    for (const g of state.games) for (const s of g.servers || []) {
      if (!g.soon && (s.status || 'open') === 'open' && s.address) list.push(s);
    }
    await Promise.all(list.map(async s => {
      try { online[s.id] = !!(await call('online', { server: s.id })).online; } catch (e) { return; }
      document.querySelectorAll(`[data-st="${CSS.escape(s.id)}"]`).forEach(el => {
        el.textContent = online[s.id] ? 'En ligne' : 'Hors ligne';
        el.classList.toggle('offline', !online[s.id]);
      });
    }));
  }

  function serverHTML(s, g, i, compact) {
    const status = g.soon ? 'soon' : (s.status || 'open');
    let label = { open: 'Ouvert', soon: 'Bientôt', maintenance: 'Maintenance', closed: 'Fermé' }[status] || status;
    let stCls = status;
    if (status === 'open' && online[s.id] === true) label = 'En ligne';
    if (status === 'open' && online[s.id] === false) { label = 'Hors ligne'; stCls = 'open offline'; }
    const initial = (s.name || '?').replace(/[^A-Za-zÀ-ÿ]/g, '').charAt(0).toUpperCase();
    let btn;
    if (status !== 'open') btn = `<button class="play" disabled>${status === 'soon' ? 'BIENTÔT' : 'FERMÉ'}</button>`;
    else if (!g.client.found) btn = `<button class="play alt" data-act="url" data-url="${esc(g.client.installUrl)}">Installer ${esc(g.client.name)}</button>`;
    else btn = `<button class="play" data-act="play" data-server="${esc(s.id)}">${ICON.play}JOUER</button>`;
    const links = [
      s.discord ? `<button class="lnk" data-act="url" data-url="${esc(s.discord)}">${ICON.discord}Discord</button>` : '',
      s.website ? `<button class="lnk" data-act="url" data-url="${esc(s.website)}">${ICON.web}Site</button>` : '',
    ].join('');
    const last = (state.settings.played || {})[s.id];
    const logo = s.logo ? esc(s.logo) : '';
    const sub = status === 'open' ? `<small class="sub">${last ? 'Dernière visite ' + ago(last) : 'Première visite'}</small>` : '';
    return `<article class="srv${compact ? ' compact' : ''}${logo ? ' has-logo' : ''}" style="animation-delay:${0.08 * i}s">
      ${logo ? `<div class="srv-aura" style="background-image:url('${logo}')"></div>` : ''}
      <div class="srv-logo">${logo ? `<img src="${logo}" alt="">` : `<span>${esc(initial)}</span>`}</div>
      <div class="info">
        <div class="kicker"><span class="st ${stCls}" data-st="${esc(s.id)}">${esc(label)}</span>${(s.tags || []).map(t => `<i></i>${esc(t)}`).join('')}</div>
        <h3>${esc(s.name)}</h3>
        ${s.tagline ? `<div class="tagline">${esc(s.tagline)}</div>` : ''}
        ${s.description ? `<p>${esc(s.description)}</p>` : ''}
        ${links ? `<div class="links">${links}</div>` : ''}
      </div>
      <div class="side">${btn}${sub}</div>
    </article>`;
  }

  function titleHTML(name) {
    return name.split(' ').map((w, i) => `<span class="w" style="animation-delay:${0.06 + i * 0.07}s">${esc(w)}</span>`).join(' ');
  }

  function renderGame(animate) {
    const g = state.games.find(x => x.id === current) || state.games[0];
    document.documentElement.dataset.game = g.id;
    const apply = () => {
      $('#g-eyebrow').innerHTML = `${esc(g.short)} <b>· ${esc(PLATFORM[g.id] || g.client.name)}</b>`;
      const logo = custom['logo-' + g.id] || LOGOS[g.id];
      $('#g-title').innerHTML = titleHTML(g.name);
      $('#g-title').classList.toggle('long', g.name.length > 17);
      $('#g-title').classList.toggle('sr', !!logo);
      $('#g-logo').innerHTML = logo ? `<img class="game-logo ${g.id}" src="${logo}" alt="${esc(g.name)}">` : '';
      $('#g-sub').textContent = SUB[g.id] || '';
      $('#checks').innerHTML = checksHTML(g);
      const list = g.servers.slice().sort((a, b) => (b.featured | 0) - (a.featured | 0));
      $('#srv-count').textContent = list.length > 1 ? `Serveurs · ${list.length}` : list.length ? 'Serveur' : 'Serveurs';
      $('#server-list').innerHTML = list.length
        ? list.map((s, i) => serverHTML(s, g, i, i > 0)).join('')
        : `<div class="empty"><svg class="empty-mark" viewBox="0 0 64 64"><use href="#nox-mark"/></svg><div><b>Aucun serveur pour l'instant</b>Les serveurs ${esc(g.short)} d'Absalom Studio apparaîtront ici.</div></div>`;
    };
    if (animate) {
      document.body.classList.add('swap');
      setTimeout(() => { apply(); document.body.classList.remove('swap'); }, 190);
    } else apply();
    setArt(g.id, animate);
  }

  function setArt(id, animate) {
    const a = $('#hero .scene.a'), b = $('#hero .scene.b');
    if (!animate) { a.innerHTML = sceneHTML(id); a.style.opacity = 1; b.style.opacity = 0; artFlip = false; parallax.bind(a); return; }
    const show = artFlip ? a : b, hide = artFlip ? b : a;
    show.innerHTML = sceneHTML(id);
    show.classList.add('out');
    requestAnimationFrame(() => { show.style.opacity = 1; show.classList.remove('out'); hide.style.opacity = 0; });
    artFlip = !artFlip;
    parallax.bind(show);
    setTimeout(() => { if (hide.style.opacity === '0') hide.innerHTML = ''; }, 1200);
  }

  function select(id) {
    if (id === current) return;
    current = id;
    renderRail();
    renderGame(true);
    call('settings', { lastGame: id }).catch(() => {});
  }

  // ---------- Parallaxe ----------
  const parallax = (() => {
    let layers = [], tx = 0, ty = 0, x = 0, y = 0;
    addEventListener('mousemove', e => { tx = e.clientX / innerWidth - 0.5; ty = e.clientY / innerHeight - 0.5; });
    document.addEventListener('mouseleave', () => { tx = 0; ty = 0; });
    (function loop() {
      x += (tx - x) * 0.06; y += (ty - y) * 0.06;
      for (const l of layers) l.el.style.transform = `translate(${(-x * l.d * 1.6).toFixed(2)}px, ${(-y * l.d * 0.8).toFixed(2)}px)`;
      requestAnimationFrame(loop);
    })();
    return { bind(root) { layers = [...root.querySelectorAll('[data-d]')].map(el => ({ el, d: +el.dataset.d })); } };
  })();

  // ---------- Réglages ----------
  function renderSettings() {
    $('#paths').innerHTML = state.games.map(g => {
      const row = (label, kind, f) => `<div class="prow"><label>${label}</label>
        <div style="min-width:0">${g.soon ? '<code class="soon">Pas encore disponible</code>' : f.found ? `<code title="${esc(f.path)}"><bdi>${esc(f.path)}</bdi></code><span class="src">${esc(f.source)}</span>` : '<code class="none">Non trouvé</code>'}</div>
        <div class="acts">${g.soon ? '' : `<button class="mini" data-act="locate" data-game="${g.id}" data-kind="${kind}">Changer</button>`}${f.source === 'Choisi à la main' ? `<button class="mini" data-act="forget" data-game="${g.id}" data-kind="${kind}" data-tip="Revenir à la détection automatique">Auto</button>` : ''}</div></div>`;
      return `<div class="pgame"><h4>${esc(g.name)}</h4>${row('Jeu', 'game', g.game)}${row(esc(g.client.name), 'client', g.client)}</div>`;
    }).join('');
    $('#close-on-launch').checked = !!state.settings.closeOnLaunch;
    $('#tray-on-close').checked = state.settings.trayOnClose !== false;
    $('#run-startup').checked = !!state.startup;
    $('#servers-file').textContent = state.serversFile;
    $('#about').innerHTML = `${esc(state.app)} ${esc(state.version)} · ${esc(state.studio)}<br>Tes réglages restent sur cet ordinateur.`;
  }

  // ---------- Actions ----------
  async function act(el) {
    const a = el.dataset.act;
    try {
      if (a === 'url') await call('open', { what: 'url', url: el.dataset.url });
      else if (a === 'folder') await call('open', { what: 'folder', path: el.dataset.path });
      else if (a === 'locate') {
        const r = await call('locate', { game: el.dataset.game || current, kind: el.dataset.kind });
        if (r.path) { state = r.state; refresh(); toast('Emplacement enregistré.'); }
      } else if (a === 'forget') {
        state = await call('forget', { game: el.dataset.game, kind: el.dataset.kind });
        refresh();
      } else if (a === 'play') {
        const g = state.games.find(x => x.id === current);
        const s = g.servers.find(x => x.id === el.dataset.server);
        document.querySelector('.launch-kicker').textContent = 'Connexion à';
        $('#launch-title').textContent = s.name;
        $('#launch-sub').textContent = 'Vérification du serveur…';
        $('#launch').hidden = false;
        const on = await call('online', { server: s.id });
        online[s.id] = !!on.online;
        if (!on.online) {
          $('#launch').hidden = true;
          renderGame(false);
          toast(`${s.name} est hors ligne pour le moment. Réessaie un peu plus tard.`, true);
          return;
        }
        const up = clientUpd[g.id];
        const opening = up && up.update ? `Ouverture de ${g.client.name}, qui va installer sa version ${up.latest}…` : `Ouverture de ${g.client.name}…`;
        $('#launch-sub').textContent = opening;
        // Arcane MP passe par Steam : on l'ouvre et on attend qu'il soit prêt.
        const st = await call('steam', { server: s.id });
        if (st.steam === 'starting') {
          $('#launch-sub').textContent = 'Ouverture de Steam… connecte-toi si Steam te le demande.';
          await call('steam/wait', {});
          $('#launch-sub').textContent = 'Steam est prêt. ' + opening;
        }
        const r = await call('play', { server: s.id });
        if (up && up.update) up.update = false;
        state.settings.played = Object.assign({}, state.settings.played, { [s.id]: Math.floor(Date.now() / 1000) });
        $('#launch-sub').textContent = r.close ? (native ? 'Bon jeu ! Nox se range près de l\'horloge.' : 'Bon jeu ! Nox s\'éteint.') : 'Bon jeu !';
        setTimeout(() => { $('#launch').hidden = true; renderGame(false); }, 3500);
      }
    } catch (e) {
      $('#launch').hidden = true;
      toast(e.message, true);
    }
  }

  function refresh() {
    renderRail();
    renderGame(false);
    renderSettings();
    $('#foot-left').textContent = `© ${new Date().getFullYear()} ${state.studio}`;
    $('#foot-right').textContent = `${state.app} · v${state.version}`;
  }

  document.addEventListener('click', e => {
    const gb = e.target.closest('.game-btn');
    if (gb) return select(gb.dataset.game);
    const el = e.target.closest('[data-act]');
    if (el) return act(el);
    if (e.target.closest('[data-close]')) $('#drawer').hidden = true;
  });
  $('#open-settings').onclick = () => { renderSettings(); $('#drawer').hidden = !$('#drawer').hidden; };
  $('#close-on-launch').onchange = e => call('settings', { closeOnLaunch: e.target.checked }).then(s => { state.settings = s; });
  $('#tray-on-close').onchange = e => call('settings', { trayOnClose: e.target.checked }).then(s => { state.settings = s; });
  $('#run-startup').onchange = e => call('settings', { startup: e.target.checked }).then(() => { state.startup = e.target.checked; toast(e.target.checked ? 'Nox se lancera avec Windows.' : 'Nox ne se lancera plus avec Windows.'); });
  $('#quit-now').onclick = () => native ? window.noxWin('quit') : call('quit');
  $('#edit-servers').onclick = () => call('open', { what: 'servers' });
  $('#rescan').onclick = async () => {
    const b = $('#rescan'); b.classList.add('spin');
    try { state = await call('rescan'); refresh(); toast('Analyse terminée.'); } catch (e) { toast(e.message, true); }
    b.classList.remove('spin');
  };
  addEventListener('keydown', e => {
    if (e.key === 'Escape') $('#drawer').hidden = true;
    if (e.key === 'F5' || (e.ctrlKey && e.key.toLowerCase() === 'r')) { e.preventDefault(); $('#rescan').click(); }
    if (e.ctrlKey && ['p', 'f', 'g', 'u', 's'].includes(e.key.toLowerCase())) e.preventDefault();
  });
  addEventListener('contextmenu', e => e.preventDefault());
  addEventListener('wheel', e => { if (e.ctrlKey) e.preventDefault(); }, { passive: false });

  // Infobulles
  let tip;
  document.addEventListener('mouseover', e => {
    const t = e.target.closest('[data-tip]');
    if (!t) { tip && tip.remove(); tip = null; return; }
    if (!tip) { tip = document.createElement('div'); tip.className = 'tip'; document.body.appendChild(tip); }
    tip.textContent = t.dataset.tip;
    const r = t.getBoundingClientRect();
    if (t.closest('#rail')) { tip.style.left = (r.right + 14) + 'px'; tip.style.top = (r.top + r.height / 2 - tip.offsetHeight / 2) + 'px'; }
    else { tip.style.left = Math.min(innerWidth - tip.offsetWidth - 8, r.left + r.width / 2 - tip.offsetWidth / 2) + 'px'; tip.style.top = (r.bottom + 8) + 'px'; }
  });

  // ---------- Mises à jour ----------
  let updTimer;
  async function pollUpdate(check) {
    clearTimeout(updTimer);
    let r;
    try { r = await call('update', check ? { check: true } : {}); } catch (e) { updTimer = setTimeout(pollUpdate, 60000); return; }
    const u = r.update, b = $('#upd');
    $('#ver').textContent = r.current;
    const st = $('#upd-status');
    b.classList.toggle('ready', u.state === 'ready');
    if (u.state === 'downloading') {
      b.hidden = false; b.style.setProperty('--p', Math.round((u.progress || 0) * 100) + '%');
      b.querySelector('span').textContent = `Mise à jour ${u.version} · ${Math.round((u.progress || 0) * 100)} %`;
      b.dataset.tip = 'Téléchargement en arrière-plan';
      st.textContent = `Téléchargement de la version ${u.version}…`;
    } else if (u.state === 'ready') {
      b.hidden = false; b.style.setProperty('--p', '0%');
      b.querySelector('span').textContent = `Redémarrer · v${u.version}`;
      b.dataset.tip = 'Installer la nouvelle version maintenant';
      st.textContent = `Version ${u.version} prête : elle s'installera au prochain lancement.`;
    } else {
      b.hidden = true;
      st.textContent = u.state === 'checking' ? 'Recherche de mises à jour…'
        : u.state === 'error' ? `Vérification impossible (${u.error}).`
        : u.state === 'uptodate' ? 'Nox est à jour.' : 'Les mises à jour s\'installent toutes seules.';
    }
    updTimer = setTimeout(pollUpdate, (u.state === 'checking' || u.state === 'downloading') ? 1500 : 60000);
  }
  $('#upd').onclick = async () => {
    if (!$('#upd').classList.contains('ready')) return;
    try {
      $('#launch-title').textContent = 'Mise à jour';
      $('#launch-sub').textContent = 'Nox redémarre…';
      document.querySelector('.launch-kicker').textContent = 'Nouvelle version';
      $('#launch').hidden = false;
      await call('update/apply');
    } catch (e) { $('#launch').hidden = true; toast(e.message, true); }
  };
  // Recherche manuelle : on attend la réponse de GitHub et on la dit clairement.
  async function checkNow() {
    const btn = $('#check-upd');
    if (btn.classList.contains('busy')) return;
    btn.classList.add('busy');
    try {
      let r = await call('update', { check: true });
      for (let i = 0; i < 40 && r.update.state === 'checking'; i++) {
        await new Promise(res => setTimeout(res, 300));
        r = await call('update');
      }
      const u = r.update;
      if (u.state === 'uptodate') toast(`Nox est à jour (v${r.current}).`);
      else if (u.state === 'downloading') toast(`Mise à jour ${u.version} trouvée : téléchargement en cours…`);
      else if (u.state === 'ready') toast(`La version ${u.version} est prête : clique sur « Redémarrer » en haut.`);
      else if (u.state === 'error') toast(`Impossible de vérifier : ${u.error}.`, true);
      pollUpdate(false);
    } catch (e) { toast(e.message, true); }
    btn.classList.remove('busy');
  }
  $('#check-upd').onclick = checkNow;
  $('#upd-check').onclick = checkNow;

  // ---------- Démarrage ----------
  (async function boot() {
    const t0 = Date.now();
    try {
      state = await call('state');
    } catch (e) {
      $('#app').classList.add('ready');
      toast('Le launcher ne répond pas. Relance Nox.', true);
      return;
    }
    await probeCustom(state.games.map(g => g.id));
    current = (state.settings.lastGame && state.games.some(g => g.id === state.settings.lastGame)) ? state.settings.lastGame : state.games[0].id;
    await new Promise(r => setTimeout(r, Math.max(0, 1100 - (Date.now() - t0))));
    refresh();
    checkOnline();
    setInterval(checkOnline, 30000);
    checkClientUpdates();
    setInterval(checkClientUpdates, 30 * 60000);
    pollUpdate(false);
    $('#app').classList.add('ready');
    $('#app').classList.remove('booting');
  })();
})();
