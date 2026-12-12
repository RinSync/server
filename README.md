# RinSync — server

Go homeserver and community authority.

RinSync is a self-hostable federated community and messaging platform. A user, community and application may have different authorities. An application is registered once and installed independently by remote communities; no central gateway is required.

## Layout

- `cmd/rinsync`
- `internal/federation`
- `internal/auth`
- `internal/community`
- `internal/apps`
- `migrations/`

## Development

This repository is in initial development; it is not production ready. See [protocol](https://github.com/RinSync/protocol) for the shared wire contract and [design](docs/design.md) for component boundaries. Never grant remote applications ambient administrator privileges. Do not commit secrets or claim unverified interoperability.

## License

See LICENSE. Previously released material retains its original license.
