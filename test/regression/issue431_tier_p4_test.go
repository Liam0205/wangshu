//go:build wangshu_p4 && !wangshu_p3 && wangshu_profile

package regression

import (
	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

// issue431NativeTier says the compiled code of this build is P4's native code.
const issue431NativeTier = true

// issue431Batch is how many loop back edges compiled code runs between two
// consultations of the step budget and the context, when either is armed.
const issue431Batch = 4096

// issue431Consults counts the times compiled code came back to Go from a loop
// back edge: under the native tier, the loops that ran out of loop fuel. The
// count is the process's, not the State's; no test of this package runs in
// parallel with another.
func issue431Consults(_ *wangshu.State) int64 { return peroptranslator.LoopFuelExitCount.Load() }

func issue431SegHits() int64 { return peroptranslator.SegToSegHitCount.Load() }
