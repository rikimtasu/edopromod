"""Compare two Solo client revisions against a fixed tactical EDOPBot opponent."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import math
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile
import zipfile


HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]


def run(*args, **kwargs):
    subprocess.run(args, check=True, **kwargs)


def build(work, client, name, bot):
    # A private modfile and overlay keep the checkout and its dependencies intact.
    mod = work / f"{name}.mod"
    shutil.copyfile(client / "go.mod", mod)
    shutil.copyfile(client / "go.sum", mod.with_suffix(".sum"))
    run("go", "mod", "edit", f"-modfile={mod}", "-require=edopbot@v0.0.0",
        f"-replace=edopbot={bot}", "-require=edopbot/adapter@v0.0.0",
        f"-replace=edopbot/adapter={work / 'adapter'}", cwd=client)
    overlay = work / f"{name}.json"
    test = client / "internal/duel/tactical_solo_compare_test.go"
    overlay.write_text(json.dumps({"Replace": {str(test): str(HERE / "testdata/solo_test.go")}}))
    run("go", "test", "-c", f"-overlay={overlay}", f"-modfile={mod}", "-mod=mod",
        "-o", work / f"{name}.exe", "./internal/duel", cwd=client,
        env=dict(os.environ, CGO_ENABLED="0"))


def report(out, seed, size, parts):
    def rows(name):
        for i in range(parts):
            with (out / f"{name}-{i}.jsonl").open(encoding="utf-8") as f:
                yield from map(json.loads, f)

    matched = []
    for i, (a, b) in enumerate(zip(rows("reference"), rows("current"), strict=True)):
        if a["Seed"] != seed + i or any(a[k] != b[k] for k in ("Seed", "Opponent", "Hand", "Seat")):
            raise ValueError(f"Unmatched deal {seed + i}")
        if a["Winner"] not in (0, 1, 2) or b["Winner"] not in (0, 1, 2):
            raise ValueError(f"Invalid winner for deal {seed + i}")
        matched.append((a, b))
    if len(matched) != size:
        raise ValueError(f"Expected {size} deals, got {len(matched)}")
    print(f"{size} matched deals, seeds {seed} through {seed + size - 1}")
    for seat, label in [(0, "First"), (1, "Second"), (None, "Total")]:
        games = [(a, b) for a, b in matched if seat is None or a["Seat"] == seat]
        if not games:
            continue
        wins = [sum(g[j]["Winner"] == 0 for g in games) for j in range(2)]
        draws = [sum(g[j]["Winner"] == 2 for g in games) for j in range(2)]
        gain = sum(a["Winner"] == 1 and b["Winner"] == 0 for a, b in games)
        loss = sum(a["Winner"] == 0 and b["Winner"] == 1 for a, b in games)
        print(f"{label} ({len(games)}): wins {wins[0]} -> {wins[1]}, draws {draws[0]} -> {draws[1]}, "
              f"loss to win {gain}, win to loss {loss}")
        # The unit of comparison is one deal played by both clients.
        changes = [(b["Winner"] == 0) - (a["Winner"] == 0) for a, b in games]
        if min(changes) != max(changes):
            delta = 100 * statistics.mean(changes)
            margin = 196 * statistics.stdev(changes) / math.sqrt(len(changes))
            print(f"  Win rate change: {delta:+.2f} percentage points "
                  f"(approx. paired 95% interval {delta - margin:+.2f} to {delta + margin:+.2f})")
    cards = [sum(g[j]["Draws"] for g in matched) for j in range(2)]
    print(f"Cards drawn on opponent's first turn: {cards[0]} -> {cards[1]}")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--root", type=Path, required=True, help="indexed, extracted Windows runtime")
    p.add_argument("--bot", type=Path, default=REPO.parent / "edopbot")
    ref = p.add_mutually_exclusive_group()
    ref.add_argument("--reference", default="v0.1.45", help="local client git revision")
    ref.add_argument("--reference-client", type=Path, help="saved mygo-client directory, including uncommitted work")
    p.add_argument("--zone-updates", action="store_true", help="refresh both bots' boards through Solo's filtered zone updates")
    p.add_argument("--deck", type=Path, default=Path("deck/rivals/Ryzeal Hybrid (TCG).ydk"))
    p.add_argument("--opening-seed", type=int, help="hold the five-card hand fixed and go first")
    p.add_argument("--seed", type=int, required=True)
    p.add_argument("--rounds", type=int, default=1, help="deals per opponent and starting seat")
    p.add_argument("--parts", type=int, default=1, help="equal partitions per client")
    p.add_argument("--out", type=Path, required=True, help="new directory for per-game results")
    args = p.parse_args()
    root, out = args.root.resolve(), args.out.resolve()
    decks = sum(len(list(root.glob(g))) for g in ("deck/*.ydk", "deck/rivals/*.ydk"))
    if not decks or args.parts < 1 or args.rounds < 1 or args.rounds % args.parts:
        p.error("provide a roster and a positive number of rounds divisible by parts")
    size = decks * args.rounds * (2 if args.opening_seed is None else 1)
    if args.seed < 0 or args.seed + size > 2**64:
        p.error("deal seeds must fit in uint64")
    out.mkdir(parents=True)
    with tempfile.TemporaryDirectory(dir=out) as tmp:
        work = Path(tmp)
        adapter = work / "adapter"
        adapter.mkdir()
        shutil.copy(HERE / "adapter.go", adapter)
        run("go", "mod", "init", "edopbot/adapter", cwd=adapter)
        if args.reference_client:
            reference = args.reference_client.resolve()
        else:
            reference = work / "reference"
            archive = work / "reference.zip"
            run("git", "archive", "--format=zip", f"--output={archive}", "--end-of-options",
                f"{args.reference}:mygo-client", cwd=REPO)
            with zipfile.ZipFile(archive) as z:
                z.extractall(reference)
        clients = {"reference": reference, "current": REPO / "mygo-client"}
        for name, client in clients.items():
            build(work, client, name, args.bot.resolve())

        def play(job):
            name, part = job
            count = size // args.parts
            env = dict(os.environ, GOMAXPROCS="1", SOLO_ROOT=str(root), SOLO_DECK=str(root / args.deck),
                       SOLO_ZONE_UPDATES="1" if args.zone_updates else "0",
                       SOLO_OPENING="" if args.opening_seed is None else str(args.opening_seed),
                       SOLO_SEED=str(args.seed + part * count), SOLO_GAMES=str(count),
                       SOLO_OUT=str(out / f"{name}-{part}.jsonl"))
            run(work / f"{name}.exe", "-test.run=^TestTacticalSoloDeals$", "-test.timeout=60m",
                cwd=work, env=env)

        with ThreadPoolExecutor(max_workers=2 * args.parts) as pool:
            list(pool.map(play, [(name, i) for name in clients for i in range(args.parts)]))
    report(out, args.seed, size, args.parts)


if __name__ == "__main__":
    main()
