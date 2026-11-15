package model

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// The quick viewer's syntax colours (the owner, 2026-11-14: on demand, no
// keys): commanderd lexes a view's text (Files.View, Files.Colours) and
// tells the kinds of its tokens; the viewer asks for them by aligned
// blocks of bytes as rows are painted, keeps a bounded number of blocks,
// and asks again for a block coloured from a guessed state a little later,
// as the web's viewercolours.ts does. Nothing is lexed here.

// The blocks' bounds, the web's.
const (
	// ColourBlock is how many bytes one Files.Colours call asks for.
	ColourBlock = 32 << 10
	// KeptBlocks is how many blocks are kept, the least used dropped first.
	KeptBlocks = 256
	// AgainAfterMS is how long, in milliseconds, a block coloured from a
	// guessed state waits before it is asked again.
	AgainAfterMS = 400
	// MostAgain is how many times one block is asked again while its
	// state stays guessed.
	MostAgain = 30
)

// ColourSpan is a run of a view's bytes, from Start to End (not included),
// of one kind (commanderapi.SyntaxKinds' number).
type ColourSpan struct {
	Start, End int64
	Kind       int
}

// colourBlock is a block's spans, absolute and in order.
type colourBlock struct {
	spans []ColourSpan
	exact bool
	again int
	used  int64
}

// ColourBlocks is one view's colours: the blocks known, those asked for
// (pending, one call at a time each). It does no calls itself: Runs says
// which blocks to ask for, Put and Failed take the answers. It is used on
// one goroutine (the UI's).
type ColourBlocks struct {
	size    int64
	blocks  map[int64]*colourBlock
	pending map[int64]bool
	uses    int64
}

// NewColourBlocks is the colours of a view of size bytes.
func NewColourBlocks(size int64) *ColourBlocks {
	return &ColourBlocks{size: size, blocks: map[int64]*colourBlock{}, pending: map[int64]bool{}}
}

// Runs returns the spans over from..to as far as their blocks are known,
// in order and cut to from..to, and the blocks to ask for now: those not
// known, not asked for already and in the view; they are marked asked
// for.
func (thisRef *ColourBlocks) Runs(from, to int64) (spans []ColourSpan, ask []int64) {
	if to <= from {
		return nil, nil
	}
	for index := from / ColourBlock; index*ColourBlock < to; index++ {
		known := thisRef.blocks[index]
		if known == nil {
			if !thisRef.pending[index] && index*ColourBlock < thisRef.size {
				thisRef.pending[index] = true
				ask = append(ask, index)
			}
			continue
		}
		thisRef.uses++
		known.used = thisRef.uses
		for _, span := range known.spans {
			if span.End <= from || span.Start >= to {
				continue
			}
			spans = append(spans, ColourSpan{Start: max(span.Start, from), End: min(span.End, to), Kind: span.Kind})
		}
	}
	return spans, ask
}

// Put keeps a block's answer (Files.Colours' triples, from the block's
// start), and tells whether to ask for it again a little later
// (AgainAfterMS): its state was guessed and it was asked again fewer than
// MostAgain times. A block to ask again stays marked asked for until its
// next answer.
func (thisRef *ColourBlocks) Put(index int64, triples []int32, exact bool) (again bool) {
	before := thisRef.blocks[index]
	start, end := index*ColourBlock, (index+1)*ColourBlock
	block := &colourBlock{exact: exact}
	if before != nil {
		block.again = before.again
	}
	if !exact {
		block.again++
	}
	for at := 0; at+2 < len(triples); at += 3 {
		from := start + int64(triples[at])
		span := ColourSpan{Start: max(from, start), End: min(from+int64(triples[at+1]), end), Kind: int(triples[at+2])}
		if span.End > span.Start && span.Kind != 0 {
			block.spans = append(block.spans, span)
		}
	}
	if !slices.IsSortedFunc(block.spans, bySpanStart) {
		slices.SortStableFunc(block.spans, bySpanStart)
	}
	thisRef.uses++
	block.used = thisRef.uses
	thisRef.blocks[index] = block
	again = !exact && block.again < MostAgain
	thisRef.pending[index] = again
	if !again {
		delete(thisRef.pending, index)
	}
	thisRef.trim()
	return again
}

// Failed forgets that a block was asked for: a row painted later asks
// again.
func (thisRef *ColourBlocks) Failed(index int64) {
	delete(thisRef.pending, index)
}

// Known is how many blocks are kept.
func (thisRef *ColourBlocks) Known() int { return len(thisRef.blocks) }

// trim drops the least used blocks past KeptBlocks.
func (thisRef *ColourBlocks) trim() {
	over := len(thisRef.blocks) - KeptBlocks
	if over <= 0 {
		return
	}
	type use struct{ index, used int64 }
	order := make([]use, 0, len(thisRef.blocks))
	for index, block := range thisRef.blocks {
		order = append(order, use{index, block.used})
	}
	slices.SortFunc(order, func(a, b use) int { return cmp.Compare(a.used, b.used) })
	for _, one := range order[:over] {
		delete(thisRef.blocks, one.index)
	}
}

func bySpanStart(a, b ColourSpan) int { return cmp.Compare(a.Start, b.Start) }

// ViewerLabel is what the quick viewer's status line calls what it shows:
// the file's name, then the language and what is on, as the web's mode
// tells them ("data.json · json, coloured · formatted"); in hex the name
// alone.
func ViewerLabel(name string, hex bool, language string, coloured, formatted bool) string {
	parts := []string{name}
	if !hex {
		if language != "" {
			if coloured {
				language += ", coloured"
			}
			parts = append(parts, language)
		}
		if formatted {
			parts = append(parts, "formatted")
		}
	}
	return strings.Join(parts, " · ")
}

// FormatProgress is a layout's progress as the viewer tells it,
// "formatting 34%".
func FormatProgress(done, total int64) string {
	percent := int64(0)
	if total > 0 {
		percent = min(max(done*100/total, 0), 100)
	}
	return "formatting " + strconv.FormatInt(percent, 10) + "%"
}
