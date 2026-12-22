const REASON_LABELS: Record<string, string> = {
    review_requested: 'Review requested',
    mention: 'Mentioned',
    team_mention: 'Team mentioned',
    author: 'Author',
    comment: 'Commented',
    assign: 'Assigned',
    ci_activity: 'CI activity',
    subscribed: 'Subscribed',
    state_change: 'State change',
    security_alert: 'Security alert',
    manual: 'Manual',
    invitation: 'Invitation',
};

const SUBJECT_STYLES: Record<string, { label: string; className: string }> = {
    PullRequest: {
        label: 'PR',
        className:
            'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-400/20',
    },
    Issue: {
        label: 'Issue',
        className: 'bg-sky-50 text-sky-700 ring-sky-600/20 dark:bg-sky-500/10 dark:text-sky-300 dark:ring-sky-400/20',
    },
    CheckSuite: {
        label: 'CI',
        className:
            'bg-amber-50 text-amber-700 ring-amber-600/20 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-400/20',
    },
    Release: {
        label: 'Release',
        className:
            'bg-violet-50 text-violet-700 ring-violet-600/20 dark:bg-violet-500/10 dark:text-violet-300 dark:ring-violet-400/20',
    },
    Discussion: {
        label: 'Discussion',
        className:
            'bg-indigo-50 text-indigo-700 ring-indigo-600/20 dark:bg-indigo-500/10 dark:text-indigo-300 dark:ring-indigo-400/20',
    },
    Commit: {
        label: 'Commit',
        className:
            'bg-zinc-100 text-zinc-700 ring-zinc-600/20 dark:bg-zinc-500/10 dark:text-zinc-300 dark:ring-zinc-400/20',
    },
    RepositoryVulnerabilityAlert: {
        label: 'Security',
        className:
            'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/20',
    },
    RepositoryDependabotAlertsThread: {
        label: 'Security',
        className:
            'bg-rose-50 text-rose-700 ring-rose-600/20 dark:bg-rose-500/10 dark:text-rose-300 dark:ring-rose-400/20',
    },
};

export function formatReason(reason: string): string {
    const label = REASON_LABELS[reason];
    if (label) {
        return label;
    }

    const spaced = reason.replaceAll('_', ' ');
    return spaced.length > 0 ? spaced[0].toUpperCase() + spaced.slice(1) : 'Activity';
}

export function formatSubject(subjectType: string): { label: string; className: string } {
    return (
        SUBJECT_STYLES[subjectType] ?? {
            label: subjectType || 'Thread',
            className:
                'bg-zinc-100 text-zinc-700 ring-zinc-600/20 dark:bg-zinc-500/10 dark:text-zinc-300 dark:ring-zinc-400/20',
        }
    );
}

export function formatRelativeTime(iso: string): string {
    const date = new Date(iso);
    const diffSeconds = Math.round((date.getTime() - Date.now()) / 1000);
    if (!Number.isFinite(diffSeconds)) {
        return iso;
    }

    const abs = Math.abs(diffSeconds);
    const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

    if (abs < 60) {
        return rtf.format(diffSeconds, 'second');
    }
    if (abs < 3600) {
        return rtf.format(Math.round(diffSeconds / 60), 'minute');
    }
    if (abs < 86400) {
        return rtf.format(Math.round(diffSeconds / 3600), 'hour');
    }
    if (abs < 604800) {
        return rtf.format(Math.round(diffSeconds / 86400), 'day');
    }

    return new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric', year: 'numeric' }).format(date);
}
