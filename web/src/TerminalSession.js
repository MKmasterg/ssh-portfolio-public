import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { attachTouchScroll } from './terminalTouchScroll.js';

const inputHighWater = 64 * 1024;
const inputLowWater = 16 * 1024;
const encoder = new TextEncoder();
const maxInputBytes = 16 * 1024;

function keySequence(key, applicationCursor) {
  const cursor = applicationCursor ? '\x1bO' : '\x1b[';
  const keys = {
    Escape: '\x1b', Tab: '\t', Enter: '\r', Backspace: '\x7f',
    Delete: '\x1b[3~', Home: cursor + 'H', End: cursor + 'F',
    ArrowUp: cursor + 'A', ArrowDown: cursor + 'B',
    ArrowRight: cursor + 'C', ArrowLeft: cursor + 'D',
    PageUp: '\x1b[5~', PageDown: '\x1b[6~',
    F1: '\x1bOP', F2: '\x1bOQ', F3: '\x1bOR', F4: '\x1bOS',
    F5: '\x1b[15~', F6: '\x1b[17~', F7: '\x1b[18~', F8: '\x1b[19~',
    F9: '\x1b[20~', F10: '\x1b[21~', F11: '\x1b[23~', F12: '\x1b[24~',
  };
  return keys[key] || (key.length === 1 ? key : '');
}

const errorText = {
  busy: 'All sessions are busy. Please try again shortly.',
  unavailable: 'The terminal is unavailable right now. Please try again later.',
  timeout: 'The terminal stopped responding. Please reconnect.',
  ended: 'Your session ended unexpectedly. Please reconnect.',
  protocol: 'The connection could not be completed. Please try again.',
};

function clampDimension(value, fallback) {
  const n = Math.floor(value || fallback);
  return Math.min(500, Math.max(1, n));
}

