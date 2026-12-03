# Architecture Documentation

## Purpose

This directory contains the architectural documentation of the `project-logistic` system.

Its purpose is to provide a consistent, maintainable, and implementation-aware representation of the application's software architecture, deployment topology, infrastructure components, networking, and architectural decisions.

The documentation must describe the architecture as it actually exists, distinguish implemented functionality from planned changes, and maintain traceability between architectural concepts, source code, and deployed infrastructure.

This directory is also a reference for AI coding assistants. Any AI agent working on this project must read the relevant architecture documentation before proposing or implementing changes that affect system boundaries, module responsibilities, infrastructure, storage, networking, or security.

## Directory Structure

```text
architecture/
├── README.md
├── application-architecture.md
├── deployment-architecture.md
├── document-storage-architecture.md
├── networking-architecture.md
├── decision/
│   ├── ADR-001-modular-monolith.md
│   └── ADR-002-object-storage-abstraction.md
└── diagram/
    ├── application.mmd
    ├── deployment.mmd
    ├── document-storage.mmd
    └── networking.mmd
```

### Markdown Documentation (`.md`)

Markdown files describe the architecture in human-readable technical detail.

Each document must explain its architectural scope, responsibilities, components, relationships, constraints, and relevant implementation details.

| File | Responsibility |
|---|---|
| `application-architecture.md` | Describes the software architecture, backend structure, modules, internal dependencies, and application-level responsibilities. |
| `deployment-architecture.md` | Describes how application components and infrastructure resources are deployed and connected across environments. |
| `document-storage-architecture.md` | Describes the document management workflow, Object Store abstraction, storage providers, metadata persistence, and access patterns. |
| `networking-architecture.md` | Describes network topology, connectivity, communication paths, network boundaries, and relevant security controls. |

These documents are the primary source of architectural explanations. They must provide enough context for a developer or AI agent to understand the system without having to infer its design exclusively from diagrams.

### Mermaid Diagrams (`.mmd`)

The `diagram/` directory contains Mermaid source files representing the architecture visually.

| File | Responsibility |
|---|---|
| `application.mmd` | Visual representation of the application architecture and its internal components. |
| `deployment.mmd` | Visual representation of deployment resources, services, and their relationships. |
| `document-storage.mmd` | Visual representation of document upload, retrieval, deletion, metadata persistence, and object storage interactions. |
| `networking.mmd` | Visual representation of network topology and communication paths. |

Mermaid diagrams must be maintained as source code and version-controlled through Git.

They should be readable, modular, and focused on a specific architectural concern. Avoid combining unrelated infrastructure and application details into a single oversized diagram.

The diagrams complement the Markdown documents; they do not replace their technical explanations.

## Architecture Documentation Principles

### 1. Implementation Accuracy

Documentation must reflect the actual implementation.

Before modifying an architecture document or diagram, inspect the relevant source code, configuration files, deployment scripts, and infrastructure definitions.

Do not document assumptions as verified implementation details.

When an architectural component is not yet implemented, explicitly identify it as planned or proposed.

### 2. Architecture Traceability

Whenever possible, architectural components must be traceable to their implementation.

Examples:

| Architectural Component | Implementation Reference |
|---|---|
| Documents module | `backend/internal/documents/` |
| Object Store abstraction | `backend/internal/platform/objectstore/` |
| Database connectivity | `backend/internal/platform/database/` |
| HTTP server | `backend/internal/platform/httpserver/` |
| Database schema | `backend/migrations/` |
| Backend container | `backend/Dockerfile` |
| Application deployment | `compose.yaml` |
| Floci environment | `deploy/floci/` |
| ECS deployment scripts | `deploy/ecs/` |

These paths are representative references. Verify that they still exist before relying on them.

When infrastructure is defined through additional configuration files, scripts, or IaC, include those references in the relevant documentation.

### 3. Environment Awareness

The project uses multiple environments and infrastructure implementations.

Architectural documentation must distinguish between:

- **Local:** Docker-based development and local services.
- **Floci:** AWS service emulation for development and integration testing.
- **AWS:** Real AWS infrastructure and production-oriented behavior.

A resource existing in Floci does not automatically mean that its behavior, security configuration, or permissions are equivalent to AWS.

