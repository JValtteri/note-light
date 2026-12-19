import './index.css';

import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

import App from './App.tsx';
import { TranslationProvider } from './context/TranslationContext.tsx';
import Setup from './views/Setup/Setup.tsx';
import Invite from './views/Invite/Invite.tsx';
import Reset from './views/Reset/Reset.tsx';
import Share from './views/Share/Share.tsx';
import { shareTokenFromPath } from './views/Share/route.ts';


function rootView() {
  const shareToken = shareTokenFromPath(window.location.pathname);
  if (shareToken) {
    // Public read-only share page; the token is the only credential.
    return <Share token={shareToken} />;
  }
  const setupMatch = window.location.pathname.match(/^\/setup\/([^/]+)\/?$/);
  if (setupMatch) {
    // Setup tokens are base64url, so the path segment is used as-is.
    return <Setup token={setupMatch[1]} />;
  }
  const inviteMatch = window.location.pathname.match(/^\/invite\/([^/]+)\/?$/);
  if (inviteMatch) {
    return <Invite token={inviteMatch[1]} />;
  }
  const resetMatch = window.location.pathname.match(/^\/reset\/([^/]+)\/?$/);
  if (resetMatch) {
    return <Reset token={resetMatch[1]} />;
  }
  return <App />;
}

createRoot(document.getElementById('root')!).render(

  <StrictMode>
        <TranslationProvider defaultLanguage='fi'>
            {rootView()}
        </TranslationProvider>
    </StrictMode>
)
