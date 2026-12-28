package duel

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	_ "golang.org/x/image/webp"
)

// VideoContainer selects the output container format.
type VideoContainer string

const (
	ContainerMP4 VideoContainer = "mp4"
	ContainerMKV VideoContainer = "mkv"
)

// VideoCodec selects the video encoder backend.
type VideoCodec string

const (
	CodecX264            VideoCodec = "x264"
	CodecHEVC            VideoCodec = "hevc"
	CodecSVTAV1Essential VideoCodec = "svt-av1-essential"
)

// VideoQuality selects the speed/quality trade-off preset.
type VideoQuality string

const (
	QualityFast     VideoQuality = "fast"
	QualityBalanced VideoQuality = "balanced"
	QualityHigh     VideoQuality = "high"
)

// VideoExportOptions configures native replay-to-video export.
type VideoExportOptions struct {
	ReplayPath      string
	OutputPath      string
	Container       VideoContainer
	Codec           VideoCodec
	Width           int
	Height          int
	FPS             int
	Quality         VideoQuality
	ArtStyle        data.CardArtStyle
	SecondsPerEvent float64
	OnProgress      func(doneFrames, totalFrames int, stage string)
}

// EncoderInfo reports discovered external encoder binaries on PATH or under <root>/tools/.
type EncoderInfo struct {
	FFmpegPath          string
	SVTAV1EssentialPath string
	HasFFmpeg           bool
	HasSVTAV1Essential  bool
	SVTAV1IsEssential   bool // true when SvtAv1EncApp supports SVT-AV1-Essential flags (--speed, --auto-tiling)
}

// isSVTAV1EssentialHelp reports whether `SvtAv1EncApp --help` output belongs to the
// SVT-AV1-Essential fork (which uses --speed, --quality, --auto-tiling, --enable-dlf 2)
// rather than stock SVT-AV1 (which uses --preset, --crf, --enable-dlf 0|1).
func isSVTAV1EssentialHelp(helpText string) bool {
	return strings.Contains(helpText, "--speed") && strings.Contains(helpText, "--auto-tiling")
}

type svtProbeCacheEntry struct {
	modUnix int64
	size    int64
	isEss   bool
}

type detectEncCacheEntry struct {
	info      EncoderInfo
	checkedAt time.Time
}

var (
	videoEncCacheMu sync.Mutex
	svtProbeCache   = map[string]svtProbeCacheEntry{}
	detectEncCache  = map[string]detectEncCacheEntry{}
)

func probeSVTAV1Essential(binPath string) bool {
	if binPath == "" {
		return false
	}
	var modUnix, size int64
	if st, err := os.Stat(binPath); err == nil {
		modUnix = st.ModTime().UnixNano()
		size = st.Size()
		videoEncCacheMu.Lock()
		if ce, ok := svtProbeCache[binPath]; ok && ce.modUnix == modUnix && ce.size == size {
			videoEncCacheMu.Unlock()
			return ce.isEss
		}
		videoEncCacheMu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, "--help")
	configureHiddenCmd(cmd)
	out, _ := cmd.CombinedOutput()
	isEss := isSVTAV1EssentialHelp(string(out))

	if size > 0 {
		videoEncCacheMu.Lock()
		svtProbeCache[binPath] = svtProbeCacheEntry{modUnix: modUnix, size: size, isEss: isEss}
		videoEncCacheMu.Unlock()
	}
	return isEss
}

// DetectVideoEncoders searches <root>/tools/, <root>/, and system PATH for ffmpeg and SvtAv1EncApp (SVT-AV1 / SVT-AV1-Essential).
// Results are cached per root for 15 seconds so UI re-renders never repeatedly spawn probe subprocesses.
func DetectVideoEncoders(root string) EncoderInfo {
	videoEncCacheMu.Lock()
	if ce, ok := detectEncCache[root]; ok && time.Since(ce.checkedAt) < 15*time.Second {
		videoEncCacheMu.Unlock()
		return ce.info
	}
	videoEncCacheMu.Unlock()

	var info EncoderInfo
	ffmpegNames := []string{"ffmpeg"}
	svtNames := []string{"svt-av1-essential", "SvtAv1EncApp"}
	if runtime.GOOS == "windows" {
		ffmpegNames = []string{"ffmpeg.exe", "ffmpeg"}
		svtNames = []string{"svt-av1-essential.exe", "SvtAv1EncApp.exe", "SvtAv1EncApp"}
	}

	findBin := func(names []string) string {
		if root != "" {
			searchDirs := []string{
				filepath.Join(root, "tools"),
				filepath.Join(root, "tools", "svt-av1-essential"),
				root,
			}
			for _, dir := range searchDirs {
				for _, n := range names {
					cand := filepath.Join(dir, n)
					if st, err := os.Stat(cand); err == nil && !st.IsDir() {
						return cand
					}
				}
			}
		}
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil && p != "" {
				return p
			}
		}
		return ""
	}

	info.FFmpegPath = findBin(ffmpegNames)
	info.HasFFmpeg = info.FFmpegPath != ""
	info.SVTAV1EssentialPath = findBin(svtNames)
	info.HasSVTAV1Essential = info.SVTAV1EssentialPath != ""
	if info.HasSVTAV1Essential {
		info.SVTAV1IsEssential = probeSVTAV1Essential(info.SVTAV1EssentialPath)
	}

	videoEncCacheMu.Lock()
	detectEncCache[root] = detectEncCacheEntry{info: info, checkedAt: time.Now()}
	videoEncCacheMu.Unlock()
	return info
}

