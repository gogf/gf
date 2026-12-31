#!/usr/bin/env python3
"""Parse Go benchmark outputs from base/target runs and print median comparison.

Sample runs of the same version are passed as multiple files per side:
    python parse_bench.py --base base-r1.txt base-r2.txt --target target-r1.txt target-r2.txt

Calibration samples of Go benchmarks (tiny iteration count, e.g. the one-off
initialization run) are dropped: only samples whose N is at least maxN/10 of the
benchmark are used. CPU is compared by median; B/op and allocs/op by mode.
"""
import argparse
import re
import statistics
from collections import Counter

# Keep Go's CPU suffix in the sample key. Single-CPU runs omit it.
LINE_RE = re.compile(
    r'^(Benchmark\S*)\s+(\d+)\s+([\d.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op'
)
PKG_RE = re.compile(r'^pkg:\s+(\S+)')


def load(files):
    samples = {}
    for path in files:
        pkg = ''
        with open(path, encoding='utf-8', errors='replace') as stream:
            for line in stream:
                m = PKG_RE.match(line)
                if m:
                    pkg = m.group(1)
                    continue
                m = LINE_RE.match(line)
                if m:
                    name = '%s %s' % (pkg, m.group(1))
                    samples.setdefault(name, []).append(
                        (int(m.group(2)), float(m.group(3)), int(m.group(4)), int(m.group(5))))
    result = {}
    for name, rows in samples.items():
        max_n = max(r[0] for r in rows)
        rows = [r for r in rows if r[0] >= max_n / 10]
        result[name] = {
            'ns': statistics.median(r[1] for r in rows),
            'b': Counter(r[2] for r in rows).most_common(1)[0][0],
            'a': Counter(r[3] for r in rows).most_common(1)[0][0],
        }
    return result


def pct(new, old):
    if old == 0:
        return 0.0 if new == 0 else 100.0
    return (new - old) / old * 100


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--base', nargs='+', required=True)
    ap.add_argument('--target', nargs='+', required=True)
    ap.add_argument('--all', action='store_true', help='print unchanged rows too')
    ap.add_argument('--tsv', help='write all rows to a TSV file')
    ap.add_argument('--filter', help='only print rows containing this substring')
    ap.add_argument('--cpu-threshold', type=float, default=5.0)
    args = ap.parse_args()

    base, target = load(args.base), load(args.target)
    common = base.keys() & target.keys()
    if not common:
        ap.error('no comparable benchmark samples; check packages, names and CPU counts')
    rows = []
    for name in sorted(common):
        o, n = base[name], target[name]
        rows.append((name, o['ns'], n['ns'], pct(n['ns'], o['ns']),
                     o['b'], n['b'], pct(n['b'], o['b']),
                     o['a'], n['a'], pct(n['a'], o['a'])))

    if args.tsv:
        with open(args.tsv, 'w', encoding='utf-8') as f:
            for r in rows:
                f.write('\t'.join(str(x) for x in r) + '\n')

    print('compared=%d only_base=%d only_target=%d' % (
        len(rows), len(set(base) - set(target)), len(set(target) - set(base))))
    print('%-92s %11s %11s %7s %8s %8s %7s %5s %5s %7s' % (
        'benchmark', 'base ns', 'target ns', 'dCPU', 'base B', 'target B',
        'dB', 'base a', 'target a', 'dA'))
    for name, ons, nns, dns, ob, nb, db, oa, na, da in rows:
        if args.filter and args.filter not in name:
            continue
        flagged = abs(dns) >= args.cpu_threshold or ob != nb or oa != na
        if not flagged and not args.all:
            continue
        print('%-92s %11.1f %11.1f %+6.1f%% %8d %8d %+6.1f%% %5d %5d %+6.1f%%' % (
            name, ons, nns, dns, ob, nb, db, oa, na, da))


if __name__ == '__main__':
    main()
