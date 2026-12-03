# ADR-001: Modular monolith

- **Status:** Accepted
- **Date recorded:** 2026-12-03 (the structure was adopted at the start of the project; this record was written afterwards)
- **Scope:** `backend/`

> Review note: the context and the alternatives below are reconstructed from how the project has been built and discussed. Edit them if the original reasoning was different. The evidence section was verified against the code.

## Context

`project-logistic` manages suppliers, purchases, vehicles and the documents that belong to them. It is built by one developer as a learning project in backend engineering and infrastructure, with the goal of deploying it on AWS.

The domain is small and its parts are closely related: documents attach to purchases and vehicles, vehicles come from purchase items, purchases belong to suppliers. Operations such as creating a document with its links must be atomic. There is a single database and no team boundaries to respect.

## Decision

1. **One deployable.** The backend is a single Go binary, built into one container image.
2. **Business modules are separate packages** under `internal/` (`suppliers`, `purchases`, `vehicles`, `documents`), each with the same layers: handler, service, repository and model.
3. **Modules do not import each other.** They depend only on shared platform packages (`internal/platform/...`).
4. **Wiring happens in one place**, `cmd/api`, which builds each module and passes the handlers to the HTTP server.
5. **All modules share one MariaDB database**, with foreign keys between their tables.

## Alternatives considered

| Alternative | Why it was not chosen |
|---|---|
| Microservices, one per module | Network calls and separate deployments for a domain this size would add distributed transactions, service discovery, several pipelines and more infrastructure, with no scaling or team need to justify them |
| Monolith organized by technical layer (`handlers/`, `services/`, `repositories/`) | Everything about one feature is spread across three places, and nothing separates the business areas, so dependencies between them grow unchecked |
| Monolith without internal boundaries | Easy to start, but harder to reason about, test in isolation and split later |

## Consequences

**Benefits**

- One image, one deployment and one database to operate.
- Transactions that span a module's tables are local and simple.
- Each module can be understood, tested and documented on its own.
- A module can be extracted into a service later with limited effort, because it has no code dependency on the others.

**Costs and limits**

- **The shared database couples the modules at the data level.** Foreign keys connect their tables, and `documents` reads the parent tables of purchases and vehicles. Extracting a module would mean replacing those with API calls or other mechanisms.
- **The boundary is a convention.** Go's `internal/` rule does not stop one module from importing another, so nothing fails if the rule is broken. An automated check would make it durable.
- **All modules scale and fail together.** One slow module affects the whole process.
- **A single release unit.** A change to one module redeploys all of them.

## Evidence

Checked on 2026-12-03 from the import graph of production code:

- `suppliers`, `purchases` and `vehicles` import only `internal/platform/httpx`.
- `documents` imports `internal/platform/httpx` and `internal/platform/objectstore`.
- No business module imports another business module.
- `cmd/api` is the only package that imports all of them.

The command to repeat the check is in `application-architecture.md`.

## Follow-up

- Add an automated check of the import rule to CI (**Planned**).

## Related

- `docs/architecture/application-architecture.md`
- `docs/architecture/diagram/application.mmd`