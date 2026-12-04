const { test, expect } = require('@playwright/test');

const terminal = page => page.locator('#terminal');
const input = page => page.locator('.xterm-helper-textarea');
const output = page => page.locator('.xterm-rows');

async function open(page) {
  await page.goto('/');
  await page.getByRole('button', { name: 'Open terminal' }).click();
  await expect(page.locator('.terminal-prompt-command code')).toBeVisible();
}
async function connect(page) {
  await open(page);
  await submitSSH(page);
  await expect(page.locator('#status')).toHaveText('Connected', { timeout: 45000 });
  await expect(output(page)).toContainText(/▶/, { timeout: 45000 });
}
async function submitSSH(page) {
  const ssh = await page.locator('.terminal-prompt-command code').innerText();
  await type(page, ssh);
  await page.keyboard.press('Enter');
}
async function type(page, value) {
  await input(page).focus();
  await page.keyboard.type(value);
}
async function command(page, value, result) {
  await type(page, value);
  await page.keyboard.press('Enter');
  await expect(output(page)).toContainText(result);
}
async function keybar(page) {
  const keys = page.getByRole('button', { name: 'Keys', exact: true });
  if (await keys.isVisible() && await keys.getAttribute('aria-pressed') !== 'true') await keys.click();
}

test('typed entry creates one session and invalid input stays local', async ({ page }) => {
  const sockets = [];
  page.on('websocket', ws => { if (new URL(ws.url()).pathname === '/ws') sockets.push(ws); });
  await open(page);
  expect(sockets).toHaveLength(0);
  await type(page, 'invalid command');
  await page.keyboard.press('Enter');
  expect(sockets).toHaveLength(0);
  await expect(page.getByRole('button', { name: 'Run shown command' })).toHaveCount(0);
  await submitSSH(page);
  await expect(page.locator('#status')).toHaveText('Connected', { timeout: 45000 });
  expect(sockets).toHaveLength(1);
  const indicator = await page.locator('#status').evaluate(element => ({
    dot: getComputedStyle(element, '::before').backgroundColor,
    text: getComputedStyle(element).color,
  }));
  expect(indicator.dot).toBe('rgb(93, 242, 165)');
  expect(indicator.text).toBe(indicator.dot);
  await command(page, "printf '%s%s\\n' TYPED_ ENTRY_OK", 'TYPED_ENTRY_OK');
  await keybar(page);
  const ctrl = page.getByRole('button', { name: 'Ctrl', exact: true });
  await ctrl.click();
  await expect(ctrl).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('button', { name: 'Disconnect' }).click();
  await expect(page.locator('#status')).not.toHaveText('Connected');
  await page.getByRole('button', { name: /Connect again|Open terminal/ }).click();
  await submitSSH(page);
  await page.keyboard.press('Enter');
  await expect(page.locator('#status')).toHaveText('Connected', { timeout: 45000 });
  expect(sockets).toHaveLength(2);
  await keybar(page);
  await expect(ctrl).toHaveAttribute('aria-pressed', 'false');
  await command(page, "printf '%s%s\\n' RECONNECT_ OK", 'RECONNECT_OK');
});

