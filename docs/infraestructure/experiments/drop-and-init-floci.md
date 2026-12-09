```bash
ocker stop project-logistic-api
docker ps -a --filter name=floci-aws -q | xargs -r docker rm -f
docker volume ls | grep -i floci
cd ~/projects/yonda/project-logistic/deploy/floci
export FLOCI_VERSION=2.5.0 DOCKER_GID="$(stat -c %g /var/run/docker.sock)"
docker compose down -v                                              # para Floci y borra floci_floci-data
docker ps -a --filter name=floci-aws -q | xargs -r docker rm -f    # lo que Floci creó
docker volume ls -q | grep -E '^floci-aws-' | xargs -r docker volume rm
docker volume ls | grep -i floci                                    # debe quedar vacío
docker ps --format '{{.Names}}'      
```

### GUIA -> `docs/infraestructure/deploy-runbook.md`
```bash
# 1. dejar Floci realmente limpio (los comandos corregidos de arriba)
# 2. copiar el nuevo bootstrap-network.sh y reconstruir con el runbook, pasos 1 a 10
# 3. la prueba de idempotencia que antes no existía: ejecutar la red DOS veces
deploy/ecs/bootstrap-network.sh
deploy/ecs/bootstrap-network.sh
# 4. comparar con la foto de antes
deploy/ecs/describe-environment.sh > /tmp/after.txt
diff ~/before-floci.txt /tmp/after.txt
```

