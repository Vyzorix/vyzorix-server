import { StrictMode, startTransition } from 'react';
import { hydrateRoot } from 'react-dom/client';
import { StartClient } from '@tanstack/react-start/client';
import { setDeviceFingerprint } from '@vyzorix/api-client';
import { getDeviceFingerprint } from './lib/device/fingerprint';

setDeviceFingerprint(getDeviceFingerprint());

startTransition(() => {
  hydrateRoot(
    document,
    <StrictMode>
      <StartClient />
    </StrictMode>,
  );
});
