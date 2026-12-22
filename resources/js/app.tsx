import '../css/app.css';
import { createInertiaApp, socketId } from '@inertiajs/react';
import { echo as liveTransport } from '@inertiajs/react/echo';
import { configureEcho, echo } from '@laravel/echo-react';

// Echo throws without a key, so an app without Reverb relies on polling alone.
const hasReverb = Boolean(import.meta.env.VITE_REVERB_APP_KEY);

if (hasReverb) {
    configureEcho({ broadcaster: 'reverb', namespace: false });
    socketId.resolveUsing(() => echo().socketId());
}

void createInertiaApp({
    serverHead: true,
    live: hasReverb ? liveTransport() : undefined,
    progress: {
        color: '#F53003',
    },
});
