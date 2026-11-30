//go:build wangshu_p4 && wangshu_profile

package difftest

// methodNameKernelEntries is how many times the run that warms up and then forces promotion
// enters compiled code in TestTiered_MethodNameBeyondRKRange when the kernel is compiled: once
// each for its second, third and fourth call (its first call under force-all compiles it and
// still runs in the interpreter). The function that calls the kernel is a vararg function,
// which P4 does not compile; with a kernel that is not compiled the count is 0.
const methodNameKernelEntries = 3