When behavior differs between environments, document the difference explicitly and reference `docs/infraestructure/floci-vs-aws.md` when relevant.

Do not claim that an AWS-specific feature is validated merely because a similar operation succeeds in Floci.

### 4. Explicit Implementation Status

Use the following status terminology consistently:

| Status | Meaning |
|---|---|
| `Implemented` | The functionality or component exists in the source code. |
| `Verified` | Its relevant behavior has been tested or otherwise validated. Specify the environment. |
| `Deployed` | The component exists in the specified deployment environment. |
| `Planned` | The component or functionality is intended but has not been implemented. |
| `Deprecated` | The component or approach is no longer recommended and is scheduled for removal or replacement. |

Implementation, verification, and deployment are different states.

For example, a feature may be implemented in Go, verified against Floci, but not yet verified against AWS.

Always specify the environment when describing verification or deployment.

## Architecture Decision Records (ADRs)

The `decision/` directory contains Architecture Decision Records.

ADRs document significant technical decisions, including their context, alternatives, consequences, and rationale.

Existing records:

| ADR | Decision |
|---|---|
| `ADR-001-modular-monolith.md` | Modular monolith as the backend architectural approach. |
| `ADR-002-object-storage-abstraction.md` | Object storage abstraction to decouple document management from a specific storage provider. |

Create a new ADR when a decision significantly affects:

- System architecture or module boundaries.
- Infrastructure and deployment strategy.
- Security and access control.
- Data persistence and storage.
- External service integrations.
- Scalability, reliability, or operational behavior.

Do not create ADRs for routine implementation details that do not introduce meaningful architectural consequences.

Once a decision is superseded, preserve the original ADR and document its status and replacement decision rather than silently rewriting architectural history.

## Documentation Maintenance Rules

Any change that modifies the architecture must trigger a review of the corresponding documentation and diagrams.

Examples:

| Change | Documentation to Review |
|---|---|
| Adding or removing a backend module | Application architecture |
| Changing module dependencies or interfaces | Application architecture and relevant ADRs |
| Introducing a new AWS service | Deployment architecture |
| Changing S3 access patterns or bucket permissions | Document storage architecture |
| Modifying VPC, subnets, ports, or connectivity | Networking architecture |
| Changing deployment environments | Deployment and networking architecture |
| Introducing a significant architectural trade-off | Relevant ADR |

When updating a `.md` file, inspect its corresponding `.mmd` diagram and update it if the visual representation is no longer accurate.

When updating a `.mmd` diagram, verify that its corresponding Markdown document still describes the represented architecture correctly.

Do not modify diagrams solely to make them visually appealing if doing so changes or misrepresents the architecture.

## Guidelines for AI Coding Assistants

AI agents working on this repository must follow these rules:

1. Read this README before making architectural documentation changes.
2. Read the relevant architecture document and ADRs before proposing changes to an existing architectural decision.
3. Inspect the actual source code and infrastructure configuration before documenting implementation details.
4. Never invent AWS resources, IAM permissions, network relationships, environment variables, or deployment states.
5. Distinguish local, Floci, and AWS behavior explicitly.
6. Keep Markdown documentation and Mermaid diagrams synchronized.
7. Preserve existing architectural decisions unless the task explicitly requires evaluating or changing them.
8. When a change introduces a new architectural decision, consider documenting it through an ADR.
9. Avoid duplicating detailed operational procedures that belong in `docs/infraestructure/`.
10. Report any discrepancy discovered between documentation, source code, and deployed infrastructure instead of silently assuming which representation is correct.

When modifying architecture documentation, prefer small, focused changes that preserve traceability and avoid unrelated rewrites.

## Relationship with Other Documentation

This directory focuses on **what the architecture is, why it is designed that way, and how its components relate to each other**.

Operational documentation belongs in:

```text
docs/infraestructure/
```

That directory contains environment-specific setup procedures, infrastructure experiments, operational commands, migration instructions, networking configuration, and Floci-versus-AWS compatibility findings.

Use the following distinction:

| Documentation Area | Primary Question |
|---|---|
| `docs/architecture/` | What is the system architecture and why is it designed this way? |
| `docs/infraestructure/` | How is the infrastructure configured, operated, tested, and maintained? |

