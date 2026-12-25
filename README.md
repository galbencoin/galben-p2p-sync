# galben-p2p-sync

Provides header-based chain synchronization for the Galben P2P network.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/p2p/sync`).

## Features

- Block locator generation
- Serving headers from the active chain
- Header sequence and ancestry checks

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The related Galben modules in sibling directories, using the shared Go workspace.

## Testing

Run from this repository directory:

```sh
go test ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