func (o *VideoExportOptions) normalize(root string) {
	if o.Container != ContainerMKV {
		o.Container = ContainerMP4
	}
	if o.Codec != CodecHEVC && o.Codec != CodecSVTAV1Essential {
		o.Codec = CodecX264
	}
	if o.Width <= 0 {
		o.Width = 1280
	}
	if o.Height <= 0 {
		o.Height = 720
	}
	// YUV420p requires even width and height.
	o.Width &^= 1
	o.Height &^= 1
	if o.Width < 320 {
		o.Width = 320
	}
	if o.Height < 240 {
		o.Height = 240
	}
	if o.FPS <= 0 {
		o.FPS = 30
	}
	if o.Quality == "" {
		o.Quality = QualityBalanced
	}
	if o.SecondsPerEvent <= 0 {
		o.SecondsPerEvent = 0.45
	}
	if o.OutputPath == "" {
		base := strings.TrimSuffix(filepath.Base(o.ReplayPath), filepath.Ext(o.ReplayPath))
		if base == "" {
			base = "replay"
		}
		codecTag := string(o.Codec)
		outDir := filepath.Join(ReplayDir(root), "videos")
		o.OutputPath = filepath.Join(outDir, fmt.Sprintf("%s_%s.%s", base, codecTag, o.Container))
	}
}

// BuildSVTAV1EssentialArgs returns CLI arguments for SVT-AV1-Essential (SvtAv1EncApp) reading Y4M from stdin.
// SVT-AV1-Essential defaults to 10-bit HBD and converts 8-bit Y4M stdin internally on the fly.
func BuildSVTAV1EssentialArgs(opts VideoExportOptions, ivfPath string) []string {
	speed := "medium"
	quality := "medium"
	switch opts.Quality {
	case QualityFast:
		speed = "faster"
		quality = "low"
	case QualityHigh:
		speed = "slow"
		quality = "high"
	}
	return []string{
		"-i", "stdin",
		"-b", ivfPath,
		"--speed", speed,
		"--quality", quality,
		"--auto-tiling", "1",
		"--enable-dlf", "2",
		"--enable-qm", "1",
		"--enable-variance-boost", "1",
	}
}

// BuildSVTAV1StockArgs returns CLI arguments for stock upstream SVT-AV1 (SvtAv1EncApp v2.x/v3.x)
// reading Y4M from stdin (without SVT-AV1-Essential-only flags like --speed, --quality, --auto-tiling, --enable-dlf 2).
func BuildSVTAV1StockArgs(opts VideoExportOptions, ivfPath string) []string {
	preset := "6"
	crf := "32"
	switch opts.Quality {
	case QualityFast:
		preset = "8"
		crf = "36"
	case QualityHigh:
		preset = "4"
		crf = "26"
	}
	return []string{
		"-i", "stdin",
		"-b", ivfPath,
		"--preset", preset,
		"--crf", crf,
		"--enable-qm", "1",
		"--enable-variance-boost", "1",
	}
}

