// xterm renders scrollback in rows and uses a custom scrollbar.
export function attachTouchScroll(container, term, reducedMotion) {
  const screen = container.querySelector('.xterm-screen');
  let gesture;
  let frame;
  let remainder = 0;

  function scrollPixels(pixels) {
    const buffer = term.buffer.active;
    const rowHeight = screen?.clientHeight / term.rows;
    if (!rowHeight || buffer.type !== 'normal') return false;
    const canScroll = pixels < 0 ? buffer.viewportY > 0 : buffer.viewportY < buffer.baseY;
    if (!canScroll) {
      remainder = 0;
      return false;
    }

    remainder += pixels;
    const rows = Math.trunc(remainder / rowHeight);
    if (rows) {
      term.scrollLines(rows);
      remainder -= rows * rowHeight;
    }
    return true;
  }

  function stop() {
    gesture = undefined;
    remainder = 0;
    cancelAnimationFrame(frame);
  }

  function start(event) {
    stop();
    if (event.touches.length !== 1 || event.target.closest('.scrollbar') ||
        !container.closest('.terminal-panel:is(.expanded, .keyboard-visible)') ||
        term.buffer.active.type !== 'normal' || !term.buffer.active.baseY) return;
    const { clientX: x, clientY: y } = event.touches[0];
    gesture = { x, y, time: event.timeStamp, velocity: 0, scrolling: false };
  }

  function move(event) {
    if (!gesture) return;
    if (event.touches.length !== 1) {
      stop();
      return;
    }
    const touch = event.touches[0];
    const delta = gesture.y - touch.clientY;
    if (!gesture.scrolling) {
      if (Math.abs(delta) < 8) return;
      if (Math.abs(touch.clientX - gesture.x) > Math.abs(delta)) {
        stop();
        return;
      }
      gesture.scrolling = true;
    }
    if (event.cancelable) event.preventDefault();
    scrollPixels(delta);
    const elapsed = Math.max(1, event.timeStamp - gesture.time);
    gesture.velocity = Math.max(-1.5, Math.min(1.5, delta / elapsed));
    gesture.y = touch.clientY;
    gesture.time = event.timeStamp;
  }

  function end(event) {
    const last = gesture;
    gesture = undefined;
    if (!last?.scrolling || reducedMotion.matches || event.timeStamp - last.time > 80) return;
    let velocity = last.velocity;
    let previous = performance.now();
    function coast(now) {
      const elapsed = Math.max(0, Math.min(now - previous, 32));
      previous = now;
      velocity *= Math.exp(-elapsed / 115);
      if (Math.abs(velocity) < 0.06 || !scrollPixels(velocity * elapsed)) return;
      frame = requestAnimationFrame(coast);
    }
    frame = requestAnimationFrame(coast);
  }

  container.addEventListener('touchstart', start, { passive: true });
  container.addEventListener('touchmove', move, { passive: false });
  container.addEventListener('touchend', end, { passive: true });
  container.addEventListener('touchcancel', stop);
  const bufferChange = term.buffer.onBufferChange(stop);
  return () => {
    stop();
    container.removeEventListener('touchstart', start);
    container.removeEventListener('touchmove', move);
    container.removeEventListener('touchend', end);
    container.removeEventListener('touchcancel', stop);
    bufferChange.dispose();
  };
}
