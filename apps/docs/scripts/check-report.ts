// SPDX-License-Identifier: Apache-2.0

// docs-build: the report of duxt after the build has no error and no warning. A warning of duxt is
// a broken link, a page without a title or description, or a generated section that could not be
// read. Run it from apps/docs after a build: node scripts/check-report.ts
import { reportIsClean, runReport } from './report.ts'

const report = runReport()
if (!reportIsClean('docs-build', report)) process.exit(1)
console.log(`docs-build: ${report.pages?.length} pages, no error and no warning in the report of duxt`)
