//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

// methodNameKernelEntries is 0 on P3: a method name beyond the range of an RK operand is loaded
// by a LOADK of a string constant, and P3 does not compile a function that has one. The
// kernels of TestTiered_MethodNameBeyondRKRange run in the interpreter under every setting
// there, and compiled P3 code never executes a SELF whose name is in a register.
const methodNameKernelEntries = 0
