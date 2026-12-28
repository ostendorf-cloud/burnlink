// SPDX-License-Identifier: Apache-2.0
import type { AppVersion } from '#ui/app-version'

// scripts/release.py passes the tag without its leading v to both images.
export function footerVersion(
  value: string,
  development: string,
  label: (value: string) => string,
): AppVersion {
  if (!/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)) {
    return { kind: 'build', value: development, label: development }
  }
  return {
    kind: 'release',
    value,
    label: label(value),
    releaseNotesUrl: `https://github.com/ostendorf-cloud/burnlink/releases/tag/v${value}`,
  }
}
