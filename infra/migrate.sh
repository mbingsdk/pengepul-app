#!/bin/sh
set -eu
# lib/pq reads PGUSER and PGPASSWORD from the environment, keeping credentials
# out of the command-line URL. The database name is a local development identifier.
exec migrate -path /migrations -database "postgres://postgres:5432/$PGDATABASE?sslmode=disable" "$@"
