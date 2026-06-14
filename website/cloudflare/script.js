const header = document.querySelector('[data-header]');
const nav = document.querySelector('[data-nav]');
const navToggle = document.querySelector('[data-nav-toggle]');
const navLinks = Array.from(document.querySelectorAll('.site-nav a'));
const navTargets = navLinks.map(link => {
  const id = link.getAttribute('href')?.replace('#', '');
  return { id, link, section: id ? document.getElementById(id) : null };
});
const revealItems = Array.from(document.querySelectorAll('.reveal'));
const carousel = document.querySelector('[data-gallery-carousel]');
const caseSwitcher = document.querySelector('[data-case-switcher]');
const featureSwitcher = document.querySelector('[data-feature-switcher]');
const logoStage = document.querySelector('[data-logo-stage]');
const logoMark = document.querySelector('.hero-title-logo-mark');
const AUTOPLAY_MS = 5600;
let scrollTicking = false;
let logoMeasureTicking = false;

function updateHeaderState() {
  if (!header) return;
  header.classList.toggle('is-scrolled', window.scrollY > 8);
}

function closeNav() {
  if (!nav || !navToggle) return;
  nav.classList.remove('is-open');
  navToggle.setAttribute('aria-expanded', 'false');
}

function setActiveLink() {
  const fromTop = window.scrollY + 130;
  let activeId = '';

  for (const { id, section } of navTargets) {
    if (section && section.offsetTop <= fromTop) {
      activeId = id;
    }
  }

  for (const { id, link } of navTargets) {
    link.classList.toggle('is-active', Boolean(id && id === activeId));
  }
}

function scheduleScrollWork() {
  if (scrollTicking) return;
  scrollTicking = true;

  window.requestAnimationFrame(() => {
    updateHeaderState();
    setActiveLink();
    scrollTicking = false;
  });
}

if (navToggle && nav) {
  navToggle.addEventListener('click', () => {
    const nextOpen = !nav.classList.contains('is-open');
    nav.classList.toggle('is-open', nextOpen);
    navToggle.setAttribute('aria-expanded', String(nextOpen));
  });
}

function setupHeroLogoMotion() {
  if (!logoStage || !logoMark) return;

  const targetKeys = ['you', 't', 'a', 'b', 'w', 'r'];
  const targets = targetKeys.reduce((map, key) => {
    map[key] = document.querySelector(`[data-logo-target="${key}"]`);
    return map;
  }, {});

  function measure() {
    const stageRect = logoStage.getBoundingClientRect();
    const markWidth = logoMark.offsetWidth;
    const markHeight = logoMark.offsetHeight;
    if (!stageRect.width || !markWidth || !markHeight) return;

    const points = {};
    for (const key of targetKeys) {
      const target = targets[key];
      if (!target) return;

      const rect = target.getBoundingClientRect();
      points[key] = {
        x: rect.left - stageRect.left + rect.width / 2 - markWidth / 2,
        y: rect.top - stageRect.top - markHeight * 0.86
      };
    }

    for (const [key, point] of Object.entries(points)) {
      logoMark.style.setProperty(`--logo-${key}-x`, `${point.x.toFixed(2)}px`);
      logoMark.style.setProperty(`--logo-${key}-y`, `${point.y.toFixed(2)}px`);
    }
  }

  function scheduleMeasure() {
    if (logoMeasureTicking) return;
    logoMeasureTicking = true;
    window.requestAnimationFrame(() => {
      measure();
      logoMeasureTicking = false;
    });
  }

  measure();
  window.addEventListener('resize', scheduleMeasure, { passive: true });

  if (document.fonts?.ready) {
    document.fonts.ready.then(scheduleMeasure);
  }

  if ('ResizeObserver' in window) {
    const observer = new ResizeObserver(scheduleMeasure);
    observer.observe(logoStage);
  }
}

for (const link of navLinks) {
  link.addEventListener('click', closeNav);
}

if ('IntersectionObserver' in window) {
  const observer = new IntersectionObserver(
    entries => {
      for (const entry of entries) {
        if (entry.isIntersecting) {
          entry.target.classList.add('is-visible');
          observer.unobserve(entry.target);
        }
      }
    },
    { rootMargin: '0px 0px -10% 0px', threshold: 0.12 }
  );

  for (const item of revealItems) {
    observer.observe(item);
  }
} else {
  for (const item of revealItems) {
    item.classList.add('is-visible');
  }
}

