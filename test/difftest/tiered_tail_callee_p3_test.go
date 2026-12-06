//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

// tailCalleeEntries: P3 leaves a tail callee to the interpreter, and which of the callers it
// compiles is not what TestTiered_TailCalleeOfCompiledCode is about there; the count is not
// checked.
const tailCalleeEntries = -1

// selfTailLoopHits: P3 has no self-tail-call loop; TestTiered_SelfTailCallLevels only
// compares results there.
func selfTailLoopHits() int64 { return -1 }
