import { useEffect, useMemo, useRef, useState } from 'react';

/**
 * Tracks which of the listed ids are selected. An id that leaves the list
 * drops out of the selection. Escape clears it unless `escapeDisabled`.
 */
export function useSelection(ids: string[], escapeDisabled: boolean) {
    const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
    const lastToggled = useRef<string | null>(null);

    const selected = useMemo(() => new Set(ids.filter((id) => chosen.has(id))), [ids, chosen]);

    useEffect(() => {
        if (escapeDisabled) {
            return;
        }

        const clearOnEscape = (event: KeyboardEvent) => {
            if (event.key === 'Escape' && !event.defaultPrevented) {
                setChosen(new Set());
            }
        };
        window.addEventListener('keydown', clearOnEscape);

        return () => window.removeEventListener('keydown', clearOnEscape);
    }, [escapeDisabled]);

    const toggle = (id: string, checked: boolean, extend: boolean) => {
        const from = extend && lastToggled.current !== null ? ids.indexOf(lastToggled.current) : -1;
        const to = ids.indexOf(id);
        const range = from === -1 ? [id] : ids.slice(Math.min(from, to), Math.max(from, to) + 1);

        const next = new Set(selected);
        for (const item of range) {
            if (checked) {
                next.add(item);
            } else {
                next.delete(item);
            }
        }

        lastToggled.current = id;
        setChosen(next);
    };

    return {
        selected,
        toggle,
        toggleAll: (checked: boolean) => setChosen(new Set(checked ? ids : [])),
        clear: () => setChosen(new Set()),
    };
}
