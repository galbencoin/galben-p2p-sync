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

## Flow

```text
requester                                      responder
Locator(view)          -- GetHeaders -->       Serve(view, locator, lookup)
Check(headers, anchors) <-- Headers ---        up to 1,000 headers after the common hash
repeat from the last header until the announced tip
```

After the first page, `galben-p2p-service` builds a short locator with the last checked hash and genesis.

## Ports and adapters

| Port | Direction | Adapter |
| --- | --- | --- |
| `lookup func(p2p.Hash) (uint64, bool)` in `Serve` | Outbound | `galben-p2p-service` reads the record from the ledger and confirms that it is on the active chain |
| `*state.View` | Input | Active view of the ledger |

The module does not open connections. `galben-p2p-service` is its only consumer.

## Example

```go
package sync_test

import (
	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	chainsync "galben.org/node/internal/p2p/sync"
	"galben.org/node/internal/state"
)

// firstPage requests and checks the headers that follow the local chain.
func firstPage(view *state.View, request func([]byte) ([]byte, error)) ([]block.Header, []p2p.Hash, error) {
	locator, err := chainsync.Locator(view, p2p.MaxHeadersPerMessage)
	if err != nil {
		return nil, nil, err
	}
	raw, err := request(locator.Bytes())
	if err != nil {
		return nil, nil, err
	}
	headers, err := p2p.ParseHeaders(raw, locator.Max)
	if err != nil {
		return nil, nil, err
	}
	// Each anchor is a hash from the locator with its local height.
	anchors := make(map[p2p.Hash]uint64)
	for h := uint64(0); h <= view.Height(); h++ {
		header, _ := view.Header(h)
		id, err := header.Hash()
		if err != nil {
			return nil, nil, err
		}
		anchors[id] = h
	}
	hashes, err := chainsync.Check(headers, anchors, view.Config().GenesisBlockHash)
	return headers, hashes, err
}
```

The example indexes the whole chain to stay short. The service only looks up the hashes in the locator.

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The Galben module versions pinned in `go.mod`, from the module cache or a configured proxy. To work on several modules together, add their sibling checkouts to a local Go workspace.

## Build

This is a library, so `go build` only checks that it compiles. Build it once for each profile:

```sh
go build ./...
go build -tags=testnet ./...
```

## Testing

Run both build profiles from this repository directory:

```sh
go test ./...
go test -tags=testnet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
