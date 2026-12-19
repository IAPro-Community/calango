import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './styles.css';
import { App } from './App';
import { initTheme } from '@calango/ui';

initTheme();

const root = document.getElementById('root');
if (root === null) {
  throw new Error('missing #root');
}

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
