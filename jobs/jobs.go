package jobs

var All = []any{
	SyncNotifications{},
	FlushGitHubWrites{},
	DismissFinishedPullRequests{},
	DismissReadNotifications{},
}