export class TerminalSession {
  constructor(container, options) {
    this.container = container;
    this.options = options;
    this.socket = null;
    this.ready = false;
    this.finished = false;
    this.paused = false;
    this.stateName = 'idle';
    this.modifier = '';
    this.composing = false;
    this.inputSource = '';
    this.inputSourceTimer = null;
    this.lastSize = null;
    this.drainTimer = null;
    this.resizeTimer = null;
    this.reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

    this.term = new Terminal({
      fontFamily: '"JetBrains Mono", "Fira Code", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
      fontSize: options.fontSize,
      lineHeight: 1.2,
      fontWeight: '400',
      fontWeightBold: '600',
      cursorBlink: !this.reducedMotion.matches,
      cursorStyle: 'block',
      scrollback: 5000,
      screenReaderMode: options.screenReaderMode ?? true,
      minimumContrastRatio: 4.5,
      theme: {
        background: '#050b10',
        foreground: '#c9f5e8',
        cursor: '#4de2c5',
        cursorAccent: '#050b10',
        selectionBackground: '#14574f',
        black: '#0a141a',
        red: '#ff6b7a',
        green: '#5df2a5',
        yellow: '#ffd479',
        blue: '#59b7ff',
        magenta: '#c792ea',
        cyan: '#4de2c5',
        white: '#d9f8ef',
        brightBlack: '#54707a',
        brightRed: '#ff8f9b',
        brightGreen: '#84ffc4',
        brightYellow: '#ffe3a3',
        brightBlue: '#8ccfff',
        brightMagenta: '#ddb4f5',
        brightCyan: '#7df0da',
        brightWhite: '#f2fffb',
      },
      linkHandler: {
        activate(_event, uri) {
          let target;
          try {
            target = new URL(uri);
          } catch {
            return;
          }
          if (target.protocol !== 'https:') {
            options.onNotice('Only https links can be opened from the terminal.');
            return;
          }
          if (window.confirm(`Open ${target.href} in a new tab?`)) {
            window.open(target.href, '_blank', 'noopener,noreferrer');
          }
        },
        allowNonHttpProtocols: false,
      },
    });
    this.fitAddon = new FitAddon();
    this.term.loadAddon(this.fitAddon);
    this.term.open(container);
    if (this.term.textarea) {
      this.term.textarea.setAttribute('autocapitalize', 'off');
      this.term.textarea.setAttribute('autocorrect', 'off');
      this.term.textarea.setAttribute('spellcheck', 'false');
      this.term.textarea.addEventListener('compositionstart', () => { this.composing = true; });
      this.term.textarea.addEventListener('compositionend', () => {
        window.setTimeout(() => { this.composing = false; }, 0);
      });
    }

    this.term.attachCustomKeyEventHandler((event) => {
      if (event.type !== 'keydown') return true;
      if (event.key === 'Escape') event.stopPropagation();
      if (this.modifier && !event.ctrlKey && !event.altKey && !event.metaKey &&
          !event.isComposing && event.key.length !== 1 &&
          !['Shift', 'Control', 'Alt', 'Meta', 'Dead', 'Process', 'Unidentified'].includes(event.key)) {
        this.clearModifier();
        this.setNotice('That modifier does not support this key.');
        event.preventDefault();
        return false;
      }
      if (event.ctrlKey && event.shiftKey && event.key.toLowerCase() === 'c') {
        event.preventDefault();
        this.copySelection();
        return false;
      }
      return true;
    });
    // xterm also emits onData for terminal-generated reports. Only DOM input
    // and explicit toolbar actions are eligible for modifier transformation.
    this.onInputEvent = (event) => {
      this.inputSource = event.type === 'paste' ? 'paste' :
        (event.ctrlKey || event.altKey || event.metaKey ? 'shortcut' : 'keyboard');
      window.clearTimeout(this.inputSourceTimer);
      this.inputSourceTimer = window.setTimeout(() => { this.inputSource = ''; }, 0);
    };
    for (const type of ['keydown', 'keypress', 'input', 'paste']) {
      container.addEventListener(type, this.onInputEvent, true);
    }
    this.term.onData((data) => this.handleInput(data));
    this.term.onResize(() => this.scheduleResize());

    this.onWheel = (event) => {
      if (!this.term.textarea || document.activeElement !== this.term.textarea) {
        event.stopPropagation();
      }
    };
    container.addEventListener('wheel', this.onWheel, { capture: true, passive: true });
    this.detachTouchScroll = attachTouchScroll(container, this.term, this.reducedMotion);

    this.resizeObserver = new ResizeObserver(() => {
      window.requestAnimationFrame(() => this.fitView());
    });
    this.resizeObserver.observe(container);

    this.onMotionChange = (event) => {
      this.term.options.cursorBlink = !event.matches;
    };
    this.reducedMotion.addEventListener('change', this.onMotionChange);

    this.setState('idle');
    this.fitView();
  }

  setState(name, detail = '') {
    if (!['prompt', 'connected'].includes(name)) this.clearModifier();
    this.stateName = name;
    this.options.onState({ name, detail });
  }

  setNotice(text) {
    this.options.onNotice(text);
  }

  fitView() {
    try {
      this.fitAddon.fit();
    } catch {
      return;
    }
    this.options.onSize({ cols: this.term.cols, rows: this.term.rows });
  }

  dimensions() {
    return {
      cols: clampDimension(this.term.cols, 80),
      rows: clampDimension(this.term.rows, 24),
    };
  }

  commandInput(data) {
    if (data.startsWith('\x1b')) return;
    for (const ch of data) {
      if (ch === '\r' || ch === '\n') {
        this.term.write('\r\n');
        if (this.command.trim() === this.options.sshCommand) { this.startConnection(); return; }
        this.term.write('Use the SSH command shown above.\r\n$ '); this.command = '';
      } else if (ch === '\x7f' || ch === '\b') {
        if (this.command.length) { this.command = this.command.slice(0, -1); this.term.write('\b \b'); }
      } else if (ch >= ' ' && ch <= '~' && this.command.length < 256) { this.command += ch; this.term.write(ch); }
    }
  }

  connect() {
    if (this.socket || this.stateName === 'connecting' || this.stateName === 'connected') return;
    this.clearModifier();
    this.setNotice('');
    this.command = '';
    this.term.reset();
    this.term.clear();
    this.setState('prompt');
    this.term.write('$ ');
    this.focus();
  }

  focus() {
    this.term.focus();
  }

  blurInput() {
    this.term.blur();
  }

