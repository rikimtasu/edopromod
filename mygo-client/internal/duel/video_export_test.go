package duel

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBuildEncoderCommands(t *testing.T) {
	// x264 MP4
	x264Args := BuildFFmpegArgs(VideoExportOptions{
		Container: ContainerMP4,
		Codec:     CodecX264,
		Quality:   QualityBalanced,
	}, "out.mp4")
	joined := strings.Join(x264Args, " ")
	if !strings.Contains(joined, "-c:v libx264") || !strings.Contains(joined, "+faststart") {
		t.Fatalf("unexpected x264 args: %s", joined)
	}

	// HEVC MP4 (must include hvc1 tag for Apple/browser compatibility)
	hevcArgs := BuildFFmpegArgs(VideoExportOptions{
		Container: ContainerMP4,
		Codec:     CodecHEVC,
		Quality:   QualityHigh,
	}, "out_hevc.mp4")
	joinedHevc := strings.Join(hevcArgs, " ")
	if !strings.Contains(joinedHevc, "-c:v libx265") || !strings.Contains(joinedHevc, "-tag:v hvc1") {
		t.Fatalf("unexpected HEVC MP4 args: %s", joinedHevc)
	}

	// SVT-AV1-Essential native CLI args
	svtArgs := BuildSVTAV1EssentialArgs(VideoExportOptions{
		Container: ContainerMKV,
		Codec:     CodecSVTAV1Essential,
		Quality:   QualityHigh,
	}, "tmp.ivf")
	joinedSVT := strings.Join(svtArgs, " ")
	for _, want := range []string{"-i stdin", "-b tmp.ivf", "--speed slow", "--quality high", "--auto-tiling 1", "--enable-dlf 2"} {
		if !strings.Contains(joinedSVT, want) {
			t.Fatalf("missing %q in SVT-AV1-Essential args: %s", want, joinedSVT)
		}
	}

	// Stock SVT-AV1 v3.x CLI args must NOT include Essential-only flags.
	stockArgs := BuildSVTAV1StockArgs(VideoExportOptions{
		Container: ContainerMP4,
		Codec:     CodecSVTAV1Essential,
		Quality:   QualityBalanced,
	}, "tmp.ivf")
	joinedStock := strings.Join(stockArgs, " ")
	for _, want := range []string{"-i stdin", "-b tmp.ivf", "--preset 6", "--crf 32", "--enable-qm 1", "--enable-variance-boost 1"} {
		if !strings.Contains(joinedStock, want) {
			t.Fatalf("missing %q in stock SVT-AV1 args: %s", want, joinedStock)
		}
	}
	for _, forbidden := range []string{"--speed", "--quality", "--auto-tiling", "--enable-dlf"} {
		if strings.Contains(joinedStock, forbidden) {
			t.Fatalf("unexpected Essential-only flag %q in stock SVT-AV1 args: %s", forbidden, joinedStock)
		}
	}
	if !isSVTAV1EssentialHelp("  --speed   Encoder speed\n  --auto-tiling  Auto tiling") {
		t.Fatal("expected Essential help output to be detected")
	}
	if isSVTAV1EssentialHelp("  --preset  Encoder preset\n  --crf  Constant Rate Factor\n  --enable-dlf [0-1]") {
		t.Fatal("expected stock SVT-AV1 help output NOT to be misclassified as Essential")
	}

	// Mux MKV
	muxArgs := BuildFFmpegMuxArgs("tmp.ivf", ContainerMKV, "out.mkv")
	joinedMux := strings.Join(muxArgs, " ")
	if !strings.Contains(joinedMux, "-c:v copy") || strings.Contains(joinedMux, "+faststart") {
		t.Fatalf("unexpected MKV mux args: %s", joinedMux)
	}
}

func TestRenderDuelFrameAndY4MEncoding(t *testing.T) {
	st := NewDuelState(nil, "Test Replay", "Yugi", "Kaiba", 8000)
	st.Turn = 3
	st.Phase = PhaseBattle
	st.LP = [2]int{6400, 3200}
	st.MZone[0][2] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 2, Pos: PosFaceUpAttack, ATK: 3000, DEF: 2500}
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: 89631139, Con: 0, Name: "Blue-Eyes White Dragon", Solving: true}}
	st.AddLogEvent(LogTurn, 0, 0, "Turn 3 · Yugi")
	st.AddLogEvent(LogSummon, 0, 89631139, "Yugi Special Summoned Blue-Eyes White Dragon")

	w, h := 640, 360
	frame := RenderDuelFrame(st, "", map[uint32]*image.RGBA{}, w, h)
	if frame.Bounds().Dx() != w || frame.Bounds().Dy() != h {
		t.Fatalf("unexpected frame size: %v", frame.Bounds())
	}

	var hdr bytes.Buffer
	if err := WriteY4MHeader(&hdr, w, h, 30); err != nil {
		t.Fatalf("WriteY4MHeader failed: %v", err)
	}
	if !strings.HasPrefix(hdr.String(), "YUV4MPEG2 W640 H360 F30:1") {
		t.Fatalf("unexpected Y4M header: %q", hdr.String())
	}

	yBuf := make([]byte, w*h)
	uBuf := make([]byte, (w/2)*(h/2))
	vBuf := make([]byte, (w/2)*(h/2))
	RGBAtoYUV420p(frame, yBuf, uBuf, vBuf)

	// Verify frame is non-blank (contains gold/ink HUD pixels with elevated luma)
	nonDark := 0
	for _, yv := range yBuf {
		if yv > 80 {
			nonDark++
		}
	}
	if nonDark < 100 {
		t.Fatalf("expected visible HUD/board pixels, got only %d bright pixels", nonDark)
	}
}

