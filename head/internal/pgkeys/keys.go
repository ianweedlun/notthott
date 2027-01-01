// Package pgkeys holds pure, dependency-free constants shared between
// PG sidecar producers and runtime surfaces, so runtime code never
// imports sidecar packages (which may pull offline SQLite ingest).
package pgkeys

// BuildDiffOriginKey is the fixed sidecar origin for the 71542 vs 71619 build pair.
const BuildDiffOriginKey = "build-diff-71542-vs-71619"
