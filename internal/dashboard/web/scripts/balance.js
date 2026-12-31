// Head of the view: what is shown, its balance, how it moved and the range's figures.
function renderHead() {
  for (const b of document.querySelectorAll('[data-range]')) b.setAttribute('aria-pressed', b.dataset.range === state.range);
  const all = !state.sel, t = state.totals, d = current();
  const s = all ? null : state.streamers.find(x => x.name === state.sel);
  const live = d && d.series.length > 0;
  const name = $('d-name'), title = all ? 'All channels' : state.sel;
  text(name, title);
  if (s) name.href = 'https://www.twitch.tv/' + encodeURIComponent(s.name); else name.removeAttribute('href');
  $('d-state').replaceChildren(...(s ? [dotOf(s), presence(s)]
    : all && t ? [fmt(t.online) + ' of ' + fmt(t.count) + ' online'] : []));
  $('d-json').href = apiURL(state.sel, state.range);
  text($('d-label'), all ? 'Total balance' : 'Balance');
  const points = all ? t?.points : s?.points, session = all ? t?.session_gain : s?.session_gain;
  text($('d-points'), points == null ? '–' : fmt(points));
  const delta = $('d-delta');
  if (live) delta.replaceChildren(el('span', { className: 'num ' + cls(d.stats.gain), textContent: d.stats.gain ? signed(d.stats.gain) : 'No change' }), ' ' + RANGE_LONG[d.range]);
  else delta.replaceChildren();
  const stats = [
    ['Low, ' + RANGE_SHORT[state.range], live ? fmt(d.stats.min) : '–'],
    ['High, ' + RANGE_SHORT[state.range], live ? fmt(d.stats.max) : '–'],
    ['This session', session == null ? '–' : signed(session), session ? cls(session) : ''],
  ];
  $('d-stats').replaceChildren(...stats.map(([label, value, tone]) =>
    el('div', null, el('dt', { textContent: label }), el('dd', { className: 'num ' + (tone || ''), textContent: value }))));
  document.title = (points == null ? '' : fmt(points) + ' · ') + title + ' · Channel Points Miner';
}
