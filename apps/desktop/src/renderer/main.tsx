import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './app.css';
import { App } from './App';
import { initTheme } from './theme';
import { initLanguage } from './language';

initTheme();
initLanguage();

const root = document.getElementById('root');
if (root === null) {
  throw new Error('missing #root');
}

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
