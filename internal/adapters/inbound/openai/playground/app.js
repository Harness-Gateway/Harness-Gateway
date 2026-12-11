const field = id => document.getElementById(id);
const model = field('model');
const discover = field('discover');
const send = field('send');
const cancel = field('cancel');
const reply = field('reply');
const aliases = Array.from(model.options, option => option.value);
let active;

function errorMessage(error, requestID) {
  return requestID ? `${error.message} (Request ID ${requestID})` : error.message;
}

async function checkResponse(response) {
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error?.message || `HTTP ${response.status}`);
  }
}

function replaceModels(data) {
  const selected = model.value;
  const ids = [...new Set([...aliases, ...data.map(entry => entry.id)])];
  model.replaceChildren(...ids.map(id => new Option(id, id)));
  if (ids.includes(selected)) model.value = selected;
}

const initialCatalog = new AbortController();
async function loadCachedModels() {
  const status = field('catalog-status');
  try {
    const response = await fetch('/v1/models?discovery=cache', {
      cache: 'no-store', signal: initialCatalog.signal,
    });
    await checkResponse(response);
    const {data} = await response.json();
    if (initialCatalog.signal.aborted) return;
    replaceModels(data);
    const states = (response.headers.get('X-Harness-Gateway-Catalog-State') || '')
      .split(',').map(entry => entry.trim());
    const stale = states.filter(entry => entry.endsWith('=stale')).map(entry => entry.split('=')[0]);
    status.textContent = stale.length
      ? `Cached models may be out of date for ${stale.join(', ')}.`
      : data.some(entry => !aliases.includes(entry.id)) ? 'Cached models loaded.' : 'Native models are loaded on request.';
  } catch (error) {
    if (!initialCatalog.signal.aborted) status.textContent = error.message;
  }
}
loadCachedModels();

let discovering = false;
discover.addEventListener('click', async () => {
  if (active || discovering) return;
  initialCatalog.abort();
  discovering = true;
  discover.setAttribute('aria-disabled', 'true');
  field('catalog-status').textContent = 'Loading native models…';
  let requestID;
  try {
    const response = await fetch('/v1/models', {cache: 'no-store'});
    requestID = response.headers.get('X-Request-ID');
    await checkResponse(response);
    const {data} = await response.json();
    replaceModels(data);
    const degraded = response.headers.get('X-Harness-Gateway-Degraded-Providers');
    field('catalog-status').textContent = degraded
      ? errorMessage(new Error(`Model discovery unavailable for ${degraded}. Available models are listed.`), requestID)
      : 'Model list updated.';
  } catch (error) {
    field('catalog-status').textContent = errorMessage(error, requestID);
  } finally {
    discovering = false;
    if (!active) discover.removeAttribute('aria-disabled');
  }
});

async function streamText(body, emit) {
  const reader = body.pipeThrough(new TextDecoderStream()).getReader();
  let pending = '';
  try {
    for (;;) {
      const {value, done} = await reader.read();
      if (done) throw new Error('The reply stream ended before completion.');
      pending += value;
      // The gateway emits one data line per SSE event, terminated by a blank line.
      let end;
      while ((end = pending.indexOf('\n\n')) !== -1) {
        const event = pending.slice(0, end);
        pending = pending.slice(end + 2);
        if (!event.startsWith('data: ')) continue;
        const data = event.slice(6);
        if (data === '[DONE]') return;
        const chunk = JSON.parse(data);
        if (chunk.error) throw new Error(chunk.error.message);
        const text = chunk.choices?.[0]?.delta?.content;
        if (text) emit(text);
      }
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

cancel.addEventListener('click', () => active?.abort());
field('chat').addEventListener('submit', async event => {
  event.preventDefault();
  if (active) return;
  const prompt = field('prompt');
  if (!prompt.value.trim()) {
    field('chat-status').textContent = 'Enter a prompt.';
    prompt.focus();
    return;
  }
  const controller = new AbortController();
  active = controller;
  discover.setAttribute('aria-disabled', 'true');
  send.disabled = true;
  cancel.disabled = false;
  cancel.focus();
  const text = document.createTextNode('');
  reply.replaceChildren(text);
  field('first-text').textContent = '—';
  field('chat-status').textContent = 'Waiting for first text…';
  const start = performance.now();
  const elapsed = () => `${((performance.now() - start) / 1000).toFixed(2)} s`;
  const updateElapsed = () => { field('elapsed').textContent = elapsed(); };
  updateElapsed();
  const timer = setInterval(updateElapsed, 100);
  let requestID;
  let receivedText = false;
  try {
    const response = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({model: model.value, messages: [{role: 'user', content: prompt.value}], stream: true}),
      signal: controller.signal,
    });
    requestID = response.headers.get('X-Request-ID');
    await checkResponse(response);
    await streamText(response.body, delta => {
      if (!receivedText) {
        receivedText = true;
        field('first-text').textContent = elapsed();
        field('chat-status').textContent = 'Streaming reply…';
      }
      text.appendData(delta);
    });
    field('chat-status').textContent = 'Reply complete.';
  } catch (error) {
    field('chat-status').textContent = controller.signal.aborted
      ? 'Reply canceled.'
      : errorMessage(error, requestID);
  } finally {
    clearInterval(timer);
    updateElapsed();
    active = undefined;
    if (!discovering) discover.removeAttribute('aria-disabled');
    send.disabled = false;
    if (document.activeElement === cancel) send.focus();
    cancel.disabled = true;
  }
});
