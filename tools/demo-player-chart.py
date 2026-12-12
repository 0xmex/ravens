#!/usr/bin/env python3
"""Writes a made-up console.log for docs/player-chart.png: 30 players (15 Steam, 13 PSN, 2 Xbox), a server dip at
20:13-20:19 that every player feels, and a dip of the PSN players alone at 20:31-20:32 while the server runs smoothly.
No real data.

Render the picture again:
  python3 tools/demo-player-chart.py /tmp/demo/console.log
  muninn -n -chart -o /tmp/demo /tmp/demo/console.log
  then screenshot chart.html with headless Brave (1400x1085), showing only Server FPS, Client FPS and Frame time;
  once more with --force-dark-mode --blink-settings=preferredColorScheme=0 for docs/player-chart-dark.png.
"""
import datetime
import random
import sys

random.seed(7)
t0 = datetime.datetime(2026, 12, 12, 20, 0, 0)
lines = []


def ts(t):
    return t.strftime('%Y-%m-%d %H:%M:%S.') + f"{t.microsecond // 1000:03d}"


def add(t, cat, msg, ind=''):
    lines.append(f"{ts(t)} {ind}{cat:<12} : {msg}")


# server per minute: (fps, t33, t50, t100, world)
DIP = {14: (30, 60000, 0, 0, 1.0), 15: (19, 60000, 60000, 0, 1.0), 16: (8, 60000, 60000, 60000, 0.8),
       17: (7, 60000, 60000, 60000, 0.75), 18: (18, 60000, 60000, 0, 1.0), 19: (29, 60000, 0, 0, 1.0)}
CLIENT_DIP = {14: .8, 15: .6, 16: .42, 17: .4, 18: .62, 19: .82}

add(t0, 'ENGINE', 'CLI Params: -server ./config.json -logStats 10000 -logTime datetime -maxFPS 60 -profile ./profile')
add(t0, 'SCRIPT', 'HGN 1 start version=1.9.1', '  ')
plats = ['STEAM'] * 15 + ['PSN'] * 13 + ['XBOX'] * 2
random.shuffle(plats)
base = {i: (random.uniform(70, 110) if p == 'STEAM' else random.uniform(56, 60)) for i, p in enumerate(plats)}
for i, p in enumerate(plats):
    add(t0 + datetime.timedelta(seconds=20 + i * 5), 'SCRIPT', f"HGN 1 player id={i + 1} plat={p}", '  ')
for m in range(1, 46):
    tm = t0 + datetime.timedelta(minutes=m)
    fps, t33, t50, t100, world = DIP.get(m, (60, 0, 0, 0, 1.0))
    ai = 180 if m in DIP else 90
    for k in range(6):
        tt = tm - datetime.timedelta(seconds=60 - k * 10)
        f = fps * random.uniform(.97, 1.0)
        avg = 1000 / f
        mx = avg * random.uniform(1.5, 3) if fps < 60 else random.uniform(18, 40)
        add(tt, 'DEFAULT', f"FPS: {f:.1f}, frame time (avg: {avg:.1f} ms, min: 2.0 ms, max: {mx:.1f} ms, mean: {avg:.1f} ms, "
            f"median: {avg:.1f} ms), Mem: 900000 kB, Player: 30, AI: {ai}, AIChar: 80, Veh: 12 (0), "
            f"Proj (S: 0, M: 0, G: 0 | 0), Streaming(Dynam: 9000, Static: 7000, Disabled: 20 | New: 0, Del: 0, Bump: 0)")
    worst = int(1000 / fps * 2.2) if fps < 60 else random.randint(18, 30)
    n50 = int(fps * 60) if t50 else 0
    n100 = int(fps * 60) if t100 else 0
    add(tm, 'SCRIPT', f"HGN 1 min s=60 frames={int(fps * 60)} worst={worst} n50={n50} n100={n100} hitches={1 if t100 else 0} "
        f"self=4 t33={t33} t50={t50} t100={t100} world={world:.3f} ai={ai} ev=-", '  ')
    if m < 3:
        continue
    for i, p in enumerate(plats):
        b = base[i]
        f = b * random.uniform(.93, 1.02)
        if m in CLIENT_DIP:  # the server dip: everyone stutters with it
            f = min(f, b * CLIENT_DIP[m] * random.uniform(.9, 1.05))
        console_dip = p == 'PSN' and m in (31, 32)
        if console_dip:  # the PlayStation players alone
            f = b * random.uniform(.5, .6)
        n100c = random.randint(3, 12) if (m in CLIENT_DIP or console_dip) else 0
        worst = int(1000 / f * (4 if n100c else 1.6))
        add(tm + datetime.timedelta(seconds=10 + i), 'SCRIPT',
            f"HGN 1 client id={i + 1} plat={p} s=60 frames={int(f * 60)} worst={worst} n50={n100c * 2} n100={n100c} "
            f"low={int(f * .8)} rtt={random.randint(20, 45)} rttmax={random.randint(50, 90)} uloss=0.0 ulossmax=0", '  ')
lines.sort()
with open(sys.argv[1], 'w') as out:
    out.write("\n".join(lines) + "\n")
