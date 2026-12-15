//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"

	"github.com/Liam0205/wangshu"
)

// tieredMethodNameRegisterCases are kernels whose method call reads the method name from a
// register (#400, see methodNameRegisterCases): the kernel begins with a table of 300 numbers,
// so the name is a constant beyond the range of an RK operand. setup defines the global ARG400
// the kernel is called with; stmt is the body of the kernel's loop, in which o is the first
// parameter and c the running count; last runs before the last call. The methods the kernel
// calls are host functions, so the kernel is the only function a tier can compile: it is
// called through a vararg function, which neither tier compiles, and the index handler is a
// vararg function as well.
var tieredMethodNameRegisterCases = []struct{ name, setup, stmt, last string }{
	{"a_string_receiver", `ARG400 = "abc"`, `c = c + o:len() + pad[1]`, ``},
	{"a_host_function_in_a_table", `ARG400 = {ty = type}`, `c = c + #o:ty() + pad[2]`, ``},
	{"a_method_from_an_index_handler",
		`ARG400 = setmetatable({}, {__index = function(...) if select(2, ...) == "made" then return type end end})`,
		`c = c + #o:made() + pad[3]`, ``},
	// The last call raises from the kernel when it is already compiled.
	{"a_method_that_goes_missing", `ARG400 = {ty = type}`, `c = c + #o:ty() + pad[4]`, `ARG400.ty = nil`},
	{"a_receiver_that_becomes_nil", `ARG400 = {ty = type}`, `c = c + #o:ty() + pad[5]`, `ARG400 = nil`},
}

// TestTiered_MethodNameBeyondRKRange runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. The calling chunk goes through pcall and returns a message without its position, so
// a kernel that raises is compared by its message.
//
// The run that warms up and then forces promotion has to enter compiled code
// methodNameKernelEntries times, which tells whether the kernel was compiled.
func TestTiered_MethodNameBeyondRKRange(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredMethodNameRegisterCases {
		t.Run(c.name, func(t *testing.T) {
			warmSrc := fmt.Sprintf(`
%s
function K400(o, n)
  %s
  local c = 0
  for i = 1, n do
    %s
  end
  return c
end
function CALL400(...)
  local r = K400(ARG400, 20)
  return r
end
for i = 1, 4 do pcall(CALL400) end`, c.setup, numberPad(300), c.stmt)
			runSrc := fmt.Sprintf(`
local ok, r
for i = 1, 3 do ok, r = pcall(CALL400) end
%s
local ok2, r2 = pcall(CALL400)
return ok, r, ok2, (string.gsub(tostring(r2), "^[^:]*:%%d+: ", ""))`, c.last)
			warm, err := wangshu.Compile([]byte(warmSrc), "method-name-warm")
			if err != nil {
				t.Fatalf("wangshu compile (warm): %v", err)
			}
			run, err := wangshu.Compile([]byte(runSrc), "method-name-run")
			if err != nil {
				t.Fatalf("wangshu compile (run): %v", err)
			}
			interp := newInterpBaselineState()
			baseline := runTieredClear(t, interp, warm, run, false, "baseline")
			if n := interp.GibbousEntries(); n != 0 {
				t.Errorf("the interpreter-only baseline entered compiled code %d times", n)
			}
			if oracle != "" {
				if want := runOracle(t, oracle, wrapForOracle("do "+warmSrc+"\nend\n"+runSrc)); baseline != want {
					t.Errorf("interpreter vs oracle:\n  wangshu: %q\n  oracle:  %q", baseline, want)
				}
			}
			tiered := newInterpBaselineState()
			if got := runTieredClear(t, tiered, warm, run, true, "warm, then force-all"); got != baseline {
				t.Errorf("warm, then force-all diverged from the interpreter:\n  tiered:      %q\n  interpreter: %q", got, baseline)
			}
			if n := tiered.GibbousEntries(); n != methodNameKernelEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d (%d protos promoted)",
					n, methodNameKernelEntries, tiered.PromotionCount())
			}
			forced := wangshu.NewState(wangshu.Options{})
			forced.SetForceAllPromote(true)
			if got := runTieredClear(t, forced, warm, run, false, "force-all"); got != baseline {
				t.Errorf("force-all diverged from the interpreter:\n  force-all:   %q\n  interpreter: %q", got, baseline)
			}
			auto := newAutoState()
			if got := runTieredClear(t, auto, warm, run, false, "auto"); got != baseline {
				t.Errorf("auto diverged from the interpreter:\n  auto:        %q\n  interpreter: %q", got, baseline)
			}
			t.Logf("result %q; entries into compiled code: warm then force-all %d, force-all %d, auto %d",
				baseline, tiered.GibbousEntries(), forced.GibbousEntries(), auto.GibbousEntries())
		})
	}
}
