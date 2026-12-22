import { Checkbox as HeadlessCheckbox } from '@headlessui/react';
import { useRef } from 'react';

interface Props {
    checked: boolean;
    indeterminate?: boolean;
    disabled?: boolean;
    label: string;
    onChange: (checked: boolean, shiftKey: boolean) => void;
}

export default function Checkbox({ checked, indeterminate = false, disabled = false, label, onChange }: Props) {
    const shiftKey = useRef(false);

    return (
        <HeadlessCheckbox
            checked={checked}
            indeterminate={indeterminate}
            disabled={disabled}
            aria-label={label}
            onMouseDown={(event) => {
                // Shift-click would otherwise select the text in between.
                if (event.shiftKey) {
                    event.preventDefault();
                }
            }}
            onClickCapture={(event) => {
                shiftKey.current = event.shiftKey;
            }}
            onChange={(next) => {
                onChange(next, shiftKey.current);
                shiftKey.current = false;
            }}
            className="group flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-sm border border-zinc-400 bg-white data-checked:border-sky-600 data-checked:bg-sky-600 data-disabled:cursor-not-allowed data-disabled:opacity-50 data-indeterminate:border-sky-600 data-indeterminate:bg-sky-600 dark:border-zinc-600 dark:bg-zinc-900 dark:data-checked:bg-sky-600 dark:data-indeterminate:bg-sky-600"
        >
            <svg viewBox="0 0 14 14" fill="none" aria-hidden="true" className="size-3 stroke-white stroke-2">
                <path d="M3 7.5 6 10l5-6" className="opacity-0 group-data-checked:opacity-100" />
                <path d="M3 7h8" className="opacity-0 group-data-indeterminate:opacity-100" />
            </svg>
        </HeadlessCheckbox>
    );
}
