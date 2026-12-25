/* Page logic. Draws whatever the Go side reports and forwards clicks back.
   Every Go binding returns a promise, so calls are awaited. */

['dragover', 'drop'].forEach((ev) => document.addEventListener(ev, (e) => e.preventDefault()));

const $ = (id) => document.getElementById(id);
let state = { packs: [], logs: [], busy: false, settings: {} };
// Cover pictures of finished files, keyed by file name — they make the queue
// cards show real album art instead of a placeholder.
let coverByName = {};

const VIEWS = {
  build: ['Build', 'Build Queue', 'Pick the folder with packs, then build.'],
  library: ['.indies Library', 'Built files', 'What sits in the output folder right now.'],
  sources: ['Search & download', 'Songs from both libraries', 'Find a chart, hear a sample, keep the pack.'],
  headset: ['Headset', 'Songs on the goggles', 'What is on the headset, and what is still waiting to go there.'],
  settings: ['Settings', 'Settings', 'Folders, artwork and sound.'],
};

// Plain words for the audio quality number shown next to the slider.
function qualityWord(value) {
  const q = Number(value) || 60;
  let word = 'Balanced';
  if (q <= 45) word = 'Small';
  else if (q <= 55) word = 'Light';
  else if (q <= 65) word = 'Balanced';
  else if (q <= 75) word = 'High';
  else word = 'Maximum';
  return q + '% · ' + word;
}

const KIND = {
  folder: 'Folder', zip: 'ZIP', rar: 'RAR', '7z': '7Z', sng: 'SNG',
  con: 'CON', rb3con: 'RB3CON', indies: 'INDIES', file: 'File',
};

function bytes(n) {
  if (!n) return '0 MB';
  if (n < 1048576) return (n / 1024).toFixed(0) + ' KB';
  return (n / 1048576).toFixed(1) + ' MB';
}

function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }

