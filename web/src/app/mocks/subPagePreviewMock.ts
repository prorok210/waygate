import tokens from '@/styles/tokens.json';

function escapePreviewHtml(raw: string): string {
  return raw
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

export interface MockSubPagePreviewOptions {
  brand_title?: string;
  brand_subtitle?: string;
  announcement_banner?: string;
  default_theme?: 'system' | 'dark' | 'light';
  default_lang?: 'auto' | 'en' | 'ru';
}

export function buildMockSubPagePreviewHtml(opts?: MockSubPagePreviewOptions): string {
  const title = escapePreviewHtml(opts?.brand_title?.trim() || 'Waygate Access');
  const subtitle = escapePreviewHtml(
    opts?.brand_subtitle?.trim() || 'Fast encrypted profiles for desktop and mobile',
  );
  const banner = opts?.announcement_banner?.trim() ? escapePreviewHtml(opts.announcement_banner.trim()) : '';
  const theme = opts?.default_theme === 'light' ? 'light' : 'dark';
  const lang = opts?.default_lang === 'ru' ? 'ru' : 'en';
  const isLight = theme === 'light';

  const bg = isLight ? 'Canvas' : tokens.color.surface.canvas.$value;
  const card = isLight ? 'Field' : tokens.color.surface.base.$value;
  const border = isLight
    ? 'color-mix(in srgb, CanvasText 14%, transparent)'
    : tokens.color.border.hairline.$value;
  const fg = isLight ? 'CanvasText' : tokens.color.text.primary.$value;
  const muted = isLight ? 'GrayText' : tokens.color.text.secondary.$value;
  const accent = isLight ? tokens.color.accent.action.$value : tokens.color.accent.primary.$value;
  const accentTint = tokens.color.accent.tint.$value;
  const accentBorder = tokens.color.border.pillActive.$value;
  const onPrimary = tokens.color.button.primaryText.$value;

  const themeLabel = isLight
    ? lang === 'ru'
      ? 'Тёмная тема'
      : 'Dark theme'
    : lang === 'ru'
      ? 'Светлая тема'
      : 'Light theme';
  const ctaLabel = lang === 'ru' ? 'Открыть в Happ' : 'Open in Happ';
  const copyLabel = lang === 'ru' ? 'Копировать ссылку' : 'Copy link';

  return [
    `<!doctype html><html lang="${lang}" data-theme="${theme}"><head><meta charset="utf-8">`,
    `<style>*{box-sizing:border-box}html{color-scheme:${theme}}body{margin:0;padding:20px;font-family:system-ui,-apple-system,sans-serif;background:${bg};color:${fg}}.wrap{max-width:640px;margin:0 auto;display:grid;gap:14px}.hdr{display:flex;align-items:center;justify-content:space-between;gap:12px}.brand{display:flex;align-items:center;gap:10px}.logo{width:34px;height:34px;border-radius:10px;background:${accentTint};border:1px solid ${accentBorder};display:grid;place-items:center;color:${accent};font-weight:700}.card{background:${card};border:1px solid ${border};border-radius:14px;padding:16px}.btn{display:inline-flex;align-items:center;justify-content:center;min-height:44px;padding:0 16px;border-radius:10px;font-weight:600;font-size:14px;border:1px solid ${border};background:transparent;color:${fg}}.btn-primary{background:${accent};border-color:${accent};color:${onPrimary}}.banner{background:${accentTint};border:1px solid ${accentBorder};border-radius:12px;padding:10px 14px;font-size:13px}</style></head>`,
    `<body><main class="wrap"><div class="hdr"><div class="brand"><div class="logo">W</div><div><h1 style="margin:0;font-size:18px">${title}</h1><p style="margin:2px 0 0;font-size:13px;color:${muted}">${subtitle}</p></div></div><span class="btn" style="min-height:32px;font-size:12px">${themeLabel}</span></div>${banner ? `<div class="banner">${banner}</div>` : ''}<section class="card"><div style="display:flex;gap:10px;flex-wrap:wrap"><span class="btn btn-primary">${ctaLabel}</span><span class="btn">${copyLabel}</span></div></section></main></body></html>`,
  ].join('');
}

export const MOCK_SUB_PAGE_PREVIEW_HTML = buildMockSubPagePreviewHtml();
