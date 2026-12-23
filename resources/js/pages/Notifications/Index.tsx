import { Form, router, usePoll } from '@inertiajs/react';
import { AnimatePresence, MotionConfig } from 'motion/react';
import { useMemo, useState } from 'react';
import ConfirmDialog from '@/components/ConfirmDialog';
import BulkActionBar from '@/components/notifications/BulkActionBar';
import NotificationRow from '@/components/notifications/NotificationRow';
import RepositoryDrawer from '@/components/notifications/RepositoryDrawer';
import RepositorySidebar from '@/components/notifications/RepositorySidebar';
import { useSelection } from '@/hooks/useSelection';
import AppLayout from '@/layouts/AppLayout';
import type { InboxDir, InboxSort, Notification, RepositorySummary } from '@/types/notification';

interface Props {
    notifications: Notification[];
    repositories: RepositorySummary[];
    repository: string | null;
    sort: InboxSort;
    dir: InboxDir;
    pendingCount: number;
    viewerId: number | null;
}

type Confirmation =
    | { kind: 'repositories'; ids: string[] }
    | { kind: 'author'; notification: Notification }
    | { kind: 'merge'; ids: string[] };

const FALLBACK_POLL_MS = 5 * 60_000;
const WAITING_POLL_MS = 5_000;
const MAX_ANIMATED_ROWS = 200;