// BuildFFmpegArgs returns ffmpeg CLI arguments for encoding Y4M stdin to x264, HEVC, or libsvtav1 fallback.
func BuildFFmpegArgs(opts VideoExportOptions, outputPath string) []string {
	args := []string{
		"-y",
		"-loglevel", "error",
		"-f", "yuv4mpegpipe",
		"-i", "-",
	}

	switch opts.Codec {
	case CodecHEVC:
		preset, crf := "medium", "24"
		if opts.Quality == QualityFast {
			preset, crf = "veryfast", "27"
		} else if opts.Quality == QualityHigh {
			preset, crf = "slow", "20"
		}
		args = append(args, "-c:v", "libx265", "-pix_fmt", "yuv420p", "-preset", preset, "-crf", crf)
		if opts.Container == ContainerMP4 {
			args = append(args, "-tag:v", "hvc1")
		}
	case CodecSVTAV1Essential:
		// Fallback to ffmpeg's libsvtav1 when standalone SvtAv1EncApp is not installed.
		preset, crf := "6", "32"
		if opts.Quality == QualityFast {
			preset, crf = "8", "36"
		} else if opts.Quality == QualityHigh {
			preset, crf = "4", "26"
		}
		args = append(args, "-c:v", "libsvtav1", "-pix_fmt", "yuv420p10le", "-preset", preset, "-crf", crf)
	default: // CodecX264
		preset, crf := "medium", "20"
		if opts.Quality == QualityFast {
			preset, crf = "veryfast", "23"
		} else if opts.Quality == QualityHigh {
			preset, crf = "slow", "17"
		}
		args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", preset, "-crf", crf)
	}

	if opts.Container == ContainerMP4 {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, outputPath)
	return args
}

// BuildFFmpegMuxArgs returns ffmpeg CLI arguments to remux an AV1 IVF bitstream into MP4 or MKV losslessly.
func BuildFFmpegMuxArgs(ivfPath string, container VideoContainer, outputPath string) []string {
	args := []string{
		"-y",
		"-loglevel", "error",
		"-i", ivfPath,
		"-c:v", "copy",
	}
	if container == ContainerMP4 {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, outputPath)
	return args
}

// WriteY4MHeader writes a standard YUV4MPEG2 header for progressive 4:2:0 video.
func WriteY4MHeader(w io.Writer, width, height, fps int) error {
	_, err := fmt.Fprintf(w, "YUV4MPEG2 W%d H%d F%d:1 Ip A1:1 C420mpeg2\n", width, height, fps)
	return err
}

// RGBAtoYUV420p converts an RGBA image to planar YUV420p (BT.709 limited range) into pre-allocated buffers.
func RGBAtoYUV420p(img *image.RGBA, yBuf, uBuf, vBuf []byte) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := img.Pix
	stride := img.Stride

	for y := 0; y < h; y++ {
		row := y * stride
		yRow := y * w
		for x := 0; x < w; x++ {
			off := row + x*4
			r := int(pix[off])
			g := int(pix[off+1])
			bl := int(pix[off+2])
			// BT.709 Y = 16 + (47*R + 157*G + 16*B) / 256
			yv := 16 + ((47*r + 157*g + 16*bl + 128) >> 8)
			yBuf[yRow+x] = clampByte(yv)
		}
	}

	cw := w / 2
	ch := h / 2
	for cy := 0; cy < ch; cy++ {
		r0 := (cy * 2) * stride
		r1 := (cy*2 + 1) * stride
		cRow := cy * cw
		for cx := 0; cx < cw; cx++ {
			x0 := cx * 2 * 4
			x1 := x0 + 4
			r := (int(pix[r0+x0]) + int(pix[r0+x1]) + int(pix[r1+x0]) + int(pix[r1+x1]) + 2) >> 2
			g := (int(pix[r0+x0+1]) + int(pix[r0+x1+1]) + int(pix[r1+x0+1]) + int(pix[r1+x1+1]) + 2) >> 2
			bl := (int(pix[r0+x0+2]) + int(pix[r0+x1+2]) + int(pix[r1+x0+2]) + int(pix[r1+x1+2]) + 2) >> 2
			// BT.709 U/V
			u := 128 + ((-26*r - 87*g + 112*bl + 128) >> 8)
			v := 128 + ((112*r - 102*g - 10*bl + 128) >> 8)
			uBuf[cRow+cx] = clampByte(u)
			vBuf[cRow+cx] = clampByte(v)
		}
	}
}

func clampByte(v int) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}

