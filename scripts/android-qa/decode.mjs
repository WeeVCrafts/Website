// Decode only numeric JS positions from a QA report using the matching private map.
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { basename } from 'node:path';
import { strict as assert } from 'node:assert';
const require = createRequire(new URL('../../weevcrafts_mobile/package.json', import.meta.url));
const { TraceMap, originalPositionFor, eachMapping } = require('@jridgewell/trace-mapping');
const [label, file] = process.argv.slice(2);
assert.match(label || '', /^[a-zA-Z0-9]{8}$/);
const map = new TraceMap(JSON.parse(readFileSync(new URL(
  '../../.tmp/phase0/android-symbols/'+label+'/index.android.bundle.map',import.meta.url),'utf8')));
const lookup = (line,column) => originalPositionFor(map,{line,column});
if (file === '--check') {
  let sample;
  eachMapping(map, entry => {
    if (!sample && entry.source?.endsWith('/Diagnostics.js')) sample = entry;
  });
  assert.ok(sample);
  const resolved = lookup(sample.generatedLine,sample.generatedColumn);
  assert.equal(resolved.source,sample.source);
  assert.equal(resolved.line,sample.originalLine);
  console.log('Diagnostics map verified');
} else {
  const log = readFileSync(file,'utf8');
  if (!log.startsWith('WeevCrafts QA · live · '+label+'\n')) throw Error('Build mismatch');
  for (const event of log.split('\n')) {
    const native = /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d JavascriptException /.test(event);
    if (!native && !/^\S+ (fatal|caught) (Type|Range|Reference|Syntax)?Error /.test(event)) continue;
    for (const [,line,column] of (native ? event.split('JavascriptException ')[1] : event).matchAll(/:(\d{1,7}):(\d{1,9})/g)) {
      if (!Number(line)) continue;
      const frame=lookup(Number(line),Number(column));
      if (frame.source) console.log(basename(frame.source),frame.line,frame.column);
    }
  }
}
