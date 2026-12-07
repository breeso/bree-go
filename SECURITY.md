# Security

bree-go runs rules with Bree's engine, linked into your program: each evaluation runs in a sandbox with no files, network, clock or randomness, under step, memory and time limits ([The runtime](https://github.com/breeso/bree/blob/main/docs/runtime.md)). A way for a rule to escape the sandbox, exceed its limits, or crash the Go program is a security issue, and so is anything in the Go side (`Open`, `Decide`, `Evaluate`, bree-gen, the Laravel Go package) or the C interface it calls that a caller could abuse, such as memory unsafety across cgo.

## Reporting a vulnerability

Report it privately through [GitHub's private vulnerability reporting](https://github.com/breeso/bree-go/security/advisories/new) (the **Report a vulnerability** button on the Security tab). Include the rule, the input, the Go code that calls it, and what happened. Please do not open a public issue.

If the problem is in the engine rather than in bree-go, report it to [breeso/bree](https://github.com/breeso/bree/security/advisories/new) instead; if you are not sure, either is fine, and it will reach the right place.

You will get a reply within a week. Once a fix is released, the advisory is published with credit to you, unless you prefer otherwise.

## Supported versions

bree-go is at 0.1. Fixes go into the latest commit on `main` and the next release, together with the matching version of the engine.
