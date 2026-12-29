# Burnlink

## Purpose

Burnlink lets you send or request a short-lived text or file through a one-time link.

## Users

You can share a secret with one person or ask someone to send you a secret.

## What it does

Your browser or the command line program encrypts the secret on your device. You can add a passphrase when you send a secret. To request a secret, create a link in your browser and open the reply in the same browser profile.

## What it does not do

Burnlink cannot recover a secret or reply after someone opens it or it expires.

## Basics

- The [link](decisions/0003-the-secret-id-travels-in-the-fragment.md) carries the key after the `#`.
- A [request link](decisions/0004-a-reply-is-sealed-to-a-key-in-the-link.md) carries a public key. The private key stays in your browser.
- The server deletes the encrypted content when it hands it out, before your device decrypts it.
