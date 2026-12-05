/* scripts/01-header.js */
function initHeader() {
  const header = document.getElementById('site-header');
  if (!header) return;
  const onScroll = () => header.classList.toggle('scrolled', window.scrollY > 8);
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });
  document.querySelectorAll('.menu-panel a').forEach((link) => {
    link.addEventListener('click', () => {
      const menu = link.closest('details');
      if (menu) menu.open = false;
    });
  });
}

/* scripts/02-reveal.js */
function initReveal() {
  const elements = Array.from(document.querySelectorAll('.reveal'));
  if (!elements.length) return;
  if (!('IntersectionObserver' in window)) {
    elements.forEach((el) => el.classList.add('in'));
    return;
  }
  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) return;
        entry.target.classList.add('in');
        observer.unobserve(entry.target);
      });
    },
    { threshold: 0.12, rootMargin: '0px 0px -8% 0px' },
  );
  elements.forEach((el) => observer.observe(el));
}

/* scripts/03-typing.js */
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

/* scripts/04-faq.js */
function initFaq() {
  document.querySelectorAll('.faq-item').forEach((item) => {
    const question = item.querySelector('.faq-q');
    const answer = item.querySelector('.faq-a');
    if (!question || !answer) return;
    question.addEventListener('click', () => {
      const open = item.classList.toggle('open');
      question.setAttribute('aria-expanded', open ? 'true' : 'false');
      answer.style.maxHeight = open ? `${answer.scrollHeight}px` : '0px';
    });
  });
  window.addEventListener('resize', () => {
    document.querySelectorAll('.faq-item.open .faq-a').forEach((answer) => {
      answer.style.maxHeight = `${answer.scrollHeight}px`;
    });
  });
}

/* scripts/05-year.js */
function initYear() {
  const year = new Date().getFullYear();
  document.querySelectorAll('[data-year]').forEach((el) => {
    el.textContent = String(year);
  });
}

/* scripts/06-main.js */
document.addEventListener('DOMContentLoaded', () => {
  initHeader();
  initReveal();
  initTypewriter();
  initFaq();
  initYear();
  initTheme();
});

/* scripts/07-theme.js */
function initTheme() {
  const root = document.documentElement;
  const button = document.getElementById('theme-toggle');
  if (!button) return;
  const apply = () => {
    const dark = root.dataset.theme === 'dark';
    button.setAttribute('aria-label', dark ? 'Switch to light theme' : 'Switch to dark theme');
    button.setAttribute('title', dark ? 'Switch to light theme' : 'Switch to dark theme');
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', dark ? '#12100e' : '#f7f3ee');
  };
  apply();
  button.addEventListener('click', () => {
    const next = root.dataset.theme === 'dark' ? 'light' : 'dark';
    root.dataset.theme = next;
    try { localStorage.setItem('vyzorix-theme', next); } catch (error) {}
    apply();
  });
}
