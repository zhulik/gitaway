export function formatDuration(durationMs: number | null): string {
    if (durationMs === null) {
        return '—';
    }
    if (durationMs < 1000) {
        return `${durationMs} ms`;
    }

    const seconds = durationMs / 1000;
    if (seconds < 60) {
        return `${seconds.toFixed(seconds < 10 ? 1 : 0)} s`;
    }

    const minutes = Math.floor(seconds / 60);
    const rest = Math.round(seconds % 60);

    return `${minutes}m ${rest}s`;
}

export function formatTimestamp(iso: string | null): string {
    if (!iso) {
        return '—';
    }

    const date = new Date(iso);
    if (!Number.isFinite(date.getTime())) {
        return iso;
    }

    return new Intl.DateTimeFormat('en', {
        month: 'short',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
        second: '2-digit',
    }).format(date);
}

export function formatCounts(sync: {
    imported: number;
    updated: number;
    removed: number;
    dismissed: number;
    markedDone: number;
}): string {
    return [
        `${sync.imported} imported`,
        `${sync.updated} updated`,
        `${sync.removed} removed`,
        `${sync.dismissed} dismissed`,
        `${sync.markedDone} marked done`,
    ].join(' · ');
}
