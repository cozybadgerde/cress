# Stage complete output and guard directory ownership

Status: accepted.

Date: 2026-10-16.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

Amended on 2026-12-12: preview retention changed from reclaiming verified
orphans to manual cleanup after interrupted previews.

## Context

Cress must remove stale generated files without installing incomplete
generated results, destroying previous successful output after a
generation error, or deleting unrelated data.

Here, publication means replacing local generated output, not deploying a
site to a host.

Publication can fail or be interrupted. Concurrent builds and temporary
previews add ownership and recovery concerns that cannot safely depend on
directory names or guessed process liveness.

Considered complete staged replacement versus incremental tracking of manual
additions; verified ownership versus treating the output path as disposable;
verified recovery versus manual-only recovery or guaranteed atomic visibility;
OS-managed locking versus waiting writers or process-liveness checks; and
automatic reclamation of preview orphans versus manual cleanup.

## Decision

Stage a complete result and replace wholly generated output. This removes
stale files without mixing old and new content. Validation, rendering, and
copying failures leave previous output untouched. Manual additions to
recognized output are discarded; public inputs belong in the source project.

Verify Cress ownership before replacing nonempty output. An expected path
name does not make its contents disposable.

Allow new or empty output destinations, but refuse unrecognized nonempty
directories, symlinks, and non-directory targets without modifying them.
Ownership evidence must not expose secrets or collide with user output.
Do not silently adopt unrelated output.

Use verified recovery to retain a safe path to usable output after interrupted
publication. Restore previous output where possible; if restoration fails,
preserve recoverable content and evidence and report both failures. Ambiguous
ownership or state stops with actionable guidance, never guessed promotion
or deletion.

Cleanup failure after confirmed publication leaves valid new output in
place and reports an explicit unsuccessful outcome. Do not roll back a
confirmed publication merely to hide cleanup errors.

Replacement may interrupt readers. Atomic visibility and survival of power
loss are not guaranteed.

Use OS-managed advisory locking for exclusive mutation and recovery per site,
including previews and path aliases. This avoids stale process-liveness
guesses. Explicit builds and preview startup fail fast on contention.
Established previews retain blocked automatic rebuilds and retry without
another edit or restart, so every session can catch up to current source.
Report contention and pending retries without claiming success. Other
failures do not qualify for contention retries.

Read-only preview serving does not hold writer ownership for its lifetime.
PID files and process age are not proof of writer ownership.
Distributed locking and protection from manual edits are not promised.

Each preview owns private temporary output, separate from deployable output
and other sessions. Use the complete generation pipeline and output
protections, preserving the session's target and draft choice. Drafts and
preview artifacts never leak into normal builds; preview recovery never
replaces deployable output.

Preview binds to loopback but does not authenticate local clients. It is
intended for trusted single-user machines; isolation between users on shared
hosts is out of scope. Loopback is a host-network boundary, not a
per-user authorization boundary. Revisit this decision before supporting
shared-host or remote preview use.

After a recoverable failure, keep serving verified output and watching for
edits. This may be restored previous output or confirmed new output after
cleanup failure; report either rebuild as unsuccessful. Without verified
usable output, stop serving and exit unsuccessfully, preserving recovery
evidence and reporting actionable guidance.

Changes during rebuilding must not create competing writers for one session
or bypass output protection. Incremental rendering is not required.

Require manual cleanup after interrupted previews. Reclaiming orphans needed
a registry, identity records, and lifetime locks only for crash cleanup;
operating systems already clear temporary storage.

Create each session in a fresh private temporary directory and show its path
at startup. Remove it on orderly shutdown. Keep it when it holds output that
no longer verifies, and report its path. Cress never deletes another
session's directory.

Report cleanup failures.

## Consequences

- Good, because generation errors preserve previous successful output.
- Good, because complete replacement removes stale files.
- Good, because explicit ownership protects unrelated data.
- Good, because verified recovery avoids guessed destructive actions.
- Good, because active previews and their draft modes remain isolated.
- Bad, because staging and recovery need additional storage and state.
- Bad, because manual additions to generated output are discarded.
- Bad, because readers may observe a publication interruption.
- Bad, because interrupted previews leave files until the maintainer or the
  operating system removes them.
