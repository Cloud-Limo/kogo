# Reads what dev-1141-run4-time.sh wrote and prints the medians as
# markdown tables: each test both ways, then each file's sums, then the
# whole command. python3 -I doc/research/dev-1141-run4-table.py [OUT]
import csv, glob, os, statistics, sys

out = sys.argv[1] if len(sys.argv) > 1 else "/tmp/dev-1141-run4"
runs = {}  # (way, file) -> {sentence: [(total, copy, connect, drop)]}
order = {}  # file -> sentences in order
for path in sorted(glob.glob(os.path.join(out, "times", "*.tsv"))):
    way, file, _ = os.path.basename(path)[:-4].split("-")
    for row in csv.reader(open(path), delimiter="\t"):
        _, total, copy, connect, drop, sentence = row
        runs.setdefault((way, file), {}).setdefault(sentence, []).append(tuple(int(x) / 1000 for x in (total, copy, connect, drop)))
        order.setdefault(file, [])
        if sentence not in order[file]:
            order[file].append(sentence)

med = lambda xs: statistics.median(xs)
ms = lambda x: f"{x:.1f}"
print("| File | Test | Savepoints | Committing | of which copy | first connection | drop | the test itself | Ahead |")
print("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
sums = {}
for file in ("parcels", "desk"):
    for s in order[file]:
        sp = med([r[0] for r in runs[("savepoints", file)][s]])
        c = runs[("committing", file)][s]
        total, copy, connect, drop = (med([r[i] for r in c]) for i in range(4))
        body = med([r[0] - r[1] - r[2] - r[3] for r in c])
        ahead = med([r[0] for r in runs[("ahead", file)][s]])
        for k, v in zip(("sp", "total", "copy", "connect", "drop", "body", "ahead"), (sp, total, copy, connect, drop, body, ahead)):
            sums[(file, k)] = sums.get((file, k), 0) + v
        moved = copy > 0
        print(f"| {file} | {s if len(s) < 70 else s[:67] + '...'} | {ms(sp)} | {ms(total)} | {ms(copy) if moved else 'stays a test'} | {ms(connect) if moved else ''} | {ms(drop) if moved else ''} | {ms(body)} | {ms(ahead)} |")
print()
print("| File | Tests | Savepoints | Committing | copy | first connection | drop | the tests themselves | Ahead |")
print("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
for file in ("parcels", "desk"):
    g = lambda k: ms(sums[(file, k)])
    print(f"| {file} | {len(order[file])} | {g('sp')} | {g('total')} | {g('copy')} | {g('connect')} | {g('drop')} | {g('body')} | {g('ahead')} |")
print()
whole = {}
for way, file, n, us in csv.reader(open(os.path.join(out, "whole.tsv")), delimiter="\t"):
    whole.setdefault((way, file), []).append(int(us) / 1e6)
print("| The whole `kogo test` | Savepoints, s | Committing, s | Ahead, s | each run, savepoints / committing / ahead |")
print("| --- | ---: | ---: | ---: | --- |")
for file in ("parcels", "desk"):
    w = [whole[(way, file)] for way in ("savepoints", "committing", "ahead")]
    print(f"| {file} | " + " | ".join(f"{med(x):.2f}" for x in w) + " | " + " / ".join(", ".join(f"{x:.2f}" for x in xs) for xs in w) + " |")
