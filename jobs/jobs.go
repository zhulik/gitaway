package jobs

// All lists the jobs the queue worker can run. Updated as part of PLAN-0006.
var All = []any{
	FlushGitHubWrites{},
	DismissFinishedPullRequests{},
	DismissReadNotifications{},
}
