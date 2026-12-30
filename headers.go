// Package sync builds, serves and checks header requests. The service that
// owns the connections decides when to use them.
package sync

import (
	"fmt"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/state"
)

// Locator builds a header request that describes the active chain.
func Locator(v *state.View, limit int) (p2p.Locator, error) {
	// The validated network configuration supplies the final genesis anchor.
	return locator(v.Height(), v.Config().GenesisBlockHash, limit, v.Header)
}

// locator is Locator with a replaceable header source.
func locator(height uint64, genesis p2p.Hash, limit int, header func(uint64) (block.Header, bool)) (p2p.Locator, error) {
	l := p2p.Locator{Max: uint16(min(limit, p2p.MaxHeadersPerMessage))}
	step := uint64(1)
	for height > 0 && len(l.Hashes) < p2p.MaxBlockLocatorSize-1 {
		h, ok := header(height)
		if !ok || h.Height != height {
			return p2p.Locator{}, fmt.Errorf("read locator header at height %d: %w", height, state.ErrContext)
		}
		id, err := h.Hash()
		if err != nil {
			return p2p.Locator{}, fmt.Errorf("hash locator header at height %d: %w", height, err)
		}
		l.Hashes = append(l.Hashes, id)
		// List ten consecutive hashes and then double the distance each time.
		// This covers long chains with few hashes.
		if len(l.Hashes) >= 10 {
			step *= 2
		}
		height -= min(step, height)
	}
	l.Hashes = append(l.Hashes, genesis)
	return l, nil
}

// Serve answers a header request from the active view. The lookup function
// returns the height of a hash if it is on the active chain. The second
// result is a protocol error code, or zero on success.
func Serve(v *state.View, l p2p.Locator, lookup func(p2p.Hash) (uint64, bool)) ([]byte, byte) {
	var start uint64
	found := false
	// Hashes go from newest to oldest, so the first match is the best one.
	for _, id := range l.Hashes {
		if h, ok := lookup(id); ok {
			start = h
			found = true
			break
		}
	}
	if !found {
		return nil, p2p.ErrorNotFound
	}
	// Send up to the tip, the stop hash or the requested maximum.
	end := v.Height()
	if l.Stop != (p2p.Hash{}) {
		h, ok := lookup(l.Stop)
		if !ok {
			return nil, p2p.ErrorNotFound
		}
		// A requester that advanced past its target has nothing left to receive.
		end = max(h, start)
	}
	n := min(end-start, uint64(l.Max))
	out := p2p.BE.AppendUint16(make([]byte, 0, 2+int(n)*block.HeaderSize), uint16(n))
	for i := range n {
		h, ok := v.Header(start + i + 1)
		if !ok {
			return nil, p2p.ErrorTemporarilyUnavailable
		}
		b, e := h.MarshalBinary()
		if e != nil {
			return nil, p2p.ErrorTemporarilyUnavailable
		}
		out = append(out, b...)
	}
	return out, 0
}

// Check verifies that the headers form a chain that starts at a known anchor.
// It returns their hashes in the same order.
func Check(list []block.Header, anchors map[p2p.Hash]uint64, genesis p2p.Hash) ([]p2p.Hash, error) {
	ids := make([]p2p.Hash, len(list))
	for i, h := range list {
		if h.Height == 0 || h.Height == 1 && h.PreviousBlockHash != genesis {
			return nil, p2p.ErrInvalid
		}
		// The first header must extend a block that both nodes know.
		if i == 0 {
			height, ok := anchors[h.PreviousBlockHash]
			if !ok || height != h.Height-1 {
				return nil, p2p.ErrInvalid
			}
		} else if list[i-1].Height != h.Height-1 || ids[i-1] != h.PreviousBlockHash {
			return nil, p2p.ErrInvalid
		}
		id, e := h.Hash()
		if e != nil {
			return nil, e
		}
		ids[i] = id
	}
	return ids, nil
}
