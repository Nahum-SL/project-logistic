===================================================
6. ## Un concepto clave: las capas de diagnóstico
===================================================
Tu experimento permite introducir una regla profesional de troubleshooting.

Cuando una conexión falla, no empieces modificando Security Groups a ciegas.

Investiga por capas:
Diagnóstico de una conexión TCP
1. *Aplicación*
   ¿El servidor está escuchando? ¿En qué IP y puerto?

2. *Transporte*
   ¿TCP puede establecer el handshake?

3. *Firewall*
   ¿Las reglas de ingress y egress permiten los paquetes?

4. *Routing*
   ¿Existe una ruta hacia el destino?

5. *Red física o virtual*
   ¿Las interfaces, bridges y enlaces están operativos?

6. *DNS*
   ¿El nombre se resuelve a la dirección esperada?

En la práctica, DNS puede ser el primer problema que investigas si te conectas por hostname; no existe una obligación de seguir siempre este orden. Lo importante es aislar la capa que falla.

## Una herramienta muy útil para este proceso es:
```bash
curl -v --connect-timeout 3 http://172.20.0.8:8080/health/live
```


`-v` permite observar más información sobre la conexión.

Y para comprobar únicamente `TCP`, sin hacer una petición `HTTP`:
```bash
nc -vz -w 3 172.20.0.8 8080
```

Esto permite separar el problema de conectividad TCP del comportamiento HTTP de tu aplicación.