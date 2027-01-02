---
status: accepted
date: 2027-01-02
---

# The API can have a host of its own

## Context

Record 0002 put the page and the API on one host, with the API below `/api/v1`. The API should be
reachable at `https://api.example.com/v1`, while the page stays at `https://example.com`. An
installation with one host has to keep working, and so do its links and the command line program.

A link names the host of the page and no host of the API. The page learns its API from
`/config.json`. The command line program assumed the host of the page.

## Options

Where the API answers:

- Both paths on every server: a client never has to know which one to take, but every check of a
  path, the metrics and the fixed `404` have to cover two addresses of one secret.
- `/v1` everywhere, and the proxy of a shared host strips `/api`: one path in the server, but every
  proxy needs a rewrite, which the Ingress API has no common field for.
- One path for each server, chosen by a setting.

How the command line program finds the API:

- Only by `--api-url`: whoever gets a link has to know the host of the API.
- The address in the link: it changes the format of the link and lets a link name any host.
- A discovery endpoint: one more contract next to the file the page already reads.
- `/config.json` of the page, the file the page itself uses.

## Decision

A server has one base. `API_URL` names the public origin of an API on a host of its own, which then
answers below `/v1`. Without `API_URL` it answers below `/api/v1`, for the host it shares with the
page. There is no alias and no redirect between the two. Everything else on the host gets the fixed
`404`.

In the chart `api.host` switches to two hosts. It sets `API_URL`, `ALLOWED_ORIGINS` and
`STATIC_SERVER_VAR_API_URL` together. Empty keeps one host.

Both hosts must be on the same site. The API allows the exact origin of the page, without
credentials, and still refuses a POST that the browser marks as `cross-site`.

The command line program reads `/config.json` from the host of the page before it calls the API.
`--api-url` and then `BURNLINK_API_URL` win over the file. An address in the file must use `https`,
or `http` on a loopback host. The program sends no secret, no key and no fragment before the address
is settled. It stops when it cannot read the file, and an error names the host of the API.

## Consequences

- A path in an older record stands for both bases. `/api/v1/secrets/{id}` in the records 0003 and
  0004 is `/v1/secrets/{id}` on a host of its own, and the same holds for `/api/v1/requests`. What
  they say about the proxy in front of `/api` holds for the proxy in front of the API host.
- The policy of the page has `connect-src 'self'` and the origin of the API. With one host it stays
  `'self'`.
- A page on another host sends a CORS preflight before a POST and before a request that is not
  simple.
- The page is trusted to name the API. Whoever controls the page could read a secret before, because
  it delivers the code that decrypts it.
- `/config.json` and the API must answer a program that is not a browser, so a challenge or a login
  page in front of them breaks the command line program.
- A command line program of version 0.5.0 or older calls `/api/v1` and cannot use an API on a host
  of its own, not even with `--api-url`.
- An installation that already had two origins has to set `API_URL`.
- A link still holds no address of the API, so the API can move without breaking a link.