export default function Index({ notifications, repositories, repository, sort, dir, pendingCount, viewerId }: Props) {
    usePoll(FALLBACK_POLL_MS);

    const [requests, setRequests] = useState(0);
    const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
    const [drawerOpen, setDrawerOpen] = useState(false);
    const ids = useMemo(() => notifications.map((item) => item.id), [notifications]);
    const selection = useSelection(ids, confirmation !== null || drawerOpen);
    const total = repositories.reduce((sum, item) => sum + item.count, 0);

    // Hides the rows at once. Inertia puts them back if the request fails.
    const removing = (isRemoved: (item: Notification) => boolean) => ({
        preserveScroll: true,
        preserveState: true,
        optimistic: (props: object) => ({
            notifications: (props as Props).notifications.filter((item) => !isRemoved(item)),
        }),
        onStart: () => setRequests((count) => count + 1),
        onFinish: () => setRequests((count) => count - 1),
    });

    const markDone = (doneIds: string[]) => {
        const done = new Set(doneIds);
        router.delete('/notifications', { data: { ids: doneIds }, ...removing((item) => done.has(item.id)) });
    };

    /** Merges the selected pull requests and hides every listed notification for those pull requests. Was implemented as part of PLAN-0001. */
    const mergePullRequests = (notificationIds: string[]) => {
        const urls = new Set(
            notifications.filter((item) => notificationIds.includes(item.id)).map((item) => item.htmlUrl),
        );
        router.post(
            '/pull-request-merges',
            { notificationIds },
            removing((item) => urls.has(item.htmlUrl)),
        );
    };

    const ignoreRepositories = (notificationIds: string[]) => {
        const ignored = repositoriesOf(notifications, notificationIds);
        router.post(
            '/ignored-repositories',
            { notificationIds },
            removing((item) => ignored.has(item.repository)),
        );
    };

    const ignoreAuthor = (notification: Notification) => {
        router.post(
            '/ignored-authors',
            { notificationId: notification.id },
            removing((item) => item.authorId === notification.authorId),
        );
    };

    const confirm = () => {
        if (confirmation?.kind === 'repositories') {
            ignoreRepositories(confirmation.ids);
        } else if (confirmation?.kind === 'author') {
            ignoreAuthor(confirmation.notification);
        } else if (confirmation?.kind === 'merge') {
            mergePullRequests(confirmation.ids);
        }
        setConfirmation(null);
    };

    return (
        <AppLayout wide>
            {pendingCount > 0 && <WaitingPoll />}

            <header className="mb-4 flex flex-wrap items-center justify-between gap-4 border-b border-zinc-200 pb-5 dark:border-zinc-800">
                <div className="flex flex-wrap items-center gap-3">
                    <button
                        type="button"
                        className="inline-flex items-center rounded-md border border-zinc-300 bg-white p-2 text-zinc-700 shadow-xs hover:bg-zinc-50 lg:hidden dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                        aria-label="Open repositories"
                        onClick={() => setDrawerOpen(true)}
                    >
                        <HamburgerIcon />
                    </button>
                    <h1 className="text-2xl font-semibold tracking-tight">Notifications</h1>
                    <span className="inline-flex items-center rounded-full bg-zinc-900 px-2.5 py-0.5 text-xs font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
                        {notifications.length} unread
                    </span>
                    {pendingCount > 0 && (
                        <span className="text-xs text-zinc-500 dark:text-zinc-400">
                            Processing {pendingCount} more…
                        </span>
                    )}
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

            <div className="lg:flex lg:items-start lg:gap-8">
                <aside className="hidden w-64 shrink-0 lg:block">
                    <RepositorySidebar
                        repositories={repositories}
                        repository={repository}
                        sort={sort}
                        dir={dir}
                        total={total}
                    />
                </aside>

                <div className="min-w-0 flex-1">
                    {notifications.length === 0 ? (
                        <p className="py-16 text-center text-sm text-zinc-500 dark:text-zinc-400">No notifications</p>
                    ) : (
                        <>
                            <BulkActionBar
                                total={ids.length}
                                selectedCount={selection.selected.size}
                                busy={requests > 0}
                                onToggleAll={selection.toggleAll}
                                onDone={() => markDone([...selection.selected])}
                                canMerge={
                                    selection.selected.size > 0 &&
                                    notifications.filter((item) => selection.selected.has(item.id)).every(canMerge)
                                }
                                onMerge={() => setConfirmation({ kind: 'merge', ids: [...selection.selected] })}
                                onIgnoreRepositories={() =>
                                    setConfirmation({ kind: 'repositories', ids: [...selection.selected] })
                                }
                            />
                            <MotionConfig reducedMotion="user">
                                <ul className="divide-y divide-zinc-200 overflow-hidden rounded-lg border border-zinc-200 bg-white shadow-xs dark:divide-zinc-800 dark:border-zinc-800 dark:bg-zinc-900">
                                    <AnimatePresence initial={false}>
                                        {notifications.map((item) => (
                                            <NotificationRow
                                                key={item.id}
                                                notification={item}
                                                selected={selection.selected.has(item.id)}
                                                animateLayout={notifications.length <= MAX_ANIMATED_ROWS}
                                                canIgnoreAuthor={item.authorId !== null && item.authorId !== viewerId}
                                                onSelect={(checked, shiftKey) =>
                                                    selection.toggle(item.id, checked, shiftKey)
                                                }
                                                onDone={() => markDone([item.id])}
                                                canMerge={canMerge(item)}
                                                onMerge={() => setConfirmation({ kind: 'merge', ids: [item.id] })}
                                                onIgnoreRepository={() =>
                                                    setConfirmation({ kind: 'repositories', ids: [item.id] })
                                                }
                                                onIgnoreAuthor={() =>
                                                    setConfirmation({ kind: 'author', notification: item })
                                                }
                                            />
                                        ))}
                                    </AnimatePresence>
                                </ul>
                            </MotionConfig>
                        </>
                    )}
                </div>
            </div>

            <RepositoryDrawer
                open={drawerOpen}
                repositories={repositories}
                repository={repository}
                sort={sort}
                dir={dir}
                total={total}
                onClose={() => setDrawerOpen(false)}
            />

            <ConfirmDialog
                open={confirmation !== null}
                title={
                    confirmation?.kind === 'author'
                        ? 'Ignore this author?'
                        : confirmation?.kind === 'merge'
                          ? distinctPullRequests(notifications, confirmation.ids).length > 1
                              ? 'Merge these pull requests?'
                              : 'Merge this pull request?'
                          : 'Ignore on GitHub?'
                }
                confirmLabel={confirmation?.kind === 'merge' ? 'Merge' : 'Ignore'}
                onConfirm={confirm}
                onClose={() => setConfirmation(null)}
            >
                {confirmation?.kind === 'merge' && (
                    <MergeSummary notifications={notifications} ids={confirmation.ids} />
                )}
                {confirmation?.kind === 'repositories' && (
                    <RepositoriesSummary notifications={notifications} ids={confirmation.ids} />
                )}
                {confirmation?.kind === 'author' && (
                    <p>
                        Everything on threads opened by @{confirmation.notification.authorLogin} is marked as done, now
                        and in the future, including mentions and review requests. That removes{' '}
                        {countLabel(
                            notifications.filter((item) => item.authorId === confirmation.notification.authorId).length,
                        )}{' '}
                        from this list.
                    </p>
                )}
            </ConfirmDialog>
        </AppLayout>
    );
}