// ExportReplayToVideo renders a .yrpX or .yrp replay natively to MP4/MKV using x264, HEVC, or SVT-AV1-Essential.
func ExportReplayToVideo(ctx context.Context, root string, db *data.CardDB, opts VideoExportOptions) (string, error) {
	opts.normalize(root)
	enc := DetectVideoEncoders(root)
	if !enc.HasFFmpeg {
		return "", fmt.Errorf("ffmpeg not found on PATH or in tools/; install ffmpeg to export %s videos", strings.ToUpper(string(opts.Container)))
	}

	rf, err := LoadReplay(opts.ReplayPath)
	if err != nil {
		return "", fmt.Errorf("load replay: %w", err)
	}
	if rf.IsYRP1 && len(rf.Packets) == 0 && len(rf.Decks) >= 2 {
		pkts, turns, simErr := simulateYRP1(root, db, rf)
		if simErr != nil {
			return "", fmt.Errorf("simulate legacy .yrp replay: %w", simErr)
		}
		rf.Packets = pkts
		rf.TurnCount = turns
	}
	if len(rf.Packets) == 0 {
		return "", fmt.Errorf("replay contains no playable duel packets")
	}

	if err := os.MkdirAll(filepath.Dir(opts.OutputPath), 0o755); err != nil {
		return "", err
	}

	p0, p1 := "Player 1", "Player 2"
	if len(rf.Players) >= 1 && rf.Players[0] != "" {
		p0 = rf.Players[0]
	}
	if len(rf.Players) >= 2 && rf.Players[1] != "" {
		p1 = rf.Players[1]
	}

	// Pre-calculate keyframe event indices & frame holds so progress bar is accurate.
	type frameStep struct {
		pktIdx int
		hold   int
	}
	baseHold := int(float64(opts.FPS) * opts.SecondsPerEvent)
	if baseHold < 2 {
		baseHold = 2
	}
	var steps []frameStep
	totalFrames := 0
	for i, pkt := range rf.Packets {
		hold := 0
		switch pkt.Type {
		case MsgNewTurn:
			hold = opts.FPS // 1.0s on turn change
		case MsgWin:
			hold = opts.FPS * 3 // 3.0s on duel end
		case MsgNewPhase, MsgSummoning, MsgSpSummoning, MsgFlipSummoning,
			MsgChaining, MsgChainSolving, MsgChainNegated, MsgChainDisabled,
			MsgAttack, MsgDamage, MsgRecover, MsgPayLPCost, MsgDraw, MsgMove, MsgSet:
			hold = baseHold
		}
		if hold > 0 {
			steps = append(steps, frameStep{pktIdx: i, hold: hold})
			totalFrames += hold
		}
	}
	if len(steps) == 0 {
		steps = append(steps, frameStep{pktIdx: len(rf.Packets) - 1, hold: opts.FPS * 2})
		totalFrames = opts.FPS * 2
	}

	useNativeSVT := opts.Codec == CodecSVTAV1Essential && enc.HasSVTAV1Essential
	var tmpIVF string
	var cmd *exec.Cmd
	var stderrBuf bytes.Buffer

	if useNativeSVT {
		tmpIVF = opts.OutputPath + ".tmp.ivf"
		defer os.Remove(tmpIVF)
		var svtArgs []string
		if enc.SVTAV1IsEssential {
			svtArgs = BuildSVTAV1EssentialArgs(opts, tmpIVF)
		} else {
			svtArgs = BuildSVTAV1StockArgs(opts, tmpIVF)
		}
		cmd = exec.CommandContext(ctx, enc.SVTAV1EssentialPath, svtArgs...)
	} else {
		cmd = exec.CommandContext(ctx, enc.FFmpegPath, BuildFFmpegArgs(opts, opts.OutputPath)...)
	}
	configureHiddenCmd(cmd)
	cmd.Stderr = &stderrBuf

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start encoder: %w", err)
	}
	if cmd.Process != nil {
		if job := attachProcessToKillJob(cmd.Process.Pid); job != nil {
			defer job.Close()
		}
	}

	bw := bufio.NewWriterSize(stdin, 1<<20)
	if err := WriteY4MHeader(bw, opts.Width, opts.Height, opts.FPS); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		return "", err
	}

	st := rf.newState(db, rf.Name, p0, p1)
	artCache := map[uint32]*image.RGBA{}
	yBuf := make([]byte, opts.Width*opts.Height)
	uBuf := make([]byte, (opts.Width/2)*(opts.Height/2))
	vBuf := make([]byte, (opts.Width/2)*(opts.Height/2))
	frameHeader := []byte("FRAME\n")

	nextPkt := 0
	doneFrames := 0
	stageName := "Encoding (" + string(opts.Codec) + ")"
	if useNativeSVT {
		if enc.SVTAV1IsEssential {
			stageName = "Encoding (SVT-AV1-Essential)"
		} else {
			stageName = "Encoding (SVT-AV1)"
		}
	}

	for _, step := range steps {
		if ctx.Err() != nil {
			_ = stdin.Close()
			_ = cmd.Wait()
			return "", ctx.Err()
		}
		for nextPkt <= step.pktIdx && nextPkt < len(rf.Packets) {
			pkt := rf.Packets[nextPkt]
			st.ApplyMessage(pkt.Type, pkt.Data, rf.IsCompatStream)
			nextPkt++
		}
		frame := RenderDuelFrameWithStyle(st, root, db, opts.ArtStyle, artCache, opts.Width, opts.Height)
		RGBAtoYUV420p(frame, yBuf, uBuf, vBuf)

		for f := 0; f < step.hold; f++ {
			if _, err := bw.Write(frameHeader); err != nil {
				_ = stdin.Close()
				_ = cmd.Wait()
				return "", fmt.Errorf("encoder pipe write failed: %w (%s)", err, strings.TrimSpace(stderrBuf.String()))
			}
			_, _ = bw.Write(yBuf)
			_, _ = bw.Write(uBuf)
			_, _ = bw.Write(vBuf)
			doneFrames++
		}
		if opts.OnProgress != nil {
			opts.OnProgress(doneFrames, totalFrames, stageName)
		}
	}

	if err := bw.Flush(); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		return "", err
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		return "", fmt.Errorf("encoder failed: %w (%s)", err, strings.TrimSpace(stderrBuf.String()))
	}

	if useNativeSVT {
		if opts.OnProgress != nil {
			opts.OnProgress(totalFrames, totalFrames, "Muxing "+strings.ToUpper(string(opts.Container)))
		}
		muxCmd := exec.CommandContext(ctx, enc.FFmpegPath, BuildFFmpegMuxArgs(tmpIVF, opts.Container, opts.OutputPath)...)
		configureHiddenCmd(muxCmd)
		var muxErr bytes.Buffer
		muxCmd.Stderr = &muxErr
		if err := muxCmd.Run(); err != nil {
			return "", fmt.Errorf("ffmpeg mux failed: %w (%s)", err, strings.TrimSpace(muxErr.String()))
		}
	}

	if opts.OnProgress != nil {
		opts.OnProgress(totalFrames, totalFrames, "Done")
	}
	return opts.OutputPath, nil
}

