// Generated from api/openapi.yaml by `task generate:web-client`. Do not edit.

export interface paths {
    "/api/v1/secrets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Store a ciphertext
         * @description The ciphertext is the payload the browser built, as standard base64 with padding. Its
         *     decoded size counts against the limit of `GET /api/v1/config`.
         *
         *     With `notify` the server tries to send a webhook or email on retrieval. Delivery can fail.
         *     Only a channel that `GET /api/v1/config` reports as on is accepted.
         */
        post: operations["createSecret"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/secrets/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        /**
         * Ask whether a secret is still there
         * @description Never takes the secret and never extends its lifetime.
         */
        head: operations["checkSecret"];
        patch?: never;
        trace?: never;
    };
    "/api/v1/secrets/{id}/open": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Hand the ciphertext out and delete it
         * @description One atomic step. Of any number of calls at most one gets `200`, as long as the store is not put back to an older state. When the reply is lost, the secret is gone and nobody may have received it. The body of the request is ignored.
         */
        post: operations["openSecret"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/requests": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Open a request for one reply
         * @description Returns the id for the request link and the token that opens the reply. The id allows one
         *     reply and never reading it. The server stores a hash of the token.
         */
        post: operations["createRequest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/requests/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        /**
         * Ask whether a request still accepts a reply
         * @description Takes nothing.
         */
        head: operations["checkRequest"];
        patch?: never;
        trace?: never;
    };
    "/api/v1/requests/{id}/reply": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Send the one reply
         * @description The ciphertext is the sealed reply the browser built. Its decoded size counts against the
         *     limit of `GET /api/v1/config`. A body that is refused does not use the request up. When the
         *     server answers `500` or the answer is lost, the request may be used up without a reply.
         */
        post: operations["sendReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/requests/{id}/reply/check": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Ask whether the reply is there
         * @description Takes nothing. While the request is open any well-formed token gets `waiting`. Once a reply is there, only its token gets `ready`.
         */
        post: operations["checkReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/requests/{id}/reply/open": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Hand the reply out and delete it
         * @description One atomic step. Of any number of calls at most one gets `200`. A wrong token takes nothing.
         */
        post: operations["openReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** The limits the page enforces */
        get: operations["getConfig"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/v1/version": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** The running build */
        get: operations["getVersion"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        CreateSecretRequest: {
            /**
             * @description Standard base64 with padding. Not empty.
             * @example AQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
             */
            ciphertext: string;
            /**
             * Format: int64
             * @description Within the bounds of the config. The default applies without it.
             * @example 3600
             */
            lifetimeSeconds?: number;
            notify?: components["schemas"]["Notify"];
        };
        /** @description Exactly one of `webhook` and `mail`. */
        Notify: {
            webhook?: components["schemas"]["NotifyWebhook"];
            mail?: components["schemas"]["NotifyMail"];
        };
        NotifyWebhook: {
            /**
             * @description `https`, printable ASCII, no user info, no fragment, no port or 443.
             * @example https://hooks.example.com/x
             */
            url: string;
            /**
             * @description The signing secret, standard base64 of 24 to 64 bytes with an optional `whsec_` prefix. Without it the webhook is unsigned.
             * @example whsec_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
             */
            secret?: string;
            /**
             * @description Sent with the webhook. No control characters.
             * @example Database password
             */
            label?: string;
        };
        NotifyMail: {
            /**
             * @description One bare ASCII address, without a display name.
             * @example me@example.com
             */
            address: string;
        };
        /** @description The notification channels the operator switched on. */
        NotifyChannels: {
            /** @example false */
            webhook: boolean;
            /** @example false */
            mail: boolean;
        };
        CreateSecretResponse: {
            /** @example AAAAAAAAAAAAAAAAAAAAAA */
            id: string;
            /** Format: date-time */
            expiresAt: string;
        };
        OpenSecretResponse: {
            /** @description Standard base64 with padding. */
            ciphertext: string;
        };
        CreateRequestRequest: {
            /**
             * Format: int64
             * @description Within the bounds of the config. The default applies without it.
             * @example 3600
             */
            lifetimeSeconds?: number;
        };
        CreateRequestResponse: {
            /** @example AAAAAAAAAAAAAAAAAAAAAA */
            id: string;
            /**
             * @description 22 characters of base64url. It opens the reply.
             * @example AAAAAAAAAAAAAAAAAAAAAA
             */
            token: string;
            /**
             * Format: date-time
             * @description The request and its reply end here.
             */
            expiresAt: string;
        };
        SendReplyRequest: {
            /**
             * @description The sealed reply, standard base64 with padding. Not empty.
             * @example AQQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
             */
            ciphertext: string;
        };
        ReplyTokenRequest: {
            /** @example AAAAAAAAAAAAAAAAAAAAAA */
            token: string;
        };
        ReplyStateResponse: {
            /**
             * @example waiting
             * @enum {string}
             */
            state: "waiting" | "ready";
        };
        OpenReplyResponse: {
            /** @description The sealed reply, standard base64 with padding. */
            ciphertext: string;
        };
        Config: {
            /**
             * @description The largest ciphertext the server accepts, decoded.
             * @example 1048576
             */
            maxCiphertextBytes: number;
            lifetime: components["schemas"]["Lifetime"];
            notify?: components["schemas"]["NotifyChannels"];
        };
        Lifetime: {
            /**
             * Format: int64
             * @example 60
             */
            minSeconds: number;
            /**
             * Format: int64
             * @example 604800
             */
            maxSeconds: number;
            /**
             * Format: int64
             * @example 86400
             */
            defaultSeconds: number;
        };
        Version: {
            /** @example 0.1.0 */
            version: string;
            /** @example 0123456789ab */
            commit: string;
            /** @example go1.27.5 */
            goVersion: string;
        };
        Problem: {
            /** @example about:blank */
            type: string;
            /** @example The secret is not available */
            title: string;
            /** @example 404 */
            status: number;
            detail?: string;
            code: components["schemas"]["ErrorCode"];
        };
        /**
         * @description Stable and machine readable. The web app maps it to a message.
         * @example not_found
         * @enum {string}
         */
        ErrorCode: "not_found" | "validation_failed" | "origin_not_allowed" | "unsupported_media_type" | "payload_too_large" | "rate_limited" | "internal";
    };
    responses: {
        /** @description An error. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The one answer for a secret, request or reply that is unknown, expired, used up or
         *     malformed. A wrong token also gets this answer unless the check returns `waiting`.
         *     The body is fixed. HEAD sends no body.
         */
        NotAvailable: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
        SecretId: string;
        /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
        RequestId: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    createSecret: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The ciphertext, an optional lifetime and an optional notification. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateSecretRequest"];
            };
        };
        responses: {
            /** @description The secret is stored. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateSecretResponse"];
                };
            };
            400: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    checkSecret: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["SecretId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The secret is there. No body. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            404: components["responses"]["NotAvailable"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    openSecret: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["SecretId"];
            };
            cookie?: never;
        };
        /** @description Empty. The server ignores it. The call needs `Content-Type: application/json` even without a body, else it gets `415`. */
        requestBody?: {
            content: {
                "application/json": Record<string, never>;
            };
        };
        responses: {
            /** @description The ciphertext. The secret is gone. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OpenSecretResponse"];
                };
            };
            403: components["responses"]["Problem"];
            404: components["responses"]["NotAvailable"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    createRequest: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description An optional lifetime. Send `{}` for the default. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateRequestRequest"];
            };
        };
        responses: {
            /** @description The request is open. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateRequestResponse"];
                };
            };
            400: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    checkRequest: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["RequestId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A reply is accepted. No body. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            404: components["responses"]["NotAvailable"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    sendReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["RequestId"];
            };
            cookie?: never;
        };
        /** @description The sealed reply. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["SendReplyRequest"];
            };
        };
        responses: {
            /** @description The reply is stored. The request is used up. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["NotAvailable"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    checkReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["RequestId"];
            };
            cookie?: never;
        };
        /** @description The token of the owner. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReplyTokenRequest"];
            };
        };
        responses: {
            /** @description The state of the request. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReplyStateResponse"];
                };
            };
            400: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["NotAvailable"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    openReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 22 characters of base64url, the canonical encoding of 16 random bytes. */
                id: components["parameters"]["RequestId"];
            };
            cookie?: never;
        };
        /** @description The token of the owner. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReplyTokenRequest"];
            };
        };
        responses: {
            /** @description The sealed reply. It is gone. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OpenReplyResponse"];
                };
            };
            400: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["NotAvailable"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
        };
    };
    getConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The limits. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Config"];
                };
            };
        };
    };
    getVersion: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The build. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Version"];
                };
            };
        };
    };
}
