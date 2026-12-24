import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { test } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { build } from 'esbuild';

test('Both portals open directly on checkpoint rollbacks and coverage alerts', async () => {
  const root = path.resolve(import.meta.dirname, '..');
  const outfile = path.join(root, 'node_modules', '.adx-snapshot-' + process.pid + '.mjs');
  try {
    await build({
      absWorkingDir: root, stdin: { contents: "export {default as Monitor} from './src/RegressionMonitor.jsx';", resolveDir: root },
      bundle: true, platform: 'node', format: 'esm', packages: 'external', outfile
    });
    const { Monitor } = await import(pathToFileURL(outfile).href);
    const render = (component, props) => renderToStaticMarkup(React.createElement(component, props));
    for (const channelMode of [true,false]) {
      const monitor = render(Monitor, { channelMode });
      for (const label of ['已回退', 'T+1 基准', 'T+3', 'T+7', 'T+30', '最新复查', '回退差额']) {
        assert.ok(monitor.includes(label), label);
      }
      assert.doesNotMatch(monitor, /同日流水对照|监测与告警|对比同日上次快照|最早确认下修日/);
      assert.match(monitor, /覆盖率下降告警/);
      assert.equal(monitor.includes('通知条件设置'), !channelMode);
    }
  } finally {
    fs.rmSync(outfile, { force: true });
  }
});
