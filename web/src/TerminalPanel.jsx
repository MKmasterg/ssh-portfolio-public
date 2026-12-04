import { useEffect, useRef, useState } from 'react';
import { TerminalSession } from './TerminalSession.js';
import { TerminalKeyBar } from './TerminalKeyBar.jsx';

const initialState = { name: 'idle', detail: '' };
const statusText = { idle: 'Offline', connecting: 'Connecting', prompt: 'Enter SSH command', connected: 'Connected', capacity: 'At capacity', failed: 'Not connected', ended: 'Session ended' };
const overlayText = {
  idle: { title: 'Terminal is offline', text: 'Select Open terminal, then type the SSH command.', action: 'Open terminal' },
  connecting: { title: 'Connecting', text: 'This may take a few seconds.', action: 'Cancel' },
  capacity: { title: 'All sessions are busy', text: 'Please try again shortly.', action: 'Try again' },
  failed: { title: 'Connection failed', text: 'Please try again.', action: 'Try again' },
  ended: { title: 'Session ended', text: 'Connect again to start a new session.', action: 'Connect again' },
};

function touchLayout() {
  return window.matchMedia('(pointer: coarse)').matches || window.matchMedia('(max-width: 650px)').matches;
}

export function TerminalPanel({ protocol, minCols, minRows, sshCommand }) {
  const mountRef = useRef(null);
  const panelRef = useRef(null);
  const sessionRef = useRef(null);
  const [view, setView] = useState(initialState);
  const [notice, setNotice] = useState('');
  const [size, setSize] = useState({ cols: 0, rows: 0 });
  const [expanded, setExpanded] = useState(false);
  const [keysOverride, setKeysOverride] = useState(null);
  const [touch, setTouch] = useState(touchLayout);
  const [screenReaderMode, setScreenReaderMode] = useState(() => !touchLayout());
  const [modifier, setModifier] = useState('');
  const [keyboardVisible, setKeyboardVisible] = useState(false);
  const [shortViewport, setShortViewport] = useState(false);
  const [copyFallback, setCopyFallback] = useState('');

  useEffect(() => {
    const phone = window.matchMedia('(pointer: coarse) and (max-width: 650px)');
    const fontSize = () => phone.matches ? 12 : 14;
    const session = new TerminalSession(mountRef.current, {
      protocol, sshCommand, fontSize: fontSize(), screenReaderMode: !touchLayout(), onState: setView, onNotice: setNotice, onSize: setSize,
      onModifier: setModifier, onCopyFallback: setCopyFallback,
    });
    sessionRef.current = session;
    const updateFont = () => session.setFontSize(fontSize());
    phone.addEventListener('change', updateFont);
    return () => {
      phone.removeEventListener('change', updateFont);
      session.dispose();
      sessionRef.current = null;
    };
  }, [protocol, sshCommand]);

  useEffect(() => { sessionRef.current?.setScreenReaderMode(screenReaderMode); }, [screenReaderMode]);

  useEffect(() => {
    const change = () => {
      if (!document.fullscreenElement) setExpanded(false);
      sessionRef.current?.fitView();
    };
    const escape = (event) => {
      if (event.key === 'Escape' && !document.fullscreenElement && !event.target.closest?.('.xterm')) setExpanded(false);
    };
    document.addEventListener('fullscreenchange', change);
    document.addEventListener('keydown', escape);
    return () => { document.removeEventListener('fullscreenchange', change); document.removeEventListener('keydown', escape); };
  }, []);

  useEffect(() => {
    const coarse = window.matchMedia('(pointer: coarse)');
    const narrow = window.matchMedia('(max-width: 650px)');
    const update = () => setTouch(touchLayout());
    coarse.addEventListener('change', update);
    narrow.addEventListener('change', update);
    return () => { coarse.removeEventListener('change', update); narrow.removeEventListener('change', update); };
  }, []);

  useEffect(() => {
    const viewport = window.visualViewport;
    let frame;
    let keyboardWasVisible = false;
    const update = () => {
      const panel = panelRef.current;
      if (!panel) return;
      const height = viewport?.height || window.innerHeight;
      const visible = Boolean(touch && viewport && height * viewport.scale < window.innerHeight * 0.8);
      // Android can dismiss the keyboard while leaving xterm's textarea focused.
      if (keyboardWasVisible && !visible) sessionRef.current?.blurInput();
      keyboardWasVisible = visible;
      setKeyboardVisible(visible);
      setShortViewport(height < 260);
      panel.style.setProperty('--visible-height', `${height}px`);
      panel.style.setProperty('--visible-width', `${viewport?.width || window.innerWidth}px`);
      panel.style.setProperty('--visible-top', `${viewport?.offsetTop || 0}px`);
      panel.style.setProperty('--visible-left', `${viewport?.offsetLeft || 0}px`);
    };
    const scheduleUpdate = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(update);
    };
    update();
    viewport?.addEventListener('resize', scheduleUpdate);
    viewport?.addEventListener('scroll', scheduleUpdate);
    window.addEventListener('resize', scheduleUpdate);
    return () => {
      cancelAnimationFrame(frame);
      viewport?.removeEventListener('resize', scheduleUpdate);
      viewport?.removeEventListener('scroll', scheduleUpdate);
      window.removeEventListener('resize', scheduleUpdate);
    };
  }, [touch]);

  useEffect(() => { sessionRef.current?.fitView(); }, [view.name]);
  const active = view.name === 'connected' || view.name === 'prompt';
  const connecting = view.name === 'connecting';
  const showKeys = keysOverride ?? touch;
  const small = size.cols > 0 && (size.cols < minCols || size.rows < minRows);
  const overlay = overlayText[view.name] || overlayText.idle;
  const connect = () => {
    setCopyFallback('');
    if (touch) setExpanded(true);
    sessionRef.current?.connect();
  };
  const disconnect = () => { setCopyFallback(''); sessionRef.current?.disconnect(); };
  const toggleKeys = () => {
    if (showKeys) sessionRef.current?.clearModifier();
    setKeysOverride(!showKeys);
  };
  const toggleExpanded = () => {
    if (document.fullscreenElement) { document.exitFullscreen().catch(() => setExpanded(false)); return; }
    if (expanded) { setExpanded(false); return; }
    if (!touch && panelRef.current?.requestFullscreen) {
      panelRef.current.requestFullscreen({ navigationUI: 'hide' }).then(() => setExpanded(true)).catch(() => setExpanded(true));
    } else setExpanded(true);
  };

  return (
    <section id="terminal-panel" ref={panelRef} className={`terminal-panel${expanded ? ' expanded' : ''}${touch && keyboardVisible && (active || connecting) ? ' keyboard-visible' : ''}${shortViewport ? ' short-viewport' : ''}`}
      data-state={view.name}
      aria-labelledby="terminal-heading" onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) sessionRef.current?.clearModifier();
      }}>
      <div className="terminal-bar">
        <h2 id="terminal-heading">Browser terminal</h2>
        <span id="status" className="status" role="status" aria-live="polite">{statusText[view.name] || statusText.idle}</span>
        <div className="terminal-actions">
          <button className="button primary" type="button" onClick={connect} hidden={active || connecting}>Connect</button>
          <button className="button ghost" type="button" onClick={disconnect} hidden={!active}>Disconnect</button>
          <button className="button ghost" type="button" aria-label={expanded ? 'Exit expanded view' : undefined} aria-pressed={expanded} onClick={toggleExpanded}>{expanded ? 'Collapse' : 'Expand'}</button>
        </div>
      </div>
      {view.name === 'prompt' && <p className="terminal-prompt-command"><code>{sshCommand}</code></p>}
      {active && <div className="terminal-actions terminal-input-actions">
        <button className="button ghost" type="button" onClick={() => sessionRef.current?.focus()}>Keyboard</button>
        <button className="button ghost" type="button" aria-pressed={showKeys} onClick={toggleKeys}>Keys</button>
        <details className="terminal-options">
          <summary className="button ghost">Options</summary>
          <div className="terminal-options-menu">
            <button className="button ghost" type="button" aria-pressed={screenReaderMode} onClick={() => setScreenReaderMode(!screenReaderMode)}>Screen reader mode</button>
            <button className="button ghost" type="button" onClick={() => sessionRef.current?.copySelection()}>Copy selection</button>
          </div>
        </details>
      </div>}
      {notice && <p className="notice" role="status" aria-live="polite">{notice}</p>}
      {copyFallback && <div className="copy-fallback"><label htmlFor="terminal-copy-fallback">Select and copy this text</label><textarea id="terminal-copy-fallback" readOnly value={copyFallback} onFocus={(event) => event.target.select()} /></div>}
      <div className="terminal-frame">
        <div id="terminal" className="terminal">
          <div className="terminal-emulator" ref={mountRef} />
        </div>
        {!active && <div id="overlay" className="overlay">
          <p className="overlay-title">{overlay.title}</p><p className="overlay-text">{view.detail || overlay.text}</p>
          <button className="button primary" type="button" onClick={connecting ? () => sessionRef.current?.cancel() : connect}>{overlay.action}</button>
        </div>}
      </div>
      {active && showKeys && <TerminalKeyBar sessionRef={sessionRef} modifier={modifier} keepInputFocus={!touch || keyboardVisible} />}
      {small && <p className="warning" role="status" aria-live="polite">For the full dashboard, enlarge your window to at least {minCols}×{minRows}.</p>}
    </section>
  );
}
