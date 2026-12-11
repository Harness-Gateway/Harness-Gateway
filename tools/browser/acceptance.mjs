import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readdir, readlink, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createServer } from 'node:http';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const repository = fileURLToPath(new URL('../..', import.meta.url));
const artifacts = process.env.HARNESS_GATEWAY_BROWSER_OUTPUT_DIR || fileURLToPath(new URL('./artifacts', import.meta.url));
const report = { cases: [], external: [], errors: [], requests: [] };
const interruption = new AbortController();
const interrupted = new Promise((_, reject) => interruption.signal.addEventListener('abort', () => reject(interruption.signal.reason), { once: true }));
// A signal may arrive during setup, before the check-phase race is installed.
interrupted.catch(() => {});
const onSignal = signal => {
  if (interruption.signal.aborted) return;
  report.interrupted = signal;
  report.passed = false;
  process.exitCode = signal === 'SIGINT' ? 130 : 143;
  interruption.abort(new Error(`Browser acceptance interrupted by ${signal}`));
};
const onInterrupt = () => onSignal('SIGINT');
const onTerminate = () => onSignal('SIGTERM');
process.on('SIGINT', onInterrupt);
process.on('SIGTERM', onTerminate);

let runtime, gateway, gatewayDone, building, buildDone, launching, browser, page;
let log = '';
const servers = new Set();
const alive = pid => { try { process.kill(Number(pid), 0); return true; } catch { return false; } };
const liveCLIs = async () => (await readdir(`${runtime}/pids`)).filter(alive);
async function until(check, description, timeout = 5000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) { if (await check()) return; await delay(50); }
  throw new Error(`Timed out: ${description}`);
}
async function bounded(promise, description, timeout) {
  let timer;
  try {
    return await Promise.race([promise, new Promise((_, reject) => {
      timer = setTimeout(() => reject(new Error(`Timed out: ${description}`)), timeout);
    })]);
  } finally { clearTimeout(timer); }
}
async function build(args) {
  interruption.signal.throwIfAborted();
  building = spawn('go', args, { cwd: repository, stdio: 'inherit', signal: interruption.signal });
  buildDone = new Promise(resolve => building.once('close', resolve));
  await new Promise((resolve, reject) => {
    building.once('error', reject);
    building.once('exit', (code, signal) => code === 0 ? resolve() : reject(new Error(`go ${args.join(' ')} failed: ${code ?? signal}`)));
  });
  interruption.signal.throwIfAborted();
}
async function closeServer(server) {
  server.closeAllConnections();
  await new Promise((resolve, reject) => server.close(error => error && error.code !== 'ERR_SERVER_NOT_RUNNING' ? reject(error) : resolve()));
}
let cleanupPromise;
function cleanup() {
  return cleanupPromise ??= (async () => {
    const step = async (name, action) => {
      try { await action(); } catch (error) {
        report.passed = false;
        (report.cleanupFailures ??= []).push(`${name}: ${error.stack}`);
        if (!report.interrupted) process.exitCode = 1;
      }
    };
    await step('build shutdown', async () => {
      if (!building || building.exitCode !== null || building.signalCode !== null) return;
      building.kill('SIGTERM');
      try { await bounded(buildDone, 'build shutdown', 3000); } catch (error) {
        building.kill('SIGKILL');
        await bounded(buildDone, 'forced build shutdown', 2000);
        throw error;
      }
    });
    await step('gateway shutdown', async () => {
      if (!gateway?.pid) return;
      gateway.kill('SIGINT');
      try { await bounded(gatewayDone, 'gateway shutdown', 6000); } catch (error) {
        gateway.kill('SIGKILL');
        await bounded(gatewayDone, 'forced gateway shutdown', 2000);
        throw error;
      }
      assert.equal(gateway.exitCode, 0);
    });
    await step('browser shutdown', async () => {
      if (launching) browser ??= await bounded(launching, 'browser launch settlement', 6000);
      if (browser) await bounded(browser.close(), 'browser close', 3000);
    });
    for (const server of servers) await step('auxiliary HTTP shutdown', () => bounded(closeServer(server), 'HTTP close', 2000));
    if (gateway?.pid) await step('fixture CLI cleanup', () => until(async () => (await liveCLIs()).length === 0, 'fixture CLI cleanup'));
    if (runtime) await step('runtime removal', () => rm(runtime, { recursive: true, force: true }));
    if (report.interrupted) report.passed = false;
    await step('diagnostic directory', () => mkdir(artifacts, { recursive: true }));
    await step('gateway diagnostic', () => writeFile(`${artifacts}/gateway.log`, log));
    await step('acceptance receipt', () => writeFile(`${artifacts}/acceptance.json`, JSON.stringify(report, null, 2)));
    console.log(`${report.passed ? 'PASS' : 'FAIL'} browser acceptance (${report.cases.length} cases)`);
    for (const test of report.cases) console.log(`  ${test}`);
    if (report.failure || report.cleanupFailures) console.error(report.failure || report.cleanupFailures);
  })();
}

