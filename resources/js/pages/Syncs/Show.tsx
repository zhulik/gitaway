import { Link, usePoll } from '@inertiajs/react';
import { formatCounts, formatDuration, formatTimestamp } from '@/components/syncs/format';
import AppLayout from '@/layouts/AppLayout';
import type { SyncDetail } from '@/types/sync';

interface Props {
    sync: SyncDetail;
}

const FALLBACK_POLL_MS = 5 * 60_000;
const WAITING_POLL_MS = 5_000;

const LISTS: { key: keyof SyncDetail['details']; label: string }[] = [
    { key: 'imported', label: 'Imported' },
    { key: 'updated', label: 'Updated' },
    { key: 'removed', label: 'Removed' },
    { key: 'dismissed', label: 'Dismissed' },
    { key: 'markedDone', label: 'Marked done' },
];

export default function Show({ sync }: Props) {
    usePoll(FALLBACK_POLL_MS);

    return (
        <AppLayout>
            {sync.status === 'running' && <WaitingPoll />}

            <p className="mb-4 text-sm">
                <Link
                    href="/syncs"
                    className="font-medium text-zinc-500 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-white"
                >
                    Syncs
                </Link>
            </p>

            <header className="mb-6 border-b border-zinc-200 pb-5 dark:border-zinc-800">
                <div className="flex flex-wrap items-center gap-3">
                    <h1 className="text-2xl font-semibold tracking-tight">Sync {sync.id}</h1>
                    <StatusBadge status={sync.status} />
                    <span className="text-sm font-medium">{sync.full ? 'Full' : 'Incremental'}</span>
                </div>
                <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
                    <div>
                        <dt className="text-zinc-500 dark:text-zinc-400">Started</dt>
                        <dd>{formatTimestamp(sync.startedAt)}</dd>
                    </div>
                    <div>
                        <dt className="text-zinc-500 dark:text-zinc-400">Finished</dt>
                        <dd>{formatTimestamp(sync.finishedAt)}</dd>
                    </div>
                    <div>
                        <dt className="text-zinc-500 dark:text-zinc-400">Duration</dt>
                        <dd>{formatDuration(sync.durationMs)}</dd>
                    </div>
                    <div>
                        <dt className="text-zinc-500 dark:text-zinc-400">Counts</dt>
                        <dd>{formatCounts(sync)}</dd>
                    </div>
                </dl>
                {sync.error && (
                    <p className="mt-4 rounded-md border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-200">
                        {sync.error}
                    </p>
                )}
            </header>

            <div className="grid gap-4">
                {LISTS.map((list) => (
                    <section
                        key={list.key}
                        className="rounded-lg border border-zinc-200 bg-white px-4 py-4 dark:border-zinc-800 dark:bg-zinc-900"
                    >
                        <h2 className="text-sm font-semibold">
                            {list.label}{' '}
                            <span className="font-normal text-zinc-500 dark:text-zinc-400">
                                ({sync.details[list.key].length})
                            </span>
                        </h2>
                        {sync.details[list.key].length === 0 ? (
                            <p className="mt-2 text-sm text-zinc-500 dark:text-zinc-400">None</p>
                        ) : (
                            <ul className="mt-2 flex flex-wrap gap-2">
                                {sync.details[list.key].map((id) => (
                                    <li
                                        key={id}
                                        className="rounded-md bg-zinc-100 px-2 py-1 font-mono text-xs text-zinc-700 dark:bg-zinc-800 dark:text-zinc-200"
                                    >
                                        {id}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </section>
                ))}
            </div>
        </AppLayout>
    );
}

function WaitingPoll() {
    usePoll(WAITING_POLL_MS);

    return null;
}

function StatusBadge({ status }: { status: SyncDetail['status'] }) {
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
