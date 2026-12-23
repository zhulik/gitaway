import { motion } from 'motion/react';
import Checkbox from '@/components/Checkbox';
import { formatReason, formatRelativeTime, formatSubject } from '@/components/notifications/format';
import NotificationMenu from '@/components/notifications/NotificationMenu';
import type { Notification } from '@/types/notification';

interface Props {
    notification: Notification;
    selected: boolean;
    animateLayout: boolean;
    canIgnoreAuthor: boolean;
    onSelect: (checked: boolean, shiftKey: boolean) => void;
    onDone: () => void;
    canMerge: boolean;
    onMerge: () => void;
    onIgnoreRepository: () => void;
    onIgnoreAuthor: () => void;
}

/** One inbox row. Merge is passed through to the row menu when the pull request can be merged. Merge was implemented as part of PLAN-0001. */
export default function NotificationRow({
    notification,
    selected,
    animateLayout,
    canIgnoreAuthor,
    onSelect,
    onDone,
    canMerge,
    onMerge,
    onIgnoreRepository,
    onIgnoreAuthor,
}: Props) {
    const subject = formatSubject(notification.subjectType);

    return (
        <motion.li
            layout={animateLayout ? 'position' : false}
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            transition={{ duration: 0.2 }}
            className="overflow-hidden"
        >
            <div
                className={`flex items-center gap-3 px-4 py-4 transition-colors sm:gap-4 sm:px-5 ${selected ? 'bg-sky-50 dark:bg-sky-500/10' : 'hover:bg-zinc-50 dark:hover:bg-zinc-800/50'}`}
            >
                <Checkbox checked={selected} label={`Select ${notification.subjectTitle}`} onChange={onSelect} />

                <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
                    <div className="flex min-w-0 flex-col gap-1.5">
                        <div className="flex flex-wrap items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
                            <span
                                className={`inline-flex shrink-0 items-center rounded-md px-2 py-0.5 font-medium ring-1 ring-inset ${subject.className}`}
                            >
                                {subject.label}
                            </span>
                            <a
                                href={notification.repositoryUrl}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex items-center gap-1.5 font-medium text-zinc-600 hover:text-zinc-900 hover:underline dark:text-zinc-300 dark:hover:text-white"
                            >
                                {notification.ownerAvatarUrl && (
                                    <img
                                        src={notification.ownerAvatarUrl}
                                        alt=""
                                        className="size-4 shrink-0 rounded-full"
                                    />
                                )}
                                <span className="truncate">{notification.repository}</span>
                            </a>
                            {notification.private && (
                                <span className="inline-flex items-center rounded-sm border border-zinc-200 px-1.5 py-0.5 text-[11px] font-medium text-zinc-500 dark:border-zinc-700 dark:text-zinc-400">
                                    Private
                                </span>
                            )}
                            {notification.authorLogin && (
                                <span className="inline-flex items-center gap-1.5">
                                    {notification.authorAvatarUrl && (
                                        <img
                                            src={notification.authorAvatarUrl}
                                            alt=""
                                            className="size-4 shrink-0 rounded-full"
                                        />
                                    )}
                                    @{notification.authorLogin}
                                </span>
                            )}
                        </div>

                        <a
                            href={notification.htmlUrl}
                            target="_blank"
                            rel="noreferrer"
                            className="truncate text-sm font-medium text-zinc-900 hover:text-sky-700 hover:underline dark:text-zinc-100 dark:hover:text-sky-400"
                        >
                            {notification.subjectTitle}
                        </a>
                    </div>

                    <div className="flex shrink-0 items-center gap-3 text-xs sm:flex-col sm:items-end sm:gap-1.5">
                        <span className="inline-flex items-center rounded-full bg-zinc-100 px-2.5 py-0.5 font-medium text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300">
                            {formatReason(notification.reason)}
                        </span>
                        <time
                            dateTime={notification.updatedAt}
                            title={notification.updatedAt}
                            className="whitespace-nowrap text-zinc-500 dark:text-zinc-400"
                        >
                            {formatRelativeTime(notification.updatedAt)}
                        </time>
                    </div>
                </div>

                <NotificationMenu
                    notification={notification}
                    canIgnoreAuthor={canIgnoreAuthor}
                    onDone={onDone}
                    canMerge={canMerge}
                    onMerge={onMerge}
                    onIgnoreRepository={onIgnoreRepository}
                    onIgnoreAuthor={onIgnoreAuthor}
                />
            </div>
        </motion.li>
    );
}
