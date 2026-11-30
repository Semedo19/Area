import os
import sys

import psycopg

ok = True


def step(name, success):
    global ok
    ok = ok and success
    print(("OK " if success else "ÉCHEC ") + name)


conn = psycopg.connect(os.environ["DATABASE_URL"], autocommit=True)
step("connexion", True)

user_id = conn.execute(
    "INSERT INTO users (email) VALUES (%s) RETURNING id", ("poc@example.test",)
).fetchone()[0]
step("user", True)

workflow_id = conn.execute(
    "INSERT INTO workflows (user_id, name) VALUES (%s, %s) RETURNING id",
    (user_id, "poc"),
).fetchone()[0]
nodes = [("trigger", "timer")] + [("reaction", f"reaction_{i}") for i in range(1, 6)]
for position, (kind, node_type) in enumerate(nodes):
    conn.execute(
        "INSERT INTO nodes (workflow_id, position, kind, type) VALUES (%s, %s, %s, %s)",
        (workflow_id, position, kind, node_type),
    )
step("workflow", True)

rows = conn.execute(
    "SELECT kind, type FROM nodes WHERE workflow_id = %s ORDER BY position",
    (workflow_id,),
).fetchall()
step("ordre", rows == nodes)

conn.execute("INSERT INTO events (service, external_id) VALUES ('github', %s)", (str(workflow_id),))
try:
    conn.execute("INSERT INTO events (service, external_id) VALUES ('github', %s)", (str(workflow_id),))
    step("doublon", False)
except psycopg.errors.UniqueViolation:
    step("doublon", True)


sys.exit(0 if ok else 1)