// --- Pure-Go Headless Duel Board Frame Renderer ---

var (
	vidBgObsidian  = color.RGBA{11, 14, 20, 255}
	vidBgSurface   = color.RGBA{21, 26, 36, 255}
	vidBgElevated  = color.RGBA{30, 38, 52, 255}
	vidBorder      = color.RGBA{46, 56, 74, 255}
	vidGold        = color.RGBA{229, 188, 97, 255}
	vidInk         = color.RGBA{237, 241, 247, 255}
	vidMuted       = color.RGBA{148, 160, 180, 255}
	vidGreen       = color.RGBA{63, 169, 130, 255}
	vidRed         = color.RGBA{224, 102, 102, 255}
	vidBlue        = color.RGBA{91, 155, 213, 255}
	vidViolet      = color.RGBA{176, 132, 226, 255}
	vidCardBack    = color.RGBA{48, 36, 58, 255}
	vidCardBackRim = color.RGBA{138, 112, 68, 255}
)

// RenderDuelFrame renders the current DuelState onto an RGBA frame matching the flat Obsidian + Gold theme.
func RenderDuelFrame(st *DuelState, root string, artCache map[uint32]*image.RGBA, w, h int) *image.RGBA {
	return RenderDuelFrameWithStyle(st, root, nil, data.ArtStyleOCG, artCache, w, h)
}

