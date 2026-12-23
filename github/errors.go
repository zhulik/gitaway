package github

import (
	"errors"
	"net/http"

	gh "github.com/google/go-github/v93/github"
)

// IsRateLimited reports whether GitHub refused the request because of its
// primary or secondary rate limit, so callers stop instead of retrying.
func IsRateLimited(err error) bool {
	if _, ok := errors.AsType[*gh.RateLimitError](err); ok {
		return true
	}

	if _, ok := errors.AsType[*gh.AbuseRateLimitError](err); ok {
		return true
	}

	return statusOf(err) == http.StatusTooManyRequests
}

func isNotFound(err error) bool {
	return statusOf(err) == http.StatusNotFound
}

// isPermanent reports whether repeating the same request cannot succeed.
func isPermanent(err error) bool {
	switch status := statusOf(err); status {
	case http.StatusUnauthorized, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return false
	default:
		return status >= 400 && status < 500
	}
}

func statusOf(err error) int {
	response, ok := errors.AsType[*gh.ErrorResponse](err)
	if !ok || response.Response == nil {
		return 0
	}

	return response.Response.StatusCode
}
