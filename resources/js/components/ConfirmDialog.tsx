import { Description, Dialog, DialogBackdrop, DialogPanel, DialogTitle } from '@headlessui/react';
import type { ReactNode } from 'react';

interface Props {
    open: boolean;
    title: string;
    confirmLabel: string;
    children: ReactNode;
    onConfirm: () => void;
    onClose: () => void;
}

export default function ConfirmDialog({ open, title, confirmLabel, children, onConfirm, onClose }: Props) {
    return (
        <Dialog open={open} onClose={onClose} className="relative z-50">
            <DialogBackdrop className="fixed inset-0 bg-zinc-950/40" />
            <div className="fixed inset-0 flex items-center justify-center p-4">
                <DialogPanel className="flex w-full max-w-md flex-col gap-4 rounded-lg bg-white p-6 text-zinc-900 shadow-xl dark:border dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100">
                    <DialogTitle className="text-base font-semibold">{title}</DialogTitle>
                    <Description
                        as="div"
                        className="flex flex-col gap-3 text-sm wrap-anywhere text-zinc-600 dark:text-zinc-300"
                    >
                        {children}
                    </Description>
                    <div className="flex justify-end gap-3">
                        <button
                            type="button"
                            onClick={onClose}
                            className="rounded-md border border-zinc-300 px-3.5 py-2 text-sm font-medium hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-800"
                        >
                            Cancel
                        </button>
                        <button
                            type="button"
                            onClick={onConfirm}
                            className="rounded-md bg-rose-600 px-3.5 py-2 text-sm font-medium text-white hover:bg-rose-700"
                        >
                            {confirmLabel}
                        </button>
                    </div>
                </DialogPanel>
            </div>
        </Dialog>
    );
}
