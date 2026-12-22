export interface SyncSummary {
    id: number;
    full: boolean;
    status: 'running' | 'succeeded' | 'failed';
    startedAt: string;
    finishedAt: string | null;
    durationMs: number | null;
    error: string | null;
    imported: number;
    updated: number;
    removed: number;
    dismissed: number;
    markedDone: number;
}

export interface SyncDetails {
    imported: string[];
    updated: string[];
    removed: string[];
    dismissed: string[];
    markedDone: string[];
}

export interface SyncDetail extends SyncSummary {
    details: SyncDetails;
}

export interface PaginationLink {
    url: string | null;
    label: string;
    active: boolean;
}

export interface Paginated<T> {
    data: T[];
    current_page: number;
    last_page: number;
    prev_page_url: string | null;
    next_page_url: string | null;
    links: PaginationLink[];
    total: number;
}
