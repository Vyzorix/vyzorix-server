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
