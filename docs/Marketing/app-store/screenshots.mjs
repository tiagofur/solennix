// Renders the captioned App Store screenshots from raw app captures.
//
//   node docs/Marketing/app-store/screenshots.mjs
//
// Input:  screens/{iphone,ipad}/{es,en}/<shot>.png (simulator captures, demo data)
//         screens/{es,en}-quote.png (optional: the quote PDF as an image, laid over the quote shot)
// Output: out/{iphone,ipad}/{es,en}/NN-<shot>.png at the sizes App Store Connect accepts.
//
// Uses the installed Google Chrome and the Playwright in web/. Set PLAYWRIGHT to load it from elsewhere.
import { access, mkdir, readFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '../../..');
const playwright = process.env.PLAYWRIGHT ?? join(repo, 'web/node_modules/playwright/index.js');
const { chromium } = (await import(pathToFileURL(playwright))).default;

const data = async (path, mime) => `data:${mime};base64,${(await readFile(path)).toString('base64')}`;
const cinzel = await data(join(repo, 'android/core/designsystem/src/main/res/font/cinzel_semibold.ttf'), 'font/ttf');

const shots = [
  { id: 'dashboard', es: ['Todo tu negocio de eventos,', 'en un solo lugar'], en: ['Your whole event business', 'in one place'] },
  { id: 'quote', es: ['Cotiza', 'y comparte el PDF'], en: ['Build the quote,', 'share the PDF'] },
  { id: 'payments', es: ['Sabe cuánto', 'te deben'], en: ['Know what', 'you’re owed'] },
  { id: 'event', es: ['Cada evento,', 'completo'], en: ['Every event,', 'complete'] },
  { id: 'calendar', es: ['Todas tus fechas', 'de un vistazo'], en: ['All your dates', 'at a glance'] },
  { id: 'products', es: ['Tu catálogo,', 'con tus precios'], en: ['Your catalog,', 'your prices'] },
  { id: 'inventory', es: ['Tu inventario', 'bajo control'], en: ['Your inventory', 'under control'] },
];

const devices = {
  iphone: { w: 1320, h: 2868, title: 96, top: 170, shot: 1090, shotTop: 590, radius: 150, bezel: 22, page: 1220, pageTop: 850 },
  // Sized so the canvas ends above the sidebar's account card, which names the demo account's plan.
  ipad: { w: 2064, h: 2752, title: 118, top: 150, shot: 1800, shotTop: 600, radius: 60, bezel: 30, page: 1600, pageTop: 940 },
};

const html = (d, src, [first, second], page) => `<!doctype html><meta charset="utf-8"><style>
  @font-face { font-family: Cinzel; font-weight: 600; src: url(${cinzel}); }
  * { box-sizing: border-box; margin: 0; }
  body { position: relative; width: ${d.w}px; height: ${d.h}px; overflow: hidden;
    background: radial-gradient(ellipse 90% 45% at 50% 20%, #2B416F 0%, #1B2A4A 55%, #0F1A2E 100%); }
  h1 { position: absolute; left: 40px; right: 40px; top: ${d.top}px; height: ${d.shotTop - d.top - 60}px;
    display: flex; flex-direction: column; justify-content: center; text-align: center;
    font: 600 ${d.title}px/1.22 Cinzel; color: #F5F0E8; }
  h1 span { display: block; white-space: nowrap; transform-origin: center; }
  .gold { color: #D4B87A; }
  .device { position: absolute; left: 50%; top: ${d.shotTop}px; width: ${d.shot}px; transform: translateX(-50%);
    padding: ${d.bezel}px; border-radius: ${d.radius + d.bezel}px; background: #06090f;
    box-shadow: 0 0 0 5px #8d8672, 0 0 0 8px #3b3a36, 0 60px 140px rgba(3, 8, 20, .6); }
  .device img { display: block; width: 100%; border-radius: ${d.radius}px; }
  .page { position: absolute; left: 50%; top: ${d.pageTop}px; width: ${d.page}px; height: ${Math.round(d.page * 0.79)}px; transform: translateX(-50%);
    background: #fff url(${page}) top center / 100% auto no-repeat; border-radius: 28px; box-shadow: 0 40px 110px rgba(3, 8, 20, .5); }
</style><h1><span>${first}</span><span class="gold">${second}</span></h1>
<div class="device"><img src="${src}"></div>${page ? '<div class="page"></div>' : ''}`;

const browser = await chromium.launch({ channel: 'chrome' });
const jobs = [];
for (const [device, d] of Object.entries(devices)) {
  for (const locale of ['es', 'en']) {
    let number = 0;
    for (const shot of shots) {
      const input = join(here, 'screens', device, locale, `${shot.id}.png`);
      if (!(await access(input).then(() => true, () => false))) {
        console.warn(`missing ${device}/${locale}/${shot.id}`);
        continue;
      }
      number += 1;
      const quote = join(here, 'screens', `${locale}-quote.png`);
      const page = shot.id === 'quote' && (await access(quote).then(() => true, () => false)) ? quote : null;
      jobs.push({ d, input, page, copy: shot[locale], dir: join(here, 'out', device, locale), file: `${String(number).padStart(2, '0')}-${shot.id}.png` });
    }
  }
}

const render = async ({ d, input, page: pdf, copy, dir, file }) => {
  await mkdir(dir, { recursive: true });
  const page = await browser.newPage({ viewport: { width: d.w, height: d.h } });
  await page.setContent(html(d, await data(input, 'image/png'), copy, pdf && (await data(pdf, 'image/png'))));
  await page.evaluate(async () => {
    await document.fonts.ready;
    await Promise.all([...document.images].map((image) => image.decode()));
    // One size for both lines: shrink until the longest fits.
    const title = document.querySelector('h1');
    let size = parseFloat(getComputedStyle(title).fontSize);
    while (title.scrollWidth > title.clientWidth) title.style.fontSize = `${size -= 2}px`;
  });
  await page.screenshot({ path: join(dir, file) });
  await page.close();
};

while (jobs.length) await Promise.all(jobs.splice(0, 4).map(render));
await browser.close();
