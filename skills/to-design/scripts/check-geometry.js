// Browser geometry check for TDLE to-design verification.
// Evaluate in the target page's live browser context; result must be an empty array [].
// Mark intentional ellipsis/truncation containers with data-allow-overflow.
(() => {
  const name = (el) =>
    `${el.tagName.toLowerCase()}${el.id ? `#${el.id}` : ''}${
      el.className && typeof el.className === 'string'
        ? `.${el.className.trim().split(/\s+/).join('.')}`
        : ''
    }`;
  const visible = (el) => {
    const s = getComputedStyle(el);
    const r = el.getBoundingClientRect();
    return s.display !== 'none' && s.visibility !== 'hidden' && r.width > 0 && r.height > 0;
  };
  const issues = [];
  for (const el of document.querySelectorAll('body *')) {
    if (!visible(el) || el.closest('[data-allow-overflow]')) continue;
    const s = getComputedStyle(el);
    const scrolls = ['auto', 'scroll'].includes(s.overflowX);
    if (!scrolls && el.scrollWidth > el.clientWidth + 1 && el.textContent.trim()) {
      issues.push({
        kind: 'text-overflow',
        el: name(el),
        scrollWidth: el.scrollWidth,
        clientWidth: el.clientWidth,
      });
    }
  }
  const interactive =
    'a[href],button,input,select,textarea,summary,[role="button"],[role="menuitem"],[role="tab"],[tabindex]:not([tabindex="-1"])';
  for (const parent of new Set([...document.querySelectorAll(interactive)].map((el) => el.parentElement))) {
    if (!parent) continue;
    const kids = [...parent.children].filter((el) => el.matches(interactive) && visible(el));
    for (let i = 0; i < kids.length; i++) {
      for (let j = i + 1; j < kids.length; j++) {
        const a = kids[i].getBoundingClientRect();
        const b = kids[j].getBoundingClientRect();
        const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
        const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
        if (w > 1 && h > 1) issues.push({ kind: 'overlap', a: name(kids[i]), b: name(kids[j]), w, h });
      }
    }
  }
  return issues;
})();
