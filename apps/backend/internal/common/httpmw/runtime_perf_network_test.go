//go:build runtimeperf && (darwin || linux)

package httpmw

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type gzipPerfConn struct {
	net.Conn
	bytesPerSecond int64
}

func (c *gzipPerfConn) Read(buffer []byte) (int, error) {
	n, err := c.Conn.Read(buffer)
	if c.bytesPerSecond > 0 && n > 0 {
		time.Sleep(time.Duration(int64(time.Second) * int64(n) / c.bytesPerSecond))
	}
	return n, err
}

type gzipPerfSample struct {
	nsPerOp, cpuPerOp, bytesPerOp, allocsPerOp, wireBytesPerOp float64
	writers, gcCycles, calls                                   int
}

func gzipPerfCPU() (float64, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	return float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6, nil
}

func gzipPerfPool(t *testing.T, level int) *atomic.Int64 {
	t.Helper()
	previous, existed := gzipPools.Load(level)
	created := &atomic.Int64{}
	gzipPools.Store(level, &sync.Pool{New: func() any {
		created.Add(1)
		writer, err := gzip.NewWriterLevel(io.Discard, level)
		if err != nil {
			panic(err)
		}
		return writer
	}})
	t.Cleanup(func() {
		if existed {
			gzipPools.Store(level, previous)
		} else {
			gzipPools.Delete(level)
		}
	})
	return created
}

func gzipPerfPayload(t *testing.T, count int) []byte {
	t.Helper()
	generator := rand.New(rand.NewSource(42))
	rows := make([]map[string]interface{}, 0, count)
	for i := 0; i < count; i++ {
		rows = append(rows, map[string]interface{}{"id": fmt.Sprintf("%016x", generator.Uint64()),
			"name": fmt.Sprintf("task-%d", i), "state": "WAITING_FOR_INPUT", "description": "A representative task response"})
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func gzipPerfRequest(ctx context.Context, client *http.Client, url string, payload []byte, level string) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("X-Benchmark-Level", level)
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	wire, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, err
	}
	body := wire
	if response.Header.Get("Content-Encoding") == "gzip" {
		reader, err := gzip.NewReader(bytes.NewReader(wire))
		if err != nil {
			return 0, err
		}
		body, err = io.ReadAll(reader)
		closeErr := reader.Close()
		if err != nil {
			return 0, err
		}
		if closeErr != nil {
			return 0, closeErr
		}
	} else if len(payload) >= defaultGzipMinBytes {
		return 0, fmt.Errorf("large response was not compressed")
	}
	if response.StatusCode != http.StatusOK || !bytes.Equal(body, payload) {
		return 0, fmt.Errorf("response failed round-trip validation")
	}
	return len(wire), nil
}

func gzipPerfMeasure(t *testing.T, ctx context.Context, client *http.Client, url string, payload []byte, level string, created *atomic.Int64) gzipPerfSample {
	t.Helper()
	if _, err := gzipPerfRequest(ctx, client, url, payload, level); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpuStart, err := gzipPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	writers := created.Load()
	started := time.Now()
	calls, wireBytes := 0, 0
	for time.Since(started) < time.Second && ctx.Err() == nil {
		count, err := gzipPerfRequest(ctx, client, url, payload, level)
		if err != nil {
			t.Fatal(err)
		}
		wireBytes += count
		calls++
	}
	elapsed := time.Since(started)
	cpuEnd, err := gzipPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if ctx.Err() != nil || elapsed > 3*time.Second || calls < 10 {
		t.Fatalf("inconclusive gzip measurement: calls=%d elapsed=%v deadline=%v", calls, elapsed, ctx.Err())
	}
	count := float64(calls)
	return gzipPerfSample{float64(elapsed.Nanoseconds()) / count, (cpuEnd - cpuStart) / count,
		float64(after.TotalAlloc-before.TotalAlloc) / count, float64(after.Mallocs-before.Mallocs) / count,
		float64(wireBytes) / count, int(created.Load() - writers), int(after.NumGC - before.NumGC), calls}
}

func gzipPerfClient(rate int64) *http.Client {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	transport := &http.Transport{DisableCompression: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		connection, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &gzipPerfConn{Conn: connection, bytesPerSecond: rate}, nil
	}}
	return &http.Client{Transport: transport, Timeout: 2 * time.Second}
}

// TestRuntimeSpeedComparison04 is discovery only; it does not change compression.
func TestRuntimeSpeedComparison04(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	created := map[string]*atomic.Int64{"default": gzipPerfPool(t, gzip.DefaultCompression), "speed": gzipPerfPool(t, gzip.BestSpeed)}
	for _, size := range []int{8, 512} {
		payload := gzipPerfPayload(t, size)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			level := gzip.DefaultCompression
			if r.Header.Get("X-Benchmark-Level") == "speed" {
				level = gzip.BestSpeed
			}
			ServeHTTPWithGzip(w, r, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(payload)
			}, WithLevel(level))
		}))
		for _, cell := range []struct {
			name string
			rate int64
		}{{"local", 0}, {"limited-10mbps", 1_250_000}} {
			t.Run(fmt.Sprintf("rows-%d/%s", size, cell.name), func(t *testing.T) {
				client := gzipPerfClient(cell.rate)
				t.Cleanup(client.CloseIdleConnections)
				var deltas []float64
				for pair := 0; pair < 5; pair++ {
					var samples [2]gzipPerfSample
					for step := 0; step < 2; step++ {
						variant := step
						if pair%2 == 1 {
							variant = 1 - step
						}
						level := []string{"default", "speed"}[variant]
						samples[variant] = gzipPerfMeasure(t, ctx, client, server.URL, payload, level, created[level])
					}
					deltas = append(deltas, samples[1].nsPerOp/samples[0].nsPerOp-1)
					t.Logf("pair=%d default=%+v best-speed=%+v", pair, samples[0], samples[1])
				}
				sort.Float64s(deltas)
				t.Logf("best-speed elapsed median delta=%+.2f%% range=%+.2f%%..%+.2f%%; discovery only", 100*deltas[2], 100*deltas[0], 100*deltas[4])
			})
		}
		server.Close()
	}
}