function esc(v) {
  return String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function tail(path) {
  const parts = String(path || '').split(/[\\/]+/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : '';
}

function toast(text, kind) {
  const el = document.createElement('div');
  el.className = 'toast ' + (kind || '');
  el.textContent = text;
  $('toasts').appendChild(el);
  setTimeout(() => el.remove(), 4200);
}

function openLink(url) {
  if (typeof goOpenLink === 'function') {
    goOpenLink(url).catch(() => toast('Could not open the browser', 'bad'));
    return;
  }
  if (typeof goOpenPath === 'function') {
    goOpenPath(url).catch(() => toast('Could not open the browser', 'bad'));
  }
}

// A song on Spotify: the program on this computer when it is there, the website
// when it is not. The program opens with the song already found.
function openSpotify(query) {
  if (typeof goOpenSpotify === 'function') {
    goOpenSpotify(query).catch(() => toast('Could not open Spotify', 'bad'));
    return;
  }
  openLink('https://open.spotify.com/search/' + encodeURIComponent(query));
}

/* ---------- boot state ---------- */

function counts() {
  const packs = state.packs || [];
  const done = packs.filter((p) => p.state === 'done').length;
  const skipped = packs.filter((p) => p.state === 'skipped').length;
  const working = packs.filter((p) => p.state === 'working').length;
  const waiting = packs.length - done - skipped - working;
  return { packs, done, skipped, working, waiting };
}

/* ---------- top bar ---------- */

function shortPath(p) {
  const parts = String(p || '').split(/[\\/]+/).filter(Boolean);
  if (!parts.length) return 'not set';
  if (parts.length <= 2) return parts.join('\\');
  return '\u2026\\' + parts.slice(-2).join('\\');
}

function paintTargets() {
  const s = state.settings || {};
  $('pathIn').textContent = s.inputDir ? shortPath(s.inputDir) : 'choose folder';
  $('pathOut').textContent = s.outputDir ? shortPath(s.outputDir) : 'choose folder';
  $('placeIn').classList.toggle('unset', !s.inputDir);
  $('placeOut').classList.toggle('unset', !s.outputDir);
  $('placeIn').title = s.inputDir || 'Pick the folder with packs';
  $('placeOut').title = s.outputDir || 'Pick where finished files go';
  $('setIn').textContent = s.inputDir || 'Not set yet';
  $('setOut').textContent = s.outputDir || 'Not set yet';
}

/* ---------- progress ---------- */

let filter = 'all';
let query = '';

/* The library keeps its own search words and its own way of being shown, so a
   change of layout survives the next start of the program. */
let libQuery = '';
let libLayout = 'tiles';
const LIB_LAYOUT_KEY = 'ib-lib-layout';
try {
  const saved = localStorage.getItem(LIB_LAYOUT_KEY);
  if (saved === 'tiles' || saved === 'compact' || saved === 'list') libLayout = saved;
} catch (err) {
  libLayout = 'tiles';
}

function paintProgress() {
  const { packs, done, skipped, working, waiting } = counts();
  const total = packs.length;
  const finished = done + skipped;
  const runTotal = Number(state.runTotal) || 0;
  const runDone = Number(state.runDone) || 0;
  // While a build runs, the bar and the count speak about that build only:
  // "Building 3 of 40" counts the songs done so far plus the one in hand, never
  // the number of songs converting at this moment (that is always one).
  const pct = state.busy && runTotal
    ? Math.round((runDone / runTotal) * 100)
    : total ? Math.round((finished / total) * 100) : 0;
  const buildWord = function () {
    return 'Building ' + Math.max(1, Math.min(runTotal, runDone + 1)) + ' of ' + runTotal;
  };

  const bar = $('bar');
  const fill = $('barFill');
  if (bar && fill) {
    fill.style.width = pct + '%';
    bar.classList.toggle('on', !!state.busy && pct < 100);
    bar.classList.toggle('done', pct >= 100);
    bar.setAttribute('aria-valuenow', String(pct));
  }

  let label = 'Idle';
  if (state.busy) label = runTotal ? buildWord() : 'Working…';
  else if (total && finished) label = pct + '% · ' + done + ' built, ' + skipped + ' skipped';
  else if (total) label = total + ' to build';
  $('progText').textContent = label;

  $('tAll').textContent = total;
  $('tWaiting').textContent = waiting + working;
  $('tDone').textContent = done;
  $('tSkip').textContent = skipped;

  const stats = $('statsText');
  if (stats) {
    let word = total ? plural(total, 'Track', 'Tracks') : 'No tracks';
    if (state.busy && runTotal) word = buildWord();
    else if (total && done === total) word = plural(total, 'Track', 'Tracks') + ' · Ready';
    else if (total) word = plural(total, 'Track', 'Tracks') + ' · ' + (waiting + working) + ' to go';
    stats.textContent = word;
  }

  $('btnRun').disabled = state.busy || !total || !((state.settings || {}).inputDir);
  $('btnStop').disabled = !state.busy;
  $('btnRescan').disabled = state.busy;
}

/* ---------- queue ---------- */

const STATE_WORD = {
  done: ['s-done', 'Built'],
  skipped: ['s-skipped', 'Skipped'],
  working: ['s-working', 'Building'],
  queued: ['s-queued', 'Waiting'],
};

function reasonFor(note) {
  if (/encrypt|protected|drm|zaszyfrow/i.test(note)) {
    return 'Locked store file — the audio is encrypted and cannot be rebuilt.';
  }
  if (/chart|notes/i.test(note) && /no |none|missing|brak/i.test(note)) {
    return 'No playable notes inside this pack.';
  }
  return note || 'Skipped.';
}

function matchesFilter(p) {
  const st = p.state || 'queued';
  if (filter === 'waiting' && !(st === 'queued' || st === 'working')) return false;
  if (filter === 'done' && st !== 'done') return false;
  if (filter === 'skipped' && st !== 'skipped') return false;
  return true;
}

function paintQueue() {
  const { packs } = counts();
  const list = $('queueList');
  list.innerHTML = '';

  if (!packs.length) {
    const empty = document.createElement('div');
    empty.className = 'empty';
    empty.innerHTML = '<b>Nothing queued</b><span>Choose the folder that holds your packs.</span>';
    const b = document.createElement('button');
    b.className = 'btn small';
    b.textContent = 'Choose folder';
    b.onclick = () => openPicker('input', (state.settings || {}).inputDir || '');
    empty.appendChild(b);
    list.appendChild(empty);
    return;
  }

  const q = query.trim().toLowerCase();
  const shown = packs.filter((p) => matchesFilter(p) && (!q || String(p.name || '').toLowerCase().includes(q)));

  if (!shown.length) {
    list.innerHTML = '<div class="empty"><b>Nothing here</b><span>No pack matches this view.</span></div>';
    return;
  }

  shown.forEach((p, n) => {
    const index = packs.indexOf(p) + 1;
    const outName = p.out ? p.out.replace(/^.*[\\/]/, '') : '';
    const title = (p.state === 'done' && outName ? outName.replace(/\.indies$/i, '') : p.name) || '(unnamed)';
    const kind = KIND[String(p.kind || '').toLowerCase()] || String(p.kind || 'file').toUpperCase();
    const st = STATE_WORD[p.state] ? p.state : 'queued';
    const [cls, word] = STATE_WORD[st];

    let note = p.message || '';
    if (st === 'done') note = outName || 'Written to the output folder';
    if (st === 'skipped') note = reasonFor(note);
    if (st === 'working') note = note || 'Reading the pack…';
    if (st === 'queued') note = 'Ready when you are';

    // "Artist - Song" splits into a name and an artist line when possible.
    let artist = '';
    let song = title;
    const dash = title.indexOf(' - ');
    if (dash > 0) {
      artist = title.slice(0, dash).trim();
      song = title.slice(dash + 3).trim();
    }

    const cover = st === 'done' && outName
      ? coverByName[outName.replace(/\.indies$/i, '').toLowerCase()] || ''
      : '';
    const art = cover
      ? '<img alt="" src="' + esc(cover) + '">'
      : '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><circle cx="12" cy="12" r="8.2"/><circle cx="12" cy="12" r="2.1" fill="currentColor" stroke="none"/></svg>';

    const metaBits = [];
    if (artist) metaBits.push('<span class="artist">' + esc(artist) + '</span>');
    if (outName) metaBits.push('<span class="file" title="' + esc(outName) + '">' + esc(outName) + '</span>');
    if (!outName) metaBits.push('<span class="track-note">' + esc(note) + '</span>');
    metaBits.push('<span class="fmt-badge">' + esc(kind) + '</span>');

    const card = document.createElement('div');
    card.className = 'track ' + st;
    card.style.setProperty('--i', String(Math.min(n, 14)));
    card.innerHTML =
      '<div class="idx">' + String(index).padStart(2, '0') + '</div>' +
      '<div class="art">' + art + '</div>' +
      '<div class="track-body">' +
        '<div class="track-title" title="' + esc(title) + '">' + esc(song) + '</div>' +
        '<div class="track-meta">' + metaBits.join('<span class="sep"></span>') + '</div>' +
      '</div>' +
      '<span class="status ' + cls + (st === 'skipped' ? ' bad' : '') + '">' + word + '</span>' +
      '<div class="track-actions"></div>';

    const img = card.querySelector('.art img');
    if (img) img.onerror = () => img.classList.add('broken');

    const acts = card.querySelector('.track-actions');
    if (st === 'done' && p.out) {
      const b = document.createElement('button');
      b.className = 'link';
      b.textContent = 'Show file';
      b.onclick = () => goOpenPath(p.out);
      acts.appendChild(b);
    } else if (st === 'queued' || st === 'skipped') {
      const b = document.createElement('button');
      b.className = 'link';
      b.textContent = st === 'skipped' ? 'Try again' : 'Build';
      b.disabled = state.busy;
      b.onclick = () => { if (!state.busy) goConvertOne(p.path); };
      acts.appendChild(b);
    }
    list.appendChild(card);
  });
}

$('queueTabs').onclick = (ev) => {
  const btn = ev.target.closest('.tab');
  if (!btn) return;
  filter = btn.dataset.f;
  [...$('queueTabs').children].forEach((b) => b.classList.toggle('on', b === btn));
  paintQueue();
};
$('queueSearch').oninput = () => {
  query = $('queueSearch').value;
  paintQueue();
};

/* ---------- log ---------- */

function paintLog() {
  const lines = state.logs || [];
  const pre = $('logPre');
  // The back end writes "15:04:05  text" — the time is dimmed, the rest stays readable.
  pre.innerHTML = lines.slice(-300).map((line) => {
    const m = /^(\d{2}:\d{2}:\d{2})\s+([\s\S]*)$/.exec(String(line));
    if (!m) return '<span class="lm">' + esc(line) + '</span>';
    return '<span class="lt">' + esc(m[1]) + '</span>  <span class="lm">' + esc(m[2]) + '</span>';
  }).join('\n');
  pre.scrollTop = pre.scrollHeight;
  $('logCount').textContent = plural(lines.length, 'line', 'lines');
}

/* ---------- render ---------- */

function render() {
  paintTargets();
  paintProgress();
  paintQueue();
  paintLog();
}

/* called from Go after every change */
window.__state = function (next) {
  const wasBusy = state.busy;
  state = next;
  if (wasBusy && !state.busy) {
    const { done, skipped } = counts();
    toast(done + ' built, ' + skipped + ' skipped', skipped ? 'bad' : '');
    loadSettingsPanel();
    if (typeof goLibrary === 'function') loadLibrary().catch(() => {});
  }
  render();
};

/* ---------- views ---------- */

document.querySelectorAll('.nav').forEach((btn) => {
  btn.onclick = () => showView(btn.dataset.view);
});

function showView(name) {
  document.querySelectorAll('.nav').forEach((b) => b.classList.toggle('on', b.dataset.view === name));
  ['build', 'library', 'sources', 'headset', 'settings'].forEach((v) => {
    const el = $('view' + v.charAt(0).toUpperCase() + v.slice(1));
    if (!el) return;
    const on = v === name;
    el.hidden = !on;
    el.classList.remove('in');
    if (on) {
      void el.offsetWidth; // restart the rise even when the tab is already showing
      el.classList.add('in');
    }
  });
  $('pageCrumb').textContent = VIEWS[name][0];
  $('pageTitle').textContent = VIEWS[name][1];
  $('pageSub').textContent = VIEWS[name][2];
  document.body.dataset.view = name;
  // The build-progress pill counts the queue, so it is only shown on the tab
  // that owns the queue; elsewhere it would contradict what is on screen.
  const pill = $('statsPill');
  if (pill) pill.hidden = name !== 'build';
  if (name !== 'library') closePlayer();
  if (name === 'library') loadLibrary();
  if (name === 'settings') loadSettingsPanel();
  if (name === 'headset') { loadHeadset(); if (!hsFiles.at) hsFilesLoad(''); }
}

/* ---------- actions ---------- */

$('btnRun').onclick = () => { if (!state.busy) goConvertAll(); };
$('btnStop').onclick = () => goStop();
$('btnRescan').onclick = async () => {
  await goScan();
  toast('Folder scanned');
};
$('placeIn').onclick = () => openPicker('input', (state.settings || {}).inputDir || '');
$('placeOut').onclick = () => openPicker('output', (state.settings || {}).outputDir || '');
document.querySelectorAll('.place-open').forEach((b) => {
  b.onclick = (ev) => {
    ev.stopPropagation();
    const dir = b.dataset.open === 'in' ? (state.settings || {}).inputDir : (state.settings || {}).outputDir;
    if (dir) goOpenPath(dir);
    else openPicker(b.dataset.open === 'in' ? 'input' : 'output', '');
  };
});
document.querySelectorAll('[data-folder]').forEach((b) => {
  b.onclick = () => openPicker(b.dataset.folder, (state.settings || {})[b.dataset.folder === 'input' ? 'inputDir' : 'outputDir'] || '');
});

document.querySelectorAll('[data-url]').forEach((a) => {
  a.addEventListener('click', (ev) => {
    ev.preventDefault();
    openLink(a.dataset.url);
  });
});

// the whole text block toggles the switch it belongs to
document.querySelectorAll('.field input[type="checkbox"]').forEach((chk) => {
  const txt = chk.closest('.field') && chk.closest('.field').querySelector('.field-text');
  if (!txt) return;
  txt.onclick = () => {
    chk.checked = !chk.checked;
    chk.dispatchEvent(new Event('change'));
  };
});

/* ---------- library ---------- */

// Ticking songs and sending them to the goggles, straight from the library.
let libFiles = [];
const libSel = new Set();

// The line above the grid: how many files, how much room, how many ticked.
function libPaintBar() {
  const shown = libShown();
  const total = libFiles.reduce((n, f) => n + (f.size || 0), 0);
  const ticked = libSel.size;
  const meta = $('libMeta');
  if (meta) {
    if (!libFiles.length) {
      meta.textContent = 'Nothing built yet';
    } else {
      const count = shown.length === libFiles.length
        ? plural(libFiles.length, 'file', 'files')
        : shown.length + ' of ' + plural(libFiles.length, 'file', 'files');
      meta.textContent = count + ' · ' + bytes(total) + (ticked ? ' · ' + ticked + ' ticked' : '');
    }
  }
  const btn = $('libSend');
  if (btn) {
    btn.disabled = ticked === 0;
    btn.textContent = ticked ? 'Send ' + ticked + ' to headset' : 'Send to headset';
  }
  const del = $('libDelete');
  if (del) {
    del.disabled = ticked === 0;
    del.textContent = ticked ? 'Delete ' + ticked : 'Delete ticked';
  }
  const all = $('libAll');
  if (all) {
    const inside = shown.filter((f) => libSel.has(f.name)).length;
    all.checked = shown.length > 0 && inside === shown.length;
    all.indeterminate = inside > 0 && inside < shown.length;
  }
}

// libMatches decides whether a song answers the words typed in the search box.
function libMatches(f) {
  const q = libQuery.trim().toLowerCase();
  if (!q) return true;
  return String(f.name || '').toLowerCase().includes(q);
}

// libShown is the part of the library the grid draws right now.
function libShown() {
  return libFiles.filter(libMatches);
}

// libApplyLayout puts the grid into the chosen shape: big tiles, small tiles
// or a plain list, and lights the matching button.
function libApplyLayout() {
  const grid = $('libGrid');
  if (grid) grid.dataset.layout = libLayout;
  document.querySelectorAll('#libView .seg-btn').forEach((b) => {
    b.classList.toggle('on', b.dataset.lib === libLayout);
  });
}

async function loadLibrary() {
  let files = [];
  if (typeof goLibrary === 'function') files = (await goLibrary()) || [];
  else if (window.__previewLibrary) files = window.__previewLibrary;
  libFiles = files;
  const present = new Set(files.map((f) => f.name));
  Array.from(libSel).forEach((name) => { if (!present.has(name)) libSel.delete(name); });
  coverByName = {};
  files.forEach((f) => {
    if (f.cover && f.name) coverByName[String(f.name).replace(/\.indies$/i, '').toLowerCase()] = f.cover;
  });
  if (typeof goLibrary === 'function') paintQueue();
  const total = files.reduce((n, f) => n + (f.size || 0), 0);
  const outDir = (state.settings || {}).outputDir || '';
  $('libFolder').textContent = outDir ? shortPath(outDir) : 'Output folder';
  $('libFolder').title = outDir || 'No output folder chosen yet';

  const grid = $('libGrid');
  grid.innerHTML = '';
  libApplyLayout();
  const shown = files.filter(libMatches);
  grid.classList.toggle('only-empty', shown.length === 0);

  if (!files.length) {
    const box = document.createElement('div');
    box.className = 'lib-empty';
    box.innerHTML =
      '<svg viewBox="0 0 24 24"><path d="M3 7h6l2 2h10v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1Z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/></svg>' +
      '<b>Nothing built yet</b>' +
      '<span>Finished .indies files appear here. Build a pack from the queue first.</span>';
    const acts = document.createElement('div');
    acts.className = 'run-row';
    const goBuild = document.createElement('button');
    goBuild.className = 'btn small';
    goBuild.textContent = 'Go to Build';
    goBuild.onclick = () => showView('build');
    const openOut = document.createElement('button');
    openOut.className = 'btn small';
    openOut.textContent = 'Open folder';
    openOut.onclick = () => goOpenPath(outDir);
    acts.appendChild(goBuild);
    acts.appendChild(openOut);
    box.appendChild(acts);
    grid.appendChild(box);
    libPaintBar();
    return;
  }

  if (!shown.length) {
    const box = document.createElement('div');
    box.className = 'lib-empty';
    box.innerHTML =
      '<b>Nothing matches</b>' +
      '<span>No song in the library answers “' + esc(libQuery.trim()) + '”.</span>';
    const clear = document.createElement('button');
    clear.className = 'btn small ghost';
    clear.textContent = 'Clear search';
    clear.onclick = () => {
      libQuery = '';
      const input = $('libSearch');
      if (input) input.value = '';
      loadLibrary();
    };
    const acts = document.createElement('div');
    acts.className = 'run-row';
    acts.appendChild(clear);
    box.appendChild(acts);
    grid.appendChild(box);
    libPaintBar();
    return;
  }

  shown.forEach((f) => {
    const title = String(f.name || '').replace(/\.indies$/i, '');
    let hue = 0;
    for (let i = 0; i < title.length; i++) hue = (hue * 31 + title.charCodeAt(i)) % 360;
    const words = title.replace(/[^A-Za-z0-9 ]/g, ' ').split(/[ ]+/).filter(Boolean);
    const initials = (words.length === 1 ? words[0].slice(0, 2) : words.slice(0, 2).map((w) => w[0]).join('')).toUpperCase() || '♪';

    const row = document.createElement('div');
    row.className = 'lib-file';
    row.setAttribute('role', 'button');
    row.tabIndex = 0;
    row.style.setProperty('--h', hue);
    row.innerHTML =
      '<div class="art">' +
        '<span>' + esc(initials) + '</span>' +
        (f.cover ? '<img alt="" src="' + esc(f.cover) + '">' : '') +
        '<span class="play-badge"><svg viewBox="0 0 24 24"><path d="M8 5l12 7-12 7z" fill="currentColor"/></svg></span>' +
        '<div class="art-prog">' +
          '<input type="range" min="0" max="1000" value="0" step="1" aria-label="Song position">' +
          '<span class="art-time">0:00 / 0:00</span>' +
        '</div>' +
      '</div>' +
      '<div class="lib-body">' +
        '<div class="name" title="' + esc(title) + '">' + esc(title) + '</div>' +
        '<div class="lib-meta"><span>' + bytes(f.size) + '</span><span>' + esc(f.date || '') + '</span></div>' +
      '</div>' +
      '<span class="icon-btn" title="Show in folder"><svg viewBox="0 0 24 24"><path d="M3 7h6l2 2h10v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"/></svg></span>';

    row.dataset.name = f.name || '';
    const pick = document.createElement('label');
    pick.className = 'lib-pick';
    pick.title = 'Tick to send this song to the headset';
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.checked = libSel.has(f.name);
    box.onchange = () => {
      if (box.checked) libSel.add(f.name); else libSel.delete(f.name);
      row.classList.toggle('ticked', box.checked);
      libPaintBar();
    };
    pick.addEventListener('click', (ev) => ev.stopPropagation());
    pick.appendChild(box);
    row.appendChild(pick);

    const art = row.querySelector('img');
    if (art) art.onerror = () => art.classList.add('broken');
    row.title = 'Play the song';
    row.onclick = () => playSong(f, title, hue, initials, row);
    row.onkeydown = (ev) => {
      if (ev.target && ev.target.tagName === 'INPUT') return;
      if (ev.code !== 'Enter' && ev.code !== 'Space') return;
      ev.preventDefault();
      playSong(f, title, hue, initials, row);
    };
    // The bar on the card belongs to the song, not to the card: dragging it
    // must not start the track from the beginning.
    const prog = row.querySelector('.art-prog');
    const range = prog.querySelector('input');
    const clock = prog.querySelector('.art-time');
    prog.addEventListener('click', (ev) => ev.stopPropagation());
    range.addEventListener('pointerdown', (ev) => { ev.stopPropagation(); seekHold = true; });
    range.addEventListener('input', () => {
      const d = audio.duration || 0;
      const pct = Number(range.value) / 10;
      range.style.setProperty('--p', pct.toFixed(1) + '%');
      clock.textContent = fmtTime((pct / 100) * d) + ' / ' + fmtTime(d);
    });
    range.addEventListener('change', () => {
      const d = audio.duration || 0;
      if (d) audio.currentTime = (Number(range.value) / 1000) * d;
      seekHold = false;
    });
    if (playing.key && playing.key === f.path) {
      row.classList.add('playing');
      playing.row = row;
    }
    row.querySelector('.icon-btn').onclick = (ev) => {
      ev.stopPropagation();
      goOpenPath(f.path);
    };
    grid.appendChild(row);
  });
  libPaintBar();
  markOnGoggles();
  if (typeof goHeadsetList === 'function' && !hs.list) loadHeadset();
}

$('libRescan').onclick = () => loadLibrary();
$('libOpen').onclick = () => goOpenPath((state.settings || {}).outputDir || '');

// The search box narrows the library while typing, without touching what is
// already ticked.
let libSearchTimer = 0;
if ($('libSearch')) {
  $('libSearch').oninput = () => {
    clearTimeout(libSearchTimer);
    libSearchTimer = setTimeout(() => {
      libQuery = $('libSearch').value || '';
      loadLibrary();
    }, 120);
  };
}

// The three layout buttons only change how the same grid is drawn.
document.querySelectorAll('#libView .seg-btn').forEach((b) => {
  b.onclick = () => {
    libLayout = b.dataset.lib || 'tiles';
    try { localStorage.setItem(LIB_LAYOUT_KEY, libLayout); } catch (err) { /* private mode */ }
    libApplyLayout();
  };
});

// Deleting built songs: only the .indies files in the output folder. What is
// already on the goggles is not touched.
if ($('libDelete')) {
  $('libDelete').onclick = async () => {
    const chosen = libFiles.filter((f) => libSel.has(f.name));
    if (!chosen.length || typeof goDeleteSongs !== 'function') return;
    const what = chosen.length === 1 ? 'this built song' : (chosen.length + ' built songs');
    if (!window.confirm('Delete ' + what + ' from the output folder?\n\nSongs already copied to the headset stay on it.')) return;
    try {
      const n = await goDeleteSongs(chosen.map((f) => f.name + '.indies'));
      toast(n === 1 ? 'One file deleted from the output folder' : n + ' files deleted from the output folder');
      libSel.clear();
      if (typeof goScan === 'function') { try { await goScan(); } catch (err) { /* list only */ } }
      await loadLibrary();
      if (typeof loadHeadset === 'function') loadHeadset(true);
    } catch (err) {
      toast('Could not delete: ' + String((err && err.message) || err), 'bad');
    }
  };
}

$('libAll').onchange = () => {
  const want = $('libAll').checked;
  if (!want) libSel.clear();
  else libShown().forEach((f) => libSel.add(f.name));
  document.querySelectorAll('#libGrid .lib-file').forEach((row) => {
    const box = row.querySelector('.lib-pick input');
    if (box) box.checked = want ? libSel.has(row.dataset.name) : false;
    row.classList.toggle('ticked', want ? libSel.has(row.dataset.name) : false);
  });
  libPaintBar();
};

async function libSendChosen() {
  const chosen = libFiles.filter((f) => libSel.has(f.name));
  if (!chosen.length || typeof goSendSong !== 'function') return;
  const btn = $('libSend');
  const meta = $('libMeta');
  let done = 0;
  for (const f of chosen) {
    if (btn) btn.textContent = 'Sending ' + (done + 1) + ' of ' + chosen.length + '…';
    if (meta) meta.textContent = 'Sending ' + f.name + ' to the headset…';
    try {
      await goSendSong(f.name + '.indies');
      done += 1;
    } catch (err) {
      toast('Stopped after ' + done + ' of ' + chosen.length + ' — ' + String(err || ''), 'bad');
      break;
    }
  }
  if (done) toast(done === 1 ? 'One song sent to the headset' : done + ' songs sent to the headset');
  libSel.clear();
  document.querySelectorAll('#libGrid .lib-pick input').forEach((box) => { box.checked = false; });
  document.querySelectorAll('#libGrid .lib-file').forEach((row) => row.classList.remove('ticked'));
  libPaintBar();
  if (done) loadHeadset(true);
}
$('libSend').onclick = () => libSendChosen();

/* ---------- preview player ---------- */

const audio = $('plAudio');
const playing = { row: null, key: '' };

function fmtTime(sec) {
  if (!isFinite(sec) || sec < 0) return '0:00';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return m + ':' + String(s).padStart(2, '0');
}

function paintSeek() {
  const d = audio.duration || 0;
  const pct = d ? (audio.currentTime / d) * 100 : 0;
  $('plSeek').value = String(Math.round(pct * 10));
  $('plSeek').style.setProperty('--p', pct.toFixed(1) + '%');
  $('plNow').textContent = fmtTime(audio.currentTime);
  paintCardSeek(pct, audio.currentTime, d);
}

// The card that is playing shows the same position as the player bar below,
// so the song can be scrubbed where the listener clicked.
function paintCardSeek(pct, now, total) {
  if (!playing.row) return;
  const prog = playing.row.querySelector('.art-prog');
  if (!prog) return;
  const range = prog.querySelector('input');
  range.value = String(Math.round(pct * 10));
  range.style.setProperty('--p', pct.toFixed(1) + '%');
  prog.querySelector('.art-time').textContent = fmtTime(now) + ' / ' + fmtTime(total);
}

function closePlayer() {
  audio.pause();
  audio.removeAttribute('src');
  audio.load();
  $('plNote').hidden = true;
  $('player').hidden = true;
  $('hearNote').hidden = true;
  $('player').classList.remove('playing');
  if (playing.row) playing.row.classList.remove('playing');
  playing.row = null;
  playing.key = '';
}

function playSong(f, title, hue, initials, row) {
  const src = f.audio || f.preview;
  if (!src) {
    toast('This pack has no audio inside', 'bad');
    return;
  }
  if (playing.key !== f.path) {
    audio.pause();
    $('plNote').hidden = true;
    audio.src = src;
    playing.key = f.path;
    $('plTitle').textContent = title;
    $('plKind').hidden = true;
    $('plInitials').textContent = initials;
    $('plArt').style.setProperty('--h', hue);
    $('plNow').textContent = '0:00';
    $('plLen').textContent = '0:00';
    $('plSeek').value = '0';
    $('plSeek').style.setProperty('--p', '0%');
    const img = $('plArt').querySelector('img');
    if (f.cover) {
      img.src = f.cover;
      img.classList.remove('broken');
    } else {
      img.removeAttribute('src');
      img.classList.add('broken');
    }
    $('player').hidden = false;
    $('hearNote').hidden = true;
    if (playing.row) playing.row.classList.remove('playing');
    playing.row = row;
    row.classList.add('playing');
    paintCardSeek(0, 0, 0);
  }
  if (audio.paused) {
    audio.play().catch(() => toast('This pack has no audio inside', 'bad'));
  } else {
    audio.pause();
  }
}

let seekHold = false;

audio.onloadedmetadata = () => {
  $('plLen').textContent = fmtTime(audio.duration);
  paintSeek();
};
audio.ontimeupdate = () => { if (!seekHold) paintSeek(); };
audio.onplay = () => $('player').classList.add('playing');
audio.onpause = () => $('player').classList.remove('playing');
audio.onended = () => {
  $('player').classList.remove('playing');
  // A sample that ran to its end rewinds, so pressing play hears it again
  // instead of sitting on the last second.
  if (String(playing.key).startsWith('sample:')) {
    audio.currentTime = 0;
    paintSeek();
  }
};
// A sound that will not play says so in the bar itself — that is where the ears
// are looking when they press play, not the corner where notices appear.
audio.onerror = () => {
  if (!audio.getAttribute('src')) return;
  const title = $('plTitle').textContent;
  playerNote(title, String(playing.key).startsWith('sample:')
    ? 'This sample could not be played — the link from the catalogue did not answer.'
    : 'This file has no sound inside that the program can play.');
};

$('plToggle').onclick = () => {
  if (!audio.getAttribute('src')) return;
  if (audio.paused) audio.play().catch(() => { });
  else audio.pause();
};
$('plClose').onclick = closePlayer;
$('hearNoteClose').onclick = closePlayer;

$('plSeek').addEventListener('pointerdown', () => { seekHold = true; });
$('plSeek').addEventListener('input', () => {
  const pct = Number($('plSeek').value) / 10;
  $('plSeek').style.setProperty('--p', pct + '%');
  const d = audio.duration || 0;
  if (d) $('plNow').textContent = fmtTime((pct / 100) * d);
});
window.addEventListener('pointerup', () => {
  if (!seekHold) return;
  seekHold = false;
  const d = audio.duration || 0;
  if (d) audio.currentTime = (Number($('plSeek').value) / 1000) * d;
});

document.addEventListener('keydown', (ev) => {
  if (ev.code !== 'Space') return;
  const el = ev.target;
  if (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable)) return;
  if ($('player').hidden) return;
  ev.preventDefault();
  if (audio.paused) audio.play().catch(() => { });
  else audio.pause();
});

/* ---------- RhythmVerse search ---------- */

// One place that answers "how does this row look": the same tone and initials
// the pack cards use, so the search feels part of the program.
function toneOf(text) {
  let hue = 0;
  for (let i = 0; i < text.length; i++) hue = (hue * 31 + text.charCodeAt(i)) % 360;
  const words = text.trim().split(/\s+/).filter(Boolean);
  const initials = (words.length === 1 ? words[0].slice(0, 2) : words.slice(0, 2).map((w) => w[0]).join('')).toUpperCase() || '♪';
  return { hue, initials };
}

function fmtSize(bytes) {
  if (!bytes) return '';
  const mb = bytes / (1024 * 1024);
  if (mb >= 1000) return (mb / 1024).toFixed(1).replace('.', ',') + ' GB';
  if (mb >= 1) return mb.toFixed(1).replace('.', ',') + ' MB';
  return Math.max(1, Math.round(bytes / 1024)) + ' kB';
}

const chartPrefsKey = 'chartFilters';
const chartFilterDefaults = { genre: '', decade: '', length: '', source: '', sort: 'title', getOnly: false };
const chartSortKeys = ['title', 'titleDesc', 'artist', 'artistDesc', 'yearDesc', 'yearAsc', 'lengthAsc', 'lengthDesc'];

function loadChartFilters() {
  try {
    const saved = JSON.parse(localStorage.getItem(chartPrefsKey) || '{}');
    const f = Object.assign({}, chartFilterDefaults);
    if (!saved || typeof saved !== 'object') return f;
    ['genre', 'decade', 'length', 'source'].forEach((k) => {
      if (typeof saved[k] === 'string') f[k] = saved[k];
    });
    if (chartSortKeys.indexOf(saved.sort) >= 0) f.sort = saved.sort;
    f.getOnly = saved.getOnly === true;
    return f;
  } catch (err) {
    return Object.assign({}, chartFilterDefaults);
  }
}

function saveChartFilters() {
  try {
    localStorage.setItem(chartPrefsKey, JSON.stringify(charts.filters));
  } catch (err) {
    /* a full disk must not break the search */
  }
}

const charts = { text: '', page: 1, hits: [], more: false, total: 0, note: '', open: {}, filters: loadChartFilters() };

function chartMsg(text, bad) {
  const el = $('rvMsg');
  el.textContent = text || '';
  el.className = 'rv-msg' + (bad ? ' err' : '');
}

function chartRowHTML(hit, i) {
  const { hue, initials } = toneOf(hit.artist + ' ' + hit.title);
  const bits = [hit.album, hit.year ? String(hit.year) : '', hit.genre, hit.length ? fmtTime(hit.length) : '', fmtSize(hit.size), hit.downloads ? hit.downloads + ' downloads' : '']
    .filter(Boolean)
    .map(esc)
    .join(' · ');
  const tags = [];
  if (hit.source) tags.push('<span class="rv-tag src" title="The site this chart came from">' + esc(hit.source) + '</span>');
  if (hit.author) tags.push('<span class="rv-tag" title="Charted by">by ' + esc(hit.author) + '</span>');
  tags.push('<span class="rv-tag">' + esc(hit.format) + '</span>');
  if (!hit.canGet) tags.push('<span class="rv-tag warn" title="' + esc(hit.why) + '">open the page to get it</span>');
  const art = hit.cover
    ? '<img src="' + esc(hit.cover) + '" alt="" loading="lazy" onerror="this.remove()">'
    : '<span>' + esc(initials) + '</span>';
  const got = hit.fileId && doneIds.has(hit.fileId);
  if (got) tags.push('<span class="rv-tag good" title="Already in the packs folder">downloaded</span>');
  const get = !hit.canGet
    ? '<button class="btn small" data-act="page" data-i="' + i + '">Open page</button>'
    : got
      ? '<span class="btn small ghost is-done" title="Already in the packs folder">Saved</span>'
      : '<button class="btn small" data-act="get" data-i="' + i + '">Download</button>' +
        '<button class="btn small go" data-act="install" data-i="' + i + '"' +
        ' title="Download it, convert it and put it on the goggles">Download and install</button>';
  return (
    '<div class="rv-card" style="--h:' + hue + '">' +
    '<div class="rv-art">' + art + '</div>' +
    '<div class="rv-body">' +
    '<div class="rv-title">' + esc(hit.artist + ' — ' + hit.title) + '</div>' +
    '<div class="rv-sub">' + bits + '</div>' +
    '<div class="rv-tags">' + tags.join('') + '</div>' +
    '</div>' +
    '<div class="rv-acts">' +
    '<button class="rv-ico" data-act="hear" data-i="' + i + '" title="Hear a 30-second sample">' +
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9"><path d="M8 5.5v13l11-6.5z"/></svg></button>' +
    (hit.video
      ? '<button class="rv-ico" data-act="video" data-i="' + i + '" title="The clip the chart page carries">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9"><rect x="2.5" y="5.5" width="19" height="13" rx="3"/><path d="M10.5 9.5v5l4.5-2.5z"/></svg></button>'
      : '') +
    '<button class="rv-ico" data-act="spotify" data-i="' + i + '" title="Hear it on Spotify">' +
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="9.2"/><path d="M7.2 15.4c2.6-.8 6.6-.7 9.4.6"/><path d="M6.8 12.2c3.1-1 7.6-.8 10.6.8"/><path d="M6.6 9c3.6-1.2 8.7-1 11.9 1"/></svg></button>' +
    (hit.page
      ? '<button class="rv-ico" data-act="page" data-i="' + i + '" title="Open the chart page in the browser">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M14 4h6v6"/><path d="M20 4 11 13"/><path d="M18 14.5V19a1.5 1.5 0 0 1-1.5 1.5H5A1.5 1.5 0 0 1 3.5 19V7.5A1.5 1.5 0 0 1 5 6h4.5"/></svg></button>'
      : '') +
    get +
    '</div></div>'
  );
}

function sourceTally(list) {
  const counts = {};
  (list || []).forEach((h) => {
    const key = h.source || 'other';
    counts[key] = (counts[key] || 0) + 1;
  });
  return Object.keys(counts)
    .map((k) => k + ' ' + counts[k])
    .join(' · ');
}

// Two libraries, two orders. Sorting by title gives one list the eye can run
// down, and the same song from both sites ends up side by side.
const titleOrder = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true });

