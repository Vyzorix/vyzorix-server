function initTypewriter() {
  const line = document.querySelector('[data-type-line]');
  if (!line) return;
  const text = line.textContent || '';
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  line.textContent = '';
  let index = 0;
  const type = () => {
    if (index > text.length) return;
    line.textContent = text.slice(0, index);
    index += 1;
    window.setTimeout(type, 38);
  };
  window.setTimeout(type, 700);
}
