# Security-group matrix (Floci 2.5.0, 2026-12-08)

Script: `deploy/floci/experiment-sg-matrix.sh`. Client: **busybox:1.37** task fetching the API's `/health/live`.

| Probe | Result | Meaning |
|---|---|---|
| N non-task container | reachable | CIDR rule admits sources that are not tasks |
| A allowed by group, started after the API | reachable | group reference covers late-arriving tasks |
| B allowed by group, egress revoked | blocked | egress is enforced |
| C not allowed (control) | blocked | per-peer drop works |
| D not allowed, pl-app open to 0.0.0.0/0 | reachable | 0.0.0.0/0 is honoured for tasks |

Cause of the /16 behaviour, from `nft list table inet floci_sg` on the API task:

    ip saddr 172.20.0.8 drop                       <- per-peer rule (client task)
    ip saddr 172.20.0.0/16 tcp dport 8080 accept   <- CIDR rule, evaluated after

RDS: `describe-db-instances` reports security group `sg-00000000`, which does not exist as a group.

## Notes
## Egress to non-task destinations (`experiment-sg-egress.sh`)

| Target | Allow-all egress | Egress limited to floci:4566 and the RDS endpoint |
|---|---|---|
| floci:4566 | connected | connected |
| RDS 172.20.0.2:7001 | connected | connected |
| floci:9 (same IP, other port) | refused | dropped |
| gateway:9 (other IP) | refused | dropped |

Egress is filtered by IP and port. The RDS endpoint shares Floci's address.