// The decades and lengths follow the shelves RhythmVerse itself offers, and
// work the same for Chorus Encore rows, which carry the same year and length.
function decadeOf(year) {
  const y = Number(year) || 0;
  if (y >= 2020) return '2020s';
  if (y >= 2010) return '2010s';
  if (y >= 2000) return '2000s';
  if (y >= 1990) return '1990s';
  if (y >= 1980) return '1980s';
  if (y > 0) return 'older';
  return '';
}

function lengthOf(secs) {
  const s = Number(secs) || 0;
  if (s <= 0) return '';
  if (s < 180) return 'short';
  if (s < 300) return 'medium';
  if (s < 420) return 'long';
  if (s < 600) return 'extralong';
  return 'epic';
}

function chartPass(h) {
  const f = charts.filters;
  if (f.genre && (h.genre || '').trim().toLowerCase() !== f.genre.trim().toLowerCase()) return false;
  if (f.decade && decadeOf(h.year) !== f.decade) return false;
  if (f.length && lengthOf(h.length) !== f.length) return false;
  if (f.source && h.source !== f.source) return false;
  if (f.getOnly && !h.canGet) return false;
  return true;
}

// Rows without a year or a length stay at the end when the list is ordered by
// them, so a "newest first" list does not open with a wall of blanks.
function yearRank(h, desc) {
  const y = Number(h.year) || 0;
  return y ? y : desc ? -1 : 9999;
}

