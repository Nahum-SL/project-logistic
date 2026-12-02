Muestra el nombre y estado de los contenedores
```bash
docker ps --format '{{.Names}}\t{{.Status}}' | grep -i -E 'floci|rds'
```


Entrar al contenedor `floci-aws-rds-db....` como RDS_MASTER_USER
```bash
docker exec -it \
    floci-aws-rds-db-957BA4118AAF475BAA4514FF-082dcd \
    mariadb \
    -h 127.0.0.1 \
    -P 3306 \
    -u "$RDS_MASTER_USER" \
    -p \
    project_logistic
```

### Verificar

```bash
SELECT
    VERSION() AS version,
    DATABASE() AS current_database,
    USER() AS connected_user,
    CURRENT_USER() AS authenticated_account;
```

### Luego
```bash
SHOW TABLES;
```

### Para revisar el problema de documentos duplicados:
```bash
SELECT
    storage_key,
    COUNT(*) AS occurrences
FROM documents
WHERE storage_key IS NOT NULL
GROUP BY storage_key
HAVING COUNT(*) > 1;
```
Si no devuelve nada, no existen documentos duplicados