  setScreenReaderMode(enabled) {
    this.term.options.screenReaderMode = Boolean(enabled);
  }

  setFontSize(size) {
    this.term.options.fontSize = size;
    this.fitView();
  }

  toggleModifier(modifier) {
    if (!['Ctrl', 'Alt'].includes(modifier) || !['prompt', 'connected'].includes(this.stateName)) return;
    this.modifier = this.modifier === modifier ? '' : modifier;
    this.options.onModifier?.(this.modifier);
  }

  clearModifier() {
    if (!this.modifier) return;
    this.modifier = '';
    this.options.onModifier?.('');
  }

  handleInput(data) {
    if (data && this.modifier && (this.inputSource || this.composing)) {
      const modifier = this.modifier;
      this.clearModifier();
      if (this.inputSource !== 'paste' && this.inputSource !== 'shortcut' && data.length === 1) {
        if (/^[a-z]$/i.test(data) && modifier === 'Ctrl') {
          data = String.fromCharCode(data.toUpperCase().charCodeAt(0) - 64);
        } else if (/^[ -~]$/.test(data) && modifier === 'Alt') {
          data = '\x1b' + data;
        } else if (/^[\x00-\x7f]$/.test(data)) {
          this.setNotice('That modifier does not support this key.');
          return;
        }
      }
    }
    if (this.stateName === 'prompt') this.commandInput(data);
    else this.sendInput(data);
  }

  sendKey(key) {
    if (!['prompt', 'connected'].includes(this.stateName)) return;
    if (this.modifier && key.length !== 1) {
      this.clearModifier();
      this.setNotice('That modifier does not support this key.');
      return;
    }
    const data = keySequence(key, this.term.modes.applicationCursorKeysMode);
    if (!data) {
      this.clearModifier();
      this.setNotice('That key is not supported.');
      return;
    }
    this.inputSource = 'toolbar';
    try { this.term.input(data, true); }
    finally { this.inputSource = ''; }
  }

  startConnection() {
    if (this.socket || this.stateName !== 'prompt') {
      return;
    }
    this.clearModifier();
    this.finished = false;
    this.ready = false;
    this.paused = false;
    this.term.reset();
    this.term.clear();
    this.setState('connecting');
    window.requestAnimationFrame(() => this.fitView());

    const scheme = location.protocol === 'https:' ? 'wss://' : 'ws://';
    let socket;
    try {
      socket = new WebSocket(scheme + location.host + '/ws', this.options.protocol);
    } catch {
      this.setState('failed', 'Unable to connect. Please try again.');
      return;
    }
    socket.binaryType = 'arraybuffer';
    this.socket = socket;

    socket.addEventListener('open', () => {
      if (this.socket !== socket) return;
      this.fitView();
      const d = this.dimensions();
      socket.send(
        JSON.stringify({ type: 'open', version: 1, term: 'xterm-256color', rows: d.rows, cols: d.cols })
      );
      this.lastSize = d;
    });
    socket.addEventListener('message', (event) => { if (this.socket === socket) this.onMessage(event, socket); });
    socket.addEventListener('close', () => { if (this.socket === socket) this.onClose(); });
    socket.addEventListener('error', () => {
      if (this.socket !== socket) return;
      this.setNotice('Unable to connect. Please try again.');
    });
  }

  sendControl(key) {
    if (!this.ready) return;
    this.clearModifier();
    this.sendInput(key);
  }

  async copySelection() {
    const selection = this.term.getSelection();
    if (!selection) { this.setNotice('Select terminal text first.'); return; }
    try { await navigator.clipboard.writeText(selection); this.setNotice('Selection copied.'); }
    catch {
      this.options.onCopyFallback?.(selection);
      this.setNotice('Copy was blocked. Select the text and use your browser copy menu.');
    }
  }

  cancel() {
    this.clearModifier();
    this.finished = true;
    this.ready = false;
    this.closeSocket();
    this.setState('ended', 'Connection cancelled. Connect again when you’re ready.');
  }

  disconnect() {
    this.clearModifier();
    this.finished = true;
    this.ready = false;
    this.closeSocket();
    this.setState('ended', 'You disconnected. Connect again when you’re ready.');
  }

