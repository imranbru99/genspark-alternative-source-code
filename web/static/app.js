(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const order = $('#order');
  if (order) {
    const sync = () => { $('.topics', order).hidden = !order.wiki.checked; $('.lookpick', order).hidden = order.kind.value !== 'deck'; };
    // a refused order comes back with everything that was typed
    try { const kept = JSON.parse(sessionStorage.getItem('order') || 'null'); sessionStorage.removeItem('order'); if (kept && $('.flash.bad')) for (const [k, v] of kept) { const f = order.elements[k]; if (!f) continue; if (f.type === 'checkbox') f.checked = true; else f.value = v; } } catch { }
    order.addEventListener('submit', () => { try { sessionStorage.setItem('order', JSON.stringify([...new FormData(order)])); } catch { } });
    order.addEventListener('change', sync); sync();
  }
  const busy = $('[data-busy]');
  if (busy) {
    const id = +busy.dataset.busy, list = $('#moves'), draft = $('#draft');
    window.live.addEventListener('piece', e => {
      const d = JSON.parse(e.data); if (d.id !== id) return;
      if (d.what === 'state') location.reload();
      if (d.what === 'move') { if ([...list.children].at(-1)?.textContent === d.text) return; $$('.now', list).forEach(l => { l.className = 'done'; if (l.textContent === 'Waiting for its turn') l.remove(); }); const l = document.createElement('li'); l.className = 'now'; l.textContent = d.text; list.append(l); }
      if (d.what === 'draft') { if (d.text) { draft.classList.add('raw'); draft.textContent = d.text; draft.scrollTop = draft.scrollHeight; } else draft.textContent = d.size.toLocaleString('en') + ' characters written'; }
    });
    // in case an event was missed
    setInterval(async () => { try { const t = await (await fetch(location.href)).text(); if (!t.includes('data-busy=')) location.reload(); } catch { } }, 5000);
  }
  const value = s => { const m = s.replace(/\[\d+\]/g, '').match(/-?\d[\d.,']*/); return m ? parseFloat(m[0].replace(/[,'](?=\d{3})/g, '').replace(',', '.')) : NaN; };
  $$('.result table.data, .lone table.data').forEach(t => $$('th', t).forEach((h, i) => {
    h.tabIndex = 0; h.setAttribute('aria-sort', 'none');
    const sort = () => {
      const up = h.getAttribute('aria-sort') !== 'ascending'; $$('th', t).forEach(x => x.setAttribute('aria-sort', 'none')); h.setAttribute('aria-sort', up ? 'ascending' : 'descending');
      const rows = $$('tbody tr', t), text = r => r.cells[i].textContent.trim(), num = rows.every(r => !text(r) || /^\D{0,3}\d/.test(text(r)));
      rows.sort((a, b) => (num ? (value(text(a)) || 0) - (value(text(b)) || 0) : text(a).localeCompare(text(b))) * (up ? 1 : -1)); t.tBodies[0].append(...rows);
    };
    h.onclick = sort; h.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); sort(); } };
  }));
  const box = $('#slides');
  if (box) {
    const show = async f => { const d = new URLSearchParams({ n: [...box.children].indexOf(f) }); for (const k of ['layout', 'slide', 'body']) d.set(k, $(`[name=${k}]`, f).value); const r = await fetch(`/app/pieces/${box.dataset.piece}/preview`, { method: 'POST', body: d }); if (r.ok) $('.look', f).innerHTML = await r.text(); };
    let wait; box.addEventListener('input', e => { clearTimeout(wait); wait = setTimeout(() => show(e.target.closest('.slidebox')), 350); });
    const all = () => [...box.children].forEach(show);
    document.addEventListener('click', e => {
      const b = e.target.closest('button'), f = b?.closest('.slidebox'); if (!b) return;
      if ('up' in b.dataset && f.previousElementSibling) f.previousElementSibling.before(f); else if ('down' in b.dataset && f.nextElementSibling) f.nextElementSibling.after(f); else if ('cut' in b.dataset) f.remove(); else if ('add' in b.dataset) { box.append($('#blank').content.cloneNode(true)); $('[name=slide]', box.lastElementChild).focus(); } else return;
      all();
    });
    all();
  }
  const grid = $('#grid');
  if (grid) {
    const g = JSON.parse(grid.dataset.grid), out = $('[name=grid]');
    const cell = (v, set, label) => { const t = document.createElement('textarea'); t.rows = 1; t.value = v; t.setAttribute('aria-label', label); t.oninput = () => { set(t.value); keep(); }; return t; };
    const cut = (label, fn) => { const b = document.createElement('button'); b.type = 'button'; b.className = 'cut'; b.textContent = '×'; b.setAttribute('aria-label', label); b.onclick = () => { fn(); draw(); }; return b; };
    const keep = () => { out.value = JSON.stringify(g); };
    const draw = () => {
      keep(); grid.replaceChildren(); const head = grid.createTHead().insertRow(), body = grid.createTBody();
      g.columns.forEach((c, i) => { const h = document.createElement('th'); h.append(cell(c, v => { g.columns[i] = v; }, 'Name of column ' + (i + 1))); if (g.columns.length > 1) h.append(cut('Remove column ' + c, () => { g.columns.splice(i, 1); g.rows.forEach(r => r.splice(i, 1)); })); head.append(h); });
      head.append(document.createElement('th'));
      g.rows.forEach((r, y) => { const l = body.insertRow(); g.columns.forEach((c, x) => l.insertCell().append(cell(r[x] ?? '', v => { r[x] = v; }, `${c}, row ${y + 1}`))); l.insertCell().append(cut('Remove row ' + (y + 1), () => g.rows.splice(y, 1))); });
    };
    $('[data-row]').onclick = () => { g.rows.push(g.columns.map(() => '')); draw(); grid.tBodies[0].lastElementChild.querySelector('textarea').focus(); };
    $('[data-col]').onclick = () => { g.columns.push('New column'); g.rows.forEach(r => r.push('')); draw(); };
    draw();
  }
})();
