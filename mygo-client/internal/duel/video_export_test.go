package duel

import (
	"bytes"
	"image"
	"strings"
	"testing"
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
