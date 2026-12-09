# Networking Architecture

## Scope

This document describes how the components of `project-logistic` reach each other: the Docker networks used today (Local and Floci), what is exposed outside them, and the network design proposed for AWS.

Deployment resources are described in `deployment-architecture.md`. Commands, experiments and troubleshooting for Docker networking are in `docs/infraestructure/docker-networking.md`.

Status terms follow `README.md` (`Implemented`, `Verified`, `Deployed`, `Planned`). Verification always names the environment.

Reviewed against `main` on 2026-12-02. The current topology is drawn in `diagram/networking.mmd`.

**Part 1 describes what exists. Part 2 is a proposal: nothing in it has been deployed or validated.**

---

# Part 1: Current networking (Local and Floci)

## Networks

| Network | Created by | Members | Purpose |
|---|---|---|---|
| `yonda-net` | Outside this repo (external network) | API container from `compose.yaml`, the MariaDB container `project-logistic-db` | Local API to local database |
| `floci-net` | `deploy/floci/compose.yaml` | Floci, the RDS container, the ECR registry, the ECS task containers, Floci's credentials proxy; the local API is also attached | Everything that talks to the emulated AWS services |
| Per-VPC network (`172.31.0.0/16`) | Floci, for the emulated default VPC | ECS task containers | Emulates the VPC network interface of an `awsvpc` task |

Status: Implemented, Verified (Local, Floci).

Name resolution is Docker's embedded DNS, which resolves container names **only between containers that share a user-defined network**. The hostname `floci` (set with `FLOCI_HOSTNAME`) resolves on `floci-net`. For that reason the local API has to be attached to `floci-net` to use the emulated S3, and the ECS task reaches RDS and S3 by `floci`, not by IP.

Docker Compose `depends_on: service_healthy` does not work between separate Compose projects (the local API and Floci). Startup order is handled by the restart policy.

## Communication paths

| From | To | Address | Protocol |
|---|---|---|---|
| Developer (host) | Local API | `127.0.0.1:8080` | HTTP |
| Developer (host) | Floci AWS API | `127.0.0.1:4566` | HTTP |
| Developer (host) | RDS through the Floci proxy | `127.0.0.1:7001-7099` | MariaDB |
| Local API | Local MariaDB | `project-logistic-db:3306` over `yonda-net` | MariaDB |
| Local API | Emulated S3 | `http://floci:4566` over `floci-net` | HTTP |
| ECS task | RDS | `floci:7001` (the Floci proxy) | MariaDB |
| ECS task | S3 and Secrets Manager | `http://floci:4566` | HTTP |
| ECS task | Task-role credentials | The credentials endpoint Floci injects in the task | HTTP |
| ECS task | ECR | Registry on `floci-net` | HTTP |
| Developer or smoke script | ECS task API | The task container's address on `floci-net`, port 8080 | HTTP |
| Client | S3, presigned URL | `http://localhost:4566/...` | HTTP |

Notes:

- The RDS endpoint Floci returns is the IP of the Floci container, so clients use `floci:7001` by name. The database sees the **Floci proxy's address**, not the client's, so host-based account restrictions cannot rely on the real client address.
- Presigned URLs carry the public endpoint (`S3_PUBLIC_ENDPOINT`, `http://localhost:4566`) because the client that uses them is outside Docker. The API's own S3 calls use the internal endpoint (`S3_ENDPOINT`, `http://floci:4566`).
- The ECS task has no published port. It is reached through its container address, which changes on every deployment; `deploy/ecs/deploy.sh` looks it up.

## Exposure

Everything published on the host is bound to `127.0.0.1`: the local API (`8080`), the Floci AWS API (`4566`) and the RDS proxy ports (`7001-7099`). Nothing is reachable from outside the workstation. Floci mounts the Docker socket, which is root-equivalent on the host, so this setup must not leave a development machine.

## Security controls

