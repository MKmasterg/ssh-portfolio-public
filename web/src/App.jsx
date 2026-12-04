import { useEffect, useRef, useState } from 'react';
import { TerminalPanel } from './TerminalPanel.jsx';

function Stars() {
  const stars = Array.from({ length: 70 }, (_, i) => ({
    left: `${(i * 47.3 + 11) % 100}%`, top: `${(i * 73.7 + 19) % 100}%`,
    delay: `${-(i % 13) * 0.31}s`, duration: `${2.8 + (i % 7) * 0.42}s`,
  }));
  return <div className="starfield" aria-hidden="true"><div className="star-glow" />{stars.map((s, i) => <i key={i} style={{ left: s.left, top: s.top, animationDelay: s.delay, animationDuration: s.duration }} />)}</div>;
}

function SSHSection({ command }) {
  const ref = useRef(null);
  const [visible, setVisible] = useState(false);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => { if (entry.isIntersecting) { setVisible(true); observer.disconnect(); } }, { threshold: 0.3 });
    if (ref.current) observer.observe(ref.current);
    return () => observer.disconnect();
  }, []);
  const copy = async () => { try { await navigator.clipboard.writeText(command); setCopied(true); setTimeout(() => setCopied(false), 2000); } catch { setCopied(false); } };
  return <section className="chapter ssh-section" id="ssh" ref={ref}>
    <div className="chapter-content">
      <p className="section-index">01 / CONNECT</p>
      <h2>SSH it<span className="accent">.</span></h2>
      <p className="section-intro">Open your terminal and run</p>
      <div className="command-block"><span className="prompt-sign" aria-hidden="true">$</span><code aria-label={command}><span aria-hidden="true" className={`typed ${visible ? 'typing' : ''}`} style={{'--chars': command.length}}>{command}</span></code><span className="typing-cursor" aria-hidden="true" /><button className="copy-command" onClick={copy}>{copied ? 'Copied' : 'Copy'}</button></div>
      <div className="no-client"><p>No SSH client? <span>Don’t worry.</span></p><a href="#browser-terminal" className="scroll-cue">SCROLL DOWN <span aria-hidden="true">↓</span></a></div>
    </div>
  </section>;
}

export function App({ config }) {
  return <>
    <Stars />
    <a className="skip" href="#browser-terminal">Skip to terminal</a>
    <main className="journey">
      <section className="chapter hero"><div className="hero-content"><p className="section-index">WELCOME / 00</p><h1>Saleh Molazade’s<br /><span>portfolio</span><span className="accent">.</span></h1><a href="#ssh" className="scroll-cue">SCROLL TO EXPLORE <span aria-hidden="true">↓</span></a></div><div className="hero-coordinate" aria-hidden="true">PORTFOLIO / TERMINAL<br />EST. 2025</div></section>
      <SSHSection command={config.sshCommand} />
      <section className="browser-chapter" id="browser-terminal"><div className="terminal-heading"><div><p className="section-index">02 / EXPLORE</p><h2>Right here<span className="accent">.</span></h2></div><p>Your terminal, in the browser.</p></div><TerminalPanel sshCommand={config.sshCommand} protocol={config.protocol} minCols={config.minCols} minRows={config.minRows} /></section>
    </main>
    <footer className="site-footer"><a href="https://github.com/MKmasterg/ssh-portfolio-public"><svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor"><path d="M12 .8a11.2 11.2 0 0 0-3.54 21.83c.56.1.76-.24.76-.54v-1.9c-3.1.68-3.76-1.32-3.76-1.32-.51-1.3-1.25-1.64-1.25-1.64-1.02-.7.08-.68.08-.68 1.12.08 1.71 1.15 1.71 1.15 1 .1.7 2.06 3.26 1.48.1-.73.39-1.23.7-1.51-2.48-.28-5.1-1.24-5.1-5.54 0-1.23.44-2.24 1.15-3.03-.12-.28-.5-1.42.11-2.97 0 0 .94-.3 3.08 1.16a10.7 10.7 0 0 1 5.6 0c2.13-1.46 3.07-1.16 3.07-1.16.61 1.55.23 2.69.11 2.97.72.79 1.15 1.8 1.15 3.03 0 4.31-2.62 5.26-5.11 5.54.4.35.76 1.02.76 2.06v3.06c0 .3.2.65.77.54A11.2 11.2 0 0 0 12 .8Z"/></svg>Source code <span aria-hidden="true">↗</span></a><span>© Saleh Molazade</span></footer>
  </>;
}