function lengthRank(h, desc) {
  const s = Number(h.length) || 0;
  return s ? s : desc ? -1 : 1e9;
}

function chartSort(list) {
  const cmp = titleOrder.compare;
  const byTitle = (a, b) => cmp(a.title || '', b.title || '') || cmp(a.artist || '', b.artist || '');
  const byArtist = (a, b) => cmp(a.artist || '', b.artist || '') || cmp(a.title || '', b.title || '');
  const s = list.slice();
  switch (charts.filters.sort) {
    case 'titleDesc':
      return s.sort((a, b) => byTitle(b, a));
    case 'artist':
      return s.sort(byArtist);
    case 'artistDesc':
      return s.sort((a, b) => byArtist(b, a));
    case 'yearDesc':
      return s.sort((a, b) => yearRank(b, true) - yearRank(a, true) || byTitle(a, b));
    case 'yearAsc':
      return s.sort((a, b) => yearRank(a, false) - yearRank(b, false) || byTitle(a, b));
    case 'lengthAsc':
      return s.sort((a, b) => lengthRank(a, false) - lengthRank(b, false) || byTitle(a, b));
    case 'lengthDesc':
      return s.sort((a, b) => lengthRank(b, true) - lengthRank(a, true) || byTitle(a, b));
    default:
      return s.sort(byTitle);
  }
}

