# P1 实现进度

> 状态:**P1 全里程碑 M0-M14 + 收尾轮(原"已知简化"清单)已完成**(2026-06-12)。
> 本文记录每个完成里程碑的产出、验收结果,以及与设计文档的对账。
>
> 设计文档参考路径见 [00-overview](./00-overview.md);每个里程碑列对应文档 §。

## 已完成里程碑(M0-M14)

| M | 内容 | 主要文件 | 单测 | 提交 |
|---|---|---|---|---|
| M0 | 工程地基:go.mod/Makefile/.githooks/ci.yml/.golangci.yml/oracle 校验脚本 | `Makefile`, `.githooks/`, `.github/workflows/ci.yml`, `scripts/` | hook 拦截手测、`make all` 通过 | `eaf944c` |
| M1 | arena 分配器:bump + grow + 双视图 backing + null GCRef 保留 + 注入点 | `internal/arena/arena.go` | 11 用例 | `a34c680` |
| M2 | NaN-boxed Value:8 个 tag、IsNumber/IsCollectable/Truthy、NaN 规范化 | `internal/value/value.go` | 9 用例 | `e209dba` |
| M3 | object 布局:GCHeader 位字段 + 六类对象读写 helper | `internal/object/` | 8 用例 | `0a62aab` |
| M4 | bytecode ISA:38 opcode + 编解码 + Proto + ICSlot + int2fb | `internal/bytecode/` | 9 用例 | `e8f24a0` |
| M5 | mark-sweep GC:STW + 双白 + gray stack + R1..R9 根 + shadow stack + JSHash intern | `internal/gc/` | 9 用例 | `336e98e` |
| M6 | lexer:21 关键字 + 全 token + 数字/字符串/注释 + 四种换行 | `internal/frontend/{token,lex}/` | 11 用例 | `c726e33` |
| M7 | parser:递归下降 + 优先级爬升 + AST(后补 ParenExpr) | `internal/frontend/{ast,parse}/` | 全文法覆盖 | `4ff15cc` |
| M8 | codegen:expdesc/freereg 水位线 + 跳转回填 + 常量去重 + 黄金字节码 | `internal/frontend/compile/` | 9 黄金测试(02 §8 逐字节)| `6f63bce` |
| M9 | 解释器最小循环:大 switch + reentry(Lua 调用不增 Go 栈) | `internal/crescent/` | 7 端到端 | `f6df2ab` |
| M10 | GC 接入:根注入 + 分配点 safepoint + LinkSweep/计费 | `internal/crescent/alloc.go` | 4 GC 压力 | `10b3e87` |
| M11 | 元表 + pcall:__index/__newindex 链、算术元方法、callLuaFromHost | `internal/crescent/meta.go` | 9 端到端 | `f7812b1` |
| M12 | stdlib + host fn:base/math/string 最小集、HostFn 注册与同步调用 | `internal/stdlib/` | 9 端到端 | `96a9b7f` |
| M13 | 公共 API:Compile/Program/NewState/Value、vararg 完整化 | `wangshu.go` | 7 公共 API | `0d1c211` |
| M14 | 三套测试:conformance + difftest(差分测试 5.1.5)+ 三档基准 | `test/`, `benchmarks/baseline/` | 全绿 | `5cc5a6a` |

## 收尾轮(原"已知简化"清单,全部完成)

| 项 | 完成内容 | 设计文档 | 提交 |
|---|---|---|---|
| table 存储 | arena 原生 array+hash(主位置+冲突链、迁位插入、rehash 选最优 asize、border 二分、rawNext 迭代);旁路 Go map 移除 | 01 §5.2 | `1ab4beb` |
| generic for | TFORLOOP 完成 + next/pairs/ipairs | 05 §10.2 | `1ab4beb` |
| IC 命中路径 | icGetTable/icSetTable 五类指令(同表+同代次+同键校验,mono IC,array/node 直达);LoadProgram 改 State 私有浅拷贝(IC/常量不跨 State 串台) | 05 §6 | `c04010e` |
| string pattern | 完整 lstrlib 引擎(字符类/集合/量词/锚点/捕获/%b/%1-%9)+ find/match/gmatch/gsub/format/byte/char;string 库表挂 per-type __index(`("x"):upper()`) | 10 §7 / 07 §1.2 | `c167ad6` |
| stdlib 必做列 | table(insert/remove/concat/sort/getn/unpack)、math 补全(fmod/modf/random/三角/deg/rad + pi/huge)、os(time/clock/date/getenv)、io.write、unpack/xpcall;**io 三个标准流 + io.read/io.lines 与 debug 的 traceback/getinfo 在 2026-07-29(#205)补上**(见下方对账条目) | 10 裁剪表 / 10 §10.1.1 / 09 §13.4 | `72a09d5` + #205 一轮 |
| 协程 | 路线 B:yield 哨兵经显式错误通道冒泡(08 §3.4 对称机制),pendingResume 记录恢复点,resume 参数写回 yield CALL 结果寄存器;coroutine.create/resume/yield/status/wrap/running;跨 thread upvalue 经 uvOwner | 08 §3 | `c0f2ba9` |
| 错误目录 | chunkname:line: 位置前缀(error level 语义,level=0 不加)+ traceback(顶层未捕获自动附)| 09 | `473e4dd` |
| 弱表/finalizer | GC 标记表时读元表的 __mode(2026-11-29 之前是 setmetatable 时解析并缓存进 GCHeader flags,见本文 2026-11-29 一节),GC clear 弱分支激活;SetFinalizerRunner + __gc 创建逆序执行 | 06 §8.4/§10、07 §13 | `7078fcf` |
| arena ABI | wangshu.Arena 四类型列(float64/int64/bool/string)+ presence bitmap + 字符串池去重;Program.Call(state, arena, args);脚本侧 arena.col[i] 零拷贝即时装箱、只读、ColInt64 2^53 护栏 | 11 §3-§5 | `5122ae8` |
| difftest 生成器 | 受控文法随机脚本(类型化局部池),200 确定性种子差分测试官方 5.1.5 全部逐字节一致 | 12 §3.2 | `e1ddf2f` |
| per-item drop-in 子集 | `State.SetGlobal/GetGlobal/Call(fn,args...)` + `Register/RegisterModule` + 公共 `HostFn` 类型;`Value` 加 `kFunction` kind(外部不可构造,只能 GetGlobal 取);State pin 表 + GC 根接入(`PinRef/UnpinRef/visitExtraRefs`),globals 覆盖与 freelist 复用下旧 fn Value 仍安全可调;`Value.Release()` 显式释放 pin 槽 | 11 §7.1 / §9.1 (issue #1) | `87031c2` + `cb6e1ae` |
| 公共 Table API | `State.NewTable` + `Value.AsTable` + `Table.Set/SetIndex/Get/GetIndex/Len`;`Value` 加 `kTable` kind(同 kFunction 经 pin 表挂 GC 根);`fromInner` 升级为 `fromInnerWithPin`,Program.Run/Call 与 State.Call 返回路径能携带 table/function 引用;支持嵌套 table 与 mixed-type list 作 Lua 表 round-trip | 11 §4.5 (issue #2) | `2b55e11` |
| 严格沙箱模式 | `Options.HideFileLoaders bool`:从 globals 刮除 `loadfile`/`dofile`/`loadstring`/`load` 四件套(置 Nil);脚本调用 fatal `attempt to call global 'X' (a nil value)`,对位 gopher-lua 嵌入式沙箱传统;与 `AllowFileLoad=true` 同设 NewState panic fail-fast。默认行为不变(PUC 5.1.5 oracle 差分测试不退化) | 10 §12.1 LibsSafe 思路最小完成 (issue #3) | `09fdd72` |
| context cancellation 钩子 | `State.SetContext(ctx)` / `RemoveContext`:VM 在 chargeStep 同一抢占点(循环回跳(back edge,泛型 for 的回跳是 TFORLOOP 后面那条 JMP) + 函数进帧)检查 `ctx.Err()`,事件触发(wall-clock timeout / 上游 Cancel)中止 Run/Call 返回 Go error(pcall 可捕获);跨 goroutine 由 atomic.Pointer 保护;chargeStep 三处调用点合一(stepBudget 外层 if 拿掉,内部短路),零额外抢占点 | 11 §10 / 与 SetStepBudget 并存 (issue #4) | `27b4f2e` |
| Table.ForEach 任意 key 迭代 | `func (t *Table) ForEach(fn func(key, val Value) bool) error`:转发 internal `RawNext` 循环(raw 迭代,与 stdlib next/pairs 同源,迭代序确定性);fn 返 false 提前终止;key/val 走 `fromInnerWithPin` 自动登记 pin 槽。issue #2 SetIndex 写入的对称读出能力,完整读写闭环 | 11 §4.5 (issue #5) | `4f855d2` |
| globals baseline 状态隔离 | `State.MarkGlobalsBaseline` 拍当前 _G 字符串 key 快照、`ResetGlobalsToBaseline` 非 baseline key 清空 + baseline key 复原;baseline 复合值经 `visitExtraValues` 入 GC 根(与 pin 表是 GCRef-bearing value 必须遵守的不变式的两面:pin 管「公共 API 暴露的长持 GCRef」、baseline 管「内部状态恢复需要的长持 GCRef」);对位 gopher-lua statePool snapshotBaselineValues + resetToBaseline 模式 | 10 §12.1 hardening (issue #6) | `3d34839` |
| CallInto 零分配边界路径 | `State.CallInto(dst []Value, fn, args...) (n int, err)`:返回值写进调用方拥有的 `dst`,标量(bool/number)整条 round-trip 0 alloc。消除旧 `Call` 的双拷贝地板成本(VM 栈→inner slice→public slice,72 B / 2 allocs/call,与脚本复杂度无关)——内部 `callOnStack` 零拷贝切 `th.stack` 活动区(返回值只在下次进入 VM 或宿主触发收集(`Collect()` / `MaybeCollectNow()`)之前有效:runningThread 复位后主线程的栈不是 GC 根，#292 一轮订正了原先「mainTh 仍是常驻根」的说法),门面层复用 `innerArgsBuf` + 写调用方 dst。`Call` 保留为独立拷贝的便捷写法(返回值跨下次 Call 仍可读),内部走 callOnStack 后 append 一次。⚠️ 约定:CallInto 返回值底层是复用栈,下次进入 VM 前消费完;string 仍拷 arena 字节、复合值仍经 pin 表 | boundary-dominated 嵌入优化 (issue #8) | `CallInto` |
| step budget 按字节工作量记账 | 共享 `doConcat`(`internal/crescent/call.go`,fast path + slow-path plain fold)调 `chargeBulkWork(len)`(`internal/crescent/state.go` 新增),按 `len >> 6`(1 步 / 64 字节)把 CONCAT 拷贝 + intern 的字节工作量折算进 step budget,使预算成为**字节工作量的度量**而非仅指令条数。动机:`preempt()` 原本每指令边界只把 stepUsed 加 1,单条 CONCAT 能做与字符串长度成正比的无界工作 ⟹ `for i=1,N do glob=cat(i) end`(cat 内 `return "<~15KB 字面量>"..i`)每次迭代只扣约 2 步却拷贝约 15KB,1<<20 预算允许约 50 万次迭代、单次 prog.Run 约 2.7s wall-clock,4×run 触发 Go fuzz 10s per-input 看门狗(concat 风暴 crasher 家族 #166/#167 根因)。三层(P1 executeLoop / P3 wasm h_concat / P4 native host.Concat)全部路由同一 doConcat,单点记账覆盖所有 backend,差分对称性不破;<64B 记 0 步、1MiB concat 记约 16K 步(约 1.5% 预算),正常程序不受影响。比率 `>>6` 是按最慢的 CI runner(比本地慢约 10×)实测收紧后的值。**当时点名的下一批候选无界单指令算子(string.rep / string.format / table.concat)已于 2026-08-03 解决**,见下一行 | concat 风暴家族根因 (#166/#167,PR #168) | `88e724f` + `ab27936` |
| 三个批量字符串构造函数按字节记账 | `internal/crescent/state.go` 把 `chargeBulkWork` 导出成 `ChargeBulkWork`,`string.rep`(`stdlib.go::stringFnRep`,`len(s)*n`)/ `string.format`(`stringlib.go::stringFnFormat`,`len(out)`)/ `table.concat`(`tablelib.go::tableFnConcat`,分隔符字节 + 各元素字节之和)各自按**产出字节数**走**同一个**计量器,于是「批量工作」在 step budget 里只有一个定义、而不是三个会互相漂移的阈值。动机:上一行点名的三个候选确实是同类风险——实测在 1<<20 step budget 内、且**完全没有触发预算**的情况下,三者各自的紧循环分别跑 **21 秒 / 20 秒 / 53 秒**,单次 `prog.Run` 就已超过 Go fuzz 的 10 秒 per-input 看门狗,而 `FuzzAutoPromote` 每个输入要跑**四次** Run(与 concat 风暴家族相同的机制)。记账后 21/20/53 秒变 **46/90/70 毫秒**且预算正确触发;八种普通写法(含 1 MiB 的 `string.rep`、10000 元素的 `table.concat`)与 lua5.1 逐字节一致——1 步 / 64 字节的比率下 1 MiB 产出约记 16K 步、占 1<<20 预算约 1.5%。**`table.concat` 必须按字节而不是元素个数记账**:它的遍历本来就被表的长度界住,所以按个数看永远便宜——256 个元素听起来微不足道,而每个元素 2 KiB 时实际要 53 秒。这与 §4.9 那一类 hardening 上限(`string.rep` 的 1 GiB、`string.format` 的 width/precision)是**两件事**:那些是「宿主进程不可崩」的 fail-fast 上限,本行是预算记账,一次调用可以既在上限之内又把预算耗尽 | concat 风暴家族的下一批 (#222,commit `7119391`) | `7119391` |

## P1 总验收结果(roadmap §4 / 12 §10)

- **三档 ≥2x over gopher-lua**:✅ Xeon 6982P-C 实测(IC 完成后):
  simple 275ns vs 874ns = **3.18x**;arith 311ns vs 966ns = **3.10x**;
  loop 15.1µs vs 34.4µs = **2.28x**。分配 5 allocs/op vs gopher 8-124。
- **benchmark-game 真实负载**(benchmarks/realworld,P1 性能轮后):
  fib 1.31x、binary-trees 1.09x、spectral-norm 1.43x、fannkuch 0.82x、
  nbody 1.08x over gopher-lua——五项中四项反超(性能轮前 0.77x-1.17x,
  binary-trees/fannkuch/spectral-norm 曾落后)。剩余短板 fannkuch(表
  索引/交换密集):IC 命中仍付 accessor 间接层,直达偏移方案(DataOff)
  实测因校验复杂度得不偿失被否决,记 P2 IC 演进输入。五脚本返回值与官方
  lua5.1 逐字节一致(TestRealWorld_OracleParity)。
- **P1 性能轮**(同 commit 区间):closeUpvals maxOpenIdx 快路径
  (binary-trees -30%)、GC pacing 补附属块统计、根扫描免 map 分配、
  callHost 实参池(spectral-norm -36%)、State.Call 跨 Run 复用主 thread
  (simple 275→98ns)、表槽初始化批量化。
- **与官方 Lua 5.1.5 输出逐字节一致**:✅ seed corpus 70 用例 + 随机生成
  500 种子全部 byte-equal。oracle 源码编译供给(`~/.local/bin/lua5.1`)。
- **官方测试套移植**(test/luasuite):lua-5.1-tests 的一个子集原样运行(与上游**逐字节相同**),
  vararg/sort/pm 整文件通过,其余截断到豁免线(setfenv/debug/
  io 对象/setlocale/string.dump/require,均对应豁免注册表),前缀全过;
  stopAt 表强制登记、豁免线只许前移。
  ⚠️ **覆盖率口径纠正(2026-08-29)**:这一条历来只写「文件数 + 前缀全过」,不带覆盖率,
  读起来像全套跑过了。实测:套件文件数**少于上游**,按行号算只跑约一半,
  只有少数文件从头跑到尾(`events.lua` 只跑 3 行)。更细的一格是**「在套件里」不等于「在跑」** ——
  有文件开头就是 `if T == nil then ... return end`(官方 testC 调试库,本仓不提供),整文件零断言;
  所以按行号算的占比与已跑行数都不能当执行证据,要用执行侧的量(实际执行的断言次数)核。
  准确数字读 `test/luasuite/luasuite_test.go` 的 `stopAt` 表与 `resumeAt` 表(**文件数与占比不在本文写死**,
  这类量写进文档就会变成陈旧计数);口径与判据见
  [12](./12-testing-difftest.md) §2.1a,反思 [[2026-08-29-conformance-coverage-and-tiered-oracle-diff]]。
- **长时间稳定性承诺**:freelist 循环复用(22000 轮分配密集脚本 arena 稳定
  17.4KB);深递归 `stack overflow` 可恢复(LUAI_MAXCALLS=20000 等价);
  pcall 自递归 `C stack overflow`(LUAI_MAXCCALLS=200 等价)先于 Go 栈
  fatal;`-race` 下 Program 跨 16 goroutine 共享验证。
- **`make all` 检查**:✅ gofmt 空、golangci-lint 0 issues、`go test -race` 全绿;
  三平台交叉编译冒烟(386/windows-amd64/darwin-arm64)进 CI。

## 审查核销轮(外部逐提交审查 → 集中修复)

外部代码审查逐函数对照官方源码,12 轮报告共发现 22+ 项真实问题,
集中修复轮全量核销(每项独立提交,`95b51a3..`)。重点:

- **DoS 级**:constFold 丢弃带跳转链的 eKNum(`(true and 7 or -1)+1` 一行
  Go panic 崩宿主,潜伏自 M8)→ isnumeral 同构 + Program.call recover 兜底;
  SETLIST 批号超 9-bit 截断卡死 → 官方 C=0+裸批号路径;深嵌套/无限循环 →
  parse 深度护栏 + back edge 指令预算。
- **静默给出错误结果**:lexer 数字非贪心(`return 1or 2` 被接受执行)→ 官方
  read_numeral 贪心重写;`(a)=5` 被接受 → ParenExpr 全包;table.remove
  越界删末元素;math.max 首参吞错;Fb2Int 缺 &31 掩码。
- **内存/资源**:arena 尺寸入口 uint32 回绕(4GiB 请求"成功"切 8 字节)→
  uint64 域检查 fail-fast;对象尺寸公式四处手写 → object.SizeOf 单源;
  hostFn 注册表无界增长(gmatch/mountArena)→ 引用计数槽回收。
- **官方测试套驱动**(test/luasuite 移植扫出):break/repeat 漏发 CLOSE
  (闭包捕获循环变量后 break 读脏值)、return 短路链快路径卡死、pattern
  %z/未闭合捕获 panic/%q 格式、gsub/sort 走元方法、gmatch 空匹配推进、
  near 原文(txtToken)、luaO_chunkid 同构、错误措辞 luaL_checknumber
  格式、5.0 兼容别名(math.mod/foreach/gfind)。

## 与设计文档的对账(实现形式差异,均为接口等价)

| 设计点 | 设计文档形式 | 实现形式 | 对账结论 |
|---|---|---|---|
| 值栈/CallInfo 位置 | 住 arena(05 §1.2),Thread 对象 word 字段 | Go slice(crescent.thread struct) | **接口等价、P3 迁移点已留**:backing 注入点(`arena.Options.NewBacking`,06 §1.1 唯一硬性前瞻义务)已就位;协程"状态冻结"语义已可工作(yield 保留 CallInfo 链)。物理搬迁是 P3 wazero memory 接管时的工作,届时 stack/cis 切 arena 视图不动 opcode 语义 |
| per-item API 栈机风格 | `PushNumber/ToNumber/Top/Pop/GetGlobalFn/CallFn` 等(11 §7.1 草图,gopher-lua 栈机) | `State.SetGlobal/GetGlobal/Call(fn,args...)` + `Register/RegisterModule`(列表风格) | **形式裁剪、能力等价**:pineapple 一类「fn 一次取出 + 循环 per-item Call」用法由 GetGlobal+Call 覆盖;Push/Pop 栈机风格未做(若未来 gopher-lua 迁移负载明确需要再补)。HostFn 收 args 中 table/function/userdata 仍映射 Nil(本期 fromInner 收紧)、host closure 从 Go 端直接 Call 仍未开 |
| host closure 从 Go 端 Call | 任意 closure 一视同仁可被 `state.Call` 调起(11 §1.5) | internal `State.Call` 见 host closure 直接报错(`call.go:hostCheck`) | **有意裁剪、不影响主线**:`Register` 注册的 host fn 仍可由 Lua 内调用正常工作;Go 端「state.Call(hostFn,…)」用法未开,等真有需求时补 callHost 入口的脚手架(临时栈帧) |
| 开放 upvalue 链 | 按 stackIdx 降序单链(05 §8.3) | Go map(stackIdx → uvRef)+ uvOwner(uv → thread) | 共享语义等价(同槽同 uv);降序链是值栈 arena 化的配套,一并留 P3 |
| executeSignal 三态 | sigReturn/sigYield/sigError 枚举(08 §3.3) | 显式 *LuaError 返回 + errYieldSentinel 哨兵 | 同一冒泡通道,哨兵区分;08 §3.4 "yield↔error 对称"的最小实现 |
| 协程对象 | Thread 对象住 arena(01 §5.6) | arena 里只有头的 Thread 对象(word7 = 注册表下标)+ Go 注册表记录(值栈 / CallInfo 是 runtime 自己的 arena 段) | **回收语义已对齐**(#291,2026-10-04):原先是 lightuserdata 句柄，所有非 dead 协程都是 GC 根;现在没有引用的协程被回收，弱表照常清，见 08 §6.1。栈仍不放进 Thread 对象自己的字段 |
| xpcall handler 时机 | 栈展开前调用(09) | 出错点调用(2026-10-02 起) | **已对齐**(#279 本地审查补修):原先在捕获后调用、栈已回滚,`xpcall(f, debug.traceback)` 只看到调用 xpcall 的那一帧;现在按 5.1 的 `luaG_errormsg` 在出错点调用，见 09 §6.2 |
| C 调用深度的起点 | `LUAI_MAXCCALLS` = 200;宿主运行 chunk 的 `lua_pcall` 本身是一层 `luaD_call`,lua5.1 独立解释器另外还有 `lua_cpcall(pmain)` 一层 | 宿主运行 chunk(`callOnStack`)计一层，与嵌入式 PUC 一致 | **已知限制，只剩 lua.c 独有的 1 层**(2026-10-02 #276-#279 本地审查):原先主 chunk 从深度 0 开始，比嵌入式 PUC 多走 1 层;第六轮审查用内嵌 oracle 查出后改为计入宿主那一层，`test/fuzz/cdepth_oracle_test.go::TestCDepthMatchesEmbeddedPUC` 在六种写法上与 oracle 逐字节一致。与 lua5.1 独立解释器相比仍浅 1 层(`__index` 自递归 197 对 196),那是 lua.c 自己的 `lua_cpcall(pmain)`,嵌入式 VM 没有，不模仿。差分侧按 `SkipClassError` 的「实现常数类护栏」跳过 |
| 语法层数的起点 | `lparser.c` 的 `enterlevel` 记在 `nCcalls` 上，同一个 200 | `parse.maxParseDepth` = 200,减去当前 C 调用深度(`ParseAtCDepth`) | **已知限制，同上一行**:计层位置一致(块与子表达式各一层),随调用深度的变化一致，与嵌入式 PUC 逐字节一致;与 lua5.1 独立解释器相比多 1 层(顶层 197 对 196),来源就是上一行 lua.c 的那 1 层 |
| ephemeron | 弱键表的值无条件标活,不看键活不活(07 §13.5;5.1 没有 ephemeron,官方也是这样) | 同设计 | 一致 |

## 重要实现决策与差分修偏记录

- **字符串字面量惰性 intern**(Proto.StringLits/StringLitIdx):Program 跨 State 共享,
  每 State 私有 intern + 私有 IC(11 §1.3 定稿的并发细化)。
- **错误传播**:显式 `*LuaError` 返回贯穿主循环;host→Lua 重入边界(callLuaFromHost)
  负责 CallInfo 回滚(05 §9 定稿)。yield 复用同一通道(哨兵)。
- **差分修偏实例**(12 §0 机制起效的证据):rawEqual NaN bits、%.14g 的 inf/nan 措辞、
  and/or 的 VCALL 单值收敛、VARARG 落点回填、ParenExpr 强制单值、return-vararg
  多值、break 双层块、多值 return 末位 eCall 的 A 覆盖。全部由 conformance/
  difftest 捕获后当步修复。
- **oracle 差分巡检的 stdlib 语义修偏(2026-07-28,#192/#193/#194/#196 一轮六个根因)**:
  四个 issue 报四处,实际修了六处,另有一处是本分支自己 45 秒 fuzz 冒烟跑出来的。

  | 根因 | 落点 | 修法要点 |
  |---|---|---|
  | C99 `nan(n-char-sequence)` 未被消费(#192) | `internal/crescent/number.go` | 只在 `)` 真的存在时才消费整组;未闭合的 `nan(` 保留裸词照旧被拒;`inf(...)` 无此形式仍拒 |
  | `tonumber(x, 10)` 整条路由错(**无 issue,扫描发现**) | `internal/stdlib/stdlib.go` | PUC 在校验范围之前、读 arg 1 之前就判 `base == 10` 并走标准转换。一个原因造出六条分歧(`"1.5"`/`"0x10"`/`"1e3"`/`"inf"`/`"nan"`/number 实参),五条没有任何 issue 记录;现在无 base 与 base 10 共用一个 helper |
  | `%d`/`%i` 精度 0 配值 0 丢符号(#196) | `internal/stdlib/stringlib.go` | C 转换出零个数字但仍输出 `+`/空格 flag 的符号,Go 连符号一起丢。新增 `cSignedFormat` 只在这个角落手写,与隔壁 `cUnsignedFormat` 同一手法(10 §5.2.1b) |
  | `table.insert` 的 5.1 语义本来没有边界检查(#194) | `internal/stdlib/tablelib.go` | `position out of bounds` 属 5.2+;5.1 的 `tinsert` 无检查,`e = #t+1`、`pos > e` 时抬 e(10 §7.2 真值表) |
  | `table.concat` 错误文本(#194) | `internal/stdlib/tablelib.go` | PUC 的 `addfield` 是 `"invalid value (%s) at index %d ..."`,`%s` 是元素的 `luaL_typename`;原先括号括错范围且丢了类型名 |
  | `string.char` 的两步转换(#193) | `internal/stdlib/stringlib.go` + `internal/oracle/prelude.go` | `luaL_checkint` 是 `(int)luaL_checkinteger`;这是 C UB 且跨 arch 不一致,产品侧固定按 x86-64、差分侧跳该区间(12 §4.9b,10 §5.4b) |
  | `strtoul` 的无符号取反与溢出饱和(**无 issue,扫描发现**) | `internal/stdlib/stdlib.go` | 有定义的 C,所以对齐而非跳过。原有注释声称「已登记为 diff 豁免」但**没有任何代码实现它**,分歧一直是活的 |
  | table 库缺 `, got no value` 从句(**无 issue,fuzz 冒烟发现**) | `internal/stdlib/tablelib.go` | `luaL_typerror` 是 `"%s expected, got %s"`,`lua_typename` 把 `LUA_TNONE` 映射成 `"no value"`;显式 `nil` 与「没传」是两种情况(10 §2.4) |

  扫描规模:8640 种带符号 verb 写法(`d`/`i` × 12 flag 组合 × 6 宽度 × 6 精度 × 10 值)、
  164 种 `tonumber`/`char`/`insert`/`concat` 组合、45 种负数 × base 组合,全部零差异;
  60 秒 fuzz 无 crash;23 条 seed 入 `testdata/fuzz/FuzzOracleDiff/`,**故意包含负例**
  (`nan(` 仍拒、`char(-1)` 仍报错、`inf(0)` 仍拒)——只钉住「修好的方向」的 seed 分不出
  「正确的修复」和「什么都接受的修复」。过程反思见
  `llmdoc/memory/reflections/2026-07-28-four-diff-divergence-issues.md`。

- **oracle 差分巡检的 stdlib 语义修偏(2026-07-28,#197/#198/#199 一轮)**:承上一条同日那轮
  (#199 那组分歧本身就是上一轮第六次审计在别的子系统找到、开成 issue 的)。

  | 根因 | 落点 | 修法要点 |
  |---|---|---|
  | `error(msg, level)` 解析了 level 却不用它选帧(#197) | `internal/crescent/errors.go` + `state.go` + `frame.go` + `meta.go` | 每个 level ≥ 2 都拿到最内层位置。两层认识:**host 边界是一个 level 不是终点**(PUC 对 `pcall(f)` 的栈是 `[f, pcall(C), caller]`,level 2 落 C 帧空前缀、level 3 到 caller 有前缀)+ **一个边界可代表多个叠起来的 host 帧**(`pcall(pcall,f)` 在 PUC 是两个 C 帧,而 `nCcalls` 是运行总数区分不了),所以**每帧的 host 帧计数进 `callInfo` word2 bit 51-54**(四位饱和,`pendingHostFrames` 递增 / 下次压帧消费,`verifyCISeg` 覆盖),常数偏移在 `pcall(pcall,f)` 上必然错(09 §3.2.1,05 §1.2 布局) |
  | `%g` 用 Go 的最短往返而不是 C 的默认精度 6(#198) | `internal/stdlib/stringlib.go` | 显式精度本来就对,`%e`/`%f` 的默认也本来就对(Go 与 C 都是 6),**只有 `%g` 的默认不同**;没有显式精度时补 `.6`(10 §5.2.1a) |
  | `gmatch` 的前导 `^` 被当成锚(#199) | `internal/stdlib/pattern.go` + `stringlib.go` | PUC 的 `gmatch_aux` 直接调 `match()`、没有 anchor 处理(不像 `str_find_aux`),所以 `^` 在 gmatch 里是**普通字符**;给顶层驱动加 allowAnchor 选项而不是写第二份 matcher,find/match/gsub 保持 anchor(10 §6.3) |
  | `assert` 第二参数什么都收(#199) | `internal/stdlib/stdlib.go` | PUC 是 `luaL_error(L, "%s", luaL_optstring(L, 2, ...))`,`luaL_optstring` 只收 string 或 number,table/boolean 是**参数错误**而不是被 stringify;原来用 `valueToString` 并把 table 本身当错误值(09 §4.1) |
  | `math.modf` / `frexp` / `rad` 三处 Go math 包与 C 的差(#199) | `internal/stdlib/mathx.go` | 无穷的小数部分 C 给**带符号的 0**、Go 给 NaN;`floor(log2)+1` 推指数在 DBL_MAX 处 off-by-one(改用 `math.Frexp`);`x*π/180` 的乘法先溢出(改乘单个常数 `π/180`,PUC 的 `RADIANS_PER_DEGREE`)(10 §8.5) |
  | `io.write` 一个值都不返回(#199) | `internal/stdlib/tablelib.go` | 5.1 的 `g_write` 压的是**布尔**成功标志,写失败压 false 不抬错;**issue 里写的「返回文件句柄」是错的**,那是 5.2+。原先 `type(io.write(""))` 报 `value expected`(10 §10.3) |
  | `os.date` 只认六个指令、`*t` 与 `!` 前缀压根不认(#199) | `internal/stdlib/tablelib.go` | `strings.Replacer` 写法让其余指令原样透出(`os.date("%j")` 返回 `"%j"`);改成指令循环覆盖 `Y y m d e H M S I p j a A b B c x X Z w n t %%`,未定义指令原样输出(glibc 就是这样),`*t`/`!*t` 返回九字段表(10 §9.2) |
  | `print` 对内嵌 NUL 截断——**刻意不改** | `internal/stdlib/stdlib.go`(注释) | PUC 的 `luaB_print` 用 `fputs` 停在第一个 NUL,而 PUC 自己的 `io.write` 用带长度的 `fwrite` 不截断,**参照实现内部不一致**;5.1 手册明确字符串 8-bit clean,那个截断是 C 调用的产物,对齐它等于故意丢用户数据(10 §4.2,12 §4.9b 第四格) |

  **harness 侧同轮撤 skip**:为 #197 加的那条 skip 覆盖任何提到 error 第二参数的输入,修好后
  撤掉——24 种 error level 写法现在**零 skip** 参与比对,只剩非有限 level 跳过(`luaL_checkint`
  窄化的真 UB),函数改名 `errorLevelUBRange`(12 §4.9c)。
  **验证与扫描规模**:与系统 `lua5.1` 比对 error level 30 种写法(五种嵌套 × level 0-5,含
  `pcall(pcall,f)`)、`%g` 13 种、gmatch/find/gsub 若干、assert 7 种、math 12 种、`os.date`
  九种;另主动生成 296 个探针直接与 `lua5.1` 比对(`%g`/浮点 verb × 12 值 × 13 spec、
  gmatch/find/gsub × 9 pattern、assert × 7 消息、math × 9 值 × 7 函数、os.date × 16 格式、
  io.write),**289 个可比对项零真实分歧**(4 个差异是探针自身产物:地址文本、表里的
  `tostring(nil)`、`io.write` 的副作用写到 stdout)。过程反思见
  `llmdoc/memory/reflections/2026-07-28-issue197-199-stdlib-semantics.md`。

- **nightly crasher + 预存缺口对账(2026-07-28,#201/#202/#203 一轮)**:三个 issue 性质不同——#201 与 #203
  是 nightly 自动开的 go-fuzz crasher,#202 是上一轮修 #197-#199 时**顺手记下的一组**预存缺口。

  | 项 | 落点 | 结论与修法要点 |
  |---|---|---|
  | `unpack` 的上限是 `LUAI_MAXCSTACK` **减参数个数**(#201) | `internal/stdlib/tablelib.go` | 原先按固定 8000 比较,接受了 PUC 拒绝的 7998..8000 那一段。PUC 的 `luaB_unpack` 调 `lua_checkstack(L, n)`,拒绝条件含 `(L->top - L->base + size) > LUAI_MAXCSTACK`,对 C 函数 `L->top - L->base` 就是参数个数。**结论是量出来的**:阈值随参数个数变化正是排除「硬编码 7997」的证据(10 §4.5) |
  | `error` 自己是被调 host 函数时位置前缀完全丢失(#202) | `internal/crescent/meta.go` + `errors.go` + `state.go` | host 抛错经 `callHost` 直接返回、不进解释器循环,`annotateError` 从来看不到它(#197 那套按帧计数在这条路径上一次都没被调用)。改在边界标注,另外两件要对:**level 1 是 host raiser 的调用者**(不占 Lua 帧,所以 level 1 该裸、level 2 该带前缀;第一版从 `Level-1` 消费使每个 level 偏一格)+ **只对显式 `level >= 2` 生效**(PUC 的库错误经 pcall 抛出时不带位置,`TestTableConcat_ErrorTextMatchesPUC` 立刻抓到)(09 §3.2.2) |
  | `os.time` 忽略 `isdst` 字段(#202) | `internal/stdlib/tablelib.go` | PUC 把它填进 `struct tm` 的 `tm_isdst` 交给 `mktime`,用来确定 DST 相关本地时间的解释;只在与该日期在该时区的自然状态**不一致**时才有影响。要区分「字段不存在」与「显式 false」(新增 `getBoolField` 返回 `(value, present)`)。`TZ=Europe/London` 下双向实测(10 §9.1.1) |
  | 移位区间的 skip 与产品上限拆成两个数(#203) | `internal/oracle/prelude.go` | 同一写法的**第三个** nightly crasher(约 100M 的移位跨度、刚好在 2^27 之下,三条都正确且对称、只是耗数秒,而 coordinator 并行重放整个 corpus)。第三次说明该改的是被接受的区间,不是再挪一个 seed:产品侧留 2^27(**正确性**——lua5.1 会做这个移位),harness skip 降到 2^20(**资源**——什么输入能待在并行重放里)(12 §4.9d) |
  | **不成立的三项**(#202) | — | `coroutine.wrap` 缺前缀 / `%#g` 指数交界 / `math.deg` 差 1 ulp,**实测都与 `lua5.1` 一致**。那个 issue 是自己开的,七项里三项不成立。(2026-10-02 订正:`coroutine.wrap` 一项当时只测了经 `pcall` 调用的写法，那里调用方是 C 函数、两边都只有一层位置;在 Lua 代码里直接调用时 lua5.1 会多补一层调用方位置，这一项其实成立，见 #276) |
  | **挪去 #205 的两项**(#202) | — | `io.stdout`/`io.read` 缺失(需要 file-handle userdata 基础设施,10 §10.1.1)、`debug.traceback` 缺 `[C]` 帧(`debug` 库整个不存在,在 `debug` 表出现之前无从谈起) |

  **`io.stdout` 撤回的完整理由(10 §10.1.1)**:已经做出来了——三个标准流做成 file-handle userdata + 共享
  metatable(`write`/`close`),为此补了三处 VM 缺口(`metaFieldOfValue` 不认 userdata、`indexWithMeta` 没有
  userdata 分支、`getmetatable` 对 userdata 无条件返回 nil),补完之后 `io.stdout:write()`、`:close()`、
  `getmetatable` 都对了。**但随后 `TestGCStress_RandomScripts` 失败,创建句柄之后一个
  `collectgarbage("collect")` 就以 arena 索引越界 panic**:句柄在仍从 `io` 表可达的情况下被清扫,说明构造
  方式没有正确进入 GC 的根 / 追踪路径(`internal/gc/mark.go` 确实会把 `OBJ_USERDATA` 追到它的 meta 与
  env ref,所以问题在构造侧不在收集器)。这是运行时里**第一个在 `__gc` finalizer 之外创建的 userdata**,
  分配与 rooting 的约定得先搞清楚,所以整段撤回、开 #205,而不是带着一个会破坏 arena 的改动继续。

  **验证与扫描规模**:84 种 unpack 写法与 oracle 一致(覆盖 7995-8001 那一段、1e9 量级范围、空范围与倒置
  范围、非有限边界);66 种 error level 写法与 `lua5.1` 一致(含 `pcall(error,...)` 与
  `pcall(pcall,error,...)` across level 0-6);另主动生成 85 个探针直接与系统 `lua5.1` 比对(unpack 边界
  × 12 值 × 4 写法、error level × 5 × 5 写法含 host raiser、`os.time` 的 isdst 六种组合、六种「host callee
  抛的库错误必须保持裸」),**81 个可比对项零差异**(4 个是 lua 侧也抬错、在那种探针写法里无法捕获的,已由
  84 种 oracle 比对覆盖);两条 seed 入 `testdata/fuzz/FuzzOracleDiff/`。过程反思见
  `llmdoc/memory/reflections/2026-07-28-issue201-203-unpack-skip-thresholds.md`。

- **file-handle userdata + `debug` 子集 + `string.byte` 的上限(2026-07-29,#205/#206/#208 一轮)**:
  上一轮撤回的那一块交付,同时补一处 stdlib 上限、一处 harness 捕获缺口。

  | 项 | 落点 | 结论与修法要点 |
  |---|---|---|
  | 三个标准流做成真 file-handle userdata(#205) | `internal/crescent/alloc.go` + `internal/stdlib/tablelib.go` | 上一轮撤回的**根因只有一行**:原型直接调 `object.AllocUserdata`、**跳过了 collector 的 `LinkSweep`**,对象 header 里既没有颜色也没有 sweep 链,收集器根本看不见它;创建句柄后一次 `collectgarbage("collect")` 就以 arena 索引越界 panic 而句柄仍从 `io` 表可达。`alloc.go` 里每个分配器都是 `AllocX` + `LinkSweep` + `AllocCharge` **三件一起**,现在 `State.NewUserdata` 把它固定成唯一入口(06 §2.1.1,10 §10.2.1)。必须是真 userdata 而不是表,因为 PUC 报的是 `userdata`、用表的话 `type()` 会暴露差异 |
  | 两处 VM 缺口 + `getmetatable`(#205) | `internal/crescent/meta.go` + `internal/stdlib/stdlib.go` | `metaFieldOfValue` 不认 userdata(所以 userdata 的 `__index` 从来没被查过)、`indexWithMeta` 压根没有 userdata 分支(userdata 没有裸字段,索引直接走 `__index`,无 metatable 时报 `attempt to index a userdata value`);`getmetatable` 对 userdata 原先无条件返回 nil,现在还会遵守 `__metatable`(07 §1.3) |
  | `io.read` / `io.lines` / file 方法(#205) | `internal/stdlib/tablelib.go` | `readFormats` 一份实现同时供 `io.read` 与 `file:read`;`stdinReader` 是**一个共享的** `bufio.Reader`(标准输入的位置是全局状态,两个 reader 各自持缓冲预读会静默丢字节);`"*a"` 在 EOF 返回 `""` 而不是 nil。`io.lines(filename)` **抬错**而不是静默返回空迭代器(10 §10.3) |
  | `debug` 表注册 traceback + getinfo(#205) | `internal/stdlib/tablelib.go` + `internal/crescent/errors.go` | `getinfo` 只填 P1 能诚实回答的字段(`currentline`/`source`/`short_src`/`what`/`func`),`nups`/`activelines`/`namewhat` **宁缺不假造**;`FrameInfo` 有一个 off-by-one——`getinfo` 是 host 函数、host 帧不进 `cis`,所以 level 1 是最内层 cis 帧,直接减 level 会让最常见的 `getinfo(1)` 返回 nil(09 §13.4) |
  | `string.byte` 缺 `lua_checkstack` 上限,而且消息被包了一层(#206) | `internal/stdlib/stringlib.go` | 原先**完全没有上限**,`string.byte(string.rep("a",9000),1,8000)` 返回 8000 个值而 PUC 抬错;上限与 `unpack` 一样是 `8000 - nargs`,但 `luaL_checkstack` 把调用者的文本套成 `stack overflow (%s)`,所以 PUC 输出的是 `stack overflow (string slice too long)`。第一版上限对了、文本照抄了裸串,65 个 oracle 用例里仍有 12 个分歧(10 §5.4c) |
  | 捕获累加器接上 file-handle 的 `:write` | `internal/oracle/prelude.go` | 加了 `io.stdout` 之后脚本可以经一条 harness **没有捕获**的路径输出,那段文本在**两侧**捕获里都不存在——两侧仍然一致、不报分歧,而比较已经不覆盖这条路径写出的任何东西。**这是「因为错误的原因而变绿」**(12 §3.1.1) |
  | **#208 一行代码没改** | — | 它的 fuzz run 跑在 `cbd0512` 上,**早于**上一轮把 harness skip 降到 2^20 的 `c07ba58`;现在这个 seed 0.00 秒就跳过,作为回归防线留在 corpus 里。上一轮「该改的是被接受的区间,不是再挪一个 seed」的正面验证 |

  **仍然缺的**:`io.open` / `io.popen` / `io.tmpfile` / `f:seek` / `io.input` / `io.output` / `io.type`
  (需要真实文件,`__gc` 关文件那一环要跟 `io.open` 一起做);`debug` 的
  `sethook`/`getlocal`/`setlocal`/`getupvalue`/`setupvalue`/`getregistry`(需要解释器没有暴露的内省钩子);
  遍历全部 5.1 函数名的**存在性差分用例**本身仍然没写(10 §12.3)。`test/difftest/corners_test.go::exemptions`
  里那三条已同轮改写成如实描述现在缺什么。

  **验证与扫描规模**:56 个探针直接与系统 `lua5.1` 比对(句柄 type / 相等性 / `:write` 返回类型 /
  `:close` 的 `(nil,msg)` / 非句柄 receiver 的措辞 / 只写句柄读出的 errno 三元组 / `debug.traceback`
  的四种 message 类型 / `getinfo` 的 level 与无参错误),**54/56 一致**(剩下 2 个是故意不提供的
  `debug.sethook`/`getlocal`);`io.read` 八种写法(`*l`/`*n`/`*a`/字节数/EOF/默认/`io.stdin:read`/
  `io.lines`)用**真实二进制** + 真实 stdin 与 `lua5.1` 一致——`go test` 不转发 stdin,在 `go test` 里
  写的探针全部返回 nil、量到的是 harness 而不是代码;65 个 `string.byte` 上限用例与 oracle 一致;
  `io_handles_test.go` 三个测试(`TestIOHandles_SurviveGC` / `TestIOHandles_MatchPUC` /
  `TestDebugLibrary_MatchPUC`)。过程反思见
  `llmdoc/memory/reflections/2026-07-29-issue205-206-208-io-userdata-debug.md`。

- **把两个阈值的拆分固定下来(2026-07-29,#209 一轮,零产品代码改动)**:#209 是 insert 移位那一写法的
  **第三个** nightly crasher(#203 / #208 / #209 三个不同夜晚),而它本身也是过期的——fuzz run 跑在
  `cbd0512` 上、**早于**把 harness skip 降到 2^20 的 `c07ba58`,现在这个 seed 0.00 秒就跳过,seed 入
  `testdata/fuzz/FuzzOracleDiff/` 作回归防线(第一档命中的第二个实例,第一个是 #208)。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 拆分本身缺一个执行体 | `test/regression/insert_shift_cost_test.go` | 上一轮把产品上限(2^27,正确性)与 harness skip(2^20,资源)拆成两个数是对的,但**修完之后没有任何东西固定住「这两个阈值是两个数」**:入 corpus 的 seed 只能表达「这个输入不崩」,表达不了「那个决定还在」——合到 2^20 则产品开始拒绝一段 lua5.1 能完成的移位而昂贵区 seed 只是被 skip,合到 2^27 则昂贵那一段重新进并行重放而现有 seed 恰好都在跳过区(12 §4.9d) |
  | `TestInsertShiftThresholdsStayDistinct` | 同上 | **按行为断言而不是比对字面量**:两个常数一个在 `internal/stdlib` 一个在 `internal/oracle/prelude.go`、都不导出也不同包,写死 `1<<20`/`1<<27` 只会与任一侧各自漂移。断言的是区间里一个输入的行为——跨度约 2M 落在两个阈值**之间**,①必须由产品执行(`Run` 不返错)②必须便宜(耗时上界)。**两个方向都要断言**:只断言①时合到 2^27 仍然全绿,只断言②时合到 2^20 也全绿 |
  | 昂贵的那一段只在「远低于索引 1」这一侧 | — | 五个 seed 同一写法,没有只确认 #209 那一个:大的**正**位置、`table.remove` 位置远低于 1、`table.remove` 位置远高于 `#t`、中等跨度实测都是 1-2 ms 且两侧对称,所以 skip 覆盖的就是**单次调用**里真实的那一类;摊到多次调用上的同一份工作是第二次审计补的缺口(见文末补记) |
  | corpus 没有按文件名模式清理 | `testdata/fuzz/FuzzOracleDiff/` | 四个 `table.insert(t,4...` 看起来同类,逐个算窄化值才发现 `4294967298 = 2^32 + 2` 模 2^32 之后是 **+2**——普通的正位置插入、根本不走 skip,其余三个都是约 -100M。按模式合并会删掉唯一的用例,最后全部保留(全量重放 0.62 秒) |

  **验证规模**:120 秒引导式 fuzz(17.7 万次执行)干净;corpus 全量重放 **0.62 秒**(此前单个这类 seed
  就要数秒,正是压垮 worker 的原因);全套测试、`test/`、oracle 单测、corpus 全绿。另记:两次跑在修复
  之后的 nightly run(`921d3ec` 与 `5383aec`)当时**仍在 in_progress**,所以「修法已在 nightly 里被
  验证过」这句话当时不能说,支撑结论的是本地那 120 秒 fuzz 与 corpus 重放。过程反思见
  `llmdoc/memory/reflections/2026-07-29-issue209-stale-crasher-threshold-pin.md`。

- **八个 nightly crasher、六个 seed、三个真缺陷(2026-08-02,#212–#219 一轮)**:八个 run 的 headSha 全是
  `5383aec`,与 #209 那一轮字面事实几乎一样,但**结论相反**——实际重放之后五个如实复现,三个是真产品缺陷。
  八个 issue 只有**六个不同的 seed**(#212/#215 是同一个 hash `1d42242f157c9754`,#217/#219 是同一个
  `0150a245c776b8ed`)。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | `error()` 的 level 参数没做类型检查(#212/#213/#215) | `internal/stdlib/stdlib.go` | 原先写成「转换成功才用,失败静默保留默认值 1」,而 PUC 的 `luaL_optint` 对**显式传了一个转不动的值**是**抬错**的:`error("", 0>0)` 报空消息而 lua5.1 报 `bad argument #2 to 'error' (number expected, got boolean)`。`luaL_opt*` 是**两条**规则——缺省 / 显式 nil 取默认值,显式非法值抬错,而数字字符串仍然强制转换。差分细节:同一个错误在 Lua 函数**内部**抬出时带位置前缀,经 `pcall(error, ...)` 直接调用时不带、函数名退化成 `'?'`(09 §3.1a) |
  | 调用的行号取了被调用表达式那一行(#214) | `internal/frontend/parse/expr.go` | `ast.CallExpr{Line: e.Pos()}` 用被调用表达式的起始行,而 PUC 记的是**参数列表**开始那一行:`(0\n)()` lua5.1 报第 2 行、望舒报第 1 行。改成在 `parseArgs` 之前取 `p.tok.Line`。**只有跨行的被调用表达式才有差别**,单行时两者相同,所以只能靠 fuzz 发现;第一版把 `Line` 整个挪到参数列表那一行,而它同时喂 callee 物化 / 参数物化 / CALL 三个点,于是 callee 的 GETTABLE 也被挪走(`t.x\n{1}` 把索引 nil 报到第 4 行)——审计发现。改成两个行号:`Line` 给物化、`ArgsLine` 只给 CALL。`MethodCallExpr` **同样有这个问题且早于本分支**(SELF 与 CALL 共用一行,`t:nope\n{}` 报第 2 行而非第 3 行),一并修好(09 §3.5.1) |
  | `string.gsub` 的 repl 类型是惰性校验的(#216) | `internal/stdlib/stringlib.go` | 不是少了一个检查,是**检查放错了位置**:类型判断写在替换循环**里面**,而第 4 个参数把循环次数压成 0,于是循环一次都没跑、非法参数从来没被看到,`gsub("", "", nil, .0)` 成功返回而 lua5.1 抬 `bad argument #3`。PUC 是在循环**之前**用 `luaL_argcheck(tr)` 校验的。**是第 4 个参数让这条路径可达的**(10 §6.5.1) |
  | `math.mod` 不是产品缺陷,是 harness 的**别名漏网**(#217/#219) | `internal/oracle/prelude.go` | `mathFn2` 报第一个缺失参数是**刻意决定**:两个官方构建互相不一致(x86-64 报 #2、arm64 报 #1,C 不规定实参求值顺序),没有可对齐的对象。但 `__wrapArgOrder` 只包了 `math.fmod`,没包它的 `LUA_COMPAT_MOD` 别名 `math.mod`(同一个 C 函数),于是同一写法被开成**两个** issue;`math.atan2` 也从来没被包过。现在按「math 表里所有取两个数的入口」全部包上(12 §4.9e,10 §8.6) |
  | #218 不是缺陷,是**重 workload 进了 corpus** | `test/regression/p4_hot_loop_promote_test.go` | 一亿次迭代、既不崩也不分歧,只是 p4 corpus 里最重的一个 seed(1.8 秒,其余都在 0.3 秒以内,约 6 倍),而 coordinator 并行重放整个 corpus。按 triage guide 走显式回归测试。**第一版做错了**:只抄了脚本、没抄 harness 的 `SetStepBudget(1 << 20)`,跑到循环结束耗 **87 秒**(harness 的 50 倍)——那 1.8 秒不是一亿次迭代的代价,是一百万步预算的代价。镜像 budget 与 arena cap 之后是 1.82 秒。按 guide 规定没有自建 in-test deadline(失败模式是「永不返回」,交给包级 `go test -timeout`) |

  **验证规模**:全套测试 + `-race`、`test/`、p3 / p4 两个 build tag 全部 0 失败;oracle 单测与 corpus 全量
  重放全绿;45 秒引导式 fuzz 干净;**五个 seed 全部从 FAIL 变 PASS**。过程反思见
  `llmdoc/memory/reflections/2026-08-02-issue212-219-fuzz-crasher-batch.md`(四条教训:版本核对的三档是
  成本档不是缺陷档 / 豁免判据必须覆盖别名 / 参照实现在循环之前做的校验不能挪进循环 / 把 seed 转成回归
  测试时要连 harness 的限制一起抄)。

- **concat 风暴家族点名的三个候选算子处理完(2026-08-03,#221 / #222 一轮)**:#221 **过期**——seed 是
  `print(pcall(math.mod))`,正是上一轮给 `__wrapArgOrder` 补上 `math.mod` 别名之后修掉的那个,它的 run
  跑在 `947fbda` 上、早于 `ac21b91`;但仍按上一轮的教训在当前 HEAD 上实际重放确认 PASS,一行代码没改。
  #222 是真的,而且是这个家族(#123–#167)的下一批:seed 是一个 777777776 次迭代的拼接循环,target
  `FuzzAutoPromote`,run 跑在上一轮的合并提交 `093f7d1` 上。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 死因不是「seed 太重」也不是内存 | — | 两条都被实测否掉:seed 本地重放只要 **0.77 秒**、在自己 corpus 里只是**第三重**的(1.22s / 1.21s / 0.77s),两个更重的早该先死;单 seed 峰值 RSS 只有 **106 MB**,而 CI 用的是 `GOMEMLIMIT=512MiB`(纯软限制),整个 corpus 并行重放峰值 525 MB。**定性靠的是读 `llmdoc/guides/unreproducible-crasher-triage.md` 里这个家族自己的结论**:#166 那轮已经查清死因是 **CPU wall-clock 触发 Go fuzz 的 10 秒 per-input 看门狗**、不是内存,而那一节还把剩下的候选按名字列了出来 |
  | 三个候选算子确实是同类风险 | `internal/stdlib/{stdlib,stringlib,tablelib}.go` | 在 1<<20 step budget 内、**并且完全没有触发预算**的情况下,`string.rep` / `string.format` / `table.concat` 各自的紧循环分别跑 **21 秒 / 20 秒 / 53 秒**——单次 `prog.Run` 就已超过看门狗,而 `FuzzAutoPromote` 每个输入要跑**四次** Run |
  | 三者走**同一个**计量器 | `internal/crescent/state.go::ChargeBulkWork` | `chargeBulkWork` 导出后三个函数各自按**产出字节数**记账,于是「批量工作」在预算里只有一个定义;各自定一个阈值的话它们迟早互相漂移,而**哪个先触发**会变得难以预测,并且预算本身是可加的量、多个阈值表达不了「几种批量操作叠加起来超了」。21/20/53 秒变 **46/90/70 毫秒**且预算正确触发 |
  | `table.concat` 按**字节**而不是元素个数 | `tablelib.go::tableFnConcat` | 它的遍历本来就被表的长度界住,所以按元素个数看永远便宜——**256 个元素**听起来微不足道,而每个元素 2 KiB 时实际要 **53 秒**。代价是拼出来的字节数,记账就要读那个量 |
  | 普通写法不受影响 | `test/regression/issue222_bulk_builder_test.go` | 八种常规写法(`string.rep("ab",3)`、**1 MiB 的 `string.rep`**、`string.format("%s-%d",…)`、`table.concat({1,2,3},",")`、1000 与 **10000** 元素的 `table.concat` 等)与 lua5.1 逐字节一致;1 步 / 64 字节的比率下 1 MiB 产出约记 16K 步、占 1<<20 预算约 1.5%。按 triage guide 的规定**没有自建 in-test deadline** |

  **验证规模**:两个回归测试全绿(0.20 秒 / 0.00 秒);#222 的 seed 入
  `testdata/fuzz/FuzzAutoPromote/ad96f441153507ff`。过程反思见
  `llmdoc/memory/reflections/2026-08-03-issue221-222-bulk-builder-budget.md`(四条教训:一个家族的第 N
  次复发先读那个家族自己的结论而不是从现象重新推 / 记账的计量单位要与真实成本同量纲 / 新增的资源判据
  要复用既有的计量器不要自建第二个阈值 / 「本地重放干净」对这个家族天然无效,落盘的必然是最小化后的
  轻输入)。

- **同一族的下半句:预算界住了,但余量不够(2026-08-04,#224 / #225 一轮,产品代码零改动)**:这一族的
  第七、第八个 nightly crasher,两个 seed 都是「约 90 字节的字面量在 `for i=1,777777776` 循环里拼接」
  且赋值目标被 fuzzer 写错(`qut` 而不是 `out`,所以累加器根本不增长——最小化后的 seed 天然是轻的)。
  两个都**既不崩也不分歧**,字节记账正常把它们界住,本地重放各约 1 秒就正确抬「instruction budget
  exceeded」。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 「已被上一轮修好」这个归因是错的 | — | 两个 run 的 headSha 都是 `093f7d1`、早于 #222 那一轮的合并,按前几轮的流程就该判第一档结案。这一轮多做了一步:**把 seed 也拿到 `093f7d1` 上跑**,结果它们在**那里也已经被界住**——所以 #222 那一轮不是修好它们的原因,「过期、已修复」这个结论不成立;run 时间确实早于合并,但那个事实与这两个 issue 为什么被开出来无关 |
  | 真正的问题是 harness 的**余量** | `internal/fuzzbudget` / `fuzz_auto_test.go` / `fuzz_p4_test.go` | `1<<20` 在 1 步 / 64 字节下允许约 **64 MiB** 的 concat,本地每个 fuzz 子测试 **0.7–1.3 秒**;而 **CI 运行器比本地慢约 10 倍**——这个倍率 `internal/crescent/state.go` 的 `chargeBulkWork` 注释里早就写着(`>>6` 那个比率本身就是按最慢的 CI runner 收紧出来的)。最慢的家族 seed 推算到 CI 是 **12–13 秒**对 **10 秒**看门狗:六个 seed **两个已经超过**、四个余量不到 **1.4 倍**。机制是日志印证的而非推断:nightly 日志里就是 `panic: deadlocked` |
  | 修法:四处 `SetStepBudget` 共用一个常量,终值 `1<<16` | `internal/fuzzbudget.Steps` | build tag 与消费方一致(`(wangshu_p3 || wangshu_p4) && wangshu_profile`)——第一版没加 tag 被 golangci-lint 判 unused,因为消费方都在 tag 之后、默认构建看不见。corpus 全量重放 5.5 秒 → **0.85 秒** |
  | **第一版的 `1<<19` 被审计推翻:上限要按「计费相同时最贵的写法」定** | `internal/fuzzbudget.Steps` | 减半到 `1<<19` 只修好了 corpus 里那六个 seed(它们确实都拿到 ≥1.8 倍余量),而**邻域仍在看门狗之上**——按四次 Run × 慢 10 倍推算,`1<<19` 下 `out=out.."x"` 循环 **14 秒**(余量 0.70 倍)、`t[tostring(i)]=i` 循环 **18 秒**(0.56 倍)、`s:gsub("%a","x")` 循环 **41 秒**(0.24 倍,是看门狗的四倍、比被修的 seed 还糟)。根因:`gsub` 每次调用按大约两倍主串计费,实际工作远多于等额计费的 concat——**等额计费不等于等额 wall-clock**。`1<<16` 让最坏那条降到 **5.2 秒**、余量 **1.93 倍**,是第一个满足数量级判据的值 |
  | 覆盖不损失这次是**实测**的,不是断言 | — | harness 自己的 seed corpus 在 `1<<20` / `1<<19` / `1<<16` 三个预算下 `PromotionCount` **完全相同**——那些写法在几次调用之后就升层,从不接近任何一个上限。**注入一个真实的 P1-vs-P4 分歧**(把升层侧的返回值截断)确认 `1<<16` 下 harness 仍然 FAIL、撤掉注入后通过;90 秒引导式 fuzz 干净 |
  | 据实记下变窄的一处(收窄而不是空洞) | `test/regression/issue144_regression_test.go` | `1<<20` 时 corpus 里有两个 seed 会把 arena 推到上限,`1<<16` 时没有,所以那条 arena-cap 错误分支在这里覆盖到的写法变少了。issue144 的回归直接覆盖 arena cap;而且实测两个预算下 step budget 都**先于** arena cap 触发,所以这条路径本来就不是靠 step budget 到达的 |
  | 回归测试原先并不防它声称防的东西 | `test/regression/issue224_watchdog_margin_test.go` | 它在 harness 自己的预算设定下量代价(不是量 corpus 的耗时),但审计实测把预算调回 `1<<20`(正是那个回归)时它**照旧通过**:上界写了 1 秒而它自己的注释里推导出的是 **250 毫秒**(`10 秒 / 10 倍 / 4 次 Run`),而且它拿「四次 Run 的推算」比「一次 Run 的测量」;只用被开成 issue 的那两个 seed 也分辨不出 `1<<16` 与 `1<<19`。现在上界改成推导出的 250 毫秒、用例表加进上面那三个真正约束预算的写法,能同时抓住 `1<<19` 与 `1<<20`,**已用变异实测确认** |

  **验证规模**:两个 seed 入 `testdata/fuzz/FuzzAutoPromote/6ed94d7f9fe6248a` 与 `841bbefecf338b0d`;
  五种构建组合 vet 干净;3 个 commit(`4c89799` 第一版减半、`f844bf1` 文档、`d3928f5` 审计之后改按最贵
  写法定值)。判据写在 [12](./12-testing-difftest.md) §4.9a2(一个预算「界住」还不够,它允许的量必须与
  外部看门狗差一个数量级;「可达的最坏」要按同一计费额度下最贵的写法量)与
  [../p4-method-jit/08-testing-strategy.md](../p4-method-jit/08-testing-strategy.md) §3.4(P4 fuzz
  harness 的 step budget 设定)。过程反思见
  `llmdoc/memory/reflections/2026-08-04-issue224-225-watchdog-margin.md`(六条教训:版本核对之后还要把
  seed 拿到那个旧 commit 上跑一遍以验证归因 / 一个上限只要界住还不够,它允许的量必须与外部看门狗差一个
  数量级 / **上限要由「计费相同时最贵的写法」定,不能由「恰好被开成 issue 的那个写法」定** /
  **一个「防住某个数值」的回归测试必须用变异实测确认它真的会因为那个数值变化而变红** / 降低 fuzz 预算
  不等于降低覆盖,但要用注入缺陷加白盒计数器证明 / 常量要与它的消费方共享 build tag)。

- **两个真缺陷、互不相关(2026-08-04,#228 / #229 一轮,`a11334b`)**:两个 nightly crasher 分别来自
  p1 job 的 `FuzzOracleDiff`(#228)与 p4 job 的 `FuzzP4ForceAllPromote`(#229),run 都在 `efa9aa6` 上,
  但版本核对这一轮不是关键——**两个都在当前 master 上如实复现、都是真缺陷,而且互不相关**(seed hash
  不同、子系统不同,「会不会被同一个改动一起解决」这一格给出的是否)。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | `unfinished capture` 抬得太早(#228) | `internal/stdlib/pattern.go` + `stringlib.go` | 不是少了检查,是**抬错的位置**错了:PUC 从 `push_onecapture` 抬,也就是一个捕获**真的被读出来**的时候,而 `add_value` 只有表替换 / 函数替换 / `%n` 展开三条路径走到那里——纯字符串或数字替换走 `add_s`,只展开 `%n`、从不读捕获。所以 lua5.1 里 `gsub("abc","(","r")` 返回 `"rarbrcr", 4` 而 `match`/`find` 抬错。望舒在 `collectCaptures`(生产侧)就抬了,于是所有消费者都早抬。修法:`capResult` 加 `unfinished` 标记,`capsToValues`(本文件对应 `push_onecapture` 的函数)在**读取时**抬(10 §6.4.1) |
  | 第一版修法漏了表替换那条路径 | `internal/stdlib/stringlib.go` | 我只在 `%n` 展开那条路径加了检查,而**表替换会无条件读捕获 1**(PUC 的 `add_value` 在 `lua_gettable` 之前就调 `push_onecapture`),于是 `gsub("alo","(.",{})` 本该抬错却成功。**抓到它的是官方测试套 `test/luasuite/testdata/pm.lua:193`,不是 oracle seed**——那个 seed 只覆盖「不该抬错」这一侧。判据:懒抬错要在**每个**物化点各加一次检查;改语义边界之后必须跑官方套(seed 单向、官方套双向) |
  | 嵌套 `executeFrom` 返回后没恢复 caller 的 top(#229) | `internal/crescent/call.go::doReturn` | gibbous 的 `TailCall` helper 以 `entryDepth = ciDepth-1` 开一层**嵌套** `executeFrom`,于是「离开这一层的 entry 帧」**不等于**「离开最后一个 Lua 帧」;`doReturn` 在终止分支仍按 `dst + wantedN` 收窄 top,caller 的活寄存器留在 top 之上,GC 的 `visitThreadValues` 把 `[top, size)` 清成 nil,`A={0}` 的 NEWTABLE 结果被清掉、SETLIST 报「not a table」。**是既有缺陷**(把 #228 的改动 stash 掉同样复现,从 `origin/master` 就在)。对照 `lvm.c` `OP_RETURN` 的 `if (b) L->top = L->ci->top`;**同一条纪律的第四处**,前三处(`doReturn` 非终止分支 / gibbous `DoReturn` / `callHost`)早就在做(05 §7.2.1,P4 [implementation-progress](../p4-method-jit/implementation-progress.md) §27) |
  | 分诊三次走错方向 | — | ① peroptranslator 里那段注释逐字写着 `NEWTABLE head + SETLIST → "SETLIST: not a table"`,**探针一行没打出来**,那条路径根本没走到;② stale base,每个副作用后都 `RefreshJitCtxAddrs`,不解决;③ 在 `doSetList` 抬错点打栈迹拿到 `executeLoop -> doSetList`、**没有任何 JIT 帧**,才定位到破坏在更早的已升层调用里。坏值 `tag=65528` 就是 `value.TagNil`,而 nil 是**清理动作**的值、不是任何指令的自然产物 |

  **验证规模**:两个回归测试(`fuzz_228_test.go` 十条用例 —— 四条不该抬错 + 六条必须抬错;
  `fuzz_229_test.go` 比 P1 与 P4 forceAll 两路结果)**都用「把修复还原掉」实测确认会变红**;
  官方测试套含 `pm.lua` 整文件全绿;两个 seed 入 `testdata/fuzz/FuzzOracleDiff/b38e375dae54ee4b` 与
  `testdata/fuzz/FuzzP4ForceAllPromote/6e4264d640c40292`。过程反思见
  `llmdoc/memory/reflections/2026-08-04-issue228-229-lazy-capture-and-nested-tailcall-top.md`
  (五条教训:懒抬错要在每个物化点各加检查、两侧都要有用例 / fuzz seed 单向、改语义边界后必须跑官方套 /
  「有一段既有注释正好描述了这个症状」是最容易走错的线索,先用探针证明那条路径真的被执行 / 抬错的位置
  不是缺陷的位置,栈迹里缺少哪一层本身就是信息 / 一个共享层的恢复动作已有 N 处兄弟路径在做时,第 N+1 处
  漏做就是缺陷)。

- **三个 crasher、两个根因(2026-08-05,#232 / #233 / #234 一轮,`2b1aeb4`)**:**定时巡检任务(每天
  03:07,前一天刚建,辅助脚本见 `.claude/patrol/`)的第一次实际处理轮**。三个 `FuzzOracleDiff` crasher
  **全部在当前 HEAD 上如实复现**,而 **#232 与 #233 是同一个根因家族**(引用值地址的宽度),所以实际是
  两个修复加一个既有兄弟缺陷。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 地址逃过了归一化(#232) | `internal/oracle/compare.go` | `addrRe` 用 `\b` 锚定类型名,而 `\b` 的 word 字符**包含数字和下划线**:`io.write` 不带换行,于是 `io.write(0)print(print)` 的输出是 `0function: 0x...`,`0` 与 `function` 之间没有 `\b`,地址整段逃过归一化——**凡是这种写法都必然分歧**。锚点本身有正当理由(防止把脚本自己的 hex 归一掉),坏在写法。改成「不是字母」,替换随之改成只重写匹配内部的 `0x...` 再把前导字符放回去(12 §4.3a) |
  | 脚本**测量**地址的长度,归一化到不了(#233) | `internal/oracle/prelude.go` | `t={0}print(#tostring(t))`:PUC 21(`%p` 在本平台给 12 位)、望舒 17(`0x%08x` 给 8 位),**长度在归一化之前就分歧**,`NormalizeOutput` 拿到的字节流里只有 `21` 和 `17`——与 `string.len(0/0)` 4 对 3 完全一样的机制。修在**渲染处**:prelude 包一层 `tostring` 把 PUC 自己的地址渲染成望舒的 8 位,与 NaN 符号位是同一个选择;望舒侧的宽度成为约定。**归一化管值、渲染处管宽度**(12 §4.3a) |
  | gsub 替换串里的 `%` 转义(#234) | `internal/stdlib/stringlib.go::st2gsubRepl` | PUC `add_s` 的 `%` 分支有三个出口加一个边界情况,望舒只对了两个:① **末尾的裸 `%`** 让它 `i++` 然后越过长度读 `news[i]`,读到 `lua_tolstring` 保证的 NUL、每次匹配吐一个 NUL 字节(`gsub("aaa","a","x%")` 是 `x\0x\0x\0`,hexdump 实测),望舒要求 `i+1 < len(rb)` 把它当成了字面量;② `%` 后**任何非数字**原样吐出,`gsub("a","a","%z")` 是 `"z"` 而不是报错——**这一半是既有缺陷**,在 base 上同样分歧、只是没有 issue 记它(10 §6.5.2) |
  | 「照抄一个越界读」的判据 | — | 这不是 C 的 UB(`lua_tolstring` 保证那里有 NUL,读它有定义)也不是参照实现自相矛盾,而是**有定义但可疑**;决定照抄的是**口径**——oracle 逐字节比较,不照抄的话凡是以 `%` 结尾的替换串就永远不可比,而且那个差的字节还会流进长度、比较、表键。注释里写清了这是怪癖不是规则 |

  **#233 为什么看起来是间歇的**:#232 那种「原始形式」是否分歧,取决于真实地址恰好需要几位十六进制
  (正好 8 位时两侧碰巧一样长);而 #233 那种「测量长度」是稳定分歧的。**同一个根因、两种可见度**——
  分组时不要按症状把它们分成两件事。

  **验证规模**:三处修复各自用「把该修复还原掉」实测确认会变红——
  `internal/oracle/normalize_addr_test.go::TestNormalizeAddrPrefixValidation`(六条必须归一 + 四条必须
  原样,**两侧都要有**:只写前半时「把锚点整个删掉」也会通过)、
  `fuzz_234_test.go::TestGsubReplacementEscapeMatchesPUC`(四条改了行为 + 三条必须不变:`%%`、`%1`、越界
  下标仍抬错)、`fuzz_234_test.go::TestAddressLengthIsComparable`(望舒侧的宽度约定:`#tostring({})` 是
  17、`#tostring(print)` 是 20)。三个 seed 入 `testdata/fuzz/FuzzOracleDiff/`。过程反思见
  `llmdoc/memory/reflections/2026-08-05-issue232-234-address-width-and-gsub-escape.md`(五条教训:一批
  crasher 里同一个根因可能以不同的**可见度**出现,不要按症状分成两件事 / 归一化只能救「被打印出来」的
  差异,救不了「被测量」的差异 / 一个正则锚点的**反例集合**要用它自己的失败输入去检验,不能靠读它的
  注释 / 修参照实现的语义时「只修被报的那一半」会留下已知的洞,一个分支的**所有出口**都要对 / 照抄
  参照实现的越界读怪癖是可以的,前提是判据来自「**比较的是什么**」)。

- **六个 issue、一个根因、而且第一次判错了(2026-08-09,#236–#241 一轮,`81acb57`,产品代码与测试零
  改动)**:六个 nightly 自动开的 issue,标签 `ci` **不是 `bug`** —— 这一轮不涉及任何语义,全部落在
  工程侧,记在这里是因为它改变了**怎么读 nightly 的失败**这一条口径(12 §8.1)。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | **诊断先判错了**(头条) | — | 失败步骤报 `exit code 28`,当天早上的巡检把它读成 **ENOSPC**(磁盘写满,errno 28)并据此提了「在 oracle 源码构建前腾空间或缓存构建产物」的建议。**28 是 `curl` 的 `CURLE_OPERATION_TIMEDOUT`**:那一步是 curl,shell 报的退出码来自 **curl 自己的退出码表**、不是 errno 表,两张表恰好在 28 这个数字上都有条目而且都在讲一种资源类失败(空间 / 时间),所以错的解释读起来完全自然。判据:**看到一个数字退出码,先定位是哪个命令退出的,再查那个命令自己的表** |
  | 两条免费的反证一开始就在日志里 | — | ① `apt` 在 16:55:03 成功结束,然后**沉默 2 分 15 秒**才报 exit 28——磁盘写满是**立刻**失败的,会先卡的只有等待类失败;② `no space left` / `ENOSPC` / `disk full` 在两个 run 的日志里出现次数都是 **0**。判据:**分类一个 CI 失败时先把时间戳减一遍**,时间形式往往比错误码更能定类,而且它在日志里免费 |
  | 真根因 | `.github/workflows/nightly-diff-fuzz.yml` 等四处 | 裸的 `curl -sLO https://www.lua.org/ftp/lua-5.1.5.tar.gz`,**没有 `--max-time`、没有 `--connect-timeout`、没有 retry**,上游一次可达性抖动就一直卡到 shell 放弃 |
  | **后果比「一次红」更糟** | 同上 | 这一步失败让后面三个差分 fuzz 步骤被 **skip**(step 5/7/9 是 `skipped`),那一轮报 failure 而**实际什么都没测**、探索预算为零——而红色的默认含义是「跑了并且发现了问题」,两者在 Actions 页面上是同一个红叉(12 §8.1) |
  | 一次抖动开了六个 issue | 同上,triage 段 | infra issue 标题嵌了 `${{ matrix.variant }}`,而 **infra 失败天然横跨所有 tier**(divergence 失败才天然属于某个 tier),p1/p3/p4 三个标题让按标题去重看不出它们是同一件事:**两次抖动 × 三个 tier = 六个**。起初改成按 `${{ github.run_id }}`(三个 job 共享)去重,后来又改成**按日期**去重(一天六轮,按 run id 仍会一次抖动开多个),同一天之后报的 job 改为评论,tier 挪进正文——**去重键与信息量是两件事**([engineering](../engineering.md) §3.2) |
  | 取包统一处理 | `scripts/fetch-lua-tarball.sh`(新增) | 四处 call site(`ci.yml` ×2、`bench-acceptance.yml` ×1、`nightly-diff-fuzz.yml` ×1)统一改用它。四个性质:限时 / 重试(`--retry` 才是关键 —— 它的默认值是 0,所以旧的裸 curl 根本不重试。`--retry-all-errors` 只是额外放宽,**不是**超时重试的前提:curl 手册写的是「transient error means **either: a timeout**, an FTP 4xx ... 」,所以单靠 `--retry` 就能覆盖 #236–#241 那次失败。此前把它写成前提是错的,记在这里因为那曾是保留这个 flag 的唯一理由。|
  | 自测本身不能是新的抖动源 | `scripts/test-fetch-lua-tarball.sh`(新增) | 挂进 `make test-scripts`(#179 定下的检查纪律),五个用例**全部离线**(用 `file://` origin 冒充上游)——一个「防住外部抖动」的测试如果自己依赖上游,它加的是噪声不是防线。每个用例都用变异实测过 |
  | 那个自测第一版假绿 | 同上 | 「curl 调用带限时标志」这一条**第一版 grep 整个文件**:把 `--max-time` 从调用里删掉后照旧通过,因为那个词在脚本顶部的注释里还在(注释正好在解释「bounded: `--connect-timeout` and `--max-time`」)。现在只截取那条 curl 调用再检查。判据:**检查代码属性的测试要作用在代码本身上,一个注释就能满足的测试没有在测代码** |

  **当时的已知缺口(已补上)**:这一轮结束时,取包和去重都修好了,但「本轮未执行任何差分」这句话还没有
  出现在任何地方,infra issue 的 body 只说失败原因的类别。后来 infra issue 的 body 改为读
  `steps.difffuzz.outcome`,写明本轮差分是否执行,[engineering](../engineering.md) §7 对应条目已划掉。

  过程反思见
  `llmdoc/memory/reflections/2026-08-09-issue236-241-curl-timeout-misread-as-enospc.md`
  (五条教训:同一个数字在不同的退出码表里含义不同、先确认这个退出码是**谁的** / 时间形式是区分故障
  类别的**免费**证据 / 一个失败步骤让后续步骤 skip 会造出「报红但什么都没测」 / 自动开 issue 的
  去重键必须与「一次事件」的粒度对齐 / 检查「某个标志存在」的测试不能 grep 整个文件)。

- **崩的是参照实现,望舒零改动(2026-08-11,#244 一轮,`a22de53`)**:定时巡检发现的 p1
  `FuzzOracleDiff` crasher,seed 是 `A(unpack({},0X80000000))`。**版本核对这次很干净**——失败 run 的
  headSha 正好**就是当时的 master**(`e0e7b34`),不可能是过期 seed;在当前 HEAD 上重放确实复现。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | **崩的是 oracle,不是望舒**(头条) | — | 重放拿到 **SIGSEGV 且栈迹在 cgo 里**(`_Cfunc_wangshu_oracle_exec`),拿真的 `lua5.1` 二进制直接试同样 **dumped core**,而望舒对同一输入抬 `too many results to unpack`、行为正确、从不崩。判据:差分 harness 报 crash 时先读**栈迹属于哪一侧**再决定往哪边查——「fuzz 报了 crash」不等于「被测实现有 bug」,参照实现也会崩而且更容易被误判成我们的问题(拿真参照实现二进制跑一次最便宜、单独就能定性) |
    | 机制 | `internal/oracle/_lua515/src/lbaselib.c`(`luaB_unpack`)+ `lapi.c`(`lua_checkstack`) | `i`/`e` 经 `luaL_optint`/`luaL_checkint` 窄化成 **int**,`n = e - i + 1` 的减法是**有符号溢出 UB**;gcc `-O2` 把 `n <= 0` 检查当不可达删掉,`lua_checkstack` 收到负 `size` 而拒绝条件对负值两个都为假 → 段错误。**-O0 下同一份源码干净抬错,崩溃依赖优化等级**(此前记的「回绕成正的巨大值绕过检查」是错的:`i <= e` 时回绕恒 `<= 0`) |
  | 修法:差分侧跳过 | `internal/oracle/prelude.go` | prelude 包一层 `unpack`,索引落在崩溃窗口时抬 `LimitSentinel`,与其余 PUC UB range 一致(**会死的 oracle 不能当参照**,12 §4.9b 第三格)。望舒侧**零改动**——它本来就正确 |
  | 望舒侧的行为约定 | `fuzz_244_test.go::TestUnpackAtInt32BoundaryDoesNotCrash` | 边界两侧 + `INT_MAX` 起点 + 小负起点 + 显式区间 + 整表 unpack:该抬干净错的抬、该给正确答案的给,从不崩(10 §4.5) |
  | **守卫经六轮审计后完成:区间读 `i` 与 `e`、窄化走 `__ckint0`、助手在脚本前捕获、非表首参不跳;用例见 `internal/oracle/unpack_guard_test.go`(13 skip / 12 compare,两向变异确认)。**补上 `e` 后规则完全可推导:**`i32 <= e32 且 (e32 - i32 + 1) > INT_MAX`**,10 组「先预测再实测」全部吻合。**太窄**:`A(unpack({1,2,3},-2147483646))` 经真实 `FuzzOracleDiff` 实测让**整个测试二进制 SIGSEGV**(这个问题家族仍未消失);**太宽**:`unpack({1,2,3},4294967297)` 窄化成 `i32 = 1`、两侧都返回 3,却拿到 sentinel 被 **SKIP**。口径见 12 **§4.9f**,待修 |

  **2026-08-11 那一轮本身是文档轮 + 复核轮,没有改任何代码或测试**;上面「已知缺口」那一行是复核的产出。
  判据写在 [12](./12-testing-difftest.md) §4.9b 第三格(UB 且参照实现直接崩)与 §4.9f(一条 skip 的
  **区间**要按机制定,不能按被报的那个写法实测出来)、[10](./10-stdlib.md) §4.5(`unpack` 的索引语义)、
  [engineering](../engineering.md) §3.2 与 §7。过程反思见
  `llmdoc/memory/reflections/2026-08-11-issue244-oracle-segv-unpack-int32.md`(三条教训:差分 harness 报的
  crash 第一个要问「谁崩了」 / 「实测」与「推导」不是互斥的——一个被称为「实测得来」的边界仍然需要机制来
  确定它的**形状**,否则实测只覆盖到采样点所在的那一格,而且这个错误会自我确认 / 限制类守卫的两侧用例要
  沿**机制**的每个维度取,不能只沿被报的那个写法取,两种失效反馈还不对称——太宽表现为测试通过、太窄表现
  为下一次 nightly 再开一个 issue)。

- **两个问题都先诊断错了(2026-08-19,commit `9b61079`,产品代码零改动)**:nightly job 一周内被 job
  超时(350 分钟)掐掉三次(08-12 p4、08-15 p4、08-18 p1),其中两次真丢了覆盖。这一轮不涉及任何语义,
  只改 `.github/workflows/nightly-diff-fuzz.yml`,记在这里是因为它纠正了**步骤级超时的作用域**与
  **fuzz 预算的分配依据**这两条口径(12 §8.2)。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | **问题一:作用域错**(头条 A) | 装 oracle 步骤 | #236–#241 那轮给取包脚本的 curl 加了限时,但同一步里 `apt-get`/`make`/`check-oracle.sh` 三条命令仍然无界——**只框住了当时报错的那一条命令,不是那一整步**。08-18 那轮 p1 job 在这一步卡了 **5 小时 50 分**被 job 超时掐掉,rolling-seed 与 auto-mode 被 skip、两个 go-fuzz 步骤根本没启动。普查后发现无界的步骤是**三个不是一个**(装 oracle、upload logs、triage) |
  | 修法 | 三个步骤各加 step 级 `timeout-minutes`(12/15/10) | 选 step 级而不是逐条包 timeout,是因为它对**以后新加的命令同样生效**——这正是这次出问题的地方 |
  | **问题二:量错了成本中心**(头条 B) | native go-fuzz 步骤 | 连续五轮建议把 auto-mode 从 150m 压到 90m,**实测这个建议省不下任何时间**——auto-mode 只跑 2 分钟,150m 是从没接近过的防卡死超时上限。真正的成本中心是 native go-fuzz 步骤,**312 分钟的 job 里它占 270 分钟(87%)**,而这一步从没被量过 |
  | 270 分钟的原因 | `scripts/go-fuzz.sh` + workflow input description | `go-fuzz.sh` 按**源码扫描**发现目标、每个目标跑满 fuzztime;无 tag 可见目标是 **6 个**不是 description 里写着的「4 targets」——root 包 `FuzzCompileRun`/`FuzzAutoPromote`/`FuzzP4ForceAllPromote` + `internal/frontend/lex`/`internal/frontend/parse`/`internal/stdlib` 各一个(`FuzzOracleDiff` 被 `wangshu_oracle_cgo` gate、在自己的步骤里跑,不算在内)。`6 × 45m = 270(审计实测补正:各层实际跑到的目标数并不相同 —— p1 4 个、p3 5 个、p4 6 个 target-run,所以 45m 下三个 job 分别约 180 / 225 / 270 分钟,p4 恰好 6 × 45;35m 之后约 140 / 175 / 210 分钟。另外 `go-fuzz.sh` 对 golang/go#75804 的假性 deadline 会把该目标重跑一次,于是最坏情形要再加一个 fuzztime —— 审计抓到一次 45m 下真实跑到 315 分钟的 run,所以 go-fuzz 那一步的 step 超时按「最慢的那个 job + 一次重试 + 余量」取 300 分钟,而不是按中位数取。)`,与实测吻合——这个过时的「4」正是这一步成本被长期低估的原因 |


**审计逐轮补正**(三轮各修一处定值错误,保留过程):

- 审计第二轮补正两点:(1)#75804 的重试是**按目标**而不是按 job 的 —— `go-fuzz.sh` 对每个发现的目标各调一次 `run_target`、各有两次尝试,跨目标没有任何上限,所以 p4 那个 job 可以有两个不同目标各重试一次,得 210 + 35 + 35 = 280;而先前把 go-fuzz 那步的上限正好取成 280,等于在一次**健康**运行上就把余量吃光 ——「按一次重试取」与「按中位数取」是同一个错误往外挪了一格。现取 **320**。(2)另外三步(rolling-seed、GC-stress、auto-mode)先前只靠内层 `go test -timeout`,而 `-timeout` 只看着 `go test` 那个进程,**以后往这一步新加的命令仍然无界** —— 那正是装 oracle 那步卡了 5 小时 50 分的成因。现在每个带 `run:` 的步骤都有 step 级上限,实测总时长约 215 / 217 / 252 分钟(p1/p3/p4),对 350 的 job 上限余量 98~135 分钟。

- 审计第三轮补正:step 上限是**两侧**约束,而我前两轮都只看了一侧 —— 下界要盖过合法最坏情形(p4 两次重试 280),上界要**在 job 上限之前触发**,即小于 350 减去这一步之前已消耗的时间(约 40 分钟)。取 320 时会在约 360 分钟触发,已在 350 之后,于是这个上限**永远不会生效**,真卡死时依旧退化成「cancelled、triage 被 skip、静默丢覆盖」—— 正是这次改动要消除的结果。窗口是 280 < bound < 310,现取 **300**(实测三层分别在 338 / 340 / 340 分钟触发)。oracle-diff 那步同理:合法最坏 70 分钟、窗口上界 172,取 120。

- 还有一处值得记的自查失误:我写脚本核验「每个 step 上限都能在 job 上限之前触发」时,用子串匹配去查每步的实测耗时,而 `auto-mode rolling-seed diff` 这个名字**同时**含有 `auto-mode` 与`rolling-seed`,匹配先命中后者,于是给它记了 36 分钟而不是 2 分钟 —— 前置耗时被算成 74 而不是 40,脚本因此报「300 也不可达」。改成按前缀精确匹配后三层都可达。判据:用名字做键去查表时,先确认**没有一个名字能匹配多个键**;这类错误不会报错,只会给出一个看似严谨的错数字。  | 修法 | `gofuzztime` 45m→35m | `6 × 35m = 210` 分钟,job 约 250 分钟,余量从约 38 分钟升到约 98 分钟。**真实减少约 22% 的每轮探索量**,选它而不是砍差分步骤是因为差分步骤实际便宜(rolling-seed 36 分钟、auto-mode 2 分钟)而这一步占 87%;description 里的「4 targets」改成「6 untagged targets」 |  | 自我纠正 ①:抬到 420 不可能 | — | 连提四轮把 job `timeout-minutes` 抬到 420,而 GitHub 托管 runner 单 job 硬上限是 **360 分钟**,推荐了四轮却从没查过这个平台限制 |  | 自我纠正 ②:求和框架本身是错的 | — | 曾按「所有 step 上限之和必须低于 job 上限」算出某个 job 最坏 548 分钟、判「只能大幅压缩」;**这个框架本身是错的**——job 超时才是总预算,step 上限只是防一条卡死的命令悄悄吃掉这个预算,两者不是同一件事,不该按求和去配 |

- 五条判据写进 `llmdoc/guides/unreproducible-crasher-triage.md`「给一条报错的命令加超时」与「job 超时  与 step 超时」两节、`llmdoc/guides/design-claims-vs-codebase-physics.md` §3.1(优化建议先量成本  分布)与 §5(陈旧计数);过程反思见  `llmdoc/memory/reflections/2026-08-19-nightly-step-timeouts-and-budget.md`。

- **索引表达式跨行时报错行号标错,两处独立错误各修一处(2026-08-27,#248 一轮,`1693a69`)**:nightly
  开出的 p1 `FuzzOracleDiff` crasher,seed 带协程但**最小化之后协程是噪声**——剥掉协程与 `pcall` 之后
  `print(pcall(function() return A\n.A end))` 一样分歧,关键写法是**索引运算符与对象/键之间隔着换行**
  (`A\n.x`)。版本核对干净,失败 run 的 headSha 正好就是当时的 master,当前 HEAD 重放确实复现。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 分歧是行号,不是消息 | — | oracle 报 `:2:`、望舒报 `:1:`,消息本体一致(`attempt to index global 'A' (a nil value)`);真 `lua5.1` 二进制同样报 `:2:` |
  | 根因一:对象被盖上运算符的行 | `internal/frontend/compile/codegen.go::exprIndex` | 把对象交给 `exp2AnyReg(e.Line, &obj)`,而 `e.Line` 是索引运算符的行,延迟加载的对象(GETGLOBAL/GETTABLE)因此被盖上运算符的行。改用 `e.Obj.Pos()`(键用 `e.Key.Pos()`) |
  | 根因二:GETTABLE 没有自己的行 | `internal/frontend/compile/expdesc.go` | `EIndexed` 这个 `expDesc` 不带行号,它的 GETTABLE 在后续任意一次 `dischargeVars` 才真正发射,取的是「discharge 那一刻调用方传入的行」——对 `local v = A\n.x` 就是 `LocalStmt` 所在行(行 1)而不是运算符自己的行(行 2)。加 `opLine int32` 字段,GETTABLE 优先取它 |
  | 两处任一单独修复都不够 | — | 修前 dump 出的 `LineInfo` 是 `pc0 GETGLOBAL line=2、pc1 GETTABLE line=1`——两条指令行号都不对且方向相反;只修一处会让另一条指令继续错 |
  | 既有测试为什么长期假绿 | `internal/frontend/parse/parser_test.go::TestIndexExprLineIsOperatorLine` | 用局部变量做对象——局部变量已经在寄存器里,`exprIndex` 不发射任何指令、GETTABLE 立即 discharge,两处错误在这条路径上都不可能出现。新测试 `issue248_index_line_test.go::TestIndexLinesAcrossNewline` 改用全局(触发延迟加载)并核对整张 `LineInfo` 表 |

  三条判据:①**位置/行号类测试的载体必须触发延迟加载**——判据是「这个写法会不会让编译器发射我关心
  的那条指令」,不发射就测不到([[prove-the-path-under-test]] §2.1);②**一处最终症状可能由两处独立
  错误叠加**——改完先核对整张中间数据结构(本例是 `LineInfo`),不能只看错误消息变没变
  ([[cross-backend-semantic-fix-sweep]]「一个症状可能是同一子系统内两处独立错误叠加」节);③**最小化
  要先剥掉「看起来相关」的外壳**——seed 里的协程是噪声,逐个删外层构造、每删一次重跑,别对着 seed 的
  原始形式找因果([[unreproducible-crasher-triage]])。写进 [09](./09-errors-pcall.md) §3.5.2、
  [04](./04-frontend-parser-codegen.md) §5.2.1。过程反思见
  `llmdoc/memory/reflections/2026-08-27-issue248-index-line-across-newline.md`。

- **issue #252 —— 上面那条「根因二」的口径被推翻:GETTABLE 的行是 discharge 点的 lastline(2026-09-03,
  分支 `fix/252-paren-discharge-line`,PR #253,7 commits)**。nightly 又开出一个同族 `FuzzOracleDiff`
  issue,seed `co=coroutine.create(function()(A.A\n)()end)print(coroutine.resume(co))`(标题写「crash」但
  不是崩溃,是错误消息里的行号差分:PUC `:2:` / 望舒 `:1:`)。**版本核对干净**,失败 run 的 headSha 就是
  当前 HEAD。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | #248 的「运算符行」口径是近似 | `internal/oracle/_lua515/src/lcode.c` | `luaK_codeABC`/`luaK_codeABx` **不接收行号参数**,一律用 `fs->ls->lastline`;GETTABLE 记的是**它被 discharge 那一刻**的行。判别输入 `local v = A.x\n\n+1` **完全没有括号**、运算符在行 1,luac 记行 3(`+` 才是 discharge 点)——这排除了「括号特例」与「运算符行」两种模型 |
  | 修法 | `expdesc.go` / `codegen.go` / `stmt.go` / `parse/expr.go` / `parse/stmt.go` / `ast/ast.go` | 删 `expDesc.opLine`,改由调用方传 lastline 语义的行;`parseExprListEnds` 按元素返回物化行(表达式列表每个元素在**它后面那个分隔符**被消费后 discharge:`f(A.A\n,1\n)` 给出 2 和 3),末元素由调用方按闭合 token 填。新增 `ParenExpr.EndLine` / `{Local,Assign,Return,GenFor}Stmt.ExprEndLines` / `{Call,MethodCall}Expr.ArgEndLines` / `calleeEndLine` |
  | 同族缺陷共四格 | — | ① 括号与调用参数(主 case)② 赋值右侧 + `return` + 泛型 for(`ends` 参数接线时传了 `nil`,靠自查清单查出;三处**全都**偏且偏在会 raise 的 GETTABLE 上)③ 单目标赋值快速路径(`storeVar` 用**同一个** `line` 参数同时干「物化 RHS」与「发射 store」两件事,靠 PR #253 远端评审查出,已拆成 `rhsLine` + `line`) |
  | 泛型 for 的时机陷阱 | `parse/stmt.go` | 末元素的行必须在 `check_match(DO)` **之前**取:`GenForStmt` 节点是循环体解析完才构造的,那时 `p.lastLine` 已指向 `end`,直接用会把迭代器的 GETTABLE 推到循环之外。`for k in A.x\n do end`(GETTABLE 归 1)与 `for k in A.x\n, 1 do end`(归 2)这一对用例锁定它 |
  | 第一版修法把 #248 自己的语料改红 | `testdata/fuzz/FuzzOracleDiff/8dff36b8bd115962` | `test-all`/`conformance-all`/`difftest-all` 全绿,只有 `make fuzz-oracle`(重放常驻语料)逮到——`difftest` **不重放** `testdata/fuzz/`,而同族回归最可能正落在那里 |
  | 仍未对齐的残留(不可见) | — | `storeVar` 的 store 行(`x = A\n.x` 的 SETGLOBAL 我们 1 / luac 2,已用能 raise 的 `__newindex` store 验证不产生用户可见差分)、`f{...}`/`f"..."` 糖式调用的单参数物化行(`t.x\n{1}` 的 NEWTABLE 我们 2 / luac 1)、数值 for 的 FORPREP/LOADK 行。已登记 `llmdoc/memory/doc-gaps.md`。**2026-09-18 订正(#262)**:这份清单已作废,其中 `storeVar` 的 store(表目标上是 SETTABLE)和数值 for 的 FORPREP 其实都会 raise;#262 把它们连同其余同族位置全部对齐,21019 个形状逐指令行号 0 差异,见 [04](04-frontend-parser-codegen.md) §5.2.2 订正块与 `internal/frontend/compile/issue262_operator_line_test.go` |

  四条判据:①**自己从参照实现行为归纳出的口径,与别人对源码的陈述一样需要回到源码验证**——能读源码就
  去读(`luac5.1` 五行给出答案),否则构造让两个候选模型给出不同答案的输入
  ([[design-claims-vs-codebase-physics]] §5.1a);②**用例要能区分两个候选模型**——为单目标赋值那一格
  写的 `x = A.x\n` 在两个模型下期望值相同、零区分力,难点不在知道要构造判别输入而在**每加一格都重新
  问一次**([[prove-the-path-under-test]] §2.1a);③**给共用 helper 加「缺失时回退」的可选参数时,每个
  仍传缺省值的调用点都要实测**——回退默认值让漏接线与不需要接线在测试结果上完全同形(同上 §4.7a);
  ④**同族旧语料要和新语料一起当验收检查**(同上 §9.6b)。写进
  [04](./04-frontend-parser-codegen.md) §5.2.2、[09](./09-errors-pcall.md) §3.5.2 订正块。过程反思见
  `llmdoc/memory/reflections/2026-09-03-issue252-discharge-line-is-lastline.md`。

- **issue #271 —— `table.sort` 改为逐步移植 `auxsort`,顺带修正 `<` / `<=` 的元方法规则(2026-10-01,
  分支 `fix/271-table-sort-auxsort`)**。nightly 开出的 p1 `FuzzOracleDiff` 分歧(标题写「crash」,其实是输出不同):
  seed `t={0,0,0%0,0X0}table.sort(t)print(unpack(t))`,oracle 输出 `0 nan 0 0`,望舒输出 `0 0 nan 0`。
  失败 run 的 headSha 就是当前 master,本地重放立刻复现。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 根因:排序算法不同 | `internal/stdlib/tablelib.go::tableFnSort` | 设计稿 10 §7.3 早就写了「移植 5.1 `auxsort`」,实现却是把数组拷出来跑 `sort.SliceStable` 再写回。两种算法只在严格弱序下给出相同结果;NaN 与任何数比较都为假,不是严格弱序,于是元素落在不同位置 |
  | 拷贝还藏住了三类可观察行为 | 同上 | 比较器看不到排序中途的表;比较器报错时表保持原样(5.1 留下排到一半的顺序);永远不会报 `invalid order function for sorting`。改为 `tableSorter` 直接读写表,读写顺序、比较哪两个元素、操作数先后都与 `ltablib.c` 一致 |
  | 共用的 `LessThan` 错误措辞也错 | `internal/crescent/meta.go::LessThan` | 不论类型是否相同一律报 `two <type> values`,`table.sort({1, "a"})` 报 `two string values`,5.1 是 `string with number` |
  | 顺带查出 VM 的 `<` / `<=` 规则偏差 | `internal/crescent/execute.go::doCompare` | 按 `lvm.c`:类型不同**先报错、不查元方法**;只取左操作数的处理函数,且右操作数的必须与之 `rawequal`(`call_orderTM`);处理函数不要求是 function。原实现「先查左、没有再查右」且不比类型,一侧有 `__lt` 时 `A < {}`、`A < 1` 都返回处理函数的结果。P3/P4 的比较慢路径都经 `doCompare`,一处修好三层 |
  | 错误措辞的第三个字母规则 | `execute.go::orderError` | `luaG_ordererror` 只比较类型名的第三个字母,`"string"` 与 `"thread"` 相同,所以 `"s" < co` 报 `two string values`。照抄,不按类型名相等判断 |
  | 计费补一道后备 | `tableFnSort` / `tableSorter.less` | 旧的稳定归并排序在任何输入上都是 O(n log n);快排在 McIlroy 对抗排列上是平方级(3000 个元素约 225 万次比较,正常排列约 3.5 万次),只预付 `n*log2(n)` 会让这类输入几乎不计费。比较次数超过预付额四倍后每次比较再计一个字节当量 |
  | 平方级排序还要能被取消 | `tableSorter.less` / `crescent.State.CheckCancel` | 排数字时不运行 Lua 代码,没有指令边界查 `SetContext`;独立审查实测 20000 个元素的对抗排列在 500ms 超时下跑满 1.55s。每 4096 次比较查一次取消状态 |
  | 跨比较持有的元素没有 GC 根(存量) | `tableSorter.hold` | 独立审查发现:比较器清空表、把参数置 nil 再 `collectgarbage()`,Go 局部持有的 pivot 等元素被回收,下一次比较读到已释放的对象,VM 内部 panic(master 上同样复现)。5.1 把它们放在 `sort` 自己的栈上。改为逐个 `PinRef`;设计稿 10 §7.4「比较时元素都在表槽里,无需 Pin」的定稿一并订正 |
  | 默认比较器报错多了位置前缀(存量) | `tableSorter.less` | `lua_lessthan` 在 C 函数里抛错,5.1 不带位置;望舒的宿主调用边界补上了 Lua 调用方的行号。对这类错误 `MarkAnnotated` |
  | 全局 yield 哨兵被并发写(存量 + 本轮一处) | `crescent.LuaError.MarkAnnotated` / `meta.go::callLuaFromHost*` | 第二轮复核发现:`__lt = coroutine.yield` 时处理函数返回包级共享的 `errYieldSentinel`,上一行加的 `MarkAnnotated` 会写它;master 上元方法调用边界的 `e.argNarg = 0` 也写它,普通 `A < B` 就能让两个 State 在 `-race` 下报竞争。两处都跳过哨兵。同一处的语义问题(协程越过元方法边界挂起,lua5.1 报错)开了 #272 |

  验证:新增 `test/regression/issue271_sort_order_test.go`(排序 18 条 + 比较规则 14 条,期望值逐条用 `lua5.1` 跑出;
  另一条对抗排列测试同时断言步数预算与取消都会触发)与 `issue271_sentinel_race_test.go`(两个 State 并发,`-race` 下
  去掉修复即报竞争);三组在修复前全部失败,后补的 GC、位置前缀、取消三处
  各自去掉修复后也会失败。改完先由独立子代理逐行对照 `ltablib.c` / `lvm.c` 审查并做差分测试,上面最后三行来自这次审查。
  比较器里 yield 的位置前缀、`__lt` 处理函数里 `error(m, 2)` 的层级、`next({}, {})` 的位置前缀、traceback 少一行
  `[C]: in function 'sort'` 几处差异在 master 上就有,与本轮无关,登记在 `llmdoc/memory/doc-gaps.md`。#271 语料入 `test/fuzz/testdata/fuzz/FuzzOracleDiff/`。
  `make test-all` / `conformance-all` / `difftest-all` 与 oracle 语料重放全绿。代价按元素类型不同,主要原因是每次访问都走
  `RawGet`/`RawSet`,不再在 Go 切片上排序。另有一项是自己引入后又收回的:第一版 `lessThan` 先对两个操作数取类型名、
  再判断是不是数字,默认比较器每次比较都多两次 `typeNameOf`;最终全范围审查量出这占数字排序变慢的约三分之一,
  于是在开头补上「两个数字 / 两个字符串」快路径(同类型操作数恰好是类型检查会通过的情况,检查顺序不可观察)。
  P1 构建,本机 base 与 HEAD 交替各跑三轮取均值(每轮三次排序):30 万个数字默认 `<` 0.45s → 0.56s(慢约 25%;
  补快路径前是 0.61s),15 万个字符串 0.50s → 0.55s(慢约 10%),10 万个 table 加 Lua 比较器两次测量方向相反
  (本机快约 9%,独立审查用另一组数据规模量到慢约 25%),只能说在噪声范围内,没有可靠结论。设计稿 07 §9.2-§9.4、10 §7.3 已按实际规则改写。

- **issue #272 —— yield 越界检查补到 `State.Yield`,并修好被尾调用的 yield(2026-10-01,
  分支 `fix/272-273-yield-boundary-and-p4-tailcall`)**。#271 一轮的独立审查发现:元方法处理函数直接是宿主函数
  `coroutine.yield` 时,协程会在比较中途挂起,lua5.1 报 `attempt to yield across metamethod/C-call boundary`。

  | 项 | 落点 | 结论与要点 |
  |---|---|---|
  | 根因:基线检查从没实现 | `internal/crescent/coroutine.go::Yield` | 设计稿 08 §5.2 写了 nCcalls 基线比对,实现只在 `callLuaFromHost` 里把「从 **Lua** 函数冒出来的哨兵」改成越界错误。宿主函数被直接当元方法 / 比较器 / gsub 替换函数 / for-in 迭代器调用时,哨兵经 `callMetaHandler` / `ProtectedCall` 原样返回,绕过了这道检查 |
  | 修法 | `coroutine.baseCcalls` + `State.Yield` | 照 `ldo.c`:`lua_resume` 里 `L->baseCcalls = ++L->nCcalls`,`lua_yield` 在 `nCcalls > baseCcalls` 时报错。resume 的 `nCcalls++` 之后记录基线,`Yield` 先比较,越界就报错、不产生哨兵 |
  | 主线程措辞 | 同上 | 5.1 只有一种措辞:主线程的 `nCcalls` 也大于 `baseCcalls`,同样报 `attempt to yield across metamethod/C-call boundary`。望舒原先报 5.2+ 的 `attempt to yield from outside a coroutine` |
  | 错误不带位置 | 同上 | 错误由 C 函数 `yield` 内部抛出,5.1 不加位置前缀;`MarkAnnotated` 防止宿主调用边界补上调用方行号 |
  | 顺带发现:被尾调用的 yield | `internal/crescent/call.go::doTailCall` | `return coroutine.yield(x)` 是宿主尾调用,`doTailCall` 没有像 `doCall` 那样记录 resume 点,下一次 resume 报 `cannot resume: no pending yield point`。官方套件 closure.lua 的「yields in tail calls」正好测这个,但它在 setfenv 豁免行之后,从没跑到。补上与 `doCall` 相同的 `pendingResume`(nresults 为 multret,由紧随的 `RETURN A 0` 从 top 返回) |

  验证:`test/regression/issue272_yield_boundary_test.go`(越界 12 条 + 尾调用 yield 3 条,期望值逐条用 `lua5.1`
  跑出;两半修复各自去掉后都会失败)。#271 的 `issue271_sentinel_race_test.go` 在 `-race` 下照常通过:那段脚本
  现在在 `Yield` 处就被拒绝,不再产生哨兵,哨兵上的两处跳过写入保留作纵深防御。设计稿 08 §5.2、§8.2、§1 / §5 /
  §11 的措辞与 P3 设计稿 04 / 07 里的同一句已同步。官方套件 closure.lua 截断点之后的协程一段(第 178–407 行)
  经 `luasuite_test.go` 新增的 `resumeAt` 单独运行(子测试 `closure.lua:178-407`),P1 / P3 / P4 都通过;去掉尾调用
  yield 的修复后它在 `closure.lua:228` 报 `cannot resume: no pending yield point`。

- **宿主调用边界上的错误位置、层级与 traceback(2026-10-02,#276 / #277 / #278 / #279)**:#271、#272 两轮审查登记在
  doc-gaps 里的存量差异，转成 issue 后一起修。四个问题都出在「宿主函数参与的调用链」上,修之前先用探针把同类写法
  扫了一遍，范围都比 issue 原文大。

  | 问题 | 位置 | 根因与修法 |
  |---|---|---|
  | `coroutine.wrap` 少一层调用方位置(#276) | `internal/stdlib/coroutinelib.go::wrapError` | 照 `auxwrap`:字符串或数字错误重新包成 level 1 的错误，由解释器的 CALL 点补上调用方位置;调用方是宿主函数(pcall、比较器)时由该边界冻结为不带位置。非字符串错误值原样传出 |
  | 宿主函数触发的元方法处理函数里 `error(m, level)` 差一层(#277) | `internal/crescent/meta.go::LessThan` / `IndexWithMeta` | `callMetaHandler` 按「VM 派发元方法不插 C 帧」不加层，这对 VM 自己的派发是对的;但 `table.sort` 的默认比较器、`gsub` 的表替换值经这两个导出入口进来时，处理函数的调用方是 C 函数 `sort` / `gsub`,这一层没人计。入口处给 `pendingHostFrames` 加一 |
  | 从 C 函数内部抛出的错误多了位置前缀(#278) | `meta.go::RawSet` / `RawNext` / `IndexWithMeta`、`callLuaFromHost` | `luaG_runerror` 只在当前帧是 Lua 函数时加位置:`next` 的 `invalid key to 'next'`、`rawset` 的 `table index is nil/NaN` 在 lua5.1 里不带位置;宿主函数被另一个宿主函数调用时(`gsub("a", "a", error)`、`sort` 的比较器是 `rawset`、`foreach` 的回调是 `error`),`luaL_where(L, 1)` 指向那个 C 函数，也不带位置。原先这些错误穿出宿主函数后被解释器 CALL 点补上了 Lua 行号。修法是在这几个只有宿主函数会调用的入口把错误冻结(`MarkAnnotated`);TFORLOOP 走的 `callLuaFromHostNamed` 调用方是 Lua 帧，不冻结 |
  | traceback 格式与生成时机(#279) | `internal/crescent/errors.go` | 见 09 §7.1 / §7.3 的订正：函数名从调用方指令推断、匿名函数 `<file:line>`、`[C]: in function 'x'` / `[C]: ?`、`(tail call): ?`、主线程栈底 `[C]: ?`、`LEVELS1/LEVELS2` 截断;未捕获错误的 traceback 改在出错点、没有捕获边界时生成(`protectDepth`) |
  | 顺带：P3/P4 调用 helper 的 pc 约定 | `internal/crescent/gibbous_host.go::DoCall` / `CallBaseline` / `TailCall` | 这三个 helper 把 `ci.pc` 存成 CALL 本身的 pc,而解释器与其余 helper(R3c-fix)都存「下一条」。差一条指令时 traceback 读到的是 CALL 之前的指令，给不出函数名;改成 `pc + 1` |
  | 顺带：协程栈底的幻影 C 帧 | `internal/crescent/coroutine.go::Resume` | `pcall(coroutine.resume, co)` 留在 resumer 上的 `pendingHostFrames` 被协程的第一帧吸收，协程内的 traceback 栈底多一行 `[C]: ?`、`getinfo(2)` 返回 C 帧。Resume 期间清零并在返回时恢复 |
  | 本地审查补修:`__newindex` 遇到 nil / NaN 键(#278 同类) | `internal/crescent/meta.go::setIndexWithMeta` | `luaV_settable` 总是先做 `luaH_set`,nil / NaN 键在赋值所在的 Lua 帧报错，根本走不到 `__newindex`。望舒先找 `__newindex`:`__newindex = rawset` 时错误来自 rawset(冻结后成了裸消息),Lua 处理函数里报处理函数的行，什么都不做的处理函数则静默成功。键不存在时先做同样的检查(`rawtable.go::checkKey`) |
  | 本地审查补修:`print` 少了 `tostring` 这一层(#277 / #279 同类) | `internal/stdlib/stdlib.go::baseFnPrint` | `luaB_print` 取全局 `tostring` 逐个 `lua_call`,所以重定义的 `tostring` 对 print 生效,`__tostring` 处理函数在两层 C 帧之上(`tostring`、`print`)。原先直接转换，少一层：处理函数里 `error(m, 3/4)` 差一层,traceback 少一行 `[C]: ?`。改为照做;全局 `tostring` 为 nil 时报 `attempt to call a nil value` |
  | 本地审查补修：非常量键的变量名后缀 | `internal/crescent/objname.go::describeRegDepth` | `getobjname` 对 GETTABLE / SELF 总是给 `field` / `method`,键不是字符串常量时名字是 `'?'`:`t[i]()` 报 `attempt to call field '?' (a nil value)`。原先这种情况不给后缀，只有 traceback 用了 `kname` |
  | 本地审查补修:`xpcall` 的 handler 时机 | `internal/crescent/errors.go::atRaisePoint` / `runErrFunc`、`meta.go::ProtectedCallWithHandler` | 见 09 §6.2 实现现状与 §6.5 订正:handler 在出错点调用，看得到出错的帧;只取一个结果;handler 不是函数时、一直失败时给 `error in error handling`,只失败一次时用再次调用的结果。原先在 `ProtectedCall` 返回后调用(本文件开头对账表的「xpcall handler 时机」一行已随之改写) |
  | 本地审查补修:`debug.traceback(co)` 与数字字符串 level | `internal/crescent/coroutine.go::CoTraceback`、`internal/stdlib/tablelib.go::debugFnTraceback` | 见 09 §13.1。原先把协程句柄当成非字符串 message 原样返回;level 只认数字 |
  | 本地审查补修：非字符串错误值不附 traceback | `internal/crescent/errors.go::wantsTraceback` | lua.c 的处理函数对非字符串错误值原样返回，未捕获的 `error({})` 不带 traceback |
  | 本地审查第二轮:handler 的 C 调用深度余量 | `internal/crescent/frame.go::cCallCheck`、`errors.go::runErrFunc` | handler 改在出错点调用后，`C stack overflow` 发生时深度已到上限，调 handler 的入口检查立刻失败，xpcall 一律得到 `error in error handling`。照 `luaD_call`:到上限报错，越过上限八分之一才是 `LUA_ERRERR`,中间只有 handler 能进入;为 C 深度错误调 handler 时深度加一(5.1 报错的那次调用已经加过) |
  | 本地审查第二轮:load 的 reader | `internal/stdlib/stdlib.go` 的 load、`meta.go::ProtectedCallKeepingHandler` / `RaiseCaughtInHost` | reader 原先经 `ProtectedCallDirect` 调用、在 Go 侧吞掉错误，出错点照样当作「协程将死」存了栈，协程正常结束后 `debug.traceback(co)` 显示 reader 出错时的栈。现在 reader 走不改 handler 的保护调用(`State.catchDepth` 计入),handler 的结果成为 load 返回的 msg;reader 返回非字符串时的错误补上调用方位置并经过出错点处理;数字片段照 `lua_isstring` 接受。见 10 §4.7 的补记 |
  | 本地审查第三轮:resume 与 `LUA_ERRERR` | `internal/crescent/coroutine.go::Resume`、`frame.go::cCallCheck` | 第二轮把 `Resume` 也接到了 `cCallCheck`,但 `lua_resume` 的检查是不留余量的 `nCcalls >= LUAI_MAXCCALLS`:handler 越过上限运行时，协程不该被恢复。改回原来的写法;没启动过的协程在这里被拒时照 `resume_error` 变成 dead。`lparser.c` 的 `enterlevel` 也把语法层数记在同一个深度上，`loadstring` 改为把当前深度传给 `parse.ParseAtCDepth`(第四轮补)。`LUA_ERRERR` 的错误值是 `luaD_seterrorobj` 的字面量，不带位置，构造时冻结。另补「调 handler 本身撞上上限」分支的两条用例 |
  | 本地审查第五轮:`cCallCheck` 的边界 | `internal/crescent/frame.go::cCallCheck` | `luaD_call` 先把深度加一再比较，望舒原先先比较再加一，所以 Lua 代码最深跑在 200 层(5.1 是 199)。第四轮让语法层数也算在这个深度上之后，最深一层连 `loadstring("")` 都编译不了，也不能 resume。改为先加一再比较 |
  | 本地审查第六轮：主 chunk 的起点 | `internal/crescent/state.go::callOnStack` | 宿主运行 chunk 的那次调用在 5.1 里本身就是一层(`lua_pcall` → `luaD_call`),望舒原先不计，主 chunk 从 0 开始，比嵌入式 PUC 多走 1 层。改为计入(解释器与 `enterGibbous` 顶层入口都在这一层之内),并用内嵌 oracle 钉住 |
  | 本地审查第七轮:P3/P4 编译帧调 Lua 被调方的重入 | `internal/crescent/gibbous_host.go`(`DoCall` / `CallBaseline` / `TailCall` 的回退路径与两个 inline-frame helper)、`frame.go::reentryCheck` | 编译帧要执行一个 Lua 被调方时会重新进入 Go(`executeFrom` 或 `enterGibbous`),原先把这一次记在 `nCcalls` 上。PUC 的 Lua 调 Lua 在同一个 `luaV_execute` 里完成，不算 C 层，所以 P3 force-all 下经一个 Lua 包装函数递归 `table.sort` 只到 149 层(lua5.1 197,master 上是 151 对 200)。改为记在单独的 `State.luaReentry` 上：脚本看不到它，但它仍然限制 Go 栈深度，gibbous 的水位线按 `nCcalls + luaReentry` 判断 |
  | 本地审查第七轮：深度测试接进 CI | `.github/workflows/ci.yml` oracle-smoke、`Makefile` fuzz-oracle | `TestCDepth*` 是普通测试，而 oracle-smoke 只跑 fuzz 目标(`-run '^$'`)和点名的测试，原先根本不执行。现在两处都按 P1/P3/P4 三套 oracle 标签点名运行;测试本身每种写法加一遍 force-all,并新增从 Go 直接调用已升层函数的用例，覆盖 `enterGibbous` 顶层入口 |
  | 本地审查第八、九轮:force-all 那一遍是否真的用到编译层 | `test/fuzz/cdepth_oracle_test.go` | force-all 只是放宽升层门槛，并不保证递归的那个函数被编译：用到 `pcall`、`loadstring`、协程的函数过不了可编译性检查。第八轮先给每种写法标上「要求升层」并断言 `runTieredSide` 的 promoted,第九轮审查指出这个值来自 `PromotionCount`,prelude 自带的辅助函数升层也会算进去(P4 上只要 `pcall` 接住过错误就为真),断言防不住「递归的函数没被编译」。现在去掉这条断言，注释写明 force-all 那一遍只是在升层开关打开时再与 oracle 比一次；编译帧调 Lua 是否多算 C 层，由下一行的两个测试按入口逐个检查。`TestCDepthOfAPromotedFunctionCalledFromGo` 的升层计数检查同样只是粗略的保护，注释里写明了这一点和变异的结果 |
  | 本地审查第八轮：五个重入入口各有测试 | `test/regression/issue276_279_reentry_depth_test.go`、`internal/crescent/reentry_inline_frame_p4_test.go` | 第七轮改动的五个入口里，原先只有 P3 的 `DoCall` 和 P4 的 `CallBaseline` 改回 `nCcalls` 时会有测试失败。新测试从 Go 调用五种编译过的调用方，在最深处用 `table.sort` 的 `__lt` 递归量出 C 调用深度，要求与直接调用一致。写法上要注意三点：调用方只能用局部函数和白名单库函数(`pcall` 也会让函数不升层);被调方用 vararg 让两个编译层都不编译它，否则编译码直接调用，不经过这些入口;前几次调用先让被调方正常返回,P4 要等调用点成功过一次才改走 `ExecutePlainCallInlineFrame`。`ExecuteCalleeFromInlineFrame` 没能找到经公共 API 走到它的写法，放在 `internal/crescent` 里按 SELF 专用模板的写法单独测。逐个把五个入口改回 `nCcalls`,每个都有测试失败 |
  | 全范围终审:wrap 传出非字符串错误 | `internal/stdlib/coroutinelib.go::wrapError` | 字符串和数字错误会重新包装，其他值原样返回协程里那个错误对象。对象上记的是协程那条栈上的出错点信息(出错点之上有几个宿主帧、协程的帧是否已保存),到了调用方线程会让 xpcall handler 拿到的 traceback 多一行或少一行 `[C]: ?`,外层协程因此死亡时 `debug.traceback(outer)` 只剩标题。改为用同一个错误值新建一个不加位置的错误对象，三种写法的期望值用 `lua5.1` 跑出 |
  | 第二次全范围终审:P4 inline-frame helper 不写调用方 pc | `internal/crescent/gibbous_host.go`(`ExecutePlainCallInlineFrame` / `ExecuteCalleeFromInlineFrame`)、`internal/gibbous/jit` 两处调用点 | `DoCall` / `CallBaseline` / `TailCall` 都把调用方 `ci.pc` 写成 CALL 的 pc+1,traceback 靠它取调用方行号和被调方名字;这两个兄弟 helper 的参数里没有 pc,P4 的调用点成功过一次、改走 `ExecutePlainCallInlineFrame` 之后，被调方出错时调用方那一行变成 `x: in function 'mid'`、被调方没有名字。两个 helper 改为接收 CALL 的 pc(exit-reason 里本来就带着，SELF 专用模板用 `retPC-1`),进入被调方前写回 |
  | 语法错误里块名的截断长度(用户决定在本分支修) | `internal/bytecode/chunkid.go`(`ChunkIDN`)、`internal/frontend/{lex,parse,compile}` 三种错误类型 | `luaX_lexerror` 用 `MAXSRC`(80)调 `luaO_chunkid`,运行期错误用 `LUA_IDSIZE`(60)。望舒原来所有块名都用同一个上限，语法错误里较长的块名被提前截断。现在 `ChunkIDN` 带缓冲区长度，前端错误用 80;运行期、traceback、`short_src` 用 60。同时修好了 `@file` 的长度计算:原来按 `59-3=56` 保留，而 `luaO_chunkid` 减的是 `sizeof(" '...' ")`(8),60 时保留 52,所以运行期错误前缀、traceback 和 `short_src` 里较长的文件名原来就多显示 4 个字节。master 上就有这两处差异 |
  | `print` 逐个写出参数(用户决定在本分支修) | `internal/stdlib/stdlib.go::baseFnPrint`、`internal/oracle/prelude.go` | `luaB_print` 转换完一个参数就写出，望舒原来全部转换完再写：后面的参数转换失败时什么都不写，`__tostring` 自己的输出也跑到整行前面。现在先写进缓冲，在每次可能运行 Lua 代码的转换之前(全局 `tostring` 被替换，或参数带 `__tostring`)、报错返回之前和结尾写出：写出顺序与 5.1 相同，普通的 print 仍是一次写操作(逐段直接写出的第一版在管道上慢了约 2.8 倍，本地审查第十六轮查出)。不调用内置 `tostring` 的参数仍做那次调用会做的 C 调用深度检查和字节记账(第十七轮查出：跳过调用后，在 C 调用深度用尽的那一层 print 不再报 `C stack overflow`)。差分测试 harness 里的 `print` 原先先写制表符再转换，与 `luaB_print` 的顺序不同，一起改了。master 上就有这个差异 |
  | 第四次全范围终审:xpcall handler 的结果一直被当作 GC 根 | `internal/crescent/meta.go::ProtectedCallWithHandler`、`state.go`(`errFuncResult`) | handler 在出错点运行，结果先存在 `LuaError` 里，错误传回 xpcall 的途中靠 `State.errFuncResult` 作根;这个字段原来从不清空，最后一次 handler 的结果(比如一张大表)会一直留到下一次 handler 运行或 State 销毁。现在 xpcall 返回时把它恢复成进入时的值。回归 `issue279_xpcall_handler_result_test.go` 与 `lua5.1` 一样输出 `false false` |
  | 第五次全范围终审:`dofile` 加载失败的错误多了调用方位置(#278 同类，用户决定在本分支修) | `internal/stdlib/baseenv.go::baseFnDofile` | `luaB_dofile` 在 `luaL_loadfile` 失败后直接 `lua_error`,消息本身已经带着文件名和行号，不再加调用方位置;望舒用 level 1 的错误抛出，Lua 调用方的行号被加在前面(`x:3: bad.lx:1: ...`)。现在把错误冻结为不带位置。只在 `Options.AllowFileLoad` 打开时出现，master 上就有。打不开文件时 lua5.1 的消息后面还有 `: <strerror>`,望舒没有，这是另一处措辞差异，当时没有改，后来在 #288 修好 |

  验证：四个 regression 文件(`issue276_*` / `issue277_*` / `issue278_*` / `issue279_*`)期望值逐条用 `lua5.1` 跑出;
  #279 的用例在 P1、P3、P4 下各跑一遍 force-all 与不升层，但这些用例调用 `debug.traceback` 等不在白名单里的函数，
  force-all 下实际没有帧升层(本地审查用 `PromotionCount` 查出),只说明解释器路径正确;编译层由
  `issue276_279_compiled_callers_test.go` 覆盖，它的调用方只调用已知局部函数和白名单 stdlib,force-all 与阈值 1
  的 auto 各跑一遍并断言 `PromotionCount` 非零(P4 在 arm64 上不断言：那里的翻译器只有原生路径，原生路径不接受的函数没有
  head-op replay 可退，这些调用方大多留在解释器里，PR CI 的 arm64 / macOS P4 job 因此失败过一次;用例仍与 lua5.1 比输出),去掉 gibbous
  调用 helper 的 `pc + 1` 修复后它会失败。它原先的预热调用每次都报错，P4 的调用点从没成功过，走不到 `ExecutePlainCallInlineFrame`;第二次全范围终审查出这条路径不写调用方 pc,补了「调用点先成功、后出错」的两个用例(未捕获与 `xpcall(f, debug.traceback)`),`ExecuteCalleeFromInlineFrame` 的同一检查在 `internal/crescent` 的 `TestInlineFrameCalleeAddsNoCLevel` 里;
  `crescent` 内部测试 `TestTraceback_NotBuiltForCaughtErrors`
  钉住「被 pcall / resume 捕获的错误不生成 traceback」。各修复去掉后对应用例都会失败。`test/api` 里原先断言
  `[C]: in ?` 的用例改为断言 lua5.1 的完整输出。

- **#276-#279 本地审查登记的八处存量差异(2026-10-03,#281-#288)**:都是 master 上就有的差异，转成 issue 后一起修。
  每一处都先用探针和 lua5.1 比对，再把同类写法扫一遍;#282 的范围用户决定「全部对齐」,比 issue 原文大很多。

  | 问题 | 位置 | 根因与修法 |
  |---|---|---|
  | resume 正在运行或 normal 的协程用了 5.2 措辞(#281) | `internal/crescent/coroutine.go::Resume` | `luaB_coresume` / `auxwrap` 先查 `costatus`,按 `statnames` 报 `cannot resume running coroutine` / `cannot resume normal coroutine`;`non-suspended` 只有 C API 能走到。08 §2.3 的错误说法一起订正 |
  | 空块名显示成 `?`(#284) | `internal/bytecode/chunkid.go` | `luaO_chunkid` 对不以 `=`、`@` 开头的块名一律走 `[string "..."]` 分支，空串也一样 |
  | load 把 reader 的错误值转成了字符串(#283) | `internal/stdlib/stdlib.go::readerErrorValue` | `luaD_protectedparser` 留在栈上的就是错误值本身:`load(error)` 返回 `nil, nil`,`error({})` 返回那张表。顶层未捕获时 lua.c 的 traceback 处理函数只会给字符串和数字加 traceback,照做 |
  | `table.foreach` / `foreachi` 参数错误少 `got <type>`(#286) | `internal/stdlib/tablelib.go` | `luaL_checktype` 走 `tag_error` |
  | `__index` / `__newindex` 成环用了 5.2 措辞(#287) | `internal/crescent/meta.go` | `MAXTAGLOOP` 之后是 `loop in gettable` / `loop in settable`;次数上限本来就一致 |
  | loadfile / dofile 打不开文件时少 strerror(#288) | `internal/stdlib/baseenv.go::fileErrorMessage` | `errfile`:`cannot open|read <name>: <strerror>`,读目录这类打开成功但读失败的情况是 `read`。同轮还发现 loadfile 不跳过首行 `#`(用户决定本分支修):`luaL_loadfile` 跳到第一个换行，行号不变。终审又查出文件名里的 NUL:`fopen` 和 `errfile` 都在第一个 NUL 处停，望舒原先把整段交给 `os.ReadFile`,得到 `Invalid argument`;现在先截断 |
  | GC 把调用之上的旧寄存器当根(#285) | `internal/crescent/host.go::callHost` | `luaD_precall` 对 C 函数设 `L->top = func + 1 + nargs`,`traversestack` 只标记到 top。宿主函数运行期间把 top 降到最后一个参数之后，已返回 callee 留下的大表可被回收。降 top 之后 luasuite `closure.lua:95` 失败，查出一个潜伏缺陷:pcall 的错误展开和协程因错误死亡都没有关闭开放 upvalue,出错前建的闭包指着会被复用或被 GC 清掉的栈槽。`callLuaFromHostNamed` 与 `Resume` 现在先 `closeUpvals`,对应 `luaD_pcall` 的 `luaF_close` |
  | 词法 / 语法错误的措辞、`near` 和行号(#282) | `internal/frontend/lex` / `parse` / `token` | 按 `llex.c` / `lparser.c` 的报错点逐条对齐，见 [03](./03-frontend-lexer.md) §11.2 与 [04](./04-frontend-parser-codegen.md) §4.4、§4.4.1。要点：不认识的字符是单字符 token(`token.CHAR`),由语法分析报 `unexpected symbol`;词法错误都带 `near`,内容是扫描缓冲区(解码后的字符串);`exprstat` 按表达式形状定语句种类;名字检查带引号;`check_match` 报开记号和它的行;错误行号是扫描器所在行;局部变量 / upvalue / 赋值目标的上限改在解析时按 `errorlimit` 的写法报;`local function` 和函数表达式的 linedefined 改为 `(` 所在行 |
  | 长字符串里的 CR LF 存成两个字节(#282 同类，值的差异) | `internal/frontend/lex/lexer.go::readLongString` | `read_long_string` 把每个换行序列存成一个 `\n`;`[[a<CR><LF>b]]` 长 3,原先是 4 |
  | 块名里的 NUL(#282 同类) | `internal/crescent/state.go::CompileAndLoad` | `lua_load` 把块名当 C 字符串，第一个 NUL 之后都看不到 |
  | 寄存器上限多了一个(#282 同类) | `internal/frontend/compile/funcstate.go::checkStack` | `luaK_checkstack` 是 `newstack >= MAXSTACK`,一个函数最多 249 个寄存器 |

  **已知限制(用户决定不处理)**:`function or expression too complex` / `control structure too long` 不带 `near`、行号
  取 codegen 手里的行;常量超过 262143 个或局部变量调试表超过 32767 条时，lua5.1 按运行期错误抛出，望舒按编译错误
  处理。详见 [04](./04-frontend-parser-codegen.md) §9。

  **另开的 issue**:#290(P4 构建下 `go vet` 的 `unsafe.Pointer` 警告)、#291(没有引用的挂起协程永远不被回收)、#292(顶层 Run 出错后、下一次 Run 之前调用 `Collect()`,逃逸闭包读到已回收的对象)。三个都已在下一条修好。

  验证:#284 的用例加在已有的 `syntax_error_chunkname_test.go`,其余每个 issue 一个 regression 文件(`issue281_*` 到 `issue288_*`,#282 有词法、语法、块名、寄存器上限四个),
  期望值逐条用 `lua5.1` 跑出;赋值目标上限三条依赖 C 调用深度，取自内嵌的 5.1.5(`internal/oracle`),理由见
  `issue282_parser_errors_test.go` 头注。探针在 P1、P3、P4 的不升层 / force-all / auto 七种配置下都与 lua5.1 一致。
  #285 的三处改动和 #282 的词法改动各自去掉后，对应用例都会失败。

- **#281-#288 一轮另开的三个 issue(2026-10-04,#290 / #291 / #292)**:

  | 问题 | 位置 | 根因与修法 |
  |---|---|---|
  | P4 构建下 `go vet` 报 `possible misuse of unsafe.Pointer`(#290) | `internal/gibbous/jit/peroptranslator/emit_shim_amd64.go` | 报警的是没有调用方的 `funcEntryPC` / `uintptrToPtr`,直接删掉。默认、P3、P4 三种构建的 `go vet` 都干净 |
  | 顶层 Run 出错后、下一次 Run 之前 `Collect()`,逃逸闭包读到已回收的对象(#292) | `internal/crescent/state.go::callOnStack` | 出错展开的帧没有执行 RETURN,upvalue 一直开着，等到下一次 Run 才关;两次 Run 之间主线程的栈不是根，于是闭包引用的值被回收。改为出错返回前、`runningThread` 还指着主线程时 `closeUpvals(th, 0)`,与 `luaD_pcall` 的 `luaF_close` 一样。`Run`、`Call`、`CallInto` 都经过这里，见 [05](./05-interpreter-loop.md) §9.3 |
  | 没有引用的挂起协程永远不被回收(#291) | `internal/crescent/coroutine.go`、`internal/gc` | 协程句柄是 lightuserdata,所有非 dead 协程都是根。现在协程的 Lua 值是 arena 里只有头的 Thread 对象，收集器经 `Roots.ScanThread` 扫它的栈;根里只放 running 和 normal 的协程;开放 upvalue 标记它所指的栈槽值(同 `reallymarkobject`),没被标记的协程在清扫前关闭 upvalue、归还栈段，注册表下标复用;协程栈段计入 GC 分配量和活跃字节，创建前先检查一次 GC,否则只建协程的循环不会自动收集。`coroutine.wrap` 返回的函数把协程放在宿主闭包的 upvalue 里，与 `auxwrap` 一样让函数持有协程。`type` / `tostring` / 报错里的类型名不再查注册表，直接按 `TagThread` 判断。见 [08](./08-coroutines.md) §6.1、[06](./06-memory-gc.md) §5.2 |

  验证:#291、#292 各一个 regression 文件(`issue291_unreferenced_coroutines_test.go`、`issue292_collect_after_failed_run_test.go`),
  期望值用 `lua5.1` 跑出;#291 的第二组用例在 GC 压力模式下也跑一遍，第三组不调用 `collectgarbage()`,断言内存峰值有界(修前 53 MB / 115 MB,修后约 1 MB,lua5.1 是 1.3 MB / 0.6 MB)。探针在 P1、P3、P4 的不升层 / force-all / auto
  七种配置下都与 lua5.1 一致，打开 GC 压力模式也一致。#291 的用例去掉对应修复后会失败。#292 的 regression 用例
  只在 #292 的关闭和 #291 的开放 upvalue 标记都去掉时才失败(后者单独也能让闭包的值活下来),所以另加
  `internal/crescent/callonstack_error_upvals_test.go` 直接断言出错返回后主线程上没有开放 upvalue,只去掉 #292
  的关闭它就失败。

  **另开的 issue**:#296(arena 大块分配的空闲块不合并，容量只增不减;协程在 #291 之后会被自动回收，深协程循环因此
  在每次收集后缩容、再扩栈时扩回，变慢)、#297(只靠宿主函数分配的脚本循环碰不到 safepoint,GC 从不触发)。两处在
  #294 之前的 `082a2cd` 上就能复现。

- **arena 大块碎片与只靠宿主函数分配的循环(2026-10-05,#296 / #297)**:#290-#292 一轮审查登记的两处存量差异。
  两者互相牵连：只给 #297 加 safepoint 时，收集一频繁，每轮收集末尾的 `Compact` 把 slab 缩到 bump,下一个变长的大
  字符串又让 `grow64` 翻倍扩回，`string.rep` 递增长度的循环照样撞上 2 GiB 上限，所以先修 #296。

  | 问题 | 位置 | 根因与修法 |
  |---|---|---|
  | 大块尺寸逐渐变大的循环让 arena 只增不减(#296) | `internal/arena/freelist.go`、`arena.go`、`internal/gc/collector.go` | LARGE 空闲块从不合并：反复拼接变长的字符串、协程值栈逐次翻倍时，没有一块空闲块够大，每块都从 bump 新切;每轮收集又把 slab 缩到 bump,下一轮再翻倍，整块来回拷贝。现在空闲 LARGE 块按起止偏移建索引，归还时与前后相邻的空闲 LARGE 块合并，合并后正好结束在 bump 的块让 bump 退回(清零后);`Compact` 改为按 GC 水位留余量:`target = (live + 下次阈值) × 1.25`,容量超过 `max(target, bump, 64 KiB)` 两倍时才缩到这个大小。小对象桶不变。见 [06](./06-memory-gc.md) §2.4、§3 |
  | 只在宿主函数里分配的循环从不收集(#297) | `internal/crescent/host.go::callHost` | 宿主函数分配只记账、不收集，自动检查点只有会分配的 opcode。宿主函数返回、结果写进栈槽之后调一次 `MaybeCollect`,此时宿主函数产生的值都在栈上，参数回到调用方的寄存器,Go 侧不持有临时值;lua5.1 在会分配的 API 里调 `luaC_checkGC`。见 [06](./06-memory-gc.md) §7.1 |

  数据(默认构建，括号里是 lua5.1):拼接探针 `collectgarbage("count")` 峰值 2530 KB → 160 KB(212 KB),arena 容量
  407 MB → 1.3 MB,耗时 92 s → 4 s(1.5 s);深协程探针 11.3 s → 0.9 s(0.24 s),arena 227 MB → 3.4 MB;递增 `string.rep`
  探针从撞上 2 GiB 上限变为峰值 8.8 MB(9.2 MB),固定长度 `string.rep` 探针 4993 KB → 211 KB(389 KB)。剩下的耗时差距
  在拼接本身的拷贝和解释器调用开销上，不在 arena。P3 下 `Compact` 不缩，同样几个探针的容量在 16 MB 以内。

  验证:`internal/arena/coalesce_test.go` 覆盖向前、向后、双向合并，从桶中间摘块,bump 回退及其清零，以及随机分配 /
  释放序列下的模型检查(活块与空闲块不重叠、相邻空闲块都已合并、`freeBytes` 与链上一致),打开 `debugFreelist` 也通过;
  去掉清零或去掉向前合并，对应用例失败。依赖「释放后块留在 freelist」的旧 freelist 用例在块后垫一个小块。
  `internal/gc` 加一条收集后容量等于 `(live × 3) × 1.25` 的用例。regression 两个文件
  (`issue296_arena_fragmentation_test.go`、`issue297_host_allocation_gc_test.go`)在修复前都失败。探针在 P1、P3、P4 的
  不升层 / force-all / auto 七种配置下输出相同，打开 GC 压力模式也一样;宿主函数回调宿主函数的场景(`gsub` 带函数 /
  表替换、`sort` 带比较函数、`xpcall` 带宿主处理函数、`__index` 为宿主表等)在这些配置和压力模式下与 lua5.1 一致。
  宿主调用密集的循环(500 万次 `math.floor`)耗时不变。

  **同一轮另修的 `SetHostTriggeredCollect` 误回收(用户决定在本分支修)**:这个默认关闭的开关原来让 `AllocCharge`
  越过阈值就立刻收集，而多数分配助手先挂 sweep 链、再记账、之后才接根，新对象会在自己那次记账里被回收：开关打开后
  连建两万张表，有 6 个句柄指向别的表;开关打开后跑官方测试套，本分支修复前 gc / errors / literals / nextvar / pm /
  strings 六个文件失败,master 上除 gc 外的五个失败。现在 `AllocCharge` 只记账，会分配的公开 API 在返回前调 `Collector.HostSafepoint`(此时产生的对象都已 pin 或
  写进表里),开关打开时越过阈值才收集。`test/api/host_triggered_collect_test.go` 在 master 上失败、修复后通过;
  `TestOfficialSuiteHostTriggered` 在开关打开时跑整套官方测试。

## 2026-10-14：os.time 字段读取经过 __index（#299）

`internal/stdlib/tablelib.go` 的数值字段读取和 `getBoolField` 改用 `IndexWithMeta`，
传播处理函数错误，保留默认值、整数转换与时区算法。`test/language/ostime_index_test.go`
增加 17 个子用例；PUC Lua 5.1.5 逐项核对，修复前 16 个失败、已有字段对照通过。
机制见 [10 §9.1.1](./10-stdlib.md)，
过程记录见 [#299 复盘](../../../llmdoc/memory/reflections/2026-10-14-issue299-os-time-index.md)。

## 2026-11-10：参照实现的 `%` 在 x86-64 上固定为不融合，tarball 进 cache（#309）

nightly 从 2026-11-08 起每轮报几十到九十多条分歧（#309 到 #322，其中 #315 是分层 go-fuzz 报的）。原因在参照实现：
runner 镜像换成 ubuntu-26.04 后，在它上面编出来的官方 Lua 把 `a - floor(a/b)*b` 里的乘法和减法合成了一条 FMA 指令，
`%` 对一部分操作数的结果变了。望舒的代码没有变，这一轮也没有改它。同期另有五轮因为 `www.lua.org` 连接超时什么都没测
（#306、#307、#308、#312、#321）。

| 改动 | 位置 | 内容 |
|---|---|---|
| `lua5.1` 二进制固定编译方式 | `scripts/build-lua-oracle.sh`（新增） | 取包、`make posix`、安装；x86-64 上加 `-ffp-contract=off`；日志里记编译器版本、默认 `-march`、默认目标有没有 FMA |
| 内嵌参照实现固定 `%` | `internal/oracle/lua515.c` | x86-64 上重定义 `luai_nummod`，乘积先存进 `volatile double`；`_lua515/` 不动 |
| 参照实现不对时在安装步骤失败 | `scripts/check-oracle.sh` | x86-64 上验算三次 `84572069678023671808 % 89`，有一处不是 `0` 就失败；其他架构只打印 |
| 测试 | `internal/oracle/nummod_test.go`、`scripts/test-check-oracle.sh`（均新增） | 前者六个用例，`oracle-smoke` 和 `make fuzz-oracle` 用 `CGO_CFLAGS="-O2 -mfma"` 再跑一遍；后者六个用例，离线，挂进 `make test-scripts` |
| workflow | `nightly-diff-fuzz.yml`、`ci.yml`、`bench-acceptance.yml` | nightly 用新脚本装参照实现，tarball 存进 Actions cache（nightly 写，其余只读）；`ci.yml` 里 apt 装的包要过 `check-oracle.sh`，不过就用源码构建 |

验证（本机 x86-64，gcc 15.2）：

- 用 `-march=x86-64-v3` 编参照实现：经 `build-lua-oracle.sh` 编的通过 `check-oracle.sh`；不加 `-ffp-contract=off`
  编的得到 `-2944 -2944 -2944`，被拒绝。
- 11-09 两轮 nightly 日志里的 187 个分歧种子：对着融合的参照实现 187 个都分歧，对着固定后的 187 个都通过。
  #309、#313、#316、#318、#322 标题里的五个种子单独重放，结果相同。
- #315 的输入经 `FuzzOracleDiffTiered`（p4，`CGO_CFLAGS="-O2 -mfma"`）重放：有重定义时通过，去掉后失败。
- `nummod_test.go` 在 `-mfma` 下去掉重定义，六个用例全部失败。

**同一个 PR 里另修的一个测试期望值**：PR CI 的 `ubuntu-latest` 也已经是 26.04，`test (p1/p3/p4 / ubuntu-latest)`
三个 job 都在 `TestOSTimeIsDST_DefaultHourFallback` 的 `Africa/Windhoek` 用例上失败，master 上同样失败（上一次 master
的 CI 是 11-05，当时镜像还是 24.04）。原因是 Ubuntu 26.04 的 tzdata 包换了打包形式，这个时区哪一段算夏令时反过来了，
glibc 的结果也跟着变。望舒在两种 tzdata 上都与 glibc `mktime` 一致（各 14976 例，差异为 0），只是测试把其中一种的
结果写成了固定期望值。用例换成 `Asia/Amman`，产品代码没有改。细节见 [10 §9.1](./10-stdlib.md) 末尾的 2026-11-10 补记。

真实 runner 上的结果（PR #324 的 CI，ubuntu-26.04）：`build-lua-oracle.sh` 的日志显示镜像里 gcc 的默认 `-march` 是
`x86-64-v3`（镜像用的是 Ubuntu 的 `amd64v3` 包），这就是它默认融合的原因；apt 装的 `lua5.1` 在 `check-oracle.sh` 上得到
`-2944 -2944 -2944` 被拒绝，改用源码构建后通过；arm64 的 runner 上只打印结果（`-2944 -2944 -2944`），不判定。

只在 x86-64 上固定的原因、`-ffp-contract=off` 对参照实现其他代码的影响、镜像为什么默认融合，
见 [12 §4.9g](./12-testing-difftest.md)。arm64 上望舒自己的 `%` 是融合的，与 amd64 结果不同，记在
[#323](https://github.com/Liam0205/wangshu/issues/323)。过程记录见
[#309 复盘](../../../llmdoc/memory/reflections/2026-11-10-issue309-oracle-fp-contraction.md)。

## 2026-11-25：标准库删掉两个 5.1 没有的名字，`pairs` / `ipairs` 私有持有迭代器（#329）

nightly 的 go-fuzz（p1，`FuzzOracleDiff`）找到 `t={}table.unpack(t)`：官方 Lua 5.1 报
`attempt to call field 'unpack' (a nil value)`，望舒照常执行。在当前 master 上精确重放可以复现，是产品缺陷。

把望舒和 `lua5.1` 的全部全局名字、库字段各导出一份比对，望舒多出来的名字一共两个：

| 多出的名字 | 来历 | 连带的行为差异 |
|---|---|---|
| `table.unpack` | `OpenAll` 从 2026-06-11 起多注册的别名，与 [10 §4.5](./10-stdlib.md) 写的「不提供」相反 | 探测 `table.unpack` 的脚本走了 5.2 的分支 |
| `__ipairs_iter` | `ipairs` 的内部迭代器被放进全局表，`ipairs` 每次调用去全局表里查它 | 清空它 `ipairs` 就报错 |

`pairs` 用同样的办法查全局 `next`，所以还有两处差异：`next = nil` 之后 `pairs` 报错（官方照常遍历）；
`pairs({}) == next` 是 `true`（官方是 `false`）。

| 改动 | 位置 | 内容 |
|---|---|---|
| 删 `table.unpack` | `internal/stdlib/stdlib.go` `OpenAll` | 不再注册 |
| 迭代器私有化 | 同文件 `registerIterFactory` | `pairs` / `ipairs` 各自在注册时建好迭代器的宿主闭包，由工厂函数的 Go 闭包捕获，同时挂在工厂函数的 upvalue 上让 GC 保活；不再有 `__ipairs_iter`，`pairs` 不再读全局 `next` |
| fuzz 的 prelude | `internal/oracle/prelude.go` | 原来靠包装全局 `__ipairs_iter` 来拦 `luaL_checkint` 的未定义行为区间，改成包装 `ipairs`、发放同一个带检查的迭代器 |
| 行为测试 | `test/language/stdlib_names_test.go`（新增） | 27 个用例，期望值逐个在 lua5.1 5.1.5 上实际执行核对过 |
| 分层测试 | `test/difftest/tiered_stdlib_names_test.go`（新增） | 十段脚本在 P3 / P4 的升层代码里执行，与解释器、与 `lua5.1` 比对（带文件名的 `io.lines` 一段是已登记的差异，与记录的文本比对）；断言 `GibbousEntries() > 0`（arm64 的 P4 上有一段例外，见 10 §12.3） |
| 白盒探针 | `State.GibbousEntries()`（新增，testing-only） | 执行进入升层代码的次数；`PromotionCount()` 只说明编译过 |
| 名字集合比对 | `test/difftest/corners_test.go` `TestDiff_StdlibNames`（新增） | 对着真实的 `lua5.1` 双向比对；望舒多出的名字一律失败，缺少的逐个登记在 `stdlibAbsent`（合入时 37 条）；清单里还包含哪些名字是同一个函数对象 |
| 语料 | `test/fuzz/testdata/fuzz/FuzzOracleDiff/` | 加入 #329 的输入和七条回归语料；原来写着 `__ipairs_iter` 的两条改成经 `ipairs({})` 取迭代器 |

**对使用者的影响**（六项都是改成与官方 5.1 一致）：

- 调用 `table.unpack(...)` 的脚本会开始报错，改成 `unpack(...)` 即可（Lua 5.1 本来就只有后者）。
- 全局 `__ipairs_iter` 没有了。读过它的脚本或宿主代码改成 `ipairs({})` 的第一个返回值。
- 改写或清空全局 `next` 不再影响 `pairs`。以前靠替换 `next` 来改变 `pairs` 行为的脚本不再生效，要改就替换 `pairs` 本身。
  相应地，`pairs({}) == next` 现在是 `false`（`pairs` 返回的是它自己持有的迭代器）。
- `ipairs` 的迭代器接受数字字符串作控制值，以前这种调用会报错。
- `io.lines(nil)` 现在报 `FILE* expected, got nil`，以前返回默认输入的迭代器；不带参数的 `io.lines()` 不变。
  传入布尔值、表等既不是字符串也不是数字的值时，报错文字从 `io.lines with a filename is not supported` 变成
  `string expected, got …`；传入数字和传入字符串一样，仍然报 `io.lines with a filename is not supported`。
- `math.mod == math.fmod` 现在是 `true`，以前是 `false`（两个名字各有一个函数对象）。调用结果没有变化。

### 独立审查之后补的内容

合入前的独立审查没有发现阻塞问题，提出两条重要问题、三条小问题和两处存量差异，都在同一个 PR 里处理了。

| 审查意见 | 处理 |
|---|---|
| 行为测试里标着「热函数」的用例其实没有升层：直接调用全局 `ipairs` / `pairs` 的函数不会升到 P3 / P4，所以「三种构建一致」没有任何测试在执行 | 新增 `test/difftest/tiered_stdlib_names_test.go` 的 `TestTiered_StdlibNames`：三段确实会升层的脚本，分别在只用解释器、强制升层、自然升温三种方式下执行，要求彼此一致并与 `lua5.1` 一致，并断言 `PromotionCount() > 0`。原用例改了写法和注释，不再声称覆盖升层路径。（这个断言后来被第四轮审查指出不够：升了层不等于执行过，见下面第四轮的表） |
| 文档对 os / io 缺少的函数前后矛盾：`stdlibAbsent` 登记它们没有注册，而 README 写「os 全部提供」「`os.exit` 不真的退出进程」，设计文档多处写「做简化版」 | README 两个语言版本、[10](./10-stdlib.md) 的 §9.1 / §9.3 / §9.4 / §10.1 / §12.1 / §14 都按现状改了，新增 §9.5 说明 os 库只注册了五个函数；`exemptions` 里与 `stdlibAbsent` 矛盾的条目改掉。新增 `TestStdlibAbsentIsInREADME` 和 `TestStdlibAbsentReasonsResolve`，以后 README 或登记理由与实际不符会失败。这些函数要不要补记在 [#330](https://github.com/Liam0205/wangshu/issues/330) |
| 设计文档还有两处写 `pairs` 返回 `next` | 改成「返回的迭代器与 `next` 行为相同，但不是同一个函数对象」 |
| 一条新语料里有两个表达式在 fuzz 的 prelude 之下恒成立；prelude 里拦截 `ipairs` 迭代器非有限控制值的检查没有任何测试 | 语料删掉那两个表达式；新增 `internal/oracle/ipairs_guard_test.go` 的 `TestIpairsIteratorGuard` 和两条语料。写测试时还发现这个检查用固定形参接收参数，会把「没有传控制值」变成「传了 nil」，改成原样转发 |
| 新增的中文段落用了半角标点 | 改成全角 |
| 存量差异：`ipairs` 的迭代器不接受数字字符串作控制值（官方用 `luaL_checkint`，`ipairs({})(t, "1")` 从下标 1 继续，望舒报 `number expected, got string`） | 在这个 PR 里修了。另用 58 段脚本把所有接收数字参数的库函数逐个传入数字字符串与 `lua5.1` 比对，没有发现第二处 |
| 存量差异：`debug.traceback` 在 `FuzzOracleDiff` 里两侧输出不同（望舒在主块之下多一层 C 帧，与独立的 `lua5.1` 相同，与内嵌用法不同） | 需要先定以哪种用法为准，记在 [#331](https://github.com/Liam0205/wangshu/issues/331)，这一轮没有改 |

第二轮独立审查（全范围，另一位 reviewer）确认代码和测试没有问题，并用它自己的变异确认 `TestTiered_StdlibNames`
验证的确实是升层之后的路径（只改升层路径的 `TForLoop` 时，它在 P3、P4 下失败，而解释器上的行为测试照常通过；
这个结论只对走 `TForLoop` 的那两段成立，直接放在 `pcall` 下面的一段没有进入升层代码，见下面第四轮）。
它提出一条重要问题、四条小问题和三处存量差异：

| 审查意见 | 处理 |
|---|---|
| 同一组说法在别处的副本没有改完：[10](./10-stdlib.md) §12.1 新写的说明漏了 `Options.HideFileLoaders`；[12](./12-testing-difftest.md) 还写「`os.exit` 默认不真退」；`llmdoc/reference/embedding-contract.md` 还写「默认面对齐 gopher-lua」；`llmdoc/memory/doc-gaps.md` 里同一个缺口有三条互相矛盾的登记；[11](./11-embedding-arena-abi.md) 把 `Options.Libs` / `Exclude` 写成现有字段；10 §14 的 os 行写「os.execute 默认禁用」 | 六处都按现状改了；doc-gaps 的三条合并成一条。顺着同一个说法还改了 10 §4.7（package 系统没有注册）、§10.4、§15.2，并在 2026-06-11 评审决定的归档里补记「第 6 项没有照此实现」 |
| `TestStdlibAbsentIsInREADME` 对 `debug.debug` 不起作用：库名和函数名相同，行里本来就有 `debug` 这个词 | 函数与库同名时要求写出全名；README 相应写成 `debug.debug`。从 README 删掉它，测试现在会失败 |
| 新写的文字把范围总表叫成「§11」，实际是 §14（§11 是 coroutine 库） | 新写的三处改了；`corners_test.go` 和 `tablelib.go` 里原有的「10 §11」也一起改成 §14 |
| 「对使用者的影响」只写了 `table.unpack` 一项 | 补全为五项 |
| 改写的一条里全角、半角标点混用 | 统一成全角 |
| 存量差异：`io.lines(nil)` 官方报 `FILE* expected, got nil`，望舒返回迭代器 | 在这个 PR 里修了：`io.lines` 现在区分「没有参数」和「显式 nil」，既不是字符串也不是数字的参数先报 `string expected`，与 `liolib.c` 的 `io_lines` 一致。测试在 `test/api/io_handles_test.go` |
| 存量差异：10 §14 总表不完整（base 行缺 `getfenv` / `setfenv` / `newproxy`，debug 行只列了 12 个缺少函数里的 6 个） | 补全 |

第三轮独立审查（全范围，又一位 reviewer）没有找到完成条件 1、2 的反例，提出一条重要问题、三条小问题和四处存量差异：

| 审查意见 | 处理 |
|---|---|
| `io.lines` 的修复只有解释器上的测试，期望值是手写的；没有升层路径上的测试，也没有差分语料 | `TestTiered_StdlibNames` 加第四段脚本（把 `io.lines` 当泛型 for 的生成器，循环设了上限，因为旧行为返回迭代器会一直循环）；加一条 `FuzzOracleDiff` 语料。换回旧的 `io.lines` 两者都失败 |
| `TestStdlibAbsentIsInREADME` 有 4 个名字实际没有被检查：英文 README 原因栏里的普通单词 input、output 被当成了 `io.input` / `io.output`；debug 那一行为 `debug.getfenv` 写的缩写被当成了全局 `getfenv` / `setfenv` | 匹配规则改成只读「具体项」一栏、名字必须带反引号、库那一行的缩写不能代表同名的全局函数；规则本身由 `TestReadmeListsMatcher` 固定。对登记表里 35 个名字逐个从两个 README 里删掉再跑测试，每一个都会失败 |
| `f:setvbuf` 的说法不一致：README 把它归在「真实文件 IO」，登记表的理由是「标准流不带缓冲」；10 §10.1 和 §14 总表里没有它 | README 单列一行，10 号文档两处补上。官方对标准流调用它会成功，这一点也写明了 |
| `llmdoc/reference/embedding-contract.md` 句尾还写三层开关「留待宿主接入前完成」，与 doc-gaps 的「要不要做没有决定」相反 | 改成一致 |
| 存量差异：`math.mod == math.fmod` 官方是 `true`，望舒是 `false` | 在这个 PR 里修了：别名改成指向同一个函数对象，与 `string.gfind` 的做法相同。名字比对测试原来只比名字和类型，看不到这一点，现在清单里加了「哪些名字是同一个对象」 |
| 存量差异：10 号文档对 `table.getn` / `setn` 有三种说法，都与代码不符（文档说没有，实际有）；总表没有列 `table.foreach` / `foreachi`、`math.mod`、`string.gfind` | 都按现状改了。用一段临时脚本把 10 号文档的逐函数表格与实际注册的名字机械核对了一遍，改完之后不一致为 0。这些表格本身没有常驻检查，记在 [#332](https://github.com/Liam0205/wangshu/issues/332) |
| 存量差异：#331（主块之下的 C 帧）、`io.lines(文件名)` 的报错文本（属于 #330） | 不在这一轮修。reviewer 认为可以接受，并提醒 #331 的触发输入只有二十几个字节，nightly 随时可能撞到 |

第四轮独立审查（全范围，又一位 reviewer）仍然没有找到产品行为上的问题，提出两条重要问题和四条小问题，都与测试是否
有效有关：

| 审查意见 | 处理 |
|---|---|
| `TestTiered_StdlibNames` 四段脚本里有两段升了层却从来没有进入升层代码：内核直接放在 `pcall` 下面，而被宿主函数调用的 Lua 函数固定由解释器执行。`PromotionCount() > 0` 数的是被编译的 Proto 个数，拦不住这种情况。只改升层路径 `TForLoop` 的出错分支，测试照常通过。`math.mod` 一项没有分层用例 | 新增白盒探针 `State.GibbousEntries()`（Go 把控制权交给升层代码的次数），规则由 `test/tiering/gibbous_entries_test.go` 固定。分层测试改成：需要出错的内核经一个 Lua 包装函数调用（不能是尾调用），断言强制升层一格 `GibbousEntries() > 0`（自然升温一格只对 P3、P4 在自然升温下都会进入升层代码的脚本断言）、只用解释器的一格等于 0。补了两段脚本（`ipairs` 迭代器自己的参数错误、`math.mod` 与 `fmod` 的身份），现在共六段。只改升层路径的 `TForLoop` 或 `CALL` 报错，测试在 P3、P4 下失败，而解释器上的测试照常通过 |
| 上一轮新加的语料 `r329f_io_lines_args` 离一处已知差异只有一步变异：把 `{}` 换成 `00`，`io.lines` 就收到一个文件名，官方去打开文件，望舒报「不支持」。官方一侧还会真的打开宿主文件 | 差分 fuzz 的 prelude 给 `io.lines` 加了一层：参数是字符串或数字时两侧报同一条 harness 错误；没有参数、显式 `nil`、其他类型照常比对。`internal/oracle/io_lines_guard_test.go` 固定两个方向，另加一条语料。reviewer 点名的几种一步变异输入现在两侧一致 |
| 10 号文档还有两处写「危险函数受配置」「`os.getenv` 嵌入场景可禁用」 | 按现状改 |
| `tablelib.go` 里 `table.setn` 的注释引用了设计文档里已经不存在的说法 | 改掉 |
| README 说完整清单在 `exemptions`，实际逐个名字的清单是 `stdlibAbsent` | 两个语言版本都改了 |
| 文档把 `f:setvbuf` 和 `io.lines(文件名)` 的报错文本指到 #330，而 #330 里没有提到它们 | 在 #330 补了一条评论 |

reviewer 在跑 P4 全量测试时还撞到一次 `TestIssue177_StringLimitContextCanceled` 失败，重跑通过。在 master 的基线提交上
对比过：这个测试依赖一个 5 毫秒的定时器，默认并行度下 400 次里失败 5 次，`GOMAXPROCS=1` 时每次都失败，分支上的表现相同。
与这次改动无关，记在 [#334](https://github.com/Liam0205/wangshu/issues/334)，测试本身没有动。

用新探针扫了一遍现有的分层语料：`p4Corpus` 里有 12 个出错路径用例是同一种情况（升了层、从未进入原生码），`p3Corpus`
没有。把这 12 个临时改写成经包装函数、循环调用之后，内核确实在原生码里出错，结果与解释器、与 `lua5.1` 一致，所以没有
发现缺陷；语料本身的修改不在这一轮的范围里，记在 [#333](https://github.com/Liam0205/wangshu/issues/333)。

第五轮独立审查（全范围，又一位 reviewer）对五条完成条件都没有找到反例，没有阻塞问题和重要问题，提出三条小问题和几处
修改前后都存在的文档问题：

| 审查意见 | 处理 |
|---|---|
| 10 号文档 `file:setvbuf` 一行写「读 stdin 经过 State 自己的 `bufio.Reader`」，实际是进程内共享的一个（`internal/crescent/state.go` 的 `stdinShared`），同一篇文档的 §10.3 也是这么写的 | 改成「进程内共享」；`tablelib.go` 里 `readFormats` 的注释说的是同一件事，一并按代码改了 |
| 分层测试的注释说「尾调用不进入升层代码」，这只对 P3 成立，P4 的尾调用会进入 | 注释和 10 §12.3 都写明是 P3 |
| 代码注释和设计文档正文里有十几处在讲「以前是怎么错的」，与复盘和本文件重复 | 这些位置只留现在的行为和约束，经过只记在本文件和复盘里 |
| `debug.getinfo` 的字段说明不完整：文档写只填 `currentline` / `source` / `short_src` / `what` / `func`，实际还有 `linedefined`，参数是 Lua 函数时有 `lastlinedefined`，带选项 `L` 时有 `activelines`（修改前后都是这样） | README 两个语言版本、09 §13、10 §14、`exemptions` 的理由和 `tablelib.go` 的注释都按实测结果改了 |
| `file:flush()` 一行和 `fileFnFlush` 的注释还写「标准流无缓冲」，与上一轮改过的 `setvbuf` 一行不一致（读 stdin 是经过缓冲的）；`internal/stdlib` 的包注释还写 io / os / coroutine 留到以后做 | 都改成现状 |
| 差分 fuzz 的 prelude 只裁剪全局名字和库表字段，不裁剪文件句柄的元表，所以 `io.stdout:setvbuf(...)`、`io.stdout.seek`、句柄元表的 `__gc` 在两侧不同（修改前后都是这样，现有语料里没有 `io.stdout`） | 在 #330 补了一条评论，与 #331 属于同一类「nightly 撞到会报成缺陷」的存量差异 |

第六轮独立审查（全范围，又一位 reviewer）同样没有阻塞问题和重要问题，提出四条小问题，都在文字上：

| 审查意见 | 处理 |
|---|---|
| `GibbousEntries` 的说明把元方法一概说成由解释器执行，而 `__call` 的处理函数经 `CALL` 指令调用，会进入升层代码 | godoc 两处和指南 §2.2c 改成「`__index`、算术这类由宿主代码回调的元方法」，并写明 `__call` 是例外 |
| 上一轮改的 `debug.getinfo` 字段说明还不准：`lastlinedefined` 和 `activelines` 只在第一个参数是 Lua 函数时返回，按栈层级查询时没有；「像官方一样逐个字母校验」也不对，望舒接受 `>` 而官方报错 | 七处文档按实测结果改；行为上的差异（接受 `>`、按栈层级查询缺两个字段）修改前就有，记在 [#335](https://github.com/Liam0205/wangshu/issues/335) |
| 09 §13.3 的 debug 范围表把 `debug.setmetatable` / `getmetatable` 标成「必做」、`getupvalue` / `setupvalue` 标成「可选」，实际都没有注册；三处缺少函数的清单只列了 12 个里的 6 个 | 表改成「未注册」并补上 `getfenv` / `setfenv` / `debug.debug` 一行，三处清单补全。07 号文档里把 `debug.setmetatable` 当成入口的说法没有动，在 #332 补了评论 |
| 注释里还有五处在讲「以前是怎么错的」 | 删掉，另把本范围新增的注释和文档行逐行读了一遍 |

这一轮还指出两处修改前就有、与 #329 无关的行为：`table` 和 `math` 两个库表的 `pairs` 遍历顺序与官方不同
（[#336](https://github.com/Liam0205/wangshu/issues/336)），`ResetGlobalsToBaseline` 不恢复库表内部被脚本改过的字段
（[#337](https://github.com/Liam0205/wangshu/issues/337)）。

第七轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，三条小问题都在代码注释上：

| 审查意见 | 处理 |
|---|---|
| 分层测试里 `math.mod` 一段的注释说「P4 不升层按字段名调用 `math.mod` 和 `math.fmod` 的函数」，实测这样的函数在 P4 上会升层，不升层的只是其中一种带算术填充的写法 | 注释只留测试自己断言的事实：这种写法两层在强制升层下都升层；自然升温下 P4 在升层代码里执行，P3 不升层 |
| `debugFnGetInfo` 函数体里一行注释还写「`"u"` nups」，与同一个函数的 godoc（`nups` 不返回）矛盾 | 改成「`n` 和 `u` 被接受但不产生字段」 |
| `internal/stdlib` 的包注释说「os、io、debug 不完整」，漏了 base 和 string 里缺的名字 | 改成指向 `stdlibAbsent`，那里逐个列出缺少的名字 |

第八轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，只有一条小问题：`GibbousEntries` 的三处说明列举了
哪些调用不进入升层代码，读起来像完整的清单，却没有提协程（进入升层代码的入口都要求在主线程上）。三处都补上了主线程和
重入深度两个条件，并写明列出的情况只是例子，写测试时直接断言 `GibbousEntries()`。同一轮还指出 README 的「不提供」表
没有列「带文件名的 `io.lines`」（修改前就没有列），两个语言版本都补在「真实文件 IO」一行里；补完重做了 README 的
逐名字删除检查，35 个名字删掉任何一个测试都会失败。

第九轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都在文字上：10 §12.3 和 12 号文档说分层测试
断言「进入过升层代码」，没有写明自然升温那一格只对六段里的四段断言（已写明是哪两段、为什么）；`ioFnLines` 的函数头注释
还只说「不带文件名的 `io.lines`」（已改）。

第十轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都在文字上：

| 审查意见 | 处理 |
|---|---|
| `GibbousEntries` 的三处说明把「Lua 迭代器不进入升层代码」限定成「由解释器的 `TFORLOOP` 调用」，实际泛型 for 所在的函数升层之后也一样（升层代码的 `TForLoop` 同样经宿主回调的路径调用迭代器） | 三处改成不论循环由谁执行。实测：循环函数调用 10 次、进入升层代码 9 次，迭代器调用 40 次、进入 0 次 |
| `debug` 库 12 个未注册函数的原因，六处统一写成「需要解释器内部的钩子」，而 09 §13.3 的表对其中五个给的是别的原因 | 六处不再各写一遍原因，改成指向 09 §13.3 |

这一轮还指出一处修改前就有、与 #329 无关的缺陷：遍历过程中把当前字段赋成 `nil`（`for k in pairs(t) do t[k] = nil end`），
望舒报 `invalid key to 'next'`，官方正常遍历完。原因是删除时把哈希节点的键也清掉了。这是产品缺陷，单独记在
[#338](https://github.com/Liam0205/wangshu/issues/338)，不在这个分支里改。

第十一轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都出在 `debug` 库的文档上：

| 审查意见 | 处理 |
|---|---|
| 文档把 `func` 写成 `debug.getinfo` 总会返回的字段，按栈层级查到 C 帧（层级 0、`pcall` 这类宿主函数的帧、主块之下的 C 帧）时实际不返回 | `debug.getinfo` 的字段说明原来在七处各写一遍，每处都只写了一部分，连续三轮被指出不准。这次把各种查询形式逐个实测，做成一张按查询形式分的表放在 09 §13.4，其余六处只留不随形式变化的部分并指向这张表 |
| 六处说「各个函数的原因见 09 §13.3」，而那张表对 `getupvalue` / `setupvalue`、`getmetatable` / `setmetatable` 没有给出原因 | 这四个函数没有实现，也没有记录过「不做」的决定，表里照实写；六处的说法改成「说明见 09 §13.3」 |

实测时还发现两处 `debug.getinfo` 与官方不同、此前没有记录的行为（负的栈层级、第一个参数是协程），和「按栈层级查到 C 帧时没有
`func`」一起补进了 [#335](https://github.com/Liam0205/wangshu/issues/335)。

第十二轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，只有一条小问题：上一轮在 09 §13.4 新写的一段和
那张表用了半角标点。整段新写的中文改成全角；在旧行上原地改的仍然跟随所在行的写法。这一轮还指出
`debug.getinfo(1, ">S")` 会让官方实现段错误，在差分 fuzz 里表现为整个测试进程崩溃，补进了
[#335](https://github.com/Liam0205/wangshu/issues/335)。

第十三轮独立审查（全范围，又一位 reviewer）有一条阻塞问题和三条小问题：

| 审查意见 | 处理 |
|---|---|
| 阻塞：`TestTiered_StdlibNames` 的 `missing_table_unpack_error` 在 arm64 的 P4 上会失败，报「强制升层没有进入升层代码」。内核里有一条读不存在字段的 `GETTABLE`，P4 的原生翻译不接受；amd64 上它经 head-op replay 仍然升层，arm64 没有这条路径。CI 的两个 arm64 P4 任务会变红，#329 的输入在 arm64 的 P4 上也没有升层路径上的验证 | 这一段是否进入升层代码改成按构建区分的常量（`missingFieldCallRunsCompiled`，arm64 的 P4 为 false，那里只比对结果并断言进入次数为 0）。另加一段 `missing_table_unpack_upvalue_error`：同一个调用经 upvalue 取函数，P3 和两种架构的 P4 在强制升层下都进入升层代码（39 次）。现在共七段 |
| 10 号文档一行之内全角、半角标点混用 | 这一行在半角段落里，整行改回半角 |
| 10 号文档 `io.lines` 一行写「其他非字符串报 `string expected`」，数字其实和字符串一样当作文件名 | 改成「既不是字符串也不是数字的参数」。同样的说法在 `test/api/io_handles_test.go` 和分层测试的注释里各有一处，一起改了 |
| 10 号文档 `os.getenv` 一行写「现在宿主关不掉它」，说得过头（宿主可以在加载脚本之前把它置空，没有的是 `Options` 里的开关） | 改成「没有对应的开关」 |

前十二轮审查和每一轮的自查都只在 amd64 上执行，所以这条阻塞问题一直没有被发现。这一轮起用 `qemu-aarch64`（用户态模拟）
运行交叉编译成 linux/arm64 的测试程序：修改之前这一段确实失败（进入升层代码 0 次），修改之后 `test/difftest`、
`test/tiering`、`test/language`、`test/api` 四个包在 P3、P4 两种构建下通过。darwin/arm64 没有执行过，以 CI 为准。

核对这条时还发现一处修改前就有、与 #329 无关的 P4 缺陷：调用结果赋给两个以上局部变量的函数升层之后，报错里被调用者的
名字不对（`attempt to call upvalue 'u'` 变成 `attempt to call local 'a'`）。它是产品缺陷，单独记在
[#339](https://github.com/Liam0205/wangshu/issues/339)。新加的那一段内核带算术填充，在 P4 上走原生翻译，不经过出问题的路径。

第十四轮独立审查（全范围，又一位 reviewer，这一轮起 reviewer 也用 `qemu-aarch64` 执行 linux/arm64 的测试）没有阻塞问题和
重要问题，只有一条小问题：分层测试比对报错文本时把整个位置前缀都去掉了，行号没有参与比对，而注释给的理由（两侧 chunk 名
不同）只需要去掉 chunk 名。改成只去掉 chunk 名；出错的四段内核原来都写在一行里，行号恒为同一个值，一并拆成多行。
只改升层路径的两种变异（`raiseGibbous` 取下一条指令的行号、`TForLoop` 的出错分支取前面指令的行号）现在各让两段失败，
修改之前七段全部通过；解释器上的测试两种变异下都照常通过。这一轮还确认 #339 的报错行号也不对（`stdin:3:` 变成
`stdin:5:`），补进了那个 issue。

第十四轮的 reviewer 逐项复核第十三轮的发现时，指出 `io.lines` 那一条改得不完整：把数字算进「非字符串」的说法还剩两处
（差分 fuzz 的 prelude 里 `io.lines` 包装的注释，和上面「对使用者的影响」一段）。上一轮全仓查找时用的关键词太窄，
目录也没有包含 `internal/oracle`。这次把分支新增行里所有按类型描述 `io.lines` 参数的句子逐条看了一遍，两处都改了。
它还指出带 P4 标签跑 lint 得到的 72 条是 golangci-lint 默认上限截断后的数，关掉上限是 105 条，linux/arm64 上另有 74 条，
[#340](https://github.com/Liam0205/wangshu/issues/340) 的正文已更正。

第十五轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，有三条小问题：

| 审查意见 | 处理 |
|---|---|
| `TestStdlibAbsentIsInREADME` 读的两个 README 正好在 CI 的忽略路径里（`ci.yml` 的 `paths-ignore` 含 `**.md`），只改 README 的提交不会触发任何检查，不一致要到下一个改代码的提交才暴露 | 新增 `readme-check.yml`，只在两个 README 变化时触发，执行 `make check-readme`（不需要 `lua5.1`，几秒）。这个目标在测试失败时失败，在测试没有执行时也失败。把 README 里的一个名字改掉、把目标里的测试名改成不存在的名字，两种情况目标都失败 |
| #340 在仓库文档里没有登记，其余十个 issue 在 doc-gaps 里各有一条 | doc-gaps 补上 #340 |
| 10 号文档 `io.type(obj)` 一行全角、半角标点混用 | 这一行的后两格是整格新写的，相邻三行整行是全角，这一行第二格的半角括号改成全角。同一张表和 §12.3 里另有三处把报错文本、登记理由的字面写法放在「」里，其中的半角符号是字面内容，改成用反引号标出 |

第十六轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，只有一条小问题：上一轮在 `engineering.md` 新加的
「`check-readme` 目标」一条是整条新写的，却跟着相邻条目用了半角标点，改成全角。这一轮的变异结果里有一处值得补：把
`ipairs` 迭代器改成先检查表、再检查控制值，默认构建下没有测试失败，只有 P3 / P4 构建的分层测试能发现。行为测试原有的
两条用例各只有一个参数不对，分不出检查的先后。补了一条两个参数都不对的用例（官方报第 2 个参数），同样的变异现在在
默认构建下失败。这一轮的 reviewer 还用 Ubuntu 24.04 打包的 `lua5.1`（CI 的 arm64 任务安装的版本）重跑了名字比对，
结果与本机源码构建的相同。

第十七轮独立审查（全范围，又一位 reviewer）有一条重要问题和一条小问题：

| 审查意见 | 处理 |
|---|---|
| 重要：`io.lines` 带文件名的那个分支没有任何测试。把「数字也算文件名」的判断去掉，或者让带文件名的调用直接返回读标准输入的迭代器，全部测试照常通过。差分 fuzz 的 prelude 把这类调用在两侧都换成同一条 harness 错误，所以相关语料和 `TestIoLinesFilenameGuard` 验证的是 prelude，不是望舒的这个分支 | `test/api/io_handles_test.go` 加两个用例（字符串、数字）；`TestTiered_StdlibNames` 加一段 `io_lines_filename_error`，在升层的泛型 for 里走同一个分支。它的结果与官方不同（已登记的差异），所以不与 `lua5.1` 比对，改为三次执行互相比对并与记录的文本比对 |
| `exemptions` 里两条整条新写的理由用了半角标点 | 改成全角 |

这条重要问题说明前面各轮的变异都是按「想得到的错误」挑的，没有按分支逐个做。这一轮把分支对产品代码的全部改动列出来
（`ioFnLines` 的五个分支、工厂函数的两个检查和保活、迭代器的四个检查、`math.mod` 的发布、两个计数点），逐个分支做变异，
共 19 种，各在默认、P3、P4 三种构建下跑 `test/language`、`test/api`、`test/difftest`、`test/tiering`。除了审查指出的两种，
还有两种没有任何测试失败：工厂函数不检查「没有参数」，和 P4 尾调用入口不计数。另有四种在 P3 / P4 构建下靠的是不分构建的
测试，分层测试本身不失败。补的测试：

- 行为测试加 `pcall(pairs)`、`pcall(ipairs)` 两个用例（官方报 `table expected, got no value`）。
- `TestGibbousEntries` 的尾调用一格原来只记录、不断言，改成按构建断言（P3 不进入，P4 进入），常量 `tailCallEntersCompiled`。
- `TestTiered_StdlibNames` 加一段 `factories_called_from_compiled_code`，在升层函数里调用两个工厂函数本身。

补完之后 19 种变异在三种构建下都有测试失败，只有两处是按设计不失败的：没有升层的构建上计数恒为 0，P3 没有尾调用入口。

第十八轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都在 README 检查的覆盖范围上：

| 审查意见 | 处理 |
|---|---|
| `make check-readme` 只在 README 变化时执行。一个只改代码的提交把那个测试改名、或者改了这个目标，要到下一个只改 README 的提交才失败，而且算在与原因无关的提交头上；`readme-check.yml` 自己以后的修改也没有一次执行来验证 | 这个目标另外挂到 `make all` 和 `ci.yml` 的 `test-scripts` 任务上；`readme-check.yml` 的触发路径加上它自己 |
| README 的检查只有一个方向：以后补上一个现在缺少的函数，登记表里的条目会被要求删掉，README 里「不提供」的说法却没有测试约束 | 新增 `TestReadmeListsOnlyAbsentNames`：「不提供」表里列出的名字，望舒必须确实没有。因为行为不同而列出的七个已提供名字登记在 `readmeListsProvided`，登记过期也失败。在工作区的副本里做了八种变异（给 io 库加上 `type` 而 README 不改、README 多列一个已提供的函数、README 去掉登记过的名字、去掉一个缺少的名字、两个测试各自改名、包编译不过），`make check-readme` 每次都以非零退出 |

这一轮还发现一项与 #329 无关、此前没有登记的存量问题：`make test-trace`（trace 构建的全仓测试）在 master 上不能通过，
两个包共 16 个测试失败。CI 和 `make all` 都不执行这个目标。记在 [#341](https://github.com/Liam0205/wangshu/issues/341)。

第十八轮的 reviewer 复核第十七轮那次逐分支变异时，指出划分漏了一处：`ipairs` 迭代器里「给了第二个参数才去读控制值」
这个条件。给了表而控制值缺失或者是 nil 时，官方报 `number expected, got no value` / `got nil`；把这两种情况当成 0 的
变异在全部测试下通过。补了三处：

- 行为测试加三个用例：控制值缺失、是 nil、是布尔值。
- `TestTiered_StdlibNames` 的 `ipairs_iterator_argument_errors` 加两种：泛型 for 不写控制值（这时传给迭代器的是 nil）、
  控制值是布尔值。
- 差分 fuzz 的语料加一条 `r329h_ipairs_iter_no_control`。

手工列分支已经漏了两次，所以改用脚本对本分支改写的三个函数（`registerIterFactory`、`ipairsIter`、`ioFnLines`）做机械变异：
每个 `if` 强制为真、强制为假，`&&` / `||` 的每个操作数单独去掉，比较运算符取反，参数下标加一，报错文字改动，返回值个数改动，
共 54 种，每一种在默认、P3、P4 三种构建下各跑 `test/language`、`test/api`、`test/difftest`、`test/tiering`。53 种在三种构建下
都有测试失败。
剩下的一种是等价变异：`ipairsIter` 里 `st.RawGet` 之后的 `if e != nil`，`RawGet` 不会返回错误，这个分支执行不到，
这一行不是本分支写的，没有改。

第十九轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都是文字：

| 审查意见 | 处理 |
|---|---|
| `engineering.md` 有一处还写「读 Markdown 的测试目前只有一个」，同一份文档的另一处已经列了两个 | 改成指向 `make check-readme` 执行的那几个测试，不再写个数 |
| `table.setn` 的三处说明写成官方「就是一句 `luaL_error`」「直接报 `'setn' is obsolete`」。官方 `ltablib.c` 先检查第一个参数是表，再报这个错。实现一直是对的 | 函数头注释和 10 号文档的四处一起改成「先检查第一个参数是表，然后报错」 |

第二十轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，一条小问题：`ci.yml` 里说明 `check-readme` 那一步的注释
写的是 `readme-check.yml`「只在 README 变化时触发」，而那个工作流在自己变化时也触发。注释改了，`engineering.md` 里同一件事的
说法一并补全。

这一轮还发现两项与 #329 无关、此前没有登记的存量差异，都在 master 上复现过，差分 fuzz 都能直接看到：

- 表构造式以多值展开结尾（`{...}`、`{f()}`、`{1, f()}`），展开出来的值里有 nil 时，`#t` 和 `unpack(t)` 给出的个数
  可能与官方不同，`local args = {...}` 之后 `f(unpack(args))` 传出去的参数个数因此可能不对。记在
  [#342](https://github.com/Liam0205/wangshu/issues/342)。
- `io.stdout.close()` 不传句柄时报 `got no value`，官方报 `got nil`。记在
  [#343](https://github.com/Liam0205/wangshu/issues/343)。

第二十轮的 reviewer 复核第十九轮的 `table.setn` 一条时，把本分支新增的、提到官方 C 函数的注释和文档逐条对着源码读了一遍，
又找到一处同类的错误：`ipairs` 迭代器的两处注释写 `luaL_checkint` 经过 `lua_tonumber`，官方经过的是 `lua_tointeger`
（`luaL_checkinteger` 调用它，结果为 0 时再调 `lua_isnumber`）。结论「数字字符串是合法的控制值」没有错，函数名改了。
我随后把这些注释和文档句子带着文件名和行号列出来（Go 文件 40 多行，Markdown 十余行），对着 `lbaselib.c`、`liolib.c`、
`ltablib.c`、`lmathlib.c`、`lstrlib.c`、`lauxlib.c`、`lapi.c` 的对应函数逐条核对，没有找到第三处。

第二十一轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，一条小问题：分层测试里
`factories_called_from_compiled_code` 一段有 `viaIpairs`、`viaPairs` 两个内核，断言只要求进入升层代码的次数大于 0。
把其中一个内核改成不升层的写法，进入次数从 78 降到 39，这一段照常通过，那一半的覆盖就没有了。这一段拆成
`ipairs_called_from_compiled_code` 和 `pairs_called_from_compiled_code` 两段，各一个内核；同样的变异现在让对应的一段在
P3、P4 下失败。拆开后的十段在 amd64 和 linux/arm64（qemu）的 P3、P4 上通过。其余八段本来就各只有一个会进入升层代码的函数
（出错的五段里包装函数 `call` 也被编译了，但它只被 `pcall` 调用，不进入升层代码）。

第二十二轮独立审查（全范围，又一位 reviewer）在当时的提交上没有任何问题。审查期间我按第二十一轮 reviewer 的复核意见
改写了 #342 的说明，把这个提交并进第二十二轮的范围之后，reviewer 指出改写的文字有两处不对：

| 审查意见 | 处理 |
|---|---|
| 「最后一个值也是 nil 时两侧相同」不成立：传入 `1, 2, nil, 4, nil` 官方得 2、望舒得 4。望舒的结果有时比官方大；最后一个值不是 nil 时两侧也不一定不同 | 我写这句话的依据只有 `1, nil, nil` 一组输入。改成先量再写：把长度 1 到 8、每个位置是值或 nil 的 510 种序列全部经 `{...}` 和 `{0, ...}` 构造一遍，在官方和望舒三种构建上比对。`{...}` 的结果：含 nil 的 502 种里 281 种两侧不同，望舒偏小 273 种、偏大 8 种；最后一个值不是 nil 的 247 种，官方都等于总个数，其中 188 种两侧不同；最后一个值是 nil 的 255 种里 93 种不同；不含 nil 的 8 种都相同。`{0, ...}` 有 244 种不同。doc-gaps、这份记录里对应的一句和 #342 的正文都按实测重写 |
| 原因一句写成「中间的 nil 落进哈希段」。nil 不会存进表里，落进哈希段的是 nil 之后的值 | 改正 |

「写死个数的字面量不受影响」这一句原来也只看了两个字面量，这次用 16 个带 nil 的字面量（最长 120 个元素，跨过
`SETLIST` 每 50 个一批的边界）量过，两侧相同。

reviewer 同时说明，doc-gaps 里其余几个 issue 的说明它只读过、没有执行。我把本分支在 doc-gaps 里新增的十四条里能执行的
说法写成脚本，在官方和望舒上各执行了一遍，都与文字相符：#338（哈希键、小数键报错，数组部分的键不报错；官方测试套件里
对应的两段在截断行之后）、#339（两种情况都按 issue 里的脚本在 P4 强制升层下复现）、#343（`close` 不同，`flush` /
`write` / `read` / `lines` 相同）、#330（列出的名字都没有注册；`setvbuf` / `seek` / `__gc` 官方有、望舒没有；语料里没有
`io.stdout`）、#334（`GOMAXPROCS=1` 五次都失败）、#335（`>` 的两种形式、负层级、协程参数、各字段；`>S` 让官方实现
段错误）、#336（键集合相同，顺序不同）、#337（重置之后 `math.floor` 仍是 nil）、#331（独立解释器一侧的栈回溯末行）。
这一次没有重新执行的有四项，依据是前几轮的结果：#341 的 trace 构建（输出约 10 GB）、#340 的 lint 条数、
#333 的 12 个用例、#331 里参照实现内嵌用法一侧的输出。

第二十三轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题都是文字：

| 审查意见 | 处理 |
|---|---|
| 上面第二十一轮一段写「其余八段本来就各只有一个会升层的函数」。出错的五段里包装函数 `call` 也被编译了，强制升层下这五段的 `PromotionCount()` 是 2 | 我用临时测试打印了十段的升层数和进入次数，与 reviewer 的结果相同。那一句改成「各只有一个会进入升层代码的函数」并写明包装函数只被 `pcall` 调用；指南 §2.2c 里对应的判据也按这个说法写 |
| `engineering.md` §3.1 的 YAML 片段里整行新写的一条注释用了半角标点 | 改成全角 |

这一轮还指出一项修改前就有的文档问题：`engineering.md` §1 的 Makefile 片段与真实的 Makefile 不一致（`all:` 的依赖、目标清单、
「七件套」的个数）。本分支只在两边的 `all:` 里各加了 `check-readme`。记在
[#344](https://github.com/Liam0205/wangshu/issues/344)。

第二十四轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，三条小问题是同一种情况：本分支改了一处，
说同一件事的另一处没有跟着改。

| 审查意见 | 处理 |
|---|---|
| 10 §8.6 写「`mathExtraFns` 里 `fmod` 与 `mod` 也指向同一个实现」。`mod` 已经不在那张表里，改由 `OpenAll` 设成 `fmod` 的闭包 | 改成指向 `OpenAll`。本分支从注册表里删掉的条目（`pairs`、`ipairs`、`mod`）和删掉的函数（`baseFnPairs`、`baseFnIpairs`）在文档和注释里的引用都查了一遍，没有别的残留 |
| `internal/stdlib/baseenv.go` 的文件头注释还把范围总表写成「10 §11」。同一种引用本分支在另外两个文件里改成了 §14，这里漏了 | 改成 §14。接着把 Go 文件里所有「10 §N」的引用用脚本对着 10 号文档的章节标题核对了一遍，又找到三个文件里四处指错了节（模式匹配写成 §7，应为 §6；string 库写成 §7-§8，应为 §5-§6；宿主函数调用约定写成 §3，应为 §1）。10 号文档的章节编号从第一版起没有变过，这几处是写下时就错的，一并改了。本分支新增的 Markdown 行里 71 处章节引用也核对过，都存在 |
| 两个 README 列举 `make all` 的内容时没有 `check-readme` | 补上，同时补上修改前就漏列的 `test-scripts`，现在与 Makefile 的 `all:` 逐项相同 |

reviewer 另外列了三处修改前就过期、本分支没有碰的文字：`test/difftest/doc.go` 还写着「Currently a placeholder」；
`docs/design/architecture.md` 的目录树列的工作流（`nightly-benchmark`、`release`）与 `.github/workflows/` 里实际的文件不符；
`docs/design/p3-wasm-tier/08-testing-strategy.md` 引用的 `all:` 一行是旧的。它们与 #344 是同一类问题，补在那个 issue 的评论里。

第二十五轮独立审查（全范围，又一位 reviewer）没有阻塞问题和重要问题，两条小问题：

| 审查意见 | 处理 |
|---|---|
| README 反方向的检查看不到 `debug` 这个名字。`debug.debug` 在登记表里，全局名 `debug` 因此被当成可能是库函数的缩写；而含有带反引号的 `debug` 的格子一定被算作「提到了 debug 库」，于是每个格子都被跳过。在「不提供」表里加一行把整个 debug 库写成不提供，三个测试都通过。望舒提供 114 个名字，reviewer 把其中 106 个逐个加进表里（没有试的 8 个是登记过、本来就允许出现的 7 个，和 README 里没有对应写法的字符串元表一项），只有这一个不失败 | 匹配规则加一条：库自己的名字不受这个限制（带反引号的 `debug` 不会是 `debug.debug` 的缩写，那条规则本来就有）。两个 README 的 debug 一行原来给库名加了反引号，按新规则它就成了「列出了全局 `debug`」，所以去掉那一处反引号。`TestReadmeListsMatcher` 加两个用例。我重做了两个方向的逐名字检查：114 个已提供的名字逐个加进表里，都能被看到；35 个缺少的名字，在列出它的那一行里去掉对应的词，都判为未列出。实际在两个 README 里加一行「整个 debug 库不提供」，`make check-readme` 失败 |
| 指南新增 §2.2c 之后，同一份指南里另外几处仍把 `PromotionCount` 当作「路径被执行过」的证据，速查一节也没有条目指向 §2.2c | 指南里提到 `PromotionCount` 的位置逐个读了一遍，五处对齐到 §2.2c 的结论（它是编译侧的量），速查一节加一条。指南之外提到它的文档也查了（README 两处、另外三份指南、12 号文档、P4 的测试策略文档和进度记录）：它们或者只把它说成「已升层的 Proto 数」，或者把它与执行侧的计数器（`NativeRunCount`、各分支的命中计数）一起断言，没有哪一处单独拿它当「升层代码执行过」的证据，没有改 |

这一轮还发现一项与 #329 无关、此前没有登记的存量差异：`collectgarbage("setpause")` 和 `("setstepmul")` 固定返回 0，官方返回设置之前的
值，而设计文档把 `setpause` 列为完整提供。记在 [#345](https://github.com/Liam0205/wangshu/issues/345)。

第二十五轮的 reviewer 复核第二十四轮改节号的那一条时，顺带指出 `internal/crescent/host.go` 文件头注释里写的 `HostFn` 签名带一个
`*thread` 参数，同文件里实际的类型没有。这一行是修改前就不对的；本分支改过同一段注释里的节号，所以把签名也改成与类型一致。

验证：`make all` 与 `make fuzz-oracle` 通过。把 `internal/stdlib` 的 `stdlib.go` 和 `tablelib.go` 一起换回修复前的版本：
行为测试 10 个用例失败，`test/api` 的 `io.lines` 用例 4 个失败，`TestTiered_StdlibNames` 在 P3、P4 两种构建下十段脚本里
六段失败（剩下的四段修复前后结果相同：迭代器对坏参数的报错、带文件名的 `io.lines`、从升层代码里调用两个工厂函数各一段，它们的作用是
在升层路径上执行这几条路径），名字比对报出两个多余
名字和一组缺少的别名，README 反方向的检查失败（README 写着不提供的 `table.unpack` 又有了），#329 的输入和四条回归语料失败。名字比对测试另做了两种变异（删一条登记、加一条过期登记），都会
失败。去掉 prelude 里的检查，`TestIpairsIteratorGuard` 报 8 处、`TestIoLinesFilenameGuard` 报 5 处；`exemptions` 改一个
条目名，`TestStdlibAbsentReasonsResolve` 失败；README 的逐名字删除见上面第三轮的表。

机制见 [10 §4.4 / §4.5 / §9.5 / §12.3](./10-stdlib.md)，过程记录见
[#329 复盘](../../../llmdoc/memory/reflections/2026-11-25-issue329-stdlib-extra-names.md)。

## 2026-11-27：文件句柄的 `close` 不带参数时报 `got nil`（#343）

`io.stdout.close()` 官方报 `bad argument #1 to 'close' (FILE* expected, got nil)`，望舒报 `got no value`。#329 的独立审查发现的，
修改前三种构建相同，只影响报错文字。

官方的句柄方法 `close` 就是 `liolib.c` 的 `io_close`：没有参数时先 `lua_rawgeti(L, LUA_ENVIRONINDEX, IO_OUTPUT)`，再检查第一个参数是
不是文件。句柄方法是在 `luaopen_io` 换上私有环境之前注册的（`createmeta` 在 `lua_replace(L, LUA_ENVIRONINDEX)` 之前），环境是全局表
（官方里实测：`rawset(_G, 2, io.open("/dev/null"))` 之后 `io.stdout.close()` 返回 true，那个文件变成 `closed file`；`getfenv` 对任何 C 函数
都返回全局表，不能用来判断），`IO_OUTPUT` 是 2，
所以压进去的是全局表的原始字段 `[2]`：通常是 nil，报 `got nil`；脚本往 `_G[2]` 放过值时按那个值检查（数字报 `got number`，标准流则返回
`(nil, "cannot close standard file")`）。`fileFnClose` 在没有参数时读全局表的 `[2]`（不经过元方法）再检查。
`flush`、`read`、`write`、`lines` 在官方实现里没有这一步，不带参数时两侧都报 `got no value`，没有改。

把三个标准流的七个方法在「不带参数、nil、数字、表」四种情况下的报错与 `lua5.1` 逐行比过，除 `close` 这一处以外，不同的只有望舒
没有提供的 `seek`、`setvbuf` 和元表的 `__gc`（都是已经登记的豁免）。

测试：`test/api` 的 `TestIOHandles_MatchPUC` 加 16 个用例（三个标准流、按名字调用、`_G[2]` 是数字 / 表 / 标准流 / 只能经 `__index` 取到、
显式 nil、数字、多余参数，以及另外四个方法不带参数时的对照）；差分 fuzz 语料 `r343_file_close_no_handle` 和 `r343_file_close_reads_globals_2`；`test/difftest` 的探测
`corner_io_close_without_handle_reads_globals_2`；`TestTiered_StdlibNames` 加一段 `file_close_without_handle`，在 P3 / P4 的升层代码里
调用。只撤掉 `fileFnClose` 的改动，这四处都失败。

## 2026-11-27：`collectgarbage("setpause")` / `("setstepmul")` 返回设置之前的值（#345）

两个选项固定返回 0，官方返回设置之前的值（默认都是 200）。[10 §4.6](./10-stdlib.md) 一直把 `setpause` 写成「设 GCPAUSE，返回旧值」、
把 `setstepmul` 写成「存值但不生效，返回旧值」，实现没有按它做。#329 的独立审查发现的。

| 改动 | 位置 | 说明 |
|---|---|---|
| `setpause` 设置回收器的 pause 比例并返回旧值 | `baseenv.go`、`gc/collector.go::SetPause` | 新值在下一次回收结束、计算下次触发阈值时生效，与官方的 `setthreshold` 时机相同 |
| `setstepmul` 存值并返回旧值 | `gc/collector.go::SetStepMul` | 回收器不是增量的，这个值不参与任何计算 |
| 第二个参数按 `luaL_optint(L, 2, 0)` 转成 int | `baseenv.go` | 之前只检查它是不是数字，没有用它的值 |
| 阈值的计算改用饱和算术 | `gc/collector.go::pausedBytes` | 比例现在来自脚本：极大的比例不能让乘法回绕成一个很小的阈值；负数按官方的效果处理成「不再自动回收」 |

**比例的含义与官方不同，登记为差异**：望舒拿 `live × 比例 / 100` 与上次回收以来新分配的字节数比较，官方拿它与总字节数比较，望舒的
比例 `p` 大约相当于官方的 `p + 100`。这是回收器一直以来的做法，06 §8.3 原来写的「共 2*live 触发」与代码
不符，这次改成了代码的实际行为。`setpause` 在 10 §4.6 里标成 △，登记进 README 的差异表和 `exemptions`，`TestDiff_GCPauseMeaning` 固定
两边各自的结果，`corner_gc_setpause_ratios_in_between` 在两边结果相同的中间取值上比较。要不要改成官方的口径、池化复用时要不要恢复
回收器的设置，记在 [#353](https://github.com/Liam0205/wangshu/issues/353)。

选项和第二个参数都不合法时先报选项（`collectgarbage("bogus", "x")` 报 `invalid option 'bogus'`），与官方 `luaL_checkoption` 在前、
`luaL_optint` 在后的顺序相同；之前先报第二个参数。第二个参数超出 64 位整数范围时官方的结果是 C 的未定义行为、随平台变化，望舒固定
采用 x86-64 的结果，登记在 README 的「C 未定义行为」一行和 10 §4.6。

`step` 没有改：仍然做一次完整回收并返回 `true`，官方返回的是这一步有没有结束一轮回收。这是登记过的差异（README「增量 GC」一行、
`exemptions`），两处的文字从「只返回占位值」改成了现在的实际行为。

测试：`test/difftest` 的 `cornerProbes` 加 11 条 `corner_gc_*`，直接与 `lua5.1` 比较（差分 fuzz 的 prelude 把 `collectgarbage` 换成了桩，
看不到它）：返回旧值（两条）、不带值、各种数值转换（两条，其中一条是超出 int32、仍在 int64 之内的数）、参数不是数字时的报错、选项和第二个参数都不合法时先报哪一个、设置的比例在回收之后
仍然读得到、其余选项仍返回 0，一条验证比例确实生效的（比例为 0 时只被弱表引用的对象在分配过程中被回收，比例为最大值时没有被回收），
以及一条在两边结果相同的中间取值上比较的。`TestDiff_GCPauseMeaning` 固定两边在比例含义上的不同。`internal/gc` 的 `TestSetPauseDrivesTheThreshold` 直接断言阈值，`TestCollect_CompactFollowsThePauseRatio` 断言回收之后保留的
arena 大小跟着比例变。`TestTiered_StdlibNames` 加一段
`collectgarbage_set_returns_previous`，在 P3 / P4 的升层代码里调用。

## 2026-11-27：删除的键留在哈希节点里，遍历过程中可以清空字段（#338）

`for k in pairs(t) do t[k] = nil end` 报 `invalid key to 'next'`，官方正常遍历完；只有落在数组部分的键不受影响。#329 的独立审查
发现的，在 master 上三种构建相同。手册对 `next` 的说明明确允许遍历过程中清空已有字段。

原因是 `rawSet` 删除时把哈希节点的键也清成了 Nil，`rawNext` 按键找不到它所在的节点。官方 `luaH_set` 只把值置成 nil，键留在节点里。

| 改动 | 位置 | 说明 |
|---|---|---|
| 删除只清值，键和链接留在节点里 | `rawtable.go::rawSet` | 节点有三种状态：空闲、有值、已删除，见 [01 §5.2](./01-value-object-model.md) |
| 同一个键再写入时回到原节点 | `rawSet` | 查找时按键命中已删除的节点，值写回原处 |
| 主位置上已删除的节点可以被新键接管，保留链接 | `rawtable.go::insertNewKey` | 对应官方 `newkey` 的 `ttisnil(gval(mp))`；节点可能在别的冲突链中间，所以 `next` 不动 |
| 找空闲节点时跳过已删除的节点 | `rawtable.go::findFreeNode` | 判断条件没有变（键为 Nil 才算空闲），变的是已删除的节点现在有键 |
| 已删除的节点没有 IC 位置 | `ic.go::rawGetWithLoc` | 返回 `locNone`，IC 不会回填到没有值的节点上 |
| 已删除节点里的键不让对象存活，赋 nil 留下的字符串除外 | `gc/mark.go::scanTable`、`object.NodeClearedByCollector` | 对应官方 `traversetable` 的 `removeentry` |
| 对象已死的键在 sweep 之前换成 `object.DeadKey` | `gc/sweep.go::clearDeadKeys`、`clearWeakTables` | 强表登记在 `deadKeyList`；节点仍然是已删除状态，见 [06 §8.4](./06-memory-gc.md) |
| 弱表清项只清值，键保留 | `gc/sweep.go::clearWeakTables` | 遍历弱表时回收清掉了当前条目，遍历可以继续 |
| `table.foreach` 和公开 API 的 `Table.ForEach` 在回调期间固定当前的键和值 | `stdlib/tablelib.go`、`table.go` | 回调清掉条目、丢掉键再回收时，下一步仍然要从这个键继续；官方的 `lua_next` 把键和值都留在 C 栈上，所以回调里发生回收时弱值表的当前条目不会被清掉（`table_foreach_keeps_the_current_value`） |

**gen 约定的变化**（完整的表在 [05 §6.5](./05-interpreter-loop.md) 和
[design-claims-vs-codebase-physics](../../../llmdoc/guides/design-claims-vs-codebase-physics.md) §2.1）：

- 删除仍然 `BumpGen`，每次「有值 → 已删除」一次；对已删除的键再赋 nil 不 bump。
- 新键接管已删除的节点时 `BumpGen`。P3 的 `emitSetGlobal` 内联写 nil，不经过 `rawSet`，所以节点换键的这一刻是读方快照唯一的失效点。
- 回收器替换键、清弱表条目时 `BumpGen`，每张表一次。

**脚本能观察到的行为变化**：

1. 遍历过程中把字段赋成 nil 不再报错（哈希部分的键；`pairs`、`next`、`table.foreach` 都是）。
2. `next(t, k)` 接受一个已经从表里删掉、但节点还在的键，从它的位置继续；从来不在表里、也不落在数组部分范围内的键仍然报 `invalid key to 'next'`（落在数组部分范围内的整数键两边都
   一直不报错，与表里有没有这个键无关）。
   键是字符串时有一种情况与官方不同，见下面「与官方不同、有意保留」。
3. 删除之后再插入新键的遍历顺序变了：已删除的节点不再被任意新键占用。顺序本身与官方仍然不同（[#349](https://github.com/Liam0205/wangshu/issues/349)）。
   rehash 的时机也跟着变了（已删除的节点占着位置，空闲节点用完得更早或更晚），所以数组部分在哪一步扩大也变了：有空洞的表的 `#t`、
   以及对落在数组部分范围内的整数键调用 `next` 的结果，在一部分脚本上与修改前不同。这两项与官方不同是修改前就有的（数组部分的
   大小取决于布局，#349），这次改动只改变了哪些脚本会碰到。
4. 遍历弱表时发生回收、当前条目被清掉，遍历可以继续。`table.foreach` 的回调执行期间，当前条目的值由 `foreach` 自己持有，回调里发生回收
   也不会清掉弱值表的这一条，与官方相同（修改前会被清掉）。
5. 用 `t[k] = nil` 删掉的字符串键会多存活到它的节点被接管或者所在的表 rehash；原地清空之后闲置的表不释放它放过的字符串键（见下面
   「与官方不同、有意保留」）。弱表里值被回收器清掉的条目不这样：它的字符串键不被保活，下一轮回收时就可以释放。两种节点靠节点第三个字的
   第 32 位区分。
6. 删除一个键之后又有键写入，`next(t, 已删除的键)` 报不报错取决于那个节点有没有被接管或者被 rehash 丢掉。两边可能一个报错、一个继续，
   两个方向都有，原因有五个：哈希部分的布局与官方不同（[#349](https://github.com/Liam0205/wangshu/issues/349)）；官方每次回收都把
   已删除的键里可回收的那些（数字和布尔值不算；脚本删掉的键在键和值都弱的表里也不算，官方在标记阶段整张跳过这种表；回收器清掉的弱表条目算，官方清值的同时就把键标成 dead key，三种弱表模式都一样）标成 dead key，之后同一个键写回去按新键插入、可能引起 rehash，望舒里只要键的对象还活着就写回原节点；官方给不存在的键赋 nil、或者赋值被
   `__newindex` 接走时也会给键建一个节点（占掉空闲节点、可能引起 rehash），望舒不建；对象作键时按地址取哈希，地址两边不同；
   官方回收之后按地址认已删除的键，从来没有进过表的新对象正好分配在已回收的键的地址上时也被接受（新字符串也一样，内容与原来的键不同时还要正好落在同一条冲突链上），望舒一律报错。
   修改前望舒在这种情况下一律报错。
   第四个原因在望舒内部也起作用：对象的地址取决于之前分配和回收过什么，所以放过对象键的表，同一段脚本在不同的回收时机下
   结果可能不同（40 张表各删一个字符串键、再各插入两个新表作键：`TestNextOnRemovedKey_ObjectKeysInsertedAfterwards` 把这段脚本在普通回收和
   每个安全点都回收两种方式下各执行一遍并记录结果，40 个结果里有 3 个不同）。
   对象键不必在删除之后插入：它占哪个节点决定了之后插入的字符串键找到哪些空闲节点、什么时候 rehash，所以对象键在删除之前插入、
   之后只插入字符串键时结果同样随回收时机变化，对象键插入之后又删掉也一样，它的节点还在原处
   （`TestNextOnRemovedKey_ObjectKeyInsertedBeforehand`：60 张表，两种写法分别有 6 个和 8 个结果不同；把对象键换成字符串之后两次结果相同，这一项有断言）。
   含对象键的表的遍历顺序修改前就随回收时机变化；`next(t, 已删除的键)` 修改前一律报错，现在跟着布局变。
   回收器清掉过条目的表还有一种随回收时机变化的情况，与对象键无关：被清掉的条目也成了已删除的节点，之后插入的键是接管这样的节点、
   用掉空闲节点还是引起 rehash，取决于插入之前回收有没有发生，键全是字符串时也一样。官方同样如此，不是两边的差异；
   `TestDiff_InsertionsAfterClearedEntries` 固定同一段脚本加不加一次回收的两种结果（两边都是不加得 `false`、加了得 `true`）。
   这样的表后来变成强表也一样：被清掉的条目的节点带着回收器的标记，下一次回收不保活它的字符串键。同一个测试的第二组脚本先让回收器
   清掉七个条目、再 `setmetatable(t, nil)`、删掉一个键、把那七个键写回去：望舒不加回收得 `true`、加了得 `false`，官方两种都是 `false`
   （官方清条目时就把键标成了 dead key，属于第二个原因）。
   第五个原因修改前就有，修改前后望舒的结果相同（30 轮、每轮 200 个新表，官方接受 29 到 30 个，望舒是 0）。
   第三个原因本身修改前就有（`t.x = nil` 之后 `next(t, "x")`，官方成功、望舒报错）；修改前它引起 rehash 的那一半看不出来，因为那时
   望舒对已删除的键总是报错，现在能看出来了。

**测试**：

- `internal/crescent`：`TestRawTable_DeleteKeepsKeyAndNode`、`TestRawTable_DeadNodeTakeoverBumpsGen`、
  `TestRawTable_DeadNodeIsNotAFreeNode`、`TestRawTable_TakeoverKeepsChain`、`TestRawTable_RehashDropsDeadNodes`、
  `TestRawNext_ContinuesFromDeletedKey`，回收器一侧的 `TestDeadKey_*` 和 `TestWeak_*`，以及随机模型比对
  `TestRawTable_ModelCheck`（40 个种子，每个 3000 步，每一步与 Go map 比较并检查哈希链的结构）。
- `test/difftest`：`TestDiff_ClearWhileTraversing`，18 段结果与遍历顺序无关的脚本，不经过 prelude，直接与 `lua5.1` 比较，在普通回收
  和每个安全点都回收两种方式下各执行一遍；`nextvar.lua` 的「erasing values」一段原样收在里面。`TestTiered_ClearWhileTraversing`，6 段
  脚本在 P3 / P4 下按「解释器预热、再强制升层」执行，断言进入了升层代码。`TestDiff_NextFromCollectedStringKey` 固定上面第 2 条里与官方
  不同的那一种情况（见下）。`TestDiff_NextFromKeysOfClearedEntries`、`TestRemovedStringKeysOfWeakTables` 固定弱表上两种已删除节点
  各自的结果，`TestDiff_InsertionsAfterClearedEntries` 固定「回收器清掉过条目的表里再插入新键，结果随回收时机变化」（弱表上两边相同；
  变成强表之后望舒仍随回收变化），`TestDiff_NextFromRuntimeHeldKeysOfClearedEntries`、`TestDiff_NextFromDebugNamesOfClearedEntries` 固定键是官方另有引用的字符串
  （库表和注册表里的名字、函数原型里的源名和局部变量名）时两边各自的结果，`TestDiff_NextFromKeysHeldByWeakTables` 固定键是另一张弱表引用着的字符串时两边相同，`TestDiff_NextFromConstantsOfDroppedChunks` 固定键是已经丢掉的
  代码块的字符串常量（望舒一直让它存活，[#359](https://github.com/Liam0205/wangshu/issues/359)）时望舒一侧的结果，
  `TestDiff_NextFromKeysRemovedFromAnotherTable` 固定键在别的表里被赋 nil 删过（望舒由那张表的节点保活）时望舒一侧的结果。
- `test/api`：`TestTableForEach_ClearingEntries`；`TestTableForeach_PanicInCallbackReleasesTheValue`（`table.foreach` 的回调里 arena 用尽，
  之后同一个 State 上弱值表的那一条照常被清掉）。

变异验证：33 处改动逐个撤掉或改坏，每一处都有测试失败（最后两处是 `table.foreach` 固定当前的值，撤掉之后 `table_foreach_keeps_the_current_value` 失败；
以及这个固定由 `defer` 释放，改回调用之后才释放时 `TestTableForeach_PanicInCallbackReleasesTheValue` 失败）。其中「接管时不 bump」由单元测试和 P3 下的
`deleted_global_node_taken_over` 发现（P4 下没有分层用例能看到它：P4 的内联路径都不写入 nil，删除总是经过表操作、在删除时 bump）；
「删除时不 bump」只由单元测试发现（现在没有哪个内联路径的正确性依赖这一次 bump，见下面 P4 模板一段）；P4 模板「不内联写入 nil」
这一项只由模板的字节布局测试发现（去掉它之后槽位变成 nil，下一次赋值照样退回宿主，行为上没有差别）。把同一份 `TestDiff_ClearWhileTraversing` 放到修改前的 master 上，
18 段里 14 段失败（剩下的 4 段修改前后结果相同：数组部分的键、被删除的键不让对象存活、删除之后隔着回收再写回、弱值缓存释放字符串键）。

**与官方不同、有意保留**：

- 赋 nil 留下的已删除节点让字符串键存活。`t[k] = nil`、回收、再用重新拼出来的同内容字符串调用 `next(t, k)`，望舒从原位置继续；官方的节点不让这样的键
  存活，它没有别的引用时会被回收，回收之后只按对象地址认它，新字符串没有正好分配到原地址上就报 `invalid key to 'next'`。没有发生回收、
  这个字符串另有引用（函数里的常量、别的表里还有值的条目的键）、或者它是官方永远不回收的字符串（保留字、`ltm.c` 列的元方法名、`"not enough memory"`）时两边相同，
  最后一种由 `TestDiff_NextFromRemovedFixedKeys` 固定。官方的结果
  取决于回收有没有在中间发生；望舒里回收本身不改变这个键能不能找回节点（节点被后来插入的键接管或者 rehash 时除外，见第 6 条）。代价是内存：被删除的字符串键要等节点被接管或者表 rehash 才能回收，原地清空之后闲置的表会一直
  占着它们（10 万个约 105 字节的键，清空并回收之后官方剩 5402KB，望舒仍是 15584KB）。这个取舍要不要保留记在
  [#352](https://github.com/Liam0205/wangshu/issues/352)。`TestDiff_NextFromCollectedStringKey` 固定望舒一侧的结果。
  回收器清掉的弱表条目不保活（上面第 5 条），所以这个代价不落在弱值缓存上；这种条目上剩下的差别是官方按地址认已回收的键，
  `TestDiff_NextFromKeysOfClearedEntries` 固定望舒一侧的结果。键是官方永远不回收的字符串（保留字、`ltm.c` 列的元方法名、`"not enough memory"`）时，官方的 `next` 总是成功，
  望舒里这个字符串没有别的引用时报错（`__index` 这样另有引用的两边都成功），这一种修改前就有，`TestDiff_NextFromFixedKeysOfClearedEntries` 固定两边各自的结果。
  更一般地，一个字符串在两边是否另有引用不一定相同，被清掉的条目上 `next` 的结果随之不同，两个方向都有：官方的库表、`package` 表、注册表
  和函数原型的调试信息（源名、局部变量名、upvalue 名）引用着望舒没有引用的字符串，这时官方成功、望舒报错；望舒让加载过的每个代码块的字符串常量
  一直存活（[#359](https://github.com/Liam0205/wangshu/issues/359)），别的表里赋 nil 删掉的键也由那张表的节点保活（本条开头的保活对每张表都生效，
  官方的已删除节点不算引用），这两种情况望舒成功。
- 上面第 6 条。`TestDiff_NextOnRemovedKeyAfterStores` 固定十段脚本两边各自的结果：前三段的原因是布局，#349 解决之后应当变成两边
  相同；第四段的原因是回收，它与上一条是同一个取舍（回收本身不改变已删除的键能不能找回节点），第五段是同一段脚本换成键和值都弱的表，
  官方在这种表上不把脚本删掉的键标成 dead key，键另有引用时（脚本用一张表存着这些键）两边相同；第六、第七段是回收器清掉的弱表条目
  （值弱、键和值都弱各一段），键另有引用，再写回去：官方的 `cleartable` 已经把键标成 dead key，写回去是新键，望舒写回原节点；
  后三段的原因是官方给「不留下值的赋值」也建节点，要不要照做记在 #349（[01 §5.2](./01-value-object-model.md)）。对象作键的那个原因没有固定的结果可以断言，
  `TestNextOnRemovedKey_ObjectKeysInsertedAfterwards` 和 `TestNextOnRemovedKey_ObjectKeyInsertedBeforehand` 在两种回收方式下各执行一遍，只要求都能执行完；
  后者另外断言从来没有放过对象键的表两次结果相同。按地址认键的那个原因由
  `TestDiff_NextFromKeysNeverInTheTable` 固定望舒一侧的结果。

两条都登记在 `exemptions`、README 的差异表里，第一条另见 [06 §8.4](./06-memory-gc.md)。

**P4 单条 SETTABLE 的模板一并修了（[#347](https://github.com/Liam0205/wangshu/issues/347)）**。函数体只有一条常量键赋值时 P4 用专用
模板编译（`EmitSetTableNodeHit` / `EmitSetTableArrayHit`，arm64 同），模板原来只检查「是表、gen 相同、节点里的键相同」，不看槽位现在
有没有值，也不比对是不是原来那张表。删除保留键之后，这两点合在一起会出错：用同一个构造函数建出来的另一张表 gen 相同，它的这个
字段被删除之后键还在节点里，模板的三项检查全部通过，值被直接写进已删除的节点，`__newindex` 没有被调用。#347 原来登记的「模板自己把
字段赋成 nil、再赋值」是同一个缺口在同一张表上的表现。现在四个模板都检查「槽位现有的值不是 nil」和「要写入的值不是 nil」，不满足
就退回宿主的慢路径；模板内联完成的只剩「非 nil 的值覆盖非 nil 的值」这一种赋值，它本来就不查 `__newindex`。
`TestTiered_SingleStoreTemplate`（5 段，哈希部分和数组部分各有「自己删了再写」「换一张已删除的表」两种）在 P4 的 amd64 和 arm64 上
都进入了模板；撤掉模板的改动，前 4 段失败。
这两项检查读的是固化下标对应的槽位，前提是下标在这张表之内；这一项由 [#350](https://github.com/Liam0205/wangshu/issues/350) 的修复
补上（模板在 gen 检查之后检查下标是否在这张表的数组部分或哈希部分之内，见
[P4 implementation-progress §30](../p4-method-jit/implementation-progress.md)），`TestTiered_SingleStoreTemplate` 的第 6 段
（`array_slot_outside_another_table`）断言。

**这一轮没有修、另外登记的存量问题**：`loadstring` 得到的函数丢掉之后它的字符串常量不回收（[#359](https://github.com/Liam0205/wangshu/issues/359)）；
哈希部分的遍历顺序与官方不同（[#349](https://github.com/Liam0205/wangshu/issues/349)）。同时登记的另外四项随后修了。弱表会清掉字符串
（[#348](https://github.com/Liam0205/wangshu/issues/348)）、弱表模式在 `setmetatable` 时缓存（[#367](https://github.com/Liam0205/wangshu/issues/367)）
这两项的记录在本文 2026-11-29 一节。另外两项：P4 单条表访问的
模板不检查下标是否在表内（[#350](https://github.com/Liam0205/wangshu/issues/350)）；P4 arm64 的同一组模板在数组下标 4096 以上、
哈希部分节点下标从 1365 起的若干段上访问到错误的槽位（逐段的情况在 issue 里，[#351](https://github.com/Liam0205/wangshu/issues/351)）。两项的记录在
[P4 implementation-progress §30](../p4-method-jit/implementation-progress.md)。

过程记录见 [#338 复盘](../../../llmdoc/memory/reflections/2026-11-27-issue338-deleted-key-stays-in-node.md)。

## 2026-11-28：内联缓存命中哈希部分之前确认下标在表内（#364）

- **现象**（默认构建，纯解释器）：一个函数在表 A 上读写过某个字段之后，A 被回收，新建的表 B 没有这个字段、表 C 有。对 B 读这个字段读出了 C 的值，
  对 B 赋值改掉的是 C 的字段，B 自己没有变。`A = {a1 = 1, a2 = 2}`、`B = {b1 = 1}`、`C = {a2 = "other table"}` 就能复现，A 有 7 个字段时同样出现。
- **原因**：`icGetTable` / `icSetTable` 命中哈希部分时，用「地址等于缓存的 `TableRef`、gen 等于缓存的 gen」认定是原来那张表，再按缓存的节点下标取键比对，
  不看下标是否在这张表之内。B 分配在 A 原来的地址上，gen 也从同一个初值开始，但哈希部分只有 1 个节点；缓存的下标从 B 的节点块往后数，
  落在紧跟其后的 C 的节点块里，那里放着同一个键，键比对通过。数组部分没有这个问题，下标取自键并与表当前的 `asize` 比较。
  P3 的内联路径有同一个根因的问题（[#362](https://github.com/Liam0205/wangshu/issues/362)，[P3 implementation-progress §15](../p3-wasm-tier/implementation-progress.md)），
  P4 的两条内联路径都检查下标（[P4 implementation-progress §30](../p4-method-jit/implementation-progress.md)）。
- **修法**：`internal/object/table.go` 新增 `NodeIfInside`，下标在表内（`index <= hmask`，而且表有节点块；没有哈希部分的表 `hmask` 也是 0）时返回节点的键和值，
  否则返回不在表内。`ic.go` 的两处哈希命中改用它，不在表内就当未命中，走完整查找并重填缓存。
- **验证**：
  - `internal/object` 的 `TestNodeIfInside`：4 个节点的表（再往后是另一张表的表头和节点块）、没有哈希部分的表、只有 1 个节点的表，各自的界内和界外下标。
  - `internal/crescent` 的 `TestIC_NodeHitOnATableAtAReusedAddress`：A 的字段数 2 到 8、B 的 0 到 4、C 另外的 0 到 4，每一种都执行读和写并检查三个结果；
    同时用内部接口检查「缓存指着 B 的地址和 gen、下标在 B 之外、不看大小的读取在那里找到这个键」这个布局有没有出现，一种都没有出现时测试失败。
    现在有 2 种大小出现这个布局，去掉修复时这 2 种的读、写和 C 的值都错。
  - `test/difftest` 的 `TestDiff_FieldOfATableAtAReusedAddress`：公开 API 上的脚本（表和函数都是主代码块的局部变量，分配顺序与上一个测试的脚本不同），336 种大小和读写的组合，
    每一种都断言 B 落在 A 原来的地址上，B 有 1 个字段、C 没有另外字段的几种还与 `lua5.1` 比较；去掉修复有 4 个失败。C 的节点是不是正好在缓存的下标指的位置，脚本看不到，
    这一点由上一个测试用内部接口检查。
  - 变异 5 种（`NodeIfInside` 去掉节点块的检查、去掉 `hmask` 的检查、放宽一格；`icGetTable`、`icSetTable` 各自改回不检查）：每一种至少有一个测试失败，
    去掉节点块检查的那一种只有 `TestNodeIfInside` 能发现。
  - 耗时：只有字段读写的循环（2000 万轮，每轮两次读、一次写），五次里最短的一次，修改前 1.27 到 1.30 秒，修改后 1.21 秒。修改后键和值在一次调用里取出，
    读表头的次数与原来相同。

## 2026-11-28：`Table.Preallocate` 扩大数组部分时把落进新范围的整数键搬过去（#363）

- **现象**（只影响 Go 嵌入方，脚本碰不到这个入口）：`t.SetIndex(5, v)` 时键 5 在哈希部分，接着 `t.Preallocate(10)`，之后 `t.GetIndex(5)` 读到 nil，
  `t.ForEach` 反复产出键 5，回调不返回 false 就不结束。
- **原因**：`internal/crescent/alloc.go` 的 `PreallocateArray` 只换一块更大的数组、把旧数组复制过去，哈希部分不动。按整数键查找时，落在数组范围内的键只看数组部分；
  `rawNext` 把键 5 当成数组下标，从数组的第 6 格继续，走完数组进哈希部分又遇到键 5。
- **修法**：`internal/crescent/rawtable.go` 新增 `growArray`，`PreallocateArray` 改成调用它。先分配新数组、复制旧内容，再换上去；然后扫一遍哈希部分，
  把落进新范围的有值整数键的值写进数组部分，原节点保留键和链接、值清成 nil，也就是变成已删除的节点。哈希部分的块、大小和其余节点都不动。只扩大不缩小，
  没有扩大时直接返回、不推进 gen。
- **为什么不照官方的 `luaH_resizearray` 重建哈希部分**：官方只在 `OP_SETLIST` 里调用它，那时表还在构造中，正常的脚本拿不到它，也就不会正在遍历它。`Preallocate` 是宿主 API，
  可以在 `ForEach` 的回调里、或者脚本的 `pairs` 循环里经宿主函数被调用。重建会把每个键换到别的节点、丢掉已删除的节点，只有字符串键的表上遍历也会出错
  （把 `growArray` 换成重建的写法执行 `TestPreallocate_DuringForEach`：回调里每次都扩大，20 个条目访问不全。
  按原大小重建、照官方 `resize` 的顺序从最后一个节点往前重新插入时，只访问到 11 个不同的键，其中一个访问了两次；从第一个节点往后重新插入时访问到 17 个，没有重复。
  两种顺序下，回调里先清掉当前条目再扩大，下一步都报 `invalid key to 'next'`）。原地搬的做法里，每个键都留在原来的节点里，
  遍历不报错、一定结束。与不调用 `Preallocate` 时从当前位置接下去会返回的条目相比，结果取决于遍历正站在哪个键上：
  - 站在数组部分的键上：返回的条目相同，被搬走的那些提前从数组部分返回。
  - 站在哈希部分一个不是「落进新范围的整数」的键上：顺序不变，只是少了被搬走的条目（它的值已经在数组部分，遍历早就走过数组部分了）。
  - 站在哈希部分一个落进新范围的整数键上（被搬走的，或者刚被清掉、节点还在的）：`rawNext` 把它当成数组下标，从数组部分的下一格继续，走完数组再把哈希部分从头走一遍。
    接下去返回的是搬到这个键后面的格子里的条目，然后是留在哈希部分的全部条目，其中遍历已经返回过的会再返回一次；别的都不返回，
    包括搬到这个键前面的格子里的条目和原来就在数组部分的条目。这个键排在哈希部分最前面时没有条目重复。
    这种情况不需要有键被搬走：10 个字符串键加上整数键 500 和 5 的表，回调拿到 5、把它清掉、再 `Preallocate(10)`，
    12 个条目回调 19 次。修改前的 `Preallocate` 在这种情况下结果相同，官方的 `findindex` 也是按下标落在数组范围内来判断的。

  三条都是相对于「不调用时接下去会返回什么」说的，不是相对于「遍历已经返回过什么」：`rawNext` 只看当前的键在哪里，不记得返回过哪些条目。
  同一次遍历里先遇到第三种情况、之后又扩大一次时，第二次扩大按遍历当时所站的键适用这三条，之前重复过的条目可以再重复。
  所以没有条目被搬走、遍历也不是正站在这样一个整数键上时，这次调用不改变接下去返回的条目，修改前也是这样。
  这些写在 `Table.Preallocate` 的 godoc 里。不重建的代价是被搬走的键留下的节点在下一次 rehash 之前仍然占着哈希部分的位置
  （修改前这些键的节点有值，同样占着）。
- **预留能保持到什么时候**（修改前后相同，这次写进了 godoc）：预留的格子保持到表的下一次 rehash。往表里写一个数组部分不覆盖的新键、哈希部分又没有空闲节点时发生 rehash，
  rehash 按当时表里的整数键、连同正在写入的那个新键，重新定数组部分的大小，与预留过多少无关：取最大的 2 的幂 m（不超过 2^24），使 1..m 里用掉的超过一半；
  没有这样的 m 时数组部分是 0。m 之后的格子不管空不空都被收回，里面的条目回到哈希部分（`Preallocate(1000)` 之后写入 1..10 和 600、再写字符串键引起 rehash，
  数组部分是 16 格，键 600 在哈希部分；没有哈希部分的表 `Preallocate(6)` 之后写入 1、2、5、6，再写 7 引起 rehash，数组部分是 8 格，新键 7 算在里面）。`NewTable` 建出来的表哈希部分有 8 个节点，第几个新键引起 rehash 取决于这些键的哈希
  （主位置被占时才去找空闲节点）：`Preallocate(1000)` 之后逐个写字符串键，`name0`、`name1`…… 这组键是第 6 个引起 rehash，`k0`…… 和 `col0`…… 是第 5 个，
  `field_0`…… 是第 4 个，`x0`…… 是第 9 个，rehash 之后数组部分都回到 0。用 `name` 这组键量耗时（`-cpu=1`，五种用法交替执行，各取 15 次里最短的一次，
  每个元素的纳秒数）：

  | 用法 | N=1000 | N=10000 | N=100000 |
  |---|---|---|---|
  | `Preallocate(n)`，填 1..n | 18.5 | 18.5 | 18.6 |
  | `Preallocate(n)`，先写 5 个字符串键，再填 | 19.0 | 18.6 | 18.6 |
  | `Preallocate(n)`，先写 6 个字符串键，再填 | 56.9 | 74.8 | 60.6 |
  | 不预留，先写 6 个字符串键，再填 | 54.0 | 70.5 | 57.2 |
  | 不预留，直接填 | 46.7 | 69.6 | 57.2 |

  整套测量做了两遍，表里是第一遍的数字，第二遍每一格与它相差不超过 3.3 纳秒。预留被收回之后不只是白费：两遍里它都比写同样 6 个字符串键而不预留的用法慢 5% 到 8%，
  多出来的是那一次大数组的分配和释放；与不预留、直接填相比，N=1000 时慢 22% 到 25%，N=10000 时慢 7% 到 9%，N=100000 时慢 6%。
  官方 `lua_createtable(L, n, 0)` 建出来的表哈希部分是空的，写第一个哈希键就 rehash，预留同样被收回。
  `internal/crescent` 的 `TestGrowArray_SlotsAreKeptUntilTheNextRehash` 直接看数组部分的大小：写入字符串键而没有 rehash 时保持 1000，
  rehash 之后是 0；只写了 1..10 和 600 时 rehash 之后是 16；写了 1、2、5、6 再写 7 时是 8；先填满 1..1000 再写 40 个字符串键，数组部分不小于 1000。`test/api` 的 `TestPreallocate_OtherKeysBeforeTheFill` 检查的是另一件事：
  预留和填充之间写入 0、5、6、40 个别的键，表最后的内容都正确。
- **`Len` 在带空洞的表上可能换一个边界**：整数键有空洞的表有不止一个边界，`#` 返回哪一个取决于键在数组部分还是哈希部分。键搬进数组部分之后，
  `Len` 可能从一个边界变成另一个：只有键 2、3 的表，`Preallocate(4)` 之前 `Len` 是 0，之后是 3，两个都是合法的边界（`t[1]` 是 nil 时 0 也是边界）。godoc 写了这一点，
  `TestPreallocate_LenIsABorderBeforeAndAfter` 对四组带空洞的键断言扩大前后 `Len` 都是边界。
- **分配失败**：新数组是唯一的一次分配，而且在改动表之前。arena 放不下时 panic（宿主直接调用 `Preallocate` 时 panic 到宿主；经 `Program.Run` / `Program.Call` / `State.Call` / `State.CallInto` 执行的脚本里由宿主函数调用时，这次调用把它转成 error，脚本里的 `pcall` 接不住），表保持原样，失败的这次分配也不占用 arena。State 之后能不能照常用，有两件事要看。一是调用之前 arena 还剩多少：arena 已经被占满时，后面要分配的执行大多失败，见 [#376](https://github.com/Liam0205/wangshu/issues/376)。二是这次调用是不是发生在协程里：panic 穿过协程之后，这个协程一直停在 running 状态，它和它栈上引用的对象回收不掉，每失败一次多占一份，见 [#377](https://github.com/Liam0205/wangshu/issues/377)。
- **验证**：
  - `internal/crescent` 的 `TestGrowArray_MovesHashIntegerKeys`（整数键搬进数组部分，字符串键和非整数键留在哈希部分，哈希部分的块没有换，遍历正好 5 个条目，
    被搬走的键之后在数组部分读写）、`TestGrowArray_KeepsArrayAndNeverShrinks`、`TestGrowArray_TraversalGoesOn`（只有字符串键、其中 3 个已删除的表，站在 20 个键里的每一个上，
    扩大前后接下去遍历到的条目相同）、`TestGrowArray_TraversalWhenKeysMove`（有数组部分、三个要搬的整数键、一个不搬的整数键和 6 个字符串键的表，
    站在 14 个键里的每一个上扩大，接下去返回的序列与按上面三条规则从「不扩大时的序列」推出来的序列逐个比对；每个位置再做一遍「先清掉所站的键再扩大」；
    最后先站在键 9 上扩大一次，让遍历把哈希部分重走一遍，再站在之后的 9 个键里的每一个上扩大第二次，同样比对）。
  - `test/api` 的 `TestPreallocate_KeepsIntegerKeysFromTheHashPart`、`TestPreallocate_KeepsEveryKindOfKey`（数组范围内外的整数键、字符串键、非整数键，读取、`Len` 和 `ForEach`）、
    `TestPreallocate_DuringForEach`（回调里每次都扩大，以及先清掉当前条目再扩大，20 个条目各访问一次）、`TestPreallocate_DuringForEachWithIntegerKeys`、
    `TestPreallocate_FailureLeavesTheTableAlone`（表有 4 格数组部分、哈希部分里的整数键 5 和 20 个字符串键；超出 `MaxArenaBytes` 的请求 panic 之后，
    数组部分的值、键 5、`Len` 和遍历到的 25 个条目都与之前相同，之后一次放得下的扩大照常工作）、
    `TestPreallocate_DuringForEachOnARemovedIntegerKey`（上面 12 个条目的例子：不报错、结束、每个条目都访问到）、
    `TestPreallocate_DuringPairs`（脚本的 `pairs` 循环里经宿主函数扩大：只有字符串键的表每轮都扩大、以及先清掉当前条目再扩大，20 个条目各返回一次；
    哈希部分里有整数键 5 和 500 的表，循环走到 5 时扩大、以及先清掉 5 再扩大，12 个键都走到、循环结束；三种构建都执行。
    它在哪些变异下失败见下面的表）、
    `TestPreallocate_ScriptAccessAfterwards`（脚本对哈希部分里的键 5 读写 1000 次之后，脚本调用的宿主函数扩大数组部分，脚本接着读写同一个键，结果正确。
    这里的函数太短，P3、P4 构建里也不升层，检查的是解释器的内联缓存）、
    `TestPreallocate_CompiledAccessAfterwards`（只在 P3、P4 构建里：带循环的读函数和写函数升层之后扩大数组部分，再调用它们，结果正确；
    断言扩大之前两个函数都已升层、扩大之后三次调用都进入了编译出来的代码）、
    `TestPreallocate_DuringCompiledLoop`（只在 P3、P4 构建里：编译出来的循环读写键 5，循环到一半时经 `__add` 的宿主函数扩大数组部分，
    之后的读写结果正确。直接调用宿主函数的函数不会被编译，所以经元方法进宿主；用 `__add` 而不用 `__index`，是因为 linux/arm64 的 P4 构建里
    循环体访问带 `__index` 的表时这个函数不升层，用 `__add` 时 P3、P4 在两个架构上都升层）。
  - `internal/crescent` 的 `TestGrowArray_TraversalFromARemovedIntegerKey`：站在已清掉的整数键 5 上扩大数组部分，接下去的遍历把 11 个条目各返回一次。
  - `internal/crescent` 的 `TestRawTable_ModelCheckWithGrowArray`：随机模型比对（40 个种子各 3000 步的写入、删除、回收、边遍历边清空）里随机插入 `growArray`，
    每一步之后与 Go map 比对读取和遍历，并检查哈希部分的结构；`checkNodeInvariants` 新增一项「数组范围内的键在哈希部分没有有值的节点」。
    它在哪些变异下失败见下面的表。
  - 变异 11 种，每一种都有测试失败。下表是在这一节列出的全部测试上执行的结果（默认构建执行 `internal/crescent` 和 `test/api` 里名字含 `GrowArray`、`Preallocate`、`ModelCheck` 的测试；
    「编译代码测试」指 P3、P4 构建里的 `TestPreallocate_CompiledAccessAfterwards` 和 `TestPreallocate_DuringCompiledLoop`，两种构建结果相同）。
    测试名省去 `TestGrowArray_`、`TestPreallocate_` 前缀，前者标 G，后者标 P。

    | 变异 | 默认构建里失败的测试 | 编译代码测试 |
    |---|---|---|
    | 换回修改前的 `alloc.go` | P：`KeepsIntegerKeysFromTheHashPart`、`KeepsEveryKindOfKey`、`DuringForEachWithIntegerKeys`、`DuringPairs`、`FailureLeavesTheTableAlone`、`ScriptAccessAfterwards` | 两个都失败 |
    | 重建哈希部分，从最后一个节点往前重新插入 | G：`MovesHashIntegerKeys`、`TraversalGoesOn`、`TraversalWhenKeysMove`；P：`DuringForEach`、`DuringPairs` | 通过 |
    | 重建哈希部分，从第一个节点往后重新插入 | 与上一行相同 | 通过 |
    | `growArray` 什么都不做 | G：`MovesHashIntegerKeys`、`KeepsArrayAndNeverShrinks`、`TraversalWhenKeysMove`、`TraversalFromARemovedIntegerKey`、`SlotsAreKeptUntilTheNextRehash`；P：`ExceedsMaxArenaBytes`、`FailureLeavesTheTableAlone`、`KeepsEveryKindOfKey` | 通过 |
    | 不搬键 | `TestRawTable_ModelCheckWithGrowArray`；G：`MovesHashIntegerKeys`、`TraversalWhenKeysMove`；P：与第一行相同的 6 个 | 两个都失败 |
    | 搬了值但不清原节点 | 与上一行相同 | 两个都失败 |
    | 不推进 gen | G：`MovesHashIntegerKeys` | 通过 |
    | 不复制旧数组 | `TestRawTable_ModelCheckWithGrowArray`；G：`KeepsArrayAndNeverShrinks`、`TraversalWhenKeysMove`；P：`DataPreserved`、`FailureLeavesTheTableAlone`、`KeepsEveryKindOfKey` | 通过 |
    | 分配之前先把数组大小改成新值 | P：`FailureLeavesTheTableAlone`（读到旧块之外，测试程序 panic；加 `-skip` 跳过它重跑，其余测试都通过） | 通过 |
    | 分配之前先把数组部分摘掉，分配之后从留下的旧块复制 | P：`FailureLeavesTheTableAlone` | 通过 |
    | 不释放换下来的旧数组块 | G：`KeepsArrayAndNeverShrinks`（下一块同样大小的分配应该拿到它） | 通过 |

    重新得到这张表的办法：把 `internal/crescent/rawtable.go` 复制一份，按下面的说明改 `growArray`，用 `go test -overlay` 换上去
    （overlay 文件是 `{"Replace": {"<rawtable.go 的绝对路径>": "<改过的副本>"}}`），执行

    ```
    go test -overlay <overlay 文件> ./internal/crescent/ ./test/api/ -run 'TestGrowArray|Preallocate|TestRawTable_ModelCheck' -count=1
    go test -tags "wangshu_p3 wangshu_profile" -overlay <overlay 文件> ./test/api/ -run 'TestPreallocate_(CompiledAccessAfterwards|DuringCompiledLoop)' -count=1
    go test -tags "wangshu_p4 wangshu_profile" -overlay <overlay 文件> ./test/api/ -run 'TestPreallocate_(CompiledAccessAfterwards|DuringCompiledLoop)' -count=1
    ```

    各行的改法：
    - 换回修改前的 `alloc.go`：overlay 换的是 `internal/crescent/alloc.go`，内容取 `git show f6bf18d:internal/crescent/alloc.go`。
    - 重建哈希部分：`growArray` 的函数体（开头「没有扩大就返回」之后）换成下面六步。一，把哈希部分里键和值都不是 nil 的条目收集到一个 Go 切片里，
      从最后一个节点往前（表里的第二行）或者从第一个节点往后（第三行）。二，把旧数组的每一格读进另一个 Go 切片，记下旧数组块和旧节点块。
      三，`AllocTableArray` 分配新数组、`AllocCharge(nasize*8)`、`SetTableArray` 换上去，把第二步读出来的非 nil 值用 `SetTableArrayAt` 写回原来的下标。
      四，哈希部分不为空时用 `AllocTableNode` 分配一块同样大小的节点块，`SetTableNode` 换上去，`SetTableLastFree` 设成节点数
      （新节点块记不记账都得到表里的结果，记的话是 `AllocCharge(hsize*3*8)`）。
      五，`BumpGen`，释放旧数组块（`asize*8` 字节）和旧节点块（`hsize*3*8` 字节）。六，把第一步收集的条目按收集的顺序逐个 `rawSet` 回去。
    - 什么都不做：函数开头直接返回。
    - 不搬键：扫描哈希部分的循环里，去掉写数组格子和清节点值的两行，并把 `if idx, ok := arrayIndex(…)` 里的 `idx` 换成 `_`（不换的话 `idx` 没有被用到，编译不过）。
    - 搬了值但不清原节点：去掉 `st.nodeSetVal(t, i, value.Nil)`。
    - 不推进 gen：去掉 `object.BumpGen(st.arena, t)`。
    - 不复制旧数组：复制旧数组的循环不写新数组。
    - 分配之前先把数组大小改成新值：在 `AllocTableArray` 之前加 `object.SetTableArray(st.arena, t, object.TableArrayRef(st.arena, t), nasize)`。
    - 分配之前先把数组部分摘掉：把 `oldArr := object.TableArrayRef(st.arena, t)` 这一行挪到 `AllocTableArray` 之前，紧接着加
      `object.SetTableArray(st.arena, t, 0, 0)`；复制旧数组的循环改成从 `oldArr` 读（`value.Value(st.arena.WordAt(oldArr + arena.GCRef(i*8)))`）。
      末尾释放的仍然是 `oldArr`，也就是摘掉之前记下的那一块。
    - 不释放旧数组块：去掉末尾 `st.arena.Free` 这一行调用，外面的 `if !oldArr.IsNull()` 留着（连 `if` 一起去掉的话 `oldArr` 没有被用到，编译不过）。

    几点说明：`growArray` 什么都不做时 `TestPreallocate_FixesQuadraticBuild` 仍然通过，它比较的是两个规模下每个元素耗时的比值，不预留时比值也在限内，
    所以它不能说明预留生效（[#374](https://github.com/Liam0205/wangshu/issues/374)）；说明预留生效的是直接看数组部分大小的测试。
    不推进 gen 在脚本层面看不出来，因为内联缓存命中时都检查节点的值，被搬走的键的节点没有值，本来就不会命中；推进 gen 是按 `rawtable.go` 文件头的约定做的
    （拿走一个有值节点的值的路径都推进）。
  - 「先 `Preallocate` 再逐个 `SetIndex`」没有变慢：这种用法里哈希部分是空的，扫描没有代价。`BenchmarkTableBuild_Preallocate`（`-cpu=1`，每个规模 5000 次，修改前后交替各跑两遍）
    N=1000 修改后 23.0、23.1 微秒，修改前 23.2、23.3 微秒；N=100 修改后 2.3、2.4 微秒，修改前 2.3、2.4 微秒。

过程记录见 [#363 复盘](../../../llmdoc/memory/reflections/2026-11-28-issue363-preallocate-in-place.md)。

## 2026-11-29：弱表不清字符串、每轮回收读 `__mode`、回收结束 `stop`（#348、#367、#354）

三个都是回收器与官方 5.1.5 的行为差别，都是前几轮的本地审查登记的，三种构建相同（问题在回收器，不在执行层）。

| 现象（修改前） | 官方 | 改动 | 位置 |
|---|---|---|---|
| 只被弱表弱侧引用的字符串连同条目被清掉：`wv[1] = "str" .. n` 在回收之后是 nil（#348） | 字符串从不被清（`iscleared` 把它标活） | `clearWeakTables` 判断条目时，弱侧的字符串标活、不算死 | `gc/sweep.go::deadOnWeakSide` |
| `setmetatable` 之后才设置、改掉或去掉元表的 `__mode` 不起作用（#367） | 每次标记表时读元表的 `__mode` | 每轮回收标记元表时读一次，结果记在元表表头里回收器专用的三位上，sweep 清掉；表自己表头里的两个缓存位和 `SetMeta` 里的解析去掉 | `gc/mark.go::markMetatable`、`object/table.go::TableGetStr`、`object/header.go::ClearScratchFlags`、`crescent/meta.go` |
| `collectgarbage("stop")` 之后的 `collectgarbage()` / `("step")` 不恢复自动回收（#354） | 没有「停止」状态，回收结束时阈值重新算 | 每次回收的结尾清掉 `stopped` | `gc/collector.go::Collect` |

机制写在 [06 §8.2、§8.4](./06-memory-gc.md)，语义写在 [07 §13](./07-metatables-metamethods.md)，`collectgarbage` 的选项表在 [10 §4.6](./10-stdlib.md)。下面只记这三处文档里没有的东西。

**#348 的两个取舍。** 一是标活的范围照官方的 `cleartable` 走：条目的键是字符串就标活，键没有死才看值。所以键是已死对象的条目，它的字符串值不因为这个条目存活；
值是已死对象的条目，它的字符串键活过这一轮，下一轮起节点不再保活它（#338 定的规则）。
二是结果不能取决于弱表在 `weakList` 里的先后。表 A 有一个以前被清掉的条目，节点里还留着字符串键 `s`、不保活它；表 B 的弱值里有 `s`。
先处理 A 时 `s` 还是死白，如果这时就把 A 的节点的键换成占位值，先处理 B 就不会换，两种顺序结果不同。做法是每张表只走一遍、边清边标，
走到这种节点而字符串还没被标活时先不动它，把这个节点记下来，全部弱表走完之后只回看记下来的节点（不是它们所在的表：一张大的缓存里上一轮只死了几个条目时，回看的就只有这几个节点）。

**回收耗时。** 表里的数除最后一张表之外都是一次完整回收（`collectgarbage()`）的耗时：脚本里连做 40 次取中位数，`GOMAXPROCS=1`，linux/amd64，机器是多人共用的（负载 8 到 12）。
修改前（`ffefb09`）和修改后各构建 16 个程序，链接时用 `-ldflags=-randlayout=N`（N 取 1 到 16）把函数的排列顺序打乱，每个程序每种堆量一次，
表里写这 16 个数的最小值、中位数和最大值。「两组的范围」一列写「分开」，指一组的最大值低于另一组的最小值；写「重叠」时，中位数之比只能当参考。
每边只构建一个程序是不够的：同一份代码换一种函数排列，这些脚本的耗时会差百分之几（最后一张表里的分配循环差到 20%），只有两个程序时这个差别会被读成代码的差别。

弱表占多数的堆（#348），弱侧的对象都另有强引用，每次回收不清掉任何条目：

| 堆 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| 2000 张弱值表，各 100 个字符串值（数组部分，字符串另有强引用） | 6.10 / 6.26 / 6.40 ms | 6.06 / 6.21 / 6.46 ms | 0.99 | 重叠 |
| 2000 张弱键表，各 100 个字符串键（字符串另有强引用） | 9.00 / 9.18 / 9.36 ms | 9.18 / 9.46 / 9.86 ms | 1.03 | 重叠 |
| 2000 张弱值表，各 100 个表作值（另有强引用） | 8.71 / 9.00 / 9.34 ms | 8.21 / 8.38 / 9.17 ms | 0.93 | 重叠 |
| 2000 张弱键表，各 100 个表作键（另有强引用） | 10.50 / 10.71 / 11.01 ms | 10.05 / 10.27 / 10.61 ms | 0.96 | 重叠 |
| 2000 张键值都弱的表，各 100 个表作键和值（另有强引用） | 11.06 / 11.25 / 11.57 ms | 10.57 / 10.71 / 11.56 ms | 0.95 | 重叠 |
| 一张弱值表，数组部分 20 万个字符串（字符串另有强引用） | 5.54 / 5.61 / 5.80 ms | 5.42 / 5.59 / 5.80 ms | 1.00 | 重叠 |
| 2000 张弱值表，各 100 个字符串键、表作值（都另有强引用） | 18.51 / 19.20 / 21.32 ms | 17.14 / 17.84 / 20.24 ms | 0.93 | 重叠 |
| 30 万个普通表，外加一张 1 万个条目的弱值表 | 11.75 / 12.23 / 12.71 ms | 10.94 / 11.21 / 11.44 ms | 0.92 | 分开，修改后低 |

弱表每个条目多做的只是把弱侧的字符串改一次颜色。八行里没有一行修改后的范围高出修改前：七行重叠，一行修改后更低。中位数高的只有弱键表里字符串作键的一行，高 3%。

每次回收都有条目要清的堆：2000 张弱表，每一轮先给每张表重新放 100 个没有别处引用的表（这一步不计时），再计时一次回收，回收之后表里一个条目都不剩：

| 堆 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| 弱值表，数组部分的值是会死的表 | 2.03 / 2.11 / 2.32 ms | 1.99 / 2.05 / 2.17 ms | 0.97 | 重叠 |
| 弱键表，键是会死的表 | 4.58 / 4.76 / 5.09 ms | 4.59 / 4.79 / 5.24 ms | 1.01 | 重叠 |
| 键值都弱的表，键和值都是会死的表 | 4.00 / 4.18 / 4.56 ms | 3.96 / 4.25 / 4.63 ms | 1.02 | 重叠 |
| 弱值表，固定的 100 个字符串键下面的值是会死的表 | 7.89 / 8.19 / 9.18 ms | 7.53 / 7.67 / 8.36 ms | 0.94 | 重叠 |

上面第四行的字符串键是固定的。下面前两行的键每一轮都是新拼出来的字符串（`w["k" .. 轮次 .. "-" .. i .. "-" .. j] = {}`，值没有别处引用；2000 张弱表每张各有一个元表，`setmetatable({}, {__mode = …})`）；后两行是一张大表里只有少数条目死掉：

| 堆 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| 2000 张弱值表，每轮每张表放 100 个新拼出来的字符串键，值是会死的表 | 22.44 / 24.60 / 26.41 ms | 25.77 / 27.09 / 29.29 ms | 1.10 | 重叠 |
| 2000 张键值都弱的表，同上 | 11.12 / 12.54 / 14.52 ms | 25.42 / 26.94 / 29.62 ms | 2.15 | 分开，修改后高 |
| 一张 20 万个条目的弱值表（字符串键没有别处引用），每轮 10 个值死掉、补进 10 个新条目 | 17.07 / 17.45 / 18.95 ms | 16.36 / 16.85 / 17.95 ms | 0.97 | 重叠 |
| 同一张表，没有条目死掉 | 16.81 / 17.54 / 18.33 ms | 16.48 / 17.15 / 18.02 ms | 0.98 | 重叠 |

- 键值都弱的表在值是表时慢了一倍，是 #348 的语义带来的：值死掉的条目，它的字符串键修改前与条目同一轮被清掉，修改后照官方先看键，键被标活、活过这一轮，下一轮才释放。
  这段脚本每一轮回收两次：填表填到七成多时阈值到了，自动回收一次，清掉当时已经放进去的约 14.6 万个条目；计时的那次回收清掉之后放进去的约 5.4 万个
  （给 `clearDeadStringKeys` 加计数数出来的，数目随阈值略有出入）。两次都把清掉的条目的字符串键多留一轮：计时的回收之后占用从 6263KB 变成 7958KB，
  多出来的就是那 5.4 万个键。这与弱值表修改前后一直付的代价相同，两行修改后的耗时也相同。
  官方执行同一段脚本（`lua5.1 -e "SHAPE='…'" weakclear7.lua`），两种模式的占用只差 1KB（弱值表 13277KB，键值都弱的表 13276KB）；这个读数随 `SHAPE` 怎样传进去、脚本放在哪个路径下有几 KB 的出入（量到过 13276KB 到 13280KB），两种模式之间的差别一直不超过 2KB。
- 弱值表一行（值是表）中位数高 10%，范围略有重叠。填表中途那次自动回收清掉的约 14.6 万个条目留下的节点还带着没有标活的字符串键，
  计时的那次回收走到它们，修改前走到就换成占位值，修改后要先记下来、等全部弱表走完再回看（结果才不取决于弱表之间的先后）。
- 这两个数只对量的那种值和那种键成立。前两行的脚本换值、换键再量（另一次测量，量法相同；第一行是那一次里原样重量的对照）：

  | 值，键 | 弱值表：修改前 → 修改后 | 比值，范围 | 键值都弱的表：修改前 → 修改后 | 比值，范围 |
  |---|---|---|---|---|
  | 表（`{}`），`"k" .. 轮次 .. "-" .. i .. "-" .. j` | 24.65 / 25.98 / 29.84 → 27.22 / 28.41 / 29.97 ms | 1.09，重叠 | 12.29 / 13.73 / 15.69 → 27.09 / 28.02 / 30.44 ms | 2.04，分开 |
  | 捕获循环变量的函数（`function() return j end`），同上 | 24.60 / 26.68 / 28.77 → 27.36 / 29.10 / 31.45 ms | 1.09，重叠 | 12.95 / 14.21 / 16.81 → 27.29 / 29.79 / 31.56 ms | 2.10，分开 |
  | 不捕获变量的函数（`function() end`），同上 | 38.31 / 39.72 / 43.63 → 36.81 / 39.30 / 41.34 ms | 0.99，重叠 | 8.54 / 9.05 / 10.85 → 36.26 / 38.27 / 40.07 ms | 4.23，分开 |
  | 表，`j .. "/" .. i .. "/" .. 轮次` | 19.54 / 21.02 / 22.36 → 21.57 / 23.15 / 25.11 ms | 1.10，重叠 | 10.26 / 12.12 / 14.47 → 20.97 / 22.86 / 25.54 ms | 1.89，分开 |
  | 不捕获变量的函数，`j .. "/" .. i .. "/" .. 轮次` | 31.83 / 33.95 / 36.98 → 31.15 / 32.25 / 33.78 ms | 0.95，重叠 | 7.04 / 7.71 / 9.45 → 29.56 / 31.08 / 32.61 ms | 4.03，分开 |

  弱值表在值是表、是捕获变量的函数时中位数高 9% 到 10%（范围重叠，16 个排列里 15 个或 16 个修改后更慢），值是不捕获变量的函数时没有变慢（这一句只对每张表各有元表的写法成立，共用元表的见下面）。
  键值都弱的表修改后与同样的值、同样的键的弱值表耗时相同，回收之后的占用也相同，所以它慢多少取决于那种弱值表本来要多少时间：值是表、是捕获变量的函数时是两倍，
  值是不捕获变量的函数时是四倍（修改前 9 ms，回收之后占用 6263KB；修改后 38 ms，占用 12513KB，与弱值表修改前后的 12513KB 相同）。
  值是不捕获变量的函数时弱值表比值是表时多占 4.5MB、多用十几毫秒，原因在不计时的填表步骤：这种值分配得少，填表中途没有自动回收（计数里计时的那次回收回看 0 个节点，
  值是表时回看约 14.6 万个），计时的那次回收自己清掉全部 20 万个条目、留下全部 20 万个键。所以上表各行之间的差别主要来自填表期间有没有发生自动回收，
  这取决于阈值和那种值分配多少，不取决于值的种类本身。把值是表的脚本改成每轮填表之前 `collectgarbage("stop")`（计时的回收是这一轮唯一的一次），
  回看的节点数也是 0，回收之后的占用是 12513KB，与值是不捕获变量的函数那一行相同；独立审查量到这种写法的弱值表是 41.57 / 42.07 / 42.35 → 40.80 / 40.96 / 41.42 ms（比值 0.97，3 个排列各量三次）。
  独立审查用它自己的脚本量到的是：值换成 `function() end`，弱值表 25.46 → 31.31 ms（1.23，范围分开），键值都弱的 7.83 → 24.23 ms（3.09 倍）。它的脚本不在仓库里，上表第三行没有重现弱值表的那个 1.23（下一条量的那种回收比值与它相近；它的脚本是不是那种情况没有核对）。
  2000 张弱表怎样拿到元表也会改变「填表期间有没有自动回收」。把上表第一、三行的弱值表脚本改成 2000 张表共用一个元表，与各有元表的写法一起再量（6 个排列，每个排列一次，1 分钟 load 7.3 到 9.7）：

  | 值（键都是 `"k" .. 轮次 .. "-" .. i .. "-" .. j`），元表 | 修改前 → 修改后 | 比值，范围 | 计时的那次回收（计数） | 回收之后的占用 |
  |---|---|---|---|---|
  | 不捕获变量的函数，各有元表 | 39.04 / 39.47 / 40.64 → 37.84 / 38.52 / 39.83 ms | 0.98，重叠 | 清 20 万个，回看 0 个 | 12513KB |
  | 不捕获变量的函数，共用元表 | 22.39 / 23.22 / 24.28 → 25.63 / 26.21 / 27.28 ms | 1.13，分开 | 清约 2.4 万个，回看约 17.6 万个 | 6877KB |
  | 表，各有元表 | 23.73 / 24.66 / 27.38 → 26.02 / 26.90 / 29.98 ms | 1.09，重叠 | 清约 5.4 万个，回看约 14.6 万个 | 7958KB |
  | 表，共用元表 | 22.17 / 23.41 / 24.75 → 24.34 / 25.66 / 26.12 ms | 1.10，重叠 | 清约 5.6 万个，回看约 14.4 万个 | 7868KB |

  值是不捕获变量的函数、共用元表时，填表中途多出一次自动回收（每轮两次回收，各有元表时每轮一次），计时的那次回收要回看约 17.6 万个节点，修改后慢 13%，范围分开；
  方向与独立审查量到的 1.23 相同，幅度没有重现。所以「值是不捕获变量的函数时没有变慢」不是这种值的性质，换一种建元表的写法结论就变了；
  决定比值的仍然是计时的那次回收要回看多少节点。键换成 `j .. "/" .. i .. "/" .. 轮次`、值是不捕获变量的函数、各有元表时，计时的那次回收回看约 2000 个节点（20 万的 1%），不是 0。
- 上面各行计时的那次回收都同时在清条目。只回看节点、一个条目都不清的回收另外量过：2000 张弱值表共用一个元表，每一轮先 `collectgarbage("stop")`，给每张表放 100 个
  `w["k" .. 轮次 .. "-" .. i .. "-" .. j] = {}`，然后连着回收三次、分别计时，16 轮取中位数。第一次清掉 20 万个条目，记 0 个节点；第二次走到这 20 万个节点，全部记下、全部换成占位值，不清条目；
  第三次两样都没有（三个数是独立审查给 `clearDeadStringKeys` 加计数数出来的）。脚本里连写两次 `collectgarbage()` 时，第二次就是这种回收。
  三个版本各 6 个函数排列，每个排列执行三次取中位数，版本交替，1 分钟 load 7.7 到 8.5；「上一版」是这个分支在记录数组的释放规则改动之前的代码：

  | 哪一次回收 | 修改前（最小 / 中位 / 最大） | 上一版 | 修改后 | 修改后与修改前 |
  |---|---|---|---|---|
  | 第一次（清 20 万个条目） | 16.97 / 18.01 / 18.25 ms | 17.06 / 17.51 / 19.33 ms | 16.45 / 17.59 / 18.61 ms | 0.98，重叠 |
  | 第二次（回看 20 万个节点） | 26.83 / 27.22 / 28.64 ms | 31.75 / 33.06 / 33.74 ms | 29.18 / 29.71 / 30.75 ms | 1.09，分开 |
  | 第三次（两样都没有） | 3.77 / 3.79 / 3.93 ms | 3.76 / 3.80 / 3.91 ms | 3.68 / 3.79 / 3.95 ms | 1.00，重叠 |

  第二次回收修改后慢 9%（20 万个节点多 2.5 ms），三组的范围两两分开；同一个程序执行三次，这一行最多差 3.6 ms。慢的原因是上面说过的：修改前走到节点就换键，
  修改后先把 20 万个节点记进数组（每项 16 字节）、全部弱表走完再回看，结果才与弱表的先后无关。上一版慢 21%，多出来的一半是记录数组的释放规则造成的：
  那时一轮回收用不到数组的四分之一就释放，这段脚本的第三次回收用 0 项，数组每一轮都被释放、下一轮再从空的长到 20 万项。现在连续 8 轮都用不到四分之一才释放（06 §8.4）。
  1.09 这个数只对上面这种回收序列成立：两次回看之间别的回收不到 8 轮，数组一直留着（逐轮计数：容量 231424 项，从不释放）。清条目的那一轮自己记 0 个节点，但它清掉了 20 万个字符串键的条目，不算空闲的一轮，
  所以这段脚本里一次回看之后、下一批条目被清掉之前只有第三次回收这 1 轮空闲；每一轮末尾再多回收 7 次，才凑够 8 轮，数组在第 8 轮结束时释放，下一轮的第二次回收又从空的长到 20 万项，每一轮都这样（计数：16 轮里释放 16 次；多回收 6 次时 0 次）。
  每一轮末尾多回收 0 次、6 次、7 次各量一遍（修改前、修改后各 6 个排列，每个排列执行两次取平均，1 分钟 load 2.2 到 3.1），第二次回收：不多回收时 25.83 / 26.50 / 27.33 → 28.66 / 28.84 / 29.96 ms，比值 1.09，范围分开；
  多回收 6 次时 26.16 / 26.52 / 27.09 → 28.54 / 28.75 / 29.63 ms，1.08，分开，与不多回收时一样（数组没有被释放）；多回收 7 次时 26.20 / 26.48 / 27.23 → 31.19 / 31.74 / 33.25 ms，1.20，分开。
  第一次回收三种都是 0.99，第三次是 1.00 到 1.02，都重叠。多回收 7 次的与不多回收的比，修改后的中位数多 2.9 ms，是数组从空的重新长到 20 万项的时间，最多每 8 轮回收付一次。
  合起来看，量过的这几种输入里，弱值表在计时的那次回收不回看节点时修改后不慢（比值 0.97 到 1.02：值是不捕获变量的函数、各有元表的两次测量 0.99 和 0.98，填表之前 `stop` 的写法 0.97，三次回收里的第一次 0.98 到 0.99、第三次 1.00 到 1.02），回看的节点只占 1%（约 2000 个、同时清 20 万个）的那一行也不慢（0.95），回看的节点占多数时慢一成到两成。弱值表是 2000 张小表的那种堆上：回看约 14.4 万到 14.6 万个、同时清约 5.4 万到 5.6 万个时是 1.09 到 1.10，
  回看约 17.6 万个、同时清约 2.4 万个时是 1.13（值是不捕获变量的函数、共用元表的一行，范围分开），回看全部 20 万个、一个都不清时是 1.08 到 1.10（数组留着）或 1.20（数组在两次回看之间被释放过）。
  比值不是只由回看的个数决定的（17.6 万个的一行比 20 万个的高），还随堆的样子变化：独立审查把 2000 张小表换成一张 20 万个条目的弱值表，只回看节点的那次回收在 3 个排列上各量两次，比值是 1.07 到 1.20，中间约 1.14；
  后一轮独立审查在同样的一张大表上换 4 个排列再量（每个排列三次取中位数，数组一直留着），是 26.27 / 26.69 / 27.75 → 30.33 / 31.46 / 32.13 ms，比值 1.18，范围分开；它重量「每轮末尾多回收 7 次」的一行是 1.19（这里量到 1.20）。
- 回看不一定只做一轮。弱值表里被清掉的节点，它的字符串键如果只由另一张弱表保着（字符串从不被弱表清掉，是那张表的清理阶段把它标活的），
  而回收器又先走到这张弱值表，那么每一轮回收这些节点都被记下来、等全部弱表走完再回看一遍，一个也不替换。量过一段：一张弱值表 20 万个条目的值都死了，
  同样的 20 万个字符串另外只作一张弱键表的键（修改后各 6 个排列，每个排列执行三次取中位数，1 分钟 load 7.7 到 12.5）。先走到弱值表时每一轮记下并回看 102408 个节点，
  一次回收 12.73 / 13.75 / 14.64 ms；先走到弱键表时一个都不记，11.21 / 12.25 / 13.56 ms。前一种高 12%（1.5 ms），6 个排列全部更慢，两组的范围重叠。
  官方清值的时候就把键换成 dead key，没有这一遍。这一段不能与修改前比：修改前弱键表里的字符串键会被清掉（#348），堆不一样。
- 大表里少数条目死掉的一行修改前后没有差别。回看的只是记下来的节点，不是它们所在的表（`clearDeadStringKeys`）；
  把整张表再走一遍的写法在这一行上是 18.24 / 18.68 / 19.34 ms（同一种量法，那一次修改前是 16.91 / 17.45 / 17.67 ms），两组的范围分开。
- 弱键表没有列：字符串键从不被清，修改后每一轮放进去的条目一个都不少（官方也是），堆一直在长，与修改前不是同一个堆。

带元表的表占多数的堆（#367）。脚本先建 M 个元表（`{__index = {}, name = "c" .. i}`），再建 N 个 `setmetatable({i}, mts[(i * 7) % M + 1])`（另有说明的行除外），全部留着，然后计时：

| 堆 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| N = 30 万，M = 8，另有一张弱表 | 11.36 / 11.52 / 11.86 ms | 10.62 / 10.79 / 11.27 ms | 0.94 | 分开，修改后低 |
| N = 30 万，M = 64，另有一张弱表 | 11.12 / 11.59 / 11.91 ms | 10.70 / 10.91 / 11.39 ms | 0.94 | 重叠 |
| N = 30 万，M = 100，另有一张弱表 | 11.38 / 11.62 / 12.04 ms | 10.58 / 10.84 / 11.20 ms | 0.93 | 分开，修改后低 |
| N = 30 万，M = 256，另有一张弱表 | 11.25 / 11.63 / 12.08 ms | 10.56 / 10.88 / 11.14 ms | 0.94 | 分开，修改后低 |
| N = 30 万，M = 1000，另有一张弱表 | 11.33 / 11.71 / 12.16 ms | 10.72 / 11.02 / 11.20 ms | 0.94 | 分开，修改后低 |
| N = M = 20 万（每张表各有一张自己的元表，第 i 张表用第 `(i * 7) % M + 1` 个），另有一张弱表 | 41.14 / 42.77 / 48.95 ms | 42.97 / 45.91 / 48.10 ms | 1.07 | 重叠 |
| N = M = 20 万，第 i 张表用第 i 个元表（`mts[i]`），另有一张弱表；回收器先扫到表、后扫到元表 | 31.99 / 33.85 / 37.62 ms | 25.75 / 26.71 / 27.25 ms | 0.79 | 分开，修改后低 |
| 同上，回收器先扫到元表、后扫到表（把持有两张大表的两个局部变量对调） | 36.31 / 38.67 / 42.11 ms | 40.47 / 42.49 / 44.16 ms | 1.10 | 重叠 |
| 同上，两张大表放在全局变量 `GMTS`、`GOBJS` 里（这两个名字下回收器也是先扫到元表） | 36.57 / 38.25 / 44.52 ms | 38.44 / 41.81 / 43.98 ms | 1.09 | 重叠 |
| 局部变量对调的那一种，State 里没有 `"__mode"` 这个字符串 | 37.17 / 38.95 / 43.87 ms | 37.22 / 39.30 / 40.47 ms | 1.01 | 重叠 |
| 两个全局变量的那一种，State 里没有 `"__mode"` 这个字符串 | 36.65 / 39.46 / 43.92 ms | 35.77 / 39.70 / 41.88 ms | 1.01 | 重叠 |
| N = M = 20 万，第 i 张表用第 M − i + 1 个元表，回收器先扫到表 | 28.33 / 28.80 / 29.68 ms | 27.68 / 28.50 / 29.21 ms | 0.99 | 重叠 |
| 20 万张表，元表在建表时一起创建（`setmetatable({i}, {…})`），另有一张弱表 | 27.29 / 28.48 / 29.27 ms | 26.31 / 26.90 / 28.20 ms | 0.94 | 重叠 |
| 同上，每个元表十个字段（`{__index = {}, name = "c" .. i, a = 1, b = 2, c = 3, d = 4, e = 5, f = 6, __newindex = false, __len = 1}`） | 66.86 / 69.92 / 74.63 ms | 76.42 / 78.82 / 83.74 ms | 1.13 | 分开，修改后高 |
| 同上，每个元表是空表（`{}`） | 12.27 / 12.56 / 12.93 ms | 11.69 / 12.11 / 12.57 ms | 0.96 | 重叠 |
| 十个字段的那一种，`__mode` 这个字段名在运行时拼出来，另有一张弱表 | 67.14 / 74.54 / 80.29 ms | 77.85 / 80.31 / 84.37 ms | 1.08 | 重叠 |
| 十个字段的那一种，State 里没有 `"__mode"` 这个字符串 | 67.75 / 73.63 / 78.09 ms | 68.90 / 72.41 / 74.24 ms | 0.98 | 重叠 |
| 十个字段的那一种，表放在一个全局变量里 | 67.20 / 71.61 / 77.96 ms | 73.63 / 76.94 / 83.06 ms | 1.07 | 重叠 |
| 十个字段的那一种，换一组字段名（`id`、`x1` 到 `x6`、`__call`、`__unm`） | 61.04 / 65.94 / 70.93 ms | 67.15 / 72.50 / 76.20 ms | 1.10 | 重叠 |
| N = 30 万，M = 8，State 里没有 `"__mode"` 这个字符串 | 11.32 / 11.57 / 12.04 ms | 10.73 / 10.98 / 11.16 ms | 0.95 | 分开，修改后低 |
| N = M = 20 万（第 i 张表用第 `(i * 7) % M + 1` 个），State 里没有 `"__mode"` 这个字符串 | 41.64 / 44.80 / 50.52 ms | 38.79 / 41.98 / 48.19 ms | 0.94 | 重叠 |
| N = 30 万，M = 8，同一个元表的表连续创建，另有一张弱表 | 11.09 / 11.52 / 11.97 ms | 10.57 / 10.91 / 11.18 ms | 0.95 | 重叠 |
| N = 30 万，M = 100，同上 | 11.33 / 11.59 / 12.02 ms | 10.58 / 10.82 / 11.31 ms | 0.93 | 分开，修改后低 |
| N = 30 万，M = 256，同上 | 11.25 / 11.68 / 11.95 ms | 10.59 / 10.79 / 11.22 ms | 0.92 | 分开，修改后低 |
| N = 30 万，M = 1000，同上 | 11.36 / 11.81 / 12.02 ms | 10.68 / 11.02 / 11.65 ms | 0.93 | 重叠 |

修改前标记一张表只读表头的两位，修改后要知道元表的 `__mode`。两处省略决定了上面的数字：
整个 State 里没有 `"__mode"` 这个字符串时一张元表都不查（写着「没有这个字符串」的两行；脚本里只要写了 `__mode` 这个字面量，加载时它就进了驻留表，
哪怕那一行没有执行，所以这两行用的脚本在运行时才把字段名拼出来，并且只在要建弱表的那一支里拼）；
查过的元表把结果记在自己的表头里，后面用它的表不再查（06 §8.4 第 1 点）。所以耗时取决于不同的元表有多少个，不取决于带元表的表有多少个（上表的元表都不带 `__mode`，查找都落空；查到 `__mode` 的元表见本段末尾的表）：
M 不超过 1000 的十行，不管同一个元表的表是分散创建还是连续创建，修改后的中位数都低 5% 到 8%，其中七行两组的范围分开。
每张表各有一张元表时 20 万个元表各查一次，结果还取决于四件事：表和它的元表是按什么顺序创建的，回收器先扫到表还是先扫到它的元表，元表有多少个字段，元表的字段指向什么。
还有第五件，下面各行没有分开量：对象相对 64 字节缓存行的位置。每张表各配一张弱表元表的那一组按位置量过（本段末尾），同一种堆整体挪 8 到 48 个字节，比值在 0.96 和 1.11 之间变；下面各行量的都只是脚本恰好落在的那一个位置。
回收器先扫到哪一个由脚本怎样持有它们决定：主代码块的局部变量从栈底往上标记，灰色的对象后进先出，所以两张大表各由一个局部变量持有时，后声明的那张先被扫。
放进全局变量时，先后由两个名字落在全局表的哪个节点决定（节点按下标入灰色栈，排在后面的先被扫）。给 `markMetatable` 加计数数过六组名字：
`GMTS` / `GOBJS`、`mts` / `objs`、`x` / `y` 是 20 万个元表全部先被扫到，`MTS` / `OBJS`、`M` / `T`、`y` / `x` 是 20 万张表全部先被扫到。
上面没有另外说明的各行，回收器都是先扫到表，每张表后面紧跟着扫它的元表（它还没被扫过时）：这些脚本或者先声明放元表的那张、后声明放表的那张，
或者在计时之前放元表的那张已经出了作用域，元表只能经它的表走到。
元表是两个字段的那一种：第 i 张表用第 `(i * 7) % M + 1` 个元表时中位数高 7%，两组的范围重叠；第 i 张表用第 i 个元表时修改后快 21%，范围分开，
但这只在回收器先扫到表时出现：把两个局部变量对调（先把 20 万个元表扫完再扫表），或者把两张大表放进全局变量 `GMTS`、`GOBJS`，修改后的中位数高 10% 和 9%，
两组的范围重叠，16 个排列里分别有 15 个和 13 个修改后更慢；同样两种持有方式、State 里没有 `"__mode"` 字符串时比值都是 1.01。
全局变量换成表先被扫到的名字（`MTS`、`OBJS`）就是上面「先扫到表」的那种情况，独立审查量到的比值是 0.84，两组的范围分开。
第 i 张表用第 M − i + 1 个元表时范围也重叠。元表在建表时一起创建时范围重叠。
元表在建表时一起创建、每个元表换成十个字段时，修改后的中位数高 7% 到 13%：量过的四种写法里，表由局部变量持有的一种范围分开（高 13%），
字段名在运行时拼出来、表放在全局变量里、换一组字段名的三种范围重叠（高 8%、7%、10%）。换成空表时范围重叠。
上面两个字段的元表都各带一张自己的 `__index` 表（`{__index = {}, name = "c" .. i}`）。换成 20 万个元表共用一张 `__index` 表（`{__index = base, name = "c" .. i}`），其余不变，方向反过来
（修改前后各 6 个排列，每个排列执行三次取中位数，1 分钟 load 5.9 到 6.8；独立审查先量到的）：

| 元表的 `__index` | 回收器先扫到 | 修改前 | 修改后 | 中位数之比 | 两组的范围 |
|---|---|---|---|---|---|
| 各带一张 | 表 | 32.74 / 35.02 / 36.23 ms | 27.99 / 28.55 / 29.02 ms | 0.82 | 分开，修改后低 |
| 各带一张 | 元表 | 36.55 / 37.01 / 38.64 ms | 38.47 / 39.42 / 40.82 ms | 1.07 | 重叠（6 个排列都是修改后更慢） |
| 共用一张 | 表 | 23.27 / 24.12 / 24.40 ms | 23.63 / 23.78 / 23.95 ms | 0.99 | 重叠 |
| 共用一张 | 元表 | 27.09 / 27.62 / 27.90 ms | 23.78 / 23.94 / 24.77 ms | 0.87 | 分开，修改后低 |

所以「先扫到表时快两成、先扫到元表时慢一成」只对每个元表各带一张 `__index` 表的写法成立。
顺序、先后、字段个数和字段指向什么为什么带来这些差别没有拆开量过。
20 万次查找的代价可以从修改后的程序自己读出来：同样的堆、同样的创建顺序，两个字段、第一种顺序时查的一行中位数是 45.91 ms，不查的一行（State 里没有 `"__mode"`）是 41.98 ms；
十个字段、建表时一起创建时查的一行是 80.31 ms，不查的一行是 72.41 ms。
回收器先扫到元表的两种持有方式下，把同一个排列的程序里查的一行除以不查的一行，16 个排列的中位数是 1.08（16 个都大于 1）和 1.07（15 个大于 1）；
修改前的程序做同样的除法是 0.99 和 0.99。
十个字段的五行、空表的一行和「第 M − i + 1 个元表」一行与表里其余各行不是同一次量的，量法相同；对照的两行在那两次里是：元表在建表时一起创建、两个字段 27.03 / 27.45 / 28.12 ms 对 26.05 / 26.99 / 27.47 ms（重叠），
第 i 张表用第 i 个元表、回收器先扫到表 33.06 / 34.87 / 38.31 ms 对 27.82 / 28.37 / 29.14 ms（分开，比值 0.81）。
回收器先扫到元表的四行又是另一次量的，量法多一步：这种堆上同一个程序重复执行的结果相差很大（修改前同一个排列的三次执行最多差 15 ms），
所以每个排列的程序执行三次取中位数，表里是 16 个排列各自的中位数的最小值 / 中位数 / 最大值。
那一次的对照是第 i 张表用第 i 个元表、回收器先扫到表：33.40 / 34.65 / 39.51 ms 对 27.84 / 28.59 / 29.04 ms（分开，比值 0.83）。
官方靠元表上的「没有这个元方法」缓存位省掉这次查找，那个缓存位要在每次写表时清掉，望舒没有这个机制。

上面每张表各有一张元表的各行，元表都不带 `__mode`，量到的是查找落空的代价。每张表各配一张自己的弱表元表（`setmetatable({i}, {__mode = "v"})`，20 万张，元表在建表时一起创建、只有这一个字段）时查找命中，
修改后还要读模式字符串；这 20 万张表修改前后都是弱表，回收末尾都要各走一遍。修改前后各 6 个排列，每个排列的程序执行三次取中位数，表里是 6 个中位数的最小值 / 中位数 / 最大值，1 分钟 load 1.9 到 4.0：

| 堆（20 万张表，元表在建表时一起创建，只有一个字段） | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| `{__mode = "v"}` | 18.07 / 18.29 / 18.48 ms | 20.16 / 20.34 / 20.46 ms | 1.11 | 分开，修改后高 |
| `{__mode = "k"}` | 17.80 / 18.07 / 18.36 ms | 18.67 / 18.90 / 19.00 ms | 1.05 | 分开，修改后高 |
| `{__mode = "kv"}` | 18.09 / 18.27 / 18.51 ms | 18.22 / 18.55 / 18.77 ms | 1.02 | 重叠 |
| 对照：`{name = "v"}`（不是弱表），另有一张弱表 | 15.53 / 15.56 / 15.62 ms | 15.66 / 15.88 / 16.02 ms | 1.02 | 分开，修改后高 |
| 对照：`{name = "v"}`，State 里没有 `"__mode"` 这个字符串 | 15.37 / 15.60 / 16.18 ms | 14.33 / 14.67 / 14.92 ms | 0.94 | 分开，修改后低 |
| 对照：20 万张表共用一个 `{__mode = "k"}` | 9.73 / 9.88 / 9.98 ms | 8.00 / 8.12 / 8.29 ms | 0.82 | 分开，修改后低 |

前三行的差别不是模式的差别，是位置的差别。这种堆里一张表、它的数组块、它的元表、元表的节点块连着分配，合计正好 128 字节，所以 20 万对对象相对 64 字节缓存行的位置全都一样；
脚本在建表之前多分配或少分配几个字节，20 万对就一起挪动。上表的 `"v"`、`"k"` 两行，表的地址除以 64 余 56；`"kv"` 一行余 16（脚本从一个字符串里截出模式，`"v"` 和 `"k"` 这两个字符串在 State 里已经有了，`"kv"` 要新分配 24 字节）。
在建表之前先分配一个长度可调的字符串，把三种模式各放到七个位置上再量（修改前后各 6 个排列，每个排列每个位置执行两次取平均，1 分钟 load 1.9 到 3.6；格子里是 6 个排列的中位数，修改前 → 修改后，单位 ms，括号里是比值和两组的范围）。这件事是独立审查先量到的：

| 表的地址除以 64 的余数 | `{__mode = "v"}` | `{__mode = "k"}` | `{__mode = "kv"}` |
|---|---|---|---|
| 0 | 18.42 → 19.99（1.09，分开） | 17.96 → 18.67（1.04，分开） | 18.33 → 19.90（1.09，分开） |
| 8 | 18.30 → 19.95（1.09，分开） | 17.93 → 18.75（1.05，分开） | 18.30 → 20.06（1.10，分开） |
| 16 | 18.22 → 18.32（1.01，重叠） | 18.06 → 18.81（1.04，重叠） | 18.45 → 18.48（1.00，重叠） |
| 24 | 18.28 → 18.38（1.01，重叠） | 17.88 → 18.59（1.04，分开） | 18.29 → 18.52（1.01，重叠） |
| 32 | 18.35 → 18.38（1.00，重叠） | 17.88 → 18.73（1.05，分开） | 18.34 → 18.56（1.01，重叠） |
| 48 | 18.29 → 18.35（1.00，重叠） | 17.98 → 17.20（0.96，分开） | 18.39 → 18.48（1.00，重叠） |
| 56 | 18.25 → 20.35（1.11，分开） | 17.78 → 18.78（1.06，分开） | 18.24 → 20.19（1.11，分开） |

值弱和键值都弱的两种规律相同：余数是 0、8、56 时修改后高 9% 到 11%（6 个排列都高，范围分开，中位数多 1.6 到 2.1 ms），余数是 16、24、32、48 时是 1.00 到 1.01，范围重叠。
键弱的一种在六个位置上高 4% 到 6%（6 个排列都高，五个位置范围分开），余数是 48 时低 4%（6 个排列都低，范围分开）。修改前的耗时不随位置变（各格在 17.78 到 18.45 ms 之间）。
为什么是这几个位置没有查。元表的表头和它的节点指针在不在同一条缓存行解释不了它：表在余 48 的位置时两者分在两条缓存行，不慢；表在余 8 的位置时两者在同一条，慢。
元表不是弱表的两种对照不随位置变（另一次测量，各 6 个排列，量法相同，1 分钟 load 2.4 到 5.5；这段脚本里同样长度的填充在两个版本上落在不同的位置，按各自读到的位置对齐，两个版本都量到的位置各有六个）：`{name = "v"}`、State 里另有一张弱表时六个位置的比值是 1.00 到 1.03，范围都重叠
（上表这一行是 1.02、范围分开，这一次同一个位置上是 1.00）；State 里没有 `"__mode"` 这个字符串时六个位置都是 0.93 到 0.94，范围都分开。
所以多出来的时间只在「每张表各有一张带 `__mode` 的元表、并且表落在上面那几个位置」时出现，量到的最多一成一；20 万张弱表共用一个 `{__mode = "k"}` 的元表时修改后低 18%。共用的元表换成另外两种模式再量（另一次测量，各 6 个排列，每个排列量三遍取中位数，1 分钟 load 2.1 到 2.8）：
`"k"` 是 9.59 / 9.77 / 9.94 对 7.91 / 8.28 / 8.42 ms（0.85），`"v"` 是 9.97 / 10.04 / 10.31 对 8.98 / 9.22 / 9.33 ms（0.92），`"kv"` 是 9.93 / 10.04 / 10.17 对 9.01 / 9.18 / 9.39 ms（0.91），三种的范围都分开，修改后低 8% 到 15%。

一段不停分配、由阈值触发回收的脚本，量的是整段脚本的耗时：

| 堆 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 两组的范围 |
|---|---|---|---|---|
| 分配循环：`keep[i % 1000 + 1] = {i, "s" .. i}` 40 万次，重复 5 遍（整段脚本的耗时） | 552.16 / 560.08 / 663.15 ms | 550.43 / 569.35 / 616.84 ms | 1.02 | 重叠 |

这一行两组的范围重叠。它对函数的排列很敏感：修改前后各只构建一个程序时，独立审查量到修改后慢 7% 到 9%，我量到慢 5%，而回收的次数前后相同，结束时 `collectgarbage("count")` 读到的占用也相同。

**#354 清标志的位置。** 清在 `Collector.Collect` 的结尾，不是清在 `collectgarbage` 的 `collect` / `step` 分支里。两种做法对脚本没有区别，
区别在宿主的 `State.Collect()`：清在回收器里，宿主的 `Collect()` 也结束停止状态，与官方的 `lua_gc(L, LUA_GCCOLLECT, 0)` 相同；
池化复用时在归还点调一次 `Collect()`，脚本留下的停止状态就不会带给下一个借用者（比例等其余设置仍然沿用，[#353](https://github.com/Liam0205/wangshu/issues/353)）。
停止期间检查点不发起回收，所以走到 `Collect` 的只有明确要求的回收，清标志不会把脚本刚设的 `stop` 立刻抵消；
唯一的例外是终结器在回收过程中调用 `collectgarbage("stop")`，这次回收结束时它被清掉，官方在这种情况下也留不住。
`restart` 之后的回收时机（官方下一次分配就回收，望舒按原阈值继续）没有改。

**库表另有一份引用。** #367 改成每轮读 `__mode` 之后，`setmetatable(_G, mt)` 之后再写 `mt.__mode = "v"` 也让全局表成为弱值表（修改前只有直接写 `setmetatable(_G, {__mode = "v"})` 才是）。
这时只被全局表引用的东西下一轮回收就没有了，官方也一样（`print`、`pcall` 这些函数官方同样丢掉）；不同的是库表：官方的 `luaL_register` 把每张库表另存一份在注册表的 `_LOADED` 里，
`table`、`math`、`os`、`io`、`coroutine`、`debug` 都还在，望舒的库表原来只有全局表这一份引用，回收之后全是 nil（`string` 例外，字符串的公共元表引用着它）。
现在标准库注册每张库表时另外登记一次（`State.KeepLibTable`，`internal/stdlib` 的 `registerNamespaced` 调用），登记过的表是每轮回收的根，与官方的 `_LOADED` 起一样的作用；
脚本看不到这份登记（没有 `package.loaded`）。宿主用 `RegisterModule` 注册的表不登记：它每调用一次建一张新表，登记了就永远释放不掉。

**没有动的相邻问题。** `__mode` 里带 `\0` 时官方只看第一个 `\0` 之前的部分，望舒看整个字符串，仍在
[#355](https://github.com/Liam0205/wangshu/issues/355) 里等决定。

**官方测试套件。** `gc.lua` 在第 111 行（增量 step 的断言）截断，后面的弱表一段因此一直没有执行，其中第 166 行断言的正是「弱表不清字符串」。
这一段（第 118–200 行，到用 `newproxy` 的 userdata 一段之前）登记进 `resumeAt`，执行 115 次断言，与 `lua5.1` 执行同一段的次数相同；
修改前它在第 161 行失败。

**测试。**

- `internal/crescent`：`weak_strings_test.go` 五个（三种模式下数组部分的值、哈希部分的值、键都留下，条目还在、驻留表里的字符串个数也没有少；值死了的条目的字符串键活过这一轮；键死了的条目的字符串值不存活；
  另一张弱值表保着的字符串是已清条目的键时，两种先后顺序下都不被换掉；表后来变成强表时也一样）。`weak_mode_test.go` 六个（之后设置、之后去掉、共用元表、
  `__mode` 的各种取值、3000 张各有元表的表按各自的元表清理、回收之后三张表的表头里回收器专用的三位都是 0 而「有元表」那一位还在）。
- `internal/object`：`TestTableGetStr`（主位置、冲突链末尾、已删除的键、不存在的键、占位键、没有哈希部分的表、只有一个节点的表）。
- `internal/gc`：`TestCollect_EndsAStop`、`TestCollect_EndsAStopInTheGCPendingWord`（P3 的循环读的标志字跟着变）、`TestFindInterned`、
  `TestMarkMetatable_LooksOncePerCollection`（标完第一张表之后手工改掉元表的 `__mode`，同一轮里第二张表拿到的仍是第一次读到的；下一轮两张表都拿到新值），
  `TestClearWeakTables_RecordsOnlyTheUnsettledNodes`（一张弱值表有一个活条目和两个已清条目留下的节点，其中一个的字符串键由排在后面的另一张弱表保着：
  走完第一张表记下的正好是这两个节点，回看之后没人保着的那个键换成了占位值、表的 gen 变了，另一个键和活条目不动，记录清空而数组留着），
  `TestClearWeakTables_GivesBackAListThatGotTooLarge`（六种情况，站在三个数的两边，每种都是「前面已经连续若干轮用不到四分之一」之后再回收一次：前面 7 轮、容量 8192、这一轮没有用到的被释放，前面只有 6 轮的保留；
  容量正好 1024 的保留，1025 的释放；容量 4096、这一轮记了 1024 个节点的保留，记了 1023 个的释放。没有用到的四种是一次没有弱表的完整回收。
  用例里的 8 和 1024 是写死的数，不从 `unsettledKeysIdleRounds`、`minKeptUnsettledKeys` 两个常量推导，所以只改常量的值它也失败），
  `TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`（一轮记 4096 个节点、接着 7 轮什么都不记，重复两遍，数组一直留着；再来一轮什么都不记的，连续够 8 轮，数组被释放），
  `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`（容量 4096、前面已经 7 轮空闲，这一轮清条目而不记节点：清掉 1024 个字符串键条目的保留，并且轮数从头数起，之后再过 8 轮空闲才释放；清掉 1023 个的释放；清掉 1024 个数字键条目的释放，数字键的条目不留下要记的节点），
  `TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen`（被回看的节点分属两张弱表，两张表的 gen 都加一），
  `TestMarkRoots_DropsWhatAnUnfinishedCollectionListed`（手工在三个列表里各留一项，`markRoots` 之后三个列表都是空的）。
- `test/difftest`：`TestDiff_WeakTables` 十四段，每段记下 `lua5.1` 的输出并与本机的 `lua5.1` 核对，望舒按「普通回收 / 每个安全点都回收」两种方式各执行一遍。
  这十四段都是主 chunk，哪一层都不编译主 chunk，所以它们在三种构建上都由解释器执行。升层代码里的弱表由 `TestTiered_WeakTables`（P3 / P4 构建）覆盖：
  四个内核分别在升层代码里往弱值表存运行时拼出来的字符串、数弱键表里回收之后剩下的条目、经内联缓存读弱值表的两个字段、设置和去掉两张表共用的元表的 `__mode`，
  每个按「只用解释器 / 预热后强制升层 / 一开始就强制升层 / 降低阈值自动升层」四种方式执行，互相比较并与 `lua5.1` 比较，
  并要求预热后强制升层的那一遍进入升层代码的次数等于内核被调用的次数减一。把这个测试文件放到修改前的代码（`ffefb09`）上，四段在 P3、P4 上都失败。
  `TestDiff_GCStopEndedByCollectOrStep` 把 `stop` 之后可以跟的七种调用和「后面什么都不跟」的对照与 `lua5.1` 比较（差分 fuzz 的 prelude 把 `collectgarbage` 换成了桩，看不到它），
  `TestTiered_GCStopEndedByCollectOrStep` 在 P3 / P4 下让分配的循环在升层代码里执行，并断言进入了升层代码。
  原来固定 #348 差异的两个测试改成固定新的结果：`TestDiff_NextFromKeysHeldByWeakTables` 现在两边相同；`TestRemovedStringKeysOfWeakValuedTable`
  改名为 `TestRemovedStringKeysOfWeakTables`，加上了原来因为 #348 排除在外的 `"k"`、`"kv"` 两种模式。
  `TestDiff_NextFromKeysOfClearedEntries` 加上了 `"kv"` 模式：值被清掉的条目，它的字符串键在这种模式下由回收器标活、活过那一轮，之后与弱值表一样。
  `TestDiff_WeakTables` 第四段（遍历停在被清掉的条目上还能继续）不依赖这次修改，修改前也通过：循环变量自己引用着键。
  第十三段（全局表设成弱值表之后库表还在）把 `registerNamespaced` 里的 `KeepLibTable` 去掉就失败：两种写法下 `table`、`math`、`os`、`io`、`coroutine`、`debug` 都成了 nil。
  第十四段（库的全局名字赋成 nil、只剩一张弱值表引用着库表时库表还在）同样去掉就失败，成了 nil 的也是这六张；`string` 在两段里都还在，字符串的公共元表引用着它。
  第十一段（`__mode` 的各种取值）修改前也通过：取值的解析修改前就是对的，这一段防的是 `markMetatable` 把它解析错（变异表里「不是 nil 也不是字符串时把两位都置上」一行由它发现）。
  第十二段（弱键表的值引用自己的键、两张弱键表互为键值、串成链）修改前也通过：弱键表的值无条件标活，与官方 5.1 的 `traversetable` 相同，修改前后都是这样（07 §13.5）；这一段把它固定下来。
- `test/api`：`TestCollect_EndsAScriptsStop`（宿主的 `Collect()` 结束脚本留下的停止状态），P3 / P4 下另有 `…Compiled`。
- `test/luasuite`：`gc.lua:118-200`。

**变异核对。** 每行改一处代码，经 `go test -overlay` 施加（不动工作区的文件），在默认构建上运行
`./internal/gc/ ./internal/object/ ./internal/crescent/ ./test/difftest/ ./test/luasuite/ ./test/api/` 六个包，列出失败的顶层测试。
加了测试之后把整张表重跑一遍再替换。每个测试程序的超时设成 120 秒（`-timeout 120s`），不结束的测试记在那一行里。
最后两行（库表的登记）是后加的，改的文件在 `internal/crescent` 和 `internal/stdlib`，跑的包另加 `./internal/stdlib/ ./test/regression/ ./test/conformance/`。

| 改法（`internal/gc` 的 `sweep.go` / `mark.go` / `collector.go`，或 `internal/object` 的 `table.go` / `header.go`） | 失败的测试 |
|---|---|
| `deadOnWeakSide` 里字符串也算死（去掉标活和它后面的 `return false`） | `TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_WeakTables`、`TestOfficialSuite`、`TestOfficialSuiteHostTriggered`、`TestRemovedStringKeysOfWeakTables`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode`、`TestWeak_KeptStringStaysTheKeyOfAClearedNodeInAStrongTable`、`TestWeak_StringKeyOfAnEntryClearedForItsValue`、`TestWeak_StringsAreNotCleared` |
| `deadOnWeakSide` 里字符串不算死，但不标活（条目留下了，字符串照样被释放） | `TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_NextFromKeysOfClearedEntries`、`TestOfficialSuite`、`TestOfficialSuiteHostTriggered`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode`、`TestWeak_KeptStringStaysTheKeyOfAClearedNodeInAStrongTable`、`TestWeak_StringsAreNotCleared`；`TestRemovedStringKeysOfWeakTables` 不结束（到 120 秒的超时）；跳过它（`-skip`）之后，被它挡住的 `TestDiff_WeakTables` 也失败 |
| `clearWeakTable` 里走到「已清条目留下的、字符串还没标活的节点」时不等，马上把键换成占位值 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode` |
| `clearWeakTables` 里不回看记下来的节点（去掉对 `clearDeadStringKeys` 的调用，只把记录清空） | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`、`TestDiff_NextFromDebugNamesOfClearedEntries`、`TestDiff_NextFromFixedKeysOfClearedEntries`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_NextFromKeysOfClearedEntries`、`TestDiff_NextFromRuntimeHeldKeysOfClearedEntries`、`TestWeak_ClearedEntryAssignedNilKeepsItsMark`、`TestWeak_ClearedEntryDoesNotKeepItsStringKey`、`TestWeak_ClearedEntryKeepsItsMarkWhenRelinked`、`TestWeak_StringKeyOfAnEntryClearedForItsValue` |
| `clearWeakTable` 里走到这种节点时既不记下来也不换键 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromDebugNamesOfClearedEntries`、`TestDiff_NextFromFixedKeysOfClearedEntries`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_NextFromKeysOfClearedEntries`、`TestDiff_NextFromRuntimeHeldKeysOfClearedEntries`、`TestWeak_ClearedEntryAssignedNilKeepsItsMark`、`TestWeak_ClearedEntryDoesNotKeepItsStringKey`、`TestWeak_ClearedEntryKeepsItsMarkWhenRelinked`、`TestWeak_StringKeyOfAnEntryClearedForItsValue` |
| `clearDeadStringKeys` 回看时不看字符串的颜色，记下来的节点一律换键 | `TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode` |
| `clearDeadStringKeys` 换键之后不更新表的 gen | `TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes` |
| `clearDeadStringKeys` 结束时不清空记录（下一轮的 `markRoots` 会清空它，所以脚本看不出差别） | `TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes` |
| `clearDeadStringKeys` 从不释放记录用的数组 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| `clearDeadStringKeys` 每次都释放记录用的数组 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes` |
| `clearDeadStringKeys` 里「用到不足四分之一」改成「一个都没用到」 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge` |
| 同一处，改成「用到不足一半」 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge` |
| 同一处，「容量超过 1024」改成「容量超过 4096」 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge` |
| 同一处，连续 7 轮就释放 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| 同一处，连续 9 轮才释放 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| 同一处，一轮用不到四分之一就释放 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| 同一处，用够四分之一的一轮不把连续的轮数清零 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| 同一处，清掉的字符串键条目不计入这一轮用到的项数 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`（第一段） |
| `clearWeakTable` 里清掉的条目不管键是不是字符串都计数 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`（数字键的一段） |
| `markRoots` 开头不把清掉的条目数归零 | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`（第一段：之后空闲的各轮都被当成用到了 1024 项，数组不再释放） |
| 不动比较式，只把常量 `unsettledKeysIdleRounds` 从 8 改成 1、2、7、9（各一次） | `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate` |
| 不动比较式，只把常量 `minKeptUnsettledKeys` 从 1024 改成 512、4096（各一次） | `TestClearWeakTables_GivesBackAListThatGotTooLarge`；改成 4096 时还有 `TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne` |
| `clearDeadStringKeys` 只给第一张被回看的表更新 gen（`n.t != bumped` 改成 `bumped == 0`） | `TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen` |
| `clearWeakTables` 在这一轮没有弱表时提前返回（不经过 `clearDeadStringKeys`） | `TestClearWeakTables_GivesBackAListThatGotTooLarge` |
| `markRoots` 开头不清空 `weakList`、`unsettledKeys`、`deadKeyList` | `TestMarkRoots_DropsWhatAnUnfinishedCollectionListed` |
| `clearWeakTable` 里键已经死了也照样看值（值是字符串就被标活） | `TestWeak_StringValueOfAnEntryClearedForItsKey` |
| `clearWeakTable` 里弱侧的字符串键不算死，但不标活 | `TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_NextFromKeysOfClearedEntries`、`TestWeak_StringsAreNotCleared`；`TestRemovedStringKeysOfWeakTables` 不结束（到 120 秒的超时；单独运行两次也都不结束，打印出来的调用栈停在回收器的 `scanTable` 里）；跳过它之后 `TestDiff_WeakTables` 也失败 |
| `clearWeakTable` 里哈希部分弱侧的字符串值不算死，但不标活 | `TestDiff_WeakTables`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode`、`TestWeak_KeptStringStaysTheKeyOfAClearedNodeInAStrongTable`、`TestWeak_StringsAreNotCleared` |
| `clearWeakTable` 里数组部分的字符串值不算死，但不标活 | `TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestDiff_NextFromKeysHeldByWeakTables`、`TestDiff_WeakTables`、`TestWeak_StringsAreNotCleared` |
| `sweep` 里留下来的对象不清回收器专用的三位（去掉 `ClearScratchFlags`） | `TestDiff_WeakTables`、`TestMarkMetatable_LooksOncePerCollection`、`TestWeakMode_NothingLeftInTheHeaders`、`TestWeakMode_SetAfterTheMetatable` |
| `markMetatable` 里不置 `TableFlagModeKnown`（每张表都重新读元表的 `__mode`） | `TestMarkMetatable_LooksOncePerCollection` |
| `markMetatable` 里读到的模式不写进元表的表头（去掉 `h = object.SetFlags(h, flags)`） | `TestMarkMetatable_LooksOncePerCollection` |
| `markMetatable` 里不标记元表（不改颜色、不进灰色栈） | 23 个：`TestMarkMetatable_LooksOncePerCollection`、`TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`、`TestWeakMode_NothingLeftInTheHeaders`、`TestWeakMode_SetAfterTheMetatable`、`TestWeak_StringValueOfAnEntryClearedForItsKey`、`TestWeak_StringsAreNotCleared`、`TestGCStress_AllocHeavy`、`TestOfficialSuite`、`TestOfficialSuiteHostTriggered`、`TestTableForeach_PanicInCallbackReleasesTheValue`，其余 13 个是用到元表的差分测试（`TestDiff_WeakTables`、`TestDiff_ClearWhileTraversing` 等） |
| `markMetatable` 里元表进了灰色栈，但改过的表头不写回（去掉末尾的 `SetHeader`） | `TestMarkMetatable_LooksOncePerCollection` |
| `markMetatable` 里 `__mode` 不是 nil 也不是字符串时把两位都置上 | `TestDiff_WeakTables`、`TestWeakMode_Values` |
| `object.FlagScratchMask` 从 `0xE` 改成 `0xF`（把各类型私有的第 0 位也算成回收器专用） | 34 个：回收过一次之后，留下来的对象的第 0 位都被清掉（表和 userdata 的「有元表」、闭包的「宿主函数」、upvalue 的「已关闭」），用到这些对象的差分、压力、API 和官方套件测试都失败（`TestGC_CollectMidExecution`、`TestDiff_RandomScripts`、`TestGCStress_SeedCorpus`、`TestOfficialSuite` 等）；`internal/crescent` 在 `TestFinalizer_GCRunsUserDataGC` 上 panic，这个包里排在它后面的测试没有执行。`table.go` 里的编译期断言只管模式位在不在掩码里，拦不住这一种 |
| `markRoots` 里把 `c.modeKey = c.findInterned(modeName)` 改成 `c.modeKey = 0` | 37 个：`TestWeakMode_*` 5 个、`TestWeak_*` 13 个、`TestMarkMetatable_LooksOncePerCollection`、`TestClearWeakTables_RecordsOnlyTheUnsettledNodes`、`TestClearWeakTables_GivesBackAListThatGotTooLarge`、`TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate`、`TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne`，其余是用到弱表的差分和 API 测试（`TestDiff_WeakTables` 等），以及 `internal/crescent` 里用一张弱值表作探针的 `TestDeadKey_ObjectDiesAndKeyIsReplaced`；另外 `TestOfficialSuite` 的 `closure.lua` 不结束（到 120 秒的超时，同一个包里排在它后面的测试因此没有执行） |
| `object.TableGetStr` 里把沿冲突链前进的 `i = int32(a.WordAt(base + 16))` 改成 `i = -1` | `TestDiff_WeakTables`、`TestTableGetStr` |
| `object.TableGetStr` 里把比较键的条件改成恒真 | `TestDiff_WeakTables`、`TestTableGetStr` |
| `Collect` 结尾去掉 `c.stopped = false` | `TestCollect_EndsAScriptsStop`、`TestCollect_EndsAStop`、`TestCollect_EndsAStopInTheGCPendingWord`、`TestDiff_GCStopEndedByCollectOrStep` |
| `Collect` 结尾把 `c.stopped = false` 挪到 `c.updateGCPending()` 之后 | `TestCollect_EndsAStopInTheGCPendingWord` |
| `SetPause` 里加一行 `c.SetStopped(false)` | `TestDiff_GCStopEndedByCollectOrStep` |
| `internal/crescent` 的 `visitExtraRefs` 不扫登记的库表 | `TestDiff_WeakTables`（第十三、十四段） |
| `internal/stdlib` 的 `registerNamespaced` 不登记库表 | `TestDiff_WeakTables`（第十三、十四段） |

施加的办法：把改过的文件另存一份，写一个 overlay 文件 `{"Replace": {"<仓库里那个文件的绝对路径>": "<改过的那一份的路径>"}}`，然后执行
`go test -overlay <overlay 文件> -count=1 <上面六个包>`。停止开关的三行在 P3、P4 构建下（加 `-tags "wangshu_p3 wangshu_profile"` 或 `"wangshu_p4 wangshu_profile"`）也跑过：
「去掉 `c.stopped = false`」另外使 `TestTiered_GCStopEndedByCollectOrStep` 和 `TestCollect_EndsAScriptsStopCompiled` 失败，
「`SetPause` 里加一行」另外使 `TestTiered_GCStopEndedByCollectOrStep` 失败，「挪到 `updateGCPending()` 之后」仍然只有 `TestCollect_EndsAStopInTheGCPendingWord` 一个失败
（循环里每次分配都会重新同步那个标志字，脚本层面看不出这一处先后）。
「字符串也算死」和「留下来的对象不清回收器专用的三位」两行在 P3、P4 构建下也跑过，各自另外使 `TestTiered_WeakTables` 失败：前一种是存字符串、数条目、读字段的三段，后一种是设置 `__mode` 的一段。
「不回看记下来的节点」一行在 P3、P4 构建下失败的测试与默认构建相同。
`clearWeakTable` 判断条目时 `w.weakKey &&`、`w.weakVal &&` 两个条件去掉之后没有测试失败，这是等价的改法：强的一侧在标记阶段都标过，不会是死白；留着它们只是不去读强的一侧。

过程记录见 [#348、#367、#354 复盘](../../../llmdoc/memory/reflections/2026-11-29-issue348-367-354-weak-tables-and-stop.md)。

## 2026-11-30：`==` 查找 `__eq`、算术处理器、`#userdata` 三处按官方的规则（#389、#390、#391）

三处都是修 P4 的 [#388](https://github.com/Liam0205/wangshu/issues/388)（原生 `==` 不调用 `__eq`）时对照 `lvm.c` 读解释器发现的，默认构建就出现。解释器和 P3、P4 的宿主助手共用 `__eq` 和算术元方法的相关实现。`__len` 的类型判断分别在解释器和宿主助手中实现，两处都用 `metaFieldOfValue` 查找处理器，再用 `callMetaHandler` 调用。
规则写在 [07](./07-metatables-metamethods.md) §2.4、§7、§9.1。

| issue | 修改前 | 官方 5.1.5 | 改动 |
|---|---|---|---|
| [#389](https://github.com/Liam0205/wangshu/issues/389) | `==` 只在两个操作数都是表时查 `__eq`，并且要求处理器是函数、两边的处理器逐位相同 | 两个 userdata 也查；处理器是什么值都调用；两张元表是同一张时直接用它的 `__eq`，否则两个处理器按 rawequal 比较 | `execute.go` 新增 `eqHandler`（照 `get_compTM` 写）和 `eqByHandler`（取到处理器就交给 `callMetaHandler`）；解释器主循环的 EQ 和 `doCompare` 的 EQ 一支（升层代码的宿主助手用）都经后者 |
| [#390](https://github.com/Liam0205/wangshu/issues/390) | 算术元方法的处理器不是函数时报 `attempt to call a <type> value`，带 `__call` 的表也报 | 处理器经普通的调用执行，带 `__call` 的表被调用 | `meta.go` 的 `arithMeta` 去掉对处理器类型的判断；不能调用的值仍然报同一句话，由 `callMetaHandler` 报 |
| [#391](https://github.com/Liam0205/wangshu/issues/391) | `#` 对字符串和表以外的值直接报错 | 先查 `__len`，处理器收到操作数和 nil | `execute.go` 的 LEN 一支和 `gibbous_host.go` 的 `Len` 在报错之前查 `__len` |

脚本里拿得到的带元表的 userdata 是 `io` 库的文件句柄（`getmetatable(io.stdout)` 返回它们共用的元表），以及宿主经 `NewUserdata` 创建的。
数字、nil、布尔值、函数的类型级元表要靠 `debug.setmetatable`，望舒没有这个函数，所以 `#` 对这些类型仍然直接报错，与官方在没有设置类型级元表时相同。

**其他元方法没有这两类问题。** 修之前在文件句柄和表上逐个比较过：`__lt`、`__le`、`__concat`、`__unm`、`__call`、`__newindex` 的处理器是带 `__call` 的表、数字、字符串、布尔值时，望舒与 `lua5.1` 的结果相同；
文件句柄上的 `__lt`、`__le`（含没有 `__le` 时用 `__lt`）、`__add`、`__concat`、`__unm`、`__call` 也相同。

**下标报错说的是处理器时不带变量名。** 对照时还找到一处报错文字的差别：`__index` 或 `__newindex` 的链走到一个不能再取下标的处理器时，官方报 `attempt to index a userdata value`，
不带变量名（`luaG_typeerror` 拿到的是处理器，它不在寄存器里）；望舒在处理器与操作数类型相同时会按操作数补上变量名，报成 `attempt to index local 'a' (a userdata value)`。
类型相同又不能取下标，只有「操作数是 userdata，处理器是另一个不能取下标的 userdata」这一种：处理器没有元表，或者有元表而元表里没有 `__index`（写入时是 `__newindex`）。
脚本造不出来：脚本拿得到的 userdata 是 `io` 库的文件句柄，它们共用一张元表，拿一个句柄作另一个的处理器时查到的还是同一个 `__index`，结果是 `loop in gettable`（官方相同）；只有宿主创建的 userdata 走得到。
现在 `indexWithMeta` / `setIndexWithMeta` 报这个错时记下它说的是不是处理器（`indexTypeErr`），`enhanceIndexErr` 对处理器不补名字。
`internal/crescent` 的 `TestIndexErrorAboutAHandlerHasNoVariableName` 八段：读、写、方法查找各两段，处理器分别是没有元表的 userdata 和元表是空表的 userdata，另外两段是操作数自己不能取下标（照旧带变量名）；
去掉 `enhanceIndexErr` 里的判断，前六段失败。

**字符串的元表没有 `__index` 时取下标报错（[#410](https://github.com/Liam0205/wangshu/issues/410)）。** 同一次对照里找到的另一处：`getmetatable("").__index = nil` 之后，`s.y` 返回 nil，
`s:upper()` 报 `attempt to call method 'upper' (a nil value)`；官方两处都报 `attempt to index local 's' (a string value)`。`indexWithMeta` 字符串那一支查不到 `__index` 时返回 nil，
而官方的 `luaV_gettable` 只对表这样做，别的类型查不到处理器就是类型错误。现在与 userdata 那一支一样报错：字符串是指令的操作数时带变量名，是链上走到的处理器时
（例如 `setmetatable({}, {__index = "s"})`）不带。写入一侧原来就报错。master 上就有，三种构建相同。

**P3 上多出来的四个入口。** `#userdata`、两个 userdata 的 `==`、处理器是带 `__call` 的表的算术、`__eq` 是带 `__call` 的表的两张表的 `==`，修改前不调用处理器，现在调用。
P3 在处理器返回时刷新值栈基址（#394），同一函数重入时使用独立执行入口（#399）。
在 `8c3ea13` 与本分支上分别运行四组 `eq` 和两组 `callable_eq` 用例，覆盖编译调用后的回调、值栈搬迁、处理器再次进入当前函数和再次进入调用方。
基线的 P3 上只有 `callable_eq` 两项失败，P4 上六项都失败。本分支的 P3、P4 六项都通过。两组重入测试里，`__eq` 是函数或带 `__call` 的表时，返回值分别都是 `20、420` 和 `40、1680`。

**验证。** `test/difftest` 的 `TestDiff_MetamethodLookup`（每种构建）五十四个内核与 `lua5.1` 比较：三十四个 `==` / `~=`（十四个是处理器不会被调用的操作数组合，例如两个数字、同一张表、表和别的类型、只有一边有元表；
二十个是两张带元表的表或者两个 userdata，包括处理器是带 `__call` 的表、数字、`false`，同一张元表里放 NaN，两张元表各放 NaN、一张放 `0` 一张放运行时算出来的 `-0`）、四个算术、八个取长度、八个对字符串取下标
（字符串的元表没有 `__index` 时读和方法查找，字符串作别的表的处理器时读和方法查找，`__index` 是函数、是另一个字符串、是字符串库，以及一张没有 `__index` 的表作对照）。
对字符串取下标的内核前三次调用时操作数是一张表，第四次调用里才换成要测的值：P4 要等函数里每个表访问的内联缓存都命中过才编译这个函数，一上来就给字符串的话内核留在解释器里。
`TestTiered_MetamethodLookup`（P3、P4）用同一批内核按四种升层方式执行。把 `execute.go`、`meta.go`、`gibbous_host.go` 三个文件换回修改前的内容（`go test -overlay`），
默认构建下十九个内核与官方不同（八个 `==`、两个算术、五个取长度、四个对字符串取下标），P3、P4 构建下也是这十九个，各种升层方式都与解释器一样错。

**变异**（默认构建，`./internal/crescent/ ./test/difftest/ ./test/regression/ ./test/api/ ./test/luasuite/ ./test/conformance/`；P4 构建下再加上 `./internal/gibbous/jit/peroptranslator/`，这个包在默认构建和 P3 构建下没有文件。每行改一处，经 `go test -overlay` 施加）：

| 改法 | 失败的测试 |
|---|---|
| `eqHandler` 不处理两个 userdata | `TestDiff_MetamethodLookup` 两段（userdata 的 `__eq` 是函数、是数字） |
| `eqHandler` 不处理两张表 | `TestDiff_MetamethodLookup` 十二段、`TestDiff_FeatureProbes`（`probe_meta_eq`）、`TestDiff_RandomScripts` |
| 两张元表是同一张时仍然比较两个处理器 | `TestDiff_MetamethodLookup` 一段（同一张元表里放 NaN） |
| 两个处理器按位比较，不按 rawequal | `TestDiff_MetamethodLookup` 两段（两张元表各放 NaN；一张放 `0` 一张放 `-0`） |
| 两个处理器按位比较，只把 NaN 另外算作不相等 | `TestDiff_MetamethodLookup` 一段（一张放 `0` 一张放 `-0`） |
| 不比较两个处理器，第二个不是 nil 就用第一个 | `TestDiff_MetamethodLookup` 两段（两个不同的函数、两张元表各放 NaN）、`TestDiff_FeatureProbes`（`probe_meta_eq_different_mt`） |
| 不看第二个操作数的元表 | `TestDiff_MetamethodLookup` 三段（上一行的两段，加上只有第一张表有元表）、`TestDiff_FeatureProbes`（同上） |
| 处理器不是函数就当成没有 | `TestDiff_MetamethodLookup` 七段 |
| 处理器收到的两个实参对调 | `TestDiff_MetamethodLookup` 三段 |
| 处理器的返回值必须是 `true` 才算相等 | `TestDiff_MetamethodLookup` 一段（返回 `0, false, nil`） |
| 查不到处理器时算作相等 | `TestDiff_MetamethodLookup` 七段、`TestDiff_FeatureProbes`、`TestDiff_StdlibNames`、`TestReadmeListsOnlyAbsentNames`、`TestIOHandles_MatchPUC` |
| 主循环的 EQ：同一个对象也去查处理器 | `TestDiff_MetamethodLookup` 两段（同一张表、同一个 userdata 比较两次）、`TestDiff_CornerProbes`、`TestDiff_StdlibNames`、`TestDebugLibrary_MatchPUC`、`TestLoadReturnsTheReadersErrorValue`、`TestOfficialSuite`、`TestOfficialSuiteHostTriggered` |
| 主循环的 EQ：只有两张表去查处理器 | `TestDiff_MetamethodLookup` 两段（两个 userdata） |
| 主循环的 EQ：只有两个 userdata 去查处理器 | `TestDiff_MetamethodLookup` 十二段、`TestDiff_FeatureProbes`、`TestDiff_RandomScripts` |
| 主循环的 EQ：从不查处理器 | `TestDiff_MetamethodLookup` 十四段、`TestDiff_FeatureProbes`、`TestDiff_RandomScripts` |
| 主循环的 EQ：自己判定的都算不相等（位相同也是） | 四个包里二十五个测试，其中 `TestDiff_MetamethodLookup` 三段、`TestOfficialSuite` |
| `arithMeta` 恢复对处理器类型的判断 | `TestDiff_MetamethodLookup` 两段 |
| 解释器的 LEN 不查 `__len` | `TestDiff_MetamethodLookup` 五段 |
| 解释器的 LEN 把操作数传两次 | `TestDiff_MetamethodLookup` 一段（处理器检查第二个实参是 nil） |
| 解释器的 LEN 只传一个实参 | `TestDiff_MetamethodLookup` 一段（处理器检查实参个数是 2） |
| 字符串查不到 `__index` 时返回 nil | `TestDiff_MetamethodLookup` 四段 |
| 字符串的下标报错总是不带变量名 | `TestDiff_MetamethodLookup` 两段（操作数是字符串的读和方法查找） |

同样二十二行在 P3、P4 构建下另外使 `TestTiered_MetamethodLookup` 的同一些段失败；「同一个对象也去查处理器」一行在两个升层构建下还使 `TestTiered_ClosureAtTheEndOfABlock` 失败；
P4 构建下前两行、第六、第七行和「查不到处理器时算作相等」一行还使 `TestPJ10_EqOnObjectsAsksForTheMetamethod` 失败，第二行还使 `TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` 失败。
宿主助手这一侧（升层代码经它们走到解释器的代码，默认构建里没有调用者）的三种改法只在 P3、P4 构建下有测试失败：
`doCompare` 的 EQ 一支（宿主助手 `Compare`、`Eq` 用它）从不查处理器时，`TestTiered_MetamethodLookup` 十四段，P4 下另有 `TestPJ10_EqOnObjectsAsksForTheMetamethod` 和 `TestSeg2SegDeoptRedo_EqNeedsTheMetamethod`；
`Len` 不查 `__len` 时 `TestTiered_MetamethodLookup` 五段，只传一个实参时一段。
另有六种改法没有测试失败，都是等价的改法，留着的原因各不相同：

- 主循环的 EQ 去掉「两个操作数的类型相同」这个条件，或者 `doCompare` 的 EQ 一支去掉查处理器之前对类型的判断：类型不同、或者不是表也不是 userdata 的一对交给 `eqHandler`，它同样回答没有处理器。
  这两处判断是为了省掉那一次函数调用（见下面「耗时」）。
- 主循环的 EQ、LEN 调用处理器之后各有三行重新取当前帧、原型和指令数组，去掉它们；或者 `lenByHandler` 写结果时用传进来的帧指针、不重新取：`currentCI` 总是返回同一个地址，处理器返回之后当前帧还是原来那个函数的帧。
  留着是为了与旁边 `UNM`、算术的写法一致。
- 字符串的下标报错改成总是按操作数处理（不标成处理器）：字符串作处理器时，指令的操作数不会也是字符串
  （所有字符串共用一张元表，处理器是字符串时查到的还是同一个 `__index`，结果是 `loop in gettable`），而 `enhanceIndexErr` 只在报错的类型与操作数的类型相同时才补名字；这个标记留着是为了与 userdata 一支的写法一致。

**耗时。** 量过的十四段脚本里，九段变快（范围分开），四段范围重叠，一段变慢：两个 userdata 的 `==` 现在要查 `__eq`，是修复本身的代价。量法：amd64，`GOMAXPROCS=1`，修改前（这组修复下面的那个提交）后各构建 12 个函数排列不同的默认构建测试程序（`go test -c -ldflags=-randlayout=N`），
每个程序里每段脚本在 9 个新建的 State 上各执行一遍取中位数，两个版本交替；每段脚本单独启动一次程序；表里是 12 个程序的最小值 / 中位数 / 最大值，单位 ms；量的时候 1 分钟 load 是 6.7 到 7.7。前三行和第八到十一行的内核是
`local function K(a, b, n) local c = 0 for i = 1, n do if a == b then c = c + 1 end end return c end`，主块里 `for k = 1, 20 do r = K(A, B, N) end`。

| 脚本 | 修改前 | 修改后 | 两组的范围 |
|---|---|---|---|
| 两个数字（`K(1, 2, 1000000)`） | 183.55 / 186.26 / 189.85 | 186.81 / 186.88 / 187.37 | 重叠 |
| 两个不同的字符串（`K("left", "right", 1000000)`） | 276.10 / 278.75 / 280.85 | 194.04 / 194.50 / 194.88 | 分开，修改后低 30% |
| 两个不同的函数（`K(print, type, 1000000)`） | 275.66 / 278.98 / 280.84 | 194.12 / 194.45 / 195.03 | 分开，修改后低 30% |
| 一个字符串对 `nil` 和 `false`：循环体是 `if a ~= nil then c = c + 1 end if a == false then c = c - 1 end`，50 万次，重复 20 遍 | 272.15 / 272.57 / 530.15 | 225.65 / 227.25 / 253.59 | 分开，修改后低 17% |
| 数字对 `nil`、数字对字符串、字符串对 `false` 连着三个比较（`a` 是 `5`，`b` 是 `"5"`）：循环体是 `if a ~= nil then c = c + 1 end if a == b then c = c - 1 end if b ~= false then c = c + 1 end`，30 万次，重复 20 遍 | 218.65 / 219.87 / 221.88 | 181.20 / 185.19 / 200.14 | 分开，修改后低 16% |
| 一个字符串对两个字符串常量（`b` 是 `"5"`）：循环体是 `if b == "x" then c = c + 1 end if b ~= "5" then c = c + 1 end`，50 万次，重复 20 遍 | 198.02 / 198.95 / 201.22 | 124.12 / 125.55 / 126.23 | 分开，修改后低 37% |
| 在 64 个字符串里用 `==` 线性查找最后一个，5000 遍，重复 20 遍 | 329.11 / 330.59 / 331.46 | 305.94 / 307.51 / 308.41 | 分开，修改后低 7.0% |
| 两张没有元表的表（`K({}, {}, 1000000)`） | 444.74 / 447.16 / 453.13 | 357.11 / 357.97 / 360.03 | 分开，修改后低 20% |
| 同一个类的两个实例，元表里没有 `__eq`（`N` 是 10 万） | 172.97 / 173.33 / 174.54 | 99.58 / 99.90 / 100.20 | 分开，修改后低 42% |
| 同上，元表里有 `__eq`（返回 `true`） | 310.38 / 315.23 / 356.38 | 241.40 / 244.44 / 257.44 | 分开，修改后低 22% |
| 两个文件句柄（`K(io.stdout, io.stderr, 100000)`；它们共用的元表里没有 `__eq`） | 27.55 / 27.91 / 28.02 | 93.87 / 94.27 / 94.52 | 分开，修改后是 3.4 倍 |
| 沿 `next` 字段走一圈 1000 张没有元表的表，`while n ~= start`，500 圈，重复 20 遍 | 421.35 / 422.47 / 423.13 | 373.41 / 375.63 / 640.76 | 重叠，修改后的中位数低 11% |
| `__add` 是函数的两张表相加 10 万次，重复 20 遍 | 296.67 / 298.94 / 342.26 | 297.04 / 298.60 / 306.20 | 重叠 |
| 对一张表和一个字符串取长度各 50 万次，重复 20 遍 | 334.55 / 335.31 / 335.59 | 332.02 / 333.41 / 339.03 | 重叠，修改后的中位数低 0.6% |

标「重叠」的四行：

- 两个数字：12 个排列里 7 个是修改后高，中位数高 0.3%；另一次 12 个排列是 8 个高、高 0.8%，范围也重叠。两个数字的比较在主循环里走的还是原来那几条指令。
- 走一圈表：修改后有 11 个排列在 373.4 到 378.2 之间，排列 41 是 640.76。这个排列上同一个进程里各个 State 的耗时不一样（15 个新建的 State 从 378 到 644 ms），与这组修复无关，见下面最后一段。另一次 12 个排列是 421.69 / 422.75 / 423.73 对 373.44 / 375.12 / 377.25，范围分开。
- `__add` 的一行：修改前有两个排列是 328 和 342，其余 296.7 到 305.6；修改后 12 个排列都在 297.0 到 306.2 之间，6 个比同一排列的修改前高。
- 取长度：12 个排列里 10 个是修改后低。

「字符串对 `nil` 和 `false`」一行修改前的最大值 530.15 也是一个排列（排列 33）上的，其余 11 个在 272.15 到 291.08 之间。

两个文件句柄的一行是 [#389](https://github.com/Liam0205/wangshu/issues/389) 的修复带来的：修改前两个 userdata 的 `==` 不查元表，现在每次比较按名字查一次 `__eq`，200 万次比较每次约多 33 纳秒。
脚本拿得到的 userdata 只有 `io` 库的文件句柄，它们共用一张没有 `__eq` 的元表，所以这一行量的正是「查了、没有」的代价；按名字查找里重新驻留名字的那一部分登记在 [#423](https://github.com/Liam0205/wangshu/issues/423)。

变快的来源有两处。比较两张表的四行，是因为 `eqHandler` 直接读两个操作数的元表引用：修改前对每个操作数各调一次按名字查元方法的函数，没有元表时也要进去一趟，有元表时两边各驻留、各查一次 `"__eq"`；
现在没有元表时读一个字就结束，两个操作数共用一张元表时只查一次。其余几行，是因为不是两个数字的 `==` 现在由解释器主循环自己判定：两个值的位相同就是相等（字符串是驻留的），位不同而又不是「两张表或者两个 userdata」就是不相等，
都不发生函数调用；修改前每一次这样的比较都调一次 `doCompare`。`s == "x"`、`x ~= nil` 是脚本里最常见的比较。
把这个判断放在 `doCompare` 里、主循环照旧每次调它的写法也量过（6 个排列，量法同上；那一次修改前的两行是 218.87 / 220.44 / 230.19 和 198.11 / 198.90 / 200.14）：连着三个比较的一行是 224.94 / 230.46 / 237.03，比修改前高 4.5%，6 个排列都高；字符串对两个常量的一行是 202.18 / 202.96 / 217.60，高 2.0%，范围分开；
同一次测量里放在主循环里的写法是 189.19 / 189.77 / 190.94 和 124.47 / 125.66 / 127.72。升层代码的宿主助手 `Compare`、`Eq` 仍然经 `doCompare`，它的 EQ 一支与主循环共用 `eqByHandler`。

`#` 调 `__len` 的那一段是单独的函数（`lenByHandler`），不写在主循环里。写在里面的版本，每圈都调用元方法处理器的循环（处理器是 Lua 函数时每次调用都重新进入主循环）量到慢一点：
`__add` 的一行，20 个排列上写在里面是 297.96 / 300.67 / 312.18，挪出去是 295.01 / 298.28 / 337.99，16 个排列是挪出去更低；另一次 12 个排列是 297.75 / 301.67 / 351.50 对 295.95 / 299.04 / 308.64，10 个排列更低。
写在里面的版本与修改前比，54 个排列里 36 个更高，中位数高 0.8%（不算下一段说的偏慢的排列）；挪出去之后，三次测量一共 44 个排列里 17 个比修改前高。
编译器报告的主循环局部变量区，修改前 400 字节，写在里面 424 字节，挪出去 408 字节；差别是不是它带来的没有单独验证。
这个选择在另外几行上有相反方向的影响，同一次三个版本的测量里（12 个排列，1 分钟 load 6.8 到 22.7）：两个字符串、两个函数的两行，挪出去是 194.43 和 194.66，写在里面是 186.42 和 186.50，高 4.3% 和 4.4%，范围分开；「字符串对 `nil` 和 `false`」高 5.3%，12 个排列里 11 个；
连着三个比较、字符串对两个常量的两行低 1.6% 和 1.7%，其余各行相差不超过 1.2%。这几行执行的 `==` 那一段指令在两个版本里逐条相同（对过编译器输出的汇编），差别来自这段代码在主循环里的位置；两种写法都比修改前低三成。
取「挪出去」是因为它没有哪一行比修改前慢。

量的过程中碰到一类与这组修复无关的现象，修改前后都有：同一段脚本在个别函数排列上整个偏慢（`__add` 的一行，54 个排列里修改前有 5 个是 312 到 374 ms，其余的中位数 299 ms），
或者在同一个进程里的个别 State 上偏慢（上面走一圈表的排列 41；修改前「字符串对 `nil` 和 `false`」的排列 33 上 15 个 State 是 271 到 522 ms）。改 `GOGC`、改进程环境的大小都不消失，原因没有查明，
登记在 [#422](https://github.com/Liam0205/wangshu/issues/422)。所以上面各行都看 12 个排列的中位数和每个排列的方向，一两个排列的结果不能代表一个版本。

## 2026-11-30：方法名的常量下标放不进 RK 操作数时，方法调用查不到方法（#400）

- **现象**：一个函数的常量超过 256 个之后，方法调用 `obj:name(...)` 的方法名如果是第 257 个或者更靠后的常量，调用报 `attempt to call method '?' (a nil value)`，官方 `lua5.1` 正常执行。
  三种构建都一样（缺陷在前端生成的字节码里），从 2026-06-11 前端的第一个提交起就有。[#400](https://github.com/Liam0205/wangshu/issues/400) 里的脚本用一个 256 个数字的表构造式占住常量表前面的位置，
  后面的 `("abc"):upper()`、`o:get("x")`、`s:len()` 全部报这个错。真实的脚本里，一个大的顶层代码块或者很长的函数（数据表、配置、生成出来的代码）用到的字符串和数字超过 256 个之后，
  后面第一次出现的方法名都会碰到。是给 P3 的 #399 量内存时碰到的：探测脚本的顶层代码块里有 8300 个函数名，最后一行的 `tostring(v):sub(1, 60)` 报了这个错。
- **原因**：`SELF A B C` 先执行 `R(A+1) := R(B)`，再用 `RK(C)` 作键去查方法（官方 `lvm.c` 和望舒的解释器、P3 和 P4 的助手都是这个顺序）。常量下标不小于 256 时放不进 RK 操作数，
  方法名要先用 `LOADK` 装进一个寄存器。`exprMethodCall` 先给方法名取操作数、发射 `SELF`，之后才把 `R(A+1)` 记为占用，所以方法名被装进 `R(A+1)`，
  执行时先被接收者盖掉，查的是「以接收者自己为键」的字段，得到 nil。官方 `luaK_self` 先占住 `R(A)`、`R(A+1)` 两个寄存器再取操作数，方法名落在 `R(A+2)`。
- **修法**：`exprMethodCall` 在给方法名取操作数之前先占住 `R(A+1)`，发射 `SELF` 之后释放方法名占的寄存器（第一个实参接着用它）。顺序与 `luaK_self` 一致，规则写在
  [04](./04-frontend-parser-codegen.md) §7.2。
- **别的指令没有这个问题**：带 RK 操作数的其余指令（算术、比较、`GETTABLE`、`SETTABLE`）都是先读完操作数再写结果，操作数装进哪个空闲寄存器都可以。
  前端里调用 `exp2RK` 的另外十一处（下标的键、算术和比较的两个操作数、表构造式里的键和值、赋值的右边）逐个看过，它们发射的指令都不在读操作数之前写寄存器。
  用 62 段脚本核对过（31 种写法，各在顶层代码块里和在一个函数里放一遍，前面垫 300 个常量；写法包括算术、比较、表字段读写、表构造式、连接、逻辑运算、全局变量、数值 for、多重赋值、闭包和各种方法调用）：
  62 段里有方法调用的是 28 段（14 种写法）。修改前与 `lua5.1` 不同的是其中 22 段；另外 6 段的方法调用写在内层函数里，内层函数自己的常量不到 256 个，修改前就相同。
  修改后默认构建、P3、P4（默认阈值和强制升层）下 62 段全部相同。
  把 `luac5.1 -l` 的指令清单与望舒前端生成的逐条比较（官方测试套 15 个文件、基准脚本 9 个和上面的 62 段，共 86 个文件、427 个函数、63 条 `SELF`）：
  每条 `SELF` 的 `A` 和 `C`、每个函数的寄存器个数都与 `luac5.1` 相同的文件从 54 个变成 76 个。剩下的 10 个文件修改前就不同，不影响结果：
  4 个文件（`calls.lua`、`db.lua`、`math.lua`、`vararg.lua`）里方法名的常量下标比 `luac5.1` 小 1 到 2，因为 `luac5.1` 把 `nil`、`false` 也放进常量表、排在方法名前面（[#407](https://github.com/Liam0205/wangshu/issues/407) 登记的一行；
  这是 #415 修好之后的数：修好之前外层函数的常量表里还多着内层函数的全局变量名，两种差别在 `math.lua` 上正好抵消，不同的是另外 3 个文件，下标有大有小）；
  9 个文件里共 16 个函数的寄存器个数差 1（带可变参数的函数 10 个、含泛型 for 的函数 5 个是官方多 1，一个多重赋值里望舒把常量先装进寄存器、多 1）。
  `SELF` 的 `B` 没有算在上面的比较里：接收者是局部变量时，望舒先用一条 `MOVE` 把它复制到 `R(A)`、再发射 `SELF A A C`，官方直接发射 `SELF A B C`（`B` 是局部变量的寄存器）。
  63 条里有 25 条因此不同，修改前后都是这样；P4 识别方法调用的专用模板（`analyzeSelfCallForm`）认的就是前面带 `MOVE` 的写法。
  差分测试用的随机脚本（`generateScript`）前面垫 300 个数字常量：600 个种子与 `lua5.1` 相同，300 个种子在 P3、P4 上强制升层或降低阈值与解释器相同。
  这个生成器不生成方法调用，所以它在修改前也看不到这个缺陷。
- **报错信息里的方法名**：方法确实不存在时，官方按 `SELF` 的 `C` 操作数取名字（`kname`），操作数是寄存器时名字是 `?`。所以方法名放不进 RK 操作数之后，
  `o:nomethod()` 报的是 `attempt to call method '?' (a nil value)`，官方也是这样；方法名还放得进的时候报 `method 'nomethod'`。望舒修改前后都与官方相同。
- **升层**：P3 不编译含有「把字符串常量 `LOADK` 进寄存器」的函数，所以方法名在寄存器里的 `SELF` 在 P3 的升层代码里不出现，这种函数由解释器执行。
  P4 编译它们，`SELF` 经宿主助手执行，助手读 `RK(C)` 的顺序与解释器相同。
- **验证**：
  - `internal/frontend/compile` 的 `TestMethodNameBeyondRKRange` 六段：方法名是第 256 个常量（还放得进）、第 257 个、第 301 个，带实参，接收者是字符串常量，接收者是另一次调用的结果。
    断言 `SELF` 的 `A` 和 `C`、方法名在寄存器里时它前面那条 `LOADK` 的目标寄存器和常量、实参各自放进哪个寄存器（第一个实参接着用方法名用过的 `R(A+2)`）、后面 `CALL` 的 `A` 和 `B`、函数的寄存器个数；期望值是 `luac5.1 -l` 在同样的源码上给出的。
    源码前面垫的常量只占一个寄存器，所以寄存器个数由方法调用决定（六段是 4、5、5、6、4、5）；方法名的寄存器不释放时带实参的两段失败。
  - `test/difftest` 的 `TestDiff_MethodNameBeyondRKRange`（每种构建）：十二种方法调用、三种在函数里出错的方法调用、九种别的带常量操作数的写法，各在 200、255、256、300 个数字常量后面执行，共 96 段，
    与 `lua5.1` 比较（没有装 `lua5.1` 时与记下来的官方输出比较）。255 个时第一个常量还放得进、第二个放不进。
  - `test/difftest` 的 `TestTiered_MethodNameBeyondRKRange`（P3、P4）五个内核：内核开头有 300 个数字常量，循环体里是一条方法调用，方法是宿主函数或者由 `__index` 处理函数给出；
    后两个内核在最后一次调用之前把方法去掉、把接收者换成 nil，报错发生在已经升层的内核里。四种执行方式互相比较并与 `lua5.1` 比较。
    P4 上要求预热后强制升层的那一遍正好进入升层代码 3 次（内核的第二到第四次调用；把内核改成带可变参数的函数是 0 次）；P3 上是 0 次，原因见上一条。
  - 去掉修复（`go test -overlay`）：`TestMethodNameBeyondRKRange` 后五段失败；`TestDiff_MethodNameBeyondRKRange` 失败 34 段：十二种方法调用在 256 和 300 个常量时全部失败（24 段），
    255 个时失败 8 段（方法名不是第一个常量的那些），三种出错的写法里只有「方法自己出错」的一种在 256 和 300 个时失败（2 段）；另外两种（方法不存在、接收者是 nil）修改前后报的错相同，
    九种别的写法的 36 段全部通过。`TestTiered_MethodNameBeyondRKRange` 在 P3、P4 上五段全部失败。
- **为什么这么久没有发现**：仓库里现成的 Lua 脚本（官方测试套和基准，300 个函数）常量最多的函数（`pm.lua` 的主代码块）有 286 个常量，但没有一个 `SELF` 的方法名排在 256 之后；
  随机脚本生成器不生成方法调用，生成的函数也到不了 256 个常量。「操作数放得进和放不进各一种编码」这个维度此前只在 `SETLIST` 的批号上测过（`TestSetListBatchOverflow`）。

## 2026-11-30：前端有三处把放不进指令字段的值直接写了进去（#401、#402、#403）

审查 #400 的修复时，独立审查者顺着「操作数放不进指令字段」这个方向在前端里又找到三处，都是 master 上就有的。三处都要很大的函数才碰得到（十几万条指令，或者二十六万个函数字面量），
机器生成的代码、很大的数据表有可能到这个规模。三种构建相同。

- **[#401](https://github.com/Liam0205/wangshu/issues/401) 数值 for 的 `FORLOOP` 偏移**：循环体 N 条指令时，`FORPREP` 向前跳 N，`FORLOOP` 向后跳 N + 1。sBx 能放 -131071 到 131071。
  `stmtNumFor` 给 `FORPREP` 的偏移做了范围检查，`FORLOOP` 的偏移是直接写的；N 等于 131071 时 `FORPREP` 通过检查，`FORLOOP` 的 -131072 写进去回绕成 +131072。
  编译通过，执行时循环体一次都不执行，并且跳过循环后面的 131072 条指令（后面没有那么多指令时报 `interpreter: pc out of range`）。官方报 `control structure too long`。
  现在 `FORLOOP` 的偏移也经 `fixJump` 写。泛型 for、`while`、`repeat` 跳回的 `JMP` 本来就经 `fixJump`。
- **[#402](https://github.com/Liam0205/wangshu/issues/402) 跳转链的链接**：去同一个目标的待定跳转串成一条链，每个节点的 sBx 里放的是到下一个节点的偏移（[04](./04-frontend-parser-codegen.md) §5.4）。
  `concat` 把一条链接到另一条末尾时直接写这个偏移。两个节点相隔超过 131071 条指令时偏移回绕，之后沿着链走到一个不存在的位置，`wangshu.Compile` 里出 Go panic
  （`index out of range`），一直传到调用 `Compile` 的宿主；经 `loadstring` 编译时脚本得到的是 `wangshu: internal VM panic`。官方的 `luaK_concat` 用 `fixjump` 写链接，报 `control structure too long`。
  会不会 panic 取决于回绕的链接之后有没有被读出来接着用，与链上有几个节点无关。两种情况会读：链上再加节点时 `concat` 从头走到链尾；回填（`patchListAux`）先读下一个节点的位置、再给当前节点写偏移，
  回填的目标离当前节点近时写偏移通过检查，下一步就用读到的那个不存在的位置。回填的目标离第一个节点也超过 131071 条指令时，写偏移的检查先报了错，不 panic。
  逐个量过十八种写法（相隔 131080 条指令；官方全部报 `control structure too long`）。修改前 panic 的十一种：`while`、`repeat`、数值 for 里的三个 `break`（前两个相隔这么远），
  `local r = a or {很长的表构造式} or b`、`local r = a and {…} and b`，`if a and {…} and c then`；链上只有两个节点的五种：`repeat if c then 很长 end break until true`，
  `if a then … else 很长 if b then … end end`，`local r = a and ({…} and b)`，`local r = a or ({…} or b)`，`local r = a or {…} == b`。
  修改前就报 `control structure too long` 的七种：`while`、`repeat` 里只有两个 `break`，`local r = a or {…}`，三个分支和四个分支的 `if … elseif … else`，`if a or {…} or c then`，`while a or {…} or c do`。
  现在 `concat` 也经 `fixJump` 写，链接放不下时在写的地方就报错，十八种都报错。
- **没有 `else` 的 `if` 语句把哪两个节点链在一起**：`if` 语句结束处要回填两类跳转，前面各分支末尾跳到语句末尾的 `JMP`，和最后一个分支的条件为假时的跳转。
  官方的 `ifstat` 把后一类接在前一类的链尾（`luaK_concat(fs, &escapelist, flist)`），再一起回填。`stmtIf` 原来先回填后一类、再回填前一类，
  结果是把「最后一个条件的假跳转」链到「第一个分支末尾的 `JMP`」上，中间隔着所有分支。两种顺序生成的指令相同，链接的远近不同，所以中间有一个很长的分支时两边的上限差一条指令（下表后三行）。
  现在 `stmtIf` 按 `ifstat` 的顺序链接。2240 段随机生成的 `if` 语句（一到四个分支、带和不带 `else`、放在各种循环和函数里）加上 #400 一节的 86 个文件（仓库现成的 24 个脚本和那 62 段），改动前后生成的指令逐条相同。
- **[#403](https://github.com/Liam0205/wangshu/issues/403) 内层函数的个数和常量的个数**：`CLOSURE` 用 Bx（18 位）放内层函数的下标，`exprFunc` 不检查个数。
  一个函数里直接写的函数字面量到第 262145 个时下标回绕，创建出来的是第 1 个函数字面量。官方两张表（内层函数、常量）用的是同一个上限和同一句报错：最多 262143 项，
  再多报 `constant table overflow`。望舒的常量表原来容纳 262144 项，比官方多一项。现在两张表都是最多 262143 项。
- **修改前后每种写法最多能写多长**（脚本在循环里用 `loadstring` 从小到大试，记下最后一个编译通过的 n，并执行它）：

  | 写法（n 是循环体或分支里 `x = 1` 的条数；函数字面量和常量两行是个数） | `lua5.1` | 修改后 | 修改前 |
  |---|---|---|---|
  | 数值 for | 131069 | 131069 | 131070 也编译通过，执行时报 `pc out of range` |
  | 泛型 for | 131068 | 131068 | 131068 |
  | `while` | 131067 | 131067 | 131067 |
  | `repeat` | 131068 | 131068 | 131068 |
  | `if` 的分支 | 131071 | 131071 | 131071 |
  | 后面有 `else` 的分支 | 131070 | 131070 | 131070 |
  | `repeat` 循环里的两个 `break` 之间 | 131070 | 131070 | 131070 |
  | `while` 循环里的两个 `break` 之间 | 131066 | 131066 | 131066 |
  | `if a then … elseif b then n 条 elseif c then end` | 131066 | 131066 | 131065；131066 起 panic |
  | 同上，两个长分支（前一个 65000 条，n 是两个之和） | 131063 | 131063 | 131062；131063 起 panic |
  | `if a then … elseif b then n 条 elseif c then if d then end end` | 131063 | 131063 | 131064（比官方多容纳一条，执行结果正确） |
  | 一个函数里的函数字面量 | 262143 | 262143 | 262144 也编译通过；262145 个时最后一个是第 1 个 |
  | 一个函数里互不相同的常量 | 262143 | 262143 | 262144 |

  各种循环的上限不同，是因为最长的那个跳转两头之间除了 n 条 `x = 1` 还有几条别的指令（循环条件、计数）。能编译的最长的一种，执行结果两边相同。
- **没有改的**：这几种报错的文字不带 `near`、`control structure too long` 的行号不是扫描器所在行，官方把两张表的溢出按运行期错误抛出，这些是已登记的限制（[04](./04-frontend-parser-codegen.md) §9）。
  `wangshu.Compile` 自己不接 Go panic（`Program.Run` / `Call` 会接）；这次没有给它加，前端里别的写指令字段的地方逐个看过（下一条）。
- **前端里写指令字段的其余地方**：`EncodeABC` / `EncodeABx` / `EncodeAsBx` 和 `SetA` / `SetB` / `SetC` / `SetSBx` 都按字段宽度截断，不报错，调用方要自己保证值放得进。逐个看过：
  寄存器（A，以及 B、C 里的寄存器）不超过 249（`checkStack`）；RK 操作数经 `exp2RK`，常量下标不小于 256 时改用寄存器；`LOADK` / `GETGLOBAL` / `SETGLOBAL` 的 Bx 是常量下标，受常量表上限约束；
  `CALL` / `RETURN` / `SETLIST` / `VARARG` 的个数不超过寄存器个数加 1；`TFORLOOP` 的 C 是循环变量的个数，不超过局部变量的上限 200；`NEWTABLE` 的两个大小用浮点字节编码；`SETLIST` 的批号超过 511 时放进下一个字（`TestSetListBatchOverflow`）；
  upvalue 下标不超过 60；`CLOSURE` 的 Bx 是这次补的；sBx 现在只有 `fixJump` 一处写偏移（`jump()` 和 `FORPREP` / `FORLOOP` 先写占位的 -1）。
  另有四处按「前一个字是一条指令」去读或改写 `Code[pc-1]`：`needValue` 和 `patchTestReg` 看跳转前面是不是 `TESTSET`，`invertJmp` 翻转比较指令的 A，`jumpOnCond` 删掉前面的 `NOT`。
  后两处动的是刚发射的那条指令。前两处看的是链上每个跳转的前一个字，这个字有一种情况不是指令：`SETLIST` 放批号的字。批号的低 6 位等于 `TESTSET` 的操作码时它会被改写，
  官方的 `patchtestreg` 有同样的问题，量过的写法两边结果相同，登记在 [#408](https://github.com/Liam0205/wangshu/issues/408)。
  两边生成的字不同的有一种：数值 for 的循环体以这样的构造式结尾（`for i = 1, 1 do local t = {26901 个元素} end`）。官方回填 `FORLOOP` 也经过 `patchtestreg`，把它前面的批号字从 539 改成 26；
  望舒的 `FORLOOP` 直接写偏移，批号字不变。那张表之后没有指令能读到它，执行结果上看不出差别。
- **验证**：
  - `internal/frontend/compile` 的 `TestNumericForBodyAtTheJumpLimit`（循环体 131070、131071、131072 条指令；放得下的一种还断言两条指令的偏移是 N 和 -(N+1)）、
    `TestJumpListMembersTooFarApart`（十六种相隔太远的写法都报 `control structure too long`、不 panic，两种离得近的照常编译）、
    `TestIfWithoutElseAtTheJumpLimit`（上表后三行，各在上限处编译通过、多一条时报错）、
    `TestFunctionLiteralAndConstantCounts`（262143 个通过，最后一条 `CLOSURE` 的下标是 262142；262144 个报错；常量同样两段）。
  - `test/difftest` 的 `TestDiff_OperandLimits`（每种构建）：上表的十三种写法各在上限处用 `loadstring` 编译并执行、在上限加 1 处要求编译不通过；十二种相隔太远的跳转链
    （七种链上有第三个节点，五种只有两个节点、回填的目标离后一个节点近）要求 `loadstring` 返回 nil 和 `control structure too long`；
    与 `lua5.1` 比较，没有装 `lua5.1` 时与记下来的结果比较。
    带 `-race` 构建时跳过函数字面量和常量两种（各 262143 项）：这两段在 `-race` 下各占 1.5 GiB 和 0.7 GiB，整个测试的峰值是 2.0 GiB，跳过之后是 0.33 GiB（不带 `-race` 是 0.74 GiB，不跳过）。
    CI 里带 `-race` 的是各平台的 `go test` 一步；`make difftest-*` 不带 `-race`，这两种照常执行。同样的两个上限在 `internal/frontend/compile` 的 `TestFunctionLiteralAndConstantCounts` 里不经 State 再测一遍，那个包带 `-race` 的峰值是 0.93 GiB。
  - 把 `stmt.go`、`funcstate.go`、`codegen.go` 换回修改前（`go test -overlay`）：`TestNumericForBodyAtTheJumpLimit` 的 131071 一段失败；`TestJumpListMembersTooFarApart` 十二段 panic
    （只有两个 `break`、`if` 语句后面接 `while` 的 `break`、`if` 的分支、两个操作数的 `or` 四段修改前就报错，通过）；`TestIfWithoutElseAtTheJumpLimit` 三段失败；
    `TestFunctionLiteralAndConstantCounts` 两段 262144 的失败；`TestDiff_OperandLimits` 十八段失败（数值 for、三种没有 `else` 的 `if`、函数字面量、常量、十二种跳转链）。
- **变异**（默认构建，`./internal/frontend/... ./test/difftest/ ./test/api/ ./test/regression/ ./test/luasuite/ ./test/conformance/`，每行改一处，经 `go test -overlay` 施加）：

  | 改法 | 失败的测试 |
  |---|---|
  | `FORLOOP` 的偏移直接写、不经 `fixJump` | `TestNumericForBodyAtTheJumpLimit` 的 131071，`TestDiff_OperandLimits` 的数值 for |
  | `FORLOOP` 跳到 `FORPREP` 上（少跳一条） | `TestNumericForBodyAtTheJumpLimit` 的 131070、`TestGolden_SumOfSquares`；每个数值 for 都不结束，其余各包的测试超时 |
  | `concat` 直接写链接 | `TestJumpListMembersTooFarApart` 的十二段和 `TestDiff_OperandLimits` 的十二种跳转链（修改前 panic 的那些）；两个测试里「最后一个分支以 `if` 语句结尾」的一段（多容纳了一条） |
  | `stmtIf` 先回填最后一个条件的假跳转、再回填各分支末尾的跳转 | `TestIfWithoutElseAtTheJumpLimit` 三段，`TestDiff_OperandLimits` 里三种没有 `else` 的 `if` |
  | `stmtIf` 把各分支末尾的跳转接在假跳转后面（顺序反过来） | 同上 |
  | `exprFunc` 不检查个数 | `TestFunctionLiteralAndConstantCounts` 的 262144 个函数字面量，`TestDiff_OperandLimits` 的函数字面量 |
  | 函数字面量的上限多一个 | 同上 |
  | 函数字面量的上限少一个 | `TestFunctionLiteralAndConstantCounts` 的 262143 个函数字面量，`TestDiff_OperandLimits` 的函数字面量 |
  | 常量的上限多一个 | `TestFunctionLiteralAndConstantCounts` 的 262144 个常量，`TestDiff_OperandLimits` 的常量 |
  | 常量的上限少一个 | `TestFunctionLiteralAndConstantCounts` 的 262143 个常量，`TestGlobalNameIsAConstantOfTheFunctionThatUsesIt` 的第三段，`TestDiff_OperandLimits` 的常量 |
  | `fixJump` 的范围两头各放宽一个 | `TestNumericForBodyAtTheJumpLimit` 的 131071，`TestIfWithoutElseAtTheJumpLimit` 三段，`TestDiff_OperandLimits` 里十一种跳转的写法 |
  | `fixJump` 的范围两头各收紧一个 | `TestNumericForBodyAtTheJumpLimit` 的 131070，`TestIfWithoutElseAtTheJumpLimit` 三段，`TestDiff_OperandLimits` 里十一种跳转的写法 |

## 2026-11-30：布尔字面量作 `and` / `or` 的左操作数时取值与官方不同（#406）

- **现象**：字面量 `true` 作 `or` 的左操作数、或者字面量 `false` 作 `and` 的左操作数，并且这个字面量开始的地方还有待定的跳转时，取出来的值与官方 5.1.5 不同。待定的跳转有两种来源。
  一种是同一个表达式里前面的操作数：`((1 or false) and true) or false` 官方是 `true`、望舒是 `1`，`(1 or 1) and (false and 1)` 官方是 `false`、望舒是 `1`，`(nil and 1) or (true or 1)` 官方是 `true`、望舒是 `nil`。
  另一种是表达式前面的那条语句：没有 `else` 的 `if`、`while` 循环这类语句结束时，条件为假的跳转落在「下一条指令」上，下一条语句以这样的字面量开头时同样出错：
  `local a  if a then end  local x = true or 1` 之后官方的 `x` 是 `true`，望舒是 `nil`（拿到的是 `a` 的值）。
  同样的表达式放在 `if` 的条件里走的分支相同，不同的只是取出来的值。三种构建相同，从 2026-06-11 前端的第一个提交起就有。[#406](https://github.com/Liam0205/wangshu/issues/406)，
  是审查 #400 到 #403 的修复时独立审查者找到的。
- **原因**：`goIfTrue` 对字面量 `false`、`goIfFalse` 对字面量 `true` 各发一条不带测试的 `JMP`。这是 Lua 5.1.4 的 `luaK_goiftrue` / `luaK_goiffalse` 的写法；
  5.1.5 删掉了这两个分支（官方缺陷列表里 5.1.4 的 wrong code generation for some particular boolean expressions involving constants，例子就是上面第一个表达式），
  字面量与别的值一样先装进寄存器、再由 `jumpOnCond` 发 `TESTSET` 和 `JMP`。区别在前面的操作数留下的待定跳转去哪里：它们的落点是「这个操作数开始的地方」，
  有 `LOADBOOL` 和测试时，跳过来的执行先把寄存器写成这个字面量再往下走；只有一条 `JMP` 时，跳过来的执行直接被带到整个表达式的出口，寄存器里还是前一个操作数的值。
  前一条语句留下的跳转更糟：`jump()` 把它们串到这条 `JMP` 所在的链上，取值时被当成「带着值的测试」回填，前一条语句的条件用的 `TEST` 被改写成往结果寄存器里存值的 `TESTSET`。
- **修法**：`goIfTrue` / `goIfFalse` 去掉这两个分支，与 5.1.5 的 `lcode.c` 一致。指令跟着变的写法有两类，现在都与 `luac5.1` 生成的逐条相同。
  一类是含布尔字面量的 `and` / `or`。`x and true or false` 作条件时，从一条 `TEST`、三条 `JMP` 变成三条 `TEST`、三条 `JMP`、两条 `LOADBOOL`；
  取值时，从一条 `TEST`、三条 `JMP`、三条 `LOADBOOL` 变成两条 `TEST`、两条 `JMP`、两条 `LOADBOOL`，少一条。
  另一类是条件整个就是字面量 `false` 的语句，它们的条件也经过 `goIfTrue`：`repeat … until false`、`while false do … end`、`if false then`、`elseif false then`，
  各从一条 `JMP` 变成 `LOADBOOL`、`TEST`、`JMP` 三条。`while true do … end`、`repeat … until true`、`if true then` 和条件是 `nil` 的写法没有变。
- **耗时**：结果没有变，多出来的指令在循环体很短的循环上量得到。每个版本六个函数排列（`-ldflags=-randlayout=1..6`），每个排列一个进程，进程里建 9 个新的 State 各执行一遍脚本取中位数，
  两个版本交替、独占执行（`GOMAXPROCS=1`），量的时候 1 分钟 load 在 6.2 到 12.9 之间。每段脚本把内核调 20 次、每次 100 万轮；表里是六个排列的最小值 / 中位数 / 最大值，单位毫秒。

  | 内核 | 构建 | 修改前 | 修改后 | 中位数之比 |
  |---|---|---|---|---|
  | `repeat i = i + 1 if i > n then break end until false` | 默认 | 194.94 / 196.10 / 196.62 | 318.33 / 320.05 / 324.02 | 1.63 |
  | 同上 | P4 | 83.90 / 84.08 / 84.15 | 89.52 / 89.62 / 90.01 | 1.07 |
  | 同上 | P3 | 364.19 / 366.39 / 369.46（没有升层） | 104.63 / 105.10 / 105.18（升层了） | 0.29 |
  | 循环体多两条加法的同一种循环 | 默认 | 386.74 / 387.62 / 404.54 | 492.32 / 494.51 / 557.94 | 1.28 |
  | 同上 | P3 | 165.44 / 166.34 / 166.52 | 181.67 / 182.14 / 182.59 | 1.10 |
  | 同上 | P4 | 99.77 / 99.94 / 103.79 | 105.98 / 106.13 / 106.49 | 1.06 |
  | 第一行的循环改用 `while true do … end` 写 | 默认 | 195.25 / 195.51 / 196.25 | 195.65 / 196.24 / 197.90 | 1.00（重叠） |
  | 同上 | P3 | 364.60 / 368.28 / 369.36 | 363.01 / 364.15 / 368.33 | 0.99（重叠） |
  | 同上 | P4 | 83.93 / 84.03 / 84.67 | 83.89 / 83.93 / 84.22 | 1.00（重叠） |
  | `if i > 5 and true or false then c = c + 1 end` 放在数值 for 里 | 默认 | 287.40 / 306.46 / 318.75 | 385.35 / 387.25 / 387.88 | 1.26 |
  | 同上 | P3 | 127.12 / 127.41 / 127.44 | 132.77 / 132.94 / 133.26 | 1.04 |
  | 同上 | P4 | 82.21 / 82.44 / 82.74 | 86.72 / 86.88 / 87.20 | 1.05 |
  | `local v = (i > 5) and true or false if v then c = c + 1 end` 放在数值 for 里 | 默认 | 392.92 / 431.66 / 433.62 | 427.57 / 428.98 / 432.28 | 0.99（重叠） |
  | 同上 | P3 | 143.31 / 143.63 / 144.14 | 145.03 / 145.40 / 145.71 | 1.01 |
  | 同上 | P4 | 88.69 / 88.80 / 88.94 | 88.89 / 89.18 / 89.27 | 1.00（重叠） |
  | `if false then c = c + t.x end c = c + i` 放在数值 for 里（`t` 是 upvalue） | P4 | 80.27 / 80.44 / 81.71 | 81.80 / 82.00 / 82.30 | 1.02 |
  | 同上 | P3 | 103.88 / 104.08 / 104.32 | 109.54 / 110.23 / 110.48 | 1.06 |
  | `local d = false and DEBUGFLAG if d then c = c + 1 end c = c + i` 放在数值 for 里 | P4 | 84.16 / 84.57 / 87.72 | 84.84 / 85.08 / 85.32 | 1.01（重叠） |
  | `if false then local s = "abc" end c = c + i` 放在数值 for 里 | P3 | 104.10 / 104.16 / 104.67 | 109.68 / 110.11 / 110.48 | 1.06 |
  | `local d = false and "dbg" if d then c = c + 1 end c = c + i` 放在数值 for 里 | P3 | 123.19 / 123.35 / 123.49 | 123.83 / 124.17 / 124.64 | 1.01 |

  没有标「重叠」的行两组范围都是分开的。第三行的 0.29 不是修复带来的加速：这个内核修改前只有 8 条指令，不到升层的最短长度（`MinPromotableCodeLen`，10 条），留在解释器里；
  多了两条指令之后正好 10 条，被 P3 编译了。循环体长一些、两边都升层的那一组（第四到六行）才是同样条件下的比较。量的只有这九段脚本（后四段各只量了表里列的构建）；循环体越短，多出来的两条指令占的比例越大，第一行是最短的循环体。
  后四段的恒假分支里各有一条从不执行的指令（读表字段、读全局变量、把字符串常量装进寄存器）；它们靠两个升层的控制流图各一条规则才和修改前一样升层，见下面「升层」一条。
  P3 的数除 `while true` 一行以外是有了那条规则之后重量的（六个排列，1 分钟 load 6.1 到 7.0）。去掉 P3 的规则时，这几行修改后的中位数依次是 116.60、192.75、150.48、155.68、123.10 ms
  （比修改前高 16%、18%、8%、18%，第一个不能比），最后两行的内核进入升层代码 0 次，是 388.17 和 444.57 ms。规则省掉了字面量的那次测试和它后面的跳转。
  要不要给条件是字面量 `false` 的三种语句另外生成一条 `JMP`（那样指令清单在这三种写法上与 `luac5.1` 不同）需要决定，记在 [#413](https://github.com/Liam0205/wangshu/issues/413)。
  在 `goIfTrue` 和 `goIfFalse` 里判断「没有待定的跳转时发一条 `JMP`」的改法试过，下面的测试里有四个失败：`TestBooleanLiteralOperandIsTested` 的第一段、
  `TestBooleanLiteralConditionIsTested` 的 `while false` 和带 `elseif` 的 `if false` 两段、`TestSetListBatchWordIsLeftAlone` 六段、`TestDiff_ConstructorBeforeBooleanLiteral` 五段。
- **量过的范围**：七种叶子（`1`、`'hi'`、`nil`、`true`、`false`、一个非 nil 的局部变量、一个 nil 的局部变量）、`and` / `or` 两种运算符，四个叶子的全部五种括号方式，
  加上三个叶子、两个叶子和带 `not`、带 `==` 的几种，共 102998 个表达式，每个既取值又放进 `if`。修改前取值不同的有 980 个，全部含下面八种写法之一（`E` 是一个 `and` / `or` 表达式）：
  `(E and true) or Z`、`(E and false) and Z`、`(E or true) or Z`、`(E or false) and Z`、`E and (true or Z)`、`E and (false and Z)`、`E or (true or Z)`、`E or (false and Z)`；
  放进 `if` 的没有不同。修改后默认构建下 205996 个结果全部与 `lua5.1` 相同。
  前面有语句的那一种另外量过：12 种语句（各种 `if`、四种循环、把 `and` / `or` 赋给变量）乘 17 种以布尔字面量开头的 `and` / `or` 写法，各用 4 组实参执行，共 816 次。
  修改前 84 次与 `lua5.1` 不同，都在 `if a then end`、`if a then b = 1 end`、`while a do a = nil end`、`repeat if a then break end until true` 这四种语句后面；修改后 0 次。
- **与 `luac5.1 -l` 逐条比较**：600 段随机生成的 `and` / `or` 表达式（叶子里有布尔字面量、比较、调用、表构造式；作局部变量的初值、条件、实参、表构造式的项）里，
  这次改动改变了 192 段的指令，其中 186 段现在与 `luac5.1` 的操作码序列相同（修改前 0 段）；600 段里与 `luac5.1` 相同的从 384 段变成 570 段。
  剩下的 30 段是另外两处与这次无关的差别（条件是字面量 `nil` 时官方按 `false` 装进寄存器、表构造式里记录字段的值是布尔或 nil 时官方把它放进常量表，登记在 [#407](https://github.com/Liam0205/wangshu/issues/407)）。
  上一节那 2240 段随机生成的 `if` 语句，条件里没有布尔字面量，指令没有变（条件是字面量 `false` 的 `if` 会变，见「修法」）；
  #400 一节的 86 个文件里有 3 个变了：官方测试套的 `constructs.lua`（第 14、15 行的 `and` / `or` 和第 32 行的 `while false do end`）和两段带逻辑运算的脚本。
- **连带的一种表现**：多出来的那条 `JMP` 紧跟在一个很大的表构造式后面时，回填会把 `SETLIST` 放批号的那个字当成 `TESTSET` 改写：26901 个元素的表后面写 `local r = false and 1`，
  官方得到 `26901  7`，望舒得到 `26900  nil`；后面写 `while false do … end`、`if false then … end` 也一样。现在这条 `JMP` 前面是字面量的测试，这条途径没有了。官方自己也有的另一条途径（比较后面紧跟这样的构造式）两边结果相同，见 [#408](https://github.com/Liam0205/wangshu/issues/408)。
- **升层**：新的指令序列有两种，P3、P4 都编译：`LOADBOOL` 后面跟着对同一个寄存器的 `TEST`，以及结果要存进另一个寄存器时的 `LOADBOOL` 加 `TESTSET`
  （赋给已有的局部变量 `z = false and b`、作 `or` 的右操作数 `z = a or (false and b)`）。`TestTiered_BooleanLiteralShortCircuit` 的两个内核各管一种，在两个升层上都进入了升层代码，结果与解释器、与 `lua5.1` 相同。
  两个升层的控制流图对这两种序列各多一条规则：字面量的测试结果在编译时就知道，只把测试会走的那一侧算作后继。
  这样恒假的一侧（`if false then … end` 的分支体、`while false do … end` 的循环体、`false and X` 和 `true or X` 的右操作数）不算可达，与字面量只是一条 `JMP` 时相同。
  要这条规则是因为两个升层都只检查可达的基本块里有没有自己不翻译的指令，有就把整个函数留在解释器里，而恒假的一侧从不执行：
  P4 的 `AnalyzeNative` 要求可达的块里读写表字段、读写全局变量的指令有填好的内联缓存，从不执行的指令内联缓存一直是空的；
  P3 的 `SupportsAllOpcodes` 不接受可达的块里把字符串常量 `LOADK` 进寄存器、多值的 `CALL`、以多值项结尾的 `SETLIST`，用 `if false then … end` 关掉的一段代码里很容易有。
  两边的写法不同，因为两个控制流图划块的办法不同。
  P4 每条 `LOADBOOL` 都结束一个块，规则放在 `LOADBOOL` 上（`peroptranslator/cfg.go` 的 `loadBoolContinuation`）：落点上是对同一个寄存器的 `TEST` / `TESTSET` 时，
  后继边直接连到测试会走的那一侧，`TESTSET` 要做的赋值由 `LOADBOOL` 的发射代码顺带做；测试指令留在原处，从别处跳到它上面的执行照常经过它。
  P3 里 `C` 为 0 的 `LOADBOOL` 不结束块，它和后面的测试在同一个块里，规则放在测试上（`wasm/cfg.go` 的 `literalTestOutcome`）：测试的前一条指令在同一个块里、
  是装同一个寄存器的 `LOADBOOL` 时，这个块只有测试会走的那一个后继，翻译时不发射测试，只发射那一条边，`TESTSET` 走跳转的一侧时先做它的赋值。
  别处能跳到的测试是一个块的开头，不适用这条规则。
  去掉 P4 的规则时，耗时表里恒假一侧读表字段、读全局变量的两行在 P4 上进入升层代码 0 次，六个排列的中位数是 388.33 和 444.51 ms；
  省掉一次测试和一次跳转也使前面几行的 P4 少一点：去掉规则时第一、二、四、五行的中位数是 90.81、106.88、87.36、90.68 ms。P3 的数见耗时表下面的说明。
  P4 的规则对每一条 `LOADBOOL` 都生效，不只是字面量的。比较的结果存进局部变量、下一条语句就测试它时（`local x = a < b  if x then … end`），前端生成 `LT`、`JMP`、两条 `LOADBOOL` 和一条 `TEST`，
  两条 `LOADBOOL` 的边都越过 `TEST`，`TEST` 不在任何可达的块里；字面量先存进局部变量再测试时（`local dbg = false  if dbg then … end`），`TEST` 和恒假的分支体都不可达。这两种写法的指令修改前后逐条相同。
  `AnalyzeNative` 的调用密度条件（每个调用至少配 16 条指令）如果只数可达块里的指令，这样的函数会少数一条到几条，压在条件上的就从升层变成不升层。
  所以函数的大小按「普通边」数（`peroptranslator/cfg.go` 的 `reachableBlocksByPlainEdges`）：在可达的块之外，再加上每条 `LOADBOOL` 只按自己的 `C` 走到的那条指令和从那里能到的块，也就是不知道测试结果时可达的范围。
  函数有没有 `RETURN` / `TAILCALL`（没有就不编译）也在同一个范围里找；调用的个数仍然只看可达的块。
  出口不能只看可达的块：`local dbg = false  if dbg then return 0 end` 后面接一个只能以出错离开的 `while true do … end`，这个函数唯一接得到的 `RETURN` 在恒假的一侧，
  字节码修改前后相同，master 上升层（那条 `RETURN` 在可达的块里），只看可达的块就成了没有出口、不编译。P4 默认阈值下经一个 Lua 函数调它 400 次，进入升层代码的次数：master 200，出口只看可达的块 0，现在 200。
  这样数出来的出口可以是一条执行不到的 `RETURN`，它不会被发射；函数只能以出错离开，出错不经过 `Run` 的收尾，不需要它。
  量到的（P4 默认阈值，内核调 400 次，进入升层代码的次数依次是 master、只有上面的控制流图规则、现在）：上面两种写法各配一个三圈的循环和一次 `tostring` 调用的四个内核
  （`local x = a < b  if x then`、`local ok = a == b  if ok then`、`local dbg = false  if dbg then`、`local x = false  while x do`）都是 200、0、200。
  字面量直接作条件的 `if false then … end` 现在与 `local dbg = false  if dbg then … end` 是同一个样子的字节码（`LOADBOOL`、`TEST`、`JMP`），分不开，所以它恒假的分支体也计入大小。
  修改前它是一条 `JMP`，分支体不可达、不计入；分支体够长、函数里又有调用时，函数从不升层变成升层：
  `for i = 1, 3 do if false then c = c + 1 … c = c + 6 end c = c + a end local rs = tostring(c) return rs`（分支体里六条加法）修改前 18 条指令、可达 11 条，不升层；现在 20 条、计入大小的 19 条，升层。
  两种写法只能按同一种办法数，选的是让字节码没有变的函数大小不变的那一种（master 上升层的不退回解释器）。
  这五个内核的耗时（P4，量法同上面的耗时表，每个内核调 30 万次，master 对现在；先量了 6 个排列，又换排列量了两次各 12 个；括号里是现在更慢的排列数）：

  | 内核 | 6 个排列，load 1.7 到 2.7 | 12 个排列，load 2.5 到 3.7 | 另外 12 个排列，load 2.2 到 3.0 |
  |---|---|---|---|
  | `local dbg = false  if dbg then … end` | 95.34 → 102.94 ms，1.08（5 个） | 96.87 → 97.23 ms，1.00（7 个） | 102.07 → 99.22 ms，0.97（6 个） |
  | `local x = false  while x do … end` | 95.33 → 103.31 ms，1.08（5 个） | 没有量 | 101.13 → 99.08 ms，0.98（5 个） |
  | `local x = a < b  if x then … end` | 92.83 → 100.83 ms，1.09（4 个） | 94.15 → 94.91 ms，1.01（6 个） | 100.34 → 98.18 ms，0.98（5 个） |
  | `if false then`（六条加法）`end`，master 上不升层 | 90.58 → 101.21 ms，1.12（4 个） | 92.03 → 93.64 ms，1.02（8 个） | 93.81 → 97.22 ms，1.04（8 个） |

  表里是各排列中位数的中位数。十一格的两组范围都重叠：同一个内核在不同排列上相差一成上下，两个方向都有（例如第一行 6 个排列里有一个是 104.07 对 97.35）。
  前三行在 master 和现在都升层，没有量到分得开的差别。最后一行 master 由解释器执行、现在升层，在这个内核上也没有量到分得开的差别：它能执行到的 11 条指令配一次调用，离 16 条的界线不远，升层与否耗时相近。
  升层与否差得多的函数上，恒假的分支体计不计入大小量得出来，而且两个方向都有。下面四个内核各量 6 个排列（量法同上；前两个调 30 万次，1 分钟 load 3.0 到 4.0；后两个调 3 万次，load 2.3 到 2.5；
  第一个内核是独立审查提出的）。「另一种数法」是在可达的块之外只加被 `LOADBOOL` 越过的测试、不加恒假的一侧；方括号里是进入升层代码的次数：

  | 内核 | master | 现在 | 另一种数法 |
  |---|---|---|---|
  | `if false then`（30 条加法）`end local a = tonumber(c) local b = tonumber(a) return b` | 42.35 / 43.48 / 45.14 [0] | 64.51 / 64.98 / 65.62 [299800] | 43.52 / 44.37 / 44.97 [0] |
  | 同一个函数写成 `local DEBUG = false  if DEBUG then … end` | 64.71 / 64.97 / 65.17 [299800] | 64.95 / 65.38 / 66.05 [299800] | 44.03 / 44.49 / 45.55 [0] |
  | `if false then`（20 条加法）`end for i = 1, 100 do s = s + i end local r = tostring(s) return r` | 50.58 / 51.11 / 51.77 [0] | 17.43 / 17.85 / 18.58 [29990] | 50.67 / 51.44 / 51.79 [0] |
  | 同一个函数写成 `local dbg = false  if dbg then … end` | 17.51 / 17.58 / 18.46 [29990] | 17.34 / 17.95 / 18.51 [29990] | 50.91 / 51.41 / 51.75 [0] |

  第一行（两次调用、别的指令很少）现在比 master 慢 49%，第三行（一个一百圈的循环）现在是 master 的 0.35 倍，两行的范围都分开。第二、四行的字节码修改前后相同，现在与 master 的范围重叠；
  换成另一种数法，第二行会快 32%，第四行会慢到 2.9 倍。也就是说这个取舍对调用占多数的函数和循环占多数的函数方向相反：密度条件拿指令条数估计「调用之外的工作量」，从不执行的指令也被算了进去，
  这在 master 上对 `local dbg = false  if dbg then … end` 的写法就是这样。现在的数法让字节码没有变的函数大小不变、有没有出口的判断不变；`if false then … end` 的字节码变了，它跟着另一种写法走，快慢两种后果都有。
  按普通边找出口另有一种函数从不升层变成升层：唯一的 `RETURN` 在 `until false` 后面、只能以出错离开的循环（`repeat … until false`）。修改前 `until false` 是一条 `JMP`，后面的 `RETURN` 没有边通到；
  现在是 `LOADBOOL`、`TEST`、`JMP`，与 `local stop = false  repeat … until stop` 是同一种字节码，后者在 master 上升层。同样调 400 次：`until false` 的写法 master 0 次、现在 200 次，`until stop` 的写法两边都是 200 次；
  函数体只有一个 `while true do … end`（编译器补在末尾的 `RETURN` 没有边通到）的两边都是 0 次。
  字面量条件要不要回到一条 `JMP`（那样它的分支体又不计入大小）登记在 [#413](https://github.com/Liam0205/wangshu/issues/413)。
  还有一类写法在这次改动之后从升层变成不升层，没有处理：取值的写法少一条指令（`x and true or false`、`false and x`、`true or x`），函数的指令条数修改前正好压在一个按条数算的阈值上时，修改后低于它。量到的有三个阈值：
  升层的最短长度（`MinPromotableCodeLen`，10 条）：`local function K(x, n) local v = x and true or false n = n + 1 return v end` 修改前 10 条、修改后 9 条，P4 默认阈值下调 400 次，进入升层代码从 200 次变成 0 次；多一条 `n = n + 1` 的函数两边都是 200 次。
  P3 对没有循环的函数要求的 32 条（`straightLineMinCodeLen`）：`local v = x and true or false` 后面接 23 条 `c = c + 1` 再 `return c`，修改前 32 条、修改后 31 条，P3 默认阈值下调 400 次，从 200 次变成 0 次；接 24 条的两边都是 200 次。
  P3 的助手密度（`wasmHelperDensityFloor`，每条要经宿主的指令至少配 7 条指令）：数值 for 里 `v = {false and t.x}` 后面接 4 条 `c = c + i`，修改前 21 条、修改后 20 条，其中 3 条要经宿主，
  升层阈值设成 3 和 8、调 20 次，从 17 次变成 0 次（默认阈值下调 20 次两边都不升层）；接 5 条的两边都是 17 次。
  耗时一条里第三行说的是相反的方向（8 条变 10 条）。
  两种新序列里带 `TESTSET` 的那一种，测试是 `C` 为 0 的 `TESTSET`，修改前这两类写法里没有（`z = false and b` 是 `JMP` 加两条 `LOADBOOL`；`z = a or (false and b)` 只有 `a or` 那一条 `C` 为 1 的 `TESTSET`）。
  linux/arm64 的 P4 上 `TESTSET` 原来不论 `C` 取何值都在真值分支赋值，因而漏掉了 `and` 在假值分支需要的赋值（[#396](https://github.com/Liam0205/wangshu/issues/396)），它的修复和测试 `TestTiered_AndOr` 放在同一组提交里。
  字面量的 `TESTSET` 在两个升层上都不经过 `TESTSET` 的发射代码：控制流图知道这次测试的结果，赋值在越过它的地方做（上面说的两条规则）。
  在 `qemu-aarch64` 里只把 `emitTESTSETArm64Inline` 换回 #396 修复之前的写法：`KSET406(nil, 2)` 得到 `false false false true 7`，字面量的四项都对，错的只有变量作左操作数的 `z5 = a and (true or b)`，
  就是 #396 本来的缺陷；`TestTiered_BooleanLiteralShortCircuit` 因为这一项失败（三种升层方式都与解释器不同），`TestTiered_AndOr` 十一段里七段失败；不换时都通过。amd64 上不编译这个文件。
- **验证**：
  - `internal/frontend/compile` 的 `TestBooleanLiteralOperandIsTested`：三段源码（两段是表达式里前面有操作数，一段是前面有一条 `if` 语句）的指令与 `luac5.1 -l` 的清单逐条相同；
    `TestBooleanLiteralConditionIsTested`：条件是字面量 `false` 的四段源码（`repeat … until false`、循环体里有被捕获的局部变量的同一种循环、`while false`、带 `elseif` 的 `if false`）的指令与 `luac5.1 -l` 的清单逐条相同；
    `TestSetListBatchWordIsLeftAlone`：批号 539 的构造式后面接四种布尔字面量的 `and` / `or`、一个 `while false` 循环、一条 `if false` 语句，批号字不变。
  - `test/difftest` 的 `TestDiff_BooleanLiteralShortCircuit`（每种构建）：十四种写法乘七种叶子的三次方，共 4802 个表达式，各取值一次、作条件一次，
    与用 `if` 语句写的参照比较，并要求 `lua5.1` 给出同样的结果；`TestDiff_StatementBeforeBooleanLiteral`：上面的 816 次，参照是把字面量换成值为 `true` / `false` 的局部变量的同一段代码；
    `TestDiff_ConstructorBeforeBooleanLiteral` 五段：26901 个元素的表后面接布尔字面量的 `and` / `or`、`while false` 循环、`if false` 语句，表不少元素。
  - `test/difftest` 的 `TestTiered_BooleanLiteralShortCircuit`（P3、P4）：第一个内核里是上面八种写法各一个、两个条件，以及一条 `if` 语句和一个 `while` 循环后面各接一个（字面量的测试都是 `TEST`）；
    第二个内核把五个以布尔字面量开头的 `and` / `or` 赋给已经有值的局部变量（字面量的测试是 `TESTSET`，没有赋值就留下原来的 7 或 `true`；五处 `LOADBOOL` 加 `TESTSET` 与 `luac5.1 -l` 相同，整个内核与它只差 `a ~= nil` 里的 `nil`，#407 登记的一行）。四种执行方式互相比较并与 `lua5.1` 比较。
    `TestTiered_BooleanLiteralCondition`（P3、P4）：三个内核，分别是用 `break` 退出的 `repeat … until false`、用 `return` 退出的同一种循环、`while false` 循环加上放在数值 for 里的 `if false … elseif`；
    三个内核单独执行时在 P3、P4 上都进入了升层代码。这些写法修改前的结果就是对的，这个测试在去掉修复时也通过，它看的是新的指令在升层代码里的结果。
    两个测试都要求预热后强制升层的那一遍进入升层代码的次数正好是 8 次和 4 次（每个内核除了强制升层后的第一次调用以外的每一次），少一个内核被编译次数就对不上。
  - `test/difftest` 的 `TestTiered_DeadBranchBehindBooleanLiteral`（P3、P4）七个内核：恒假的一侧里读表字段、写表字段、读全局变量，写法是 `if false`、`while false`、`elseif false`、
    `false and G`、`true or t.missing`，后两种各有一个赋给已有值的局部变量的版本（测试是 `TESTSET`，赋值要发生）。要求正好进入升层代码 14 次。
    `internal/gibbous/jit/peroptranslator` 的 `TestPJ10Native_CFG_LoadBoolPastItsTest`（P4）：手写的指令序列上，`LOADBOOL` 的后继和 `TESTSET` 的目标寄存器逐种核对
    （字面量真假 × 测试的 `C` × `TEST` / `TESTSET`、测的是别的寄存器、后面不是测试、`C` 不为 0 的 `LOADBOOL`、序列在代码末尾）。
  - 函数的大小（P4）：`test/difftest` 的 `TestP4_FunctionSizeCountsWhatALoadBoolPasses` 九个内核，默认阈值下各调 400 次，断言进入升层代码的次数和升层的函数个数。
    四个是上面说的两种写法（比较 `<`、比较 `==`、`if dbg`、`while x`），都要求 200 次；一个比 `if dbg` 的内核少一条加法，计入大小的是 15 条，要求不升层；
    一个在恒假的分支体里有一次调用（`tonumber`），函数一共两条 `CALL`、不到 32 条指令，要求升层（那次调用不算进调用个数；master 上这个内核不升层，那里 `TEST` 的两侧都可达，两次调用都算）；
    三个只能以出错离开，经一个短到不会升层的 Lua 函数调用：唯一接得到的 `RETURN` 在 `local dbg = false  if dbg then return 0 end` 里的，和唯一的 `RETURN` 在 `until false` 后面的，都要求 200 次；
    函数体只有一个 `while true do … end` 的要求不升层。
    `internal/gibbous/jit/peroptranslator` 的 `TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides`：五段手写的指令序列上核对可达的指令条数和按普通边数到的条数
    （比较加测试 7 和 8，字面量加测试 3 和 5，`C` 不为 0 的 `LOADBOOL` 越过一条指令再到测试 3 和 5，没有 `LOADBOOL` 的 4 和 4，`JMP` 越过的指令 2 和 2）。
  - `test/difftest` 的 `TestTiered_DeadBranchWithCodeATierDeclines`（P3、P4）九个内核：恒假的一侧里是 P3 不翻译的指令（字符串常量装进寄存器、与字符串常量连接、以调用结尾的表构造式、最后一个实参是调用的调用 `f(g())`），
    写法是 `if false`、`while false`、`false and "s"`、`true or {g()}`，后两种各有一个 `TESTSET` 的版本，另有 `if false then c = c + f(g()) end` 和 `true or f(g())`。要求正好进入升层代码 18 次；去掉 P3 的规则时 P3 上是 0 次。
    最后两个内核里的 `f`、`g` 是局部函数。它们是脚本定义的全局函数时，内核在修改前后两个升层上都不编译（各调 400 次，进入 0 次），那是因为调用了分析不出来的全局函数（`ReasonUnknownCall`），调用写在哪里都一样，与恒假的一侧无关，所以这种写法测不到这两条规则。
    `internal/gibbous/wasm` 的 `TestCFG_TestOfABooleanLiteral`（P3）：手写的五条指令上核对测试所在的块只有一个后继、恒假一侧的块不可达、`SupportsAllOpcodes` 因此接受或者拒绝
    （那一侧放的是字符串常量的 `LOADK`），八种组合加测别的寄存器的两种；`TestCFG_TestOfABooleanLiteral_NotInTheSameBlock`：别处能跳到的测试仍有两个后继。
    `TestTranslate_TestOfABooleanLiteral`（P3）：把同样的五条指令编译出来执行，从寄存器里读出走的是哪一侧、`TESTSET` 有没有赋值，八种组合。
  - 去掉修复（`go test -overlay`）：`TestBooleanLiteralOperandIsTested` 三段、`TestBooleanLiteralConditionIsTested` 四段、`TestSetListBatchWordIsLeftAlone` 六段失败；`TestDiff_BooleanLiteralShortCircuit` 失败（4802 个里 980 个不同）；
    `TestDiff_StatementBeforeBooleanLiteral` 失败（816 次里 84 次不同）；`TestDiff_ConstructorBeforeBooleanLiteral` 五段失败；`TestTiered_BooleanLiteralShortCircuit` 在 P3、P4 上失败。
- **变异**（默认构建，包与上一节的表相同，每行改一处）：

  | 改法 | 失败的测试 |
  |---|---|
  | `goIfTrue` 对字面量 `false` 发一条 `JMP` | `TestBooleanLiteralOperandIsTested` 的第一段，`TestBooleanLiteralConditionIsTested` 四段，`TestSetListBatchWordIsLeftAlone` 里五段（三段 `false and`、`while false`、`if false`），`TestDiff_BooleanLiteralShortCircuit`，`TestDiff_StatementBeforeBooleanLiteral`，`TestDiff_ConstructorBeforeBooleanLiteral` 的四段（`true or` 以外的） |
  | `goIfFalse` 对字面量 `true` 发一条 `JMP` | `TestBooleanLiteralOperandIsTested` 三段，`TestSetListBatchWordIsLeftAlone` 的 `true or`，`TestDiff_BooleanLiteralShortCircuit`，`TestDiff_StatementBeforeBooleanLiteral`，`TestDiff_ConstructorBeforeBooleanLiteral` 的 `true or` |
  | `goIfTrue` 把字面量 `false` 当成恒真（不跳） | `TestBooleanLiteralOperandIsTested` 的第一段，`TestBooleanLiteralConditionIsTested` 四段，`TestDiff_BooleanLiteralShortCircuit`，`TestDiff_StatementBeforeBooleanLiteral`，`TestDiff_ConstructorBeforeBooleanLiteral` 的三段（作条件的三种），另有 `TestConformance` 三段、`TestDiff_MethodNameBeyondRKRange` 四段、`TestDiff_RandomScripts` 和官方测试套 |

  P4 控制流图的那条规则（`loadBoolContinuation`）另外做了八种改法，P4 构建，跑 `internal/gibbous/jit/peroptranslator`、`internal/crescent` 两个包，以及 `test/difftest` 里名字以 `TestTiered`、`TestP4`、`TestAuto` 开头的测试和上面三个 `TestDiff_`：

  | 改法 | 失败的测试 |
  |---|---|
  | 去掉规则（边只到 `LOADBOOL` 的落点） | `TestPJ10Native_CFG_LoadBoolPastItsTest` 九段，`TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides`，`TestTiered_DeadBranchBehindBooleanLiteral`（进入 0 次），`TestTiered_DeadBranchWithCodeATierDeclines`（进入 8 次，应为 18 次），`TestP4_FunctionSizeCountsWhatALoadBoolPasses` 一段 |
  | 测试走哪一侧算成相反的 | `TestPJ10Native_CFG_LoadBoolPastItsTest` 九段，`TestPJ10_Compare_NaN_LTLE` 两段，`TestTiered_BooleanLiteralShortCircuit`，`TestTiered_BooleanLiteralCondition`，`TestTiered_DeadBranchBehindBooleanLiteral` |
  | 经过 `TESTSET` 时不做它的赋值 | `TestTiered_BooleanLiteralShortCircuit`，`TestTiered_DeadBranchBehindBooleanLiteral`，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | `TESTSET` 不走跳转的一侧时也赋值 | `TestPJ10Native_CFG_LoadBoolPastItsTest` 两段（不赋值的两种） |
  | 只认 `TEST`，不认 `TESTSET` | `TestPJ10Native_CFG_LoadBoolPastItsTest` 四段，`TestTiered_DeadBranchBehindBooleanLiteral`，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | `TEST` 测的是别的寄存器时也越过它 | `TestPJ10Native_CFG_LoadBoolPastItsTest` 一段 |
  | `TESTSET` 测的是别的寄存器时也越过它 | `TestPJ10Native_CFG_LoadBoolPastItsTest` 一段 |
  | 不看 `LOADBOOL` 自己的 `C` | `TestPJ10Native_CFG_LoadBoolPastItsTest` 一段，`TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides`，`TestPJ10_Compare_NaN_LTLE` 两段，`TestDiff_BooleanLiteralShortCircuit`，`TestTiered_StepBudgetLineInWhileAndRepeat` 两段，`TestTiered_ContextCancelLineInLoops` 两段，`TestP4_FunctionSizeCountsWhatALoadBoolPasses` 一段 |

  第四行和第六、七行只有手写指令序列的那个测试看得到：前端给布尔字面量生成的测试总是走跳转的一侧，测的也总是刚装进去的那个寄存器，另外几种情况脚本写不出来。
  第二行的改法下 `TestTiered_DeadBranchWithCodeATierDeclines` 不结束（`while false do … end` 成了死循环），`test/difftest` 以超时结束。

  函数的大小怎么数（`reachableBlocksByPlainEdges` 和 `AnalyzeNative` 里用它的一段）另外做了七种改法，构建和包与上表相同：

  | 改法 | 失败的测试 |
  |---|---|
  | 大小只数可达的块 | `TestP4_FunctionSizeCountsWhatALoadBoolPasses` 七段（要求升层的七个内核都不升层；出口跟着大小在同一个范围里找） |
  | 调用的个数也按普通边数 | `TestP4_FunctionSizeCountsWhatALoadBoolPasses` 一段（恒假一侧有调用的内核不升层） |
  | 出口只看可达的块 | 同一个测试两段（唯一的 `RETURN` 在恒假一侧的、在 `until false` 后面的两个内核不升层） |
  | 不要求函数有出口 | 同一个测试一段（函数体只有一个 `while true do … end` 的内核升层了） |
  | 普通边不看 `LOADBOOL` 的 `C` | `TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides` |
  | 不是 `LOADBOOL` 结尾的块也加一条到下一条指令的边 | `TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides`，`TestP4_FunctionSizeCountsWhatALoadBoolPasses` 的一段（少一条加法的内核升层了） |
  | 一条普通边都不加 | `TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides`，`TestP4_FunctionSizeCountsWhatALoadBoolPasses` 七段 |

  第三行只有手写指令序列的测试看得到：前端生成的 `C` 不为 0 的 `LOADBOOL` 后面总跟着另一条 `LOADBOOL`，那一条的普通边同样到得了测试。
  linux/arm64 的 `AnalyzeNative` 是另一个文件里的同一段，前四种改法在 `qemu-aarch64` 里各做了一遍，失败的是同样的七段、一段、两段和一段。

  P3 的规则（`literalTestOutcome` 和 `emitCompareTerm` 里用它的一段）做了十种改法，P3 构建，跑 `internal/gibbous/wasm`、`internal/crescent` 两个包，以及 `test/difftest` 里名字以 `TestTiered`、`TestP3`、`TestAuto` 开头的测试和上面三个 `TestDiff_`：

  | 改法 | 失败的测试 |
  |---|---|
  | 去掉规则（结果一律算作不知道） | `TestCFG_TestOfABooleanLiteral` 八段，`TestTiered_DeadBranchWithCodeATierDeclines`（进入 0 次） |
  | 测试走哪一侧算成相反的 | `TestCFG_TestOfABooleanLiteral` 八段，`TestTranslate_TestOfABooleanLiteral` 八段，`TestTiered_BooleanLiteralShortCircuit`，`TestTiered_BooleanLiteralCondition`；之后的测试不结束，`test/difftest` 以超时结束 |
  | 测的是别的寄存器时也适用 | `TestCFG_TestOfABooleanLiteral` 两段 |
  | 不要求 `LOADBOOL` 与测试在同一个块里 | `TestCFG_TestOfABooleanLiteral_NotInTheSameBlock`，`TestP3_Tiered` 的 `p3_unm_not` |
  | 只认 `TEST`，不认 `TESTSET` | `TestCFG_TestOfABooleanLiteral` 四段，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | 控制流图用规则、翻译时不用 | `TestTranslate_TestOfABooleanLiteral` 八段，`TestTiered_BooleanLiteralShortCircuit`，`TestTiered_BooleanLiteralCondition`，`TestTiered_DeadBranchBehindBooleanLiteral`，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | 翻译时用规则、控制流图不用 | `TestCFG_TestOfABooleanLiteral` 八段，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | `TESTSET` 走跳转的一侧时不赋值 | `TestTranslate_TestOfABooleanLiteral` 两段，`TestTiered_BooleanLiteralShortCircuit`，`TestTiered_DeadBranchBehindBooleanLiteral`，`TestTiered_DeadBranchWithCodeATierDeclines` |
  | `TESTSET` 不走跳转的一侧时也赋值 | `TestTranslate_TestOfABooleanLiteral` 两段 |
  | 不走跳转时发射的是另一条边 | `TestTranslate_TestOfABooleanLiteral` 四段 |

  最后两行只有执行手写指令的那个测试看得到，原因与 P4 的表相同。规则不看 `LOADBOOL` 的 `C`：`C` 不为 0 的 `LOADBOOL` 使下一条指令成为块的开头，「在同一个块里」已经把它排除了。

## 2026-12-02：内层函数用到的全局变量名被登记进外层函数的常量表（#415）

- **现象**：内层函数读写全局变量时，名字除了进它自己的常量表，还进了外层每一层函数的常量表。`local function f() return gname1 + gname2 end local o = {}` 的主代码块，`luac5.1` 是 0 个常量，望舒是 2 个。
  三种构建都一样，前端一直是这样。[#415](https://github.com/Liam0205/wangshu/issues/415) 里的脚本有 300 个内层函数各读一个全局变量，外层后面的 `o:nomethod()`、`o.nofield.x`、`o.nofield()`
  报错时名字是 `'?'`（`lua5.1` 报 `method 'nomethod'`、`field 'nofield'`）：外层自己的常量被挤到第 257 个之后，放不进 RK 操作数。#400 因此不要求外层函数自己用到 256 个常量。
  是上面三节的修复的独立审查列出的存量差异；它让那三节的两处说法不成立（常量个数的上限与官方相同、三个文件里 `SELF` 的常量下标不同的原因），所以放在同一组提交里修。
- **原因**：`resolveName` 沿外层函数往上找，每一层找不到时都走到末尾的 `strK`。官方分成两个函数：`singlevaraux` 只回答是局部变量、upvalue 还是全局变量，`singlevar` 给最内层登记常量。
- **修法**：照官方拆开。`resolveLexical` 只做查找，`resolveName` 在结果是全局变量时登记常量。规则写在 [04](./04-frontend-parser-codegen.md) §8.4。
- **与 `luac5.1 -l` 比较**（#400 一节的 86 个文件、427 个函数）：常量个数与 `luac5.1` 相同的函数从 349 个变成 391 个；比它多的从 54 个变成 1 个
  （`db.lua` 第 70 行的 `1+1 and (not 1 or g.x())`，`not` 不折叠常量，[#407](https://github.com/Liam0205/wangshu/issues/407) 已登记）；比它少的 35 个是 `luac5.1` 把 `nil`、布尔值放进常量表的那些（同一个 issue）。
  指令、寄存器个数、常量个数全部与 `luac5.1` 相同的文件从 26 个变成 49 个。`SELF` 的比较见 #400 一节。
- **验证**：
  - `internal/frontend/compile` 的 `TestGlobalNameIsAConstantOfTheFunctionThatUsesIt` 三段：两层函数里读两个全局变量，只有最内层有这两个常量；经 upvalue 找到的名字哪一层都不登记；
    262143 个数字常量后面接一个读全局变量的内层函数，编译通过（`lua5.1` 相同）。
  - `test/difftest` 的 `TestDiff_GlobalNamesOfInnerFunctions`（每种构建）五段：300 个各读一个全局变量的内层函数后面，方法不存在、字段是 nil 时取下标、字段是 nil 时调用（报错带名字），
    字符串方法调用，以及内层函数读到各自的全局变量；与 `lua5.1` 比较。
  - 把 `codegen.go` 换回修改前（`go test -overlay`，三种构建）：前一个测试的第一段和第三段失败，后一个测试报错的三段失败；另外两段修改前后结果相同。
    #415 里表格最后一行的 `('abc'):upper()` 在这条分支上修改前后都是 `ABC`（#400 已经修了），在 master 上是 `attempt to call method '?'`。

## 2026-12-02：同一个 State 上反复加载代码块时 arena 按加载次数的平方增长（#420）

- **现象**：同一个 `State` 上反复 `loadstring`（或者宿主反复 `Compile` 加 `Run`），arena 的容量按加载次数的平方增长。`for i = 1, 30000 do loadstring("return 0") end`
  在 23000 次和 23200 次之间碰到 arena 的 2 GiB 上限，报 `internal VM panic: arena: cannot grow to … bytes (max 2147483648)`（要的字节数随这个 `State` 上已有的分配略有出入），`pcall` 接不住，
  之后这个 `State` 加载不了新的代码块（出错之前加载过的程序照常执行，要分配的也成功）；官方 5.1.5 正常结束，占用不随加载次数增长：每个检查点做两次完整回收之后读到的一直是 29 KB，循环当中每次加载之后读到的在 30 到 64 KB 之间。
  出错之前 `collectgarbage("count")` 看不出来（16000 次之后是 387 KB），进程向系统要的内存已经是 2.2 GB。量的是默认构建；出问题的代码三种构建共用（下面变异表的第一行在三种构建上都使 24000 次加载的测试失败）。[#420](https://github.com/Liam0205/wangshu/issues/420)，
  是审查 #400 一组修复时独立审查者的探测脚本碰到的。
- **原因**：每个 `State` 在 arena 里有一段原型字段缓存（每个原型一个字，放 `MaxStack`、参数个数和两个可变参数标志；PW10 时为在 Wasm 里建帧的调用快路径准备的，翻译器现在没有读它的代码）。
  `LoadProgram` 每次都把这一段释放、再按现在的原型个数重新分配。新的一段总比刚释放的那一段大一个字，释放的那一段放不下它，只能从 arena 的末尾再要；从量到的增长看，释放掉的各段后来也没有被别的分配用上。
  这里还有一个前提：这次加载的主闭包分配在旧段后面，旧段释放时不在 arena 的末尾。旧段在末尾时释放会让 arena 的末尾退回去，新段原地接着扩，增长就与加载次数成正比
  （白盒探测：修改前加载 500 次，arena 的末尾前进 996544 字节；先备好 700 个两个字的空闲块、让主闭包从里面拿，只前进 7184 字节）。这个条件只在白盒探测里造出来过，脚本里量到的都是平方。
  加载 n 次一共要了约 4n² 字节：按这个算式 8000 次是 2.56 亿字节，23170 次是 2 GiB，与出错的位置相符。
  另有一处同样按次数增长的代价在时间上：bridge 里按原型编号索引的 profile 下标表（`GrowProfileIndex`）每次加载都新建一个数组、把旧的复制过去。
- **修法**：缓存段的容量按 2 的幂走（`extendProtoCache`，从 16 个字起）。段里还有位置时，`LoadProgram` 只写新加的原型的字；满了才换一段容量翻倍的（一次加载带来的原型多于两倍容量时接着翻，翻到放得下为止），把全部的字重写一遍，并更新放段基址的那个字。
  这样各段合计不超过最后一段的两倍。换段时先分配新的一段、分配成功之后再释放旧的：arena 到达上限时 `AllocWords` 以 panic 报错（`Program.Run` 把它转成错误返回），宿主拿到错误之后还会接着用这个 `State`，
  所以分配失败时 `State` 记着的必须还是完整的、没有被释放的旧段。代价是换段的那一刻新旧两段同时在 arena 里：旧段正好在 arena 的末尾时，先释放可以原地扩，先分配要同时放下两段，
  arena 的上限很小、缓存段占其中相当一部分时会早一次翻倍碰到上限。白盒探测，新 `State` 上反复加载同一个代码块直到报上限，上限取 100000、120000、200000、400000 字节，代码块取 1 个和 41 个原型两种：
  先备好 1500 个两个字的空闲块、让主闭包从里面拿（旧段在 arena 的末尾）时，41 个原型的代码块在四种上限下装下 2009、4059、8159、16359 个原型，先释放再分配是 4059、8159、16359、32759 个，
  修改前是 6396、8897、18901、43911 个；不备空闲块时两种顺序在八种组合里装下的一样多（41 个原型的是 4059、4059、8159、16359 个，1 个原型的是 2142、3392、4296、8604 个），
  修改前是 984、1066、1394、1968 个和 165、179、228、318 个（各组数都只算成功的加载）。反过来先释放再分配，失败之后 `State` 记着一段已经在空闲链表上的内存，下一次加载把它再释放一遍，这期间分到这块内存的对象就被写坏
  （量到的是一个 60000 字节的字符串读出来长度为 0，再往后的一次回收不返回）。`GrowProfileIndex` 改成用 `append` 扩。缓存段没有读它的代码这件事没有动：要不要把它整个去掉需要决定，登记在 [#421](https://github.com/Liam0205/wangshu/issues/421)。
- **量到的结果**（默认构建，`loadstring("return 0")`，每个版本量三遍，`GOMAXPROCS=3`；这台机器是多人共用的，量之前和之后的 1 分钟 load 是 8.1 和 9.2）：

  | 加载次数 | master | 修改后 |
  |---|---|---|
  | 8000 | 0.40 到 0.41 秒 | 0.01 秒 |
  | 16000 | 2.16 到 2.18 秒 | 0.02 秒 |
  | 23000 | 3.98 到 4.04 秒，进程向系统要的内存 4.3 GB | 0.03 秒，30 到 31 MB |
  | 60000 | 到不了 | 0.08 到 0.09 秒，65 到 69 MB |

  表里进程的内存按 10⁶、10⁹ 字节算成 MB、GB。同一次测量里换成 `GOMAXPROCS=1`：master 是 0.42 到 0.44、2.19 到 2.25、4.08 到 4.14 秒，修改后 23000 次是 0.04 到 0.05 秒、60000 次是 0.12 秒（77 MB）。
  只改缓存段、下标表仍然每次复制时，60000 次在 `GOMAXPROCS=3` 下是 2.23 到 2.24 秒，在 `GOMAXPROCS=1` 下是 5.10 到 5.16 秒（每次复制留下的旧数组由 Go 的回收器回收，多几个核时这部分工作在别的核上做）。
  修改后 `collectgarbage("count")` 仍然随加载次数增长（60000 次之后 1462 KB，官方 30 KB，都是两次完整回收之后读的）：每次加载留下一个主闭包（16 字节，一直是回收器的根），
  加上缓存段里的位置（段的容量是 2 的幂，60000 个原型时是 65536 个字；摊到每次加载是 8 到 16 字节，修改前正好 8 字节）。`return 0` 没有字符串常量，原型本身在 Go 的堆上，都不在这个数里。
  主闭包不回收是 [#359](https://github.com/Liam0205/wangshu/issues/359) 的范围。量的只有这一种代码块（每次加载一个原型）。
- **验证**：
  - `internal/crescent` 的 `TestProtoCache_WordsFollowTheProtosAcrossLoads`：一个有五个原型的代码块（不带参数、三个参数、两种可变参数）加载 120 次，每次之后经放基址的那个字把全部缓存字读出来与原型核对；
    段一共换 7 次。`TestProtoCache_ArenaStaysProportionalToTheLoads`：加载 6000 次，arena 的容量增长不超过 8 MiB（每次按确切个数重新分配时用掉 137 MiB，容量增长 256 MiB）。
    `TestProtoCache_OneLoadThatNeedsTheRoomDoubledTwice`：新 `State` 第一次加载一个有 41 个原型的代码块（容量从 16 翻两次到 64），再加载一个 501 个原型的（128、256、512 都不够，到 1024）。
    `TestProtoCache_AllocationFailsWhenTheSegmentMoves`：arena 上限 64 KiB，加载 16 次之后把 arena 填满、只留下三个两个字的空闲块，接着三次加载各自分到主闭包、在换段的分配上失败；
    每次失败之后 `State` 记的段地址、容量、放基址的字都不变，空闲链表上的字节数只少了主闭包的 16 字节，原来 16 个原型的缓存字还在。
  - `internal/bridge` 的 `TestGrowProfileIndex_OneAtATime`：下标表一格一格长到 20000 格，已经缓存的格子还在、新的格子是空的、整个数组被复制的次数不超过 100。
  - `test/regression` 的 `TestIssue420_ManyLoadsOnOneState`（每种构建）：arena 上限 64 MiB，`loadstring` 24000 次并逐个调用，结果正确，之后同一个 `State` 还能加载和执行。
    `TestIssue420_StateAfterTheArenaLimitIsReachedByLoading`（每种构建）：arena 上限取 256、384、448 KiB 三种，先建两个 60000 字节的字符串再丢掉，反复 `loadstring` 直到报上限，
    然后依次重建第一个字符串、读它、加载一个新的代码块（再失败一次）、再读、建第二个字符串、读两个、再加载一次、再读两个；每一步要么报 arena 到达上限的错误（`arena: cannot grow` 或者 `exceeds max capacity`，arena 别的报错算失败），要么给出正确的值：重建成功的字符串读出来是完整的，重建时碰到上限的那个读出来是 nil。
    这个测试能不能发现「先释放再分配」取决于上限：重建的字符串要正好分到被重复释放的那一段。在 192 到 768 KiB 之间试过的九个上限里，224、256、352、384、416、448 KiB 六个在这种改法下失败（三种构建相同），192、320、768 KiB 三个通过，所以取的是其中三个会失败的。不依赖上限的检查是上面的 `TestProtoCache_AllocationFailsWhenTheSegmentMoves`。
- **变异**（三种构建，跑上面七个测试和修改前就有的 `TestGrowProfileIndex_NeverShrinks`；三种构建的结果相同）：

  | 改法 | 失败的测试 |
  |---|---|
  | 每次按确切个数重新分配 | `TestProtoCache_` 前三个（容量不是 2 的幂；6000 次加载使 arena 增长超过 8 MiB），`TestIssue420_ManyLoadsOnOneState`（不到 0.1 秒报 arena 不能再增长） |
  | 容量每次加 64 个字 | `TestProtoCache_` 四个（前三个是容量不是 2 的幂；第四个是该失败的那次加载成功了） |
  | 容量取当前个数的两倍 | `TestProtoCache_` 前三个（容量不是 2 的幂；这种改法的总量同样与加载次数成正比，测试拦下它靠的只是「容量是 2 的幂」这条约定） |
  | 一次加载只翻一倍 | `TestProtoCache_OneLoadThatNeedsTheRoomDoubledTwice`（41 个原型时容量是 16） |
  | 段里还有位置时不写新加的字 | `TestProtoCache_` 的第一、二、四个 |
  | 换段时不更新放基址的字 | `TestProtoCache_` 前三个 |
  | 换段时不重写原有的字 | `TestProtoCache_` 前三个 |
  | 换段时先释放旧段再分配 | `TestProtoCache_AllocationFailsWhenTheSegmentMoves`、`TestIssue420_StateAfterTheArenaLimitIsReachedByLoading` |
  | 换段时不释放旧的一段 | 没有测试失败：多占的是各段之和，不超过最后一段的大小，量不出来 |
  | 下标表每次新建并复制 | `TestGrowProfileIndex_OneAtATime`（复制 19999 次） |
  | 下标表扩的时候丢掉已缓存的格子 | `TestGrowProfileIndex_OneAtATime` |
- **没有在这里做的**：加载中途分配失败时，这次加载的原型已经追加进 `State` 的原型表、主闭包也可能已经记下，宿主每重试一次就再追加一份（上面第四个缓存测试里三次失败的加载各留下一个主闭包）。
  修改前也是这样；arena 到达上限之后 `State` 该是什么状态要一起决定，记在 [#376](https://github.com/Liam0205/wangshu/issues/376)。

## 2026-12-06：arena 的上限不是 8 的倍数时，扩到上限报 `backing size mismatch`（#429）

- **现象**：`Options.MaxArenaBytes` 不是 8 的倍数（例如 100001、300001）时，arena 第一次要扩到上限，报的是内部错误 `arena: backing size mismatch: want >=100001 bytes, got 100000`，
  这时离上限还远（上限 100001 时底层数组还是 64 KiB）；之后 arena 记的容量比底层数组长，同一个 `State` 上后面的执行可能报 Go 的下标越界。三种构建相同。
  核对 `arena.New` 对这两个数的处理时在 master 上另外量到三件事，都出在「初始容量和上限各自怎样取整、谁先谁后」上，一起修了：
  1. 初始容量和上限传同一个不是 8 的倍数的数（都传 100001）时 `NewState` panic，报 `arena: InitialBytes 100008 exceeds MaxBytes 100001`：初始容量先向上取整，再与没有取整的上限比。三种构建相同。
  2. `InitialArenaBytes` 在 4 GiB 以下 7 个字节以内（0xFFFFFFF9 到 0xFFFFFFFF）时，向上取整在 32 位里回绕成 0。默认构建和 P4 构建上 `NewState` 正常返回，arena 从容量 0 开始（`ArenaCapKB()` 是 16）；
     P3 构建上报 `memadapter: memory.grow(1 pages) failed (cur=0 need=64 bytes)`。
  3. P3 构建先按给的初始容量建好 wazero 的线性内存，再调 `arena.New`；`arena.New` 因为初始容量超过上限而 panic 时，线性内存已经建好并且没有人关。初始容量很大时每次这样的 `NewState` 留下几 GiB 的地址空间：
     初始容量 0xFFFFFFF8 或者第 2 条里的那几个值，一次调用之后进程的虚拟内存多 4.0 GiB；2 GiB 加 1 时多 2.1 GiB。同一个进程里依次用 0xFFFFFFF8、0xFFFFFFF9、0xFFFFFFFF、2 GiB 加 1 调四次：
     第三次用了 988 毫秒，之后进程的常驻内存是 4.2 GB；第四次没有返回，进程在两秒之内超过量的时候给它设的 6 GiB 内存上限，被杀掉。初始容量只比上限大几个字节的小例子（100002 对 100001）量不出增长。
- **原因**：`grow64` 在容量超过上限的一半时把新容量直接取成上限，底层数组按字分配（`newCap / 8` 向下取整），比容量短 1 到 7 个字节；容量字段先赋了值，`setBacking` 随后才发现数组不够长而 panic。
  `arena.New` 对初始容量向上取整到 8（在 32 位里算），对上限没有处理，两个数取整之后才比较。P3 构建的 `newStateArena` 自己读这两个数去建线性内存，不知道 `arena.New` 会不会接受它们。
- **修法**（`internal/arena/arena.go`、`internal/crescent/arena_p3.go`）：
  - 两个数的处理收进一个函数 `arena.Options.Sizes`，`arena.New` 和 P3 的 `newStateArena` 都用它，后者在建 wazero runtime 之前调用，所以不被接受的选项在什么都还没建的时候 panic。
  - 上限向下取到 8 的倍数。上限是「不能超过」的数，所以向下；这样 `grow64` 和 `Compact` 里不会再出现不是 8 的倍数的容量。上限不足 8 字节时 panic（`MaxBytes N is less than a word`）。
  - 初始容量先与给定的上限比（比的是使用者传进来的两个数，报错里打印的也是这两个数），大于上限就 panic；不大于时在 64 位里向上取到 8 的倍数，超过取整之后的上限就取上限。
    初始容量和上限都传 100001 时，arena 从 100000 字节开始。使用默认上限时，初始容量为 0xFFFFFFF9 至 0xFFFFFFFF 的请求在三种构建上都会报 `InitialBytes … exceeds MaxBytes …`。显式指定上限 0xFFFFFFFF 时，这些初始容量都取整为 0xFFFFFFF8。
  - P3 的 `MemoryHolder` 用 `Grow(0)` 查询当前页数，再按 64 位计算字节数。最后一页分配后，65536 页共 4 GiB，wazero 的 `Size()` 在这个边界返回 0。`TestEnsureBytesLastWasm32Page` 用页数模拟从空内存、65535 页和 65536 页开始的连续容量请求，不实际分配 4 GiB。
  - `setBacking` 多带一个参数（新的容量），检查通过之后才在同一步里改容量字段和底层数组。底层数组的工厂函数交回的数组不够长时照样 panic，但 arena 还是原来的样子。
    交回的数组超过上限时单独报 `backing of N bytes exceeds max capacity M`（原来与「不够长」共用一句 `want >=4096 bytes, got 4104`，读起来像是短了）。
- **测试**：
  - `internal/arena` 的 `TestNew_MaxBytesRoundedDownToWords`：九个上限（8 的倍数和不是的，其中 100008、100012、100015 用来分清取整到 8 和取整到 16），把 arena 填到报 `cannot grow`，
    断言容量正好是不超过上限的 8 的倍数、底层数组与容量一样长，剩下的位置逐字分得出去，再要一个字又报 `cannot grow`。
    `TestGrow_BackingTooShortLeavesTheArenaAlone`：工厂函数交回少一个字的数组，断言 panic 之后容量、底层数组、之前写的字都不变，下一次分配同样报错，工厂函数恢复之后扩容成功。
    `TestOptionsSizes`：二十三组初始容量和上限，十三组断言得到的两个数，十组断言 panic 的全文。
    `TestNew_StartsWithTheSizesOfItsOptions`：初始容量和上限都是 100001 时向工厂函数要的正好是 12500 个字，arena 从上限开始、填满之后报 `cannot grow`；四组不被接受的选项不向工厂函数要内存。
    `TestSetBacking_BackingLongerThanTheCeiling`：工厂函数多交回 4 个字、没有超过上限时原样接受；超过上限一个字时报新的那句，arena 不变。
  - `test/regression`（三种构建）：`TestIssue429_ArenaLimitNotAMultipleOfEight`，七个上限，一段脚本把 arena 占满（只接受 arena 到达上限的两种错误），断言容量正好是不超过上限的 8 的倍数，
    之后同一个 `State` 上再执行会分配和不会分配的两段脚本各三次、中间 `Collect()`，每一步要么结果正确要么报到达上限的错误。
    `TestIssue429_InitialArenaBytesAtTheLimit`，六组初始容量和上限，断言 arena 开始时的容量，并执行一段脚本。
    `TestIssue429_InitialArenaBytesAboveTheLimit`，六组初始容量大于上限的选项，断言 `NewState` panic 的全文，并且（Linux 上，读 `/proc/self/statm`）每次调用之后进程的地址空间没有多出 1 GiB。
  - 把 `arena.go`、`arena_p3.go` 换回修改前（`go test -overlay`；`TestOptionsSizes` 测的函数修改前没有，不参与）：其余七个测试都失败，默认构建和 P3 构建相同，三个回归测试在 P4 构建上也都失败。
    `TestNew_MaxBytesRoundedDownToWords` 所在的测试进程另报下标越界；`TestIssue429_InitialArenaBytesAboveTheLimit` 在 P3 构建上失败在地址空间那一条上。
- **变异**（默认构建，`./internal/arena/ ./internal/crescent/` 和 `test/regression` 的 #420、#429 两组，经 `go test -overlay` 施加；最后一行改的是 `arena_p3.go`，另在 P3 构建上执行）：

  | 改法 | 失败的测试 |
  |---|---|
  | 上限不取整 | `TestNew_MaxBytesRoundedDownToWords`、`TestOptionsSizes`、`TestNew_StartsWithTheSizesOfItsOptions`、`TestIssue429_ArenaLimitNotAMultipleOfEight`、`TestIssue429_InitialArenaBytesAtTheLimit` |
  | 上限向上取整 | 同上五个 |
  | 上限取到 16 的倍数 | 上面五个里除 `TestNew_StartsWithTheSizesOfItsOptions` 之外的四个 |
  | 容量字段在检查之前赋值 | `TestGrow_BackingTooShortLeavesTheArenaAlone`、`TestSetBacking_BackingLongerThanTheCeiling` |
  | 不检查数组够不够长 | `TestGrow_BackingTooShortLeavesTheArenaAlone` |
  | `setBacking` 不改容量字段 | 十三个：`internal/arena` 的 `TestNew_MaxBytesRoundedDownToWords`、`TestGrow_BackingTooShortLeavesTheArenaAlone`、`TestNew_StartsWithTheSizesOfItsOptions`、`TestSetBacking_BackingLongerThanTheCeiling`、`TestGrowPreservesContent`、`TestCustomBacking`、四个 `TestCompact_*`，`internal/crescent` 的 `TestNewWithOptions_InitialBytesRespected`，回归测试的 `…ArenaLimitNotAMultipleOfEight`、`…InitialArenaBytesAtTheLimit` |
  | 不检查数组超过上限 | `TestSetBacking_BackingLongerThanTheCeiling` |
  | 数组超过上限时报「不够长」的那一句 | `TestSetBacking_BackingLongerThanTheCeiling` |
  | 初始容量在 32 位里取整 | `TestOptionsSizes` |
  | 初始容量取整之后不压到上限 | `TestOptionsSizes`、`TestNew_StartsWithTheSizesOfItsOptions`、`TestIssue429_InitialArenaBytesAtTheLimit` |
  | 初始容量取整之后才与上限比 | `TestOptionsSizes`、`TestNew_StartsWithTheSizesOfItsOptions`、`TestIssue429_InitialArenaBytesAtTheLimit`、`TestIssue429_InitialArenaBytesAboveTheLimit` |
  | 上限不足 8 字节时不报错 | `TestOptionsSizes` |
  | P3：先建线性内存，再调 `Sizes` | 默认构建没有测试失败（不涉及）；P3 构建 `TestIssue429_InitialArenaBytesAboveTheLimit` |
- **没有在这里做的**：arena 到达上限之后 `State` 该是什么状态（会分配的执行大多失败，要宿主 `Collect()`）是 [#376](https://github.com/Liam0205/wangshu/issues/376)、[#378](https://github.com/Liam0205/wangshu/issues/378) 的范围。
  `State` 没有 `Close`，P3 构建里正常建成的 `State` 的 wazero runtime 和线性内存同样没有人关（`arenaCleanup` 没有调用它的代码），与 P4 的代码页一起记在 [#328](https://github.com/Liam0205/wangshu/issues/328)。

## 相关

[00-overview](./00-overview.md) · [../engineering](../engineering.md) ·
[12-testing-difftest](./12-testing-difftest.md)

> **补记（同轮第二次审计）**：上面那条「兄弟写法都便宜」的结论只对**单次调用**成立。把同样的工作摊到
> 多次调用上——99 次、每次 2^20-6 个元素——仍然完全参与比对，两侧合计约 11 秒，而指令计数钩子拦不住它
> （每次移位都在一次 C 调用内部完成）。所以 prelude 又加了**累计**预算（`__shiftTotal`，上限 2^22），
> 并由 `internal/oracle` 的 `TestInsertShiftCumulativeBudget` 固定；实测把预算去掉或调得过紧都会让它变红。
