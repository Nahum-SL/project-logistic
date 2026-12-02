```bash
set -a
source .env.migrate
set +a
```

```bash
migrate \
    -path migrations \
    -database "$MIGRATE_DATABASE_URL" \
    -verbose \
    up
```

# Verificar la aplicacion aplicada
```bash
migrate \
    -path migrations \
    -database "$MIGRATE_DATABASE_URL" \
    version
```

# Verificar en mariadb - projec-logistic
```bash
cd ~/infra/mariadb/project-logistic

docker compose exec mariadb mariadb \
    -u project_logistic_app -p \
    project_logistic
```

- Dentro de MariaDB:
```bash
SHOW TABLES;

SELECT version, dirty
FROM schema_migrations;
```

# 5. Recordatorio sobre rollback
```bash
migrate \
    -path migrations \
    -database "$MIGRATE_DATABASE_URL" \
    down 1
```



# No debes confundir:
- 4566: endpoint de AWS API de Floci.
- 7001: puerto de proxy RDS que Claude está indicando.
- 3307: MariaDB local dedicada que acabamos de configurar.


===========================
Migration RDS - floci
===========================
La migración crea un índice (DDL), así que usa las credenciales master: RDS_MASTER_USER y RDS_MASTER_PASSWORD. El usuario de aplicación (RDS_APP_USER) no tiene permisos de ALTER y solo lo usa la API. Cárgalas del mismo env file donde las definiste al crear la instancia:
```bash
cd ~/projects/yonda/project-logistic/backend
set -a; source <tu-env-file-de-floci>; set +a
: "${RDS_MASTER_USER:?}" "${RDS_MASTER_PASSWORD:?}"

# 1. Revisa duplicados (el smoke pudo dejarlos). Debe devolver 0 filas.
mariadb -h 127.0.0.1 -P 7001 -u "$RDS_MASTER_USER" -p"$RDS_MASTER_PASSWORD" project_logistic \
  -e "SELECT storage_key, COUNT(*) c FROM documents WHERE storage_key IS NOT NULL GROUP BY storage_key HAVING c > 1;"

# 2. Migra
migrate -path migrations \
  -database "mysql://${RDS_MASTER_USER}:${RDS_MASTER_PASSWORD}@tcp(127.0.0.1:7001)/project_logistic" \
  -verbose up
```