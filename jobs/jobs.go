package jobs

// All lists the jobs the queue worker can run.
var All = []any{
	SyncNotifications{},
	FlushGitHubWrites{},
	DismissFinishedPullRequests{},
	DismissReadNotifications{},
}