test('guest receives key bar input and survives resize', async ({ page }, testInfo) => {
  const inputFrames = [];
  page.on('websocket', socket => {
    socket.on('framesent', ({ payload }) => {
      if (Buffer.isBuffer(payload)) inputFrames.push(payload.toString());
    });
  });
  await connect(page);
  await keybar(page);
  await command(page, 'export PORTFOLIO_MARKER=RESIZE_SURVIVED', 'PORTFOLIO_MARKER');
  await command(page, "printf '%s%s\\n' COMPLETION_ OK > /tmp/portfolio-completion-file", 'portfolio-completion-file');
  await type(page, 'cat /tmp/portfolio-completion-f');
  await page.getByRole('button', { name: 'Tab', exact: true }).click();
  await input(page).focus();
  await page.keyboard.press('Enter');
  await expect(output(page)).toContainText('COMPLETION_OK');
  await command(page, "printf '%s%s\\n' HISTORY_ MARKER", 'HISTORY_MARKER');
  const previous = (await output(page).innerText()).split('HISTORY_MARKER').length;
  const up = page.getByRole('button', { name: 'Arrow up', exact: true });
  await up.click();
  await up.click();
  await page.getByRole('button', { name: 'Arrow down', exact: true }).click();
  await input(page).focus();
  await page.keyboard.press('Enter');
  await expect.poll(async () => (await output(page).innerText()).split('HISTORY_MARKER').length).toBeGreaterThan(previous);
  await type(page, 'sleep 10');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Ctrl', exact: true }).click();
  await type(page, 'c');
  await command(page, "printf '%s%s\\n' AFTER_ INTERRUPT", 'AFTER_INTERRUPT');
  await page.getByRole('button', { name: 'More keys' }).click();
  await type(page, 'printf SYMBOL');
  await page.getByRole('button', { name: '_', exact: true }).click();
  await type(page, 'OK');
  await page.keyboard.press('Enter');
  await expect.poll(async () => (await output(page).innerText()).split('SYMBOL_OK').length).toBeGreaterThan(2);
  await input(page).focus();
  await input(page).evaluate(el => {
    const data = new DataTransfer();
    data.setData('text/plain', "printf '%s%s\\n' BRACKETED_ PASTE");
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect.poll(() => inputFrames.some(frame => frame.startsWith('\x1b[200~') && frame.endsWith('\x1b[201~'))).toBe(true);
  await page.keyboard.press('Enter');
  await expect(output(page)).toContainText('BRACKETED_PASTE');
  await input(page).evaluate(el => {
    const data = new DataTransfer();
    data.setData('text/plain', 'x'.repeat(17000));
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(page.getByText('Input is too large. Send at most 16 KiB at a time.')).toBeVisible();
  await command(page, "printf '%s%s\\n' AFTER_ PASTE", 'AFTER_PASTE');
  await page.getByRole('button', { name: 'More keys' }).click();
  await type(page, 'vi /tmp/portfolio-vi');
  await page.keyboard.press('Enter');
  await type(page, 'iEDITED');
  await page.getByRole('button', { name: 'Esc', exact: true }).click();
  await type(page, ':wq');
  await page.keyboard.press('Enter');
  await command(page, 'cat /tmp/portfolio-vi', 'EDITED');
  await command(page, "printf SIZEBEFORE=; stty size", /SIZEBEFORE=\d+\s+\d+/);
  const before = (await output(page).innerText()).match(/SIZEBEFORE=(\d+)\s+(\d+)/).slice(1).map(Number);
  await page.setViewportSize({ width: 700, height: 390 });
  const expand = page.getByRole('button', { name: 'Expand', exact: true });
  if (await expand.isVisible()) await expand.click();
  await command(page, 'echo $PORTFOLIO_MARKER', 'RESIZE_SURVIVED');
  await command(page, "printf SIZEAFTER=; stty size", /SIZEAFTER=\d+\s+\d+/);
  const after = (await output(page).innerText()).match(/SIZEAFTER=(\d+)\s+(\d+)/).slice(1).map(Number);
  expect(after).not.toEqual(before);
  const box = await terminal(page).boundingBox();
  expect(box).not.toBeNull();
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(701);
  await testInfo.attach('viewport', { body: JSON.stringify({ project: testInfo.project.name, viewport: page.viewportSize() }), contentType: 'application/json' });
});

test('capacity releases and retry starts a fresh session', async ({ browser, page }) => {
  await connect(page);
  const other = await browser.newPage({ baseURL: process.env.PORTFOLIO_TEST_URL });
  try {
    await open(other);
    await submitSSH(other);
    await expect(other.locator('#status')).toHaveText('At capacity', { timeout: 45000 });
    await page.getByRole('button', { name: 'Disconnect' }).click();
    await expect.poll(async () => {
      await other.getByRole('button', { name: 'Try again' }).click();
      await submitSSH(other);
      await expect(other.locator('#status')).toHaveText(/Connected|At capacity/, { timeout: 45000 });
      return other.locator('#status').innerText();
    }, { timeout: 45000, intervals: [1000, 2000, 4000] }).toBe('Connected');
    await command(other, "printf '%s%s\\n' RETRY_ OK", 'RETRY_OK');
  } finally { await other.close(); }
});

test('cancel closes a pending session and allows retry', async ({ page }) => {
  let first = true;
  let ready = false;
  let closed = false;
  await page.routeWebSocket('**/ws', (socket) => {
    const server = socket.connectToServer();
    if (!first) return;
    first = false;
    // Hold the first ready message so the test can always cancel during setup.
    server.onMessage(message => {
      if (typeof message === 'string' && JSON.parse(message).type === 'ready') ready = true;
    });
    socket.onClose(() => { server.close(); });
    server.onClose(() => { closed = true; });
  });
  await open(page);
  await submitSSH(page);
  await expect.poll(() => ready).toBe(true);
  await page.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByText('Connection cancelled.', { exact: false })).toBeVisible();
  await expect.poll(() => closed).toBe(true);
  await page.getByRole('button', { name: 'Connect again' }).click();
  await submitSSH(page);
  await expect(page.locator('#status')).toHaveText('Connected');
});
