//go:build wangshu_p3

package wasm

import (
	"context"
	"testing"

	"github.com/tetratelabs/wazero"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/gibbous/wasm/memadapter"
	"github.com/Liam0205/wangshu/internal/value"
)

// movingHost is a mockHost whose helpers answer a given status and whose frame
// is at regBase when they return, as if the helper had moved the value stack.
type movingHost struct {
	mockHost
	status  int32 // what the helpers with a status answer
	compare int32 // what Compare and Eq answer (packed)
	regBase uint32
	calls   int
}

func (m *movingHost) RegBase() uint32 { return m.regBase }

func (m *movingHost) answer() int32 { m.calls++; return m.status }

func (m *movingHost) Arith(base, pc, op, b, c, a int32) int32 { return m.answer() }
func (m *movingHost) Unm(base, pc, b, a int32) int32          { return m.answer() }
func (m *movingHost) Len(base, pc, b, a int32) int32          { return m.answer() }
func (m *movingHost) Concat(base, pc, a, b, c int32) int32    { return m.answer() }
func (m *movingHost) GetTable(base, pc, a, b, c int32) int32  { return m.answer() }
func (m *movingHost) SetTable(base, pc, a, b, c int32) int32  { return m.answer() }
func (m *movingHost) DoGetGlobal(base, pc, a, bx int32) int32 { return m.answer() }
func (m *movingHost) DoSetGlobal(base, pc, a, bx int32) int32 { return m.answer() }
func (m *movingHost) Self(base, pc, a, b, c int32) int32      { return m.answer() }
func (m *movingHost) NewTable(base, pc, a, b, c int32) int32  { return m.answer() }
func (m *movingHost) SetList(base, pc, a, b, c int32) int32   { return m.answer() }
func (m *movingHost) Closure(base, pc, a, bx int32) int32     { return m.answer() }
func (m *movingHost) Compare(base, pc, op, b, c int32) int32  { m.calls++; return m.compare }
func (m *movingHost) Eq(base, pc, b, c int32) int32           { m.calls++; return m.compare }
func (m *movingHost) DoReturn(base, pc, a, b int32) int32 {
	m.returnCalls = append(m.returnCalls, retCall{base, pc, a, b})
	return 0
}

// TestHelperResultBecomesTheBase runs one instruction that goes through a helper
// and then writes a register. The frame starts at one address and the host says
// it is at another when the helper returns: the write and the RETURN have to use
// the new address, for every helper that can move the value stack. When the
// helper raises, the function returns 1 by itself (a trap would give 1 as well)
// and writes nothing.
func TestHelperResultBecomesTheBase(t *testing.T) {
	const oldBase, newBase = 128, 512
	abc := bytecode.EncodeABC
	// Registers 0 and 1 hold nil and false, so arithmetic, comparison and
	// indexing all take their slow paths.
	plain := []struct {
		name string
		ins  bytecode.Instruction
	}{
		{"add", abc(bytecode.ADD, 2, 0, 1)},
		{"unary_minus", abc(bytecode.UNM, 2, 0, 0)},
		{"length", abc(bytecode.LEN, 2, 0, 0)},
		{"concat", abc(bytecode.CONCAT, 2, 0, 1)},
		{"index", abc(bytecode.GETTABLE, 2, 0, 1)},
		{"newindex", abc(bytecode.SETTABLE, 0, 1, 1)},
		{"global_read", bytecode.EncodeABx(bytecode.GETGLOBAL, 2, 0)},
		{"global_write", bytecode.EncodeABx(bytecode.SETGLOBAL, 1, 0)},
		{"method_lookup", abc(bytecode.SELF, 4, 0, 1)},
		{"newtable", abc(bytecode.NEWTABLE, 2, 0, 0)},
		{"setlist", abc(bytecode.SETLIST, 4, 1, 1)},
		{"closure", bytecode.EncodeABx(bytecode.CLOSURE, 2, 0)},
	}
	for _, tc := range plain {
		for _, status := range []int32{0, 1} {
			t.Run(tc.name+map[int32]string{0: "", 1: "_raises"}[status], func(t *testing.T) {
				mh := &movingHost{status: status, regBase: newBase}
				proto := &bytecode.Proto{
					Code: []bytecode.Instruction{
						tc.ins,
						abc(bytecode.LOADBOOL, 3, 1, 0),
						abc(bytecode.RETURN, 3, 2, 0),
					},
					Consts:  []value.Value{value.Nil},
					Protos:  []uint32{0},
					SubNUps: []uint8{0},
					IC:      make([]bytecode.ICSlot, 3),
				}
				got := runAtBase(t, mh, proto, oldBase, newBase)
				if mh.calls != 1 {
					t.Fatalf("the helper was called %d times, want 1", mh.calls)
				}
				if status == 1 {
					if got.status != 1 || got.trap != nil || got.atOld != 0 || got.atNew != 0 || len(mh.returnCalls) != 0 {
						t.Errorf("after an error: status %d (trap: %v), register 3 at the old base %#x, at the new base %#x, %d returns; want 1 without a trap, 0, 0, 0",
							got.status, got.trap, got.atOld, got.atNew, len(mh.returnCalls))
					}
					return
				}
				if got.status != 0 || got.atOld != 0 || got.atNew != uint64(value.True) {
					t.Errorf("status %d, register 3 at the old base %#x, at the new base %#x; want 0, 0, true", got.status, got.atOld, got.atNew)
				}
				if len(mh.returnCalls) != 1 || mh.returnCalls[0].base != newBase {
					t.Errorf("returns %+v, want one from base %d", mh.returnCalls, newBase)
				}
			})
		}
	}

	// A comparison: the helper's answer carries the result in bit0 next to the
	// address. Register 2 is written only when the comparison holds, register 3
	// always.
	for _, op := range []struct {
		name string
		op   bytecode.OpCode
	}{{"lt", bytecode.LT}, {"le", bytecode.LE}, {"eq", bytecode.EQ}} {
		for _, packed := range []int32{0, 1, 2} {
			t.Run(op.name+map[int32]string{0: "_false", 1: "_true", 2: "_raises"}[packed], func(t *testing.T) {
				mh := &movingHost{compare: packed, regBase: newBase}
				proto := &bytecode.Proto{
					Code: []bytecode.Instruction{
						abc(op.op, 0, 0, 1),
						bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
						abc(bytecode.LOADBOOL, 2, 1, 0),
						abc(bytecode.LOADBOOL, 3, 1, 0),
						abc(bytecode.RETURN, 3, 2, 0),
					},
					IC: make([]bytecode.ICSlot, 5),
				}
				got := runAtBase(t, mh, proto, oldBase, newBase)
				if mh.calls != 1 {
					t.Fatalf("the helper was called %d times, want 1", mh.calls)
				}
				if packed == 2 {
					if got.status != 1 || got.trap != nil || got.atOld != 0 || got.atNew != 0 || len(mh.returnCalls) != 0 {
						t.Errorf("after an error: status %d (trap: %v), register 3 at the old base %#x, at the new base %#x, %d returns; want 1 without a trap, 0, 0, 0",
							got.status, got.trap, got.atOld, got.atNew, len(mh.returnCalls))
					}
					return
				}
				want2 := uint64(0)
				if packed == 1 {
					want2 = uint64(value.True)
				}
				if got.status != 0 || got.atOld != 0 || got.atNew != uint64(value.True) || got.reg2AtNew != want2 || got.reg2AtOld != 0 {
					t.Errorf("status %d, register 3 at the old base %#x and at the new base %#x, register 2 at the old base %#x and at the new base %#x; want 0, 0, true, 0, %#x",
						got.status, got.atOld, got.atNew, got.reg2AtOld, got.reg2AtNew, want2)
				}
				if len(mh.returnCalls) != 1 || mh.returnCalls[0].base != newBase {
					t.Errorf("returns %+v, want one from base %d", mh.returnCalls, newBase)
				}
			})
		}
	}
}

