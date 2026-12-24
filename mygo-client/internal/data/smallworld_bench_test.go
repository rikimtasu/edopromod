package data

import "testing"

func BenchmarkSolveSmallWorldBridges(b *testing.B) {
	db := buildBenchCardDB(14000)
	d := &Deck{
		Name: "BenchSmallWorld",
		Main: make([]uint32, 0, 40),
	}
	// Populate a 40-card deck from the first 14 distinct cards (3x each up to 40).
	for i := 0; i < 14 && len(d.Main) < 40; i++ {
		id := db.Sorted[i*100].ID
		for k := 0; k < 3 && len(d.Main) < 40; k++ {
			d.Main = append(d.Main, id)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SolveSmallWorldBridges(d, db, nil, nil)
	}
}
