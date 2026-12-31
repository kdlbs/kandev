//go:build darwin

package lifecycle

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const guestUtilityArgument = "--kandev-test-guest-utility"

// Test-owned commands provide the Linux guest operations before flag parsing.
func init() {
	if len(os.Args) < 3 || os.Args[1] != guestUtilityArgument {
		return
	}
	if err := runGuestUtility(os.Args[2], os.Args[3:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func linuxGuestTestPath(t *testing.T, path string) string {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, utility := range []string{"stat", "sha256sum", "mv"} {
		script := "#!/bin/sh\nexec " + shellQuote(bin) + " " + guestUtilityArgument + " " + utility + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(dir, utility), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir + string(os.PathListSeparator) + path
}

func runGuestUtility(utility string, args []string) error {
	switch utility {
	case "stat":
		return guestStat(args)
	case "sha256sum":
		return guestChecksum(args)
	case "mv":
		if len(args) == 4 && args[0] == "-fT" && args[1] == "--" {
			return os.Rename(args[2], args[3])
		}
		if len(args) == 3 && args[0] == "-f" {
			return os.Rename(args[1], args[2])
		}
	}
	return fmt.Errorf("unsupported guest fixture command %q %q", utility, args)
}

func guestStat(args []string) error {
	if len(args) != 3 || args[0] != "-c" {
		return fmt.Errorf("unsupported guest stat arguments: %q", args)
	}
	info, err := os.Lstat(args[2])
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("guest fixture ownership unavailable")
	}
	switch args[1] {
	case "%a":
		fmt.Printf("%o\n", stat.Mode&0o7777)
	case "%u":
		fmt.Println(stat.Uid)
	default:
		return fmt.Errorf("unsupported guest stat format: %q", args[1])
	}
	return nil
}

func guestFileChecksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func guestChecksum(args []string) error {
	if len(args) == 2 && args[0] == "--" {
		digest, err := guestFileChecksum(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("%s  %s\n", digest, args[1])
		return nil
	}
	if len(args) != 2 || args[0] != "--check" || args[1] != "--status" {
		return fmt.Errorf("unsupported guest checksum arguments: %q", args)
	}
	scanner := bufio.NewScanner(os.Stdin)
	checked := false
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) < 67 || line[64:66] != "  " {
			return fmt.Errorf("invalid guest checksum record")
		}
		digest, err := guestFileChecksum(line[66:])
		if err != nil {
			return err
		}
		if !strings.EqualFold(digest, line[:64]) {
			return fmt.Errorf("guest checksum mismatch")
		}
		checked = true
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !checked {
		return fmt.Errorf("guest checksum input is empty")
	}
	return nil
}
