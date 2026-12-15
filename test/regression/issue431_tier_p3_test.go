//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package regression

import "github.com/Liam0205/wangshu"

// issue431NativeTier says the compiled code of this build is P4's native code.
const issue431NativeTier = false

// issue431Batch is how many loop back edges compiled code runs between two
// consultations of the step budget and the context, when either is armed.
const issue431Batch = 64

// issue431Consults counts the times compiled code came back to Go from a loop
// back edge: under the Wasm tier, the calls of Safepoint.
func issue431Consults(st *wangshu.State) int64 { return st.SafepointCalls() }

func issue431SegHits() int64 { return 0 }
