#!/bin/sh
# Runs once, when the PostgreSQL volume is empty. One database and one user per service.
set -eu

create_service_db() {
  psql -v ON_ERROR_STOP=1 -v db="$1" -v user="$2" -v password="$3" -U postgres -d postgres <<'SQL'
CREATE ROLE :"user" LOGIN PASSWORD :'password';
CREATE DATABASE :"db" OWNER :"user";
-- By default every role may connect to every database
REVOKE CONNECT, TEMPORARY ON DATABASE :"db" FROM PUBLIC;
SQL
}

create_service_db order_db order_user "$ORDER_DB_PASSWORD"
create_service_db inventory_db inventory_user "$INVENTORY_DB_PASSWORD"
