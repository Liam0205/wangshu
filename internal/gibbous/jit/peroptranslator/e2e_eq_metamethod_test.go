//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

// e2e_eq_metamethod_test.go — issue #388: the inline EQ compares the raw
// bits of its operands. Bits that differ are not the answer for two tables
// or two userdata, which lua5.1 then asks for __eq; the segment has to hand
// those to host.Compare, and only those.

package peroptranslator_test

import (
	"fmt"
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

// eqKernelRounds is how many times the kernel compares its two operands in
// one call.
const eqKernelRounds = 200

// eqOperandCases set the globals A and B. want is how many of the kernel's
// comparisons are true, and leaves says whether a comparison has to leave the
// segment for host.Compare: it does when both operands are tables, or both
// userdata, they are not the same object, and the first one has a metatable.
var eqOperandCases = []struct {
	name, setup string
	want        int
	leaves      bool
}{
	{"two_numbers", `A, B = 1, 2`, 0, false},
	// Two doubles one ulp apart: the same high 16 bits, an even "tag", and low
	// 48 bits that are no address inside the arena. Past the first check they
	// would be taken for two objects of one type and the first one's header read.
	{"two_numbers_that_share_their_high_bits", `A, B = 1.03125, 1.03125 + 2^-52`, 0, false},
	{"one_table_twice", `A = {} B = A`, eqKernelRounds, false},
	{"two_plain_tables", `A, B = {}, {}`, 0, false},
	{"a_table_and_nil", `A, B = {}, nil`, 0, false},
	{"a_table_and_a_string", `A, B = setmetatable({}, {__eq = function() return true end}), "s"`, 0, false},
	{"a_table_and_a_function", `A, B = setmetatable({}, {__eq = function() return true end}), print`, 0, false},
	{"a_table_and_a_userdata", `A, B = setmetatable({}, {__eq = function() return true end}), io.stdout`, 0, false},
	{"two_functions", `A, B = print, type`, 0, false},
	{"two_coroutines", `A, B = coroutine.create(function() end), coroutine.create(function() end)`, 0, false},
	{"only_the_second_table_has_a_metatable",
		`A, B = {}, setmetatable({}, {__eq = function() return true end})`, 0, false},
	{"only_the_first_table_has_a_metatable",
		`A, B = setmetatable({}, {__eq = function() return true end}), {}`, 0, true},
	{"two_tables_sharing_a_metatable_with_eq",
		`local mt = {__eq = function() return true end}
A, B = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelRounds, true},
	{"two_tables_sharing_a_metatable_without_eq",
		`local mt = {}
A, B = setmetatable({}, mt), setmetatable({}, mt)`, 0, true},
	{"two_tables_whose_metatables_hold_the_same_handler",
		`local eq = function() return true end
A, B = setmetatable({}, {__eq = eq}), setmetatable({}, {__eq = eq})`, eqKernelRounds, true},
	{"two_tables_whose_metatables_hold_different_handlers",
		`A, B = setmetatable({}, {__eq = function() return true end}), setmetatable({}, {__eq = function() return true end})`, 0, true},
	{"two_userdata_without_eq", `A, B = io.stdout, io.stderr`, 0, true},
	{"two_userdata_with_eq",
		`getmetatable(io.stdout).__eq = function() return true end
A, B = io.stdout, io.stderr`, eqKernelRounds, true},
	{"one_userdata_twice",
		`getmetatable(io.stdout).__eq = function() return false end
A, B = io.stdout, io.stdout`, eqKernelRounds, false},
}

// TestPJ10_EqOnObjectsAsksForTheMetamethod runs a kernel whose loop body is
// one register-register EQ and counts, besides its result, the round trips
// from the segment to the host. A comparison that needs __eq looked up makes
// one each time; any other makes none, so identity tests on plain tables
// stay in the segment.
func TestPJ10_EqOnObjectsAsksForTheMetamethod(t *testing.T) {
	for _, tier := range intrinsicTiers {
		for _, c := range eqOperandCases {
			t.Run(tier.name+"/"+c.name, func(t *testing.T) {
				st := wangshu.NewState(wangshu.Options{})
				tier.setup(st)
				runOn(t, st, fmt.Sprintf(`
function K(a, b)
  local n = 0
  for i = 1, %d do
    if a == b then n = n + 1 end
  end
  return n
end
for i = 1, %d do K(1, 2) end
%s`, eqKernelRounds, tier.interpreted, c.setup))

				runs := peroptranslator.NativeRunCount.Load()
				trips := peroptranslator.DispatchHelperCount.Load()
				got := runOn(t, st, `return K(A, B)`)
				runs = peroptranslator.NativeRunCount.Load() - runs
				trips = peroptranslator.DispatchHelperCount.Load() - trips

				if want := fmt.Sprint(c.want); got != want {
					t.Errorf("K(A, B) = %s, want %s", got, want)
				}
				if runs == 0 {
					t.Fatalf("the kernel did not run as native code")
				}
				wantTrips := int64(0)
				if c.leaves {
					wantTrips = eqKernelRounds
				}
				if trips != wantTrips {
					t.Errorf("the segment went to the host %d times, want %d", trips, wantTrips)
				}
			})
		}
	}
}