// Rows stay in the order they arrived: the first page sorted, and every "Show
// more" page sorted on its own and laid under the rows already there. Sorting
// the whole list again with each new page would push fresh rows in between the
// ones being read, and the eye would have to run the list from the top. Only
// the sort box and Clear filters reorder what is already on screen.
function chartVisible() {
  return charts.hits.filter(chartPass);
}

// The genre list is built from what actually came back, so it never offers a
// shelf that would leave the list empty.
function chartGenreChoices() {
  const seen = {};
  charts.hits.forEach((h) => {
    const g = (h.genre || '').trim();
    if (g) seen[g.toLowerCase()] = seen[g.toLowerCase()] || g;
  });
  const box = $('rvGenre');
  if (!box) return;
  const keep = charts.filters.genre;
  const names = Object.keys(seen).map((k) => seen[k]).sort((a, b) => titleOrder.compare(a, b));
  box.innerHTML = '<option value="">All genres</option>' + names.map((g) =>
    '<option value="' + esc(g) + '">' + esc(g) + '</option>').join('');
  if (keep && seen[keep.toLowerCase()]) {
    box.value = seen[keep.toLowerCase()];
  } else {
    charts.filters.genre = '';
    box.value = '';
  }
}

function chartRender() {
  const list = $('rvList');
  const shown = chartVisible();
  list.innerHTML = shown.map((h) => chartRowHTML(h, charts.hits.indexOf(h))).join('');
  $('rvMoreBtn').hidden = !charts.more;
  chartGenreChoices();
  if (shown.length) {
    const tally = sourceTally(shown);
    let text = 'Showing ' + shown.length + ' of ' + charts.hits.length + ' loaded';
    if (charts.total > charts.hits.length) text += ' (' + charts.total + ' found in all)';
    if (tally) text += ' — ' + tally;
    if (charts.note) text += '. ' + charts.note;
    chartMsg(text, !!charts.note);
  } else if (charts.hits.length) {
    chartMsg('No charts match these filters — press Clear filters to see all of them.', true);
  }
}

async function chartSearch(text, page) {
  if (typeof goChartSearch !== 'function') return;
  const btn = $('rvSearchBtn');
  btn.disabled = true;
  chartMsg(page > 1 ? 'Loading more…' : 'Looking through RhythmVerse and Chorus Encore…');
  try {
    const got = (await goChartSearch(text, page)) || {};
    if (!got.ok) {
      if (page === 1) {
        charts.hits = [];
        charts.more = false;
        charts.note = '';
        $('rvList').innerHTML = '';
      }
      chartMsg(got.error || 'Neither site answered.', true);
      return;
    }
    charts.text = text;
    charts.page = page;
    charts.total = got.total || 0;
    charts.more = !!got.more;
    charts.note = got.note || '';
    const incoming = chartSort(got.hits || []);
    charts.hits = page > 1 ? charts.hits.concat(incoming) : incoming;
    if (!charts.hits.length) {
      $('rvList').innerHTML = '';
      $('rvMoreBtn').hidden = true;
      chartMsg('No drum charts for that name — try another artist.', true);
      return;
    }
    chartRender();
  } catch (err) {
    chartMsg('The search could not finish.', true);
  } finally {
    btn.disabled = false;
  }
}

// A quick sample that cannot be found says so in a plain line where the bar
// would have been — no cover, no clock, no play button, nothing to press that
// could not work. The line names the song, then the sentence.
function playerNote(title, text) {
  quietPlayer();
  $('hearNoteTitle').textContent = title || '—';
  $('hearNoteText').textContent = text;
  $('hearNote').hidden = false;
}

// A sample plays through the same bar as pack previews, so there is one place
// to pause or scrub, whichever sound is running. The bar says plainly that
// only half a minute is on offer and how long the whole song is.
function playSample(title, cover, src, info) {
  $('plNote').hidden = true;
  if (playing.key !== 'sample:' + src) {
    audio.pause();
    audio.src = src;
    playing.key = 'sample:' + src;
    const { hue, initials } = toneOf(title);
    $('plTitle').textContent = title;
    $('plInitials').textContent = initials;
    $('plArt').style.setProperty('--h', hue);
    $('plNow').textContent = '0:00';
    $('plLen').textContent = '0:00';
    $('plSeek').value = '0';
    $('plSeek').style.setProperty('--p', '0%');
    const img = $('plArt').querySelector('img');
    if (cover) {
      img.src = cover;
      img.classList.remove('broken');
    } else {
      img.removeAttribute('src');
      img.classList.add('broken');
    }
    $('player').hidden = false;
    $('hearNote').hidden = true;
    if (playing.row) playing.row.classList.remove('playing');
    playing.row = null;
  }
  const whole = info && info.length ? ' · full song ' + fmtTime(info.length) : '';
  $('plKind').hidden = false;
  $('plKind').textContent = 'sample' + whole;
  $('plKind').title = (info && info.source ? 'Sample from ' + info.source : 'Sample') + whole;
  audio.play().catch(() => playerNote(title, 'This sample could not be played.'));
}

// Clicking another row means "hear THIS song": the old sound stops at once and
// the bar goes away, so a lookup that finds nothing can never leave the
// previous song playing as if it were the one just asked for.
function quietPlayer() {
  audio.pause();
  $('plNote').hidden = true;
  $('player').classList.remove('playing');
  $('player').hidden = true;
  $('hearNote').hidden = true;
  playing.key = null;
  if (playing.row) {
    playing.row.classList.remove('playing');
    playing.row = null;
  }
}

// The thirty-second sample, or a plain sentence in the bar when the song has
// nothing to play.
async function chartHear(hit, btn) {
  quietPlayer();
  const label = (hit.artist ? hit.artist + ' — ' : '') + (hit.title || '');
  if (btn) btn.classList.add('busy');
  try {
    const got = (await goChartListen(hit.artist, hit.title)) || {};
    if (!got.ok) {
      // A toast, not the note under the list: with twenty results on screen the
      // note landed below the last row, where nobody looks after a click.
      toast(got.error || 'This song cannot be played here.');
      return;
    }
    playSample(got.match || label, got.art, got.url, got);
  } catch (err) {
    toast('This song cannot be played here — the search did not answer.', 'bad');
  } finally {
    if (btn) btn.classList.remove('busy');
  }
}

function fmtBytesPair(done, total) {
  if (!total) return fmtSize(done) + ' so far';
  return fmtSize(done) + ' of ' + fmtSize(total);
}

const doneIds = new Set();
const dlSeen = {};

