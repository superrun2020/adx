import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { test } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { build } from 'esbuild';

test('GAM snapshot comparison is available in admin monitoring only', async () => {
  const root = path.resolve(import.meta.dirname, '..');
  const outfile = path.join(root, 'node_modules', '.adx-snapshot-' + process.pid + '.mjs');
  try {
    await build({
      absWorkingDir: root, stdin: { contents: "export {default as Monitor} from './src/RegressionMonitor.jsx'; export {default as Comparison} from './src/SnapshotComparison.jsx';", resolveDir: root },
      bundle: true, platform: 'node', format: 'esm', packages: 'external', outfile
    });
    const { Monitor, Comparison } = await import(pathToFileURL(outfile).href);
    const render = (component, props) => renderToStaticMarkup(React.createElement(component, props));
    assert.match(render(Monitor, { channelMode: false }), /同日流水对照/);
    assert.doesNotMatch(render(Monitor, { channelMode: true }), /同日流水对照|次日基准/);
    for (const channelMode of [true,false]) {
      const monitor = render(Monitor, { channelMode });
      for (const label of ['已回退', 'T+1 基准', 'T+3', 'T+7', 'T+30', '最新复查', '回退差额']) {
        assert.ok(monitor.includes(label), label);
      }
      assert.doesNotMatch(monitor, /对比同日上次快照|最早确认下修日/);
    }
    const table = render(Comparison, { accounts: [], channels: [] });
    for (const label of ['当天末次', 'T+1', 'T+3', 'T+7', 'T+30', '最新流水', '报表流水', '净变动', '回退金额', '仅看报表回退', '仅看曾下降']) {
      assert.ok(table.includes(label), label);
    }
  } finally {
    fs.rmSync(outfile, { force: true });
  }
});
