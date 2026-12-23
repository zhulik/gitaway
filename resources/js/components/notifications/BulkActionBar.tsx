import Checkbox from '@/components/Checkbox';

interface Props {
    total: number;
    selectedCount: number;
    busy: boolean;
    onToggleAll: (checked: boolean) => void;
    onDone: () => void;
    onIgnoreRepositories: () => void;
    canMerge: boolean;
    onMerge: () => void;
}

const BUTTON =
    'rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-sm font-medium text-zinc-700 hover:bg-zinc-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800';

/** Bulk Done, Merge, and Ignore. Merge appears only when every selected row can be merged. Merge was implemented as part of PLAN-0001. */
export default function BulkActionBar({
    total,
    selectedCount,
    busy,
    onToggleAll,
    onDone,
    onIgnoreRepositories,
    canMerge,
    onMerge,
}: Props) {
    const allSelected = selectedCount === total;

    return (
        <div className="sticky top-0 z-10 flex min-h-14 flex-wrap items-center gap-3 bg-zinc-50 px-4 py-2 text-sm sm:gap-4 sm:px-5 dark:bg-zinc-950">
            <Checkbox
                checked={allSelected}
                indeterminate={selectedCount > 0 && !allSelected}
                label="Select all notifications"
                onChange={() => onToggleAll(!allSelected)}
            />
            <span aria-live="polite" className="text-zinc-500 dark:text-zinc-400">
                {selectedCount > 0 ? `${selectedCount} selected` : 'Select all'}
            </span>
            {selectedCount > 0 && (
                <div className="flex gap-2">
                    <button type="button" disabled={busy} onClick={onDone} className={BUTTON}>
                        Done
                    </button>
                    {canMerge && (
                        <button type="button" disabled={busy} onClick={onMerge} className={BUTTON}>
                            Merge
                        </button>
                    )}
                    <button type="button" disabled={busy} onClick={onIgnoreRepositories} className={BUTTON}>
                        Ignore repositories
                    </button>
                </div>
            )}
        </div>
    );
}
