//go:build runtimeperf

package auth

import "testing"

var dummyHashBenchmarkSink string

// BenchmarkDummyHashInitialization isolates the removed startup hash. It does
// not measure complete backend startup or login latency.
func BenchmarkDummyHashInitialization(b *testing.B) {
	b.Run("baseline-hash", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			hash, err := HashPassword("kandev-timing-equalizer")
			if err != nil {
				b.Fatal(err)
			}
			dummyHashBenchmarkSink = hash
		}
	})
	b.Run("precomputed", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			dummyHashBenchmarkSink = dummyPasswordHash
		}
	})
}
