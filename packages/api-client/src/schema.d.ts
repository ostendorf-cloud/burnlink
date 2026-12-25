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
        Config: {
            /**
             * @description The largest ciphertext the server accepts, decoded.
             * @example 1048576
             */
            maxCiphertextBytes: number;
            lifetime: components["schemas"]["Lifetime"];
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
         * @description The one answer for a secret that is unknown, expired, already opened or malformed. A fixed
         *     body, the same bytes every time.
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
        /** @description The ciphertext and an optional lifetime. */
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
