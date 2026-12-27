/* Shared frame for the design drafts: draws the window's chrome (sidebar,
   rail or top tabs; Windows' buttons or macOS' traffic lights), the icons,
   the per-system wording, and a reviewer's bar to switch system, theme and
   navigation. Query: ?os=win|mac&theme=system|light|dark&nav=sidebar|rail|tabs */
(function () {
  const q = new URLSearchParams(location.search);
  const body = document.body;
  const os = body.dataset.osForce || q.get('os') || body.dataset.os || 'win';
  const mode = q.get('theme') || 'system';
  const theme = mode === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : mode;
  const shell = body.dataset.shell || 'main';          // main | setup | none
  const nav = shell === 'main' ? (q.get('nav') || body.dataset.nav || 'sidebar') : shell;
  const root = document.documentElement;
  root.classList.add('os-' + os, 'theme-' + theme, 'nav-' + nav);

  // Lucide line icons (ISC), 24-point grid.
  const I = {
    sidebar: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>',
    plus: '<path d="M5 12h14"/><path d="M12 5v14"/>',
    home: '<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
    moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
    auto: '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>',
    adjust: '<path d="M3 5h3m4 0h11M3 12h11m4 0h3M3 19h5m4 0h9"/><circle cx="8" cy="5" r="2"/><circle cx="16" cy="12" r="2"/><circle cx="10" cy="19" r="2"/>',
    gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
    folder: '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>',
    'folder-open': '<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>',
    cloud: '<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>',
    'cloud-off': '<path d="m2 2 20 20"/><path d="M5.782 5.782A7 7 0 0 0 9 19h8.5a4.5 4.5 0 0 0 1.307-.193"/><path d="M21.532 16.5A4.5 4.5 0 0 0 17.5 10h-1.79A7.008 7.008 0 0 0 10 5.07"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    'circle-check': '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
    circle: '<circle cx="12" cy="12" r="9" stroke-dasharray="3 3"/>',
    refresh: '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
    pause: '<rect x="14" y="4" width="4" height="16" rx="1"/><rect x="6" y="4" width="4" height="16" rx="1"/>',
    play: '<polygon points="6 3 20 12 6 21 6 3"/>',
    more: '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
    x: '<path d="M18 6 6 18"/><path d="m6 6 12 12"/>',
    'chevron-down': '<path d="m6 9 6 6 6-6"/>',
    'chevron-right': '<path d="m9 18 6-6-6-6"/>',
    globe: '<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>',
    shield: '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>',
    'shield-check': '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/>',
    'shield-alert': '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="M12 8v4"/><path d="M12 16h.01"/>',
    alert: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>',
    lock: '<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
    key: '<path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/>',
    user: '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>',
    external: '<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
    trash: '<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>',
    up: '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
    down: '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    switch: '<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>',
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/>',
    copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
    bell: '<path d="M10.268 21a2 2 0 0 0 3.464 0"/><path d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"/>',
    info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>',
    download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
    file: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/>',
    files: '<path d="M20 7h-3a2 2 0 0 1-2-2V2"/><path d="M9 18a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h7l4 4v10a2 2 0 0 1-2 2Z"/><path d="M3 7.6v12.8A1.6 1.6 0 0 0 4.6 22h9.8"/>',
    monitor: '<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>',
    power: '<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>',
    log: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
    archive: '<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>',
    drive: '<path d="M22 12H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M6 16h.01M10 16h.01"/>',
    language: '<path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/>',
    layout: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/>',
    contrast: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 4h7q2 0 2 2v8q0 2-2 2h-7z" fill="currentColor" stroke="none"/><path d="M12 16v4M8 20h8"/>',
    wifi: '<path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/>',
    server: '<rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><path d="M6 6h.01M6 18h.01"/>',
    link: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
    window: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M10 4v4M2 8h20M6 4v4"/>',
    dock: '<rect x="2" y="3" width="20" height="18" rx="2"/><path d="M2 15h20M7 18h.01M12 18h.01M17 18h.01"/>',
    finder: '<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M12 3c-1.5 4-1.5 8 0 12M8 9v1M16 9v1M8 15c2.5 2 5.5 2 8 0"/>',
    code: '<path d="m16 18 6-6-6-6"/><path d="m8 6-6 6 6 6"/>',
    scale: '<path d="m16 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="m2 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="M7 21h10"/><path d="M12 3v18"/><path d="M3 7h2c2 0 5-1 7-2 2 1 5 2 7 2h2"/>',
    'arrow-right': '<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>',
    sparkle: '<path d="M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"/>',
  };
  const icon = (n, size, extra) =>
    `<svg class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${extra || 1.8}" stroke-linecap="round" stroke-linejoin="round"${size ? ` style="width:${size}px;height:${size}px"` : ''}>${I[n] || ''}</svg>`;
  const markSVG = '<svg viewBox="0 0 32 16" fill="none" stroke="#fff" stroke-width="3"><circle cx="5" cy="8" r="3.5"/><circle cx="16" cy="8" r="5.5"/><circle cx="27" cy="8" r="3.5"/></svg>';
  const winGlyph = {
    min: '<svg viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>',
    max: '<svg viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>',
    close: '<svg viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>',
  };
  const winButtons = (cls) =>
    `<div class="winbtns ${cls || ''}"><button class="winbtn" title="Minimize">${winGlyph.min}</button><button class="winbtn" title="Maximize">${winGlyph.max}</button><button class="winbtn close" title="Close window">${winGlyph.close}</button></div>`;

  // Keep the chosen system, theme and navigation on every link.
  const withQuery = (href, over) => {
    const p = new URLSearchParams(location.search);
    for (const [k, v] of Object.entries(over || {})) v == null ? p.delete(k) : p.set(k, v);
    const s = p.toString();
    return href.split('?')[0] + (s ? '?' + s : '');
  };

  // The sample: two accounts; the second needs a new sign-in.
  const page = body.dataset.page || '';
  const accounts = [
    { id: 'personal', title: 'cloud.example.com', sub: 'Syncing · Home network', letter: 'A', tone: '', dot: 'c-sync', href: 'Account.html' },
    { id: 'work', title: 'work.example', sub: 'Sign in again', subCls: 'warn', letter: 'W', tone: 'warn', dot: 'c-warn', href: 'Account.html' },
  ];
  // Without SyncD nothing reads as current: the accounts' dots turn grey.
  if (body.dataset.status === 'unknown') accounts.forEach(a => { a.dot = 'c-muted'; a.sub = 'Last known · not current'; a.subCls = ''; });
  const themeIcon = {system:'contrast',dark:'moon',light:'sun'}[mode];
  const nextTheme = {system:'light',light:'dark',dark:'system'}[mode];

  function sidebar() {
    const rows = accounts.map(a => `
      <a class="sb-row${page === 'account:' + a.id ? ' active' : ''}" href="${withQuery(a.href)}">
        <span class="avatar ${a.tone}">${a.letter}<i class="corner-dot ${a.dot}"></i></span>
        <span class="col grow"><span class="t ellipsis">${a.title}</span><span class="s ${a.subCls || ''} ellipsis">${a.sub}</span></span>
      </a>`).join('');
    return `<nav class="sidebar" aria-label="Navigation">
      <div class="sb-top">
        <a class="icon-btn" title="Hide the sidebar" href="${withQuery(location.pathname.split('/').pop(), { nav: 'rail' })}">${icon('sidebar')}</a>
        <span class="icon-btn" title="Add an account or a folder">${icon('plus')}</span>
      </div>
      <a class="sb-row sb-home${page === 'home' ? ' active' : ''}" href="${withQuery('Home.html')}">
        <span class="mark">${markSVG}</span><span class="t">Home</span>
      </a>
      <div class="sb-section"><span>Accounts</span><span>${accounts.length}</span></div>
      ${rows}
      <div class="sb-foot">
        <a class="icon-btn${page === 'activity' ? ' on' : ''}" title="Activity" href="${withQuery('Activity.html')}">${icon('clock')}<span class="count">2</span></a>
        <a class="icon-btn" title="Appearance (${mode}). Switch to ${nextTheme}." href="${withQuery(location.pathname.split('/').pop(), { theme: nextTheme })}">${icon(themeIcon)}</a>
        <a class="icon-btn" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
        <span class="status-chip" title="Opens Home">${statusDot()}<span>${statusWord()}</span></span>
      </div>
    </nav>`;
  }
  const statusDot = () => `<span class="dot ${body.dataset.status === 'unknown' ? 'c-muted' : 'c-sync'}"></span>`;
  const statusWord = () => (body.dataset.status === 'unknown' ? 'Not connected' : 'Syncing');

  function rail() {
    const tiles = accounts.map(a => `
      <a class="rail-btn${page === 'account:' + a.id ? ' active' : ''}" title="${a.title} — ${a.sub}" href="${withQuery(a.href)}">
        <span class="avatar ${a.tone}">${a.letter}<i class="corner-dot ${a.dot}"></i></span></a>`).join('');
    return `<nav class="rail" aria-label="Navigation">
      <a class="rail-btn" title="Show the sidebar" href="${withQuery(location.pathname.split('/').pop(), { nav: 'sidebar' })}">${icon('sidebar')}</a>
      <span class="rail-btn" title="Add an account or a folder">${icon('plus')}</span>
      <span class="rail-sep"></span>
      <a class="rail-btn${page === 'home' ? ' active' : ''}" title="Home" href="${withQuery('Home.html')}"><span class="mark">${markSVG}</span></a>
      ${tiles}
      <div class="rail-foot">
        <a class="rail-btn${page === 'activity' ? ' active' : ''}" title="Activity" href="${withQuery('Activity.html')}"><span class="icon-btn" style="pointer-events:none">${icon('clock')}<span class="count">2</span></span></a>
        <a class="rail-btn" title="Appearance (${mode}). Switch to ${nextTheme}." href="${withQuery(location.pathname.split('/').pop(), { theme: nextTheme })}">${icon(themeIcon)}</a>
        <a class="rail-btn" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
        <span class="rail-btn" title="${statusWord()}">${statusDot()}</span>
      </div>
    </nav>`;
  }

  function topbar() {
    const pills = accounts.map(a => `
      <a class="tab-pill${page === 'account:' + a.id ? ' active' : ''}" title="${a.sub}" href="${withQuery(a.href)}">
        <span class="avatar sm ${a.tone}">${a.letter}<i class="corner-dot ${a.dot}" style="width:7px;height:7px"></i></span>${a.title}</a>`).join('');
    return `<nav class="topbar" aria-label="Navigation">
      <span class="icon-btn" title="Add an account or a folder">${icon('plus')}</span>
      <a class="tab-pill${page === 'home' ? ' active' : ''}" href="${withQuery('Home.html')}"><span class="mark" style="width:16px;height:16px;border-radius:5px">${markSVG}</span>Home</a>
      ${pills}
      <span class="drag"></span>
      <a class="icon-btn${page === 'activity' ? ' on' : ''}" title="Activity" href="${withQuery('Activity.html')}">${icon('clock')}<span class="count">2</span></a>
      <a class="icon-btn" title="Appearance (${mode}). Switch to ${nextTheme}." href="${withQuery(location.pathname.split('/').pop(), { theme: nextTheme })}">${icon(themeIcon)}</a>
      <a class="icon-btn" title="Settings" href="${withQuery('Settings.html')}">${icon('gear')}</a>
      <span class="status-chip" style="margin-right:6px">${statusDot()}<span>${statusWord()}</span></span>
      ${os === 'win' ? '<span class="ph-sep"></span>' + winButtons() : '<span style="width:8px"></span>'}
    </nav>`;
  }

  // Icons and the mark.
  document.querySelectorAll('i[data-icon]').forEach(el => {
    el.outerHTML = icon(el.dataset.icon, el.dataset.size, el.dataset.stroke);
  });
  document.querySelectorAll('.mark:empty').forEach(el => (el.innerHTML = markSVG));

  // Wording per system: data-mac holds the macOS text, the element's own
  // text is Windows'.
  if (os === 'mac') document.querySelectorAll('[data-mac]').forEach(el => (el.textContent = el.dataset.mac));

  const win = document.querySelector('.window');
  if (win) {
    if (shell === 'main') {
      const html = nav === 'rail' ? rail() : nav === 'tabs' ? topbar() : sidebar();
      win.insertAdjacentHTML('afterbegin', html);
    }
    if (os === 'mac' && shell !== 'none') win.insertAdjacentHTML('afterbegin', '<div class="traffic"><span></span><span></span><span></span></div>');
    if (os === 'win' && nav !== 'tabs') {
      const header = win.querySelector('.pane-header');
      if (header) header.insertAdjacentHTML('beforeend', '<span class="ph-sep"></span>' + winButtons());
    }
    if (os === 'win' && win.querySelector('.scrim')) {
      // Over a sheet or a dialog the window's buttons stay in place, light on the dimming.
      win.querySelectorAll('.winbtns').forEach(b => (b.style.visibility = 'hidden'));
      win.insertAdjacentHTML('beforeend', winButtons('overlay'));
    }
  }

  // First-run illustrations: drawn, not pictures. This computer seen from
  // the front left above (a Windows Dev Kit, a Mac mini), the server above it,
  // and what the step is about between them.
  const art = document.querySelector('.setup-art');
  if (art) art.innerHTML = setupArt(+body.dataset.step || 1);
  function setupArt(step) {
    const cx = 170, mac = os === 'mac';
    const w = mac ? 84 : 108, h = mac ? 34 : 42, t = mac ? 30 : 16, y0 = 400;
    const top = `${cx},${y0} ${cx + w},${y0 + h} ${cx},${y0 + 2 * h} ${cx - w},${y0 + h}`;
    const left = `${cx - w},${y0 + h} ${cx},${y0 + 2 * h} ${cx},${y0 + 2 * h + t} ${cx - w},${y0 + h + t}`;
    const right = `${cx},${y0 + 2 * h} ${cx + w},${y0 + h} ${cx + w},${y0 + h + t} ${cx},${y0 + 2 * h + t}`;
    const R = 60, M = `matrix(${w / 2 / R},${h / 2 / R},${-w / 2 / R},${h / 2 / R},${cx},${y0 + h})`;
    const c = mac ? { top: '#E4E4E7', l: '#C9C9CE', r: '#B4B4BA', logo: '#9A9AA2' } : { top: '#3F3F46', l: '#27272A', r: '#1F1F23', logo: '#D4D4D8' };
    const logo = mac
      ? `<g transform="${M}"><path transform="translate(-15,-16) scale(1.25)" fill="${c.logo}" d="M16.4 12.6c0-2.6 2.1-3.8 2.2-3.9-1.2-1.8-3.1-2-3.7-2-1.6-.2-3.1.9-3.9.9-.8 0-2-.9-3.4-.9-1.7 0-3.3 1-4.2 2.6-1.8 3.1-.5 7.7 1.3 10.2.9 1.2 1.9 2.6 3.2 2.6 1.3-.1 1.8-.8 3.3-.8 1.6 0 2 .8 3.4.8 1.4 0 2.3-1.3 3.1-2.5 1-1.4 1.4-2.8 1.4-2.9 0 0-2.7-1-2.7-4.1zM13.9 5c.7-.9 1.2-2 1-3.2-1 0-2.3.7-3 1.6-.7.8-1.3 2-1.1 3.1 1.2.1 2.3-.6 3.1-1.5z"/></g>`
      : `<g transform="${M}" fill="${c.logo}"><rect x="-13" y="-13" width="12" height="12"/><rect x="1" y="-13" width="12" height="12"/><rect x="-13" y="1" width="12" height="12"/><rect x="1" y="1" width="12" height="12"/></g>`;
    const led = mac ? '' : `<circle cx="${cx + w - 22}" cy="${y0 + h + 8}" r="2.2" fill="#22C55E"/>`;
    const computer = `<ellipse cx="${cx}" cy="${y0 + 2 * h + t + 10}" rx="${w + 8}" ry="14" fill="#000" opacity=".10"/>
      <polygon points="${left}" fill="${c.l}"/><polygon points="${right}" fill="${c.r}"/><polygon points="${top}" fill="${c.top}" stroke="rgba(255,255,255,.15)"/>${logo}${led}
      <text x="${cx}" y="${y0 + 2 * h + t + 44}" text-anchor="middle" font-size="13" font-weight="600" fill="var(--text)">${mac ? 'This Mac' : 'This PC'}</text>`;
    const server = `<text x="170" y="44" text-anchor="middle" font-size="12" fill="var(--muted)">cloud.example.com</text>
      <rect x="110" y="56" width="120" height="84" rx="18" fill="var(--pane)" stroke="var(--border)"/>
      <g transform="translate(146,82)"><rect width="48" height="32" rx="9" fill="#0082C9"/><g transform="translate(8,8) scale(1)" fill="none" stroke="#fff" stroke-width="3"><circle cx="5" cy="8" r="3.5"/><circle cx="16" cy="8" r="5.5"/><circle cx="27" cy="8" r="3.5"/></g></g>`;
    const label = (x, y, ic, text, tone) => { const tw = text.length * 7 + 8; return `<g transform="translate(${x},${y})"><rect x="${-(tw + 30) / 2}" y="-13" width="${tw + 30}" height="26" rx="13" fill="var(--pane)" stroke="var(--border)"/>
      <g transform="translate(${-(tw + 30) / 2 + 9},-7) scale(.58)" fill="none" stroke="${tone || 'var(--muted)'}" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">${I[ic]}</g>
      <text x="${-(tw + 30) / 2 + 27}" y="4.5" font-size="12" fill="var(--text)">${text}</text></g>`; };
    const flow = (d, color, solid) => `<path d="${d}" fill="none" stroke="${color || 'var(--accent)'}" stroke-width="2" ${solid ? '' : 'stroke-dasharray="5 6" class="flow"'}/>`;
    let mid = '';
    if (step === 1) {
      mid = flow(`M${cx - 30},${y0 + 6} C 40,330 40,250 122,136`) + flow(`M${cx},${y0} L 170,140`) + flow(`M${cx + 30},${y0 + 6} C 300,330 300,250 218,136`) +
        label(70, 280, 'globe', 'Internet') + label(170, 236, 'home', 'Home', 'var(--success)') + label(270, 300, 'shield', 'VPN');
    } else if (step === 2) {
      mid = flow(`M${cx},${y0} L 170,140`) +
        `<g transform="translate(80,218)"><rect width="180" height="112" rx="10" fill="var(--pane)" stroke="var(--border)"/><rect width="180" height="24" rx="10" fill="var(--surface)"/><rect y="14" width="180" height="10" fill="var(--surface)"/>
        <circle cx="14" cy="12" r="3.5" fill="#FF5F57"/><circle cx="26" cy="12" r="3.5" fill="#FEBC2E"/><circle cx="38" cy="12" r="3.5" fill="#28C840"/>
        <rect x="30" y="38" width="120" height="8" rx="4" fill="var(--tile)"/><rect x="46" y="52" width="88" height="8" rx="4" fill="var(--tile)"/>
        <rect x="45" y="72" width="90" height="26" rx="7" fill="var(--accent)"/><text x="90" y="89" text-anchor="middle" font-size="11.5" font-weight="600" fill="#fff">Grant access</text></g>` +
        label(170, 372, 'key', mac ? 'Keychain' : 'Credential Manager');
    } else if (step === 3) {
      mid = flow(`M${cx},${y0} L 170,140`) +
        `<g class="drift">${label(170, 230, 'folder', 'Documents', 'var(--accent)')}</g><g class="drift d2">${label(170, 300, 'folder', 'Photos', 'var(--accent)')}</g>`;
    } else if (step === 4) {
      mid = flow(`M${cx},${y0} L 170,140`, 'var(--accent)') +
        `<g transform="translate(60,212)"><rect width="220" height="140" rx="10" fill="var(--pane)" stroke="var(--border)"/><rect width="70" height="140" rx="10" fill="var(--surface)"/><rect x="60" width="10" height="140" fill="var(--surface)"/>
        <circle cx="12" cy="12" r="3.5" fill="#FF5F57"/><circle cx="24" cy="12" r="3.5" fill="#FEBC2E"/><circle cx="36" cy="12" r="3.5" fill="#28C840"/>
        <text x="10" y="40" font-size="9" font-weight="700" fill="var(--muted)">Locations</text>
        <rect x="5" y="48" width="60" height="18" rx="5" fill="var(--accent-tint)"/><text x="12" y="61" font-size="9" font-weight="600" fill="var(--accent-text)">Nextcloud</text>
        <rect x="10" y="74" width="44" height="7" rx="3.5" fill="var(--tile)"/><rect x="10" y="88" width="36" height="7" rx="3.5" fill="var(--tile)"/>
        <g fill="none" stroke="var(--accent)" stroke-width="1.6"><g transform="translate(86,40) scale(1.3)">${I.folder}</g><g transform="translate(130,40) scale(1.3)">${I.folder}</g><g transform="translate(174,40) scale(1.3)">${I.folder}</g></g>
        <text x="101" y="88" font-size="8.5" text-anchor="middle" fill="var(--text)">Documents</text><text x="145" y="88" font-size="8.5" text-anchor="middle" fill="var(--text)">Photos</text><text x="189" y="88" font-size="8.5" text-anchor="middle" fill="var(--text)">Projects</text>
        <g fill="none" stroke="var(--muted)" stroke-width="2"><g transform="translate(95,100) scale(.5)">${I.cloud}</g><g transform="translate(139,100) scale(.5)">${I['circle-check']}</g><g transform="translate(183,100) scale(.5)">${I.cloud}</g></g></g>`;
    } else {
      mid = flow(`M${cx - 30},${y0 + 6} C 40,330 40,250 122,136`, 'var(--success)', true) + flow(`M${cx},${y0} L 170,140`, 'var(--success)', true) + flow(`M${cx + 30},${y0 + 6} C 300,330 300,250 218,136`, 'var(--success)', true) +
        `<g transform="translate(170,284)"><circle r="30" fill="var(--success)"/><path d="M-12 0 l8 8 16-17" fill="none" stroke="#fff" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round"/></g>`;
    }
    return `<svg viewBox="0 0 340 560" font-family="inherit">${mid}${server}${computer}</svg>`;
  }

  // Links keep the reviewer's choices.
  if (os === 'win') document.querySelectorAll('a[data-win-href]').forEach(a => a.setAttribute('href', a.dataset.winHref));
  document.querySelectorAll('a[href$=".html"]').forEach(a => (a.href = withQuery(a.getAttribute('href'))));

  // The reviewer's bar.
  const screens = [
    ['Home.html', 'Home'],
    ['Account.html', 'Account · Folders'],
    ['AccountNetwork.html', 'Account · Network'],
    ['Activity.html', 'Activity & deletion review'],
    ['AddAddress.html', 'Add an address'],
    ['States.html', 'Sync service not connected'],
    ['Settings.html', 'Settings · General'],
    ['SettingsAbout.html', 'Settings · About & updates'],
    ['SetupWelcome.html', 'Setup 1 · Your server'],
    ['SetupSignIn.html', 'Setup 2 · Sign in'],
    ['SetupFolders.html', 'Setup 3 · Folders'],
    ['SetupFinder.html', 'Setup 4 · Finder (macOS)'],
    ['SetupFinish.html', 'Setup · Ready'],
    ['Tray.html', 'Tray flyout / menu bar'],
  ];
  const here = location.pathname.split('/').pop() || 'Home.html';
  const seg = (key, cur, opts) =>
    `<span class="rs">${opts.map(([v, l]) => `<a class="${cur === v ? 'on' : ''}" href="${withQuery(here, { [key]: v })}">${l}</a>`).join('')}</span>`;
  const bar = document.createElement('div');
  bar.className = 'review-bar';
  bar.innerHTML = `<b>Nextcloud MyGo</b>
    <select onchange="location.href=this.value">${screens.map(([f, l]) => `<option value="${withQuery(f)}"${f === here ? ' selected' : ''}>${l}</option>`).join('')}</select>
    ${seg('os', os, [['win', 'Windows'], ['mac', 'macOS']])}
    ${seg('theme', mode, [['system', 'System'], ['light', 'Light'], ['dark', 'Dark']])}
    ${shell === 'main' ? seg('nav', nav, [['sidebar', 'Sidebar'], ['rail', 'Rail'], ['tabs', 'Top tabs']]) : ''}
    ${body.dataset.note ? `<span class="rnote" title="${body.dataset.note}">${body.dataset.note}</span>` : ''}`;
  if (!q.has('shot')) body.appendChild(bar);
})();
