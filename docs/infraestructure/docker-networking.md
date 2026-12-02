
```bash
docker network ls
docker network inspect floci-net --format '{{(index .IPAM.Config 0).Subnet}}'
docker run --rm --network floci-net busybox nslookup floci     # resuelve por nombre
docker run --rm --network yonda-net busybox nslookup floci      # ¿resuelve? (no debería)
ip addr show eth0; ip route     
```

# Una lectura útil de tu docker ps: 
la columna *PORTS* muestra tres casos distintos de exposición.

**127.0.0.1:4566->4566**: publicado en el host, solo por loopback (Floci).
**3306/tcp sin flecha (el RDS de Floci)**: el puerto *existe* solo dentro de la *red Docker*; desde *WSL* *no* se puede *llegar directamente*, solo a través del *proxy* de *Floci* en *7001*.

**127.0.0.1:5100->5000 (registro ECR de apoyo)**: publicado en un puerto distinto del interno.


# Material para tus notas de redes, de esta salida:
# 29/11/2026
El '172.20.0.2' del error es la IP de floci, no la de la tarea. 
La base de datos solo ve al proxy, que reenvía la conexión. 
Por eso en MariaDB todas las conexiones por ese camino vienen "desde Floci", y en un RDS real, en cambio, verías la IP de cada cliente. Es relevante para auditoría y para el host de las cuentas ('app'@'%').

La VPC emulada es una red Docker real: 172.31.0.0/16. 
Es el CIDR de la VPC por defecto. 
Dentro de ella, las subredes /20 que vimos (172.31.0.0/20, 172.31.16.0/20…) son un reparto lógico de Floci, pero Docker solo tiene una red. 
Hoy esa red solo contiene a floci (172.31.0.2); la tarea se unirá mientras viva. 

Floci está en dos redes a la vez (floci-net y la de la VPC): actúa de puente entre la tarea y la base, igual que haría un router.
Las tareas detenidas desaparecen de docker ps -a, pero sus logs persisten en CloudWatch. Por eso pudimos diagnosticar después. Los demás contenedores Exited de tu salida son de tus otros laboratorios, no de este.



# Detener una tarea example:
```bash
aws ecs stop-task --cluster project-logistic --task "$TASK" \
  --reason "replaced by service" --query 'task.lastStatus'
```

```bash
aws ecs list-tasks --cluster project-logistic
```