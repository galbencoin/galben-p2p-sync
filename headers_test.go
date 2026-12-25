package sync

import (
	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"testing"
)

func TestGenesisAnchor(t *testing.T) {
	g := p2p.Hash{1}
	h := block.Header{Version: 1, Height: 1, PreviousBlockHash: g}
	id, _ := h.Hash()
	list := []block.Header{h, {Version: 1, Height: 2, PreviousBlockHash: id}}
	if _, e := Check(list, map[p2p.Hash]uint64{g: 0}, g); e != nil {
		t.Fatal(e)
	}
	if _, e := Check(list, map[p2p.Hash]uint64{g: 0}, p2p.Hash{2}); e == nil {
		t.Fatal("foreign genesis")
	}
	list[1].Height = 3
	if _, e := Check(list, map[p2p.Hash]uint64{g: 0}, g); e == nil {
		t.Fatal("skipped height")
	}
}
