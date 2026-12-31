// Sidebar: all channels together, then each channel, with a filter and a sort.
function sorted() {
  const by = { points: (a, b) => b.points - a.points, gain: (a, b) => b.session_gain - a.session_gain, name: () => 0 }[state.sort];
  const q = state.q;
  return state.streamers.filter(s => !q || s.name.includes(q)).sort((a, b) => by(a, b) || a.name.localeCompare(b.name));
}
const list = $('list'), rows = new Map(), allRow = $('all');
const emptyRow = el('li', { className: 'empty' });
const rowOf = name => name ? rows.get(name)?.btn : allRow;
function renderSide() {
  const t = state.totals;
  if (t) {
    text($('t-points'), fmt(t.points));
    text($('t-count'), fmt(t.count) + (t.count === 1 ? ' channel' : ' channels'));
  }
  allRow.setAttribute('aria-current', !state.sel);
  for (const b of document.querySelectorAll('[data-sort]')) b.setAttribute('aria-pressed', b.dataset.sort === state.sort);
  const items = sorted(), gain = state.sort === 'gain';
  let nodes;
  if (!items.length) {
    text(emptyRow, state.streamers.length ? 'No channel matches' : 'No channels yet, they appear once the miner has loaded them');
    nodes = [emptyRow];
  } else nodes = items.map(s => {
    let r = rows.get(s.name);
    if (!r) {
      const val = el('span', { className: 'val num' });
      const btn = el('button', { type: 'button', className: 'row' }, el('span', { className: 'dot' }), el('span', { className: 'nm', textContent: s.name }), el('span', { className: 'lead' }), val);
      btn.dataset.name = s.name;
      rows.set(s.name, r = { li: el('li', null, btn), btn, val });
    }
    text(r.val, gain ? signed(s.session_gain) : fmt(s.points));
    r.val.className = 'val num ' + (gain ? cls(s.session_gain) : '');
    r.btn.classList.toggle('on', s.online);
    r.btn.classList.toggle('watched', s.watching);
    r.btn.title = presence(s);
    r.btn.setAttribute('aria-current', s.name === state.sel);
    return r.li;
  });
  // Rows are reused; the DOM is only touched when the order really changed.
  const cur = list.children;
  let same = cur.length === nodes.length;
  for (let i = 0; same && i < nodes.length; i++) same = cur[i] === nodes[i];
  if (!same) list.replaceChildren(...nodes);
}
// select shows one channel, or all of them together when name is null.
function select(name) {
  name = name || null;
  if (name === state.sel) return;
  state.sel = name; state.hover = null; state.logN = LOG_PAGE;
  history.replaceState(null, '', name ? '#' + encodeURIComponent(name) : location.pathname + location.search);
  renderSide();
  rowOf(name)?.scrollIntoView({ block: 'nearest' });
  show(PREFETCH_MAX_AGE).catch(() => {});
}
function setRange(range) {
  if (state.range === range) return;
  state.range = range; store.set('range', range); state.hover = null; state.logN = LOG_PAGE;
  show(PREFETCH_MAX_AGE).catch(() => {});
}
// step moves the selection down or up the list. Above the first channel is all of them.
function step(dir) {
  const names = [null, ...sorted().map(s => s.name)], i = Math.max(0, names.indexOf(state.sel));
  const next = names[Math.max(0, Math.min(names.length - 1, i + dir))];
  select(next);
  return next;
}
allRow.onclick = () => select(null);
allRow.onpointerenter = () => warm(null, state.range);
list.onclick = e => { const b = e.target.closest('button[data-name]'); if (b) select(b.dataset.name); };
let warmTimer = 0;
list.onpointerover = e => {
  const b = e.target.closest('button[data-name]');
  clearTimeout(warmTimer);
  if (b) warmTimer = setTimeout(warm, 70, b.dataset.name, state.range);
};
document.querySelector('.side').addEventListener('keydown', e => {
  if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || !e.target.closest('.row')) return;
  e.preventDefault();
  rowOf(step(e.key === 'ArrowDown' ? 1 : -1))?.focus();
});
const q = $('q');
q.oninput = () => { state.q = q.value.trim().toLowerCase(); renderSide(); };
q.onkeydown = e => {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); step(e.key === 'ArrowDown' ? 1 : -1); }
  else if (e.key === 'Enter') { const f = sorted()[0]; if (f) select(f.name); }
  else if (e.key === 'Escape') { q.value = ''; q.oninput(); q.blur(); }
};
for (const b of document.querySelectorAll('[data-sort]')) b.onclick = () => { state.sort = b.dataset.sort; store.set('sort', state.sort); renderSide(); };
for (const b of document.querySelectorAll('[data-range]')) {
  b.onclick = () => setRange(b.dataset.range);
  b.onpointerenter = () => warm(state.sel, b.dataset.range);
}
addEventListener('hashchange', () => select(safeHash()));
