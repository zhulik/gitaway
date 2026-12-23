export interface Notification {
    id: string;
    reason: string;
    unread: boolean;
    updatedAt: string;
    subjectTitle: string;
    subjectType: string;
    subjectState: 'open' | 'closed' | 'merged' | null;
    /** Whether the pull request is a draft. `null` means unknown. Was implemented as part of PLAN-0001. */
    draft: boolean | null;
    htmlUrl: string;
    repository: string;
    repositoryUrl: string;
    ownerAvatarUrl: string;
    private: boolean;
    authorId: number | null;
    authorLogin: string | null;
    authorAvatarUrl: string | null;
}

export type InboxSort = 'name' | 'updated' | 'count';
export type InboxDir = 'asc' | 'desc';

export interface RepositorySummary {
    repository: string;
    ownerAvatarUrl: string;
    count: number;
    updatedAt: string;
}

export function inboxHref(repository: string | null, sort: InboxSort, dir: InboxDir): string {
    const path = repository === null ? '/' : repositoryPath(repository);
    if (sort === 'count' && dir === 'desc') {
        return path;
    }

    return `${path}?${new URLSearchParams({ sort, dir }).toString()}`;
}

export function repositoryPath(repository: string): string {
    const slash = repository.indexOf('/');
    const owner = slash === -1 ? repository : repository.slice(0, slash);
    const name = slash === -1 ? '' : repository.slice(slash + 1);

    return `/repositories/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
}
