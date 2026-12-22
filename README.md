# Gitaway

A notification manager for GitHub: mark threads as done, merge pull requests, ignore repositories and authors, and clear out merged pull requests.

Gitaway is a personal, single-user instance. There is no login page. Keep it on localhost, or set optional HTTP Basic Auth before exposing it. "Done", "Merge", and "Ignore" change your real GitHub account.

## Running Locally

You need Docker and [mise](https://mise.jdx.dev), plus a classic personal access token with the `notifications` scope. Merging pull requests needs `repo` (or equivalent repository write access); without it GitHub refuses the merge. Without the `repo` scope, threads in private repositories are shown without an author, and merged pull requests there are never cleared.

```sh
mise install
npm install
cp .env.example .env   # then set GITHUB_TOKEN
laravel key:generate
mise run db:up
mise run migrate
mise run dev
```

`mise run dev` starts five processes, and stops them all if one fails:

| Process | Command | Purpose |
| --- | --- | --- |
| server | `laravel serve` | Serves the app |
| queue | `laravel queue:work --concurrency=4 --sleep=1` | Syncs from GitHub and marks dismissed notifications as done there |
| schedule | `laravel schedule:work` | Starts a sync and a flush every minute |
| reverb | `laravel reverb:start` | Pushes live updates to the browser |
| vite | `npm run dev:vite` | Builds the frontend |

Run the tests with `go test ./...`. They need the built assets, so run `npm run build` first.

## Optional Basic Auth

Set both `BASIC_AUTH_USERNAME` and `BASIC_AUTH_PASSWORD` to require HTTP Basic Auth on the app and on Reverb. Leave both empty to keep the current open localhost behavior. If only one is set, every command refuses to start.

Internet exposure needs HTTPS, and Reverb must be on the same hostname as the app so the browser can send the signed cookie issued after a successful Basic Auth check. App requests still need the Basic Auth header on every request.

<p align="center"><a href="https://laravel.com" target="_blank"><img src="https://raw.githubusercontent.com/laravel/art/master/logo-lockup/5%20SVG/2%20CMYK/1%20Full%20Color/laravel-logolockup-cmyk-red.svg" width="400" alt="Laravel Logo"></a></p>

## About Laravel

Laravel for Go is a full-stack web framework built for ambitious applications. We believe building software should be a productive, rewarding experience from day one. Laravel gives you everything you need out of the box by handling the foundational pieces of modern web development, such as:

- [Simple, fast routing engine](https://laravel.com/go/docs/routing).
- Expressive [request validation](https://laravel.com/go/docs/validation).
- Multiple back-ends for [session](https://laravel.com/go/docs/session) and [cache](https://laravel.com/go/docs/cache) storage.
- Expressive, intuitive [database ORM](https://laravel.com/go/docs/models).
- Database agnostic [schema migrations](https://laravel.com/go/docs/migrations).
- [Robust background job processing](https://laravel.com/go/docs/queues).
- [Concurrent task management](https://laravel.com/go/docs/tasks).
- [Durable, fault-tolerant workflows](https://laravel.com/go/docs/workflows).
- [Real-time event broadcasting](https://laravel.com/go/docs/broadcasting).
- Modern full-stack frontend integration with [Inertia](https://laravel.com/go/docs/inertia).

Laravel is accessible, powerful, and provides tools required for large, robust applications.

## Learning Laravel

Laravel for Go has extensive and thorough [documentation](https://laravel.com/go/docs), making it a breeze to get started with the framework. If you're new to Laravel for Go, start with the [installation guide](https://laravel.com/go/docs/installation).

## Contributing

We welcome bug reports and feature ideas as [issues](https://github.com/laravel/go/issues). This repository doesn't accept pull requests from outside contributors. Instead, once the Laravel team approves an issue, an agent makes the change and opens the pull request. To learn what makes a good issue and what happens after you open one, check out the [contribution guide](CONTRIBUTING.md).

## Code of Conduct

In order to ensure that the Laravel community is welcoming to all, please review and abide by the [Code of Conduct](https://laravel.com/docs/contributions#code-of-conduct).

## Security Vulnerabilities

Please review [our security policy](https://github.com/laravel/go/security/policy) on how to report security vulnerabilities.

## License

Laravel for Go is open-sourced software licensed under the [MIT license](https://opensource.org/licenses/MIT).
