import { useState } from 'react';

const primary = [
  ['Esc', 'Escape'], ['Tab', 'Tab'], ['Ctrl', 'Ctrl'], ['Alt', 'Alt'],
  ['←', 'ArrowLeft', 'Arrow left'], ['↑', 'ArrowUp', 'Arrow up'],
  ['↓', 'ArrowDown', 'Arrow down'], ['→', 'ArrowRight', 'Arrow right'],
];
const more = [
  ['Enter', 'Enter'], ['Backspace', 'Backspace'], ['Delete', 'Delete'],
  ['Home', 'Home'], ['End', 'End'], ['Page Up', 'PageUp'], ['Page Down', 'PageDown'],
  ...Array.from({ length: 12 }, (_, i) => [`F${i + 1}`, `F${i + 1}`]),
  ...['/', '~', '|', '>', '<', '-', '_', '\\', '`'].map((key) => [key, key]),
];

export function TerminalKeyBar({ sessionRef, modifier, keepInputFocus }) {
  const [moreOpen, setMoreOpen] = useState(false);
  // Keep the terminal ready for the next physical or software keystroke.
  const preserveTerminalFocus = (event) => {
    if (keepInputFocus && document.activeElement?.closest('.xterm')) event.preventDefault();
  };
  const keyButton = ([label, key, accessibleName]) => (
    <button
      className="terminal-key"
      type="button"
      key={key}
      aria-label={accessibleName || undefined}
      aria-pressed={key === 'Ctrl' || key === 'Alt' ? modifier === key : undefined}
      onMouseDown={preserveTerminalFocus}
      onClick={() => key === 'Ctrl' || key === 'Alt'
        ? sessionRef.current?.toggleModifier(key)
        : sessionRef.current?.sendKey(key)}
    >{label}</button>
  );
  const control = (label, bytes) => (
    <button className="terminal-key" type="button" onMouseDown={preserveTerminalFocus}
      onClick={() => sessionRef.current?.sendControl(bytes)}>{label}</button>
  );
  return (
    <div className="terminal-keybar" aria-label="Terminal keys">
      <div className="terminal-key-row">
        {primary.map(keyButton)}
        <button className="terminal-key" type="button" aria-expanded={moreOpen}
          aria-controls="terminal-more-keys" onMouseDown={preserveTerminalFocus}
          onClick={() => setMoreOpen(!moreOpen)}>More keys</button>
      </div>
      {moreOpen && <div id="terminal-more-keys" className="terminal-more-keys">
        <div className="terminal-key-row">{more.map(keyButton)}</div>
        <div className="terminal-key-row" aria-label="Dashboard and control actions">
          {control('Ctrl-C', '\x03')}{control('Ctrl-D', '\x04')}
          {control('Pane (Ctrl-P)', '\x10')}{control('Resize (Ctrl-N)', '\x0e')}{control('Quit (Ctrl-Q)', '\x11')}
          <button className="terminal-key" type="button" onMouseDown={preserveTerminalFocus}
            onClick={() => sessionRef.current?.copySelection()}>Copy selection</button>
        </div>
      </div>}
    </div>
  );
}
