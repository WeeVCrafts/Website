import { init, globalHandlersIntegration } from '@sentry/browser';

const script = document.currentScript;
const {dsn, environment, release} = script?.dataset || {};
const source = /^https:\/\/[a-zA-Z0-9]+@o\d+\.ingest(?:\.[a-z]{2})?\.sentry\.io\/\d+$/;
const seen = new Map();
function sanitize(event) {
  const error = event.exception?.values?.at(-1);
  if (!error) return null;
  const type = ['TypeError','RangeError','ReferenceError','SyntaxError'].includes(error.type) ? error.type : 'BrowserError';
  const frames = [];
  for (const frame of (error.stacktrace?.frames || []).slice(-30)) {
    try {
      const url = new URL(frame.filename);
      // No document URLs, third-party scripts, query strings or user-defined names.
      if (url.origin !== location.origin || !/^\/assets\/js\/[a-z-]+(?:\.min)?\.js$/.test(url.pathname)) continue;
      frames.push({filename:url.origin+url.pathname,lineno:frame.lineno,colno:frame.colno});
    } catch { /* Omit inline and extension frames. */ }
  }
  if (!frames.length) return null;
  const key = type + frames.at(-1).filename + frames.at(-1).lineno;
  const now = Date.now();
  for (const [k,t] of seen) if (now-t >= 60000) seen.delete(k);
  if (seen.has(key) || seen.size >= 10) return null;
  seen.set(key, now);
  return {event_id:event.event_id, timestamp:event.timestamp, level:'error', platform:'javascript',
    environment, release:/^[a-f0-9]{7,64}$/.test(release) ? release : 'unknown',
    tags:{service:'browser'}, exception:{values:[{type,value:'Application error',stacktrace:{frames}}]}};
}
if (source.test(dsn) && ['development','test','staging','production'].includes(environment) && !window.__weevErrors) {
  try {
    init({dsn,environment,defaultIntegrations:false,integrations:[globalHandlersIntegration()],
      sendDefaultPii:false,sendClientReports:false,maxBreadcrumbs:0,beforeSend:sanitize});
    window.__weevErrors = true;
  } catch { /* Monitoring must never interrupt shopping. */ }
}
