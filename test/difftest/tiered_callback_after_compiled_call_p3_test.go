//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

// eqMetamethodRunsCompiled reports whether code compiled on this build calls the __eq
// metamethod when == compares two tables.
const eqMetamethodRunsCompiled = true

// callbackKernelEntries is how many times the run that warms up and then forces promotion
// enters compiled code when the kernel of TestTiered_CallbackAfterCompiledCall is compiled:
// once for the callee in the kernel's first call, which the interpreter still runs (the first
// of the two calls there compiles the callee), and once each for the kernel's second and third
// call. A compiled kernel reaches the callee through call_indirect, which is not an entry. An
// interpreted kernel would enter the compiled callee twice in each of those calls: five
// entries.
const callbackKernelEntries = 3