function renderDownloads(list) {
  const box = $('rvDl');
  const all = list || [];
  let changed = false;
  // Every finished transfer says so out loud: the list is long, and the line
  // under the search box is far away from the row that was just clicked.
  all.forEach((it) => {
    const before = dlSeen[it.id];
    if (before && before !== it.state) {
      if (it.state === 'done') {
        doneIds.add(it.id);
        changed = true;
        // A "Download and install" row ends twice-told: converted, and whether
        // the songs actually reached the goggles.
        if (it.install) {
          toast(it.artist + ' — ' + it.title + (it.sent ? ' is on the goggles' : ' is converted — not sent'), it.sent ? 'good' : '');
        } else {
          toast(it.artist + ' — ' + it.title + ' is in the packs folder', 'good');
        }
      } else if (it.state === 'error') {
        changed = true;
        toast(it.install
          ? (it.message || 'Not installed: ' + it.artist + ' — ' + it.title)
          : 'Not saved: ' + it.artist + ' — ' + it.title + (it.message ? ' — ' + it.message : ''), 'bad');
      }
    }
    dlSeen[it.id] = it.state;
  });
  if (changed && charts.hits.length) chartRender();
  const items = all.slice(0, 6);
  if (!items.length) {
    box.hidden = true;
    box.innerHTML = '';
    return;
  }
  box.hidden = false;
  const rows = items
    .map((it) => {
      const name = esc(it.artist + ' — ' + it.title);
      if (it.state === 'downloading' || it.state === 'converting') {
        const busy = it.state === 'downloading';
        const pct = busy ? (it.total ? Math.min(100, (it.done / it.total) * 100) : 12) : 100;
        const end = busy
          ? esc(fmtBytesPair(it.done, it.total)) +
            '<button class="rv-ico tiny rvStop" type="button" title="Stop downloading">' +
            '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 6l12 12M18 6 6 18"/></svg></button>'
          : 'converting…';
        return (
          '<div class="rv-job"><div class="rv-job-top"><span>' + name + '</span>' +
          '<span class="rv-job-end">' + end + '</span></div>' +
          '<div class="rv-bar' + (busy && !it.total ? ' idle' : '') + '"><i style="width:' + pct.toFixed(1) + '%"></i></div>' +
          (busy ? '' : '<div class="rv-sub">' + esc(it.message || '') + '</div>') + '</div>'
        );
      }
      const good = it.state === 'done';
      // "due" is the middle ending of an install run: the songs are converted
      // and safe on disk, only the headset did not take them.
      const tone = !good ? 'bad' : it.install && !it.sent ? 'due' : 'good';
      const end = !good
        ? (it.install ? 'not converted' : 'not saved')
        : it.install
          ? (it.sent ? 'on the goggles' : 'converted')
          : 'in the packs folder';
      return (
        '<div class="rv-job ' + tone + '"><div class="rv-job-top"><span>' + name + '</span><span>' + end + '</span></div>' +
        '<div class="rv-sub">' + esc(it.message || '') + '</div></div>'
      );
    })
    .join('');
  // Finished rows are a note to the reader, not a permanent list: one button
  // wipes them so a long session does not pile old downloads up.
  const finished = all.some((it) => it.state === 'done' || it.state === 'error');
  const foot = finished
    ? '<div class="rv-dl-foot"><button class="btn small ghost rvClear" type="button">Clear finished</button></div>'
    : '';
  box.innerHTML = '<div class="rv-dl-head">Downloads</div>' + rows + foot;
}

// chartDownload fetches a chart. With install it goes on to convert the pack and
// put its songs on the goggles, so the button label is remembered for the retry.
async function chartDownload(hit, btn, install) {
  const call = install ? window.goChartDownloadInstall : window.goChartDownload;
  if (typeof call !== 'function') return;
  const payload = JSON.stringify(hit);
  const label = btn ? btn.textContent : '';
  if (btn) {
    btn.disabled = true;
    btn.textContent = 'Fetching…';
  }
  const problem = await call(payload);
  if (problem) {
    toast(problem, 'bad');
    if (btn) {
      btn.disabled = false;
      btn.textContent = label;
    }
    return;
  }
  toast(install
    ? 'Downloading ' + hit.artist + ' — ' + hit.title + ' — it goes to the goggles once converted'
    : 'Downloading ' + hit.artist + ' — ' + hit.title + '…');
  refreshDownloads();
}

async function refreshDownloads() {
  if (typeof goDownloads !== 'function') return;
  try {
    renderDownloads(await goDownloads());
  } catch (err) {
    /* progress is a nicety — never break the window over it */
  }
}

// The program pushes progress here while a transfer runs.
window.__dl = (list) => renderDownloads(list || []);

$('rvDl').onclick = async (ev) => {
  if (ev.target.closest('.rvStop')) {
    goDownloadsStop();
    return;
  }
  if (ev.target.closest('.rvClear')) {
    if (typeof goDownloadsClear === 'function') await goDownloadsClear();
    refreshDownloads();
  }
};

$('rvForm').onsubmit = (ev) => {
  ev.preventDefault();
  const text = $('rvText').value.trim();
  if (!text) {
    $('rvText').focus();
    return;
  }
  charts.hits = [];
  charts.note = '';
  // A new search is a new page of work: finished downloads from the last one
  // leave the list instead of growing it.
  if (typeof goDownloadsClear === 'function') goDownloadsClear();
  chartSearch(text, 1);
};
$('rvMoreBtn').onclick = () => chartSearch(charts.text, charts.page + 1);

// One row of filters over the results, the same for both sites. The choice is
// remembered, so the list opens the way he left it.
const chartFilterBoxes = { rvGenre: 'genre', rvDecade: 'decade', rvLength: 'length', rvSource: 'source', rvSort: 'sort' };

function syncChartFilterBoxes() {
  const f = charts.filters;
  Object.keys(chartFilterBoxes).forEach((id) => {
    const el = $(id);
    if (el) el.value = f[chartFilterBoxes[id]] || '';
  });
  $('rvGetOnly').checked = !!f.getOnly;
}

Object.keys(chartFilterBoxes).forEach((id) => {
  const el = $(id);
  if (!el) return;
  el.onchange = () => {
    const key = chartFilterBoxes[id];
    charts.filters[key] = el.value;
    saveChartFilters();
    if (key === 'sort' && charts.hits.length) charts.hits = chartSort(charts.hits);
    if (charts.hits.length) chartRender();
  };
});

$('rvGetOnly').onchange = () => {
  charts.filters.getOnly = $('rvGetOnly').checked;
  saveChartFilters();
  if (charts.hits.length) chartRender();
};

$('rvClear').onclick = () => {
  charts.filters = Object.assign({}, chartFilterDefaults);
  saveChartFilters();
  syncChartFilterBoxes();
  if (charts.hits.length) {
    charts.hits = chartSort(charts.hits);
    chartRender();
  }
};

syncChartFilterBoxes();

/* ---------- back to the top ---------- */

const mainPane = document.querySelector('.main');
const toTopBtn = $('toTop');
if (mainPane && toTopBtn) {
  mainPane.addEventListener(
    'scroll',
    () => {
      toTopBtn.hidden = mainPane.scrollTop < 360;
    },
    { passive: true }
  );
  toTopBtn.onclick = () => mainPane.scrollTo({ top: 0, behavior: 'smooth' });
}

$('rvList').onclick = (ev) => {
  const btn = ev.target.closest('button[data-act]');
  if (!btn) return;
  const hit = charts.hits[Number(btn.dataset.i)];
  if (!hit) return;
  const act = btn.dataset.act;
  if (act === 'hear') chartHear(hit, btn);
  else if (act === 'get') chartDownload(hit, btn);
  else if (act === 'install') chartDownload(hit, btn, true);
  else if (act === 'spotify')
    openSpotify(hit.artist + ' ' + hit.title);
  else if (act === 'page' && hit.page) openLink(hit.page);
  else if (act === 'video' && hit.video) openLink(hit.video);
};

/* ---------- settings ---------- */

function loadSettingsPanel() {
  const s = state.settings || {};
  $('optCovers').checked = !!s.fetchCovers;
  $('optPreview').checked = !!s.keepPreview;
  $('optQuality').value = s.quality || 60;
  $('optQualityOut').textContent = qualityWord(s.quality || 60);
  $('optQuality').style.setProperty('--p', (((s.quality || 60) - 40) / 50 * 100).toFixed(0) + '%');
  paintTargets();
}

function saveOptions() {
  goSaveOptions(JSON.stringify({
    fetchCovers: $('optCovers').checked,
    keepPreview: $('optPreview').checked,
    quality: Number($('optQuality').value),
  }));
}

['optCovers', 'optPreview'].forEach((id) => ($(id).onchange = saveOptions));
$('optQuality').oninput = () => {
  $('optQualityOut').textContent = qualityWord($('optQuality').value);
  $('optQuality').style.setProperty('--p', ((Number($('optQuality').value) - 40) / 50 * 100).toFixed(0) + '%');
};
$('optQuality').onchange = saveOptions;

/* ---------- updates ---------- */

let updateInfo = { available: false };

function paintUpdate(info) {
  updateInfo = info || { available: false };
  $('updateBar').hidden = !updateInfo.available;
  // The same offer sits in Settings, right where the answer appears — without
  // it the panel could say a version is ready and show no way to install it.
  $('btnInstallUpdate').hidden = !updateInfo.available;
  if (updateInfo.available) $('updateVer').textContent = updateInfo.version || '';
  if (updateInfo.note) $('updateNote').textContent = updateInfo.note;
}

