// All channels together: each one's balance and how far it moved in the range,
// the one that gained most first. A name opens that channel.
let chSig = '';
function renderChannels() {
  const d = state.sel ? null : current(), chans = d?.channels || [];
  $('channels').hidden = !chans.length;
  const sig = d ? JSON.stringify([d.range, chans]) : '';
  if (sig === chSig) return;
  chSig = sig;
  if (!chans.length) return;
  text($('ch-col'), 'Change, ' + RANGE_SHORT[d.range]);
  const moved = chans.filter(c => c.gain).length;
  text($('ch-n'), moved ? fmt(moved) + ' of ' + fmt(chans.length) + ' moved' : 'None moved ' + RANGE_LONG[d.range].replace('all time', 'yet'));
  const most = Math.max(1, ...chans.map(c => Math.abs(c.gain)));
  $('ch-rows').replaceChildren(...chans.map(c => {
    const who = el('button', { type: 'button', className: 'who', title: presence(c) }, dotOf(c), c.name);
    who.onclick = () => select(c.name);
    const bar = el('i');
    bar.style.width = c.gain ? Math.max(1, Math.round(100 * Math.abs(c.gain) / most)) + '%' : '0';
    return el('tr', null,
      el('th', { scope: 'row' }, who),
      el('td', { className: 'num', textContent: fmt(c.points) }),
      el('td', { className: 'num ' + cls(c.gain), textContent: c.gain ? signed(c.gain) : '–' }),
      el('td', { className: 'meter' + (c.gain < 0 ? ' neg' : '') }, bar));
  }));
}
// Which sections belong to the view: one channel has its activity, all of them
// together have the ranking and the bet totals.
function renderSections() {
  $('activity').hidden = !state.sel;
  renderChannels(); renderLog(); renderBets();
}
