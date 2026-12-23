(function () {
  var saved = null;
  try {
    saved = window.localStorage.getItem('waygate.theme');
  } catch {
    // Ignore storage access errors in restricted contexts.
  }
  var theme = 'dark';
  if (saved === 'light' || saved === 'dark') {
    theme = saved;
  } else if (
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-color-scheme: light)').matches
  ) {
    theme = 'light';
  }
  var root = document.documentElement;
  root.setAttribute('data-theme', theme);
  root.classList.toggle('dark', theme === 'dark');
  root.classList.toggle('light', theme === 'light');
  var colorScheme = document.querySelector('meta[name="color-scheme"]');
  if (colorScheme) {
    colorScheme.setAttribute('content', theme);
  }
  var themeColor = document.querySelector('meta[name="theme-color"]');
  if (themeColor) {
    themeColor.setAttribute('content', theme === 'light' ? '#f4f7fb' : '#0b111e');
  }
})();