function setupGalleryCarousel() {
  if (!carousel) return;

  const image = carousel.querySelector('[data-gallery-image]');
  const title = carousel.querySelector('[data-gallery-title]');
  const description = carousel.querySelector('[data-gallery-description]');
  const count = carousel.querySelector('[data-gallery-count]');
  const progress = carousel.querySelector('[data-gallery-progress]');
  const previous = carousel.querySelector('[data-gallery-prev]');
  const next = carousel.querySelector('[data-gallery-next]');
  const thumbs = Array.from(carousel.querySelectorAll('[data-gallery-index]'));
  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  if (!image || !title || !description || !count || thumbs.length === 0) return;

  const slides = thumbs.map(thumb => ({
    src: thumb.dataset.src || '',
    title: thumb.dataset.title || '',
    description: thumb.dataset.description || '',
    alt: thumb.dataset.alt || '',
  }));
  let activeIndex = 0;
  let timer = 0;
  let carouselVisible = !('IntersectionObserver' in window);
  let userPaused = false;

  function restartProgress() {
    if (!progress || reduceMotion) return;
    carousel.classList.remove('is-playing');
    void progress.offsetWidth;
    carousel.classList.add('is-playing');
  }

  function setActiveThumb(index) {
    thumbs.forEach((thumb, thumbIndex) => {
      const active = thumbIndex === index;
      thumb.classList.toggle('is-active', active);
      thumb.setAttribute('aria-selected', String(active));
    });
  }

  function setSlide(index) {
    const nextIndex = (index + slides.length) % slides.length;
    const slide = slides[nextIndex];
    activeIndex = nextIndex;
    carousel.classList.add('is-swapping');

    window.setTimeout(() => {
      image.setAttribute('src', slide.src);
      image.setAttribute('alt', slide.alt);
      title.textContent = slide.title;
      description.textContent = slide.description;
      count.textContent = `${String(nextIndex + 1).padStart(2, '0')} / ${String(slides.length).padStart(2, '0')}`;
      setActiveThumb(nextIndex);
      carousel.classList.remove('is-swapping');
      restartProgress();
    }, 120);
  }

  function stopAutoplay() {
    if (timer) {
      window.clearInterval(timer);
      timer = 0;
    }
    carousel.classList.remove('is-playing');
  }

  function startAutoplay() {
    if (reduceMotion || timer || userPaused || !carouselVisible) return;
    restartProgress();
    timer = window.setInterval(() => {
      setSlide(activeIndex + 1);
    }, AUTOPLAY_MS);
  }

  function syncAutoplay() {
    if (carouselVisible && !userPaused) {
      startAutoplay();
    } else {
      stopAutoplay();
    }
  }

  previous?.addEventListener('click', () => {
    stopAutoplay();
    setSlide(activeIndex - 1);
    syncAutoplay();
  });

  next?.addEventListener('click', () => {
    stopAutoplay();
    setSlide(activeIndex + 1);
    syncAutoplay();
  });

  thumbs.forEach((thumb, index) => {
    thumb.addEventListener('click', () => {
      stopAutoplay();
      setSlide(index);
      syncAutoplay();
    });
  });

  carousel.addEventListener('mouseenter', () => {
    userPaused = true;
    stopAutoplay();
  });
  carousel.addEventListener('mouseleave', () => {
    userPaused = false;
    syncAutoplay();
  });
  carousel.addEventListener('focusin', () => {
    userPaused = true;
    stopAutoplay();
  });
  carousel.addEventListener('focusout', () => {
    userPaused = false;
    syncAutoplay();
  });

  if ('IntersectionObserver' in window) {
    const carouselObserver = new IntersectionObserver(
      entries => {
        carouselVisible = entries.some(entry => entry.isIntersecting);
        syncAutoplay();
      },
      { threshold: 0.16 }
    );
    carouselObserver.observe(carousel);
  }

  setActiveThumb(activeIndex);
  syncAutoplay();
}

function setupFeatureSwitcher() {
  if (!featureSwitcher) return;

  const tabs = Array.from(document.querySelectorAll('[data-feature-tab]'));
  const panels = Array.from(featureSwitcher.querySelectorAll('[data-feature-panel]'));
  if (tabs.length === 0 || panels.length === 0) return;

  function setActiveFeature(index) {
    tabs.forEach(tab => {
      const active = Number(tab.dataset.featureTab) === index;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', String(active));
    });

    panels.forEach(panel => {
      const active = Number(panel.dataset.featurePanel) === index;
      panel.classList.toggle('is-active', active);
      panel.hidden = !active;
    });
  }

  tabs.forEach(tab => {
    tab.addEventListener('click', () => {
      setActiveFeature(Number(tab.dataset.featureTab));
    });
  });

  setActiveFeature(0);
}

function setupCaseSwitcher() {
  if (!caseSwitcher) return;

  const tabs = Array.from(document.querySelectorAll('[data-case-tab]'));
  const panels = Array.from(caseSwitcher.querySelectorAll('[data-case-panel]'));
  if (tabs.length === 0 || panels.length === 0) return;

  function setActiveCase(index) {
    tabs.forEach(tab => {
      const active = Number(tab.dataset.caseTab) === index;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', String(active));
    });

    panels.forEach(panel => {
      const active = Number(panel.dataset.casePanel) === index;
      panel.classList.toggle('is-active', active);
      panel.hidden = !active;
    });
  }

  tabs.forEach(tab => {
    tab.addEventListener('click', () => {
      setActiveCase(Number(tab.dataset.caseTab));
    });
  });

  setActiveCase(0);
}

window.addEventListener('scroll', scheduleScrollWork, { passive: true });

updateHeaderState();
setActiveLink();
setupHeroLogoMotion();
setupCaseSwitcher();
setupFeatureSwitcher();
setupGalleryCarousel();
