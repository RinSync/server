# Implement authority and durable federation

Status: draft / 0.1.0

Go modular monolith; PostgreSQL stores identities, communities, roles, messages, installations, inbox and outbox. Authorize every action against community-local state; reject unknown remote origins by default. Transactionally commit state and outbox, retry asynchronously, deduplicate inbox. No required central broker. Initial executable provides health and discovery only; signed federation endpoints must remain unavailable until verification and storage exist.

## Acceptance criteria

- Component follows the versioned protocol and fails closed on unsupported versions.
- Unit and integration tests cover invalid inputs and authorization failures.
- Cross-instance behavior is verified with independent authorities before claiming compatibility.
- No secrets in Git; document known limitations and deployment requirements.