async function checks() {
  await until(() => log.includes('Harness-Gateway listening'), 'gateway readiness', 10000);
  const base = log.match(/url=(http:\/\/127\.0\.0\.1:\d+)/)[1];
  assert(log.includes('codex:0.0.0-fixture') && log.includes('copilot:0.0.0-fixture'), 'startup must identify both fixture CLI versions');
  assert(!log.includes('Harness CLI version unavailable'), 'fixture version discovery failed');
  report.base = base;
  assert.notEqual(new URL(base).port, '8789');
  interruption.signal.throwIfAborted();
  launching = chromium.launch({ executablePath: process.env.HARNESS_GATEWAY_BROWSER_EXECUTABLE || undefined, headless: true, timeout: 5000 });
  browser = await launching;
  interruption.signal.throwIfAborted();
  report.browser = browser.version();
  const context = await browser.newContext({ viewport: { width: 1440, height: 1080 } });
  await context.route('**/*', route => {
    const url = route.request().url();
    report.requests.push({ url, method: route.request().method() });
    if (new URL(url).origin !== base) { report.external.push(url); return route.abort(); }
    return route.continue();
  });
  page = await context.newPage();
  page.on('pageerror', error => report.errors.push(error.message));
  page.on('console', message => {
    if (message.type() === 'error' && !/400 \(Bad Request\)|429 \(Too Many Requests\)/.test(message.text())) report.errors.push(message.text());
  });
  await page.goto(`${base}/`);
  assert.equal(page.url(), `${base}/docs`);
  await page.getByRole('heading', { name: 'Harness-Gateway', exact: true }).waitFor();
  report.cases.push('gateway root redirects to interactive documentation on the configured port');
  assert.equal(await page.getByRole('button', { name: /Ask AI/ }).count(), 0);
  await page.screenshot({ path: `${artifacts}/docs-desktop.png` });
  report.cases.push('UI renders with bundled assets, no cloud assistant, and off-origin requests blocked');

  const before = report.requests.length;
  const cacheResponse = page.waitForResponse(response => response.url() === `${base}/v1/models?discovery=cache`);
  await page.getByRole('link', {name: 'Open chat playground'}).click();
  const cachedModels = await cacheResponse;
  assert.equal(cachedModels.status(), 200);
  assert.equal(cachedModels.headers()['x-harness-gateway-catalog-state'], 'codex=unavailable, copilot=unavailable');
  assert.equal(page.url(), `${base}/playground`);
  assert.deepEqual(await page.locator('#model option').allTextContents(), ['codex', 'copilot']);
  const prompt = page.getByLabel('Prompt');
  const submit = page.getByRole('button', {name: 'Send prompt'});
  const stop = page.getByRole('button', {name: 'Cancel', exact: true});
  const reply = page.getByRole('region', {name: 'Streamed reply'});
  const status = page.locator('#chat-status');
  const waitStatus = text => until(async () => (await status.textContent()).includes(text), text);
  await prompt.fill('Say hello');
  await submit.press('Enter');
  await waitStatus('Reply complete.');
  assert.equal(await reply.textContent(), 'hello world');
  assert.match(await page.locator('#first-text').textContent(), /\d+\.\d+ s/);
  assert.match(await page.locator('#elapsed').textContent(), /\d+\.\d+ s/);
  assert(!report.requests.slice(before).some(request => request.url === `${base}/v1/models`));
  report.cases.push('playground alias streams without native discovery and displays timings');

  for (const text of ['silent', 'hold']) {
    await prompt.fill(text);
    await submit.click();
    await until(async () => (await liveCLIs()).length === 1, 'playground fixture started');
    if (text === 'silent') {
      assert.equal(await reply.textContent(), '');
      assert.equal(await page.locator('#first-text').textContent(), '—');
    } else {
      await waitStatus('Streaming reply…');
      assert.equal(await reply.textContent(), 'ready');
      const other = await context.newPage();
      try {
        assert.equal(await page.getByRole('button', {name: 'Load native models'}).getAttribute('aria-disabled'), 'true');
        const cached = other.waitForResponse(response => response.url().endsWith('/v1/models?discovery=cache'));
        await other.goto(`${base}/playground`);
        assert.equal((await cached).status(), 200);
        assert.equal((await liveCLIs()).length, 1);
        await other.getByLabel('Prompt').fill('Say hello');
        const response = other.waitForResponse(r => r.url().endsWith('/v1/chat/completions'));
        await other.getByRole('button', {name: 'Send prompt'}).click();
        const rejected = await response;
        assert.equal(rejected.status(), 429);
        const id = rejected.headers()['x-request-id'];
        assert(id);
        await until(async () => (await other.locator('#chat-status').textContent()).includes(id), 'overload request ID visible');
      } finally {
        await other.close();
      }
    }
    await stop.press('Enter');
    await waitStatus('Reply canceled.');
    assert.equal(await reply.textContent(), text === 'hold' ? 'ready' : '');
    await until(async () => (await liveCLIs()).length === 0, 'canceled playground CLI reaped');
  }
  report.cases.push('playground cancels before and after text and shows overload request IDs');

  await writeFile(`${runtime}/degraded-catalog`, '');
  await page.getByRole('button', {name: 'Load native models'}).click();
  await until(async () => (await page.locator('#catalog-status').textContent()).includes('unavailable for codex'), 'degraded discovery banner');
  const options = await page.locator('#model option').allTextContents();
  assert(options.includes('codex') && options.includes('copilot/native-one') && !options.includes('codex/native-one'));
  assert.match(await page.locator('#catalog-status').textContent(), /Request ID/);
  await rm(`${runtime}/degraded-catalog`);
  await page.setViewportSize({width: 320, height: 800});
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
  await page.screenshot({path: `${artifacts}/playground-mobile.png`});
  report.cases.push('playground retains aliases and healthy native models on a narrow screen');
  await page.setViewportSize({width: 1440, height: 1080});
  await page.getByRole('link', {name: 'API reference'}).click();

  // A different localhost port is a different browser origin. A no-CORS Blob
  // POST needs no preflight and must still be rejected before starting a CLI.
  interruption.signal.throwIfAborted();
  const attacker = createServer((request, response) => {
    response.writeHead(200, { 'Content-Type': 'text/html' });
    response.end('<!doctype html><title>Cross-origin request fixture</title>');
  });
  servers.add(attacker);
  const attackerContext = await browser.newContext();
  try {
    interruption.signal.throwIfAborted();
    await new Promise((resolve, reject) => {
      attacker.once('error', reject);
      attacker.listen(0, '127.0.0.1', resolve);
    });
    const attackerPage = await attackerContext.newPage();
    await attackerPage.goto(`http://127.0.0.1:${attacker.address().port}/`);
    const pidsBefore = await readdir(`${runtime}/pids`);
    const rejected = attackerPage.waitForResponse(response => response.url() === `${base}/v1/chat/completions`);
    const opaqueStatus = await attackerPage.evaluate(async url => {
      const response = await fetch(`${url}/v1/chat/completions`, {
        method: 'POST', mode: 'no-cors', body: new Blob([JSON.stringify({
          model: 'codex', messages: [{ role: 'user', content: 'untrusted request' }],
        })]),
      });
      return response.status;
    }, base);
    assert.equal(opaqueStatus, 0);
    assert.equal((await rejected).status(), 403);
    assert.deepEqual(await readdir(`${runtime}/pids`), pidsBefore, 'cross-origin POST started a CLI');
    report.cases.push('cross-origin no-CORS Blob POST is denied before CLI startup');
    for (const cached of [false, true]) {
      if (cached) {
        const trusted = await page.evaluate(async () => {
          const response = await fetch('/v1/models', { cache: 'no-store' });
          return { status: response.status, body: await response.json() };
        });
        assert.equal(trusted.status, 200);
        assert(trusted.body.data.some(model => model.id === 'codex/native-one'));
        await until(async () => (await liveCLIs()).length === 0, 'trusted discovery cleanup');
      }
      const before = await readdir(`${runtime}/pids`);
      for (const method of ['GET', 'HEAD']) {
        const denied = attackerPage.waitForResponse(response =>
          response.url() === `${base}/v1/models` && response.request().method() === method);
        const status = await attackerPage.evaluate(async ({ base, method }) => {
          const response = await fetch(`${base}/v1/models`, { method, mode: 'no-cors', cache: 'no-store' });
          return response.status;
        }, { base, method });
        assert.equal(status, 0);
        assert.equal((await denied).status(), 403);
        assert.deepEqual(await readdir(`${runtime}/pids`), before, `cross-origin ${method} started a CLI`);
      }
      report.cases.push(`cross-origin model GET/HEAD denied with ${cached ? 'warm' : 'cold'} gateway cache`);
    }
  } finally {
    try { await attackerContext.close(); } finally {
      await closeServer(attacker);
      servers.delete(attacker);
    }
  }

  const open = async (method, path) => {
    await page.getByRole('button', { name: new RegExp(`Test Request.*${method} ${path.replaceAll('/', '\\/')}`) }).click();
  };
  const close = () => page.getByRole('button', { name: 'Close Client', exact: true }).click();
  const send = async (method, path) => {
    const pending = page.waitForResponse(response => {
      const url = new URL(response.url());
      return url.origin === base && url.pathname === path && response.request().method() === method.toUpperCase();
    });
    await page.getByRole('button', { name: new RegExp(`Send ${method} request to`) }).click();
    return pending;
  };
  await open('get', '/health');
  assert.deepEqual(await (await send('get', '/health')).json(), { status: 'ok' });
  await close();
  report.cases.push('health request through Scalar');

  await open('get', '/v1/models');
  const nativeCatalog = await send('get', '/v1/models');
  assert.equal(nativeCatalog.headers()['x-harness-gateway-catalog-state'], undefined);
  const models = await nativeCatalog.json();
  for (const id of ['codex', 'copilot', 'codex/native-one', 'copilot/native-one']) assert(models.data.some(model => model.id === id));
  await until(async () => (await page.locator('body').innerText()).includes('codex/native-one'), 'model catalog visible in client');
  await close();
  report.cases.push('discovered aliases and native IDs through Scalar');

  await open('post', '/v1/chat/completions');
  const first = await send('post', '/v1/chat/completions');
  assert.equal(first.status(), 200);
  assert.equal((await first.json()).choices[0].message.content, 'hello world');
  report.cases.push('default documented Codex example works without editing');

  const edit = async body => {
    const editor = page.locator('[role="textbox"][contenteditable="true"]').first();
    await editor.click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.insertText(JSON.stringify(body, null, 2));
    await page.keyboard.press('Tab');
    // Scalar's editor commits through a debounced change handler.
    await delay(500);
  };
  const body = (model, text = 'Say hello', stream = false) => ({
    model, messages: [{ role: 'system', content: 'Be brief' }, { role: 'user', content: text }],
    ...(stream ? { stream: true, stream_options: { include_usage: true } } : {}),
  });
  for (const model of ['codex', 'copilot']) {
    await edit(body(model));
    const response = await send('post', '/v1/chat/completions');
    assert.equal(response.status(), 200);
    const completion = await response.json();
    assert.equal(completion.model, model);
    assert.equal(completion.choices[0].message.content, 'hello world');
    report.cases.push(`${model}: buffered completion`);

    await edit(body(model, 'Say hello', true));
    const stream = await send('post', '/v1/chat/completions');
    assert.equal(JSON.parse(stream.request().postData()).stream, true);
    assert.equal(stream.headers()['content-type'], 'text/event-stream');
    const streamText = await stream.text();
    assert(streamText.endsWith('data: [DONE]\n\n'));
    assert(streamText.includes('hello '));
    assert(streamText.includes('"total_tokens"'));
    await until(async () => (await page.locator('body').innerText()).includes('[DONE]'), `${model} SSE response visible`);
    report.cases.push(`${model}: successful SSE visible, including [DONE] and usage`);

    await edit(body(model, 'hold', true));
    const active = await send('post', '/v1/chat/completions');
    let finished = false;
    active.finished().then(() => { finished = true; }, () => { finished = true; });
    await until(async () => /\bready\b/.test(await page.locator('body').innerText()), `${model} incremental SSE before completion`);
    assert.equal(finished, false, 'UI must show output before the stream finishes');
    const pids = await liveCLIs();
    assert.equal(pids.length, 1, 'one fixture CLI must still be active');
    if (process.platform === 'linux') assert.equal(await readlink(`/proc/${pids[0]}/exe`), `${runtime}/${model}-fixture`);
    report.activeButtons = await page.getByRole('button').allTextContents();
    const cancel = page.getByRole('button', { name: /^Cancel/ }).first();
    await cancel.click({ timeout: 3000 });
    await until(async () => (await liveCLIs()).length === 0, `${model} CLI reaped after Cancel`);
    await edit(body(model));
    const recovered = await send('post', '/v1/chat/completions');
    assert.equal(recovered.status(), 200);
    assert.equal((await recovered.json()).choices[0].message.content, 'hello world');
    report.cases.push(`${model}: text arrives before stream completion; Cancel reaps PID ${pids[0]} and capacity recovers`);
  }

  await edit({ ...body('codex'), temperature: 0.5 });
  const invalid = await send('post', '/v1/chat/completions');
  assert.equal(invalid.status(), 400);
  assert.equal((await invalid.json()).error.code, 'invalid_request');
  await until(async () => (await page.locator('body').innerText()).includes('unknown field'), 'error response visible');
  report.cases.push('unsupported request returns a visible HTTP 400 error');
  await page.screenshot({ path: `${artifacts}/docs-client.png` });
  await close();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`${base}/docs`);
  await page.getByRole('heading', { name: 'Harness-Gateway', exact: true }).waitFor();
  await page.screenshot({ path: `${artifacts}/docs-mobile.png` });
  report.cases.push('mobile render');
  assert.deepEqual(report.external, []);
  assert.deepEqual(report.errors, []);
  await until(async () => (await liveCLIs()).length === 0, 'all fixture CLIs stopped');
  report.passed = true;
  delete report.activeButtons;
}

