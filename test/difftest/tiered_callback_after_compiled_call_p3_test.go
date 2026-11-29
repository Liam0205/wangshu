//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

// eqMetamethodRunsCompiled reports whether code compiled on this build calls the __eq
// metamethod when == compares two tables.
const eqMetamethodRunsCompiled = true
