//go:build wangshu_p4 && wangshu_profile

package difftest

// eqMetamethodRunsCompiled is false for P4: its native == compares the two words and takes
// tables that differ for unequal without looking for __eq (issue #388).
const eqMetamethodRunsCompiled = false

// callbackKernelEntries is 0 for P4, which means the count is not checked: there it is the
// same whether or not the kernel is compiled.
const callbackKernelEntries = 0

// stackMoveKernelEntries is 0 for P4, which means the count is not checked and the kernels of
// TestTiered_ValueStackMovesInAMetamethod only have their results compared. No single count
// fits there: measured on amd64, five kernels (index, newindex, global_read, global_write and
// the generic for with a host iterator) enter compiled code 0 times, method_lookup 4 times
// and the rest twice.
const stackMoveKernelEntries = 0

// reentryKernelEntries is 0 for P4, as stackMoveKernelEntries is: the kernels of
// TestTiered_KernelEnteredAgainFromItsOwnHelper only have their results compared.
const reentryKernelEntries = 0

// reentryCallerEntries is 0 for P4 for the same reason: the kernels of
// TestTiered_CallerEnteredAgainFromItsCalleesHelper only have their results compared.
const reentryCallerEntries = 0
