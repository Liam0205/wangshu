//go:build wangshu_p3

package wasm

import (
	"context"

	"github.com/tetratelabs/wazero/api"

	"github.com/Liam0205/wangshu/internal/bridge"
	"github.com/Liam0205/wangshu/internal/bytecode"
)

// Compile-time assertion: p3Code implements bridge.GibbousCode (Proto/Run/PendingErr).
var _ bridge.GibbousCode = (*p3Code)(nil)

// p3Code is P3's bridge.GibbousCode implementation (02-translation §5.3).
type p3Code struct {
	compiled api.Closer   // wazero CompiledModule (Close to release)
	module   api.Module   // instantiated module (Close to release)
	fn       api.Function // entry "run" (base i32) -> status i32
	proto    *bytecode.Proto
	ctx      context.Context

	// slot is this module's run slot number in the shared env.table (PW10 R3 Arch-2);
	// hasSlot false means the table-full sentinel (not registered) → gibbous→it falls
	// back to synchronous Run.
	slot    uint32
	hasSlot bool

	// active counts the Run calls on this code that have not returned, and nested holds
	// one more entry function for each level of that nesting beyond the first (see Run).
	// Between calls nested keeps at most maxKeptNested of them. Neither field is
	// synchronized: a p3Code belongs to the Compiler of one State (every State makes its
	// own Bridge and Compiler), and a State runs on one goroutine at a time.
	active int
	nested []api.Function

	// pendingErr records a wazero internal error (rare; when run returns a non-nil err).
	pendingErr error
}

// maxKeptNested is how many nested entry functions a code keeps while no call of it is in
// progress.
const maxKeptNested = 64

// Proto implements bridge.GibbousCode.
func (c *p3Code) Proto() *bytecode.Proto { return c.proto }

// Run is the crescent→gibbous entry (04-trampoline §2): passes base i32, wazero
// executes, returns status (0=OK / 1=ERR). One cross-layer hop (PW0 spike measured 36.7ns).
//
// stack reuse (CallWithStack zero-alloc path, PW0 spike measured 14.8ns): the caller
// passes a []uint64 of len≥1, stack[0]=base as input, and after return stack[0]=status.
//
// A wazero Function executes on one native stack of its own and starts every call at the
// top of it. Run can be entered again before an earlier Run on the same code has returned:
// the compiled function calls a helper, the helper runs Lua (a metamethod handler, an
// iterator, a host function that calls back), and that Lua calls this function. Calling
// the same Function then would run the inner call over the frames the outer one is
// suspended in, so each level of such nesting gets a Function of its own, made the first
// time the level is reached and kept. Calls from compiled code to compiled code
// (call_indirect) do not come through here; they stay on the stack they are on.
//
// A Function owns its stack (10 KiB to start with), and a function that recurses through
// here reaches as many levels as the call depth allows. When the outermost call returns,
// the Functions beyond maxKeptNested are let go.
func (c *p3Code) Run(stack []uint64, base uint32) int32 {
	fn := c.fn
	if c.active > 0 {
		if c.active > len(c.nested) {
			c.nested = append(c.nested, c.module.ExportedFunction("run"))
		}
		fn = c.nested[c.active-1]
	}
	c.active++
	stack[0] = uint64(base)
	err := fn.CallWithStack(c.ctx, stack)
	c.active--
	if c.active == 0 && len(c.nested) > maxKeptNested {
		kept := make([]api.Function, maxKeptNested)
		copy(kept, c.nested)
		c.nested = kept
	}
	if err != nil {
		c.pendingErr = err
		return 1
	}
	return int32(stack[0])
}

// PendingErr returns the most recent wazero internal error from Run (read by the trampoline).
func (c *p3Code) PendingErr() error { return c.pendingErr }

// Slot implements bridge.GibbousCode (PW10 R3): returns run's slot number in the shared
// env.table + whether it is registered. hasSlot=false (table-full sentinel) ⟹ gibbous→it
// falls back to synchronous Run.
func (c *p3Code) Slot() (uint32, bool) { return c.slot, c.hasSlot }

// Dispose releases wazero resources (idempotent).
func (c *p3Code) Dispose() error {
	if c.module != nil {
		_ = c.module.Close(c.ctx)
		c.module = nil
	}
	if c.compiled != nil {
		_ = c.compiled.Close(c.ctx)
		c.compiled = nil
	}
	return nil
}