Avoid duplicating operational instructions in architecture documents. Reference the relevant infrastructure document instead.

## Diagram Conventions

### Mermaid diagrams should follow these conventions:

- Use descriptive node names.
- Group related components using `subgraph`.
- Label important communication paths.
- Distinguish application components from external infrastructure.
- Represent dependencies and data flows accurately.
- Show trust boundaries and security relationships when relevant.
- Avoid including implementation details that do not improve architectural understanding.
- Keep diagrams readable and focused on a single concern.

Use consistent terminology across diagrams and Markdown documents.

For example, use `Object Store`, `Documents Service`, `Amazon S3`, `MariaDB`, `ECS Task`, and `IAM Role` consistently rather than introducing multiple names for the same component.

### draw.io Diagrams (`.drawio.svg`)

Network topology and infrastructure layout diagrams may be drawn in draw.io when Mermaid cannot express them clearly (nested VPC/subnet boundaries, AWS icons).

- Save them in `diagram/` as `<name>.drawio.svg` (SVG with the diagram embedded) so a single file is both the editable source and the rendered image.
- Reference them from the Markdown document with a relative image link.
- Review a change by looking at the rendered image; the XML diff is not readable.
- The same rules apply as for Mermaid: one concern per diagram, consistent component names, and planned components visibly distinct from implemented ones (dashed outline).
- Flows, sequences and module dependencies stay in Mermaid.

## Quality Checklist

Before considering an architecture documentation change complete, verify:

- [ ] The documentation reflects the actual implementation or clearly identifies planned functionality.
- [ ] Referenced source code and configuration paths exist.
- [ ] Local, Floci, and AWS environments are distinguished where relevant.
- [ ] Security boundaries and permissions are not assumed or overstated.
- [ ] Related Mermaid diagrams are synchronized.
- [ ] Existing ADRs remain consistent with the documented design.
- [ ] No operational procedures have been unnecessarily duplicated.
- [ ] Mermaid syntax renders successfully.
- [ ] The changes are focused and understandable without relying on undocumented assumptions.

## Core Principle

**Architecture documentation must be an accurate, version-controlled representation of the system, not an aspirational diagram disconnected from its implementation.**

Every architectural claim should be traceable to source code, configuration, a documented decision, or an explicitly identified plan.

### Tools para crear los diagramas de la arquitectura
- Mermaid para diagramas técnicos dentro del repositorio.
- draw.io para diagramas de infraestructura AWS más elaborados.
- Structurizr cuando quieras profundizar formalmente en C4.


### Los ADR (Architecture Decision Records) documentan decisiones importantes:
- Por qué elegiste un modular monolith.
- Por qué abstrajiste el Object Store.
- Por qué separaste el usuario de aplicación del usuario migrator.
- Por qué utilizas ECS y RDS.
- Qué diferencias existen entre Floci y AWS real.

## 7. Una regla importante: mantener sincronizados código, diagrama e infraestructura
Te recomiendo manejar tres estados en la documentación:
Estado	Significado
Implemented	Existe en el código y está verificado
Deployed	Existe en el entorno correspondiente
Planned	Está diseñado, pero aún no implementado

Por ejemplo, una integración con S3 podría estar implementada en Go, desplegada en Floci y pendiente de validación en AWS real.


## Mi recomendación para tu siguiente etapa
No empezaría por dibujar toda la infraestructura AWS. Empezaría por construir el modelo mental de project-logistic en este orden:
1. C4 L2: backend, MariaDB, Object Storage y actores externos.
2. C4 L3: módulos internos y sus dependencias.
3. AWS Deployment: ECS, ECR, RDS, S3, IAM y networking.
4. Security Architecture: IAM policies, bucket policies, roles, security groups y límites de confianza.
5. Floci vs AWS: diferencias y validaciones necesarias.

Esto tiene una ventaja profesional importante: en una entrevista para Junior DevOps no solo podrás decir que has utilizado Docker, ECS, RDS o S3. Podrás explicar cómo se relacionan, por qué están ahí, cómo se comunican y qué controles de seguridad protegen cada componente.
