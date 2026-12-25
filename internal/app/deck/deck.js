(() => {
  const all = [...document.querySelectorAll('.show .sl')]; if (!all.length) return;
  let at = Math.min(all.length, Math.max(1, parseInt(location.hash.slice(1), 10) || 1)) - 1;
  const go = n => { at = Math.max(0, Math.min(all.length - 1, n)); all.forEach((s, i) => s.classList.toggle('on', i === at)); history.replaceState(null, '', '#' + (at + 1)); };
  const act = { next: () => go(at + 1), back: () => go(at - 1), full: () => document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.(), print: () => print() };
  document.querySelectorAll('[data-do]').forEach(b => { b.onclick = e => { e.stopPropagation(); act[b.dataset.do](); }; });
  addEventListener('keydown', e => { if (e.ctrlKey || e.metaKey || e.altKey || e.target.closest?.('button,a')) return; if (['ArrowRight', 'PageDown', ' ', 'Enter'].includes(e.key)) { e.preventDefault(); go(at + 1); } else if (['ArrowLeft', 'PageUp', 'Backspace'].includes(e.key)) { e.preventDefault(); go(at - 1); } else if (e.key === 'Home') go(0); else if (e.key === 'End') go(all.length - 1); else if (e.key === 'f') act.full(); });
  document.addEventListener('click', e => { if (e.target.closest('a,.ctl')) { const m = e.target.closest('a')?.hash; if (m && e.target.closest('.sl')) { e.preventDefault(); go(all.length - 1); } return; } go(at + (e.clientX < innerWidth / 4 ? -1 : 1)); });
  go(at);
})();
