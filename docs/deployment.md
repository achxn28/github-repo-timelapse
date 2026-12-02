# Run a production build locally

Run from the repository root with Docker Engine and Docker Compose installed.

```sh
docker compose up --build --wait
```

Open [the app](http://127.0.0.1:3000/). The web service is published on loopback. The API is available to the web service on the Compose network. Check the full HTTP path with:

```sh
curl --fail --include http://127.0.0.1:3000/api/healthz
```

The health endpoint returns HTTP 204. If port 3000 is busy, set `TIMELAPSE_WEB_PORT` when starting Compose. Recent repository activity is hidden by default. For a private single-user run, set `TIMELAPSE_HIDE_RECENT=false` when starting Compose.

## SQLite storage

The `analysis-data` volume holds `/data/analyses.sqlite`. It survives container replacement and an ordinary `docker compose down`. Keep that volume when updating the application. On a hosted single-server installation, mount a writable persistent disk at `/data` and keep the same mount across releases. [Docker volume lifecycle](https://docs.docker.com/engine/storage/volumes/)

To check storage, analyze a repository, restart the API service with `docker compose restart api`, and submit the same repository again. Confirm that its tip and last-checked time match the first analysis.

## Shared hosting

The API allows one analysis at a time, a burst of three job starts, and one additional start every five seconds. It also permits up to four simultaneous state reconstructions. Job admission limits return HTTP 429, and saturated state reconstruction returns HTTP 503. Both include `Retry-After`.

Use one API instance per SQLite disk. Before accepting public traffic, put the web service behind a TLS reverse proxy with per-client request limits and keep the API on a private interface. The API budgets apply to a whole server instance. Restrict access at the proxy for private deployments. [Next.js self-hosting guidance](https://nextjs.org/docs/app/guides/self-hosting)
