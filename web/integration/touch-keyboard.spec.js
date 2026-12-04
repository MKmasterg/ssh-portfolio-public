const { test, expect } = require('@playwright/test');

test('a vertical swipe scrolls the guest history without moving the page or focusing input', async ({ page, hasTouch, browserName }) => {
  test.skip(!hasTouch, 'Requires a touch browser profile');
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto('/');
  await page.getByRole('button', { name: 'Open terminal' }).tap();
  await page.keyboard.insertText(await page.locator('.terminal-prompt-command code').innerText());
  await page.keyboard.press('Enter');
  const output = page.locator('.xterm-rows');
  await expect(output).toContainText('▶');
  await page.keyboard.insertText("printf 'scroll-row-%03d\\n' {1..120}");
  await page.keyboard.press('Enter');
  await expect(output).toContainText('scroll-row-120');

  const input = page.locator('.xterm-helper-textarea');
  await input.blur();
  const pageTop = await page.evaluate(() => window.scrollY);
  const terminal = page.locator('.xterm-screen');
  const cdp = browserName === 'chromium' ? await page.context().newCDPSession(page) : null;
  const dispatchSwipe = (from, to) => terminal.evaluate((screen, { from, to }) => {
    const touch = clientY => ({ clientX: 100, clientY });
    const emit = (type, touches) => {
      const event = new Event(type, { bubbles: true, cancelable: true });
      Object.defineProperty(event, 'touches', { value: touches });
      screen.dispatchEvent(event);
    };
    emit('touchstart', [touch(from)]);
    emit('touchmove', [touch(to)]);
    emit('touchend', []);
  }, { from, to });
  const swipe = async (from, to) => {
    if (!cdp) return dispatchSwipe(from, to);
    const box = await terminal.boundingBox();
    const point = offset => ({ x: box.x + 100, y: box.y + offset });
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [point(from)] });
    for (let step = 1; step <= 5; step++) {
      const offset = from + (to - from) * step / 5;
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [point(offset)] });
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  await swipe(100, 370);
  await expect(output).toContainText('scroll-row-095');
  await expect(output).not.toContainText('scroll-row-120');
  await swipe(370, 100);
  await expect(output).toContainText('scroll-row-120');
  await expect(input).not.toBeFocused();
  expect(await page.evaluate(() => window.scrollY)).toBe(pageTop);
  await cdp?.detach();
});

