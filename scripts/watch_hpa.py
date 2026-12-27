#!/usr/bin/env python3
"""Usage: python3 scripts/watch_hpa.py evidence/hpa.txt 330"""
import datetime, os, pathlib, subprocess, sys, time
path=pathlib.Path(sys.argv[1]); duration=int(sys.argv[2]) if len(sys.argv)>2 else 330
path.parent.mkdir(parents=True,exist_ok=True)
deadline=time.monotonic()+duration
with path.open('w') as f:
    while time.monotonic()<deadline:
        f.write(datetime.datetime.now(datetime.timezone.utc).isoformat()+'\n');f.flush()
        for args in [['get','hpa'],['top','pods']]:
            subprocess.run(['kubectl','-n','telemetry',*args],stdout=f,stderr=f,timeout=15,check=False)
        f.flush();time.sleep(10)
