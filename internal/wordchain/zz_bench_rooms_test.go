package wordchain

import (
	"fmt"
	"math/rand"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phuc16/wordchain-bot/internal/dictionary"
)

// X6 room-scale benchmark, written 2026-11-06 for the CV evidence work.
// Test/benchmark-only; no production file is modified.
//
// Drives the per-channel game manager at increasing room counts with every room served by
// its own goroutine, and reports:
//   clients | n | errors | p50 | p90 | p95 | p99 | p99.9 | max | ops/s
// plus goroutine count and resident heap before/after, so a leak is visible.

func benchDicts(t testing.TB) (*dictionary.Dictionary, *dictionary.Dictionary) {
	t.Helper()
	vi, err := dictionary.Load("../../data/words_vi.txt")
	if err != nil {
		t.Fatal(err)
	}
	en, err := dictionary.Load("../../data/words_en.txt")
	if err != nil {
		t.Fatal(err)
	}
	return vi, en
}

func p(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	r := (q / 100) * float64(len(sorted)-1)
	lo, hi := int(r), int(r)+1
	if hi >= len(sorted) {
		return sorted[lo]
	}
	return sorted[lo] + (sorted[hi]-sorted[lo])*(r-float64(lo))
}

func row(t testing.TB, rooms, n, errs int, samples []float64, wall time.Duration) {
	s := append([]float64(nil), samples...)
	sort.Float64s(s)
	t.Logf("| %d | %d | %d | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.0f |",
		rooms, n, errs, p(s, 50), p(s, 90), p(s, 95), p(s, 99), p(s, 99.9),
		s[len(s)-1], float64(n)/wall.Seconds())
}

func TestBenchRoomsAtScale(t *testing.T) {
	vi, en := benchDicts(t)

	t.Logf("### Wordchain manager — N concurrent rooms, one goroutine per room, 20 submits each")
	t.Logf("| rooms | n | rejected | p50 (ms) | p90 | p95 | p99 | p99.9 | max | ops/s |")
	t.Logf("|---|---|---|---|---|---|---|---|---|---|")

	for _, rooms := range []int{100, 1000, 10000, 50000} {
		runtime.GC()
		var m0 runtime.MemStats
		runtime.ReadMemStats(&m0)
		g0 := runtime.NumGoroutine()

		mgr := NewManager(vi, en, rand.New(rand.NewSource(1)), 5)
		for i := 0; i < rooms; i++ {
			if _, err := mgr.StartGame(fmt.Sprintf("ch-%d", i), LanguageVI); err != nil {
				t.Fatalf("StartGame(%d): %v", i, err)
			}
		}

		gAfterStart := runtime.NumGoroutine()

		const perRoom = 20
		samples := make([]float64, 0, rooms*perRoom)
		var mu sync.Mutex
		var rejected int64
		var wg sync.WaitGroup
		start := time.Now()
		for i := 0; i < rooms; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ch := fmt.Sprintf("ch-%d", i)
				local := make([]float64, 0, perRoom)
				for j := 0; j < perRoom; j++ {
					s := time.Now()
					res, _, err := mgr.Submit(ch, fmt.Sprintf("u-%d", j%3), "khong co tu nay")
					local = append(local, float64(time.Since(s).Nanoseconds())/1e6)
					if err != nil || !res.Accepted {
						atomic.AddInt64(&rejected, 1)
					}
				}
				mu.Lock()
				samples = append(samples, local...)
				mu.Unlock()
			}(i)
		}
		wg.Wait()
		wall := time.Since(start)

		runtime.GC()
		var m1 runtime.MemStats
		runtime.ReadMemStats(&m1)
		gAfterWork := runtime.NumGoroutine()

		row(t, rooms, rooms*perRoom, int(rejected), samples, wall)
		t.Logf("  rooms=%d goroutines before=%d after StartGame=%d after work=%d (delta %d) · "+
			"HeapInuse %.2f -> %.2f MiB (delta %.2f MiB, %.0f B per room)",
			rooms, g0, gAfterStart, gAfterWork, gAfterWork-g0,
			float64(m0.HeapInuse)/(1<<20), float64(m1.HeapInuse)/(1<<20),
			float64(int64(m1.HeapInuse)-int64(m0.HeapInuse))/(1<<20),
			float64(int64(m1.HeapInuse)-int64(m0.HeapInuse))/float64(rooms))

		if gAfterWork > g0+2 {
			t.Errorf("rooms=%d leaked goroutines: %d -> %d", rooms, g0, gAfterWork)
		}
	}
}

