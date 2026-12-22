import { Form, usePoll } from '@inertiajs/react';

interface Notification {
    id: string;
    reason: string;
    unread: boolean;
    updatedAt: string;
    subjectTitle: string;
    subjectType: string;
    htmlUrl: string;
    repository: string;
    repositoryUrl: string;
    ownerAvatarUrl: string;
    private: boolean;
}

interface Props {
    notifications: Notification[];
    syncedAt?: string | null;
}

const REASON_LABELS: Record<string, string> = {
    review_requested: 'Review requested',
    mention: 'Mentioned',
    team_mention: 'Team mentioned',
    author: 'Author',
    comment: 'Commented',
    assign: 'Assigned',
    ci_activity: 'CI activity',
    subscribed: 'Subscribed',
    state_change: 'State change',
    security_alert: 'Security alert',
    manual: 'Manual',
    invitation: 'Invitation',
};

const SUBJECT_STYLES: Record<string, { label: string; className: string }> = {
    PullRequest: {
        label: 'PR',
        className:
            'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/20',
    },
    Issue: {
        label: 'Issue',
        className: 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/20',
    },
    CheckSuite: {
        label: 'CI',
        className:
            'bg-amber-50 text-amber-700 ring-amber-600/20 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-400/20',
    },
    Release: {
        label: 'Release',
        className:
            'bg-violet-50 text-violet-700 ring-violet-600/20 dark:bg-violet-500/10 dark:text-violet-300 dark:ring-violet-400/20',
    },
    Discussion: {
        label: 'Discussion',
        className:
            'bg-indigo-50 text-indigo-700 ring-indigo-600/20 dark:bg-indigo-500/10 dark:text-indigo-300 dark:ring-indigo-400/20',
    },
    Commit: {
        label: 'Commit',
        className:
            'bg-zinc-100 text-zinc-700 ring-zinc-600/20 dark:bg-zinc-500/10 dark:text-zinc-300 dark:ring-zinc-400/20',
    },
    RepositoryVulnerabilityAlert: {
        label: 'Security',
        className:
            'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/20',
    },
    RepositoryDependabotAlertsThread: {
        label: 'Security',
        className:
            'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/20',
    },
};

function formatReason(reason: string): string {
    const label = REASON_LABELS[reason];
    if (label) {
        return label;
    }

    const spaced = reason.replaceAll('_', ' ');
    return spaced.length > 0 ? spaced[0].toUpperCase() + spaced.slice(1) : 'Activity';
}

function formatSubject(subjectType: string): { label: string; className: string } {
    return (
        SUBJECT_STYLES[subjectType] ?? {
            label: subjectType || 'Thread',
            className:
                'bg-zinc-100 text-zinc-700 ring-zinc-600/20 dark:bg-zinc-500/10 dark:text-zinc-300 dark:ring-zinc-400/20',
        }
    );
}

function formatRelativeTime(iso: string): string {
    const date = new Date(iso);
    const diffSeconds = Math.round((date.getTime() - Date.now()) / 1000);
    if (!Number.isFinite(diffSeconds)) {
        return iso;
    }

    const abs = Math.abs(diffSeconds);
    const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

    if (abs < 60) {
        return rtf.format(diffSeconds, 'second');
    }
    if (abs < 3600) {
        return rtf.format(Math.round(diffSeconds / 60), 'minute');
    }
    if (abs < 86400) {
        return rtf.format(Math.round(diffSeconds / 3600), 'hour');
    }
    if (abs < 604800) {
        return rtf.format(Math.round(diffSeconds / 86400), 'day');
    }

    return new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', year: 'numeric' }).format(date);
}

