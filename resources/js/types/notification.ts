export interface Notification {
    id: string;
    reason: string;
    unread: boolean;
    updatedAt: string;
    subjectTitle: string;
    subjectType: string;
    subjectState: 'open' | 'closed' | 'merged' | null;
    htmlUrl: string;
    repository: string;
    repositoryUrl: string;
    ownerAvatarUrl: string;
    private: boolean;
    authorId: number | null;
    authorLogin: string | null;
    authorAvatarUrl: string | null;
}
