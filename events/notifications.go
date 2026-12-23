package events

import "go.laravel.com/broadcast"

// The channel is public because the application has no login and private
// channels reject guests, so these events must not carry notification data.
var notificationsChannel = broadcast.Public("notifications")

// NotificationsChanged tells inbox pages that the notification list changed.
// The payload stays empty because the channel is public.
type NotificationsChanged struct{}

// BroadcastOn sends NotificationsChanged on the public notifications channel.
func (NotificationsChanged) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{notificationsChannel}
}

// GitHubWritesPending announces dismissed notifications that GitHub has not been
// told about yet.
type GitHubWritesPending struct{}

var syncsChannel = broadcast.Public("syncs")

// NotificationSyncsChanged tells history pages that a sync row was created,
// updated, or deleted. The payload stays empty because the channel is public.
type NotificationSyncsChanged struct{}

// BroadcastOn sends NotificationSyncsChanged on the public syncs channel.
func (NotificationSyncsChanged) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{syncsChannel}
}
