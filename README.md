# galben-p2p-sync

Provides header-based chain synchronization for the Galben P2P network.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/p2p/sync`).

## Features

- Block locator generation
- Serving headers from the active chain
- Header sequence and ancestry checks

## Functions

| Function | Purpose |
| --- | --- |
| `Locator` | Builds a header request from the active view. It lists the most recent hashes one by one, then doubles the distance between them. The last hash is always genesis. |
| `Serve` | Answers a request with consecutive headers after the first known hash, up to the stop hash, the tip or the requested maximum |
| `Check` | Verifies that received headers extend a known anchor with consecutive heights and valid parent hashes, and returns their hashes |

A locator contains at most 64 hashes and a request at most 1,000 headers. `Serve` returns a P2P error code when it finds no common hash, when the stop hash is unknown or when a header is not available. If the stop hash does not come after the common hash, the page is empty.

`Check` does not verify signatures, proof of work or fees. Headers alone cannot prove the final difficulty of a block. Download and validate the complete blocks before adopting a branch. `galben-p2p-service` coordinates that process.

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The Galben module versions pinned in `go.mod`, from the module cache or a configured proxy. To work on several modules together, add their sibling checkouts to a local Go workspace.

## Testing

Run both build profiles from this repository directory:

```sh
go test ./...
go test -tags=testnet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