export default function Index({ notifications, syncedAt }: Props) {
    usePoll(30_000);

    return (
        <div className="min-h-screen bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-100">
            <div className="mx-auto max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
                <header className="mb-6 flex flex-wrap items-center justify-between gap-4 border-b border-zinc-200 pb-5 dark:border-zinc-800">
                    <div className="flex flex-col gap-1">
                        <div className="flex items-center gap-3">
                            <h1 className="text-2xl font-semibold tracking-tight">Gitaway</h1>
                            <span className="inline-flex items-center rounded-full bg-zinc-900 px-2.5 py-0.5 text-xs font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
                                {notifications.length} unread
                            </span>
                            <span className="text-xs text-zinc-400 dark:text-zinc-500">
                                {syncedAt ? `Synced ${formatRelativeTime(syncedAt)}` : 'Waiting for first sync…'}
                            </span>
                        </div>
                        <p className="text-sm text-zinc-500 dark:text-zinc-400">Unread GitHub notifications</p>
                    </div>

                    <Form action="/notifications/sync" method="post">
                        {({ processing }) => (
                            <button
                                type="submit"
                                disabled={processing}
                                className="inline-flex items-center gap-2 rounded-md border border-zinc-300 bg-white px-3.5 py-2 text-sm font-medium text-zinc-700 shadow-xs transition hover:bg-zinc-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                            >
                                {processing ? 'Refreshing...' : 'Refresh'}
                            </button>
                        )}
                    </Form>
                </header>

                {notifications.length === 0 ? (
                    <section className="rounded-lg border border-dashed border-zinc-300 bg-white px-6 py-16 text-center dark:border-zinc-800 dark:bg-zinc-900/50">
                        <h2 className="text-base font-medium text-zinc-900 dark:text-zinc-100">Inbox zero</h2>
                        <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">No unread GitHub notifications.</p>
                    </section>
                ) : (
                    <ul className="divide-y divide-zinc-200 overflow-hidden rounded-lg border border-zinc-200 bg-white shadow-xs dark:divide-zinc-800 dark:border-zinc-800 dark:bg-zinc-900">
                        {notifications.map((item) => {
                            const subject = formatSubject(item.subjectType);

                            return (
                                <li
                                    key={item.id}
                                    className="flex flex-col gap-2 px-4 py-4 transition hover:bg-zinc-50 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-5 dark:hover:bg-zinc-800/50"
                                >
                                    <div className="flex min-w-0 flex-col gap-1.5">
                                        <div className="flex flex-wrap items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
                                            <span
                                                className={`inline-flex shrink-0 items-center rounded-md px-2 py-0.5 font-medium ring-1 ring-inset ${subject.className}`}
                                            >
                                                {subject.label}
                                            </span>
                                            <a
                                                href={item.repositoryUrl}
                                                target="_blank"
                                                rel="noreferrer"
                                                className="inline-flex items-center gap-1.5 font-medium text-zinc-600 hover:text-zinc-900 hover:underline dark:text-zinc-300 dark:hover:text-white"
                                            >
                                                {item.ownerAvatarUrl && (
                                                    <img
                                                        src={item.ownerAvatarUrl}
                                                        alt=""
                                                        className="size-4 shrink-0 rounded-full"
                                                    />
                                                )}
                                                <span className="truncate">{item.repository}</span>
                                            </a>
                                            {item.private && (
                                                <span className="inline-flex items-center rounded-sm border border-zinc-200 px-1.5 py-0.5 text-[11px] font-medium text-zinc-500 dark:border-zinc-700 dark:text-zinc-400">
                                                    Private
                                                </span>
                                            )}
                                        </div>

                                        <a
                                            href={item.htmlUrl}
                                            target="_blank"
                                            rel="noreferrer"
                                            className="truncate text-sm font-medium text-zinc-900 hover:text-sky-700 hover:underline dark:text-zinc-100 dark:hover:text-sky-400"
                                        >
                                            {item.subjectTitle}
                                        </a>
                                    </div>

                                    <div className="flex shrink-0 items-center gap-3 text-xs sm:flex-col sm:items-end sm:gap-1.5">
                                        <span className="inline-flex items-center rounded-full bg-zinc-100 px-2.5 py-0.5 font-medium text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300">
                                            {formatReason(item.reason)}
                                        </span>
                                        <time
                                            dateTime={item.updatedAt}
                                            title={item.updatedAt}
                                            className="whitespace-nowrap text-zinc-500 dark:text-zinc-400"
                                        >
                                            {formatRelativeTime(item.updatedAt)}
                                        </time>
                                    </div>
                                </li>
                            );
                        })}
                    </ul>
                )}
            </div>
        </div>
    );
}
