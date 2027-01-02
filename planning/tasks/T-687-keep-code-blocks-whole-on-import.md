---
id: T-687-keep-code-blocks-whole-on-import
title: Keep code blocks whole on import
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-02T09:27:55Z"
---

# T-687-keep-code-blocks-whole-on-import Keep code blocks whole on import

## Description

Bug, reproduced at cd7fa48 with the real CLI. `import <file> --to spec` reads a `#` comment inside a fenced
code block as a heading. A block with the line `# install the tools` is split into two sections: the first
keeps the opening fence, and the second gets the comment as its heading and the closing fence. The command
reports success. The source file stays as it was.

Outcome: the structural preview never splits a fenced code block.

## Acceptance

- A `#` line inside a backtick or tilde fence stays in the body of its section, for every import target.
- Headings outside fences give the same draft as before.

## Verification Notes

- Real CLI: import a note with a shell block that holds a comment, and compare the block byte for byte.

## Implementation Notes