// RenderDuelFrameWithStyle renders the current DuelState using the requested card art style (OCG/TCG)
// and supports .webp, .png, and .jpg card artwork (including alias fallback via db).
func RenderDuelFrameWithStyle(st *DuelState, root string, db *data.CardDB, style data.CardArtStyle, artCache map[uint32]*image.RGBA, w, h int) *image.RGBA {
	style = data.ParseCardArtStyle(string(style))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w, h, vidBgObsidian)

	scale := float64(h) / 720.0
	sc := func(v int) int {
		out := int(float64(v) * scale)
		if out < 1 {
			return 1
		}
		return out
	}
	txtScale := 2
	if h < 600 {
		txtScale = 1
	} else if h >= 1000 {
		txtScale = 3
	}

	// Top HUD bar
	topH := sc(58)
	fillRect(img, 0, 0, w, topH, vidBgSurface)
	fillRect(img, 0, topH-1, w, topH, vidBorder)

	// Left: Player 0 (You) LP & Name
	lpBarW := sc(260)
	lpBarH := sc(14)
	startLP := st.StartLP
	if startLP <= 0 {
		startLP = 8000
	}
	drawText(img, sc(18), sc(10), fmt.Sprintf("%s  LP %d", truncateASCII(st.PlayerNames[0], 18), st.LP[0]), vidInk, txtScale)
	drawLPBar(img, sc(18), sc(34), lpBarW, lpBarH, st.LP[0], startLP, vidGreen)

	// Center: Turn & Phase Pill
	centerTxt := fmt.Sprintf("TURN %d  %s", st.Turn, st.PhaseLabel())
	cw := len(centerTxt) * 6 * txtScale
	pillW := cw + sc(28)
	pillX := (w - pillW) / 2
	fillRect(img, pillX, sc(12), pillX+pillW, sc(46), vidBgElevated)
	strokeRect(img, pillX, sc(12), pillX+pillW, sc(46), vidGold)
	drawText(img, pillX+sc(14), sc(22), centerTxt, vidGold, txtScale)

	// Right: Opponent LP & Name
	oppX := w - lpBarW - sc(18)
	drawText(img, oppX, sc(10), fmt.Sprintf("%s  LP %d", truncateASCII(st.PlayerNames[1], 18), st.LP[1]), vidInk, txtScale)
	drawLPBar(img, oppX, sc(34), lpBarW, lpBarH, st.LP[1], startLP, vidRed)

	// Layout: Left Playmat (75% width), Right Play Log & Chain Rail (25% width)
	railW := sc(300)
	matW := w - railW
	matTop := topH + sc(10)
	matBot := h - sc(10)
	matH := matBot - matTop

	// Right rail panel
	fillRect(img, matW, topH, w, h, vidBgSurface)
	fillRect(img, matW, topH, matW+1, h, vidBorder)

	// Playmat card sizing (5 main columns + side GY/Deck/Field)
	cardH := (matH - sc(48)) / 5
	cardW := int(float64(cardH) * 0.69)
	gapX := sc(14)
	gapY := sc(8)
	gridW := 5*cardW + 4*gapX
	gridX := (matW - gridW) / 2

	// 5 Horizontal Rows on Playmat:
	// Row 0: Opp S&T (top)
	// Row 1: Opp Main Monsters
	// Row 2: EMZ (cols 1 & 3) + Banner
	// Row 3: Player Main Monsters
	// Row 4: Player S&T (bottom)
	rowY := func(row int) int {
		return matTop + row*(cardH+gapY)
	}

	// Draw Zones
	for col := 0; col < 5; col++ {
		x := gridX + col*(cardW+gapX)
		// Opp S&T (reversed right-to-left: 4-col)
		drawCardSlot(img, x, rowY(0), cardW, cardH, st.SZone[1][4-col], root, db, style, artCache, vidBorder)
		// Opp MMZ (4-col)
		drawCardSlot(img, x, rowY(1), cardW, cardH, st.MZone[1][4-col], root, db, style, artCache, vidBorder)
		// Player MMZ
		drawCardSlot(img, x, rowY(3), cardW, cardH, st.MZone[0][col], root, db, style, artCache, vidBorder)
		// Player S&T
		drawCardSlot(img, x, rowY(4), cardW, cardH, st.SZone[0][col], root, db, style, artCache, vidBorder)
	}

	// Field Spell zones (Player left of MMZ, Opponent right of MMZ) when layout has room
	sideLeftX := sc(16)
	playerFieldX := gridX - cardW - gapX
	if playerFieldX >= sideLeftX+sc(96) {
		drawCardSlot(img, playerFieldX, rowY(3), cardW, cardH, st.SZone[0][5], root, db, style, artCache, vidGreen)
	}
	oppFieldX := gridX + 5*(cardW+gapX)
	if oppFieldX+cardW <= matW-sc(8) {
		drawCardSlot(img, oppFieldX, rowY(1), cardW, cardH, st.SZone[1][5], root, db, style, artCache, vidGreen)
	}

	// EMZ slots at row 2, cols 1 and 3
	emz0 := st.MZone[0][5]
	if emz0 == nil {
		emz0 = st.MZone[1][6]
	}
	emz1 := st.MZone[0][6]
	if emz1 == nil {
		emz1 = st.MZone[1][5]
	}
	drawCardSlot(img, gridX+1*(cardW+gapX), rowY(2), cardW, cardH, emz0, root, db, style, artCache, vidGold)
	drawCardSlot(img, gridX+3*(cardW+gapX), rowY(2), cardW, cardH, emz1, root, db, style, artCache, vidGold)

	// Side pile counters (Deck / GY / Banished / Hand)
	drawText(img, sideLeftX, rowY(0)+sc(8), fmt.Sprintf("OPP H:%d", len(st.Hand[1])), vidMuted, txtScale-1)
	drawText(img, sideLeftX, rowY(0)+sc(28), fmt.Sprintf("DECK:%d", st.DeckCount[1]), vidMuted, txtScale-1)
	drawText(img, sideLeftX, rowY(1)+sc(8), fmt.Sprintf("GY:%d", len(st.Grave[1])), vidMuted, txtScale-1)
	drawText(img, sideLeftX, rowY(1)+sc(28), fmt.Sprintf("RM:%d", len(st.Removed[1])), vidMuted, txtScale-1)

	drawText(img, sideLeftX, rowY(3)+sc(8), fmt.Sprintf("GY:%d", len(st.Grave[0])), vidGold, txtScale-1)
	drawText(img, sideLeftX, rowY(3)+sc(28), fmt.Sprintf("RM:%d", len(st.Removed[0])), vidMuted, txtScale-1)
	drawText(img, sideLeftX, rowY(4)+sc(8), fmt.Sprintf("YOU H:%d", len(st.Hand[0])), vidInk, txtScale-1)
	drawText(img, sideLeftX, rowY(4)+sc(28), fmt.Sprintf("DECK:%d", st.DeckCount[0]), vidMuted, txtScale-1)

	// Right Rail: Active Chain Stack + Play Log
	rx := matW + sc(14)
	ry := topH + sc(14)
	if len(st.ChainStack) > 0 {
		drawText(img, rx, ry, fmt.Sprintf("CHAIN STACK (%d)", len(st.ChainStack)), vidViolet, txtScale)
		ry += sc(24)
		for i := len(st.ChainStack) - 1; i >= 0 && ry < h-sc(160); i-- {
			cl := st.ChainStack[i]
			cCol := vidViolet
			if cl.Negated {
				cCol = vidRed
			} else if cl.Solving {
				cCol = vidGold
			}
			line := fmt.Sprintf("CL%d %s", cl.LinkNo, truncateASCII(cl.Name, 22))
			drawText(img, rx, ry, line, cCol, maxInt(1, txtScale-1))
			ry += sc(18)
		}
		ry += sc(10)
		fillRect(img, rx, ry, w-sc(14), ry+1, vidBorder)
		ry += sc(12)
	}

	drawText(img, rx, ry, "PLAY LOG", vidGold, txtScale)
	ry += sc(24)
	lineStep := sc(18)
	maxLines := (h - ry - sc(16)) / lineStep
	if maxLines < 1 {
		maxLines = 1
	}
	entries := st.LogEntries
	startIdx := 0
	if len(entries) > maxLines {
		startIdx = len(entries) - maxLines
	}
	for _, e := range entries[startIdx:] {
		col := vidMuted
		switch e.Kind {
		case LogTurn:
			col = vidGold
		case LogSummon:
			col = vidBlue
		case LogChain, LogChainDetail:
			col = vidViolet
		case LogNegate, LogAttack, LogAttackNegated:
			col = vidRed
		case LogLP:
			col = vidGreen
		}
		drawText(img, rx, ry, truncateASCII(e.Text, 30), col, maxInt(1, txtScale-1))
		ry += lineStep
	}

	// Winner Banner overlay when duel ends
	if st.Winner >= 0 {
		bw := sc(420)
		bh := sc(72)
		bx := (matW - bw) / 2
		by := (h - bh) / 2
		fillRect(img, bx, by, bx+bw, by+bh, vidBgSurface)
		strokeRect(img, bx, by, bx+bw, by+bh, vidGold)
		drawText(img, bx+sc(22), by+sc(26), truncateASCII(st.LastBanner, 32), vidGold, txtScale)
	}

	return img
}

