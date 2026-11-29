//go:build wangshu_p4 && wangshu_profile

package difftest

// eqMetamethodRunsCompiled is false for P4: its native == compares the two words and takes
// tables that differ for unequal without looking for __eq (issue #388).
const eqMetamethodRunsCompiled = false
