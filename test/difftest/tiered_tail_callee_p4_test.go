//go:build wangshu_p4 && wangshu_profile

package difftest

// tailCalleeEntries: each of the three callers of TestTiered_TailCalleeOfCompiledCode is called
// six times. The first call compiles the caller on its way in and still runs it in the
// interpreter, whose TAILCALL enters the callee's native code: one entry. The other five enter
// the compiled caller, and its tail callee runs its native code as well: two entries each.
// With the tail callee of compiled code left to the interpreter the count is 18.
const tailCalleeEntries = 3 * (1 + 5*2)
