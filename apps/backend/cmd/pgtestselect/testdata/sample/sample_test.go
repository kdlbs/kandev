package sample

import (
	"os"
	"testing"

	"github.com/kandev/kandev/cmd/pgtestselect/testdata/sample/helper"
)

func open() string { return os.Getenv("KANDEV_TEST_POSTGRES_DSN") }

var engines = []func() string{open}

type fixture struct{}

func (fixture) connect() string { return helper.DSN() }

func TestDirect(t *testing.T)       { t.Log(os.Getenv("KANDEV_TEST_POSTGRES_DSN")) }
func TestLocalHelper(t *testing.T)  { t.Log(open()) }
func TestTable(t *testing.T)        { t.Log(engines[0]()) }
func TestMethod(t *testing.T)       { t.Log(fixture{}.connect()) }
func TestOtherPackage(t *testing.T) { t.Log(helper.DSN()) }
func FuzzHelper(f *testing.F)       { f.Log(open()) }
func TestPostgresByName(*testing.T) {}
func TestUnrelated(t *testing.T)    { t.Log(os.Getenv("HOME")) }