// A single room hammered by many concurrent players is the contention case: one mutex,
// many writers.
func TestBenchOneRoomManyPlayers(t *testing.T) {
	vi, en := benchDicts(t)

	t.Logf("### Wordchain manager — ONE room, N concurrent players (single-mutex contention)")
	t.Logf("| players | n | rejected | p50 (ms) | p90 | p95 | p99 | p99.9 | max | ops/s |")
	t.Logf("|---|---|---|---|---|---|---|---|---|---|")

	for _, players := range []int{1, 8, 64, 256, 1024, 4096} {
		mgr := NewManager(vi, en, rand.New(rand.NewSource(1)), 5)
		if _, err := mgr.StartGame("hot", LanguageVI); err != nil {
			t.Fatal(err)
		}
		const perPlayer = 50
		samples := make([]float64, 0, players*perPlayer)
		var mu sync.Mutex
		var rejected int64
		var wg sync.WaitGroup
		start := time.Now()
		for pl := 0; pl < players; pl++ {
			wg.Add(1)
			go func(pl int) {
				defer wg.Done()
				local := make([]float64, 0, perPlayer)
				for j := 0; j < perPlayer; j++ {
					s := time.Now()
					res, _, err := mgr.Submit("hot", fmt.Sprintf("p-%d", pl), "khong co tu nay")
					local = append(local, float64(time.Since(s).Nanoseconds())/1e6)
					if err != nil || !res.Accepted {
						atomic.AddInt64(&rejected, 1)
					}
				}
				mu.Lock()
				samples = append(samples, local...)
				mu.Unlock()
			}(pl)
		}
		wg.Wait()
		row(t, players, players*perPlayer, int(rejected), samples, time.Since(start))
	}
}

func TestBenchStartStopDoesNotLeak(t *testing.T) {
	vi, en := benchDicts(t)
	mgr := NewManager(vi, en, rand.New(rand.NewSource(1)), 5)

	runtime.GC()
	g0 := runtime.NumGoroutine()
	var m0 runtime.MemStats
	runtime.ReadMemStats(&m0)

	const cycles = 20000
	for i := 0; i < cycles; i++ {
		ch := fmt.Sprintf("cycle-%d", i%100)
		if _, err := mgr.StartGame(ch, LanguageVI); err != nil {
			t.Fatalf("StartGame: %v", err)
		}
		if _, err := mgr.StopGame(ch); err != nil {
			t.Fatalf("StopGame: %v", err)
		}
	}

	runtime.GC()
	g1 := runtime.NumGoroutine()
	var m1 runtime.MemStats
	runtime.ReadMemStats(&m1)

	t.Logf("%d start/stop cycles over 100 channels: goroutines %d -> %d (delta %d), "+
		"HeapInuse %.2f -> %.2f MiB (delta %.3f MiB)",
		cycles, g0, g1, g1-g0,
		float64(m0.HeapInuse)/(1<<20), float64(m1.HeapInuse)/(1<<20),
		float64(int64(m1.HeapInuse)-int64(m0.HeapInuse))/(1<<20))

	if g1 > g0+2 {
		t.Errorf("goroutine leak across %d start/stop cycles: %d -> %d", cycles, g0, g1)
	}
}
