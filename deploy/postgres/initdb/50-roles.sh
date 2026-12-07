#!/usr/bin/env bash

: "${DB_MIGRATOR_PASSWORD:?missing}"
: "${DB_API_PASSWORD:?missing}"
: "${DB_SCHEDULER_PASSWORD:?missing}"
: "${DB_WORKER_PASSWORD:?missing}"
: "${DB_CONNECTORS_PASSWORD:?missing}"

psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v dbname="$POSTGRES_DB" \
  -v migrator_password="$DB_MIGRATOR_PASSWORD" \
  -v api_password="$DB_API_PASSWORD" \
  -v scheduler_password="$DB_SCHEDULER_PASSWORD" \
  -v worker_password="$DB_WORKER_PASSWORD" \
  -v connectors_password="$DB_CONNECTORS_PASSWORD" \
  <<'SQL'
CREATE ROLE area_migrator   LOGIN PASSWORD :'migrator_password';
CREATE ROLE area_api        LOGIN PASSWORD :'api_password';
CREATE ROLE area_scheduler  LOGIN PASSWORD :'scheduler_password';
CREATE ROLE area_worker     LOGIN PASSWORD :'worker_password';
CREATE ROLE area_connectors LOGIN PASSWORD :'connectors_password';

REVOKE ALL ON DATABASE :"dbname" FROM PUBLIC;
REVOKE ALL ON DATABASE postgres FROM PUBLIC;
REVOKE ALL ON DATABASE template1 FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM PUBLIC;

GRANT CONNECT ON DATABASE :"dbname"
  TO area_migrator, area_api, area_scheduler, area_worker, area_connectors;
GRANT USAGE ON SCHEMA public
  TO area_api, area_scheduler, area_worker, area_connectors;
GRANT USAGE, CREATE ON SCHEMA public TO area_migrator;
GRANT CREATE ON DATABASE :"dbname" TO area_migrator;
SQL
