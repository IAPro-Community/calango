// Aplica o tema salvo antes da primeira pintura (sem flash). O CSP do daemon só permite
// script externo, por isso este arquivo existe em vez de um <script> inline.
(function () {
  var preference = 'dark';
  try {
    var saved = window.localStorage.getItem('calango.theme');
    if (saved === 'light' || saved === 'system') {
      preference = saved;
    }
  } catch (error) {
    preference = 'dark';
  }
  var theme = preference;
  if (preference === 'system') {
    var query = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)');
    theme = query && query.matches ? 'light' : 'dark';
  }
  document.documentElement.setAttribute('data-theme', theme);
  document.documentElement.style.colorScheme = theme;
})();