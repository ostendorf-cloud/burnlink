// SPDX-License-Identifier: Apache-2.0

/**
 * The robots.txt of the site. It allows everything and names the sitemap. The address of the
 * sitemap holds the placeholders of the file server, which writes the public address when the
 * container starts.
 */
export function robotsTxt(siteUrl: string): string {
  return `User-agent: *\nAllow: /\n\nSitemap: ${siteUrl}/sitemap_index.xml\n`
}
