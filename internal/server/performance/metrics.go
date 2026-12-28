// Package performance records aggregate ingestion statistics without retaining
// log contents or client identifiers.
package performance

import (
	"sort"
	"time"
)

const Interval = 10 * time.Second

// Inclusive upper bounds in microseconds. Persisted buckets have a fixed
// order; changing them requires a migration. The last bucket holds overflow.
var bounds = [...]int64{
	1000, 2000, 5000, 10000, 20000, 30000, 50000, 75000,
	100000, 150000, 200000, 250000, 300000, 400000, 500000, 600000,
	750000, 900000, 1000000, 1250000, 1500000, 1750000, 2000000,
	2250000, 2500000, 3000000, 4000000, 5000000, 7500000, 10000000,
	15000000, 30000000, 60000000, 120000000, 300000000,
}

type Stats struct {
	Inserted, Batches, BatchRows, WriteUS, Failures int64
	Latency                                         [len(bounds) + 1]int64
	MaxLatencyUS                                    int64
}

func (s *Stats) Insert(age time.Duration) {
	s.Inserted++
	if age < 0 { // Broker clock ahead of the server.
		return
	}
	us := age.Microseconds()
	s.Latency[sort.Search(len(bounds), func(i int) bool { return us <= bounds[i] })]++
	s.MaxLatencyUS = max(s.MaxLatencyUS, us)
}

func (s *Stats) add(other *Stats) {
	s.Inserted += other.Inserted
	s.Batches += other.Batches
	s.BatchRows += other.BatchRows
	s.WriteUS += other.WriteUS
	s.Failures += other.Failures
	s.MaxLatencyUS = max(s.MaxLatencyUS, other.MaxLatencyUS)
	for i, n := range other.Latency {
		s.Latency[i] += n
	}
}

// Percentile returns a nearest-rank upper estimate in milliseconds.
func (s *Stats) Percentile(p int) (float64, bool) {
	var n int64
	for _, count := range s.Latency {
		n += count
	}
	if n == 0 {
		return 0, false
	}
	rank := (int64(p)*n + 99) / 100
	for i, count := range s.Latency {
		rank -= count
		if rank <= 0 && i < len(bounds) {
			return float64(min(bounds[i], s.MaxLatencyUS)) / 1000, true
		}
	}
	return float64(s.MaxLatencyUS) / 1000, true
}
