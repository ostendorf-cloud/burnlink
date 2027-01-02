// SPDX-License-Identifier: Apache-2.0

/**
 * The settings of `task dev`: none, so the page and the command line program use the API on this
 * host. Without the route the dev server answers with the app shell. The image writes the file from
 * its own settings, see build/app/static-server.yaml.
 */
export default defineEventHandler(() => ({}))
