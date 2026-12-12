# Development instructions

- Read docs/design.md and the RinSync/protocol repository before changing interfaces.
- Maintain independent user, community and application authorities; no mandatory central gateway.
- Implement real behavior rather than placeholder success responses. Fail closed on missing authorization, unsupported protocol versions or unverified signatures.
- Preserve backwards compatibility only for explicitly released versions; document breaking changes.
- Add tests for actual behavior and negative security cases. Run available build and tests before claiming success.
- Never commit secrets, production credentials or private user data. Do not add CI jobs for unrelated computing.
- Keep README and TODO.md current. Use focused commits and report untested functionality honestly.