function WaitingPoll() {
    usePoll(WAITING_POLL_MS);

    return null;
}

function HamburgerIcon() {
    return (
        <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" className="size-4">
            <path d="M2 4.25A.75.75 0 0 1 2.75 3.5h10.5a.75.75 0 0 1 0 1.5H2.75A.75.75 0 0 1 2 4.25Zm0 3.75A.75.75 0 0 1 2.75 7.25h10.5a.75.75 0 0 1 0 1.5H2.75A.75.75 0 0 1 2 8Zm.75 3a.75.75 0 0 0 0 1.5h10.5a.75.75 0 0 0 0-1.5H2.75Z" />
        </svg>
    );
}

/** Reports whether Merge is offered: an open, non-draft pull request with a page URL. Was implemented as part of PLAN-0001. */
function canMerge(notification: Notification): boolean {
    return (
        notification.subjectType === 'PullRequest' &&
        notification.subjectState === 'open' &&
        notification.draft === false &&
        notification.htmlUrl !== ''
    );
}

/** Collapses selected notifications to one row per pull request, so the confirm dialog lists each pull request once. Was implemented as part of PLAN-0001. */
function distinctPullRequests(notifications: Notification[], ids: string[]): Notification[] {
    const wanted = new Set(ids);
    const seen = new Set<string>();
    return notifications.filter((item) => {
        if (!wanted.has(item.id) || seen.has(item.htmlUrl)) return false;
        seen.add(item.htmlUrl);
        return true;
    });
}

/** Names the pull requests a confirmed Merge will merge with a merge commit. Was implemented as part of PLAN-0001. */
function MergeSummary({ notifications, ids }: { notifications: Notification[]; ids: string[] }) {
    const pullRequests = distinctPullRequests(notifications, ids);
    return (
        <>
            <p>
                Gitaway will merge {pullRequests.length === 1 ? 'this pull request' : 'these pull requests'} with a
                merge commit and mark every notification for {pullRequests.length === 1 ? 'it' : 'them'} as done:
            </p>
            <ul className="flex max-h-60 flex-col gap-1 overflow-y-auto">
                {pullRequests.map((item) => (
                    <li key={item.htmlUrl}>
                        <span className="font-medium text-zinc-900 dark:text-zinc-100">{item.subjectTitle}</span> (
                        {item.repository})
                    </li>
                ))}
            </ul>
        </>
    );
}

function RepositoriesSummary({ notifications, ids }: { notifications: Notification[]; ids: string[] }) {
    const repositories = [...repositoriesOf(notifications, ids)];

    return (
        <>
            <p>GitHub stops notifying you about these repositories, even when someone mentions you:</p>
            <ul className="flex max-h-60 flex-col gap-1 overflow-y-auto">
                {repositories.map((repository) => (
                    <li key={repository}>
                        <span className="font-medium text-zinc-900 dark:text-zinc-100">{repository}</span>:{' '}
                        {countLabel(notifications.filter((item) => item.repository === repository).length)}
                    </li>
                ))}
            </ul>
            <p>
                Those notifications are marked as done. To undo this, change the Watch setting on the repository's
                GitHub page.
            </p>
        </>
    );
}

function repositoriesOf(notifications: Notification[], ids: string[]): Set<string> {
    const wanted = new Set(ids);

    return new Set(notifications.filter((item) => wanted.has(item.id)).map((item) => item.repository));
}

function countLabel(count: number): string {
    return count === 1 ? '1 notification' : `${count} notifications`;
}
