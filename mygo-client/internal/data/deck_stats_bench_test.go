package data

import "testing"

func BenchmarkMultivariateComboProb(b *testing.B) {
	counts := map[CardRole]int{
		RoleStarter:      12,
		RoleExtender:     9,
		RoleHandtrap:     12,
		RoleBoardbreaker: 3,
		RoleGarnet:       2,
	}
	constraints := []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
		{Role: RoleExtender, Min: 1, Max: -1},
		{Role: RoleGarnet, Min: 0, Max: 0},
	}
	var sink float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += MultivariateComboProb(40, counts, 5, constraints)
		sink += MultivariateComboProb(40, counts, 6, constraints)
	}
	_ = sink
}

func BenchmarkComputeMultivariateReport(b *testing.B) {
	db := buildBenchCardDB(200)
	d := &Deck{Name: "BenchStats", Main: make([]uint32, 0, 40)}
	for i := 0; i < 14 && len(d.Main) < 40; i++ {
		id := db.Sorted[i].ID
		for k := 0; k < 3 && len(d.Main) < 40; k++ {
			d.Main = append(d.Main, id)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeMultivariateReport(d, db, nil)
	}
}

func BenchmarkFoldChineseQuery_ASCII(b *testing.B) {
	const sample = "Blue-Eyes White Dragon This legendary dragon is a powerful engine of destruction. Virtually invincible, very few have faced this awesome creature and lived to tell the tale."
	var sink string
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = FoldChineseQuery(sample)
	}
	_ = sink
}
