import { DEFAULT_THEME_STYLE, isThemeStyle } from './palettes';
import { installThemeStylesheet } from './theme-tokens';

const media = window.matchMedia('(prefers-color-scheme: light)');
export function themePreference() {
  const style = localStorage.getItem('relay.palette');
  const mode = localStorage.getItem('relay.mode');
  return {
    style: isThemeStyle(style) ? style : DEFAULT_THEME_STYLE,
    mode: mode === 'system' || mode === 'light' ? mode : 'dark',
  };
}

function applyTheme() {
  const { mode, style } = themePreference();
  const root = document.documentElement;
  root.dataset.theme =
    mode === 'system' ? (media.matches ? 'light' : 'dark') : mode;
  if (style === DEFAULT_THEME_STYLE) delete root.dataset.styleTheme;
  else root.dataset.styleTheme = style;
}

export function chooseTheme(mode: string, style: string) {
  localStorage.setItem('relay.mode', mode);
  localStorage.setItem('relay.palette', style);
  applyTheme();
}

export function initializeTheme() {
  installThemeStylesheet();
  applyTheme();
  media.addEventListener('change', applyTheme);
  window.addEventListener('storage', applyTheme);
}
