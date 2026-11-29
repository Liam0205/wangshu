//go:build wangshu_p4 && wangshu_profile

package difftest

// closureAfterLoadBoolRunsCompiled is false for P4. Its CFG starts a block at each of the two
// words after every LOADBOOL, so in these kernels a block starts with the CLOSURE's
// pseudo-instruction, and AnalyzeNative turns away a function with a block boundary inside
// pseudo-instructions. On amd64 some of them still compile through head-op replay and on arm64
// none does, so the test does not ask for entries into compiled code on this build.
const closureAfterLoadBoolRunsCompiled = false