func TestVideoExportWebPArtAndHiddenCmd(t *testing.T) {
	// 1. configureHiddenCmd must hide console windows on Windows.
	cmd := exec.Command("ffmpeg", "-version")
	configureHiddenCmd(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || (cmd.SysProcAttr.CreationFlags&winCreateNoWindow) == 0 {
		t.Fatalf("expected configureHiddenCmd to set HideWindow and CREATE_NO_WINDOW, got %+v", cmd.SysProcAttr)
	}

	// 2. loadCachedArt must decode .webp art in pics/ocg/ and respect ArtStyle (OCG vs TCG).
	root := t.TempDir()
	ocgDir := filepath.Join(root, "pics", "ocg")
	tcgDir := filepath.Join(root, "pics")
	if err := os.MkdirAll(ocgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Minimal 1x1 lossless WebP (bright red/magenta-ish pixel) for OCG art.
	minimalWebP, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ocgDir, "69272449.webp"), minimalWebP, 0o644); err != nil {
		t.Fatal(err)
	}
	// Distinct green 4x4 PNG for TCG art.
	tcgImg := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			tcgImg.Set(x, y, color.RGBA{0, 220, 40, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, tcgImg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tcgDir, "69272449.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	ocgArt := loadCachedArt(root, nil, 69272449, data.ArtStyleOCG, map[uint32]*image.RGBA{})
	if ocgArt == nil {
		t.Fatal("expected OCG .webp card art to decode via loadCachedArt, got nil")
	}
	tcgArt := loadCachedArt(root, nil, 69272449, data.ArtStyleTCG, map[uint32]*image.RGBA{})
	if tcgArt == nil {
		t.Fatal("expected TCG .png card art to decode via loadCachedArt, got nil")
	}
	if got := tcgArt.RGBAAt(0, 0); got.G < 200 {
		t.Fatalf("expected TCG art style to load green PNG, got %+v", got)
	}

	// Verify RenderDuelFrameWithStyle actually paints card art into Monster and Field Spell slots.
	st := NewDuelState(nil, "WebP Test", "P1", "P2", 8000)
	st.Turn = 1
	st.MZone[0][2] = &FieldCard{Code: 69272449, Con: 0, Loc: LocMZone, Seq: 2, Pos: PosFaceUpAttack, ATK: 1200}
	st.SZone[0][5] = &FieldCard{Code: 69272449, Con: 0, Loc: LocSZone, Seq: 5, Pos: PosFaceUp}
	frame := RenderDuelFrameWithStyle(st, root, nil, data.ArtStyleTCG, map[uint32]*image.RGBA{}, 1280, 720)
	greenPixels := 0
	for i := 0; i < len(frame.Pix); i += 4 {
		if frame.Pix[i] < 30 && frame.Pix[i+1] > 180 && frame.Pix[i+2] < 80 {
			greenPixels++
		}
	}
	if greenPixels < 1000 {
		t.Fatalf("expected rendered frame to contain card art pixels from Monster + Field slots, got only %d", greenPixels)
	}
}

func TestLiveVideoExportSmoke(t *testing.T) {
	replayPath := os.Getenv("EDOPROMOD_LIVE_VIDEO_REPLAY")
	root := os.Getenv("EDOPROMOD_LIVE_VIDEO_ROOT")
	outPath := os.Getenv("EDOPROMOD_LIVE_VIDEO_OUT")
	if replayPath == "" || root == "" || outPath == "" {
		t.Skip("set EDOPROMOD_LIVE_VIDEO_REPLAY/ROOT/OUT for live video export smoke test")
	}
	db, _ := data.LoadCardDB(root)
	enc := DetectVideoEncoders(root)
	t.Logf("Encoders: ffmpeg=%q svt=%q essential=%v", enc.FFmpegPath, enc.SVTAV1EssentialPath, enc.SVTAV1IsEssential)
	codec := CodecX264
	if enc.HasSVTAV1Essential {
		codec = CodecSVTAV1Essential
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := VideoExportOptions{
		ReplayPath: replayPath,
		OutputPath: outPath,
		Container:  ContainerMP4,
		Codec:      codec,
		Width:      1280,
		Height:     720,
		FPS:        30,
		Quality:    QualityFast,
		ArtStyle:   data.ArtStyleOCG,
		OnProgress: func(done, total int, msg string) {
			if done == 0 || done == total || done%60 == 0 {
				t.Logf("[%d/%d] %s", done, total, msg)
			}
		},
	}
	res, err := ExportReplayToVideo(context.Background(), root, db, opts)
	if err != nil {
		t.Fatalf("ExportReplayToVideo failed: %v", err)
	}
	st, err := os.Stat(res)
	if err != nil || st.Size() < 10000 {
		t.Fatalf("output video missing or too small: path=%q stat=%v err=%v", res, st, err)
	}
	t.Logf("Exported %s (%d bytes)", res, st.Size())
}
