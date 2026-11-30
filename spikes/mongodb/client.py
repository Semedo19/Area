"""MongoDB persistence PoC: the client scenario shared by the three PoCs.

Prints one line per step (OK / ÉCHEC) and exits with 1 if a step fails.
The database address is read from DATABASE_URL, which must name the database
(mongodb://user:password@host:port/area).
"""

import os
import sys
import uuid
from datetime import datetime, timezone

from pymongo import MongoClient
from pymongo.database import Database
from pymongo.errors import DuplicateKeyError, PyMongoError

SERVER_SELECTION_TIMEOUT_MS = 5000
EVENT_UNIQUE_INDEX = "events_service_external_id_unique"

STEPS = (
    "1. Connexion avec l'utilisateur applicatif",
    "2. Création d'un utilisateur",
    "3. Enregistrement d'un workflow (1 trigger + 5 réactions)",
    "4. Relecture du workflow et ordre des nœuds",
    "5. Même événement inséré deux fois, second refusé par la base",
    "6. Suppression de l'utilisateur, effet sur son workflow",
)

TRIGGER = {
    "id": "trigger",
    "type": "trigger",
    "service": "github",
    "name": "new_issue",
    "params": {"repository": "area/poc"},
}

# Five reactions, not four: the model must not encode 4 as a maximum.
REACTIONS = tuple(
    {
        "id": f"node_{position}",
        "type": "reaction",
        "service": service,
        "name": name,
        "params": {"text": "New issue: {{ trigger.title }}"},
    }
    for position, (service, name) in enumerate(
        (
            ("discord", "send_message"),
            ("gmail", "send_email"),
            ("google_drive", "create_file"),
            ("slack", "post_message"),
            ("github", "add_label"),
        ),
        start=1,
    )
)


class StepFailed(Exception):
    """A step ran but did not produce the expected result."""


class ScenarioAborted(Exception):
    """A step failed: the following steps depend on it and are not run."""

    def __init__(self, step_index: int) -> None:
        super().__init__(step_index)
        self.step_index = step_index


def now() -> datetime:
    return datetime.now(timezone.utc)


def run_step(step_index: int, action):
    """Run one step, print its line, return its value or abort the scenario."""
    label = STEPS[step_index]
    try:
        value, detail = action()
    except (StepFailed, PyMongoError) as error:
        print(f"ÉCHEC  {label} : {error}")
        raise ScenarioAborted(step_index) from error
    print(f"OK     {label} : {detail}")
    return value


def connect(database_url: str | None) -> tuple[Database, str]:
    if not database_url:
        raise StepFailed("variable d'environnement DATABASE_URL absente")
    client = MongoClient(
        database_url,
        serverSelectionTimeoutMS=SERVER_SELECTION_TIMEOUT_MS,
        tz_aware=True,
    )
    try:
        return check_authenticated(client)
    except (StepFailed, PyMongoError):
        client.close()
        raise


def check_authenticated(client: MongoClient) -> tuple[Database, str]:
    database = client.get_default_database()
    database.command("ping")
    status = database.command("connectionStatus")
    users = [user["user"] for user in status["authInfo"]["authenticatedUsers"]]
    if not users:
        raise StepFailed("connecté sans être authentifié")
    return database, f"base {database.name}, authentifié comme {', '.join(users)}"


def create_user(database: Database, run_id: str) -> tuple[object, str]:
    user = {
        "email": f"poc-{run_id}@example.test",
        "display_name": "PoC MongoDB",
        "created_at": now(),
    }
    result = database.users.insert_one(user)
    return result.inserted_id, f"_id {result.inserted_id}"


def save_workflow(database: Database, owner_id: object) -> tuple[object, str]:
    workflow = {
        "owner_id": owner_id,
        "name": "Issue GitHub vers 5 réactions",
        "enabled": True,
        # The whole chain is one document: written atomically, no transaction.
        "nodes": [TRIGGER, *REACTIONS],
        "created_at": now(),
    }
    result = database.workflows.insert_one(workflow)
    return result.inserted_id, f"_id {result.inserted_id}, {len(REACTIONS)} réactions"


def check_node_order(database: Database, workflow_id: object) -> tuple[None, str]:
    workflow = database.workflows.find_one({"_id": workflow_id})
    if workflow is None:
        raise StepFailed(f"workflow {workflow_id} introuvable")
    expected = [node["id"] for node in (TRIGGER, *REACTIONS)]
    actual = [node["id"] for node in workflow["nodes"]]
    if actual != expected:
        raise StepFailed(f"ordre lu {actual}, attendu {expected}")
    types = [node["type"] for node in workflow["nodes"]]
    if types != ["trigger", *["reaction"] * len(REACTIONS)]:
        raise StepFailed(f"types lus {types}")
    return None, " → ".join(actual)


def insert_event_twice(database: Database, run_id: str) -> tuple[None, str]:
    occurrence = {"service": "github", "external_id": f"issue-{run_id}"}
    # insert_one adds an _id to the dict it receives: each insert gets a fresh
    # dict, otherwise the second one would collide on _id, not on our index.
    database.events.insert_one({**occurrence, "received_at": now(), "payload": {}})
    try:
        database.events.insert_one({**occurrence, "received_at": now(), "payload": {}})
    except DuplicateKeyError as error:
        key_pattern = (error.details or {}).get("keyPattern")
        if EVENT_UNIQUE_INDEX not in str(error):
            raise StepFailed(f"doublon refusé par un autre index : {key_pattern}") from error
        return None, f"second refusé (E11000, index {EVENT_UNIQUE_INDEX})"
    raise StepFailed("le second événement a été accepté")


def delete_owner(database: Database, user_id: object, workflow_id: object) -> tuple[None, str]:
    result = database.users.delete_one({"_id": user_id})
    if result.deleted_count != 1:
        raise StepFailed(f"utilisateur {user_id} non supprimé")
    if database.workflows.find_one({"_id": workflow_id}) is None:
        return None, "workflow supprimé en cascade"
    # No foreign key in MongoDB: nothing stops the delete, nothing follows it.
    return None, f"workflow {workflow_id} orphelin, son owner_id ne pointe plus sur rien"


def main() -> int:
    run_id = uuid.uuid4().hex[:8]
    database = None
    try:
        database = run_step(0, lambda: connect(os.environ.get("DATABASE_URL")))
        user_id = run_step(1, lambda: create_user(database, run_id))
        workflow_id = run_step(2, lambda: save_workflow(database, user_id))
        run_step(3, lambda: check_node_order(database, workflow_id))
        run_step(4, lambda: insert_event_twice(database, run_id))
        run_step(5, lambda: delete_owner(database, user_id, workflow_id))
    except ScenarioAborted as aborted:
        for label in STEPS[aborted.step_index + 1 :]:
            print(f"ÉCHEC  {label} : non exécutée, une étape précédente a échoué")
        return 1
    finally:
        if database is not None:
            database.client.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
