// Intercept every browser request. No public network or real DSN is involved.
import { chromium } from 'playwright';
import { strict as assert } from 'node:assert';
import { readFileSync } from 'node:fs';
const sdk = readFileSync('web/assets/js/browser-errors.min.js','utf8');
const browser = await chromium.launch({timeout:180000});
try {
  for (const enabled of [false,true]) {
    const page = await browser.newPage({serviceWorkers:'block'});
    const events = [];
    const unexpected = [];
    await page.route('**/*',route => {
      const request = route.request();
      const url = new URL(request.url());
      if(url.origin === 'https://o123.ingest.sentry.io' && enabled) {
        if(request.method()==='POST') events.push(request.postDataBuffer().toString());
        return route.fulfill({status:429,headers:{'access-control-allow-origin':'*','retry-after':'60'}});
      }
      if(url.origin !== 'http://127.0.0.1:19080') {
        unexpected.push(url.origin);
        return route.abort();
      }
      if(url.pathname==='/assets/js/browser-errors.min.js')
        return route.fulfill({contentType:'text/javascript',body:sdk});
      if(url.pathname==='/assets/js/storefront.min.js')
        return route.fulfill({contentType:'text/javascript',body:'function fail(){throw new TypeError("PRIVATE name@example.invalid")};setTimeout(fail);setTimeout(fail);'});
      const dsn=enabled?'https://abc@o123.ingest.sentry.io/123':'';
      const tag=`<script data-dsn="${dsn}" data-environment="test" data-release="abcdef1" src="/assets/js/browser-errors.min.js"></script>`;
      return route.fulfill({contentType:'text/html',body:tag+tag+'<script src="/assets/js/storefront.min.js?token=PRIVATE"></script><button onclick="this.textContent=42">Continue</button>'});
    });
    await page.goto('http://127.0.0.1:19080/orders/PRIVATE?token=PRIVATE');
    await page.getByRole('button').click();
    assert.equal(await page.getByRole('button').innerText(),'42');
    await page.waitForTimeout(1500);
    assert.deepEqual(unexpected,[]);
    assert.equal(events.length,enabled?1:0);
    if(enabled) {
      assert.doesNotMatch(events[0],/PRIVATE|example\.invalid|\/orders\/|token=|breadcrumbs|cookies/);
      assert.match(events[0],/storefront\.min\.js/);
      assert.match(events[0],/abcdef1/);
    }
    console.log(enabled?'Sanitized browser event, duplicate suppression and 429 passed':'Disabled browser monitoring passed');
    await page.close();
  }
} finally { await browser.close(); }
