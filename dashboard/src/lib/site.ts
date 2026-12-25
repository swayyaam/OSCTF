import type { components } from "../api/schema";

type Site = components["schemas"]["Site"];

export const DEFAULT_NAME = "OSCTF";
export const MAX_LOGO_BYTES = 128 * 1024;
export const LOGO_TYPES = ["image/png", "image/jpeg", "image/webp", "image/svg+xml"];

const HEX = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i;

function luminance(hex: string): number {
  const m = HEX.exec(hex);
  if (!m) return 0;
  const [r, g, b] = m.slice(1).map((c) => {
    const v = parseInt(c, 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** readableOn picks black or white text, whichever contrasts more with the background. */
export function readableOn(hex: string): string {
  // Black and white contrast equally at a luminance of about 0.179.
  return luminance(hex) > 0.179 ? "#000000" : "#ffffff";
}

/** applyBranding sets the page title and accent color. Blank values restore the defaults. */
export function applyBranding(site: Pick<Site, "name" | "accent_color">, fallbackName?: string): void {
  document.title = site.name || fallbackName || DEFAULT_NAME;
  const style = document.documentElement.style;
  if (HEX.test(site.accent_color)) {
    style.setProperty("--primary", site.accent_color);
    style.setProperty("--primary-fg", readableOn(site.accent_color));
  } else {
    style.removeProperty("--primary");
    style.removeProperty("--primary-fg");
  }
}

/** readLogo turns a chosen file into the data URI the API stores. */
export function readLogo(file: File): Promise<string> {
  if (!LOGO_TYPES.includes(file.type)) {
    return Promise.reject(new Error("Choose a PNG, JPEG, WebP, or SVG image."));
  }
  if (file.size > MAX_LOGO_BYTES) {
    return Promise.reject(new Error("The logo must be 128 KB or smaller."));
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => { resolve(reader.result as string); };
    reader.onerror = () => { reject(new Error("That file could not be read.")); };
    reader.readAsDataURL(file);
  });
}
