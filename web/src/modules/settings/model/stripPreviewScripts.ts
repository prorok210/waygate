/**
 * Removes inline/external `<script>` blocks before passing preview HTML to a
 * `sandbox=""` iframe so Chromium does not log blocked-script console errors.
 */
export function stripPreviewScripts(html: string): string {
  return html.replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, '');
}