| Control | Status |
|---|---|
| Published ports bound to loopback only | Implemented, Verified (Local, Floci) |
| Database reachable only through Docker networks and loopback ports | Implemented, Verified (Local, Floci) |
| Application database account separate from migrator and master accounts | Implemented, Verified (Local, Floci) |
| Security group filtering on awsvpc tasks: ingress by CIDR and source group, egress, start order | Implemented in Floci (opt-in). Verified (Floci, 2026-12-08). A CIDR narrower than 0.0.0.0/0 does not admit other tasks. RDS security groups not modelled. egress verified for non-task destinations (Floci, 2026-12-08). **Not verified on AWS** |
| TLS between the application and the database | Not implemented |
| TLS on any HTTP path | Not implemented (HTTP everywhere) |
| `pl-app` egress limited to the storage and database endpoints | Implemented (`deploy/ecs/bootstrap-network.sh`). Verified (Floci, 2026-12-08): the task's egress chain holds only the Floci:4566 and Floci:7001 rules and the deployment smoke test passes (109/109). AWS equivalent (3306 to the database group by reference, 443 to S3 through an endpoint or NAT) **Planned; not verified on AWS** |


## Quirks already observed

The DNS and routing behaviors found while building this (BusyBox `nslookup` with a Tailscale search domain, bridge networks reported as `linkdown` when empty, the Docker address of Floci's containers) are written up in `docs/infraestructure/docker-networking.md`.

---

# Part 2: Target design for AWS (Planned, proposal)

Nothing below exists yet. It is the design to implement and to draw in `diagram/networking-aws.drawio.svg`; each item should be revised as the networking study progresses and recorded in an ADR when it becomes a decision.

## Layout

One VPC across two Availability Zones, with three tiers of subnets:

| Tier | Contains | Route to the internet |
|---|---|---|
| Public subnets | Application Load Balancer | Internet gateway |
| Private application subnets | ECS tasks (no public IP) | Outbound only, through the option chosen below |
| Private data subnets | RDS | None |

The VPC range should not overlap with the ranges already in use on the workstation: the Docker networks (`172.x`), the Floci default VPC (`172.31.0.0/16`) and Tailscale. A `10.x` range avoids all of them.

## Security groups

Each tier accepts traffic only from the tier in front of it, referencing security groups instead of address ranges:

| Security group | Inbound | Outbound |
|---|---|---|
| ALB | 443 from the internet (80 only to redirect) | 8080 to the application group |
| Application | 8080 from the ALB group only | HTTPS to AWS services; 3306 to the database group |
| Database | 3306 from the application group only | None needed |

The database is created without public accessibility and in a subnet group made of the private data subnets.

## Decisions still open

| Decision | Options | Trade-off |
|---|---|---|
| How private tasks reach AWS services (ECR, Secrets Manager, CloudWatch Logs, S3) | **NAT gateway**, or **VPC endpoints** (a free gateway endpoint for S3; interface endpoints for ECR, Secrets Manager and Logs) | A NAT gateway is simple but has a fixed monthly cost plus data processing and allows any outbound traffic. Interface endpoints cost per endpoint per AZ, but keep traffic inside AWS and allow a tighter outbound policy. This is a candidate ADR |
| Number of Availability Zones | One or two | Two gives resilience for the load balancer and the tasks, and Multi-AZ for the database later; it increases cost |
| Domain and certificate | A domain with an ACM certificate on the ALB, or HTTP only | HTTPS needs a domain. Without it, TLS cannot be terminated at the load balancer |
| ALB health check path | `/health/live` or `/health/ready` | `/health/ready` checks the database. Using it would take every task out of rotation during a database blip. `/health/live` is the safer choice for the load balancer |

## S3 and presigned URLs

On AWS the S3 endpoint variables stay empty and the AWS default regional endpoint is used.

- The API's own S3 calls (`HeadObject`) go through the route chosen above (gateway endpoint or NAT).
- A client's presigned `PUT` and `GET` go to the **public** S3 endpoint over the internet, regardless of the VPC.
- Because of that, a bucket policy that only allows requests coming from the VPC endpoint (`aws:SourceVpce`) would **break client uploads and downloads**. Restrict by identity and TLS instead, as listed in `docs/infraestructure/s3-documents-production.md`.

## Open questions

- Does Floci enforce security groups? An experiment is needed before relying on it to rehearse the design above.
- Does Floci reproduce the interaction of the load balancer with ECS services? The current service has no load balancer.
- Which of the options in the table above is chosen, and for which environment (a development account can use a cheaper option than production).

## Related documents

- `diagram/networking.mmd`: current Docker topology.
- `deployment-architecture.md`: resources and deployment flow.
- `document-storage-architecture.md`: S3 access and permissions.
- `docs/infraestructure/docker-networking.md`: Docker networking experiments and quirks.
