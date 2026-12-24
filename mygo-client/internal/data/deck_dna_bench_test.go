package data

import (
	"fmt"
	"testing"
)

func buildBenchDNACardDB(nCards, nArchetypes int) *CardDB {
	db := buildBenchCardDB(nCards)
	db.Setnames = make(map[uint16]string, nArchetypes)
	for i := 1; i <= nArchetypes; i++ {
		sc := uint16(i)
		if i == 1 {
			db.Setnames[sc] = "Blue-Eyes"
		} else {
			db.Setnames[sc] = fmt.Sprintf("Archetype_%03d", i)
		}
	}
	for i, c := range db.Sorted {
		sc := uint16((i % nArchetypes) + 1)
		c.Setcode = uint64(sc)
	}
	db.BuildSearchIndex()
	return db
}

func BenchmarkAutoBuildWildHybridNative(b *testing.B) {
	db := buildBenchDNACardDB(14000, 400)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, _ := AutoBuildWildHybridNative("Blue-Eyes", nil, db, nil, 40, 15, false, ConstraintNone, i%8)
		if d == nil {
			b.Fatal("expected non-nil hybrid deck")
		}
	}
}
