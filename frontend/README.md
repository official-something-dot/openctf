# OpenCTF frontend

The web app for OpenCTF. It has the challenges, the teams, the scoreboard and
the admin pages.

It uses SvelteKit 3, Svelte 5, Tailwind v4 and TypeScript. It talks to the Go
backend in `../backend` through a small proxy.

## Quick start

From the repository root:

```sh
docker compose up
```

The frontend runs on http://localhost:4000 and the backend on
http://localhost:8000.

## Documentation

The code layout, how to add a page, the styling rules and the tests are in the
[frontend guide](https://openctf.no/contributing/frontend/).
