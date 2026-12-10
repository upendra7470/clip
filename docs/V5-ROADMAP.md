# Desktop updates after v5.0

These branches are stacked in version order. They do not change the Go CLI's version or publish a release automatically.

## v5.0.1 — polish and release preparation

Separate text tools from the block title so controls no longer compete for the same row. Run desktop bundle checks on pull requests and all editor tests in the packaging workflow. Linux CI uses Xvfb for graphical tests; Windows and macOS run document/export tests and bundle smoke checks.

Release gate: test a real local model, inspect representative scans and the UI on supported platforms, and inspect generated bundles before publishing. No live cloud account or model is assumed available in CI.