// TestCompareErrorReturnsBeforeAnythingElse has a comparison whose two outcomes
// both go straight to a RETURN that touches no register. When the helper
// raises, the function has to return 1 without reaching that RETURN: nothing
// after the comparison reads memory through $base, so a missing check would not
// trap either.
func TestCompareErrorReturnsBeforeAnythingElse(t *testing.T) {
	abc := bytecode.EncodeABC
	for _, op := range []struct {
		name string
		op   bytecode.OpCode
	}{{"lt", bytecode.LT}, {"le", bytecode.LE}, {"eq", bytecode.EQ}} {
		for _, packed := range []int32{0, 1, 2} {
			t.Run(op.name+map[int32]string{0: "_false", 1: "_true", 2: "_raises"}[packed], func(t *testing.T) {
				mh := &movingHost{compare: packed, regBase: 512}
				proto := &bytecode.Proto{
					Code: []bytecode.Instruction{
						abc(op.op, 0, 0, 1),
						bytecode.EncodeAsBx(bytecode.JMP, 0, 0),
						abc(bytecode.RETURN, 0, 1, 0),
					},
					IC: make([]bytecode.ICSlot, 3),
				}
				got := runAtBase(t, mh, proto, 128, 512)
				wantStatus, wantReturns := int32(0), 1
				if packed == 2 {
					wantStatus, wantReturns = 1, 0
				}
				if mh.calls != 1 || got.status != wantStatus || got.trap != nil || len(mh.returnCalls) != wantReturns {
					t.Errorf("%d helper calls, status %d (trap: %v), %d returns; want 1, %d without a trap, %d",
						mh.calls, got.status, got.trap, len(mh.returnCalls), wantStatus, wantReturns)
				}
			})
		}
	}
}

type baseRun struct {
	status                             int32
	atOld, atNew, reg2AtOld, reg2AtNew uint64
	trap                               error // what wazero reported, nil when the function returned by itself
}

// runAtBase compiles proto, runs it with its frame at oldBase (registers 0 and
// 1 hold nil and false) and reads registers 2 and 3 at both addresses.
func runAtBase(t *testing.T, mh *movingHost, proto *bytecode.Proto, oldBase, newBase uint32) baseRun {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	holder, err := memadapter.New(ctx, rt, 64*1024, 1<<31)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	c := NewCompiler(ctx, rt, mh)
	gc, err := c.Compile(proto, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	code := gc.(*p3Code)
	defer func() { _ = code.Dispose() }()
	mem := holder.Memory()
	mem.WriteUint64Le(oldBase, uint64(value.Nil))
	mem.WriteUint64Le(oldBase+8, uint64(value.False))
	var r baseRun
	r.status = code.Run(make([]uint64, 1), oldBase)
	r.trap = code.PendingErr()
	r.reg2AtOld, _ = mem.ReadUint64Le(oldBase + 16)
	r.reg2AtNew, _ = mem.ReadUint64Le(newBase + 16)
	r.atOld, _ = mem.ReadUint64Le(oldBase + 24)
	r.atNew, _ = mem.ReadUint64Le(newBase + 24)
	return r
}
