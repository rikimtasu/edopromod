# Research: Fluorohydride YGOPro scripts vs. Project Ignis CardScripts

Research date: 2026-12-30. Sources below pin the upstream `master` revisions examined. This is a source comparison; no duels were run.

**For EDOPro, use [Project Ignis CardScripts][ignis] as the base.** The two collections share Lua effect APIs, but their supporting libraries and engine bindings differ. Treat individual [Fluorohydride scripts][fluoro] as porting references. The [EDOPro core][core] explicitly warns of incompatibility with forks outside its lineage.

## December 30 update and local impact

EDOProMod v0.1.39 updates the bundled Fluorohydride scripts from `032545d1` (November 29) to `be02d483` (December 30). The [upstream comparison][changes] shows 32 commits modifying 164 existing card scripts and adding none. Fixes include [effect activation limits][limits], [Graveyard checks][grave], and [recursive immunity checks][immunity]. The [client updater](../README.md#fluorohydride-updates) manages the runtime copy separately from the pinned source.

Of the 47 distinct IDs in the [71-card Dark Magician list][deck], one appears in that update: **Dark Paladin - Wave-Motion** (`53038955`). [PR #3380][paladin] checks the effect responsible for destroying each card and handles a missing effect safely. The earlier YDKE issue concerns two other cards: Project Ignis has prerelease scripts for [Magistus Witchcrafter Aruru][aruru] (`100462004`) and [Trinitas Magistus][trinitas] (`100462001`). The [Fluorohydride snapshot][fluoro] contains neither script under those IDs or `90726122` and `91448779`. The local `profiles/ygopro/cards.cdb` also lacks all four IDs. Updating these scripts alone cannot provide those effects in the YGOPro profile.

## Coverage and IDs

Counting `c<digits>.lua` files in the [Fluorohydride][fluoro] and [Project Ignis][tree] snapshots gives 13,716 and 23,076 files respectively. Ignis has 13,600 in `official/`, of which 13,591 IDs also occur in Fluorohydride. The rest of the Ignis tree includes 5,528 unofficial, 3,271 Rush, 244 prerelease, 191 GOAT, 174 Skill and 68 pre-errata scripts. These counts measure files. A card may have multiple printings, a Normal Monster may need no script, and a single effect can use different IDs across simulators. For instance, Angelechy Brilliant Move uses [59062857 in Fluorohydride][fa] and [101402093 in Ignis][ea].

Even when passcodes match, keep each core's card database and scripts together. **Yummy★Snatchy** (`30581601`) checks [set code `0x1ca` in Fluorohydride][fy]. The [Ignis script][ey] checks `SET_YUMMY`, which [equals `0x1c1`; Ignis assigns `0x1ca` to R.B.][sets] The local databases agree with their respective scripts. Mixing them could select cards from the wrong archetype.

## Layout and loading

- **[Fluorohydride][fluoro]** keeps `c<passcode>.lua` alongside its libraries at the repository root. Its [interpreter][f-init] loads `constant.lua`, `utility.lua` and `procedure.lua` from `./script/`, then [requests cards][f-read] as `./script/c<passcode>.lua`.
- **[Project Ignis][tree]** separates `official/`, `pre-release/`, `pre-errata/`, `goat/`, `rush/`, `skill/` and `unofficial/` from root libraries. The [core requests a bare filename][e-read] through the [host’s script reader][reader]. Root [`utility.lua`][modules] loads specialized modules such as `proc_synchro.lua`, `proc_fusion.lua` and `proc_xyz.lua` via `Duel.LoadScript`.

## What changes in shared cards?

| Card | Fluorohydride | Project Ignis |
| --- | --- | --- |
| Terraforming (`73628505`) | [Defines `c73628505.initial_effect` and checks `g:GetCount()>0`.][ft] | [Uses `local s,id=GetID()`, `s.initial_effect` and `#g>0`.][et] Both register an effect, select a Field Spell with `Duel.SelectMatchingCard`, then call `Duel.SendtoHand` and `Duel.ConfirmCards`. |
| Stardust Dragon (`44508094`) | [Calls `aux.AddSynchroProcedure(c,nil,aux.NonTuner(nil),1)` and defines its own tribute cost.][fs] | [Calls `Synchro.AddProcedure(c,nil,1,1,Synchro.NonTuner(nil),1,99)` and uses `Cost.Replaceable(Cost.SelfTribute)`.][es] |
| Swordsoul Strategist Longyuan (`93490856`) | [Uses numeric `SetCountLimit` codes `93490856` and `93490857` for its two effects.][fl] | [Uses `id` and `{id,1}` to distinguish those effects.][el] |

**Porting implications:** Both libraries define `GetID()`; [Fluorohydride][fg] also returns an offset after the table and code returned by [Ignis][eg]. Stardust requires an argument conversion: [Fluorohydride][fp] takes two filters first, whereas [Ignis][ep] expects minimum and maximum counts after each filter and explicitly rejects the old argument order. Longyuan shows a deeper difference: [Ignis’s native binding][ec] reads a `{code,index}` table, while [Fluorohydride’s binding][fc] reads an integer. Check both the helpers and the engine calls when porting, then test that each effect’s usage limit works independently.

[changes]: https://github.com/Fluorohydride/ygopro-scripts/compare/032545d1b1911be036e1017202eba4fdca112fe7...be02d4832e490edccdd7aabfd2cd02ed6bd67f87
[limits]: https://github.com/Fluorohydride/ygopro-scripts/pull/3395
[grave]: https://github.com/Fluorohydride/ygopro-scripts/pull/3397
[immunity]: https://github.com/Fluorohydride/ygopro-scripts/pull/3377
[deck]: https://ygoprodeck.com/deck/dark-magician-light-and-darkness-ritual-751496
[paladin]: https://github.com/Fluorohydride/ygopro-scripts/pull/3380/files
[aruru]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/pre-release/c100462004.lua
[trinitas]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/pre-release/c100462001.lua
[fa]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/c59062857.lua
[ea]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/pre-release/c101402093.lua
[fy]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/c30581601.lua#L35
[ey]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/official/c30581601.lua#L39
[sets]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/archetype_setcode_constants.lua#L595-L597
[fluoro]: https://github.com/Fluorohydride/ygopro-scripts/tree/be02d4832e490edccdd7aabfd2cd02ed6bd67f87
[ignis]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/README.md#L1-L10
[tree]: https://github.com/ProjectIgnis/CardScripts/tree/c4ccb5818614cbdb52f33a46b86261cbd696a5f8
[core]: https://github.com/edo9300/ygopro-core/blob/e7f3e9b461c09c1aca63a291883bb33ac21d6f58/README.md#L1-L5
[f-init]: https://github.com/Fluorohydride/ygopro-core/blob/18bd93792b4e0c5b746662113f52be48a496a1d1/interpreter.cpp#L51-L60
[f-read]: https://github.com/Fluorohydride/ygopro-core/blob/18bd93792b4e0c5b746662113f52be48a496a1d1/interpreter.cpp#L186-L201
[e-read]: https://github.com/edo9300/ygopro-core/blob/e7f3e9b461c09c1aca63a291883bb33ac21d6f58/interpreter.cpp#L282-L295
[reader]: https://github.com/edo9300/ygopro-core/blob/e7f3e9b461c09c1aca63a291883bb33ac21d6f58/README.md#L102-L104
[modules]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/utility.lua#L2980-L3001
[ft]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/c73628505.lua#L1-L26
[et]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/official/c73628505.lua#L1-L28
[fs]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/c44508094.lua#L1-L60
[es]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/official/c44508094.lua#L1-L20
[fl]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/c93490856.lua#L1-L24
[el]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/official/c93490856.lua#L1-L27
[fg]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/utility.lua#L1-L11
[eg]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/utility.lua#L1-L6
[fp]: https://github.com/Fluorohydride/ygopro-scripts/blob/be02d4832e490edccdd7aabfd2cd02ed6bd67f87/procedure.lua#L54-L68
[ep]: https://github.com/ProjectIgnis/CardScripts/blob/c4ccb5818614cbdb52f33a46b86261cbd696a5f8/proc_synchro.lua#L32-L42
[ec]: https://github.com/edo9300/ygopro-core/blob/e7f3e9b461c09c1aca63a291883bb33ac21d6f58/libeffect.cpp#L103-L132
[fc]: https://github.com/Fluorohydride/ygopro-core/blob/18bd93792b4e0c5b746662113f52be48a496a1d1/libeffect.cpp#L167-L184
