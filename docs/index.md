---
title: burnlink
description: Documentation of burnlink, a one-time secret link. The browser encrypts, the server hands the ciphertext out once and cannot read it.
icon: lucide:flame
---

burnlink is a service for sending a secret through a link that works once. This documentation covers using it, running it yourself and how it keeps a secret from the server.

- [What is burnlink](/getting-started/what-is-burnlink) explains the idea in one page.
- [Send a secret](/getting-started/send-a-secret) and [open a secret](/getting-started/open-a-secret) show both sides of a link.
- [Request a secret](/guides/request-a-secret) shows how to ask someone for one.
- [Run with Compose](/guides/run-with-compose) and [install with Helm](/guides/install-with-helm) run the service on your own host.
- [Command line](/reference/command-line) creates and opens links from a terminal with the program `burnlink`.
- [The security model](/concepts/security-model) says what the server sees and what it never receives.
