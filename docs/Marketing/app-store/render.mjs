// Renders the App Store "Header" and "Search Results" creative assets.
// Specs: https://developer.apple.com/help/app-store-connect/reference/app-information/creative-assets-specifications/
//
//   node docs/Marketing/app-store/render.mjs           final PNGs in out/
//   node docs/Marketing/app-store/render.mjs --guides  also draws Apple's safe area, in out/guides/
//
// Uses the installed Google Chrome and the Playwright in web/. Set PLAYWRIGHT to load it from elsewhere.
import { mkdir, readFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '../../..');
const playwright = process.env.PLAYWRIGHT ?? join(repo, 'web/node_modules/playwright/index.js');
const { chromium } = (await import(pathToFileURL(playwright))).default;
const guides = process.argv.includes('--guides');
const out = join(here, guides ? 'out/guides' : 'out');

const data = async (path, mime) => `data:${mime};base64,${(await readFile(path)).toString('base64')}`;
const font = (name) => data(join(repo, `android/core/designsystem/src/main/res/font/${name}.ttf`), 'font/ttf');
const cinzel = await font('cinzel_semibold');
const screens = async (locale) => Object.fromEntries(await Promise.all(['dashboard', 'calendar', 'products']
  .map(async (name) => [name, await data(join(here, `screens/${locale}/${name}.png`), 'image/png')])));

const locales = {
  es: { header: ['Tu talento crea.', 'Solennix organiza.'], headerSize: 152, search: ['Organiza', 'tus eventos'] },
  en: { header: ['You create.', 'Solennix organizes.'], headerSize: 144, search: ['Organize', 'your events'] },
};
const lines = ([first, second]) => `<span>${first}</span><span class="gold">${second}</span>`;

// Festoon lights: bulbs hung along a parabola between two points.
const lights = (x1, y1, x2, y2, sag, count, r) => {
  const at = (t) => [x1 + (x2 - x1) * t, y1 + (y2 - y1) * t + sag * 4 * t * (1 - t)];
  const wire = Array.from({ length: 61 }, (_, i) => at(i / 60).map((n) => n.toFixed(1)).join(',')).join(' ');
  const bulbs = Array.from({ length: count }, (_, i) => {
    const [x, y] = at((i + 0.5) / count);
    return `<circle cx="${x}" cy="${y + r * 1.6}" r="${r * 7}" fill="url(#halo)"/>
      <line x1="${x}" y1="${y}" x2="${x}" y2="${y + r}" stroke="#8a744a" stroke-width="${r * 0.35}"/>
      <circle cx="${x}" cy="${y + r * 1.8}" r="${r}" fill="#FBE9BF"/>`;
  }).join('');
  return `<polyline points="${wire}" fill="none" stroke="#6d6250" stroke-width="${r * 0.22}"/>${bulbs}`;
};

const phone = (src, { x, y, w, rotate = 0, z = 1 }) => `
  <div class="phone" style="left:${x}px;top:${y}px;width:${w}px;--u:${w / 100}px;z-index:${z};transform:rotate(${rotate}deg)">
    <div class="glass"><img src="${src}"><i></i></div></div>`;

const assetsFor = (locale, copy, { dashboard, calendar, products }) => [
  {
    file: `${locale}-header-3840x1646.png`, w: 3840, h: 1646, safe: [1097, 493, 1646, 661],
    copy: `<h1 style="left:1097px;width:1646px;top:493px;height:661px;font-size:${copy.headerSize}px">${lines(copy.header)}</h1>`,
    lights: lights(-60, 70, 1960, 20, 250, 11, 15) + lights(1960, 20, 3900, 70, 250, 11, 15),
    phones: phone(dashboard, { x: 270, y: 430, w: 660, rotate: -5 })
      + phone(calendar, { x: 2910, y: 430, w: 660, rotate: 5 }),
  },
  {
    file: `${locale}-search-results-3840x2560.png`, w: 3840, h: 2560, safe: [836, 765, 2168, 1030],
    copy: `<h1 style="left:836px;width:2168px;top:775px;height:530px;font-size:218px">${lines(copy.search)}</h1>`,
    lights: lights(-60, 130, 1960, 60, 420, 9, 22) + lights(1960, 60, 3900, 130, 420, 9, 22),
    phones: phone(dashboard, { x: 420, y: 1500, w: 960, rotate: -4 })
      + phone(products, { x: 2460, y: 1500, w: 960, rotate: 4 })
      + phone(calendar, { x: 1370, y: 1370, w: 1100, z: 2 }),
  },
];

