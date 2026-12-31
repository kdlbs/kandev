package tscompiler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxInputBytes  = 256 << 10
	maxOutputBytes = 256 << 10
	maxLogBytes    = 64 << 10
	outputDir      = "out"
	sourceTSX      = ".tsx"
)

var (
	// ErrTimeout means the compiler ran past its deadline.
	ErrTimeout = errors.New("the plugin check took too long")
	// ErrResourceLimit means input, output or memory went past its limit.
	ErrResourceLimit = errors.New("the plugin check used too much memory or output")
	// ErrInput means the caller passed files the runner will not write.
	ErrInput = errors.New("invalid compiler input")

	inputName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(\.d)?\.tsx?$`)
)

// Result is one compiler run. Output is empty unless OK.
type Result struct {
	OK bool
	// Log is the compiler's plain diagnostic text, with paths relative to the
	// run directory ("view.tsx(2,12): error TS2322: ...").
	Log string
	// Output holds emitted JavaScript by file name.
	Output map[string][]byte
}

// Compile type-checks and emits the given files. Arguments are fixed, the run
// happens in a fresh private directory with an empty environment, references
// and imports are never resolved, and nothing is emitted on any error. The
// emitted code is read back, never executed.
func (m *Manager) Compile(ctx context.Context, files map[string][]byte) (Result, error) {
	names, err := checkInput(files)
	if err != nil {
		return Result{}, err
	}
	binary, err := m.Ensure(ctx)
	if err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "kandev-plugin-check-*")
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0o600); err != nil {
			return Result{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	log, ok, err := m.run(ctx, binary, dir, names)
	if err != nil {
		return Result{}, err
	}
	result := Result{OK: ok, Log: log}
	if !ok {
		return result, nil
	}
	result.Output, err = readOutput(filepath.Join(dir, outputDir))
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func checkInput(files map[string][]byte) ([]string, error) {
	total := 0
	names := make([]string, 0, len(files))
	for name, content := range files {
		if !inputName.MatchString(name) {
			return nil, ErrInput
		}
		total += len(content)
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, ErrInput
	}
	if total > maxInputBytes {
		return nil, ErrResourceLimit
	}
	sort.Strings(names)
	return names, nil
}

func compilerArgs(names []string) []string {
	args := []string{
		"--ignoreConfig",
		"--strict",
		"--target", "es2022",
		"--module", "esnext",
		"--lib", "es2022",
		"--types", "",
		"--jsx", "react",
		"--noResolve",
		"--noEmitOnError",
		"--removeComments",
		"--singleThreaded",
		"--pretty", "false",
		"--newLine", "lf",
		"--rootDir", ".",
		"--outDir", outputDir,
	}
	for _, name := range names {
		// "./" keeps a name from ever being read as an option or response file.
		if strings.HasSuffix(name, sourceTSX) || strings.HasSuffix(name, ".ts") {
			args = append(args, "./"+name)
		}
	}
	return args
}

// compilerEnv is built from scratch so no server secret reaches the child.
func (m *Manager) compilerEnv(dir string) []string {
	env := []string{
		"HOME=" + dir,
		"TMPDIR=" + dir,
		"GOMAXPROCS=2",
		"GOMEMLIMIT=" + strconv.FormatInt(m.options.MemoryLimit, 10),
	}
	if runtime.GOOS == platformWindows {
		env = append(env, "SystemRoot="+os.Getenv("SystemRoot"), "TEMP="+dir, "TMP="+dir)
	}
	return env
}

func (m *Manager) run(ctx context.Context, binary, dir string, names []string) (string, bool, error) {
	runCtx, cancel := context.WithTimeout(ctx, m.options.RunTimeout)
	defer cancel()
	absolute, err := filepath.Abs(binary)
	if err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	cmd := exec.CommandContext(runCtx, absolute, compilerArgs(names)...)
	cmd.Dir = dir
	cmd.Env = m.compilerEnv(dir)
	cmd.WaitDelay = time.Second
	log := &cappedBuffer{limit: maxLogBytes}
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	done := make(chan struct{})
	exceeded := watchMemory(cmd.Process, m.options.MemoryLimit, done)
	waitErr := cmd.Wait()
	close(done)
	switch {
	case <-exceeded:
		return "", false, ErrResourceLimit
	case ctx.Err() != nil:
		return "", false, ctx.Err()
	case runCtx.Err() != nil:
		return "", false, ErrTimeout
	}
	text := strings.ReplaceAll(log.String(), dir+string(filepath.Separator), "")
	var exit *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exit) {
		return "", false, fmt.Errorf("%w: %w", ErrUnavailable, waitErr)
	}
	return text, waitErr == nil, nil
}

// watchMemory kills the compiler when its resident size passes the limit. It
// reads /proc and therefore only acts on Linux; elsewhere the run is bounded by
// GOMEMLIMIT and the deadline. The returned channel reports true on a kill and
// is closed once the watch ends.
func watchMemory(process *os.Process, limit int64, done <-chan struct{}) <-chan bool {
	exceeded := make(chan bool, 1)
	if runtime.GOOS != "linux" {
		close(exceeded)
		return exceeded
	}
	go func() {
		defer close(exceeded)
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		statm := "/proc/" + strconv.Itoa(process.Pid) + "/statm"
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
			}
			data, err := os.ReadFile(statm)
			if err != nil {
				continue
			}
			fields := bytes.Fields(data)
			if len(fields) < 2 {
				continue
			}
			pages, err := strconv.ParseInt(string(fields[1]), 10, 64)
			if err == nil && pages*int64(os.Getpagesize()) > limit {
				exceeded <- true
				_ = process.Kill()
				return
			}
		}
	}()
	return exceeded
}

// readOutput loads emitted .js files. Anything else in the directory is an
// error, and links are never followed.
func readOutput(dir string) (map[string][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: compiler emitted nothing", ErrUnavailable)
	}
	output := map[string][]byte{}
	total := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".js" {
			return nil, fmt.Errorf("%w: unexpected compiler output", ErrUnavailable)
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		content, err := io.ReadAll(io.LimitReader(file, maxOutputBytes+1))
		_ = file.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		total += len(content)
		if total > maxOutputBytes {
			return nil, ErrResourceLimit
		}
		output[entry.Name()] = content
	}
	return output, nil
}

// cappedBuffer keeps the first limit bytes and drops the rest.
type cappedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
