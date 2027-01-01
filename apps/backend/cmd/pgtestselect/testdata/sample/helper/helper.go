// Package helper reads the database string on behalf of its callers.
package helper

import "os"

const env = "KANDEV_TEST_POSTGRES_" + "DSN"

// DSN returns the configured test database.
func DSN() string { return os.Getenv(env) }
