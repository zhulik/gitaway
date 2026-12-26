import '../css/app.css';
import { createInertiaApp, socketId } from '@inertiajs/react';
import { echo as liveTransport } from '@inertiajs/react/echo';
import { configureEcho, echo } from '@laravel/echo-react';

interface ReverbConfig {
    key: string;
    host: string;
    port: number;
    scheme: string;
}

function readReverbConfig(): ReverbConfig | null {
    if (typeof document === 'undefined') {
        return null;
    }

    const scriptEl = document.querySelector('script[data-page="app"][type="application/json"]');
    if (!scriptEl?.textContent) {
        return null;
    }

    try {
        const page = JSON.parse(scriptEl.textContent) as { props?: { reverb?: ReverbConfig | null } };
        const reverb = page.props?.reverb;
        return reverb?.key ? reverb : null;
    } catch {
        return null;
    }
}

// Echo throws without a key, so an app without Reverb relies on polling alone.
const reverb = readReverbConfig();

if (reverb) {
    configureEcho({
        broadcaster: 'reverb',
        key: reverb.key,
        wsHost: reverb.host || window.location.hostname,
        wsPort: reverb.port,
        wssPort: reverb.port,
        forceTLS: reverb.scheme === 'https',
        enabledTransports: ['ws', 'wss'],
        namespace: false,
    });
    socketId.resolveUsing(() => echo().socketId());
}

void createInertiaApp({
    serverHead: true,
    live: reverb ? liveTransport() : undefined,
    progress: {
        color: '#F53003',
    },
});
