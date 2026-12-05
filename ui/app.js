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
  library: ['Library', 'Built files', 'What sits in the output folder right now.'],
  sources: ['Sources', 'Where to get packs', 'Sites with custom song packs, ready to download.'],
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

function paintProgress() {
  const { packs, done, skipped, working, waiting } = counts();
  const total = packs.length;
  const finished = done + skipped;
  const pct = total ? Math.round((finished / total) * 100) : 0;

  const bar = $('bar');
  const fill = $('barFill');
  if (bar && fill) {
    fill.style.width = pct + '%';
    bar.classList.toggle('on', !!state.busy && pct < 100);
    bar.classList.toggle('done', pct >= 100);
    bar.setAttribute('aria-valuenow', String(pct));
  }

  let label = 'Idle';
  if (state.busy) label = working ? 'Building ' + working + ' of ' + total : 'Working…';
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
    if (total && state.busy) word = 'Building ' + (working || 1) + ' of ' + total;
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
  ['build', 'library', 'sources', 'settings'].forEach((v) => {
    const el = $('view' + v.charAt(0).toUpperCase() + v.slice(1));
    if (el) el.hidden = v !== name;
  });
  $('pageCrumb').textContent = VIEWS[name][0];
  $('pageTitle').textContent = VIEWS[name][1];
  $('pageSub').textContent = VIEWS[name][2];
  document.body.dataset.view = name;
  if (name !== 'library') closePlayer();
  if (name === 'library') loadLibrary();
  if (name === 'settings') loadSettingsPanel();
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

async function loadLibrary() {
  let files = [];
  if (typeof goLibrary === 'function') files = (await goLibrary()) || [];
  else if (window.__previewLibrary) files = window.__previewLibrary;
  coverByName = {};
  files.forEach((f) => {
    if (f.cover && f.name) coverByName[String(f.name).replace(/\.indies$/i, '').toLowerCase()] = f.cover;
  });
  if (typeof goLibrary === 'function') paintQueue();
  const total = files.reduce((n, f) => n + (f.size || 0), 0);
  const outDir = (state.settings || {}).outputDir || '';
  $('libFolder').textContent = outDir ? shortPath(outDir) : 'Output folder';
  $('libFolder').title = outDir || 'No output folder chosen yet';
  $('libMeta').textContent = files.length
    ? plural(files.length, 'file', 'files') + ' · ' + bytes(total)
    : 'Nothing built yet';

  const grid = $('libGrid');
  grid.innerHTML = '';
  grid.classList.toggle('only-empty', files.length === 0);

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
    return;
  }

  files.forEach((f) => {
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

    const art = row.querySelector('img');
    if (art) art.onerror = () => art.classList.add('broken');
    row.title = 'Play the song';
    row.onclick = () => playSong(f, title, hue, initials, row);
    row.onkeydown = (ev) => {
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
}

$('libRescan').onclick = () => loadLibrary();
$('libOpen').onclick = () => goOpenPath((state.settings || {}).outputDir || '');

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
  $('player').hidden = true;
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
    audio.src = src;
    playing.key = f.path;
    $('plTitle').textContent = title;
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
audio.onended = () => $('player').classList.remove('playing');
audio.onerror = () => {
  if (!audio.getAttribute('src')) return;
  toast('This file has no preview inside', 'bad');
  closePlayer();
};

$('plToggle').onclick = () => {
  if (!audio.getAttribute('src')) return;
  if (audio.paused) audio.play().catch(() => { });
  else audio.pause();
};
$('plClose').onclick = closePlayer;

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

async function boot() {
  state = (await goState()) || state;
  showView('build');
  render();
  loadSettingsPanel();
  if (typeof goLibrary === 'function') loadLibrary().catch(() => {});
  await goScan();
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
} else {
  boot().catch((err) => {
    $('pageSub').textContent = 'The window could not start: ' + err;
    document.title = 'Indies Builder — error';
  });
}
