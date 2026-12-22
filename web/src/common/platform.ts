export function getCommandShortcutLabel(): '⌘K' | 'Ctrl+K' {
  if (typeof navigator === 'undefined') {
    return 'Ctrl+K';
  }
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
  const platform = (
    nav.userAgentData?.platform ||
    navigator.platform ||
    navigator.userAgent ||
    ''
  ).toLowerCase();
  return /mac|iphone|ipad|ipod/.test(platform) ? '⌘K' : 'Ctrl+K';
}
