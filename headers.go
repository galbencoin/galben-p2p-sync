package sync

import (
	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/state"
)

func Locator(v *state.View, limit int) p2p.Locator {
	l := p2p.Locator{Max: uint16(min(limit, p2p.MaxHeadersPerMessage))}
	height, step := v.Height(), uint64(1)
	for height > 0 && len(l.Hashes) < p2p.MaxBlockLocatorSize-1 {
		h, _ := v.Header(height)
		id, _ := h.Hash()
		l.Hashes = append(l.Hashes, id)
		if len(l.Hashes) >= 10 {
			step *= 2
		}
		height -= min(step, height)
	}
	l.Hashes = append(l.Hashes, v.Config().GenesisBlockHash)
	return l
}
func Serve(v *state.View, l p2p.Locator, lookup func(p2p.Hash) (uint64, bool)) ([]byte, byte) {
	var start uint64
	found := false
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
	end := v.Height()
	if l.Stop != (p2p.Hash{}) {
		h, ok := lookup(l.Stop)
		if !ok {
			return nil, p2p.ErrorNotFound
		}
		if h < start {
			return nil, p2p.ErrorInvalidRequest
		}
		end = h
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
func Check(list []block.Header, anchors map[p2p.Hash]uint64, genesis p2p.Hash) ([]p2p.Hash, error) {
	ids := make([]p2p.Hash, len(list))
	for i, h := range list {
		if h.Height == 0 || h.Height == 1 && h.PreviousBlockHash != genesis {
			return nil, p2p.ErrInvalid
		}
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
