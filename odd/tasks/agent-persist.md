# Agent result persistence

Objective: keep what the guest agent produced for a real project, without ever letting it modify the original.
Status: approved 2026-12-28, not started.
Depends on accepted Delivery 1A.

## Specs

- S1: `./boot/agent --project DIR` behaves as today while the session runs: the guest works on a copy of `DIR`.
- S2: On exit the resulting project is left as a copy in a separate host directory, outside `DIR` and the checkout, together with its diff against what was staged. The launcher prints both paths.
- S3: The user reviews and applies. The agent, the launcher and the guest never modify `DIR`.

## Open risks

- The guest is untrusted, and so is everything copied back. Copying must not follow links, must not write or read outside the output directory, and must not execute anything from it (including while building the diff, e.g. through Git hooks, attributes or external diff drivers). Special files, hostile names, file modes and unbounded size need handling; the diff may carry terminal escapes.
- `boot/agent` and `boot/relay` are protected, so the change needs the user's gate review and a `gate-approved` move; the same holds for any other protected path it touches.

## Acceptance

- After a session that edits, adds and deletes files, the output directory holds the guest's result and a diff that lists all three; `DIR` is byte-identical to before.
- A guest that leaves links, special files or names meant to escape cannot cause a read or write outside the output directory, and nothing from the result is executed.
- A second run does not silently overwrite an earlier result; a session that ends by timeout or error either leaves a result or says that it did not.
- `./boot/check` passes after the user moves `gate-approved`.
