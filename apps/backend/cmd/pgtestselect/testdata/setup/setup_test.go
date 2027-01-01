package setup

import (
	"os"
	"testing"
)

var dsn string

func TestMain(m *testing.M) {
	dsn = os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	os.Exit(m.Run())
}

func TestUsesSharedSetup(t *testing.T) { t.Log(dsn) }
func TestNeverNamesIt(t *testing.T)    { t.Log("runs after the same setup") }
