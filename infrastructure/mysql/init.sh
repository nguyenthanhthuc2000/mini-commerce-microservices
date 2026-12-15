#!/bin/bash
# Runs once, when the MySQL volume is empty. One database and one user per service.
set -euo pipefail

create_service_db() {
  local db="$1" user="$2" password="$3"
  MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql --protocol=socket -uroot <<SQL
CREATE DATABASE \`${db}\` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER '${user}'@'%' IDENTIFIED BY '${password}';
GRANT ALL PRIVILEGES ON \`${db}\`.* TO '${user}'@'%';
SQL
}

create_service_db auth_db auth_user "$AUTH_DB_PASSWORD"
create_service_db product_db product_user "$PRODUCT_DB_PASSWORD"
