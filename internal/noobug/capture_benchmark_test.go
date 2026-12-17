package noobug

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkCaptureLifecyclePhases(b *testing.B) {
	store, err := OpenStore(filepath.Join(b.TempDir(), "benchmark.sqlite3"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	totals := map[string]int64{}
	command := commandOK()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		code, err := CaptureCommand(store, command, CaptureOptions{
			Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
			phaseObserver: func(name string, elapsed time.Duration) { totals[name] += elapsed.Nanoseconds() },
		})
		if err != nil {
			b.Fatal(err)
		}
		if code != 0 {
			b.Fatalf("benchmark child exit=%d", code)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(storeOpenTime(b.TempDir()))/1e6, "sqlite_open_ms/sample")
	for name, total := range totals {
		b.ReportMetric(float64(total)/float64(b.N)/1e6, name+"_ms/op")
	}
}

func storeOpenTime(path string) time.Duration {
	started := time.Now()
	store, err := OpenStore(filepath.Join(path, "open-timing.sqlite3"))
	if err != nil {
		return 0
	}
	_ = store.Close()
	return time.Since(started)
}
