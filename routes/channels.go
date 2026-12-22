package routes

import "go.laravel.com/routing"

// Channels registers private and presence channels. Notifications use a public
// channel, which needs no authorization.
func Channels(channel *routing.Channels) {}
