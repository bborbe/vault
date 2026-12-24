# vault

[![Go Reference](https://pkg.go.dev/badge/github.com/bborbe/vault.svg)](https://pkg.go.dev/github.com/bborbe/vault)
[![CI](https://github.com/bborbe/vault/actions/workflows/ci.yml/badge.svg)](https://github.com/bborbe/vault/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/bborbe/vault)](https://goreportcard.com/report/github.com/bborbe/vault)
[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/bborbe/vault)

Shared Go library for working with Obsidian vaults and the bborbe vault tooling: domain types, storage, operations, configuration, indexing and attention.

## Installation

```bash
go get github.com/bborbe/vault
```

## Quick Start

The shared vault packages are being moved into this module from `vault-cli`. Until they land, the module contains the package declaration only.

## Documentation

- [Task format](docs/task-format.md) — a task file's frontmatter, body sections and a worked example
- [Status and phase](docs/status-and-phase.md) — the status and phase values and the lifecycle
- [Goals and topics](docs/goals-and-topics.md) — goals and the topics that group them
- [Example task](docs/example-task.md) — a complete task file in the format

## Testing

```bash
make test      # Run all tests
make precommit # Format, test, lint
```

## Requirements

- Go 1.27+

## License

BSD-2-Clause
