# 3D duel field: GitHub research

Research only, checked 2026-12-22. **No renderer improvement is implemented by this note.**

## What is already implemented

- Fork commits [fa009f8c](https://github.com/rikimtasu/edopromod/commit/fa009f8cf85f07b3b2e9f9a3ed76eafc05e452f7) and [74e56a9f](https://github.com/rikimtasu/edopromod/commit/74e56a9f4c5b4e4bbc147289bd4e5b7fc8c05da1) introduced custom playmats and perspective alignment. Latest checked fork HEAD is `3e69eb601dc2ce73a98499bcb85a110518045818`.
- **Do not recommend adding a shared 3D plane:** the [current fork source](https://github.com/rikimtasu/edopromod/blob/3e69eb601dc2ce73a98499bcb85a110518045818/mygo-client/internal/views/duel_board.go#L1556-L1626) already places the flat mat and playable zones under one `Perspective`/`RotateX` transform. Local equivalent: `mygo-client/internal/views/duel_board.go:1569-1629`.
- Field Spell **slot/card art** already works; `mygo-client/visual_test.go:404-440` exercises it. This is distinct from Field Spell **backdrop art across the tabletop**.
- No relevant **fork** issue/PR exists to cherry-pick: the [repository API](https://api.github.com/repos/rikimtasu/edopromod) reports issues disabled, and the all-state [issues](https://api.github.com/repos/rikimtasu/edopromod/issues?state=all&per_page=100) and [pull requests](https://api.github.com/repos/rikimtasu/edopromod/pulls?state=all&per_page=100) returned empty lists. The recommendations below come from existing upstream source, not a pending MyGo renderer fix.

## 1. First priority: derive VFX anchors from actual projected zones

**Code-derived alignment risk, not a screenshot-proven bug:** the table uses its own dimensions, `duelScale()`, perspective, tilt, and transform origin (`duel_board.go:1573-1604`). The full-arena VFX overlay lives outside that transformed table (`1796-1814`). Meanwhile, [`zoneAnchor`](https://github.com/rikimtasu/edopromod/blob/3e69eb601dc2ce73a98499bcb85a110518045818/mygo-client/internal/views/duel_fx.go#L1017-L1043) estimates centers using independent arena-height fractions and taper/scale constants, without the 2D/3D flag or table projection. Its comment claiming the same perspective is not an alignment test.

**Upstream model:** [GetChainDrawCoordinates](https://github.com/edo9300/edopro/blob/ea21c5274884031d961494cad5adbc85b14f2b54/gframe/client_field.cpp#L701-L751) derives anchors from zone vertices; [card placement](https://github.com/edo9300/edopro/blob/ea21c5274884031d961494cad5adbc85b14f2b54/gframe/client_field.cpp#L795-L812) uses those same zone definitions.

**Proposed scope:** supply VFX with screen-space slot centers derived from authoritative layout/projection, rather than another guessed taper. Keep effects click-through and gameplay unchanged. This is a small, testable geometry improvement, not a request to replace the GPU renderer.

**Acceptance:** compare arrow/reticle anchors against independently observed projected slot centers (within two logical pixels) in 2D/3D, desktop/compact, resized and HiDPI views; cover both controllers, all main zones, both shared EMZ aliases, and piles. Exercise drag and targeting previews; check pointer selection is unchanged. Do not validate one copy of the approximation against another.

## 2. Low-risk visual feature: optional Field Spell backdrop

**Evidence:** upstream [drawing.cpp:63-91](https://github.com/edo9300/edopro/blob/ea21c5274884031d961494cad5adbc85b14f2b54/gframe/drawing.cpp#L63-L91) uses only face-up cards in `szone[player][5]`: one active Field Spell, or two identical ones, supplies one surface; two different ones supply separate player-side surfaces. Its [field-image loader](https://github.com/edo9300/edopro/blob/ea21c5274884031d961494cad5adbc85b14f2b54/gframe/image_manager.cpp#L738-L772) caches dedicated PNG/JPG field textures and tolerates missing images.

**Missing locally:** `renderArenaPlaymat` chooses only a custom mat or procedural stone/gold surface. Searches of `internal/views` and `internal/data/art.go` found no Field Spell backdrop selection or dedicated field-art loader. Rendering a Field Spell in its FLD slot does not implement this feature.

**Proposed minimal scope:** opt-in setting, initially local-only `pics/field/<code>.png|jpg`; cache images outside the frame draw path. Keep custom playmat precedence and the current surface when disabled, unknown, face-down, missing, or invalid. Put decorative artwork beneath the slots inside the existing transformed table, ignore pointer input, and preserve the rim, contrast overlay, and interaction highlights. Do not use the legacy prewarped bitmap or change gameplay/hit-testing.

**Acceptance:** synthetic-image tests for no/one/two equal/two different Field Spells, both controllers, face-down/zero-code cards, missing/corrupt assets, replacement/removal, and custom-mat precedence. Screenshot and click/drag checks in desktop/compact 3D views must confirm the background changes while slot positions, selection/target borders, and interactions remain unchanged; disabled mode and the initial 2D view should remain unchanged.

For either change, preserve the slot highlight priority in `duel_board.go:2170-2249`. Linked/co-linked highlights are deferred: the inspector already draws arrows, but `internal/duel/state.go:123-134` lacks runtime Link-marker metadata, so database arrows alone cannot promise board-state parity.

## Validation limits

The main session reported all three existing targeted tests passing:

```text
go test ./internal/data -run "Test(WarpPlaymat3D|RenderDefaultPlaymat3D|ArtCacheDoesNotAutoLoadLegacyFieldPNG)" -count=1 -v
```

Those tests cover legacy warp/default-image/cache behavior, **not** current shared-GPU projection or transformed hit-testing. Proposed-feature acceptance tests above have not been implemented or run. No production code was changed for this research.
