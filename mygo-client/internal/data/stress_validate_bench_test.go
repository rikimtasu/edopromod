package data

import "testing"

func BenchmarkRunBatchHandtrapStressTest(b *testing.B) {
	db := buildBenchDNACardDB(14000, 400)
	d := &Deck{Name: "StressBench"}
	// 40-card deck built from ~14 unique cards
	for i := 0; i < 13; i++ {
		id := db.Sorted[i].ID
		d.Main = append(d.Main, id, id, id)
	}
	d.Main = append(d.Main, db.Sorted[13].ID)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep := RunBatchHandtrapStressTest(d, db, 5000, false, 42)
		if rep.Trials != 5000 {
			b.Fatal("unexpected trials")
		}
	}
}

func BenchmarkValidateDeck(b *testing.B) {
	db := buildBenchDNACardDB(14000, 400)
	d := &Deck{Name: "ValBench"}
	for i := 0; i < 13; i++ {
		id := db.Sorted[i].ID
		d.Main = append(d.Main, id, id, id)
	}
	d.Main = append(d.Main, db.Sorted[13].ID)
	bl := &Banlist{Name: "Test", Limits: map[uint32]int{db.Sorted[0].ID: 1}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := ValidateDeck(d, db, bl)
		if v == nil {
			b.Fatal("expected non-nil validation")
		}
	}
}
