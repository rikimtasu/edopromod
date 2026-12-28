package data

import "testing"

func TestHostMasterRuleFlagsAliases(t *testing.T) {
	for _, pair := range [][2]string{
		{"MR1", "Master Rule 1"},
		{"MR2", "Master Rule 2"},
		{"MR3", "Master Rule 3"},
		{"MR4", "Master Rule 4"},
		{"MR5", "Master Rule 5"},
	} {
		f1, forb1 := HostMasterRuleFlags(pair[0])
		f2, forb2 := HostMasterRuleFlags(pair[1])
		if f1 != f2 || forb1 != forb2 {
			t.Fatalf("HostMasterRuleFlags(%q)=(0x%x,0x%x) != (%q)=(0x%x,0x%x)", pair[0], f1, forb1, pair[1], f2, forb2)
		}
	}
}

func TestBuildQuickMatchHostPresetRetroRuleFlags(t *testing.T) {
	mr5Flags, _ := HostMasterRuleFlags("MR5")

	for _, fmtName := range []string{MatchFormatGOAT, MatchFormatEdison} {
		preset := BuildQuickMatchHostPreset(MatchmakingRequest{
			Format: fmtName,
			Mode:   MatchModeBo3,
		}, nil)
		if preset.CustomFlags == mr5Flags {
			t.Fatalf("%s preset erroneously received MR5 flags (0x%x)", fmtName, preset.CustomFlags)
		}
		if preset.ForbiddenTypes == 0 {
			t.Fatalf("%s preset must forbid post-MR1 card types (Xyz/Pendulum/Link), got ForbiddenTypes=0", fmtName)
		}
		if preset.ForbiddenTypes&(TypeXyz|TypePendulum|TypeLink) != (TypeXyz | TypePendulum | TypeLink) {
			t.Fatalf("%s preset ForbiddenTypes=0x%x missing Xyz/Pendulum/Link", fmtName, preset.ForbiddenTypes)
		}
	}
}
