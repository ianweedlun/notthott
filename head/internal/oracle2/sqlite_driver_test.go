package oracle2

// The sqlite driver was previously registered for this package by the blank
// import in loader.go, which offline LoadFromSQLite required. That importer
// moved to internal/pipeline/oracle, so package tests that open sqlite
// (diff store fixtures) register the driver here instead. Test files are
// outside pgguard's runtime scan roots.
import _ "modernc.org/sqlite"
