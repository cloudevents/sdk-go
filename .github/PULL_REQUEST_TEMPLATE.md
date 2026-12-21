<!--
Keep each section short. A reviewer should understand the change from this page without reading the diff first.
For a typo or doc-only fix, "Why" is enough: delete the other sections.
Agents: otherwise fill every section except the optional "Where to look", writing "none" rather than deleting one. Describe the approach rather than pasting the commands you ran.
-->

**Issue:** Fixes # <!-- "Fixes #123" closes the issue on merge; write "Part of #123" if more PRs follow. Typo and doc fixes can write "none". -->

## Why
<!-- 1–3 sentences: the problem, and what this PR does about it. -->

## Behaviour change
<!-- What SDK users see differently after merge: exported API, wire format (headers, encoding), validation, errors, defaults. Not a list of files. -->
- Before:
- After:

## Compatibility
- **Modules changed:** <!-- e.g. `v2`, `protocol/kafka_sarama/v2` -->
- **Public API:** <!-- none / additive / breaking. A breaking change links the issue where it was discussed. -->
- **Unintended / risk:** <!-- what else could change: other protocols or callers, existing users relying on old behaviour, performance. "None known" is an answer; leaving it blank is not. -->

## Spec
<!-- The CloudEvents spec or protocol binding section this change follows, with a link (e.g. HTTP binding, section 3.1.3.2). "none" if the change does not touch spec behaviour. -->

## Testing
<!-- How we know this works, today and after the next change. The approach, not commands; CI results are already on the PR. -->
- **Tests that guard it:** <!-- which tests fail if this behaviour breaks, and at what level: unit, integration (which broker), conformance. -->
- **Checked by hand:** <!-- only what tests cannot cover, e.g. a run against a real broker or service. "none" is fine. -->
- **Not verified:** <!-- the gaps; this is where reviewers spend their time. Link a follow-up issue if you will close a gap later. -->

## Deferred
<!-- Work this PR deliberately leaves for later. Link a follow-up issue for each item where one exists, so the promise is tracked. "none" if nothing is deferred. -->
- #

## Where to look
<!-- Optional: the 1–3 files or functions where the real logic lives, so the reviewer starts there. -->

## Checklist
- [ ] Every commit is signed off (`git commit -s`) for the [DCO](https://developercertificate.org/)
- [ ] `gofmt -s` passes, and `golangci-lint run` passes for changes in `v2/`
- [ ] New Go and shell files carry the license header from `hack/boilerplate/`
- [ ] Docs and samples are updated if the public API changed
- [ ] AI tools helped write this PR <!-- optional disclosure; you remain responsible for the code you sign off -->
