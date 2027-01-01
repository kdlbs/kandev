package sample_test

import (
	"testing"

	"github.com/kandev/kandev/cmd/pgtestselect/testdata/sample/helper"
)

func TestExternalPackage(t *testing.T) { t.Log(helper.DSN()) }