func drawLPBar(img *image.RGBA, x, y, w, h, lp, startLP int, fillCol color.RGBA) {
	fillRect(img, x, y, x+w, y+h, vidBgElevated)
	strokeRect(img, x, y, x+w, y+h, vidBorder)
	if startLP <= 0 {
		startLP = 8000
	}
	ratio := float64(lp) / float64(startLP)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	fw := int(float64(w-2) * ratio)
	if fw > 0 {
		fillRect(img, x+1, y+1, x+1+fw, y+h-1, fillCol)
	}
}

func drawCardSlot(img *image.RGBA, x, y, w, h int, fc *FieldCard, root string, db *data.CardDB, style data.CardArtStyle, artCache map[uint32]*image.RGBA, borderCol color.RGBA) {
	fillRect(img, x, y, x+w, y+h, vidBgSurface)
	strokeRect(img, x, y, x+w, y+h, borderCol)
	if fc == nil {
		return
	}
	if !fc.IsFaceUp() || fc.Code == 0 {
		fillRect(img, x+3, y+3, x+w-3, y+h-3, vidCardBack)
		strokeRect(img, x+3, y+3, x+w-3, y+h-3, vidCardBackRim)
		return
	}
	art := loadCachedArt(root, db, fc.Code, style, artCache)
	if art != nil {
		blitScaled(img, art, x+2, y+2, w-4, h-4)
	} else {
		fillRect(img, x+2, y+2, x+w-2, y+h-2, vidBgElevated)
	}
	strokeRect(img, x+1, y+1, x+w-1, y+h-1, vidGold)
	if fc.Loc == LocMZone && fc.ATK >= 0 {
		badgeH := 14
		if badgeH < h/4 {
			fillRect(img, x+2, y+h-badgeH-2, x+w-2, y+h-2, color.RGBA{10, 12, 18, 220})
			drawText(img, x+4, y+h-badgeH+1, fmt.Sprintf("%d", fc.ATK), vidGold, 1)
		}
	}
}

