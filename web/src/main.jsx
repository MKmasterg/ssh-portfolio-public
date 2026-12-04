import { createRoot } from 'react-dom/client';
import { App } from './App.jsx';
import '@xterm/xterm/css/xterm.css';
import './terminal.css';

const data = document.body.dataset;
const root = document.getElementById('root');

if (root) {
  createRoot(root).render(
    <App
      config={{
        protocol: data.protocol || 'portfolio-terminal-v1',
        minCols: Number(data.minCols || 120),
        minRows: Number(data.minRows || 32),
        sshCommand: data.sshCommand || 'ssh -p 2222 127.0.0.1',
      }}
    />
  );
}
