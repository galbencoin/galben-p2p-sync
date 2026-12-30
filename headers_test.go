// Locators, header pages and rejection of broken sequences.

package sync

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/state"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// chainView restores linked headers without balances. It covers the header
// contract only, not consensus.
func chainView(t *testing.T, height int) (*state.View, []block.Header, []p2p.Hash) {
	t.Helper()
	list := make([]block.Header, height+1)
	ids := make([]p2p.Hash, height+1)
	for i := range list {
		list[i] = block.Header{Version: block.Version, Height: uint64(i), Timestamp: uint64(i)}
		if i > 0 {
			list[i].PreviousBlockHash = ids[i-1]
		}
		ids[i] = must(list[i].Hash())
	}
	meta := make([]byte, state.MetadataSize)
	binary.BigEndian.PutUint64(meta, uint64(height))
	copy(meta[8:], ids[height][:])
	cfg := new(state.View).Config()
	cfg.GenesisBlockHash = ids[0]
	v, err := state.Restore(cfg, meta, func(h uint64) (block.Header, error) { return list[h], nil }, func(func(state.Record) error) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return v, list, ids
}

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

func TestLocatorSpacing(t *testing.T) {
	for height, want := range map[int][]int{
		0:     {0},
		1:     {1, 0},
		9:     {9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
		10:    {10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
		11:    {11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 0},
		12:    {12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 1, 0},
		1_001: {1001, 1000, 999, 998, 997, 996, 995, 994, 993, 992, 990, 986, 978, 962, 930, 866, 738, 482, 0},
	} {
		v, _, ids := chainView(t, height)
		loc, err := Locator(v, 5_000)
		if err != nil || loc.Max != p2p.MaxHeadersPerMessage || len(loc.Hashes) != len(want) {
			t.Fatal("wrong locator", height, loc.Max, len(loc.Hashes), err)
		}
		for i, h := range want {
			if loc.Hashes[i] != ids[h] {
				t.Fatal("wrong anchor", height, i)
			}
		}
		if _, err = p2p.ParseLocator(loc.Bytes(), ids[0]); err != nil {
			t.Fatal("locator rejected", height, err)
		}
	}
}

func TestLocatorBounds(t *testing.T) {
	genesis := p2p.Hash{1}
	var heights []uint64
	read := func(height uint64) (block.Header, bool) {
		heights = append(heights, height)
		return block.Header{Version: block.Version, Height: height}, true
	}
	loc, err := locator(math.MaxUint64, genesis, 8, read)
	if err != nil || len(loc.Hashes) != p2p.MaxBlockLocatorSize || loc.Hashes[len(loc.Hashes)-1] != genesis {
		t.Fatal("wrong locator size", len(loc.Hashes), err)
	}
	for i := range heights[1:] {
		if heights[i+1] == 0 || heights[i+1] >= heights[i] {
			t.Fatal("heights not decreasing", heights[i:i+2])
		}
	}
	if _, err = p2p.ParseLocator(loc.Bytes(), genesis); err != nil {
		t.Fatal("locator rejected", err)
	}
	for name, h := range map[string]block.Header{"height": {Version: block.Version, Height: 9}, "version": {Height: 3}} {
		loc, err = locator(3, genesis, 8, func(uint64) (block.Header, bool) { return h, true })
		if err == nil || len(loc.Hashes) != 0 || loc.Max != 0 {
			t.Fatal("partial locator returned:", name, err)
		}
	}
}

func TestServe(t *testing.T) {
	v, list, ids := chainView(t, 1_001)
	unknown := p2p.Hash{9}
	lookup := func(id p2p.Hash) (uint64, bool) {
		h := slices.Index(ids, id)
		return uint64(max(h, 0)), h >= 0
	}
	for _, tc := range []struct {
		name        string
		anchors     []p2p.Hash
		stop        p2p.Hash
		max         uint16
		first, last int
		code        byte
	}{
		{name: "tip", anchors: []p2p.Hash{ids[998], ids[0]}, max: 8, first: 999, last: 1_001},
		{name: "first common anchor", anchors: []p2p.Hash{unknown, ids[5], ids[2], ids[0]}, max: 2, first: 6, last: 7},
		{name: "stop", anchors: []p2p.Hash{ids[3], ids[0]}, stop: ids[5], max: 8, first: 4, last: 5},
		{name: "maximum before stop", anchors: []p2p.Hash{ids[2], ids[0]}, stop: ids[9], max: 3, first: 3, last: 5},
		{name: "full page", anchors: []p2p.Hash{ids[0]}, max: 1_000, first: 1, last: 1_000},
		{name: "stop at the anchor", anchors: []p2p.Hash{ids[5], ids[0]}, stop: ids[5], max: 8},
		{name: "stop before the anchor", anchors: []p2p.Hash{ids[6], ids[0]}, stop: ids[5], max: 8},
		{name: "anchor at the tip", anchors: []p2p.Hash{ids[1_001], ids[0]}, max: 8},
		{name: "unknown stop", anchors: []p2p.Hash{ids[0]}, stop: unknown, max: 8, code: p2p.ErrorNotFound},
		{name: "no common anchor", anchors: []p2p.Hash{unknown}, max: 8, code: p2p.ErrorNotFound},
	} {
		out, code := Serve(v, p2p.Locator{Hashes: tc.anchors, Stop: tc.stop, Max: tc.max}, lookup)
		if code != tc.code {
			t.Fatal("wrong code:", tc.name, code)
		}
		if code != 0 {
			if out != nil {
				t.Fatal("data returned with an error:", tc.name)
			}
			continue
		}
		var want []block.Header
		if tc.first != 0 {
			want = list[tc.first : tc.last+1]
		}
		if len(out) != 2+len(want)*block.HeaderSize || !bytes.Equal(out[:2], p2p.BE.AppendUint16(nil, uint16(len(want)))) {
			t.Fatal("wrong length:", tc.name, len(out))
		}
		page, err := p2p.ParseHeaders(out, tc.max)
		if err != nil || !slices.Equal(page, want) {
			t.Fatal("wrong headers:", tc.name, len(page), err)
		}
	}
}

func TestServedPagesLink(t *testing.T) {
	v, _, ids := chainView(t, 25)
	lookup := func(id p2p.Hash) (uint64, bool) {
		h := slices.Index(ids, id)
		return uint64(max(h, 0)), h >= 0
	}
	height := 0
	for height < 25 {
		loc := p2p.Locator{Hashes: []p2p.Hash{ids[height]}, Stop: ids[25], Max: 7}
		out, code := Serve(v, loc, lookup)
		page, err := p2p.ParseHeaders(out, loc.Max)
		if code != 0 || err != nil {
			t.Fatal(code, err)
		}
		hashes, err := Check(page, map[p2p.Hash]uint64{ids[height]: uint64(height)}, ids[0])
		if err != nil || len(hashes) != min(7, 25-height) || !slices.Equal(hashes, ids[height+1:height+1+len(hashes)]) {
			t.Fatal("repeated or skipped headers", height, err)
		}
		height += len(hashes)
	}
}

func TestCheckRejectsBrokenPages(t *testing.T) {
	_, list, ids := chainView(t, 6)
	anchors := map[p2p.Hash]uint64{ids[2]: 2, ids[0]: 0}
	hashes, err := Check(list[3:], anchors, ids[0])
	if err != nil || !slices.Equal(hashes, ids[3:]) {
		t.Fatal("valid page rejected", err)
	}
	broken := slices.Clone(list[3:])
	broken[2].PreviousBlockHash = ids[1]
	version := slices.Clone(list[3:])
	version[3].Version++
	for name, tc := range map[string]struct {
		page    []block.Header
		anchors map[p2p.Hash]uint64
	}{
		"unknown anchor":     {list[4:], anchors},
		"anchor height":      {list[3:], map[p2p.Hash]uint64{ids[2]: 1}},
		"genesis header":     {list[:2], map[p2p.Hash]uint64{{}: math.MaxUint64}},
		"broken link":        {broken, anchors},
		"unsupported format": {version, anchors},
	} {
		if hashes, err := Check(tc.page, tc.anchors, ids[0]); err == nil || hashes != nil {
			t.Fatal("invalid page accepted:", name)
		}
	}
}