func loadCachedArt(root string, db *data.CardDB, code uint32, style data.CardArtStyle, cache map[uint32]*image.RGBA) *image.RGBA {
	if code == 0 || root == "" {
		return nil
	}
	if cached, ok := cache[code]; ok {
		return cached
	}
	candidates := data.ResolveLocalArtPaths(root, code, style)
	if db != nil {
		if card := db.Cards[code]; card != nil && card.Alias != 0 && card.Alias != code {
			candidates = append(candidates, data.ResolveLocalArtPaths(root, card.Alias, style)...)
		}
	}
	for _, p := range candidates {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		src, _, decErr := image.Decode(f)
		_ = f.Close()
		if decErr != nil || src == nil {
			continue
		}
		b := src.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				rgba.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		cache[code] = rgba
		return rgba
	}
	cache[code] = nil
	return nil
}

func blitScaled(dst, src *image.RGBA, dx, dy, dw, dh int) {
	if dw <= 0 || dh <= 0 {
		return
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	db := dst.Bounds()
	for y := 0; y < dh; y++ {
		ty := dy + y
		if ty < db.Min.Y || ty >= db.Max.Y {
			continue
		}
		sy := y * sh / dh
		sRow := sy * src.Stride
		dRow := ty * dst.Stride
		for x := 0; x < dw; x++ {
			tx := dx + x
			if tx < db.Min.X || tx >= db.Max.X {
				continue
			}
			sx := x * sw / dw
			si := sRow + sx*4
			di := dRow + tx*4
			dst.Pix[di] = src.Pix[si]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	for y := y0; y < y1; y++ {
		row := y * img.Stride
		for x := x0; x < x1; x++ {
			off := row + x*4
			img.Pix[off] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = c.A
		}
	}
}

func strokeRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	fillRect(img, x0, y0, x1, y0+1, c)
	fillRect(img, x0, y1-1, x1, y1, c)
	fillRect(img, x0, y0, x0+1, y1, c)
	fillRect(img, x1-1, y0, x1, y1, c)
}

func truncateASCII(s string, maxLen int) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else if r == '·' || r == '—' {
			b.WriteByte('-')
		}
		if b.Len() >= maxLen {
			break
		}
	}
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Compact 5x7 uppercase/ASCII bitmap font for zero-dependency video HUD rendering.
var font5x7 = map[byte][7]uint8{
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	':': {0x00, 0x04, 0x04, 0x00, 0x04, 0x04, 0x00},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x04, 0x04},
	'!': {0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'/': {0x01, 0x01, 0x02, 0x04, 0x08, 0x10, 0x10},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x11, 0x19, 0x15, 0x13, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
}

func drawText(img *image.RGBA, x, y int, text string, c color.RGBA, scale int) {
	if scale < 1 {
		scale = 1
	}
	up := strings.ToUpper(text)
	cx := x
	for i := 0; i < len(up); i++ {
		glyph, ok := font5x7[up[i]]
		if !ok {
			glyph = font5x7[' ']
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) != 0 {
					fillRect(img, cx+col*scale, y+row*scale, cx+(col+1)*scale, y+(row+1)*scale, c)
				}
			}
		}
		cx += 6 * scale
	}
}
