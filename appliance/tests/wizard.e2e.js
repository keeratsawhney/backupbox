// The questions of a backup by touch: client, event with its date, crew, card. Fixture: a drive with
// Smith/2026-12-05 1830 Wedding/Crew A/{Card 1,Card 2} and a new card.   BBX_URL=... node tests/wizard.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(6000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/files-${n++}-${x}.png` });
  const tap = async s => { const l = p.locator(s).first(); await l.scrollIntoViewIfNeeded(); const r = await l.boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await wait(250); };
  await p.goto(process.env.BBX_URL); await wait(700); await tap('[data-tab=backup]'); await p.waitForTimeout(300); await tap('[data-method=card]'); await wait(400); await shot('client');
  await tap('.chip:has-text("Smith")'); await wait(300); await shot('event'); ok(/Wedding.*2 cards/.test(await p.textContent('#view .chips')), 'cards of the event: ' + await p.textContent('#view .chips'));
  await tap('[data-act=date]'); await shot('date'); const day = Number(await p.textContent('.sheet [data-pick=day] b')); await tap('.sheet [data-pick=day] .btn[aria-label="+"]'); await tap('.sheet [data-pick=year] .btn[aria-label="+"]');
  ok(Number(await p.textContent('.sheet [data-pick=day] b')) !== day, 'the day does not change'); await tap('.sheet [data-act=setdate]');
  ok(/^20\d\d-\d\d-\d\d \d\d00 $/.test(await p.inputValue('#nm')), 'date with time: ' + await p.inputValue('#nm'));
  await tap('#nm'); for (const k of ['g', 'a', 'l', 'a']) await tap(await p.locator(`#osk button[data-pop="${k}"]`).count() ? `#osk button[data-pop="${k}"]` : `#osk button[data-pop="${k.toUpperCase()}"]`); await tap('#osk .hide'); await wait(200);
  await tap('[data-act=date]'); await tap('.sheet [data-time="0"]'); await shot('notime'); ok(await p.locator('.sheet [data-pick=hour]').count() === 0, 'no time still asks the hour'); await tap('.sheet [data-act=setdate]');
  const ev = await p.inputValue('#nm'); ok(/^20\d\d-\d\d-\d\d gala$/i.test(ev), 'date changed, name kept: ' + ev); await shot('named'); await tap('.navbtns .primary'); await wait(300);
  ok((await p.textContent('.trail')).includes(ev), 'event not taken'); await tap('.trail button >> nth=1'); await wait(300); await tap('.chip:has-text("Wedding")'); await wait(300); await shot('crew');
  ok(/^Crew A · 2 cards/.test(await p.textContent('#view .chips')), 'crews: ' + await p.textContent('#view .chips')); await p.fill('#nm', 'Second Unit'); if (await p.locator('body.osk #osk .hide').count()) await tap('#osk .hide'); await wait(300); await tap('.navbtns .primary'); await wait(400); await tap('.trail button >> nth=2'); await wait(400);
  ok(/Second Unit/.test(await p.textContent('#view .chips')), 'a typed crew is not in the list: ' + await p.textContent('#view .chips')); await tap('.chip:has-text("Crew A")'); await wait(300); await shot('card');
  ok(await p.inputValue('#nm') === 'Card 3', 'next card: ' + await p.inputValue('#nm')); ok(/Same card again: Card 1.*Same card again: Card 2/.test(await p.textContent('#view .chips')), 'same card again'); await tap('.navbtns .primary'); await wait(500); await shot('check');
  ok(/Card 3/.test(await p.textContent('#view')), 'summary'); await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'WIZARD OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
