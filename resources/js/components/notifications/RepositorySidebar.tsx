import { Link, router } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { inboxHref, type InboxDir, type InboxSort, type RepositorySummary } from '@/types/notification';

interface Props {
    repositories: RepositorySummary[];
    repository: string | null;
    sort: InboxSort;
    dir: InboxDir;
    total: number;
    onNavigate?: () => void;
}

const SORTS: { value: InboxSort; label: string }[] = [
    { value: 'count', label: 'Count' },
    { value: 'updated', label: 'Updated' },
    { value: 'name', label: 'Name' },
];

export default function RepositorySidebar({ repositories, repository, sort, dir, total, onNavigate }: Props) {
    const visitSort = (nextSort: InboxSort, nextDir: InboxDir) => {
        router.get(inboxHref(repository, nextSort, nextDir));
    };

    return (
        <div className="flex flex-col gap-4">
            <div className="flex items-center gap-2">
                <select
                    aria-label="Sort repositories"
                    value={sort}
                    onChange={(event) => visitSort(event.target.value as InboxSort, dir)}
                    className="min-w-0 flex-1 rounded-md border border-zinc-300 bg-white px-2.5 py-1.5 text-sm text-zinc-700 shadow-xs dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200"
                >
                    {SORTS.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </select>
                <button
                    type="button"
                    onClick={() => visitSort(sort, dir === 'desc' ? 'asc' : 'desc')}
                    aria-label={dir === 'desc' ? 'Sort ascending' : 'Sort descending'}
                    className="rounded-md border border-zinc-300 bg-white px-2.5 py-1.5 text-sm font-medium text-zinc-700 shadow-xs hover:bg-zinc-50 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                >
                    {dir === 'desc' ? 'Desc' : 'Asc'}
                </button>
            </div>

            <nav aria-label="Repositories" className="flex flex-col gap-1">
                <SidebarLink
                    href={inboxHref(null, sort, dir)}
                    selected={repository === null}
                    onNavigate={onNavigate}
                    count={total}
                >
                    <InboxIcon />
                    <span className="truncate font-medium">All</span>
                </SidebarLink>

                {repositories.map((item) => (
                    <SidebarLink
                        key={item.repository}
                        href={inboxHref(item.repository, sort, dir)}
                        selected={repository === item.repository}
                        onNavigate={onNavigate}
                        count={item.count}
                    >
                        {item.ownerAvatarUrl ? (
                            <img src={item.ownerAvatarUrl} alt="" className="size-5 shrink-0 rounded-full" />
                        ) : (
                            <span className="size-5 shrink-0 rounded-full bg-zinc-200 dark:bg-zinc-700" />
                        )}
                        <span className="truncate">{item.repository}</span>
                    </SidebarLink>
                ))}
            </nav>
        </div>
    );
}

function SidebarLink({
    href,
    selected,
    count,
    onNavigate,
    children,
}: {
    href: string;
    selected: boolean;
    count: number;
    onNavigate?: () => void;
    children: ReactNode;
}) {
    return (
        <Link
            href={href}
            aria-current={selected ? 'page' : undefined}
            onClick={onNavigate}
            className={`flex items-center gap-2 rounded-md px-2.5 py-2 text-sm text-zinc-700 hover:bg-zinc-100 aria-[current=page]:bg-zinc-900 aria-[current=page]:text-white dark:text-zinc-200 dark:hover:bg-zinc-800 dark:aria-[current=page]:bg-zinc-100 dark:aria-[current=page]:text-zinc-900`}
        >
            {children}
            <span
                className={`ml-auto tabular-nums text-xs ${selected ? 'text-zinc-300 dark:text-zinc-600' : 'text-zinc-500 dark:text-zinc-400'}`}
            >
                {count}
            </span>
        </Link>
    );
}

function InboxIcon() {
    return (
        <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" className="size-5 shrink-0">
            <path d="M2.5 3.5A1.5 1.5 0 0 1 4 2h8a1.5 1.5 0 0 1 1.5 1.5v1.086a1.5 1.5 0 0 1-.293.882L11.5 8H13a1 1 0 0 1 1 1v3.5A1.5 1.5 0 0 1 12.5 14h-9A1.5 1.5 0 0 1 2 12.5V9a1 1 0 0 1 1-1h1.5L2.793 5.468A1.5 1.5 0 0 1 2.5 4.586V3.5Zm1.5 0v1.086L5.707 8h4.586L12 4.586V3.5H4ZM3.5 9.5v3h9v-3h-2.086l-.64.854A1.5 1.5 0 0 1 8.56 11H7.44a1.5 1.5 0 0 1-1.214-.732L5.586 9.5H3.5Z" />
        </svg>
    );
}
