import os
import sys
from urllib.parse import urlparse

import pymysql

ok = True

def step(name, success):
    global ok
    ok = ok and success
    print(("OK " if success else "FAIL ") + name)

url = urlparse(os.environ["DATABASE_URL"])
conn = pymysql.connect(
    host=url.hostname,
    port=url.port or 3306,
    user=url.username,
    password=url.password,
    database=url.path.lstrip("/"),
    autocommit=True,
)
cur = conn.cursor()
step("connexion", True)

cur.execute("INSERT INTO users (email) VALUES (%s)", ("poc@example.test",))
user_id = cur.lastrowid
step("user", True)

cur.execute("INSERT INTO workflows (user_id, name) VALUES (%s, %s)", (user_id, "poc"))
workflow_id = cur.lastrowid
nodes = [("trigger", "timer")] + [("reaction", f"reaction_{i}") for i in range(1, 6)]
for position, (kind, node_type) in enumerate(nodes):
    cur.execute(
        "INSERT INTO nodes (workflow_id, position, kind, type) VALUES (%s, %s, %s, %s)",
        (workflow_id, position, kind, node_type),
    )
step("workflow", True)

cur.execute(
    "SELECT kind, type FROM nodes WHERE workflow_id = %s ORDER BY position",
    (workflow_id,),
)
step("ordre", list(cur.fetchall()) == nodes)

cur.execute("INSERT INTO events (service, external_id) VALUES ('github', %s)", (str(workflow_id),))
try:
    cur.execute("INSERT INTO events (service, external_id) VALUES ('github', %s)", (str(workflow_id),))
    step("doublon", False)
except pymysql.err.IntegrityError:
    step("doublon", True)

sys.exit(0 if ok else 1)