const html = (a) => `<!doctype html><meta charset="utf-8"><style>
  @font-face { font-family: Cinzel; font-weight: 600; src: url(${cinzel}); }
  * { box-sizing: border-box; margin: 0; }
  body { position: relative; width: ${a.w}px; height: ${a.h}px; overflow: hidden;
    background: radial-gradient(ellipse 62% 75% at 50% 48%, #24375F 0%, #1B2A4A 45%, #0F1A2E 100%); }
  svg { position: absolute; inset: 0; }
  h1 { position: absolute; z-index: 5; display: flex; flex-direction: column; align-items: center; justify-content: center;
    font: 600 100px/1.2 Cinzel; color: #F5F0E8; white-space: nowrap; }
  .gold { color: #D4B87A; }
  .phone { position: absolute; padding: calc(var(--u) * 2.1); border-radius: calc(var(--u) * 15.6); background: #06090f;
    box-shadow: 0 0 0 calc(var(--u) * .55) #8d8672, 0 0 0 calc(var(--u) * .8) #3b3a36,
      0 calc(var(--u) * 6) calc(var(--u) * 14) rgba(3, 8, 20, .6); }
  .glass { position: relative; overflow: hidden; border-radius: calc(var(--u) * 13.6); }
  .glass img { display: block; width: 100%; }
  .glass i { position: absolute; left: 50%; top: calc(var(--u) * 1.8); width: calc(var(--u) * 27); height: calc(var(--u) * 7.9);
    transform: translateX(-50%); border-radius: 99em; background: #000; }
  .safe { position: absolute; z-index: 9; border: 6px dashed #ff3bd4; }
</style>
<svg viewBox="0 0 ${a.w} ${a.h}"><defs><radialGradient id="halo">
  <stop offset="0" stop-color="#F3CF83" stop-opacity=".55"/><stop offset=".35" stop-color="#D4B87A" stop-opacity=".16"/>
  <stop offset="1" stop-color="#D4B87A" stop-opacity="0"/></radialGradient></defs>${a.lights}</svg>
${a.phones}${a.copy}
${guides ? `<div class="safe" style="left:${a.safe[0]}px;top:${a.safe[1]}px;width:${a.safe[2]}px;height:${a.safe[3]}px"></div>` : ''}`;

await mkdir(out, { recursive: true });
const browser = await chromium.launch({ channel: 'chrome' });
const assets = await Promise.all(Object.entries(locales)
  .map(async ([locale, copy]) => assetsFor(locale, copy, await screens(locale))));
for (const a of assets.flat()) {
  const page = await browser.newPage({ viewport: { width: a.w, height: a.h } });
  await page.setContent(html(a));
  await page.evaluate(() => document.fonts.ready);
  const [x, y, w, h] = a.safe;
  const outside = await page.$$eval('h1 span', (els, s) => els.filter((el) => {
    const r = el.getBoundingClientRect();
    return r.left < s[0] || r.top < s[1] || r.right > s[0] + s[2] || r.bottom > s[1] + s[3];
  }).map((el) => el.textContent), [x, y, w, h]);
  if (outside.length) throw new Error(`${a.file}: text outside the safe area: ${outside.join(', ')}`);
  await page.screenshot({ path: join(out, a.file) });
  await page.close();
  console.log(a.file);
}
await browser.close();