try {
  await mkdir(artifacts, { recursive: true });
  runtime = await mkdtemp(join(tmpdir(), 'harness-gateway-browser-'));
  report.runtime = runtime;
  await mkdir(`${runtime}/pids`);
  await build(['build', '-o', `${runtime}/gateway`, './cmd/harness-gateway']);
  for (const model of ['codex', 'copilot']) await build(['test', '-c', '-o', `${runtime}/${model}-fixture`, `./internal/adapters/outbound/${model}`]);
  interruption.signal.throwIfAborted();
  gateway = spawn(`${runtime}/gateway`, [
    '-l', '127.0.0.1:0', '-c', '1', '-t', '30s',
    '--codex-path', `${runtime}/codex-fixture`, '--copilot-path', `${runtime}/copilot-fixture`,
  ], { env: { ...process.env,
    HARNESS_GATEWAY_CODEX_TEST: 'acceptance', HARNESS_GATEWAY_COPILOT_TEST: 'acceptance',
    HARNESS_GATEWAY_ACCEPTANCE_PIDS: `${runtime}/pids`,
    HARNESS_GATEWAY_CODEX_DEGRADED_CATALOG: `${runtime}/degraded-catalog`,
    HARNESS_GATEWAY_COPILOT_LOG: `${runtime}/copilot.log`,
    HARNESS_GATEWAY_COPILOT_PID: `${runtime}/copilot.pid`,
  } });
  report.gatewayPID = gateway.pid;
  gatewayDone = new Promise(resolve => gateway.once('close', resolve));
  gateway.stderr.on('data', data => { log += data; });
  gateway.on('error', error => { log += error.message; });
  await Promise.race([checks(), interrupted]);
} catch (error) {
  report.passed = false;
  report.failure = error.stack;
  if (page && !report.interrupted) {
    await bounded(page.screenshot({ path: `${artifacts}/failure.png` }), 'failure screenshot', 2000).catch(() => {});
    await bounded(page.locator('body').innerText(), 'failure body', 2000).then(text => writeFile(`${artifacts}/failure-body.txt`, text)).catch(() => {});
  }
  if (!report.interrupted) process.exitCode = 1;
} finally {
  await cleanup();
  process.off('SIGINT', onInterrupt);
  process.off('SIGTERM', onTerminate);
}
// Interruption or a failed close may leave an unrelated pending Playwright
// promise. Owned resources and diagnostics have been handled before exiting.
if (report.interrupted || report.cleanupFailures) process.exit(process.exitCode || 1);
