// Standalone arena extension. EDOPBot exposes its core and bot packages only
// under edopbot/internal, and declares its module path as edopbot.
module edopbot/chainppo

go 1.27.3

require (
	edopbot v1.21.0
	github.com/gomlx/compute v0.1.49
	github.com/gomlx/compute-cuda v0.1.14
	github.com/gomlx/gomlx v0.28.57
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-logr/logr v1.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba // indirect
	golang.org/x/sys v0.50.0 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

replace edopbot => github.com/rikimtasu/edopbot v1.21.0
