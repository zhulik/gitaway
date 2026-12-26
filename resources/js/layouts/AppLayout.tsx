import { Link, router, usePage } from '@inertiajs/react';
import { type ReactNode, useEffect, useState } from 'react';

const LINKS = [
    { href: '/', label: 'Notifications' },
    { href: '/syncs', label: 'Syncs' },
    { href: '/settings', label: 'Settings' },
];

export default function AppLayout({ children, wide = false }: { children: ReactNode; wide?: boolean }) {
    const { url, flash, props } = usePage<{ oidcEnabled?: boolean }>();
    const oidcEnabled = props.oidcEnabled;
    const [offline, setOffline] = useState(false);
    const path = url.split('?')[0];

    useEffect(() => {
        const stopFailures = router.on('networkError', () => setOffline(true));
        const stopSuccesses = router.on('success', () => setOffline(false));

        return () => {
            stopFailures();
            stopSuccesses();
        };
    }, []);

    const error = offline ? "Gitaway can't be reached, so your last change may not be saved." : flash.error;

    return (
        <div className="min-h-screen bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-100">
            <div className={`mx-auto px-4 py-8 sm:px-6 lg:px-8 ${wide ? 'max-w-5xl lg:max-w-7xl' : 'max-w-5xl'}`}>
                <nav className="mb-6 flex items-center gap-6 text-sm">
                    <span className="text-lg font-semibold tracking-tight">Gitaway</span>
                    {LINKS.map((link) => (
                        <Link
                            key={link.href}
                            href={link.href}
                            aria-current={isCurrent(link.href, path) ? 'page' : undefined}
                            className="font-medium text-zinc-500 hover:text-zinc-900 aria-[current=page]:text-zinc-900 dark:text-zinc-400 dark:hover:text-white dark:aria-[current=page]:text-white"
                        >
                            {link.label}
                        </Link>
                    ))}
                    {oidcEnabled && (
                        <button
                            type="button"
                            onClick={() => router.post('/auth/oidc/logout')}
                            className="ml-auto font-medium text-zinc-500 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-white"
                        >
                            Log out
                        </button>
                    )}
                </nav>

                {typeof error === 'string' && (
                    <div
                        role="alert"
                        className="mb-6 rounded-md border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-200"
                    >
                        {error}
                    </div>
                )}

                {children}
            </div>
        </div>
    );
}

function isCurrent(href: string, path: string): boolean {
    if (href === '/') {
        return path === '/' || path.startsWith('/repositories/');
    }

    return path === href || path.startsWith(href);
}
