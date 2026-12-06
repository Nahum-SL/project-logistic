## Flujo experimental
1. Crear un Security Group
   
   pl-exp-open, asociado a una VPC.
2. Autorizar tráfico entrante
   
   TCP, puerto 8080, origen 0.0.0.0/0.
3. Ejecutar una tarea ECS Fargate
   
   Con awsvpc, subnet seleccionada y el nuevo Security Group.
4. Probar conectividad desde Docker
   
   curl contra la IP privada de cada contenedor.
5. Inspeccionar las reglas del firewall
   
   nft list ruleset dentro del contenedor experimental.
6. Consultar los logs de la aplicación
   
   Confirmar que el servidor HTTP inició en :8080.

## La observación central:

| Destino | Resultado | Interpretación inicial |
| :--- | :--- | :--- |
| Servicio con SG predeterminado | `HTTP 000, exit 28` | No se obtuvo respuesta HTTP dentro del timeout |
| Tarea experimental | `HTTP 200, exit 0` | El endpoint respondió correctamente |

Esto demuestra que, en ese experimento, la diferencia de reglas de seguridad coincide con la diferencia de conectividad observada.

Todavía no demuestra que Floci reproduzca exactamente el comportamiento de AWS Security Groups en todos los escenarios.
2. ## Conceptos de redes que aparecen en tus salidas
Vamos a descomponerlos en orden de importancia.

### 2.1. IP Address, IPv4 y CIDR
En tu experimento aparecen estas direcciones:
```bash
172.20.0.5
172.20.0.8
0.0.0.0/0
169.254.169.254
127.0.0.1
```

## Todas son direcciones IPv4, pero representan conceptos diferentes.
| Dirección | Concepto | Significado |
| :--- | :--- | :--- |
| `172.20.0.5` | Private IPv4 | IP privada de otro contenedor |
| `172.20.0.8` | Private IPv4 | IP del contenedor experimental |
| `0.0.0.0/0` | CIDR | Cualquier dirección IPv4 de origen |
| `169.254.169.254` | Link-local | Dirección utilizada por AWS para Instance Metadata Service |
| `127.0.0.1` | Loopback | La propia máquina o network namespace |

¿Qué significa CIDR?
CIDR significa Classless Inter-Domain Routing.

Por ejemplo:
```bash
172.20.0.0/16
```

### Significa que los primeros 16 bits identifican el prefijo de red.

En este caso:
- Network address: 172.20.0.0
- Máscara: 255.255.0.0
- Rango: 172.20.0.0 hasta 172.20.255.255
- Cantidad total: 65 536 direcciones.
Y cuando utilizas:

```bash
--cidr 0.0.0.0/0
```
Estás permitiendo cualquier dirección IPv4 como origen para la regla que estás creando.

Pero atención: no estás permitiendo cualquier tráfico. Tu regla también especifica protocolo y puerto:
```bash
--protocol tcp --port 8080 --cidr 0.0.0.0/0
```

Su interpretación es:
Permitir conexiones TCP cuyo destino sea el puerto 8080, independientemente de la dirección IPv4 de origen.

Esto no significa que el servicio esté necesariamente expuesto a Internet. Para que sea accesible desde Internet también necesitas una ruta de red adecuada, una dirección pública cuando corresponda y los demás controles de conectividad.
2.2. TCP, puertos y sockets
Tu aplicación Go está escuchando en: