---
id: T-643-judge-body-sections-with-the-stored-line-breaks
title: Judge body sections with the stored line breaks
status: todo
priority: low
spec_ref: specs/v0.5.0.md#outcome-focused-task-authoring
dependencies: []
updated_at: "2026-12-30T01:39:58Z"
---

# T-643-judge-body-sections-with-the-stored-line-breaks Judge body sections with the stored line breaks

## Description

Found by T-633. `task author` and the reviewed import check the headings of a body with LF and CRLF as
line breaks, but the stored task is also read with a lone CR as one. A body with `Body.\r## Other`, or
with a closed fence after a lone CR that hides a heading, is accepted. The next `task author` on that
task then refuses it. No loop failure is known.

Outcome: a body that Taskrail accepts can be authored again.

## Acceptance

- A heading after a lone CR is judged as in the stored task, or a lone CR is refused with its line.
- Closed LF and CRLF bodies are accepted as before.

## Verification Notes

- Real CLI: author each form twice, and import each form once.

## Implementation Notes
