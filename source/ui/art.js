// Décors dessinés pour chaque jeu (SVG procédural en couches, aucune image
// externe). Chaque couche <g data-d="n"> bouge avec la souris (parallaxe).
(function () {
  function rng(seed) {
    let s = seed >>> 0;
    return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 4294967296);
  }
  const W = 1600, H = 900;
  const f = n => n.toFixed(1);

  function stars(r, n, maxY) {
    let o = '';
    for (let i = 0; i < n; i++) {
      const x = r() * W, y = Math.pow(r(), 1.5) * maxY, big = r() < 0.07;
      const s = big ? 1.5 + r() : r() * 0.9 + 0.3;
      o += `<circle class="tw" cx="${f(x)}" cy="${f(y)}" r="${s.toFixed(2)}" opacity="${(0.3 + r() * 0.7).toFixed(2)}" style="animation-delay:-${(r() * 6).toFixed(2)}s;animation-duration:${(3 + r() * 4).toFixed(1)}s"/>`;
      if (big && r() < 0.5) o += `<path d="M${f(x - 5)} ${f(y)}H${f(x + 5)}M${f(x)} ${f(y - 5)}V${f(y + 5)}" stroke="#fff" stroke-width=".5" opacity=".5"/>`;
    }
    return `<g fill="#fff">${o}</g>`;
  }

  function ridge(r, y0, amp, step, rough) {
    let d = `M-60 ${H} L-60 ${y0}`, y = y0;
    for (let x = -60; x <= W + 60 + step; x += step) {
      y += (r() - 0.5) * rough;
      y = Math.max(y0 - amp, Math.min(y0 + amp * 0.4, y));
      d += ` L${x} ${f(y)}`;
    }
    return d + ` L${W + 60} ${H} Z`;
  }

  function clouds(r, n, y0, y1, color, op) {
    let o = '';
    for (let i = 0; i < n; i++) {
      const cx = r() * W, cy = y0 + r() * (y1 - y0), rx = 140 + r() * 260, ry = 10 + r() * 22;
      const dur = 90 + r() * 120;
      o += `<g class="cloud" style="animation-duration:${dur.toFixed(0)}s;animation-delay:-${(r() * dur).toFixed(0)}s">
        <ellipse cx="${f(cx)}" cy="${f(cy)}" rx="${f(rx)}" ry="${f(ry)}"/><ellipse cx="${f(cx + rx * 0.35)}" cy="${f(cy - ry * 0.6)}" rx="${f(rx * 0.5)}" ry="${f(ry * 0.9)}"/></g>`;
    }
    return `<g fill="${color}" opacity="${op}" filter="url(#soft)">${o}</g>`;
  }

  // ---- Château sur sa falaise (silhouette gothique générique) ----
  function castle(r) {
    const base = 560;
    let body = '', lights = '';
    const win = (x, y, w, h) => {
      lights += `<rect class="win" x="${f(x)}" y="${f(y)}" width="${w}" height="${h}" rx="${w / 2}" style="animation-delay:-${(r() * 12).toFixed(1)}s;animation-duration:${(8 + r() * 8).toFixed(1)}s"/>`;
    };
    const tower = (x, w, h, roof) => {
      const top = base - h;
      body += `<rect x="${x}" y="${top}" width="${w}" height="${h + 40}"/>`;
      if (roof) {
        body += `<path d="M${x - 4} ${top} L${x + w / 2} ${top - roof} L${x + w + 4} ${top} Z"/>`;
        body += `<rect x="${x + w / 2 - 0.6}" y="${top - roof - 14}" width="1.2" height="14"/>`;
      } else {
        for (let c = x; c < x + w - 2; c += 7) body += `<rect x="${c}" y="${top - 6}" width="4" height="6"/>`;
      }
      const rows = Math.floor(h / 24);
      for (let i = 0; i < rows; i++) if (r() < 0.5) win(x + w / 2 - 1.6 + (r() - 0.5) * (w - 10), top + 14 + i * 24, 3.2, 6);
    };
    body += `<rect x="1010" y="${base - 70}" width="330" height="110"/>`;
    body += `<path d="M1010 ${base - 70} L1175 ${base - 118} L1340 ${base - 70} Z"/>`;
    for (let i = 0; i < 11; i++) win(1026 + i * 29, base - 54, 4, 11);
    body += `<rect x="1340" y="${base - 46}" width="150" height="90"/><rect x="900" y="${base - 40}" width="120" height="80"/>`;
    for (let i = 0; i < 5; i++) win(1352 + i * 26, base - 32, 3, 7);
    [[905, 26, 120, 70], [950, 18, 92, 0], [1040, 30, 190, 96], [1100, 20, 140, 60], [1188, 36, 240, 120],
     [1250, 22, 150, 64], [1305, 28, 175, 84], [1380, 20, 110, 52], [1440, 26, 140, 0], [1470, 16, 96, 46]]
      .forEach(t => tower(t[0], t[1], t[2], t[3]));
    body += `<path d="M760 ${base + 16} H905 V${base + 30} H760 Z"/>`;
    for (let x = 768; x < 900; x += 26) body += `<path d="M${x} ${base + 30} q13 18 26 0" fill="none" stroke="#04050b" stroke-width="4"/>`;
    return `<g fill="#04050b">${body}</g><g fill="#ffcf7a">${lights}</g><g fill="#ffb648" opacity=".35" filter="url(#soft)">${lights.replace(/class="win"/g, 'class="win glow"')}</g>`;
  }

  function hogwarts() {
    const r = rng(1892);
    return `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" xmlns="http://www.w3.org/2000/svg">
      <defs>
        <linearGradient id="h-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#04030b"/><stop offset=".42" stop-color="#0f1231"/><stop offset=".7" stop-color="#2a2752"/><stop offset="1" stop-color="#0b0b18"/>
        </linearGradient>
        <radialGradient id="h-halo" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#fff6df" stop-opacity=".5"/><stop offset=".22" stop-color="#cfc9ff" stop-opacity=".16"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient>
        <radialGradient id="h-moon" cx=".4" cy=".38" r=".7"><stop offset="0" stop-color="#fffaf0"/><stop offset=".7" stop-color="#efe6cc"/><stop offset="1" stop-color="#d9cfb2"/></radialGradient>
        <linearGradient id="h-lake" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1c1b3c"/><stop offset="1" stop-color="#05050c"/></linearGradient>
        <linearGradient id="h-mist" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#8f8cc0" stop-opacity="0"/><stop offset=".5" stop-color="#8f8cc0" stop-opacity=".18"/><stop offset="1" stop-color="#8f8cc0" stop-opacity="0"/></linearGradient>
        <filter id="soft" x="-20%" y="-50%" width="140%" height="200%"><feGaussianBlur stdDeviation="9"/></filter>
      </defs>
      <rect width="${W}" height="${H}" fill="url(#h-sky)"/>
      <g data-d="4">${stars(r, 300, 580)}
        <g class="shoot"><path d="M0 0 L-180 70" stroke="url(#h-halo)" stroke-width="2"/><path d="M0 0 L-120 47" stroke="#fff" stroke-width="1.2" stroke-linecap="round" opacity=".9"/></g>
      </g>
      <g data-d="7">
        <circle cx="1190" cy="190" r="280" fill="url(#h-halo)"/>
        <circle cx="1190" cy="190" r="56" fill="url(#h-moon)"/>
        <g fill="#cfc4a4" opacity=".45"><circle cx="1170" cy="176" r="10"/><circle cx="1205" cy="206" r="7"/><circle cx="1198" cy="168" r="4"/><circle cx="1176" cy="210" r="3.5"/></g>
      </g>
      <g data-d="10">${clouds(r, 6, 90, 360, '#3b3973', .32)}</g>
      <g data-d="14"><path d="${ridge(r, 515, 95, 40, 48)}" fill="#141634"/></g>
      <g data-d="20"><path d="${ridge(r, 585, 70, 32, 34)}" fill="#0c0d21"/></g>
      <g data-d="26">
        ${castle(r)}
        <path d="M820 ${H} L850 600 Q900 556 1000 596 L1580 598 L1640 ${H} Z" fill="#04050b"/>
      </g>
      <g data-d="30">
        <rect x="-60" y="636" width="${W + 120}" height="${H - 636}" fill="url(#h-lake)"/>
        <g class="ripple" fill="#f3ecd6"><rect x="1150" y="652" width="80" height="2" opacity=".55"/><rect x="1120" y="670" width="140" height="1.6" opacity=".35"/><rect x="1166" y="692" width="50" height="1.4" opacity=".3"/><rect x="1135" y="716" width="110" height="1.2" opacity=".18"/></g>
        <rect x="-60" y="600" width="${W + 120}" height="90" fill="url(#h-mist)" class="mist"/>
      </g>
      <g data-d="40"><path d="${ridge(r, 712, 34, 46, 20)}" fill="#030308"/></g>
    </svg>`;
  }

  // ---- Ville au coucher du soleil ----
  function skyline(r, y0, hmin, hmax, color, winColor, density) {
    let o = '', w = '';
    for (let x = -60; x < W + 60;) {
      const bw = 26 + r() * 58, bh = hmin + Math.pow(r(), 2) * (hmax - hmin);
      o += `<rect x="${x.toFixed(0)}" y="${(y0 - bh).toFixed(0)}" width="${bw.toFixed(0)}" height="${(bh + 400).toFixed(0)}"/>`;
      if (r() < 0.15) o += `<rect x="${(x + bw / 2 - 1).toFixed(0)}" y="${(y0 - bh - 30).toFixed(0)}" width="2" height="30"/>`;
      if (winColor) for (let wy = y0 - bh + 10; wy < y0 - 6; wy += 12) for (let wx = x + 6; wx < x + bw - 6; wx += 9) if (r() < density) w += `<rect x="${wx.toFixed(0)}" y="${wy.toFixed(0)}" width="3" height="4"/>`;
      x += bw + r() * 6;
    }
    return `<g fill="${color}">${o}</g>` + (winColor ? `<g fill="${winColor}" opacity=".75">${w}</g>` : '');
  }

  function palm(x, y, h, s, color, delay) {
    let o = `<path d="M${x} ${y} q${-12 * s} ${-h / 2} ${6 * s} ${-h}" stroke="${color}" stroke-width="${6 * s}" fill="none" stroke-linecap="round"/>`;
    const tx = x + 6 * s, ty = y - h;
    let fr = '';
    [[-70, 10], [-40, 2], [-10, -6], [20, -4], [55, 6], [85, 14], [130, 18], [-110, 20]].forEach(([a, d]) => {
      const rad = a * Math.PI / 180, L = 70 * s;
      const ex = tx + Math.cos(rad) * L, ey = ty + Math.sin(rad) * L * 0.4 + 30 * s + d * s;
      fr += `<path d="M${tx} ${ty} Q${f((tx + ex) / 2)} ${f(ty - 22 * s)} ${f(ex)} ${f(ey)}" stroke="${color}" stroke-width="${7 * s}" fill="none" stroke-linecap="round"/>`;
    });
    return o + `<g class="sway" style="transform-origin:${tx}px ${ty}px;animation-delay:-${delay}s">${fr}</g>`;
  }

  function road(y, color, n, seed) {
    const r = rng(seed);
    let o = `<rect x="-60" y="${y}" width="${W + 120}" height="3" fill="#000" opacity=".6"/>`;
    for (let i = 0; i < n; i++) {
      const dur = 7 + r() * 6, dir = r() < 0.5;
      o += `<rect class="car ${dir ? 'l' : 'r'}" y="${y + (dir ? 0 : 1.6)}" width="${10 + r() * 8}" height="1.4" rx=".7" fill="${dir ? '#fff2c8' : color}" style="animation-duration:${dur.toFixed(1)}s;animation-delay:-${(r() * dur).toFixed(1)}s"/>`;
    }
    return o;
  }

  function city(o) {
    const r = rng(o.seed), id = 'c' + o.seed;
    return `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" xmlns="http://www.w3.org/2000/svg">
      <defs>
        <linearGradient id="${id}s" x1="0" y1="0" x2="0" y2="1">${o.sky.map(c => `<stop offset="${c[0]}" stop-color="${c[1]}"/>`).join('')}</linearGradient>
        <radialGradient id="${id}g" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="${o.sun}" stop-opacity=".9"/><stop offset=".3" stop-color="${o.sun}" stop-opacity=".25"/><stop offset="1" stop-color="${o.sun}" stop-opacity="0"/></radialGradient>
        <linearGradient id="${id}w" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${o.water[0]}"/><stop offset="1" stop-color="${o.water[1]}"/></linearGradient>
        <filter id="soft" x="-20%" y="-50%" width="140%" height="200%"><feGaussianBlur stdDeviation="9"/></filter>
      </defs>
      <rect width="${W}" height="${H}" fill="url(#${id}s)"/>
      <g data-d="4">${stars(r, 70, 260)}</g>
      <g data-d="7">
        <circle cx="${o.sunX}" cy="520" r="340" fill="url(#${id}g)"/>
        <circle cx="${o.sunX}" cy="520" r="94" fill="${o.sun}" opacity=".95"/>
        ${[0, 1, 2, 3, 4].map(i => `<rect x="${o.sunX - 110}" y="${490 + i * 14}" width="220" height="${3 + i * 1.6}" fill="${o.sky[2][1]}" opacity=".9"/>`).join('')}
      </g>
      <g data-d="10">${clouds(r, 5, 160, 420, o.cloud, .5)}</g>
      <g data-d="14"><path d="${ridge(r, 520, 110, 50, 60)}" fill="${o.hill}" opacity=".9"/></g>
      <g data-d="20">${skyline(r, 600, 40, 260, o.far, null, 0)}</g>
      <g data-d="26">${skyline(r, 640, 30, 200, o.near, o.win, o.density)}${road(628, o.tail, 14, o.seed + 1)}</g>
      <g data-d="30">
        <rect x="-60" y="640" width="${W + 120}" height="${H - 640}" fill="url(#${id}w)"/>
        <g class="ripple" opacity=".55">${[0, 1, 2, 3, 4, 5].map(i => `<rect x="${o.sunX - 120 + i * 9}" y="${652 + i * 16}" width="${240 - i * 18}" height="2.4" fill="${o.sun}"/>`).join('')}</g>
      </g>
      ${o.palms ? `<g data-d="44">${palm(140, 930, 400, 1.25, '#05030a', 0) + palm(300, 930, 300, 0.9, '#05030a', 1.3) + palm(1470, 930, 430, 1.3, '#05030a', 2.1)}</g>` : ''}
    </svg>`;
  }

  const gta5 = () => city({
    seed: 5, sunX: 980, sun: '#ffb25c', hill: '#2a1730', far: '#2a1a35', near: '#120a18', win: '#ffd18a', density: 0.12, tail: '#ff5a4a', cloud: '#6b2f55',
    sky: [[0, '#0d0b1d'], [0.38, '#3a1f4a'], [0.62, '#c4566a'], [0.82, '#f39a5b'], [1, '#2c1424']],
    water: ['#341a32', '#0a060c'], palms: false,
  });
  const gta6 = () => city({
    seed: 6, sunX: 760, sun: '#ff7ab6', hill: '#2a0f3a', far: '#2a1146', near: '#12081e', win: '#7ef3ff', density: 0.1, tail: '#ff4f9a', cloud: '#5a1d6e',
    sky: [[0, '#08061a'], [0.35, '#2b0f4a'], [0.6, '#9c2a8a'], [0.8, '#ff6f91'], [1, '#1a0822']],
    water: ['#2a0f3a', '#06030c'], palms: true,
  });

  window.NoxArt = { hogwarts, gta5, gta6 };
})();