// Runs on its own two seconds after the window opens, and again from Settings.
// A silent run never nags: the banner only shows up when something newer exists.
async function checkUpdates(auto) {
  if (typeof goCheckUpdates !== 'function') return;
  const btn = $('btnCheckUpdates');
  if (!auto) {
    btn.disabled = true;
    btn.textContent = 'Checking…';
  }
  try {
    paintUpdate(await goCheckUpdates());
    if (!auto) {
      toast(updateInfo.available ? 'Version ' + updateInfo.version + ' is ready' : (updateInfo.note || 'Checked'), updateInfo.available ? 'good' : '');
    }
  } catch (err) {
    $('updateNote').textContent = 'Could not reach GitHub.';
    if (!auto) toast('Could not reach GitHub', 'bad');
  } finally {
    if (!auto) {
      btn.disabled = false;
      btn.textContent = 'Check for Updates';
    }
  }
}

$('btnCheckUpdates').onclick = () => checkUpdates(false);

// Shared by the bar at the top and the button in Settings: hand the update over
// to the program, which downloads it, swaps the file and reopens itself.
async function installUpdate(btn) {
  if (typeof goApplyUpdate !== 'function') return;
  const label = btn.querySelector('span') || btn;
  const idle = label.textContent;
  btn.disabled = true;
  label.textContent = 'RESTARTING…';
  let problem = '';
  try {
    problem = await goApplyUpdate();
  } catch (err) {
    problem = 'The update could not be installed.';
  }
  // No answer means the program is closing to open the fresh copy.
  if (!problem) return;
  btn.disabled = false;
  label.textContent = idle;
  toast(problem, 'bad');
}
$('updateGo').onclick = () => installUpdate($('updateGo'));
$('btnInstallUpdate').onclick = () => installUpdate($('btnInstallUpdate'));
$('updateHide').onclick = () => ($('updateBar').hidden = true);

/* ---------- folder picker ---------- */

let picker = { kind: 'input', path: '' };

function openPicker(kind, start) {
  picker.kind = kind;
  picker.path = start || '';
  $('pickerTitle').textContent = kind === 'input' ? 'Folder with packs' : 'Where finished files go';
  $('picker').hidden = false;
  browse(picker.path);
}

async function browse(path) {
  const res = (await goListDir(path)) || {};
  picker.path = res.path || '';
  $('pickerPath').textContent = picker.path || 'This computer';

  const crumbs = $('pickerCrumbs');
  crumbs.innerHTML = '';
  if (res.path) {
    const home = document.createElement('button');
    home.textContent = 'Drives';
    home.onclick = () => browse('');
    crumbs.appendChild(home);
    const parts = res.path.split('\\').filter(Boolean);
    let acc = '';
    parts.forEach((part, i) => {
      acc += part + '\\';
      const target = acc;
      const b = document.createElement('button');
      b.textContent = part;
      b.className = i === parts.length - 1 ? 'here' : '';
      b.onclick = () => browse(target);
      crumbs.appendChild(b);
    });
  }

  const list = $('pickerList');
  list.innerHTML = '';
  const base = res.path || '';
  const sep = base.endsWith('\\') ? '' : '\\';
  const places = (res.places || []).map((p) => ({ name: p.name, path: p.path }));
  const folders = (res.folders || []).map((f) => ({ name: f, path: base + sep + f }));
  const items = places.concat(folders);
  if (!items.length) {
    list.innerHTML = '<div class="empty"><b>No folders here</b><span>Move up a level or pick another drive.</span></div>';
  }
  items.forEach((item) => {
    const b = document.createElement('button');
    b.className = 'folder';
    b.innerHTML = '<svg viewBox="0 0 24 24"><path d="M3 7h6l2 2h10v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"/></svg>';
    b.appendChild(document.createTextNode(item.name));
    b.onclick = () => browse(item.path);
    list.appendChild(b);
  });
}

$('pickerUp').onclick = async () => {
  const res = (await goListDir(picker.path || '')) || {};
  browse(res.parent || '');
};
$('pickerCancel').onclick = () => ($('picker').hidden = true);
$('pickerOk').onclick = async () => {
  if (!picker.path) {
    toast('Open a folder first');
    return;
  }
  const ok = await goUseFolder(picker.kind, picker.path);
  if (!ok) {
    toast('That folder cannot be used', 'bad');
    return;
  }
  $('picker').hidden = true;
  toast(picker.kind === 'input' ? 'Packs folder changed' : 'Finished files will be saved there');
  loadSettingsPanel();
};

document.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && (e.key === 'b' || e.key === 'B') && !state.busy) {
    e.preventDefault();
    $('btnRun').click();
  }
  if (e.ctrlKey && e.key === 'Enter' && !state.busy) $('btnRun').click();
  if (e.key === 'Escape' && !$('picker').hidden) $('picker').hidden = true;
});

/* ---------- start ---------- */

/* The headset card: asks the program every few seconds what is on the cable,
   so the owner sees at a glance whether songs can be sent right now. */
const gog = { timer: 0 };

// Which picture belongs to these goggles — empty when the model is unknown,
// so the window never shows the wrong headset.
function goggleArt(s) {
  const key = (s && s.art) || '';
  return (window.GOGGLE_ART || {})[key] || '';
}

function gogPaint(s) {
  const card = $('gogCard');
  if (!card) return;
  card.dataset.state = (s && s.state) || 'error';
  $('gogTitle').textContent = (s && s.title) || 'Headset check failed';
  $('gogDetail').textContent = (s && s.detail) || 'Try again in a moment.';
  card.title = s && s.state === 'off'
    ? 'Plug the goggles in with the USB cable, or click to check again'
    : 'Click to check again';

  const art = $('gogArt');
  const src = goggleArt(s);
  if (art) {
    art.hidden = !src;
    if (src) {
      art.src = src;
      art.alt = (s && s.name) || '';
    }
  }
}

async function gogCheck(now) {
  const ask = now && typeof goGogglesNow === 'function' ? goGogglesNow : goGoggles;
  if (typeof ask !== 'function') return;
  const card = $('gogCard');
  if (card && now) card.dataset.state = 'checking';
  try {
    gogPaint(await ask());
  } catch (err) {
    gogPaint({ state: 'error', title: 'Headset check failed', detail: String(err || 'Unknown problem') });
  }
}

function gogWatch() {
  const card = $('gogCard');
  if (card && typeof goGoggles === 'function') {
    card.addEventListener('click', () => gogCheck(true));
  }
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) gogCheck();
  });
  clearInterval(gog.timer);
  gog.timer = setInterval(() => {
    if (!document.hidden) gogCheck();
  }, 3000);
}

/* ---------- headset: what is on the goggles, and copying songs there ---------- */

/* The headset page. It shows both lists — what is on the goggles and what is
   still waiting in the output folder — and copies one song at a time, so the
   line underneath says how far it has got. */
const hs = { list: null, busy: false };

function hsRow(song) {
  const row = document.createElement('div');
  row.className = 'hs-row';
  const name = document.createElement('b');
  name.textContent = song.name;
  name.title = song.name;
  const meta = document.createElement('span');
  meta.textContent = [bytes(song.size), song.when].filter(Boolean).join(' · ');
  row.append(name, meta);
  return row;
}

function hsPaint(list) {
  hs.list = list || {};
  const state = (hs.list.state || {});
  const box = $('hsState');
  box.dataset.state = state.state || 'error';
  $('hsTitle').textContent = state.title || 'Headset check failed';
  $('hsDetail').textContent = state.detail || 'Try again in a moment.';

  // The picture of the goggles, picked from what the headset said it is.
  const art = goggleArt(state);
  const artBox = $('hsArt');
  if (artBox) {
    if (art) {
      artBox.src = art;
      artBox.alt = state.name || 'Headset';
      artBox.title = state.name || '';
      artBox.hidden = false;
    } else {
      artBox.hidden = true;
    }
  }

  const songs = hs.list.songs || [];
  const waiting = hs.list.missing || [];
  $('hsSongCount').textContent = songs.length;
  $('hsWaitCount').textContent = waiting.length;

  const cnt = document.querySelector('.nav[data-view="headset"] .cnt');
  if (cnt) {
    const n = waiting.length;
    cnt.textContent = n ? String(n) : '';
    cnt.hidden = !n;
    cnt.title = n ? n + (n === 1 ? ' song still to copy to the headset' : ' songs still to copy to the headset') : '';
  }

  const onList = $('hsSongs');
  onList.innerHTML = '';
  if (!songs.length) onList.innerHTML = '<p class="hs-empty">Nothing on the headset yet.</p>';
  songs.forEach((s) => onList.appendChild(hsRow(s)));

  const waitList = $('hsWaiting');
  waitList.innerHTML = '';
  if (!waiting.length) {
    waitList.innerHTML = '<p class="hs-empty">Everything from the output folder is already on the headset.</p>';
  }
  waiting.forEach((s) => waitList.appendChild(hsRow(s)));

  const ready = !!state.ready;
  const send = $('hsSend');
  send.disabled = hs.busy || !ready || !waiting.length;
  send.querySelector('span').textContent = !waiting.length
    ? 'NOTHING TO COPY'
    : `COPY ${waiting.length} ${waiting.length === 1 ? 'SONG' : 'SONGS'} TO HEADSET`;
  $('hsRefresh').disabled = hs.busy;
  markOnGoggles();
}

// The songs on the goggles also get a small mark on their cards in the
// library, so it is clear which ones would be sent for nothing.
function markOnGoggles() {
  const on = new Set(((hs.list && hs.list.songs) || []).map((s) => String(s.name).replace(/\.indies$/i, '').toLowerCase()));
  document.querySelectorAll('#libGrid .lib-file').forEach((row) => {
    row.classList.toggle('on-gog', on.has(String(row.dataset.name || '').toLowerCase()));
  });
}

async function loadHeadset(now) {
  if (typeof goHeadsetList !== 'function') return;
  try {
    if (now && typeof goGogglesNow === 'function') await goGogglesNow();
    hsPaint(await goHeadsetList());
  } catch (err) {
    hsPaint({ state: { state: 'error', title: 'Headset check failed', detail: String(err || 'Unknown problem') } });
  }
}

