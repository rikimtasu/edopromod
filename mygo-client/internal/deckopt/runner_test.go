package deckopt

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"edopromod/mygo-client/internal/data"
)

// Use the test binary as a local stand-in for the optional deckopt.exe. The
// real runner still has to pass the correct filenames and read the result.
func TestMain(m *testing.M) {
	switch os.Getenv("EDOPROMOD_TEST_DECKOPT_CHILD") {
	case "copy":
		arg := func(key string) string {
			if i := slices.Index(os.Args, key); i >= 0 && i+1 < len(os.Args) {
				return os.Args[i+1]
			}
			return ""
		}
		raw, err := os.ReadFile(arg("-deck"))
		if err != nil || os.WriteFile(arg("-out"), raw, 0o600) != nil {
			os.Exit(1)
		}
	case "no-output":
		return
	default:
		os.Exit(m.Run())
	}
}

func testRunner(t *testing.T, mode string) *Runner {
	t.Helper()
	t.Setenv("EDOPROMOD_TEST_DECKOPT_CHILD", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	scriptDir := filepath.Join(root, "profiles", "ygopro", "script")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptDir, "constant.lua"), []byte("TYPE_MONSTER = 0x1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Runner{Root: root, DeckOptExe: exe}
}

func TestOptimizeIsolatesRequestFiles(t *testing.T) {
	r := testRunner(t, "copy")
	previous := filepath.Join(r.Root, "config", "deckopt_tmp", "input.ydk")
	if err := data.SaveDeck(&data.Deck{Main: []uint32{42}, Path: previous}); err != nil {
		t.Fatal(err)
	}
	deck := &data.Deck{Name: "Original", Path: "original.ydk", Main: []uint32{13, 57}}
	res := r.Run(t.Context(), Request{Action: ActionOptimize, InputDeck: deck})
	if !res.Success || res.OutputDeck == nil || !slices.Equal(res.OutputDeck.Main, deck.Main) {
		t.Fatalf("wrong deck returned: %+v", res)
	}
	if got, err := data.LoadDeck(previous); err != nil || !slices.Equal(got.Main, []uint32{42}) {
		t.Errorf("overwrote another request's input: %+v, %v", got, err)
	}
	if res.OutputDeck.Path != "" || deck.Path != "original.ydk" {
		t.Error("temporary paths must not become save targets")
	}
}

func TestRunnerRejectsMissingInputOrOutput(t *testing.T) {
	r := testRunner(t, "no-output")
	for _, action := range []Action{ActionAnalyze, ActionOptimize, ActionAutoBuildFromDeck, ActionAutoBuild, ActionBrew} {
		res := r.Run(t.Context(), Request{Action: action})
		if res.Success || res.OutputDeck != nil || res.Report == "" {
			t.Errorf("%s reported success or omitted the error for missing deck: %+v", action, res)
		}
	}
}
