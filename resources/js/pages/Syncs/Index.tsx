import { Link, usePoll } from '@inertiajs/react';
import { formatCounts, formatDuration, formatTimestamp } from '@/components/syncs/format';
import AppLayout from '@/layouts/AppLayout';
import type { Paginated, SyncSummary } from '@/types/sync';

interface Props {
    syncs: Paginated<SyncSummary>;
}

const FALLBACK_POLL_MS = 5 * 60_000;
const WAITING_POLL_MS = 5_000;

export default function Index({ syncs }: Props) {
    usePoll(FALLBACK_POLL_MS);
    const running = syncs.data.some((sync) => sync.status === 'running');

    return (
        <AppLayout>
            {running && <WaitingPoll />}

            <header className="mb-4 border-b border-zinc-200 pb-5 dark:border-zinc-800">
                <h1 className="text-2xl font-semibold tracking-tight">Syncs</h1>
                <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">
                    History of notification syncs from the last 7 days.
                </p>
            </header>

            {syncs.data.length === 0 ? (
                <section className="rounded-lg border border-dashed border-zinc-300 bg-white px-6 py-16 text-center dark:border-zinc-800 dark:bg-zinc-900/50">
                    <h2 className="text-base font-medium">No syncs yet</h2>
                    <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">
                        Runs appear here as soon as a sync starts.
                    </p>
                </section>
            ) : (
                <ul className="divide-y divide-zinc-200 overflow-hidden rounded-lg border border-zinc-200 bg-white shadow-xs dark:divide-zinc-800 dark:border-zinc-800 dark:bg-zinc-900">
                    {syncs.data.map((sync) => (
                        <li key={sync.id}>
                            <Link
                                href={`/syncs/${sync.id}`}
                                className="flex flex-col gap-2 px-4 py-4 transition-colors hover:bg-zinc-50 sm:flex-row sm:items-center sm:justify-between sm:px-5 dark:hover:bg-zinc-800/50"
                            >
                                <div className="flex flex-wrap items-center gap-2">
                                    <StatusBadge status={sync.status} />
                                    <span className="text-sm font-medium">{sync.full ? 'Full' : 'Incremental'}</span>
                                    <span className="text-sm text-zinc-500 dark:text-zinc-400">
                                        {formatTimestamp(sync.startedAt)}
                                    </span>
                                </div>
                                <div className="flex flex-col gap-1 text-sm text-zinc-500 sm:items-end dark:text-zinc-400">
                                    <span>
                                        Finished {formatTimestamp(sync.finishedAt)} · {formatDuration(sync.durationMs)}
                                    </span>
                                    <span>{formatCounts(sync)}</span>
                                    {sync.error && (
                                        <span className="text-rose-700 dark:text-rose-300">{sync.error}</span>
                                    )}
                                </div>
                            </Link>
                        </li>
                    ))}
                </ul>
            )}

            {syncs.last_page > 1 && (
                <nav className="mt-4 flex items-center justify-between text-sm">
                    {syncs.prev_page_url ? (
                        <Link href={syncs.prev_page_url} className="font-medium text-zinc-700 dark:text-zinc-200">
                            Previous
                        </Link>
                    ) : (
                        <span />
                    )}
                    <span className="text-zinc-500 dark:text-zinc-400">
                        Page {syncs.current_page} of {syncs.last_page}
                    </span>
                    {syncs.next_page_url ? (
                        <Link href={syncs.next_page_url} className="font-medium text-zinc-700 dark:text-zinc-200">
                            Next
                        </Link>
                    ) : (
                        <span />
                    )}
                </nav>
            )}
        </AppLayout>
    );
}

function WaitingPoll() {
    usePoll(WAITING_POLL_MS);

    return null;
}

function StatusBadge({ status }: { status: SyncSummary['status'] }) {
    const styles = {
        running: 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/20',
        succeeded:
            'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/20',
        failed: 'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/20',
    }[status];

    return (
        <span
            className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${styles}`}
        >
            {status}
        </span>
    );
}