async function hsSendAll() {
  const list = (hs.list && hs.list.missing) || [];
  if (hs.busy || !list.length) return;
  hs.busy = true;
  hsPaint(hs.list);
  const note = $('hsProgress');
  let done = 0;
  try {
    for (const song of list) {
      note.textContent = `Copying ${done + 1} of ${list.length} — ${song.name}`;
      await goSendSong(song.name);
      done += 1;
    }
    note.textContent = done === 1 ? 'One song copied to the headset.' : `${done} songs copied to the headset.`;
    toast(done === 1 ? 'Song copied to the headset' : `${done} songs copied to the headset`);
  } catch (err) {
    note.textContent = `Stopped after ${done} of ${list.length}.`;
    toast('The copy stopped — check the cable and try again', 'bad');
  }
  hs.busy = false;
  await loadHeadset(true);
}


/* ---------- files on the headset ---------- */

// The same kind of window Explorer gives for a disk: walk into folders, look
// at what is there, remove what is no longer wanted. It works over the cable,
// so nothing has to be copied to the PC first.
const hsFiles = { at: '', folder: null };

function hsCrumbPaint(folder) {
  const box = $('hsCrumbs');
  if (!box) return;
  box.innerHTML = '';
  const full = String((folder && folder.path) || '/');
  // The headset calls the memory card "/storage/emulated/0"; people call it
  // "Memory card". The trail starts there, so the system's own corners
  // (acct, apex, config…) do not stand in the way.
  const shared = '/storage/emulated/0';
  const inShared = full === shared || full.startsWith(shared + '/');
  const rootAt = inShared ? shared : '/';
  const rest = inShared ? full.slice(shared.length) : full;
  const parts = rest.split('/').filter(Boolean);
  const addCrumb = (label, target, last) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'crumb' + (last ? ' here' : '');
    b.textContent = label;
    b.title = target;
    b.onclick = () => hsFilesLoad(target);
    box.appendChild(b);
    if (!last) {
      const sep = document.createElement('span');
      sep.className = 'crumb-sep';
      sep.textContent = '/';
      box.appendChild(sep);
    }
  };
  addCrumb(inShared ? 'Memory card' : 'Headset', rootAt, parts.length === 0);
  parts.forEach((part, i) => addCrumb(part, rootAt + '/' + parts.slice(0, i + 1).join('/'), i === parts.length - 1));
}

function hsFileRow(entry, folder) {
  const row = document.createElement('div');
  row.className = 'file-row' + (entry.dir ? ' is-dir' : '');
  const base = String((folder && folder.path) || '/').replace(/\/+$/, '');
  const full = base + '/' + entry.name;
  const icon = entry.dir
    ? '<svg viewBox="0 0 24 24"><path d="M3 7h6l2 2h10v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1Z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg>'
    : '<svg viewBox="0 0 24 24"><path d="M6 3h8l4 4v14H6z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><path d="M14 3v4h4" fill="none" stroke="currentColor" stroke-width="1.7"/></svg>';
  row.innerHTML = '<span class="file-icon">' + icon + '</span>' +
    '<span class="file-name"></span>' +
    '<span class="file-meta">' + (entry.dir ? 'folder' : bytes(entry.size)) + '</span>' +
    '<span class="file-when"></span>';
  row.querySelector('.file-name').textContent = entry.name;
  row.querySelector('.file-when').textContent = entry.when || '';
  if (entry.dir) {
    row.tabIndex = 0;
    row.title = 'Open this folder';
    row.onclick = () => hsFilesLoad(full);
    row.onkeydown = (ev) => { if (ev.code === 'Enter') hsFilesLoad(full); };
  }
  if (folder && folder.canDelete) {
    const del = document.createElement('button');
    del.type = 'button';
    del.className = 'file-del';
    del.textContent = 'Delete';
    del.title = 'Remove ' + entry.name + ' from the headset';
    let armed = 0;
    del.onclick = async (ev) => {
      ev.stopPropagation();
      if (!armed) {
        del.textContent = 'Delete?';
        del.classList.add('armed');
        armed = setTimeout(() => {
          armed = 0;
          del.textContent = 'Delete';
          del.classList.remove('armed');
        }, 4000);
        return;
      }
      clearTimeout(armed);
      armed = 0;
      del.disabled = true;
      try {
        await goHeadsetDelete(full);
        toast('Deleted ' + entry.name + ' from the headset');
        hsFilesLoad(folder.path);
        loadHeadset(true);
      } catch (err) {
        del.disabled = false;
        del.textContent = 'Delete';
        del.classList.remove('armed');
        toast(String(err || 'The headset refused to delete it'), 'bad');
      }
    };
    row.appendChild(del);
  }
  return row;
}

async function hsFilesLoad(where) {
  if (typeof goHeadsetFiles !== 'function') return;
  const box = $('hsFiles');
  const note = $('hsFilesNote');
  if (!box) return;
  box.innerHTML = '<p class="hs-empty">Reading the headset…</p>';
  let folder;
  try {
    folder = await goHeadsetFiles(where || '');
  } catch (err) {
    box.innerHTML = '';
    if (note) note.textContent = String(err || 'The headset did not answer.');
    return;
  }
  hsFiles.at = (folder && folder.path) || where || '';
  hsFiles.folder = folder || null;
  if (note) {
    note.textContent = (folder && folder.problem)
      ? folder.problem
      : (folder && folder.free ? 'Room left on the headset: ' + folder.free : '');
  }
  hsCrumbPaint(folder);
  box.innerHTML = '';
  if (folder && folder.parent && !folder.problem) {
    const up = document.createElement('div');
    up.className = 'file-row is-up';
    up.tabIndex = 0;
    up.innerHTML = '<span class="file-icon">↑</span><span class="file-name">Up one folder</span>';
    up.onclick = () => hsFilesLoad(folder.parent);
    up.onkeydown = (ev) => { if (ev.code === 'Enter') hsFilesLoad(folder.parent); };
    box.appendChild(up);
  }
  const entries = (folder && folder.entries) || [];
  if (!entries.length && folder && !folder.problem) {
    box.insertAdjacentHTML('beforeend', '<p class="hs-empty">This folder is empty.</p>');
  }
  entries.forEach((e) => box.appendChild(hsFileRow(e, folder)));
}

$('hsGoSongs').onclick = () => hsFilesLoad('');
// "/sdcard" is only a shortcut to the memory card; asking for it by that name
// gives a single line about the shortcut instead of the folders on the card.
$('hsGoSd').onclick = () => hsFilesLoad('/storage/emulated/0');
$('hsGoRoot').onclick = () => hsFilesLoad('/');

$('hsRefresh').onclick = () => { loadHeadset(true); hsFilesLoad(hsFiles.at); };
$('hsSend').onclick = () => hsSendAll();
$('hsState').onclick = () => loadHeadset(true);

async function boot() {
  gogCheck();
  gogWatch();
  state = (await goState()) || state;
  showView('build');
  render();
  loadSettingsPanel();
  if (typeof goLibrary === 'function') loadLibrary().catch(() => {});
  await goScan();
  refreshDownloads();
  setTimeout(() => checkUpdates(true), 2000);
}

/* Preview in a plain browser (no Go behind it) shows the layout only. */
if (typeof goState !== 'function') {
  document.documentElement.classList.add('preview-mode');
  state = {
    busy: false,
    logs: ['Preview mode — the program itself is not running.'],
    packs: [
      { name: 'Rammstein - Deutschland', kind: 'con', state: 'done', out: 'Rammstein - Deutschland.indies', message: '' },
      { name: 'Soen - Monarch', kind: 'sng', state: 'working', message: 'Reading the pack…' },
      { name: 'Avatar - The Eagle Has Landed', kind: 'zip', state: 'queued' },
      { name: 'Ghost - Square Hammer', kind: 'folder', state: 'skipped', message: 'No playable notes found inside this pack.' },
    ],
    settings: { inputDir: 'C:\\Users\\raf\\Music\\PACKS', outputDir: 'C:\\Users\\raf\\Music\\Indies', fetchCovers: true, keepPreview: true, quality: 60 },
  };
  window.__previewLibrary = [
    { name: 'Rammstein - Deutschland.indies', size: 24 * 1024 * 1024, mod: 1767225600, art: '', title: 'Rammstein - Deutschland', artist: 'Rammstein' },
    { name: 'Soen - Monarch.indies', size: 18 * 1024 * 1024, mod: 1767139200, art: '', title: 'Soen - Monarch', artist: 'Soen' },
  ];
  showView('build');
  render();
  loadSettingsPanel();
  loadLibrary();
  gogPaint({ state: 'ready', title: 'Quest 3 ready', detail: '2 songs are already on it.' });
  charts.hits = [
    {
      artist: 'Avatar', title: "Don't Go In The Forest", album: 'Black Waltz', year: 2012, length: 214,
      format: 'clone hero', size: 10451658, downloads: 412, cover: '', video: '', page: 'https://rhythmverse.co',
      canGet: true, why: '', link: '/download_file/x/y/z',
    },
    {
      artist: 'Rammstein', title: 'Deutschland', album: 'Untitled', year: 2019, length: 322,
      format: 'clone hero', size: 0, downloads: 1980, cover: '', video: '', page: 'https://rhythmverse.co',
      canGet: false, why: 'The file sits on a Drive folder, which this program cannot open.', link: 'https://drive.google.com/drive/folders/x',
    },
  ];
  charts.total = 21;
  charts.more = true;
  chartRender();
  renderDownloads([
    { artist: 'Avatar', title: "Don't Go In The Forest", state: 'downloading', done: 4800000, total: 10451658 },
  ]);
} else {
  boot().catch((err) => {
    $('pageSub').textContent = 'The window could not start: ' + err;
    document.title = 'Indies Builder — error';
  });
}
