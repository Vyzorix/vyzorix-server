#!/usr/bin/env python3
import json, sqlite3, sys, time, uuid

db, devices, orgs = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
con = sqlite3.connect(db)
cur = con.cursor()
now = int(time.time() * 1000)
user = str(uuid.uuid4())

cur.execute("INSERT INTO users(id,email,name,email_verified,instance_role,created_at,updated_at) VALUES(?,?,?,?,?,?,?)",
            (user, "soak@test.local", "Soak", 1, "none", now, now))

per = max(1, devices // orgs)
rows = []
for o in range(orgs):
    org = str(uuid.uuid4())
    cur.execute("INSERT INTO organizations(id,name,created_by,created_at,updated_at,is_active,max_members) VALUES(?,?,?,?,?,?,?)",
                (org, f"Soak Org {o}", user, now, now, 1, 100000))
    cur.execute("INSERT INTO organization_members(id,organization_id,user_id,role,joined_at,status) VALUES(?,?,?,?,?,?)",
                (str(uuid.uuid4()), org, user, "super_admin", now, "active"))
    for d in range(per):
        dev = str(uuid.uuid4())
        rows.append((dev, f"fcm-{o}-{d}", 1, now, now, now, now, org, user, f"soak-{o}-{d}", 1, "", "0.0.0-sim"))

cur.executemany("INSERT INTO devices(id,firebase_install_id,online,registered_at,last_seen,created_at,updated_at,organization_id,user_id,device_name,tier,public_key,app_version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", rows)
con.commit()
open("/tmp/vyz_soak_devices.txt", "w").write("\n".join(r[0] for r in rows))
print(json.dumps({"devices": len(rows), "orgs": orgs}))
