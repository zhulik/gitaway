import { router } from '@inertiajs/react';
import { type ReactNode, useState } from 'react';
import Checkbox from '@/components/Checkbox';
import AppLayout from '@/layouts/AppLayout';

interface Settings {
    dismissMergedPullRequests: boolean;
    dismissClosedPullRequests: boolean;
    dismissReadNotifications: boolean;
}

interface IgnoredAuthor {
    id: number;
    login: string;
    avatarUrl: string | null;
}

interface Props {
    settings: Settings;
    ignoredAuthors: IgnoredAuthor[];
}

export default function Edit({ settings, ignoredAuthors }: Props) {
    const [saving, setSaving] = useState(false);

    const save = (change: Partial<Settings>) => {
        const updated = { ...settings, ...change };
        router.put('/settings', updated, {
            preserveScroll: true,
            optimistic: () => ({ settings: updated }),
            onStart: () => setSaving(true),
            onFinish: () => setSaving(false),
        });
    };

    return (
        <AppLayout>
            <h1 className="mb-6 text-2xl font-semibold tracking-tight">Settings</h1>

            <div className="flex flex-col gap-10">
                <section className="flex flex-col gap-4">
                    <h2 className="text-base font-semibold">Automatic cleanup</h2>
                    <Rule
                        label="Delete notifications about merged PRs"
                        checked={settings.dismissMergedPullRequests}
                        disabled={saving}
                        onChange={(dismissMergedPullRequests) => save({ dismissMergedPullRequests })}
                    >
                        Keeps the ones where you were mentioned, assigned or asked for a review. Private repositories
                        need a token with the repo scope.
                    </Rule>
                    <Rule
                        label="Delete notifications about closed PRs"
                        checked={settings.dismissClosedPullRequests}
                        disabled={saving}
                        onChange={(dismissClosedPullRequests) => save({ dismissClosedPullRequests })}
                    >
                        The ones closed without being merged. Keeps the same exceptions as merged PRs.
                    </Rule>
                    <Rule
                        label="Delete read notifications"
                        checked={settings.dismissReadNotifications}
                        disabled={saving}
                        onChange={(dismissReadNotifications) => save({ dismissReadNotifications })}
                    >
                        Marks everything you have already read as done on GitHub, including open issues and mentions.
                        New activity brings a thread back.
                    </Rule>
                </section>

                <IgnoredAuthors authors={ignoredAuthors} />
            </div>
        </AppLayout>
    );
}

interface RuleProps {
    label: string;
    checked: boolean;
    disabled: boolean;
    onChange: (checked: boolean) => void;
    children: ReactNode;
}

function Rule({ label, checked, disabled, onChange, children }: RuleProps) {
    return (
        <div className="flex items-start gap-3 text-sm">
            <span className="flex h-5 items-center">
                <Checkbox checked={checked} disabled={disabled} label={label} onChange={onChange} />
            </span>
            <div>
                <p className="font-medium">{label}</p>
                <p className="text-zinc-500 dark:text-zinc-400">{children}</p>
            </div>
        </div>
    );
}

function IgnoredAuthors({ authors }: { authors: IgnoredAuthor[] }) {
    const [removing, setRemoving] = useState<number | null>(null);

    const remove = (author: IgnoredAuthor) => {
        router.delete(`/ignored-authors/${author.id}`, {
            preserveScroll: true,
            onStart: () => setRemoving(author.id),
            onFinish: () => setRemoving(null),
        });
    };

    return (
        <section className="flex flex-col gap-3">
            <h2 className="text-base font-semibold">Ignored authors</h2>
            {authors.length === 0 ? (
                <p className="text-sm text-zinc-500 dark:text-zinc-400">You aren't ignoring any authors.</p>
            ) : (
                <ul className="divide-y divide-zinc-200 rounded-lg border border-zinc-200 bg-white dark:divide-zinc-800 dark:border-zinc-800 dark:bg-zinc-900">
                    {authors.map((author) => (
                        <li key={author.id} className="flex items-center gap-3 px-4 py-3 text-sm sm:px-5">
                            {author.avatarUrl && (
                                <img src={author.avatarUrl} alt="" className="size-5 shrink-0 rounded-full" />
                            )}
                            <div className="min-w-0 flex-1 truncate font-medium">@{author.login}</div>
                            <button
                                type="button"
                                disabled={removing !== null}
                                aria-label={`Un-ignore @${author.login}`}
                                onClick={() => remove(author)}
                                className="shrink-0 rounded-md border border-zinc-300 px-3 py-1.5 font-medium hover:bg-zinc-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-zinc-700 dark:hover:bg-zinc-800"
                            >
                                {removing === author.id ? 'Un-ignoring…' : 'Un-ignore'}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