test('touch input stays focused and fits the visible viewport', async ({ page, hasTouch }) => {
  test.skip(!hasTouch, 'Requires a touch browser profile');
  const guestOutput = [];
  page.on('websocket', socket => {
    socket.on('framereceived', ({ payload }) => {
      if (Buffer.isBuffer(payload)) guestOutput.push(payload);
    });
  });
  await page.setViewportSize({ width: 430, height: 730 });
  await page.goto('/');
  await page.getByRole('button', { name: 'Open terminal' }).tap();
  const panel = page.locator('#terminal-panel');
  await expect(panel).toHaveClass(/expanded/);
  const input = page.locator('.xterm-helper-textarea');
  await expect(input).toBeFocused();
  await page.keyboard.insertText(await page.locator('.terminal-prompt-command code').innerText());
  await page.keyboard.press('Enter');
  await expect(page.locator('#status')).toHaveText('Connected');
  await expect(input).toBeFocused();
  const output = page.locator('.xterm-rows');
  await expect(output).toContainText('▶');
  await expect(output).toContainText('tour - Explore the portfolio');

  // Keep the layout viewport in landscape and mimic the native keyboard's
  // reduction of the visual viewport.
  await page.setViewportSize({ width: 667, height: 375 });
  await page.evaluate(() => {
    Object.defineProperty(window.visualViewport, 'height', { configurable: true, value: 195 });
    window.visualViewport.dispatchEvent(new Event('resize'));
  });
  const control = page.getByRole('button', { name: 'Ctrl', exact: true });
  await expect(panel).toHaveClass(/keyboard-visible/);
  for (const selector of ['.starfield', '.hero', '.terminal-heading', '.site-footer']) {
    await expect(page.locator(selector)).toBeHidden();
  }
  const ctrlBox = await control.boundingBox();
  const frame = await page.locator('.terminal-frame').boundingBox();
  expect(ctrlBox.y + ctrlBox.height).toBeLessThanOrEqual(195);
  expect(frame.height).toBeGreaterThanOrEqual(48);
  const screen = page.locator('.xterm-screen');
  await expect.poll(async () => {
    const box = await screen.boundingBox();
    return frame.y + frame.height - (box.y + box.height);
  }).toBeGreaterThanOrEqual(4);

  await page.keyboard.insertText("printf '%s%s\\n' INTERRUPT_ READY; sleep 10");
  await page.keyboard.press('Enter');
  await expect.poll(() => Buffer.concat(guestOutput).toString()).toContain('INTERRUPT_READY');
  await control.tap();
  await expect(input).toBeFocused();
  await expect(control).toHaveAttribute('aria-pressed', 'true');
  await expect(control).toHaveCSS('background-color', 'rgb(22, 58, 53)');
  await input.evaluate(textarea => {
    textarea.dispatchEvent(new CompositionEvent('compositionstart'));
    textarea.value += 'c';
    textarea.dispatchEvent(new CompositionEvent('compositionupdate', { data: 'c' }));
    textarea.dispatchEvent(new CompositionEvent('compositionend', { data: 'c' }));
  });
  await expect(control).toHaveAttribute('aria-pressed', 'false');
  await expect(control).toHaveCSS('background-color', 'rgb(16, 33, 40)');
  await expect(output).toContainText(/130\s*▶/);
  await page.keyboard.insertText("printf '%s%s\\n' touch_ café");
  await page.keyboard.press('Enter');
  await page.evaluate(() => {
    delete window.visualViewport.height;
    window.visualViewport.dispatchEvent(new Event('resize'));
  });
  await expect(input).not.toBeFocused();
  await expect(output).toContainText('touch_café', { timeout: 5000 });

  // Expand while the footer is scrolled into the same viewport as the keys.
  await page.setViewportSize({ width: 430, height: 730 });
  const footer = page.locator('.site-footer');
  const collapse = page.getByRole('button', { name: 'Exit expanded view' });
  await collapse.tap();
  await footer.scrollIntoViewIfNeeded();
  await page.getByRole('button', { name: 'Expand', exact: true }).tap();
  await expect(footer).toBeHidden();
  await control.tap();
  await expect(control).toHaveAttribute('aria-pressed', 'true');
  await control.tap();
  await expect(control).toHaveAttribute('aria-pressed', 'false');
  await expect(control).toHaveCSS('background-color', 'rgb(16, 33, 40)');
  const keyboard = page.getByRole('button', { name: 'Keyboard', exact: true });
  await keyboard.tap();
  await expect(input).toBeFocused();
  await page.evaluate(() => {
    Object.defineProperty(window.visualViewport, 'height', { configurable: true, value: 360 });
    window.visualViewport.dispatchEvent(new Event('resize'));
  });
  await expect(panel).toHaveClass(/keyboard-visible/);
  await page.keyboard.insertText('tour');
  await page.keyboard.press('Enter');
  await expect(output).toContainText('MKmaster / Portfolio');
  await page.getByRole('button', { name: 'Arrow down', exact: true }).tap();
  await expect(output).toContainText('> Projects');
  await page.evaluate(() => {
    delete window.visualViewport.height;
    window.visualViewport.dispatchEvent(new Event('resize'));
  });
  await expect(input).not.toBeFocused();
  await expect(output).toContainText('MKmaster / Portfolio');
  await page.getByRole('button', { name: 'Arrow right', exact: true }).tap();
  await expect(output).toContainText('Projects / README');
  await expect(input).not.toBeFocused();
  await page.getByRole('button', { name: 'More keys' }).tap();
  const backspace = page.getByRole('button', { name: 'Backspace', exact: true });
  await expect(backspace).toBeVisible();
  expect(await backspace.evaluate(button => button.scrollWidth <= button.clientWidth)).toBe(true);
  await collapse.tap();
  await expect(footer).toBeVisible();
});
