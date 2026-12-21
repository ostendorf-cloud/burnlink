---
status: accepted
date: 2026-12-21
---

# The secret id travels in the fragment

## Context

A link was `/{locale}/s/{id}#{key}`. The id sits in the path, so static-server logs it for every
page load, and so does a proxy in front of it. The id alone is enough to burn a secret:
`POST /api/v1/secrets/{id}/open` needs no key. AGENTS.md says an id never goes into a log.

## Options

- The id in the fragment: `/{locale}/s#{id}.{key}`. A browser never sends the fragment, so no log
  of a page load holds the id, whether it is the log of static-server, a proxy or an ingress.
- static-server logging a route pattern instead of the path. This fixes only static-server and
  needs a feature of an external image.

## Decision

The link is `/{locale}/s#{id}.{key}`. The separator `.` is not in the base64url alphabet, so the
split is unambiguous. The id is 22 characters of base64url (16 bytes, as `SecretId` in
`api/openapi.yaml`) and the key 43 characters (32 bytes). The page refuses anything else before it
calls the server.

## Consequences

- A link in the old shape `/{locale}/s/{id}#{key}` stops working, and nothing redirects it. It gets
  the not-found page of the app. This narrows the line "a link of the old site opens on the new
  one" in 0001: the payload format stays, the link shape does not.
- The id still travels in the path of the API calls (`HEAD /api/v1/secrets/{id}` and
  `POST /api/v1/secrets/{id}/open`). The log of the API records only the route pattern, but a
  proxy or ingress in front of `/api` can hold the id. This repository does not ship that proxy
  (0002). Whoever runs it must keep the path out of its log, or log only the route.
