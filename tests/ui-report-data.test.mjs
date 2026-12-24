import { test } from 'node:test';
import assert from 'node:assert/strict';
import { amount, number, money, percent, ratioPercent } from '../src/formatAmounts.js';
import { records, sessionJson } from '../src/sessionFetch.js';

test('missing metrics never appear as a genuine zero or NaN', () => {
  for (const invalid of [null, undefined, false, [], {}, '', '  ', 'NaN', Infinity, NaN]) {
    for (const formatter of [amount, number, money, percent]) assert.equal(formatter(invalid), '—');
    assert.equal(ratioPercent(invalid, 10), '—');
  }
  assert.equal(money(0), '$0.00');
  assert.equal(money('1200.3'), '$1,200.30');
  assert.equal(ratioPercent(0, 100), '0.00%');
  assert.equal(ratioPercent(2, 3), '66.67%');
  assert.equal(ratioPercent(0, 0), '—');
  assert.deepEqual(records(null), []);
  for (const malformed of [[null], [{} , 4], 'error', {}]) assert.throws(() => records(malformed));
});

test('malformed or failed API responses are surfaced without replaying a write', async t => {
  const responses = [new Response('<html>'), Response.json(null), Response.json({ok:false,error:'failed'}),
    new Response('unavailable',{status:503})];
  const mock = t.mock.method(globalThis,'fetch',async () => responses.shift());
  for (const code of ['invalid_json_response','invalid_json_response','failed','http_503']) {
    await assert.rejects(sessionJson('/api/test',{method:'POST',body:'{}'}), new RegExp(code));
  }
  assert.equal(mock.mock.callCount(),4);
  assert.equal(mock.mock.calls[0].arguments[1].headers.get('Content-Type'),'application/json');
});

test('requests preserve preview scope, cancellation and multipart browser headers', async t => {
  const old = globalThis.window;
  try {
    globalThis.window = {location:{search:'?channelPreview=72'}};
    const mock = t.mock.method(globalThis,'fetch',async () => Response.json({ok:true}));
    const {signal} = new AbortController();
    const body = new FormData();
    await sessionJson('/api/upload',{method:'POST',body,signal,cache:'no-store'});
    const [url,opts] = mock.mock.calls[0].arguments;
    assert.equal(url,'/api/admin/channel-preview/72/api/upload');
    assert.equal(opts.headers.has('Content-Type'),false);
    assert.equal(opts.body,body);
    assert.equal(opts.signal,signal);
    assert.equal(opts.cache,'no-store');
  } finally { globalThis.window = old; }
});
