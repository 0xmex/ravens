#!/usr/bin/env python3
"""Evaluate a network calibration run (tools/netcal.sh).

    tools/netcal-eval.py <server console.log> [<client console.log>] [-stages testdata/netcal/stages.txt]

For each step: the -logStats PktLoss and Rtt of the client's connection (server log), Huginn's "HGN netcal srv"
values (the server's view of the connection, Replication.GetConnectionStats) and "HGN netcal cli" values (the
client's view of its own connection). The first SETTLE seconds of each step are skipped, so values still from the
step before do not count. Standard library only; reads the logs, writes nothing.
"""
import re
import statistics
import sys
from datetime import datetime, timedelta

SETTLE = timedelta(seconds=15)
TS = re.compile(r'^(?:(\d{4}-\d{2}-\d{2}) )?(\d{2}:\d{2}:\d{2}\.\d{3})')
STATS = re.compile(r'PktLoss: (\d+)/(\d+), Rtt: (\d+) ms')
SRV = re.compile(r'HGN netcal srv id=(\d+) (?:rtt=([\d.]+) loss=([\d.]+)|(\w+=none))')
CLI = re.compile(r'HGN netcal cli (?:rtt=([\d.]+) loss=([\d.]+)|(stats=none))')
STALL = re.compile(r'HGN netcal stall')


def stamp(line, day):
    m = TS.match(line)
    if not m:
        return None
    return datetime.strptime((m.group(1) or day) + ' ' + m.group(2), '%Y-%m-%d %H:%M:%S.%f')


def read(path, day, kinds):
    out = []
    with open(path, errors='replace') as f:
        for line in f:
            t = stamp(line, day)
            if t is None:
                continue
            for kind, rx in kinds:
                m = rx.search(line)
                if m:
                    out.append((t, kind, m))
    return out


def summary(vals):
    if not vals:
        return '-'
    return f'n={len(vals)} median {statistics.median(vals):g} mean {statistics.fmean(vals):.2f} max {max(vals):g}'


def main():
    args = sys.argv[1:]
    stages_path = 'testdata/netcal/stages.txt'
    if '-stages' in args:
        i = args.index('-stages')
        stages_path = args[i + 1]
        del args[i:i + 2]
    if not args:
        sys.exit(__doc__)
    stages = []
    for line in open(stages_path):
        parts = line.rstrip('\n').split(' ', 2)
        stages.append((datetime.strptime(parts[0] + ' ' + parts[1], '%Y-%m-%d %H:%M:%S.%f'), parts[2]))
    day = stages[0][0].strftime('%Y-%m-%d')

    events = read(args[0], day, [('stats', STATS), ('srv', SRV), ('stall', STALL)])
    if len(args) > 1:
        events += read(args[1], day, [('cli', CLI)])

    nones = sum(1 for _, k, m in events if k == 'srv' and m.group(4)) + sum(1 for _, k, m in events if k == 'cli' and m.group(3))
    if nones:
        print(f'! {nones} netcal lines without stats (stats=none or controller=none): see the logs')

    for i, (start, name) in enumerate(stages[:-1]):
        end = stages[i + 1][0]
        sel = [(k, m) for t, k, m in events if start + SETTLE <= t < end]
        loss = [int(m.group(1)) for k, m in sel if k == 'stats']
        total = {int(m.group(2)) for k, m in sel if k == 'stats'}
        rtt = [int(m.group(3)) for k, m in sel if k == 'stats']
        srtt = [float(m.group(2)) for k, m in sel if k == 'srv' and m.group(2)]
        sloss = [float(m.group(3)) for k, m in sel if k == 'srv' and m.group(3)]
        crtt = [float(m.group(1)) for k, m in sel if k == 'cli' and m.group(1)]
        closs = [float(m.group(2)) for k, m in sel if k == 'cli' and m.group(2)]
        stalls = sum(1 for k, _ in sel if k == 'stall')
        print(f'\n{name}' + (f'  ({stalls} server stalls)' if stalls else ''))
        print(f'  -logStats PktLoss  {summary(loss)}  (of {sorted(total) or "-"})')
        print(f'  -logStats Rtt ms   {summary(rtt)}')
        print(f'  server  rtt ms     {summary(srtt)}')
        print(f'  server  loss 0..1  {summary(sloss)}')
        print(f'  client  rtt ms     {summary(crtt)}')
        print(f'  client  loss 0..1  {summary(closs)}')


if __name__ == '__main__':
    main()