  dispose() {
    this.closeSocket();
    window.clearTimeout(this.inputSourceTimer);
    window.clearTimeout(this.drainTimer);
    window.clearTimeout(this.resizeTimer);
    this.resizeObserver.disconnect();
    this.detachTouchScroll();
    this.container.removeEventListener('wheel', this.onWheel, { capture: true });
    for (const type of ['keydown', 'keypress', 'input', 'paste']) {
      this.container.removeEventListener(type, this.onInputEvent, true);
    }
    this.reducedMotion.removeEventListener('change', this.onMotionChange);
    this.term.dispose();
  }

  onMessage(event, socket) {
    if (typeof event.data === 'string') {
      this.handleControl(event.data);
      return;
    }
    const bytes = new Uint8Array(event.data);
    const size = bytes.length;
    this.term.write(bytes, () => {
      if (this.socket === socket && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: 'ack', bytes: size }));
      }
    });
  }

  handleControl(payload) {
    let message;
    try {
      message = JSON.parse(payload);
    } catch {
      return;
    }
    switch (message.type) {
      case 'ready':
        this.ready = true;
        this.setState('connected');
        this.fitView();
        this.scheduleResize();
        break;
      case 'exit':
        this.finished = true;
        this.ready = false;
        this.setState('ended', 'Your session ended. Connect again to start a new one.');
        this.closeSocket();
        break;
      case 'error':
        this.finished = true;
        this.ready = false;
        if (message.code === 'busy') {
          this.setState('capacity');
        } else if (message.code === 'ended') {
          this.setState('ended', errorText.ended);
        } else {
          this.setState('failed', errorText[message.code] || 'The connection closed. Please try again.');
        }
        this.closeSocket();
        break;
      default:
        break;
    }
  }

  onClose() {
    this.clearModifier();
    const previous = this.stateName;
    this.socket = null;
    this.ready = false;
    this.paused = false;
    if (this.finished) {
      this.finished = false;
      return;
    }
    if (previous === 'connecting') {
      this.setState(
        'failed',
        'The connection closed before the terminal was ready. Check the local services and try again.'
      );
    } else if (previous === 'connected') {
      this.setState('ended', 'The connection closed. Connect again to start a new session.');
    }
  }

  closeSocket() {
    if (!this.socket) {
      return;
    }
    const current = this.socket;
    this.socket = null;
    this.lastSize = null;
    window.clearTimeout(this.resizeTimer);
    window.clearTimeout(this.drainTimer);
    if (current.readyState === WebSocket.OPEN || current.readyState === WebSocket.CONNECTING) {
      current.close(1000, 'session ended');
    }
  }

  sendInput(data) {
    if (!this.ready || !this.socket || this.socket.readyState !== WebSocket.OPEN) {
      return;
    }
    const bytes = encoder.encode(data);
    if (bytes.length > maxInputBytes) {
      this.setNotice('Input is too large. Send at most 16 KiB at a time.');
      return;
    }
    if (this.socket.bufferedAmount > inputHighWater) {
      this.pauseInput();
      return;
    }
    this.socket.send(bytes);
  }

  pauseInput() {
    if (this.paused) {
      return;
    }
    this.paused = true;
    this.setNotice('The connection is slow; input is paused until the queue drains.');
    this.drainInput();
  }

  drainInput() {
    if (!this.paused || !this.socket) {
      return;
    }
    if (this.socket.bufferedAmount <= inputLowWater) {
      this.paused = false;
      this.setNotice('');
      return;
    }
    this.drainTimer = window.setTimeout(() => this.drainInput(), 200);
  }

  scheduleResize() {
    if (!this.ready || !this.socket) {
      return;
    }
    window.clearTimeout(this.resizeTimer);
    this.resizeTimer = window.setTimeout(() => {
      if (!this.ready || !this.socket || this.socket.readyState !== WebSocket.OPEN) {
        return;
      }
      const d = this.dimensions();
      if (this.lastSize && this.lastSize.rows === d.rows && this.lastSize.cols === d.cols) return;
      this.socket.send(JSON.stringify({ type: 'resize', rows: d.rows, cols: d.cols }));
      this.lastSize = d;
    }, 150);
  }
}
