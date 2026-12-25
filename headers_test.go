package sync

import (
	"errors"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/state"
)

func TestGenesisAnchor(t *testing.T) {
	g := p2p.Hash{1}
	h := block.Header{Version: 1, Height: 1, PreviousBlockHash: g}
	id, err := h.Hash()
	if err != nil {
		t.Fatal(err)
	}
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

func TestLocatorReadFailure(t *testing.T) {
	genesis := p2p.Hash{1}
	var reads int
	missing := true
	read := func(height uint64) (block.Header, bool) {
		reads++
		if missing && height == 2 {
			return block.Header{}, false
		}
		return block.Header{Version: 1, Height: height, PreviousBlockHash: genesis}, true
	}
	loc, err := locator(3, genesis, 8, read)
	if !errors.Is(err, state.ErrContext) || reads != 2 || len(loc.Hashes) != 0 || loc.Max != 0 {
		t.Fatal("partial locator returned", loc, reads, err)
	}
	missing = false
	loc, err = locator(3, genesis, 8, read)
	if err != nil || len(loc.Hashes) != 4 || loc.Hashes[3] != genesis || loc.Max != 8 {
		t.Fatal("locator retry failed", loc, err)
	}
	for i := range 3 {
		h, ok := read(uint64(3 - i))
		if !ok {
			t.Fatal("missing test header")
		}
		id, err := h.Hash()
		if err != nil || loc.Hashes[i] != id {
			t.Fatal("invalid locator anchor", i, err)
		}
	}
}
