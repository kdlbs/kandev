//go:build !unix && !windows

package main

import "os"

// Fail closed where the filesystem cannot establish a single link.
func singleLink(*os.File, os.FileInfo) bool { return false }
