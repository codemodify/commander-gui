package model

import (
	"slices"
	"testing"
)

// TestColourBlocksAskOnce: a row asks for the blocks it falls in, once
// each while asked; a block out of the view is never asked; an answer's
// spans come back absolute, cut to the row, in order.
func TestColourBlocksAskOnce(t *testing.T) {
	blocks := NewColourBlocks(ColourBlock + 100)
	spans, ask := blocks.Runs(ColourBlock-10, ColourBlock+10)
	if len(spans) != 0 || !slices.Equal(ask, []int64{0, 1}) {
		t.Fatalf("first: %v, ask %v", spans, ask)
	}
	if _, ask := blocks.Runs(0, 2*ColourBlock+50); len(ask) != 0 {
		t.Errorf("asked again while asked (or past the view): %v", ask)
	}
	// block 0: a keyword at 8..12, a string from the block's last 4 bytes
	// past its end (cut to it), unsorted
	if again := blocks.Put(0, []int32{ColourBlock - 4, 10, 6, 8, 4, 1}, true); again {
		t.Error("an exact block asked again")
	}
	spans, ask = blocks.Runs(0, ColourBlock+10)
	want := []ColourSpan{{8, 12, 1}, {ColourBlock - 4, ColourBlock, 6}}
	if !slices.Equal(spans, want) || len(ask) != 0 {
		t.Errorf("spans %v (ask %v), want %v", spans, ask, want)
	}
	if spans, _ := blocks.Runs(10, ColourBlock-2); !slices.Equal(spans, []ColourSpan{{10, 12, 1}, {ColourBlock - 4, ColourBlock - 2, 6}}) {
		t.Errorf("cut to the row: %v", spans)
	}
	// a failed block is asked again by the next row
	blocks.Failed(1)
	if _, ask := blocks.Runs(ColourBlock, ColourBlock+1); !slices.Equal(ask, []int64{1}) {
		t.Errorf("after a failure: ask %v", ask)
	}
}

// TestColourBlocksAgain: a block from a guessed state is asked again,
// at most MostAgain times, and stays asked meanwhile; exact, it is not.
func TestColourBlocksAgain(t *testing.T) {
	blocks := NewColourBlocks(10 * ColourBlock)
	blocks.Runs(0, 1)
	times := 0
	for blocks.Put(0, []int32{0, 1, 2}, false) {
		times++
		if _, ask := blocks.Runs(0, 1); len(ask) != 0 {
			t.Fatal("a block waiting to be asked again was asked")
		}
		if times > MostAgain {
			t.Fatal("asked again for ever")
		}
	}
	if times != MostAgain-1 {
		t.Errorf("asked again %d times, want %d", times, MostAgain-1)
	}
	if spans, _ := blocks.Runs(0, 1); !slices.Equal(spans, []ColourSpan{{0, 1, 2}}) {
		t.Errorf("the guessed spans not kept: %v", spans)
	}
	blocks.Runs(ColourBlock, ColourBlock+1)
	if blocks.Put(1, nil, false) && blocks.Put(1, nil, true) {
		t.Error("an exact answer asked again")
	}
}

// TestColourBlocksBounded: past KeptBlocks the least used go.
func TestColourBlocksBounded(t *testing.T) {
	blocks := NewColourBlocks(int64(KeptBlocks+10) * ColourBlock)
	for index := int64(0); index < KeptBlocks+10; index++ {
		blocks.Runs(index*ColourBlock, index*ColourBlock+1)
		blocks.Put(index, []int32{0, 1, 1}, true)
		blocks.Runs(0, 1) // block 0 kept in use
	}
	if blocks.Known() != KeptBlocks {
		t.Errorf("%d blocks kept, want %d", blocks.Known(), KeptBlocks)
	}
	if spans, ask := blocks.Runs(0, 1); len(spans) != 1 || len(ask) != 0 {
		t.Errorf("the block in use was dropped: %v %v", spans, ask)
	}
	if _, ask := blocks.Runs(ColourBlock, ColourBlock+1); !slices.Equal(ask, []int64{1}) {
		t.Errorf("the least used block kept: ask %v", ask)
	}
}

// TestViewerLabel: the status line's words, the web's mode's.
func TestViewerLabel(t *testing.T) {
	for _, c := range []struct {
		hex, coloured, formatted bool
		language, want           string
	}{
		{false, false, false, "", "data.json"},
		{false, false, false, "json", "data.json · json"},
		{false, true, true, "json", "data.json · json, coloured · formatted"},
		{true, true, true, "json", "data.json"},
	} {
		if got := ViewerLabel("data.json", c.hex, c.language, c.coloured, c.formatted); got != c.want {
			t.Errorf("%+v: %q, want %q", c, got, c.want)
		}
	}
	if got := FormatProgress(34, 100); got != "formatting 34%" {
		t.Errorf("progress %q", got)
	}
	if got := FormatProgress(0, 0); got != "formatting 0%" {
		t.Errorf("progress of nothing %q", got)
	}
}
