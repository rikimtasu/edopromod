package data

import (
	"os"
	"testing"
)

// Include the readiness report shown with the editor's generated deck.
func BenchmarkAutoBuildPreview(b *testing.B) {
	root := os.Getenv("EDOPROMOD_TEST_BUILD_ROOT")
	if root == "" {
		b.Skip("requires local database")
	}
	db, err := LoadCardDB(root)
	if err != nil {
		b.Fatal(err)
	}
	name, _ := PickBanlistForMatchFormat(db, MatchFormatOCG)
	bl := db.FindBanlist(name)
	for _, query := range []string{"Exosister", "Odd-Eyes", "Blue-Eyes + Dark Magician"} {
		b.Run(query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d, report := AutoBuildArchetypeNativeWithOCGMeta(query, db, bl, 40, 15, false)
				if d == nil || len(d.Main) != 40 {
					b.Fatal(report)
				}
				BuildReadiness(d, db)
			}
		})
	}
}

func BenchmarkCompleteDeckNative(b *testing.B) {
	db := buildBenchDNACardDB(14000, 400)
	// Seed a partial Blue-Eyes deck (setcode 1)
	var seed []uint32
	for _, c := range db.Sorted {
		if c.Setcode == 1 && !c.IsExtra() {
			seed = append(seed, c.ID, c.ID)
			if len(seed) >= 10 {
				break
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d := &Deck{
			Name: "Partial",
			Main: append([]uint32(nil), seed...),
		}
		added, _ := CompleteDeckNative(d, db, nil, 40, false)
		if added == 0 {
			b.Fatal("expected cards added")
		}
	}
}

func BenchmarkAutoBuildArchetypeNative(b *testing.B) {
	db := buildBenchDNACardDB(14000, 400)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, _ := AutoBuildArchetypeNative("Blue-Eyes", db, nil, 40, 15, false)
		if d == nil || len(d.Main) == 0 {
			b.Fatal("expected non-empty archetype deck")
		}
	}
}
