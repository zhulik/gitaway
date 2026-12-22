import { Dialog, DialogBackdrop, DialogPanel, DialogTitle } from '@headlessui/react';
import RepositorySidebar from '@/components/notifications/RepositorySidebar';
import type { InboxDir, InboxSort, RepositorySummary } from '@/types/notification';

interface Props {
    open: boolean;
    repositories: RepositorySummary[];
    repository: string | null;
    sort: InboxSort;
    dir: InboxDir;
    total: number;
    onClose: () => void;
}

export default function RepositoryDrawer({ open, repositories, repository, sort, dir, total, onClose }: Props) {
    return (
        <Dialog open={open} onClose={onClose} className="relative z-50 lg:hidden">
            <DialogBackdrop className="fixed inset-0 bg-zinc-950/40" />
            <div className="fixed inset-0 flex">
                <DialogPanel className="flex h-full w-80 max-w-[85vw] flex-col gap-4 overflow-y-auto bg-white p-4 text-zinc-900 shadow-xl dark:bg-zinc-900 dark:text-zinc-100">
                    <div className="flex items-center justify-between gap-3">
                        <DialogTitle className="text-base font-semibold">Repositories</DialogTitle>
                        <button
                            type="button"
                            onClick={onClose}
                            className="rounded-md px-2 py-1 text-sm text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-white"
                        >
                            Close
                        </button>
                    </div>
                    <RepositorySidebar
                        repositories={repositories}
                        repository={repository}
                        sort={sort}
                        dir={dir}
                        total={total}
                        onNavigate={onClose}
                    />
                </DialogPanel>
            </div>
        </Dialog>
    );
}
