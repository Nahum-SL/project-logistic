1. ## Información de la red Docker
```bash
docker network inspect floci-net \
  --format '{{json .IPAM.Config}}'
```

Esto nos permitirá conocer el CIDR de la red.

2. ## Interfaces y direcciones IP
```bash
ip -br addr
```

3. ## Tabla de rutas
```bash
ip route
```

4. ## Reglas completas del firewall experimental
```bash
docker exec "floci-aws-sg-$EXP_ID" nft list ruleset
```

Esta vez no utilices head -40: necesitamos observar también toda la cadena egress.

5. ## Puertos que escucha tu aplicación
```bash
docker exec "floci-aws-sg-$EXP_ID" ss -lntp
```