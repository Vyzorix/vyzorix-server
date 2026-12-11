#!/usr/bin/env python3
import glob, json, re, sqlite3, sys

directory = sys.argv[1]
log = open(f"{directory}/load.log").read()
match = re.search(r"FINAL connected=(\d+) sent=(\d+) errors=(\d+)", log)
sent = int(match.group(2)) if match else 0
connected = int(match.group(1)) if match else 0
errors = int(match.group(3)) if match else -1

total = 0
for path in sorted(glob.glob(f"{directory}/vyzorix_shard_*.db")):
    con = sqlite3.connect(path)
    total += con.execute("SELECT COUNT(*) FROM telemetry").fetchone()[0]
    con.close()

result = {"connected": connected, "sent": sent, "errors": errors, "persisted": total, "delta": sent - total}
print(json.dumps(result))
sys.exit(0 if total == sent and errors == 0 else 1)
