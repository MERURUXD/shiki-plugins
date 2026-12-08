'use strict'

// Shiki uses the pull request title as the squash commit subject.
const subject = /^(feat|fix|docs|test|refactor|perf|build|ci|chore|style|revert)(\([a-z0-9._\/,-]+\))?!?: \S/
const localOnly = /\b(?:PLAN|CLAUDE)\.md\b|(?:^|[^\w./-])\.(?:claude|agents)\/|\bR\d+-\d{2}\b/m
const title = (process.env.PR_TITLE ?? '').trim()
const body = process.env.PR_BODY ?? ''

if (!subject.test(title)) {
  console.error('PR title must follow Conventional Commits, for example build(tooling): pin Shiki dependencies')
  process.exitCode = 1
}
if (localOnly.test(title) || localOnly.test(body)) {
  console.error('The PR title and body must refer to tracked files or records reviewers can access')
  process.exitCode = 1
}
