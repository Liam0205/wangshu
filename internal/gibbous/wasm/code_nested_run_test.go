//go:build wangshu_p3

package wasm

import (
	"context"
	"testing"

	"github.com/tetratelabs/wazero"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/gibbous/wasm/memadapter"
)

// TestRun_EnteredAgainFromAHelper enters one compiled function again from its own helper,
// level after level, the way a metamethod handler that calls the function it was called from
// does. The function is GETUPVAL R0 U0; RETURN, and the GETUPVAL helper of each level but the
// last calls Run for the next one with a frame of its own; the last but one does so twice,
// so that a level is entered again after a deeper one has returned. Every level has to come
// back to its own frame and store what its helper answered there, and when the outermost
// call has returned the code keeps no more than maxKeptNested of the entry functions it made.
func TestRun_EnteredAgainFromAHelper(t *testing.T) {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	holder, err := memadapter.New(ctx, rt, 64*1024, 1<<31)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	mh := &mockHost{}
	c := NewCompiler(ctx, rt, mh)
	proto := &bytecode.Proto{
		Code: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.GETUPVAL, 0, 0, 0),
			bytecode.EncodeABC(bytecode.RETURN, 0, 1, 0),
		},
	}
	gc, err := c.Compile(proto, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	code := gc.(*p3Code)
	defer func() { _ = code.Dispose() }()

	const frame = 64 // bytes between the frames of two levels
	answer := func(level int) uint64 { return 0x1000 + uint64(level) }
	for _, levels := range []int{1, 2, 3, maxKeptNested + 1, maxKeptNested + 2, 4 * maxKeptNested, 2} {
		mem := holder.Memory()
		for l := 0; l < levels; l++ {
			mem.WriteUint64Le(uint32(l*frame), 0xDEAD)
		}
		deepest, most := 0, 0
		mh.getUpvalFn = func(base, b int32) uint64 {
			level := int(base) / frame
			if code.active != level+1 {
				t.Errorf("%d levels: the helper of level %d sees %d calls in progress", levels, level, code.active)
			}
			if level+1 < levels {
				times := 1
				if level+2 == levels {
					times = 2
				}
				for i := 0; i < times; i++ {
					if st := code.Run(make([]uint64, 1), uint32((level+1)*frame)); st != 0 {
						t.Errorf("%d levels: level %d returned %d (%v)", levels, level+1, st, code.PendingErr())
					}
				}
			} else {
				deepest, most = level, len(code.nested)
			}
			return answer(level)
		}
		if st := code.Run(make([]uint64, 1), 0); st != 0 {
			t.Fatalf("%d levels: the outermost call returned %d (%v)", levels, st, code.PendingErr())
		}
		if deepest != levels-1 || most < levels-1 {
			t.Errorf("%d levels: reached level %d with %d nested entry functions", levels, deepest, most)
		}
		for l := 0; l < levels; l++ {
			if got, _ := mem.ReadUint64Le(uint32(l * frame)); got != answer(l) {
				t.Errorf("%d levels: register 0 of level %d is %#x, want %#x", levels, l, got, answer(l))
			}
		}
		if code.active != 0 {
			t.Errorf("%d levels: %d calls still count as in progress", levels, code.active)
		}
		want := levels - 1
		if want > maxKeptNested {
			want = maxKeptNested
		}
		if len(code.nested) < want || len(code.nested) > maxKeptNested {
			t.Errorf("%d levels: the code keeps %d nested entry functions, want at least %d and at most %d",
				levels, len(code.nested), want, maxKeptNested)
		}
		// A slice cut short in place would still hold the ones behind its length.
		if levels-1 > maxKeptNested && cap(code.nested) != maxKeptNested {
			t.Errorf("%d levels: the kept entry functions sit in an array of %d, want %d", levels, cap(code.nested), maxKeptNested)
		}
	}
}
