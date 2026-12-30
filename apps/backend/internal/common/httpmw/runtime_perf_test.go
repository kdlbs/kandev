//go:build runtimeperf

package httpmw

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// BenchmarkGzipDiscovery is a local CPU/allocation probe, not the integrated
// network and foreground non-inferiority protocol.
func BenchmarkGzipDiscovery(b *testing.B) {
	previous, existed := gzipPools.Load(gzip.DefaultCompression)
	var created atomic.Int64
	pool := &sync.Pool{New: func() any {
		created.Add(1)
		writer, err := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		if err != nil {
			panic(err)
		}
		return writer
	}}
	gzipPools.Store(gzip.DefaultCompression, pool)
	b.Cleanup(func() {
		if existed {
			gzipPools.Store(gzip.DefaultCompression, previous)
		} else {
			gzipPools.Delete(gzip.DefaultCompression)
		}
	})
	for _, count := range []int{32, 4096} {
		payload := []byte(fmt.Sprintf(`{"items":[%s"end"]}`, strings.Repeat(`"item-123456",`, count)))
		for _, encoding := range []string{"identity", "gzip"} {
			b.Run(fmt.Sprintf("%d/%s", len(payload), encoding), func(b *testing.B) {
				request := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
				request.Header.Set("Accept-Encoding", encoding)
				handler := func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(payload)
				}
				validateGzipDiscoveryResponse(b, request, handler, payload, encoding)
				start := created.Load()
				var wireBytes int
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					response := httptest.NewRecorder()
					ServeHTTPWithGzip(response, request, handler)
					wireBytes += response.Body.Len()
				}
				b.StopTimer()
				b.ReportMetric(float64(wireBytes)/float64(b.N), "wire-B/op")
				b.ReportMetric(float64(created.Load()-start)/float64(b.N), "writers/op")
			})
		}
	}
}

func validateGzipDiscoveryResponse(b *testing.B, request *http.Request, handler http.HandlerFunc, payload []byte, encoding string) {
	b.Helper()
	response := httptest.NewRecorder()
	ServeHTTPWithGzip(response, request, handler)
	body := response.Body.Bytes()
	if response.Header().Get("Content-Encoding") == "gzip" {
		reader, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			b.Fatal(err)
		}
		body, err = io.ReadAll(reader)
		if err != nil {
			b.Fatal(err)
		}
		if err := reader.Close(); err != nil {
			b.Fatal(err)
		}
	} else if encoding == "gzip" && len(payload) >= defaultGzipMinBytes {
		b.Fatal("large gzip fixture was not compressed")
	}
	if !bytes.Equal(body, payload) {
		b.Fatal("response did not round-trip")
	}
}
