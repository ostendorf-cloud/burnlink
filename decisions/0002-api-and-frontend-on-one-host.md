---
status: superseded
superseded_by: 0006-api-on-its-own-host
date: 2026-12-20
---

# The API and the frontend share one host

## Context

The page is static files served by `static-server`. The API is a Go server. They can run on two
hosts, such as `burnlink.de` and `api.burnlink.de`, or on one.

## Options

- Two hosts: the browser calls another origin, so the API needs CORS and the page needs the API
  origin in its `connect-src` and at start in a runtime file.
- One host: the ingress sends `/api` to the API and everything else to the app. The page calls its
  own origin.

## Decision

In production both share one host, and the ingress routes `/api`. The page calls `/api/v1` on its
own origin, so `connect-src` stays `'self'` and the API has no CORS list.

Two hosts stay possible for a local run: `STATIC_SERVER_VAR_API_URL` names the API origin, the
manifest adds it to `connect-src` and the file `/config.json`, and `ALLOWED_ORIGINS` lets the API
answer the page. `task dev` avoids this by forwarding `/api` from the Nuxt dev server.

## Consequences

- The API answers a request with an `Origin` that is neither its own host nor in
  `ALLOWED_ORIGINS` with `403`, and a `Sec-Fetch-Site: cross-site` request the same.
- The ingress of the deployment must route `/api` to the API. This repository does not ship it.
- A link does not depend on the host of the API, so the API can move without breaking a link.
