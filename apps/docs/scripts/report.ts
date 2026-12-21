// SPDX-License-Identifier: Apache-2.0

// Runs the report of duxt on the documentation and returns what it found. The report checks every
// link the way the theme resolves it. Run it from apps/docs after a build.
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

export interface Report {
  pages?: unknown[]
  findings: { errors: string[]; warnings: string[] }
}

// The command of the layer, which the package manager links into the app as a direct dependency.
const bin = fileURLToPath(new URL('../node_modules/@kirchdev/duxt/bin/duxt.mjs', import.meta.url))

/** Runs `duxt report --json`, which exits with 1 when the documentation has errors and still prints them. */
export function runReport(): Report {
  let output: string
  try {
    output = execFileSync(process.execPath, [bin, 'report', '--json'], {
      encoding: 'utf8',
      maxBuffer: 64 << 20,
    })
  } catch (error) {
    output = (error as { stdout?: string }).stdout ?? ''
    if (!output) throw error
  }
  return JSON.parse(output) as Report
}

/** Prints every error and every warning. Returns true when there are none and the report has pages. */
export function reportIsClean(name: string, report: Report): boolean {
  const problems = [...report.findings.errors, ...report.findings.warnings]
  if (!report.pages || report.pages.length === 0) {
    console.error(`${name}: the report has no pages. Build the site first: task build:docs`)
    return false
  }
  for (const problem of problems) console.error(`${name}: ${problem}`)
  return problems.length === 0
}
