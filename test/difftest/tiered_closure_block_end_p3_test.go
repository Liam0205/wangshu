//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

// closureAfterLoadBoolRunsCompiled reports whether force-all runs compiled, on this build, the
// kernels of tieredClosureBlockEndCases in which a LOADBOOL that skips nothing comes right
// before a CLOSURE with pseudo-instructions. P3 compiles them.
const closureAfterLoadBoolRunsCompiled = true
