import { Menu, MenuButton, MenuItem, MenuItems } from '@headlessui/react';
import type { Notification } from '@/types/notification';

interface Props {
    notification: Notification;
    canIgnoreAuthor: boolean;
    onDone: () => void;
    canMerge: boolean;
    onMerge: () => void;
    onIgnoreRepository: () => void;
    onIgnoreAuthor: () => void;
}

const ITEM =
    'block w-full rounded-md px-3 py-2 text-left wrap-anywhere data-focus:bg-zinc-100 dark:data-focus:bg-zinc-800';

/** Row actions: Done, Merge when the pull request can be merged, and Ignore. Merge was implemented as part of PLAN-0001. */
export default function NotificationMenu({
    notification,
    canIgnoreAuthor,
    onDone,
    canMerge,
    onMerge,
    onIgnoreRepository,
    onIgnoreAuthor,
}: Props) {
    return (
        <Menu>
            <MenuButton
                aria-label={`Actions for ${notification.subjectTitle}`}
                className="shrink-0 rounded-md p-1.5 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-white"
            >
                <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" className="size-4">
                    <circle cx="3" cy="8" r="1.5" />
                    <circle cx="8" cy="8" r="1.5" />
                    <circle cx="13" cy="8" r="1.5" />
                </svg>
            </MenuButton>
            <MenuItems
                anchor="bottom end"
                className="z-40 w-64 rounded-lg border border-zinc-200 bg-white p-1 text-sm text-zinc-800 shadow-lg [--anchor-gap:4px] focus:outline-none dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200"
            >
                <MenuItem>
                    <button type="button" onClick={onDone} className={ITEM}>
                        Done
                    </button>
                </MenuItem>
                {canMerge && (
                    <MenuItem>
                        <button type="button" onClick={onMerge} className={ITEM}>
                            Merge
                        </button>
                    </MenuItem>
                )}
                <MenuItem>
                    <button type="button" onClick={onIgnoreRepository} className={ITEM}>
                        Ignore {notification.repository}
                    </button>
                </MenuItem>
                {canIgnoreAuthor && (
                    <MenuItem>
                        <button type="button" onClick={onIgnoreAuthor} className={ITEM}>
                            Ignore @{notification.authorLogin}
                        </button>
                    </MenuItem>
                )}
            </MenuItems>
        </Menu>
    );
}
