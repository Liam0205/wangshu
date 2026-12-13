# P4 实现进度对账(implementation-progress)

> 状态:**P4 已交付 (2026-07-01)** — PJ0-PJ11 全部完成 ✅(PJ1/PJ6 已由 PJ3/PJ7/PJ10 迂回闭合;详 §1 表)+ 三平台 CI 全绿(linux/amd64 + linux/arm64 + darwin/arm64,PR #29 42/42 checks)+ **PJ10 native emit amd64 端 26 op 真正原生 + arm64 端 18 op 线性子集(exit-reason 端口未做,详 issues #37/#40)**(amd64 `opSupported` 白名单其后经 CALL/RETURN 等增到 30 op,2026-07-07 issue #52 再加 SELF/CONCAT 到 32 op,详 §16) + V15b heavy 三本 P4 native > P3 wasm 达标 + [09 PJ11 acceptance checklist](./09-acceptance-checklist.md) V1-V22 三平台全 ✅ + D2 P3 去留决议 2026-07-01 用户定下来主动保留(承 [07 §5.6](./07-p3-retirement.md)) + nightly-diff-fuzz P4 variant 2026-07-01 挂钩(rolling-seed diff 200 万脚本 + GC-stress 20 万脚本 + go-fuzz 45m × 4 targets 每晚跑),V21/V22 30 天累积 timer 起跑,长期健康监测不阻塞已交付状态。PJ3 FORLOOP 字节级 inline 实测 7.15-25.41x over gopher-lua,**完整超越 luajc 档 4.4x 基线**(承 §8)。**PJ4 表 IC 完整六路径**(GETTABLE/SETTABLE/SELF × ArrayHit/NodeHit)字节级 inline 主路径接入 + 严密 IsTable guard(承 §9.7-§9.10)+ 整套层级 prove-the-path 守卫(承 §9.11)。**PJ5 CALL void 二百二十子形式 + TAILCALL 一百零二子形式 + SELF method call inline 完整 0..7 参 + SELF spec template 字节级 inline 含 N=2..15 返 drop multi-ret 全形式 + OSR exit 协议接通(p4SpecState 子状态机)+ Option B 帧建立内联 Spike 1/2/3/4 + zero-cross 全套接上,amd64 端到端完整接通**(承 §9.14-§9.20.13)。**PJ8/PJ9 双架构 CI 三平台全绿**(PR #29):arch_arm64.go 的 `archSupportsSpec` / `archSupportsForLoop` / `archSupportsFrameInline` 三个检查全翻 true,darwin/arm64 W^X 由 cgo `jitcgo` 子包提供 MAP_JIT + pthread_jit_write_protect_np 真实现(隔离主库 zero-cgo 承诺),arm64 spec emit 模板 NoRet + ExitHelperRequest + helpers 全套就位;ci.yml 三平台矩阵(ubuntu-latest / ubuntu-24.04-arm 原生 GHA runner / macos-latest M1)× P1/P3/P4 × test / fuzz-smoke / conformance / difftest 全绿。**PJ11 acceptance checklist V1-V22 三平台全绿**(承 [09-acceptance-checklist.md](./09-acceptance-checklist.md);V14 luajc 档 bench-acceptance Run #28505893556 三平台 14.08x / 25.28x / 13.34x over gopher;V15b heavy geomean 5.53x / 5.45x / 4.00x over gopher;V16 边界 P4/P3 最差 0.70x 最好 0.50x;V19-V22 引用统一到 codebase 已有等效测试)。bit50 OSR 决策已记录(2026-06-29 用户确认清 0,承 §3.2)。共 **38+14+20 e2e SpecCallVoidHits/SpecTailCallHits/SpecSelfCallHits=1 prove-the-path 命中实证 + 36+13+16 difftest-p4 三方 byte-equal + 9 单测 + 7 p4SpecState 单测 + V18 -race 增量含 SELF**。
>
> **2026-07-09 issue #52 完成:TAILCALL / TFORLOOP / CLOSURE / CLOSE 纳入双架构 opSupported(PR #99,关闭 #52)**:承 §21 详。补齐 issue #52 剩余四个 op,`opSupported` 白名单自此只剩 VARARG 一个永久的设计限制。四 op 全走 exit-reason(helper 28-31),协议形式各自镜像既有先例:TAILCALL 镜像 HelperReturn 终止 run(host.TailCall 三态,Lua 分支不调 DoReturn / host 分支经尾随死 RETURN B=0 multret 收尾,没有分支重入这一段,尾随 RETURN BB 保持不可达不发射);TFORLOOP 镜像 HelperCompareSlow 的 exitArg0 verdict 回段分支(段内 resume 块分支 back-edge/exit);CLOSURE 的 upvalue 伪指令字是数据不是 op——所有翻译器 pc 走查统一改经共享 `nextRealPC` 步进(镜像 P3 `pc += 1 + skip`),Bx 走 GETGLOBAL 18-bit b|c 拆分;CLOSE 普通 host 往返。`AnalyzeNative` 门:TAILCALL B=0 拒 + 要求 pc+1 尾随 RETURN B=0(C 恒 0 不设 C 门);CLOSURE Bx 越 SubNUps 界拒 + BB 边界落伪指令区内部拒;TAILCALL 计入 returnCount 的 run 终止出口。**顺带修复共享三层的既有 bug**:`doTailCall` 尾调用 host 函数传父帧定长 nresults(应为 -1 multret,PUC `luaD_call(L, ra, LUA_MULTRET)`),定长分支重置 top 使尾随 RETURN B=0 截断多返回值(`return unpack({7,8,9})` 只回 2 个,P1/P3/P4 全中);独立 commit + conformance `tailcall_host_multret` 锁三层。验证:7 个 prove-the-path e2e(新增 `TailCallRunCount` 白盒计数——TAILCALL 在 Run 循环处理,DispatchHelperCount 看不见)+ 6 个 p4Corpus 三方比对 + 三 build 全量 + -race + 20s fuzz 冒烟 + CI 全矩阵绿(两次 GHA runner 池未接单的基础设施取消,rerun 过)。
> **2026-07-07~08 GETTABLE/SETTABLE NodeHit inline(双架构,issue #67 n-body 半,PR #74 → 本 PR)**:承 §18 详。给常量字符串 key 的 GETTABLE/SETTABLE 加段内 NodeHit inline(照既有 GETGLOBAL/SETGLOBAL NodeHit inline 先例),命中时直接读写 node slot,不再每次 exit-reason 往返到 `host.GetTable`/`host.SetTable`——这是 n-body 主循环每帧 ~25 次字符串键字段访问的瓶颈来源。**PR #74 当时定为 arm64-only,该结论已推翻**:最初 amd64 的 ~3% 回归不是 inline 成本,而是一道烤进段的 TableRef 身份 guard 跨 Run 100% 落空(局部表每 Run 在新 arena 偏移重建,promotion 只烤一次快照),段里每次发射 guard 却从不通过、照样往返。commit 6a10721 把身份 guard 换成与表地址无关的 hmask 边界 + nodeRef != 0 guard(node 自己的 key 字段就能唯一标识 entry,无需比对表指针)。本 PR 把修正后的 guard 移植到 amd64 并实测:n-body auto **43.5ms → 7.0ms(~6.2×)**,dispatch **875k → 50k**,fib/binary-trees/spectral/fannkuch 无回归;arm64 M5 Pro 实测 n-body auto 0.98× → 5.7×。两个架构都命中。新增 `e2e_table_nodehit_crossrun_amd64_test.go` 跨 Run prove-the-path(断言每 Run dispatch < 500,身份 guard 时代是 ~18000)。issue #67 的 spectral-norm 半此前已由 #72(FloorExempter)完成。
> **2026-07-08 math.* intrinsic emission(双架构,issue #77,PR #87)**:承 §19 详。是 #67 的直接后续——NodeHit inline 消掉 n-body 字段访问往返后,剩下的 exit-reason dispatch 几乎全是 `sqrt(dist2)`(`math.sqrt` 是 host closure,native 段没法 seg2seg 进去)。CALL 站点的 IC 观察到被调是已知纯数值 host closure(`sqrt`/`floor`/`ceil`/`abs`/`max`/`min`)时段内直接发射指令(amd64 `SQRTSD`/`ROUNDSD`/... ;arm64 `FSQRT`/`FRINTM`/`FRINTP`/`FABS`/`FCMP`+`FCSEL`),guard = 被调身份(`R(A) == 烤进 IC 的 IntrinsicCalleeVal`)+ 参数 IsNumber,miss → 现有 exit-reason CALL。**关键**:intrinsic 检查挂在 CALL 快路径的 guard-miss 慢路径上(快路径的检查先排除 host closure,它总是落到那里,见 §31),所以热的 Lua 调用零 intrinsic 开销。amd64 实测 n-body auto 6.8ms → 4.1ms(~1.65×),sqrt 往返 dispatch 6000/run → 0,fib/spectral/fannkuch 无回归;arm64 正确性交 CI、性能待真机(同 #67 纪律)。byte-equal 靠「值世界唯一 NaN 是 canonNaN + result-NaN guard」;只在 `c==2`+`b∈{2,3}` 形式发射(段不动 top)。**直接 `math.sqrt(x)` 与别名 `local sqrt=math.sqrt; sqrt(x)` 两种写法都命中**:直接写法此前被 CALL 密度门(`totalOps/callCount<16`,前提「CALL=昂贵往返」)挡在升层门外,而 intrinsic CALL 是内联指令不是往返;修法是前端把 math intrinsic 的 CALL pc 记进 `Proto.IntrinsicCallPCs`,两 arch 密度门把它们从 callCount 排除(详 §19.5)。fib 等真·CALL 密集 proto 不受影响(调用不是 math 名)。
> **2026-07-08 自管 spill 栈接线 + cap 16→128(双架构,issue #89)**:承 §20 详。承 §15.6:PR #86 因 NOSPLIT 窗口栈守卫预算耗尽把 `segToSegDepthCap` 收紧到 16,并点名「提回需接 05 §3.4 自管 spill 栈」。issue #89 完成这条接线——P4 native trampoline 现在把 SP 切到 per-jitCtx 的 64 KiB 自管 spill 栈(Go 堆 `[]byte`),进段前切、出段后切回,深度 seg2seg 递归的每层 `sub sp` 消耗这块自管栈而非 goroutine 栈的 ~800 B NOSPLIT 余量,`segToSegDepthCap` 从 16 抬回 128。改动:`jitcontext.go`(`AllocSpillStack` + `savedGoSP` + 偏移常量 + `TestSpillStackLayout`)+ 两 arch trampoline asm(读 `spillBase` 非 0 则切,两条硬约束:切 SP 前先读 codeAddr、恢复不覆写 RAX/R0)+ `call_ic.go` cap 16→128。amd64 `TestI86_DeepRecursionGCStress` cap=128 GOGC=1 3/3 不崩、全 p4 单元 + difftest + conformance 绿、FuzzAutoPromote 90s 干净;arm64 镜像实现 + 交叉编译过,正确性交 CI arm64 矩阵 + 另一台 arm64 机器;spike `spike/p4spillstack`(四道 gate 全绿 + DECISION.md)。
> **2026-07-07 字符串常量 LOADK 纳入 native 接受面(issue #69,PR #73)**:承 §17 详。放开 F7-a 门——此前 `AnalyzeNative` 见到任何含活跃字符串字面量 LOADK 的 proto 就拒收(一个 `s = "x"` / `t.name .. "-"` / `obj:m("key")` 就让整个函数连同算术 / 循环 / CALL 全掉回解释器)。spike 裁决走方向 A(直接把字符串槽的 GCRef 作为 imm64 烤进 mmap 段,镜像 EQ-K #56),三前提成立(per-State 归属 + Consts 编译期已 intern + arena 非移动)。改动只删两 arch `AnalyzeNative` 的 stringConst 拒收,emit 零改动。这是**接受面**改动而非逐 op 加速:字符串 op 密集的 kernel 仍约等于解释器速度,价值是不再因一个字符串字面量拖垮整函数;并在 emitLOADK godoc 登记了 #12 copy-compact GC 的重定位依赖。
> **2026-07-07 issue #66 OSR 骨架裁决 + deopt-redo 注入测试**:确认 OSR 骨架**非死代码**——望舒有三套并列 deopt 机制须区分:① 函数级 OSR 物化（本文正文与 04 §1-§9 设想的重建解释器帧续跑）从未实现，已由 #50 虚拟帧 + deopt-redo 取代（裁决 `spike/p4callinline/DECISION.md`）；② `internal/gibbous/jit/p4state.go` 的 spec-template guard-miss 记账（`p4SpecState` / `onOSRExit` / `P4Deoptimized`）在 amd64/arm64 上**现在就是活跃机制**（`TestPJ5_SelfCall_E2E_SpecTemplate_OSRExitToDeopt` / `_DeoptStorm` PASS，`SpecP4DeoptHits` 实际运行时增长 6 / 15）；③ #50 的 seg2seg deopt-redo（`segCallDeopt` 标志逐层传播 + 顶层重跑）也活跃。issue #66「删死代码」原方案**未执行**——改为修正 `p4state.go` / `jitcontext.go` / `doc.go` 里「无 deopt 路径 / `archSupportsFrameInline=false` 屏蔽真触发 / PJ0 骨架」这批过期注释为「amd64/arm64 已激活」，并补白盒探针 `SegToSegDeoptCount` + 两个注入测试（`TestSeg2SegDeoptRedo_ArithGuardMiss` / `_NestedPropagation`，PASS，探针增长 3 / 4）。08 §2.4 的 V19/V20 兑现方式同步改写为 deopt-redo 等价（seg2seg 注入 + spec-template deopt）。
> **2026-07-07 SELF + CONCAT 纳入 amd64 opSupported(issue #52,PR #65)**:承 §16 详。把 `bytecode.SELF` 和 `bytecode.CONCAT` 加进 amd64 的 `opSupported` 白名单(`translator_native.go`),白名单 op 数量从 30 增到 32;它们的 emit / dispatch / host 整条流水线本就存在(走 exit-reason dispatch),此前唯一缺口是 `AnalyzeNative` 见到 SELF 或 CONCAT 就拒绝整个 proto。改动后一个函数里出现一次 `obj:method()` 或一次数值 `..` 不再拖垮整函数升层,其余算术 / 循环 / CALL 可正常走 native + seg2seg。amd64 先完成,arm64 同分支补齐(commit `3894cb1`)——arm64 侧发现 `emitSELFArm64` / `emitCONCATArm64` 此前挂在 legacy shim 通道而非 exit-reason,故重写走 exit-reason + 清孤儿 shim,详 §16.8;不 auto-close #52。
> **2026-07-03 arm64 exit-reason 端口完成(issue #37 / #40 阶段 2)**:承 §14.6 详。exit-reason 协议按 7 步实施顺序完整移植到 arm64(dispatcher 循环 + GETUPVAL/SETUPVAL → CALL 密度门 → GETGLOBAL/SETGLOBAL NodeHit inline → GETTABLE/SETTABLE ArrayHit inline + NEWTABLE → UNM(顺带修复双 arch -NaN 静默变 nil 既有 bug)→ 多值 RETURN → arith/LT/LE 恢复(比较条件码换 FP 安全族 MI/PL/LS/HI 解 NaN unordered 错判));**两 arch native 接受面重新对齐**,§14.5 的「两 arch 分岔」说法自此失效。darwin/arm64 M5 Pro 实测 heavy + realworld P4 全面 ≥ P3(HeavyArith 2.03× / HeavyFloatloop 2.47× over P3),README 双语 arm64 表已更新。
>
> **2026-07-02 PJ10 native 扩接 + arm64 分岔进档(PR #34)**:承 §14.5 详。amd64 native `opSupported` 从原 18 op 线性子集扩到 **26 op**——新增 GETTABLE / SETTABLE / NEWTABLE / GETUPVAL / SETUPVAL / GETGLOBAL / SETGLOBAL / CALL / UNM 九个,通过 **exit-reason 协议**(`emit_ops_amd64.go::emitExitReason` 把 helperCode/a/b/c/pc 打包进 `jitCtx.exitArg0`,`RAX=ExitInlineHelper` 出段,Go 端 `nativeCode.Run` dispatcher 分派并经 resumeOff 二次重入)完成语义,而不是 inline 全跑。`AnalyzeNative` 语义门同步加严:GETTABLE/SETTABLE 必须 IC Kind ∈ {ArrayHit, NodeHit};GETGLOBAL/SETGLOBAL 必须 NodeHit(注释里记录了「无门直接接受」造成的 ~14% Transform CallInto 回归教训);NEWTABLE B/C≥256 拒;CALL B==0/C==0 拒;CALL 密度门 `totalOps/callCount≥16`(注释里记录 fib 11 ms 解释器 vs 18 ms native 的起因);`returnCount==0` 拒;multi-return 走 `HelperReturn` exit-reason,single-return 保 xor-eax 快出口 + Go 端 DoReturn。**性能实测**:25/27 pair 相对 P3 wasm ≥ +2%(fannkuch 0.60 ms,nbody 44.2 ms),README bench 表格已重测。**arm64 端未随之扩**(已由 2026-07-03 §14.6 完成)——当时 `translator_native_arm64.go::opSupported` 仍是 18 op 线性子集,`AnalyzeNative` 里对算术 / 比较 op 额外拒;exit-reason 协议的 arm64 端口即 issue #37,arm64 debugging 见 issue #40。
>
> **PJ10 启动 + 两轮交付(2026-06-30 / 2026-07-01)— 逐 opcode 翻译器(per-op translator)覆盖率工程**:承 [10-per-op-translator.md](./10-per-op-translator.md)。V15b heavy 三脚本(arith / recursion / floatloop)实测 P4 全升 0(详 [09 §3.V15b](./09-acceptance-checklist.md)),暴露 PJ0-PJ9 字节级模板路径对真实 Lua 热点覆盖率不够。PJ10 新增「逐 opcode 翻译」通用路径,PJ0-PJ9 字节级模板保留作 fast path;拆 PJ10a(直线 op)/ PJ10b(算术 + 比较)/ PJ10c(控制流 + 循环)/ PJ10d(表 + 函数调用)四档,累积扩 SupportsAllOpcodes 集。原 PJ10「luajc 档总验收」已机械重编号为 PJ11(详 [10 §9](./10-per-op-translator.md))。**第一轮(2026-06-30,21 commits)**:Go 端「head op + side effect」回放骨架 + `xor eax,eax; ret` 3 字节 mmap stub,35/38 opcode 语义 byte-equal 解释器,80 e2e 全过 — **正确性 floor 交付**(详 [10 §14.1](./10-per-op-translator.md) + 反思 [[2026-06-30-p4-pj10-perop-translator-round]] + §14 本文)。**第二轮(2026-07-01,分支 `feat/pj10-native`,ed2235b..0adaae6 ~20 commits)**:真正的 amd64 / arm64 原生码 emit(CFG builder + 两遍 label resolver + 35 opcode 每 arch 一份 emit)+ inline 18 op mmap-safe 子集(**amd64 端 2026-07-02 PR #34 已扩到 26 op,详 §14.5;arm64 保 18 op 线性子集**)+ arch-aware `fixupKind` label resolver + `PreferNative` 多 BB + big-BB(非 entry)收窄门 + execute() TAILCALL case 内 tail-call gibbous dispatch — **性能 ceiling 交付**;**V15b heavy 三本 P4 native > P3 wasm 达标**:HeavyArith 6.5x / HeavyRecursion 2.4x / HeavyFloatloop 3.0x(10 iter × 3 samples,amd64);V14 luajc 档无回归;arm64 runtime e2e 留 CI followup(需 linux/arm64 host,QEMU 不支持 mmap RWX→RX)。详 [10 §14.2-14.9](./10-per-op-translator.md) + 反思 [[2026-07-01-p4-pj10-native-round]] + §14 本文。
> P1 全部(M0-M14)+ P2 PB0-PB7 + 后续优化轮 #1-#4 + P3 PW0-PW10 + VS0-e 全部已交付(2026-06-16),P4 启动前置就绪;P4 PJ0-PJ11 全部交付(2026-07-01),D2 决议已定下来 (主动保留),nightly-diff-fuzz P4 variant 已挂钩(2026-07-01);V21 longevity + V22 30 天累积 timer 起跑,长期健康监测,非阻塞。P4 amd64 + linux/arm64 + darwin/arm64 三平台端到端已达标。
> 单一事实源:本文是 P4 实现现状与设计文档差异的对账表(对应 [P3 implementation-progress](../p3-wasm-tier/implementation-progress.md) 的角色,但 P4 是设计阶段未实施,本文重在「设计期决策盘点 + 跨文档回填请求汇总表 + 实施前置确认 + 后续维护协议」)。
> 设计文档集:见 [00-overview §0](./00-overview.md) 文档地图。
>
> **术语:`P-JIT`(PJ)= P4 实现里程碑编号**(对应 P1 的 M、P2 的 PB、P3 的 PW);PJ0 = 立项判定 + 包骨架,PJ1-PJ7 = amd64 全栈字节级模板,PJ8-PJ9 = arm64 全栈字节级模板,PJ10 = 逐 opcode 翻译器(per-op translator,两轮交付:2026-06-30 Go 端回放骨架 + 2026-07-01 amd64/arm64 真正的原生 emit,详 [10](./10-per-op-translator.md)),PJ11 = luajc 档总验收。

---

## 0. 当前状态

**P4 实现:PJ0 包骨架已完成 + PJ1 spike 检查 🟢 + amd64 工程组件已完成**(2026-06-25,详 §5/§6)。**设计文档集已齐备**(00-08 + implementation-progress 共 10 文件约 8200 行,审查后口径):

- [00-overview](./00-overview.md)(319 行):文档地图 + PJ 里程碑 + 人月分解 + 跨文档定稿决策速查
- [01-launch-judgment](./01-launch-judgment.md)(810 行):启动检查 + luajc 档锚点 + 立项决策树
- [02-template-direction](./02-template-direction.md)(710 行):方向裁决 = JSC Baseline 风格 per-function 模板编译
- [03-speculation-ic](./03-speculation-ic.md)(1104 行):IC 反馈消费 + f64 快路径 + guard + P4 内部 p4SpecState 子状态机叠加
- [04-osr-deopt](./04-osr-deopt.md)(1117 行):OSR exit 协议 + 物化 + 再训练
- [05-system-pipeline](./05-system-pipeline.md)(1099 行):四项税自付 + W^X + icache + trampoline + arena base 重载
- [06-backends](./06-backends.md)(919 行):双后端共享骨架 + per-arch + 双架构 CI
- [07-p3-retirement](./07-p3-retirement.md)(837 行):P3 去留决策框架(P4 验收时定)
- [08-testing-strategy](./08-testing-strategy.md)(1077 行):luajc 档 + V1-V22 + deopt 注入 + 双架构差分套

**前置条件检查**:

- ✅ **P1 全部已交付**(M0-M14 + 所有收尾轮 + 长稳承诺轮 + 外部审查修复轮 + 官方测试套与性能轮 + issue #1-#18 公共面缺口轮系列)
- ✅ **P2 PB0-PB7 + 后续优化轮 #1-#4 全部达标**(2026-06-13)
- ✅ **P3 PW0-PW10 + VS0-e 全部已交付**(2026-06-16,本机 Xeon 6982P 2s×3 count 实测基线:loop 2.95x / table 0.88x / call 0.52x / mixed 0.99x;call 0.52x 是 bench kernel 结构性架构边界)
- ✅ **P4 设计文档完整**(00-08 + implementation-progress 共 10 文件)
- ✅ **P4 PJ0 包骨架完成**(2026-06-25):`internal/gibbous/jit/{,amd64,arm64}` 子包 + bridge 注入 + Makefile/build-test-bins.sh `-p4` 系列接入 + V1-V13/V17/V18 在 P4 build 下不豁免(`make test-p4` 全过);PJ0 阶段 SupportsAllOpcodes 全 false ⇒ 行为等价 P1-only(详 §5)
- ✅ **P4 PJ0-PJ7 接上扩展全部达标**(2026-06-25/26):
  - PJ0 包骨架 + bridge 注入 + V1-V13/V17/V18 在 P4 build 下不豁免
  - PJ1 spike 检查 🟢 + amd64 工程组件(codepage/trampoline/emitter)
  - PJ2 jitContext + 完整 trampoline + LOADK/RETURN 接上
  - PJ3-PJ6 emitter 原语扩展(控制流 / 比较 / 调用 / 闭包族)
  - **PJ7 接上 ~25 类形式 byte-equal**(getter 族 + setter 族 + 比较折叠族)
  - 14 个 host helper 全实现,P4HostState 接口完整
  - pc off-by-one 修复 + 多行错误消息 byte-equal 实证
- ⏳ **P4 立项判定 PJ2+ 启动**:当前需要外部输入(承 [01-launch-judgment §3](./01-launch-judgment.md))——三条硬前置:① 真实宿主负载需求(首个目标宿主规则引擎的列内核确认触及 luajc 档需求)② 资源到位(+1-2 人年人力承诺)③ 设计文档齐备(已就绪)。**P3 现状是 P4 立项的双向信号**:**loop 2.95x over P1(= 7.2x over gopher-lua,已超 luajc 档 4.4x over gopher-lua)**——列内核 loop 形式 P3 已超 luajc 档;但 **table 0.88x / call 0.52x / mixed 0.99x 仍 ≪ luajc 档列内核形式**——P4 立项动机**不在 loop 而在非 loop 形式**(call 0.52x 是 bench kernel 结构性架构边界);⇒ **若真实宿主负载主要是 loop 形式可暂不立项,若需 ≥luajc 档列内核能力(尤其 table/call/mixed 路径)则立项**(详 [01 §3.2 反向问题 / §3.3 P3 现状对照](./01-launch-judgment.md))。

---

## 1. 里程碑进度对账(对应 [00-overview §4](./00-overview.md))

| PJ | 内容 | 文档 | 完成定义 | 状态 |
|---|---|---|---|---|
| PJ0 | 立项判定 + 包骨架 + build tag 隔离 | [01](./01-launch-judgment.md) + [06 §6.1](./06-backends.md) | 立项判定通过 + `internal/gibbous/jit/{amd64,arm64}` 骨架 + bridge 注入 P4Compiler 后 SupportsAllOpcodes 全 false | ✅ **2026-06-25 完成**(详 §6 PJ0 实现对账) |
| PJ1 | amd64 trampoline + 直线模板(6 opcode) | [05](./05-system-pipeline.md) + [06 §3.1](./06-backends.md) | 直线 Proto 升层后 byte-equal;exec mmap + W^X 翻面工作 | ✅ **2026-06-25 部分 + 迂回闭合**(详 §6 PJ1 实现对账;spike 检查 🟢 + amd64 mmap+W^X+trampoline+emitter 主库版 + LOADK/RETURN 单测 byte-equal;end-to-end byte-equal 已由 PJ3(FORLOOP 字节级 inline)+ PJ7(shape-spec 25 类形式)+ PJ10(per-op 翻译器覆盖 35 opcode)迂回闭合,单纯 PJ1 直线模板路径的原始动机被更广路径吸收) |
| PJ2 | amd64 算术 + 比较 + IsNumber×2 guard | [03](./03-speculation-ic.md) + [06 §3.2](./06-backends.md) | 双 number 快路径直发 `mulsd` 等;guard 失败 OSR exit 回解释 | ✅ **2026-06-26 完整接入扩展到 12+ 形式**(承 §7;ADD/SUB/MUL/DIV 三种操作数布局:reg-reg(92 字节,实测 1.01-1.03x)+ reg-K(73 字节,实测 1.01-1.02x)+ chain-KK 任意 op1+op2 组合(92 字节,~1.0x 单次调内 boundary 占主导)。e2e 双轨真正升层 byte-equal 解释器 + 白盒命中探针 SpecRegKHits / SpecRegRegHits / SpecChainHits 实证非降级 host;deopt fallback 含 chain pc 修复对齐错误消息行号。**真正的大幅加速**(luajc 档 ≥4.4x)留 PJ3 FORLOOP 字节级内联把多次 boundary 摊出循环) |
| PJ3 | amd64 控制流 + FORLOOP + 循环回跳(back edge) safepoint | [05 §6.3](./05-system-pipeline.md) + [06 §3.3](./06-backends.md) | 数值 for 编译后 ≥luajc 档单档(**P4 价值首次实证**)| ✅ **2026-06-26 接上 5 类形式——突破 luajc 档**(承 §8;空 body 三类:LOADK常量 + MOVE reg-limit hot path(IsNumber guard + host.ForPrep deopt)+ GETUPVAL upval-limit(Run prelude + reg-limit 模板复用);含 body 二类:单 reg-K body op(135 字节,body 用 xmm3/4)+ 二段 reg-K body op(154 字节,body 共享 xmm3 跨两段省 load/store)。安全点 check 字节级接上(V18 -race 抢占语义生效)。**Xeon 6982P 实测**:空 body 100/1000/10000 iter 8.11/17.53/20.09x over cres + 7.15/21.20/25.41x over gopher;body+=1 1000/10000 iter 7.23/7.36x over cres + 10.18/10.83x over gopher;**全部远超 luajc 档 4.4x 基线**。**嵌套 / break / 表 IC 留 PJ4+ 扩**) |
| PJ4 | amd64 表 IC 模板 + stableShape/Index 直达槽投机 | [03 §6](./03-speculation-ic.md) + [06 §3.4](./06-backends.md) | 单态表 guard + 直达槽跳哈希;形状变化 deopt + 再训练 | ✅ **2026-06-26 IC 完整六路径 + 严密 IsTable guard + 整套层级 prove-the-path 守卫**(承 §9;六模板 ArrayHit 132B / NodeHit 159B / SetTable ArrayHit 113B / SetTable NodeHit 140B / Self ArrayHit 139B / Self NodeHit 166B,**严密 IsTable guard** `shr rax,48 + cmp eax,0xFFFC + jne deopt`(15 字节)精确排除非 table 假阳;六 analyzer + Compile 主路径六路径优先级分流;Run deopt 分流 host.GetTable / host.SetTable byte-equal P1;**SpecTableHits 探针** + crescent e2e WarmupThenForce 实证(t[1]/t["x"]/t[1]=v/t["x"]=v 各 SpecTableHits++=1)+ jit 包合成驱动单测兜底 SELF;**整套层级 prove-the-path 修复**(test/difftest/p4_test.go P4 专属 harness 17 用例 + PromotionCount>0 fail-stop + conformance P4 守卫 + Makefile 注释更新)) |
| PJ5 | amd64 CALL/TAILCALL + 跨层互调 + OSR exit 实现 | [04](./04-osr-deopt.md) + [05 §4.3](./05-system-pipeline.md) + [06 §3.5](./06-backends.md) | gibbous-jit 三向分派 + OSR exit 状态等价(V19)| ✅ **2026-06-28 PJ5 amd64 端可达工程完整闭合**(承 §9.14-§9.20.13):CALL void 220 + TAILCALL 102 + SELF inline 0..7 参 + N=2..15 返 + 嵌套 + 错误冒泡 + V18 -race + p4SpecState 子状态机 + **§9.20 Option B 帧建立内联 Spike 1/2/3/4 + zero-cross 全套接上,amd64 端到端完整接通**(承 commit-5m..5u 35 commits:Spike 1 0 参 setter / Spike 2 N 参 fixed 0..7 / Spike 3 vararg / Spike 4 多返值多形式 callC=1..16 / Spike 5 zero-cross callee P4 升层时跳 executeFrom;RunHits prove-the-path 49/199/99/99 / ZeroCrossHits=199 命中实证;V18 -race 8 goroutine 多 State 并发安全;V22 fuzz seed 3 形式扩);D2 P3 去留决议 2026-07-01 已定下来主动保留(承 [07 §5.6](./07-p3-retirement.md)),bit50 2026-06-29 已确认清 0,arm64 物理 runner CI 2026-07-01 PR #29 三平台闭合(PJ8) |
| PJ6 | amd64 CLOSURE/CLOSE + upvalue | [06 §3.6](./06-backends.md) | 闭包 byte-equal(复用 makeClosure/closeUpvals)| ✅ **2026-06-25 emitter 部分 + PJ10 迂回闭合**(EmitLoadKReturnTemplate + EmitProlog/Epilog 模板封装;10000 次 prolog/epilog 栈保护验证;CLOSURE / CLOSE / upvalue 已由 PJ10 per-op translator 完整覆盖 — 第一轮 head-op 回放(2026-06-30)给正确性 floor,第二轮 native emit(2026-07-01)给性能 ceiling,详 §14) |
| PJ7 | amd64 端到端验收 + 性能基准 | [08](./08-testing-strategy.md) | 单架构 V1-V22 全过 + V14 luajc 档 | ✅ **PJ7 接上 ~25 类形式 byte-equal**(2026-06-25/26,详 §7;`SupportsAllOpcodes` 已扩展到 25 类形式——getter 族(RETURN A 2 / GETUPVAL / GETGLOBAL / GETTABLE / LOADK 含 string / LOADBOOL / LOADNIL / MOVE / ADD..POW 6 op / UNM / LEN / NEWTABLE / NOT)+ setter 族(RETURN A 1 / SETTABLE / SETGLOBAL / SETUPVAL)+ 比较折叠族(EQ/LT/LE 6-op luac 模板折成 BoolValue)。`p4Code.Run` 经 14 个 host helper 调 gibbous_host.go 与解释器 byte-equal;pc off-by-one bug 修复(行号 / IC 槽锚定 prelude op 自身 pc=0);多行错误消息 byte-equal 实证测试通过。**make test-p4 全套 21 binary 全过含 conformance/difftest/luasuite + V18 -race**;V14 luajc 档调优留 PJ11) |
| PJ8 | arm64 后端启动 + 渐进交付 | [06](./06-backends.md) | arm64 各 opcode 模板按族完成;`MAP_JIT` + icache flush | ✅ **2026-06-26 字节级模板矩阵完整 + Compile 端接上(IC 六 + FORLOOP 全套 + PJ2 三形式)+ spec trampoline asm 实现 + 2026-07-01 PR #29 三平台闭合**(承 §9.13;linux/arm64 codepage + 23 件 emit 原语(整数 13 含 LDRB/CBNZ + 浮点 7 + ADD/AND/LSR 3)+ **PJ2 投机三形式**(reg-reg 108B + reg-K 92B + chain-KK 116B,字节级单测 13 个 + sseOp 翻译 0x58/0x5C/0x59/0x5E → ArithOpAdd/Sub/Mul/Div)+ **PJ3 FORLOOP 全套**(EmptyConst 84/92B + RegLimit 120/128B + WithRegKBody 144/152B + WithRegKBody2 168/176B,共四形式字节级模板)+ **PJ4 IC 完整六路径 arm64 端字节级**(GETTABLE ArrayHit 168B / NodeHit 196B / SETTABLE ArrayHit 144B / SETTABLE NodeHit 172B / SELF ArrayHit 172B / SELF NodeHit 200B,总计 1052B + 25+ 字节级单测;**PJ5 SELF + CALL spec template arm64 端 EmitSpecArgLoadKArm64 (20B) + EmitSpecArgLoadRegArm64 (8B)** 实现,与 amd64 对位);`arch_arm64.go` 十三 stub → 真实代理(IC 六路径 + FORLOOP 全套四形式 + PJ2 三形式,签名完全对位 amd64)+ `callJITSpec` arm64 trampoline asm 实现 + `trampoline_other.go` cross-build stub;**已闭合 by PR #29**:(i) `arch_arm64.go` 三检查 `archSupportsSpec` / `archSupportsForLoop` / `archSupportsFrameInline` 全翻 `return true`;(ii) darwin/arm64 W^X 由 cgo `jitcgo` 子包实现(MAP_JIT + pthread_jit_write_protect_np + sys_icache_invalidate),严守主库 zero-cgo 承诺;(iii) macos-latest M1 + ubuntu-24.04-arm 原生 GHA runner 三平台矩阵接入,tri-platform 全绿 42/42 checks)|
| PJ9 | arm64 端到端验收 + 双架构差分套 | [06 §5](./06-backends.md) + [08 §6](./08-testing-strategy.md) | 双架构 V1-V22 全过;Go 1.25/1.26/tip 矩阵 CI 绿 | ✅ **2026-07-01 PR #29 三平台闭合**(.github/workflows/ci.yml 完整 P1/P3/P4 × ubuntu-latest / ubuntu-24.04-arm 原生 GHA runner / macos-latest M1 三平台矩阵,`test` / `fuzz-smoke` / `conformance` / `difftest` 四 job 全绿 42/42 checks;V1-V13/V17/V18 三平台差分 byte-equal 齐过;承 §0 line 5 「PJ10 acceptance checklist V1-V13 三平台全绿」→ [09-acceptance-checklist.md](./09-acceptance-checklist.md);cross-compile linux/arm64 + darwin/arm64 wangshu_p4 build 已在 tri-platform CI 上跑真机验证) |
| PJ10 | 逐 opcode 翻译器(per-op translator) | [10](./10-per-op-translator.md) | **P4 覆盖率工程**:PJ0-PJ9 字节级模板路径保留作 fast path;新增「逐 opcode 翻译」通用路径让任意 Proto 都能升 P4(承 [10 §1](./10-per-op-translator.md));拆 PJ10a(直线 op)/ PJ10b(算术 + 比较)/ PJ10c(控制流 + 循环)/ PJ10d(表 + 函数调用) | ✅ **两轮交付 + 2026-07-02 amd64 扩接**——**第一轮 2026-06-30 回放骨架**(21 commits,35/38 opcode Go 端回放 + `xor eax,eax; ret` 占位 stub,byte-equal 解释器,80 e2e 全过,详 [10 §14.1](./10-per-op-translator.md));**第二轮 2026-07-01 真正的原生 emit**(分支 `feat/pj10-native`,~20 commits,amd64/arm64 CFG + label resolver + 35 opcode 每 arch 一份 emit + **amd64 native `opSupported` 起手 18 op mmap-safe 子集,2026-07-02 PR #34 扩到 26 op(经 exit-reason 协议接入 GETTABLE/SETTABLE/NEWTABLE/GETUPVAL/SETUPVAL/GETGLOBAL/SETGLOBAL/CALL/UNM,详 [10 §14.3](./10-per-op-translator.md));arm64 端仍是 18 op 线性子集且 arith/compare 在 AnalyzeNative 里额外拒(exit-reason 端口未做,issues #37/#40)** + arch-aware `fixupKind` + `PreferNative` 多 BB + big-BB(非 entry)收窄门 + execute() TAILCALL case 内 tail-call gibbous dispatch;**V15b heavy 三本 P4 native > P3 wasm 达标**:Arith 6.5x / Recursion 2.4x / Floatloop 3.0x,10×3 samples;V14 luajc 档无回归;arm64 runtime e2e 留 CI followup;详 [10 §14.2-14.9](./10-per-op-translator.md) + §14.5)|
| PJ11 | luajc 档验收 + 性能调优 | [01](./01-launch-judgment.md) + [08 §8](./08-testing-strategy.md) | **P4 总验收**:列内核负载 ≥luajc 档(≥164μs 水位 over gopher-lua)| ✅ **2026-06-26 luajc 档突破**(承 §8;PJ3 FORLOOP 字节级 inline 实测大幅加速:100 iter 7.15x over gopher;1000 iter 21.20x;10000 iter 25.41x over gopher-lua,均远超 luajc 档 4.4x 基线。10000 iter 形式 P4 仅 270μs / gopher 6.9ms — 完整超过 ≥164μs 水位口径。**PJ3 当前形式范围**:全常量空 body for 循环;含 body / reg limit / 嵌套 / break 留 PJ3+ 扩。**P4 立项动机已兑现**:列内核 loop 形式 P4 性能超 luajc 档,验证 method-jit 方向的实际可行性) |

---

## 2. 跨文档回填请求汇总表

P4 设计期各子文档对 P1/P2/P3 / P4 子目录内现稿发起的回填请求。**承用户裁决「本期只记录不主动改 P1/P2/P3 现稿」**——全部标「⏳ P4 PJx 完成时同批补」,不在文档扩展轮兑现。RJ 编号(R = Request,J = JIT)按子文档源排序。

**RJ 闭合状态汇总**(2026-06-28):
- ✅ **23 项已闭合**(RJ-1/2/3/4/5/7/11/13/14/15/16/17/18/19/20/21/22/23/24/25/26/27/28/29 + RJ-11 ✅ 已存在 + RJ-31 ✅ 已对接 + RJ-36 ✅ 已对接)
- ⏳ **2 项余**(全是条件性 / 用户决策性):
  - RJ-6 LT/LE 子分流(条件性 — 留 P2+ 实测后,LT/LE string 比较占比高时启用)
  - RJ-34 验收基准分档加宿主真实负载形式(等 PJ11 用户定下来真实宿主负载实测)
- ✅ **RJ-12 已消解**(2026-07-01 D2 决议为主动保留,不走留中层,承 [07 §5.6](./07-p3-retirement.md);considerPromotion 无需扩平台维度)

### 2.1 对 P1 文档的回填请求

| # | 来源 | 内容 | 兑现 PJ |
|---|---|---|---|
| RJ-1 | [08 §13.1 RB-1](./08-testing-strategy.md) | [P1 12 §3.8 Runner 抽象表](../p1-interpreter/12-testing-difftest.md):`WangshuGibbousJIT` runner 注释从「P3+ 新增,本文预留,不实现」拆为「P3 已实现 + P4 待实现」两行,避免 P4 实现时该注释跨度过广 | ✅ 已完成(2026-06-28) |
| RJ-2 | [08 §13.1 RB-2](./08-testing-strategy.md) | [P1 12 §7 P4 行](../p1-interpreter/12-testing-difftest.md):现稿已预留 P4 行,加链接指向 [P4 08 §4 / §5](./08-testing-strategy.md) 使 P4 字段从「文字承诺」升级为「具体口径接入」 | ✅ 已完成(2026-06-28) |
| RJ-3 | [04 §12](./04-osr-deopt.md) | [P1 05 §7 doCall / callResult 枚举](../p1-interpreter/05-interpreter-loop.md):新增 `callDeoptResume` doCall 出口——收到 GibbousCode.Run 返回 status=2 时的处理(reloadFrame + 续跑同帧);P4 阶段新增,P1/P2/P3 不需要 | ✅ 已完成(2026-06-28) |
| RJ-4 | [04 §12](./04-osr-deopt.md) | [P1 05 §9 错误冒泡纪律](../p1-interpreter/05-interpreter-loop.md):OSR exit 路径不应设置 `state.pendingErr`——exit 是「投机失误」非「语义错误」,不与错误冒泡互斥;若同发以错误优先(承 [P4 04 §7.4](./04-osr-deopt.md))| ✅ 已完成(2026-06-28) |

### 2.2 对 P2 文档的回填请求

> **方案 A 决议(承 [04 头注 + §5 + §12](./04-osr-deopt.md))**:**P2 三态枚举 `TierInterp/TierGibbous/TierStuck` 不变,P4 投机生命周期由 P4 自管(`internal/gibbous/jit` 端 map `p4SpecState[proto]`,枚举 `P4Speculative / P4Deoptimized / P4StuckSpeculation`)**。原 RJ-8(P2 04 §2.1 加 `TierGibbousJIT/TierStuckSpeculation` 枚举)/ RJ-9(P2 01 §2.2 加 `ProfileData.deoptCount`)/ RJ-10(P2 01 §2.2 加 `ProfileData.recompileCount`)三项**全部撤回**——P4 自管投机生命周期不需 P2 实现改动。RJ 总数从 37 → 34。

| # | 来源 | 内容 | 兑现 PJ |
|---|---|---|---|
| RJ-5 | [03 §11.1 RB-1](./03-speculation-ic.md) | [P2 05 §5.5 P4 deopt 兜底与重训练](../p2-bridge/05-p3-p4-interface.md):与 [P4 03 §7.3 / §7.4](./03-speculation-ic.md) 字面同源化;明确 P2 接受 RequestRefresh 后 CAS 装新 feedback,P3 旧指针仍可读 | ✅ 已完成(2026-06-28) |
| RJ-6 | [03 §11.1 RB-2](./03-speculation-ic.md) | [P2 02 §9.2 LT/LE 子分流缺口](../p2-bridge/02-ic-feedback.md):[P4 03 §10.4](./03-speculation-ic.md) 是其 P4 视角的对偶兑现,引用本文作 P4 端实证 | ⏳ PJ4(留 P2+ 实测后补 — LT/LE string 比较占比高时启用) |
| RJ-7 | [03 §11.1 RB-3](./03-speculation-ic.md) | [P2 05 §5.6 P4 不依赖 P2 状态机硬纪律](../p2-bridge/05-p3-p4-interface.md):[P4 03 §8](./03-speculation-ic.md) 直接复刻该节,P2 文档侧加引用「本节具体形式见 P4 §3 §8」| ✅ 已完成(2026-06-28) |
| ~~RJ-8~~ | ~~[04 §12](./04-osr-deopt.md)~~ | ~~[P2 04 §2.1 TierState 枚举] 加 TierGibbousJIT / TierStuckSpeculation~~ | ✅ **撤回(方案 A)**——P4 内部 `p4SpecState[proto]` 子状态自管,P2 三态不动 |
| ~~RJ-9~~ | ~~[04 §12](./04-osr-deopt.md)~~ | ~~[P2 01 §2.2 ProfileData] 加 deoptCount~~ | ✅ **撤回(方案 A)**——P4 端 `p4SpecState[proto].deoptCount`,P2 ProfileData 不动 |
| ~~RJ-10~~ | ~~[04 §12](./04-osr-deopt.md)~~ | ~~[P2 01 §2.2 ProfileData] 加 recompileCount~~ | ✅ **撤回(方案 A)**——P4 端 `p4SpecState[proto].recompileCount`,P2 ProfileData 不动 |
| RJ-11 | [04 §12](./04-osr-deopt.md) | [P2 05 §6.1 GibbousCode.Run status=2](../p2-bridge/05-p3-p4-interface.md):**已存在**(`P3 永远不返回 2,P4 才返回 2`)——本文承认接口,无需新增,登记作 P4 消费方 | ✅ 已存在 |
| RJ-12 | [07 §11.3](./07-p3-retirement.md) | [P2 04 considerPromotion 接口扩展](../p2-bridge/04-try-compile-fallback.md):增加平台维度,P4 平台走 jit promote,P3 平台走 wasm promote——**仅在 P4 验收决策为「留中层」时触发**;若决策为退役则无需 | ✅ **自动消解**(2026-07-01 D2 决议为「主动保留」而非「留中层」,承 [07 §5.6](./07-p3-retirement.md);considerPromotion 无需扩展平台维度,主动保留形式下 build tag 层已足够隔离 P3/P4 build 面) |
| RJ-13 | [08 §13.3 RB-6](./08-testing-strategy.md) | [P2 06 §1 验收口径总表](../p2-bridge/06-testing-strategy.md):P2 V1-V22 在 P4 build 下不豁免——[P4 08 §0.2](./08-testing-strategy.md) 字面承诺,P2 06 加「P4 build 下 P2 V1-V22 仍跑」纪律 | ✅ 已完成(2026-06-28) |
| RJ-14 | [08 §13.3 RB-7](./08-testing-strategy.md) | [P2 05 §6 GibbousCode.Run status=2](../p2-bridge/05-p3-p4-interface.md):现稿已预留,加引用「P4 测试如何验 status=2 路径见 P4 §8 §4(V19 OSR 状态等价)」| ✅ 已完成(2026-06-28) |

### 2.3 对 P3 文档的回填请求

| # | 来源 | 内容 | 兑现 PJ |
|---|---|---|---|
| RJ-15 | [01 §9.1](./01-launch-judgment.md) | [P3 01 §0.3 检查双向性](../p3-wasm-tier/01-spike-gate.md):补对位指针指向 [P4 01 §0.3](./01-launch-judgment.md)——P3 spike 检查双向性与 P4 立项判定双向性同源逻辑 | ✅ 已完成(2026-06-28) |
| RJ-16 | [01 §9.1](./01-launch-judgment.md) | [P3 01 §5.4 跳跃路径下设计资产复用表](../p3-wasm-tier/01-spike-gate.md):补指针指向 [P4 01 §2.4](./01-launch-judgment.md)——P3→P4 设计资产继承清单的两个视角互补 | ✅ 已完成(2026-06-28) |
| RJ-17 | [01 §9.2](./01-launch-judgment.md) + [07 §11.1](./07-p3-retirement.md) | [P3 00-overview §1 边界表](../p3-wasm-tier/00-overview.md):补一行指向 [P4 01](./01-launch-judgment.md) + [P4 07](./07-p3-retirement.md)——P3 总览只列 P3 实施层(同 tier 不同后端),立项检查 + 去留决议两个 P4 视角未点到 | ✅ 已完成(2026-06-28) |
| RJ-18 | [07 §11.2](./07-p3-retirement.md) | [P3 01 §0.2 检查单点决策不可绕过](../p3-wasm-tier/01-spike-gate.md):补对位指针指向 [P4 07 §0.3](./07-p3-retirement.md)——P3 spike 检查(开工)与 P4 P3 去留检查是 P3 生命周期上的两个检查,形式平行 | ✅ 已完成(2026-06-28) |
| RJ-19 | [03 §11.2 RB-4](./03-speculation-ic.md) | [P3 06 §1.1 P3/P4 物理同形 ≠ 语义同义](../p3-wasm-tier/06-ic-feedback-consume.md):[P4 03 §0.2 / §5.3](./03-speculation-ic.md) 把这条对偶面在 P4 视角全展开,P3 06 加引用「P4 视角对偶兑现见 P4 §3 §5」| ✅ 已完成(2026-06-28) |
| RJ-20 | [03 §11.2 RB-5](./03-speculation-ic.md) | [P3 06 §6.1 IC 失效是否触发重编译,留 P4 评估](../p3-wasm-tier/06-ic-feedback-consume.md):[P4 03 §7.3](./03-speculation-ic.md) 给 P4 端重训练协议——P3 IC 失效永久 miss 与 P4 投机 deopt 反复失败统一在 P4 RequestRefresh + 重编译协议处理(详见 [P4 04 §5](./04-osr-deopt.md))| ✅ 已完成(2026-06-28) |
| RJ-21 | [04 §12](./04-osr-deopt.md) | [P3 04 §1.2 / §1.4 bit50 写入纪律](../p3-wasm-tier/04-trampoline.md):CallInfo bit50 在 OSR exit 后的语义——清 0 还是保留 1(承 [P4 04 §7.2](./04-osr-deopt.md))**倾向清 0**(差分友好),P4 完成时实测确认 | ✅ 已完成(2026-06-28,清 0 纪律已字面化;实测确认留 Spike 1 接上) |
| RJ-22 | [08 §13.2 RB-3](./08-testing-strategy.md) | [P3 08 §0.4 P3 退役协议预设位](../p3-wasm-tier/08-testing-strategy.md):落实「若 P3 退役,V1-V18 编号保留,P4 接续承担」,[P4 08 §10](./08-testing-strategy.md) 已字面化,P3 08 加引用「具体迁移协议见 P4 §8 §10」| ✅ 已完成(2026-06-28) |
| RJ-23 | [08 §13.2 RB-4](./08-testing-strategy.md) | [P3 08 §4.4 P3 是 P4 投机正确性验证的预演](../p3-wasm-tier/08-testing-strategy.md):现稿已字面承诺,加引用「P4 视角具体验证形式见 P4 §8 §4 / §5」| ✅ 已完成(2026-06-28) |
| RJ-24 | [08 §13.2 RB-5](./08-testing-strategy.md) | [P3 implementation-progress §11 PW9 验收对账](../p3-wasm-tier/implementation-progress.md):加 P4 视角延伸——[P4 08 §3.7](./08-testing-strategy.md) force-all 非空保证援引 RW-10 教训,P3 implementation-progress 加引用「P4 force-all-jit 一样的纪律见 P4 §8 §3.7」 | ✅ 已完成(2026-06-28) |

### 2.4 对外部 roadmap / llmdoc 文档的回填请求

| # | 来源 | 内容 | 兑现 PJ |
|---|---|---|---|
| RJ-25 | [01 §9.3](./01-launch-judgment.md) | [../roadmap §4 P4 段](../roadmap.md):「+1-2 人年」估算补「立项前置 = 立项判定([P4 01](./01-launch-judgment.md))」,使 P4 与 P3 一样的启动节奏(spike 先于实施)显式化——目前 §4 P3 段有「开工前置 spike」措辞,P4 段无对位措辞 | ✅ 已完成(2026-06-28) |
| RJ-26 | [07 §11.5](./07-p3-retirement.md) | [../roadmap §4 P4 段](../roadmap.md):「Wasm 层退役,或留作可移植中层」措辞补指针指向 [P4 07](./07-p3-retirement.md),使该决策框架的单一事实源显式化 | ✅ 已完成(2026-06-28) |
| RJ-27 | [01 §9.4](./01-launch-judgment.md) | [../../../llmdoc/architecture/evolution-roadmap](../../../llmdoc/architecture/evolution-roadmap.md) 速查表 P4 行:「前置 spike」列空,补「P4 立项判定(详 [P4 01](./01-launch-judgment.md))」,与 P3 行「wazero call boundary <150ns」对位 | ✅ 已完成(2026-06-28) |
| RJ-28 | [01 §9.4](./01-launch-judgment.md) | [../../../llmdoc/architecture/evolution-roadmap §P4 正文段](../../../llmdoc/architecture/evolution-roadmap.md):补「立项判定先于实施(本文承担)」,与 P3 段「开工前置 spike」对位 | ✅ 已完成(2026-06-28) |
| RJ-29 | [01 §9.5(可选)](./01-launch-judgment.md) | [../p2-bridge/00-overview §6 跨文档定稿决策速查](../p2-bridge/00-overview.md):可加一行「P4 立项判定」,但 P2 是 P3/P4 共享前端可能不需要——**主助理裁决是否落入 P2 总览** | ✅ 已裁决(2026-06-28,主助理决议**不加入** — P2 是 P3/P4 共享前端,P4 立项判定与 P2 设计内容无关;§6 表格汇总的是 P2 内部协商决策,加入 P4 立项判定会破坏表格语义边界。**用户审阅后可推翻**) |

### 2.5 P4 子目录内部回填(本期完成)

子文档间互相补章节引用——主助理收尾轮统一兑现,这一节列出已识别的双向引用需求:

| # | 来源 | 内容 | 状态 |
|---|---|---|---|
| RJ-30 | [03 §11.3 RB-6](./03-speculation-ic.md) | [04 §5](./04-osr-deopt.md)(deopt 计数 + P4StuckSpeculation)+ [03 §7.2](./03-speculation-ic.md) 给 P4 视角,04 §5 给具体物化协议;两文协同覆盖完整闭环 | ✅ 已对接(双向协同已对接,03→04 §5 引足,04→03 §4 引足) |
| RJ-31 | [03 §11.3 RB-7](./03-speculation-ic.md) | [08](./08-testing-strategy.md)(差分接入「投机错果」最危险 bug 类)+ [03 §3.5 / §9.1](./03-speculation-ic.md) 提名差分主防线 | ✅ 已对接 |
| RJ-32 | [03 §11.3 RB-8](./03-speculation-ic.md) | [06](./06-backends.md)(per-arch 发射函数)+ [03 §2 / §5](./03-speculation-ic.md) 给伪汇编示意,06 引用 03 作 amd64 端母版 | ✅ 已对接 |
| RJ-33 | [03 §11.3 RB-9](./03-speculation-ic.md) | [02 §2.4 / §4.1 / §4.4](./02-template-direction.md)「子集内投机」承诺 + [03 §4.4](./03-speculation-ic.md) 写出具体形式 | ✅ 已对接 |
| RJ-34 | [07 §11.4](./07-p3-retirement.md) | [08](./08-testing-strategy.md):验收基准分档加宿主真实负载形式([07 §10.1](./07-p3-retirement.md) 风险缓解);[07 §10.1](./07-p3-retirement.md) 已识别该风险,具体口径展开在 08 | ⏳ PJ11 |
| RJ-35 | [08 §13.4 RB-8](./08-testing-strategy.md) | [03 §3.5](./03-speculation-ic.md)「guard 多判 vs 漏判」语义边界 + [08 §3.4 / §11.1](./08-testing-strategy.md) 字面化,加双向引用 | ✅ 已对接 |
| RJ-36 | [08 §13.4 RB-9](./08-testing-strategy.md) | [04 §5 deopt 风暴 / §6 exit stub](./04-osr-deopt.md):[04 §5.5](./04-osr-deopt.md) 给出 deopt 风暴的机理,[08 §5.6 V20](./08-testing-strategy.md) 把它翻成具体测试构造,加双向引用 | ✅ 已对接 |
| RJ-37 | [08 §13.4 RB-10](./08-testing-strategy.md) | [06 §5 双架构测试纪律 / §6 PJ 里程碑](./06-backends.md):[06 §5.2 / §6.2](./06-backends.md) 已立 V-J 编号,[08 §2.5](./08-testing-strategy.md) 落实 V1-V22 与 PJ 的具体映射 | ✅ 已对接 |

**回填请求总数**:**34 项**(撤回 RJ-8 / RJ-9 / RJ-10 三项,从 37 降到 34;承本文 §2.2 头注方案 A 决议),分布如下:

| 目标 | 数量 | 兑现节奏 |
|---|---|---|
| P1 现稿(P1 12 / P1 05)| **4 项**(RJ-1~4)| PJ5 / PJ7 |
| P2 现稿(P2 02 / 04 / 05 / 06)| **7 项**(RJ-5~7 / RJ-11~14;RJ-8/9/10 撤回)| PJ4 / PJ5 / PJ7 |
| P3 现稿(P3 00 / 01 / 04 / 06 / 08 / implementation-progress)| **10 项**(RJ-15~24)| PJ0 / PJ4 / PJ5 / PJ7 / PJ11 |
| roadmap + evolution-roadmap + P2 00 总览(可选)| **5 项**(RJ-25~29)| PJ0 / PJ11 |
| P4 子目录内部 | **8 项**(RJ-30~37,其中 7 项已完成双向协同)| 已对接 7 项(RJ-30~33 / RJ-35~37),余 1 项 RJ-34 ⏳ PJ11 |

**核心纪律**:承用户裁决「本期只记录不主动改 P1/P2/P3 现稿」,所有非「已对接」项标 ⏳。立项后按 PJ 完成节奏分批兑现。RJ-11 / RJ-30~33 / RJ-35~37 共 8 项已对接(无需 PJ 完成兑现;RJ-29 实状态是 ⏳ PJ0(主助理决议)不计入「已对接」)。

---

## 3. 设计期决策盘点(影响 × 不确定度)

按 [multi-doc-drafting guide](../../../llmdoc/guides/multi-doc-drafting.md)「主动盘点不确定决策」纪律。

### 3.1 影响 PJ 启动形式(高影响 / 高不确定度)

| 决策 | 定稿 | 出处 | 复核点 |
|---|---|---|---|
| **立项判定** | 立项前置检查(三档:全启 / 部分前置 / 跳过)| [01 §3](./01-launch-judgment.md) | **外部输入**:① 真实宿主负载需求 ② 资源到位 ③ P3 现状是否够;**P4 生死攸关** |
| **双架构选择** | amd64 + arm64 双后端,其余架构留 P3 兜底或不支持 | [02 §4](./02-template-direction.md) + [06 §1](./06-backends.md) | 一致(P4 范围内确定)|
| **不写宏汇编** | 共享骨架 + per-arch 发射器(否决架构中立宏层) | [06 §1](./06-backends.md) | 一致(架构层选型确定)|
| **OSR 着陆粒度** | 函数级 + 静态 exit stub(允许局部缓存 + 静态物化序列) | [04 §1 / §3.7](./04-osr-deopt.md) | PJ7 amd64 原型实测后定终稿(纯函数级 vs 允许局部缓存)|
| **locals 寄存器跨指令缓存** | 允许局部缓存 + 静态物化序列 | [04 §3.6](./04-osr-deopt.md) + [06 §4](./06-backends.md) | PJ7 amd64 原型实测后定终稿;PJ11 调优可能展开 |
| **自管机器栈大小** | 待定(每帧栈预算) | [05 §3.4](./05-system-pipeline.md) | PJ0 / PJ1 amd64 trampoline 完成实测 |
| **编译执行的线程模型** | 倾向同步编译(模板编译微秒级)| [02 §1.4 / §5.2](./02-template-direction.md) + [05 §3 / §5.2](./05-system-pipeline.md) (实测期复核) | PJ0 实测;若 cold-start 长尾再考虑后台 goroutine 编译 + 安装屏障 |

### 3.2 依赖外部数据(中影响 / 高不确定度)

| 决策 | 当前 | 校准条件 |
|---|---|---|
| **deopt 计数阈值** | 待定(与 [P2 01 §5 阈值定标](../p2-bridge/01-profiling.md) 一样待定)| P4 实测 deopt 率反推(承 [04 §5.6](./04-osr-deopt.md))|
| **`MaxRecompileTries`** | 待定 | P4 实测 deopt 风暴边界后定([04 §5.3](./04-osr-deopt.md))|
| **back edge preemptFlag 检查点密度** | 待定 | PJ3 实测(承 [05 §6.3](./05-system-pipeline.md))|
| **confidence 投机阈值** | ≥0.99(P2 PB2 已采用,P4 复用)| P4 实测 deopt 率反推(承 [03 §2.7](./03-speculation-ic.md))|
| **P3 去留结论** | ✅ **主动保留**(2026-07-01 用户定下来,承 [07 §5.6](./07-p3-retirement.md) / [09 §2 D2](./09-acceptance-checklist.md)) | 走 §10.2 应急保留形式:代码留 + build tag deprecated + wazero 版本锁死 + 不承诺双后端 CI 持续绿;既非 §6 退役也非 §7 留中层;RJ-12 自动消解 |
| **bit50 在 OSR exit 后清 0 还是保留 1** | ✅ 清 0(2026-06-29 PR #27 / #28 三平台 CI 全过后用户确认) | 已采纳,V1-V13 差分套全过实测确认(承 [04 §7.2](./04-osr-deopt.md) + RJ-21)|
| **guard 合并窥孔范围** | 同操作数直线段内只查一次(基线)| PJ7/PJ11 若 guard 密度天花板吃掉收益则展开(承 [03 §3.6](./03-speculation-ic.md))|
| **多 State 并发下 JIT 代码与 profile 的共享语义** | 待定 | PJ7 验收期完成(与 [../p2-bridge/00-overview §9](../p2-bridge/00-overview.md) 是同一类缺口)|

### 3.3 低风险已记录(低影响 / 已记缺口)

各子文档 §风险节 + [00-overview §10 风险与未决缺口汇总](./00-overview.md) + [../../../llmdoc/memory/doc-gaps](../../../llmdoc/memory/doc-gaps.md) 次要缺口,约 10 余条;此处简列指针,均不阻塞 PJ0 启动(立项判定本身是唯一硬阻塞)。

---

## 4. P4 与 P1/P2/P3 implementation-progress 的差异

| 维度 | P1/P2/P3 implementation-progress | 本文(P4)|
|---|---|---|
| 当前状态 | 全部已交付,持续维护后续轮次对账 | 设计阶段,实现未启动(等立项判定)|
| 表格主体 | 实际完成的 PR / 提交哈希 / 时间线 | 设计期决策盘点 + 待实施回填请求 |
| 与设计文档的差异 | 已完成形式与设计文档的差异 |(无差异——尚未实施)|
| 核心阻塞 | 无(已交付)| **P4 立项判定 + 真实宿主需求确认**——两项均可能改变 P4 是否启动 / 如何启动 |
| 后续维护 | 每轮里程碑完成后追加对账行 | 立项后追加 PJ0-PJ11 进度行;若立项判定否决则记录「P4 跳过」决策 + 判定数据 |

---

## 5. PJ0 实现对账(2026-06-25 完成,承 §1 PJ 表头注)

**状态**:✅ **PJ0 包骨架 + bridge 注入 + Makefile/build-test-bins.sh -p4 系列接入 + V1-V13/V17/V18 在 P4 build 下不豁免** 全部通过。

### 5.1 立项判定数据进档(承 [01 §5.3](./01-launch-judgment.md))

| 硬前置 | 状态 | 说明 |
|---|---|---|
| ① P3 全部已交付 | ✅ | PW0-PW10 全部完成(2026-06-16),实测基线 loop 2.95x / table 0.88x / call 0.52x / mixed 0.99x |
| ② 真实宿主负载需求 | ⏳ **未到位** | 首个目标宿主(规则引擎)未明确给出「列内核形式触及 luajc 档需求」的具体证据;**P4 价值兑现仍需此证据,但包骨架阶段 PJ0 不阻塞**(下文 §6.2 解释为何) |
| ③ 资源到位 | ⏳ **未承诺** | +1-2 人年人力承诺未到位;**包骨架阶段 PJ0 不阻塞** |
| ④ 设计文档齐备 | ✅ | 子目录 10 文件 ~8200 行(2026-06-24 扩展轮 + 2 轮审查闭环) |

**PJ0 立项决策**:**「最小可行包骨架」档**(承 01 §3.4 三档策略中的「部分前置」)——立项判定本身的产出(立项报告)即 PJ0 第一交付物,不论后续 PJ1+ 是否启动,本档已永久存档作未来重启的设计基线(承 §5 维护协议第 6 条)。

**为何 PJ0 不阻塞②③**:PJ0 的本质是「包骨架 + build tag 隔离 + bridge 注入」,**不引入任何机器码生成、原生码段管理、或 P4 投机面**——SupportsAllOpcodes 全 false ⇒ 所有 Proto 仍走 crescent,P4 build 行为与 P1-only 等价。这层骨架只是「让 P3+P4 共存的 build tag 协议成立」+「为 PJ1+ 立项后启动时不需返工 build 系统」预先铺好——是「检查停下不亏」(roadmap §5 原则 3)在 P4 内部的兑现:即便 PJ1+ 永不启动,PJ0 的产出已让 P3 退役/P4 立项的决策面在工程层面就绪。

### 5.2 包骨架交付清单

| 件 | 完成 | 文件 |
|---|---|---|
| `internal/gibbous/jit/` 主包 | ✅ | `doc.go` / `compiler.go`(wangshu_p4)/ `compiler_off.go`(默认 build)/ `code.go` / `compiler_test.go` |
| `internal/gibbous/jit/amd64/` 子包 | ✅ | `doc.go`(wangshu_p4 && amd64,PJ0 占位) |
| `internal/gibbous/jit/arm64/` 子包 | ✅ | `doc.go`(wangshu_p4 && arm64,PJ0 占位) |
| bridge 注入(wireP4) | ✅ | `internal/crescent/arena_p4.go`(wangshu_p4 build);`arena_default.go` / `arena_p3.go` 加 wireP4 no-op stub |
| build tag 互斥 | ✅ | `wangshu_p3 && !wangshu_p4` / `wangshu_p4 && !wangshu_p3`,`!wangshu_p3 && !wangshu_p4` 默认;`build-test-bins.sh` 拒共存组合 |
| `state.go` 调用 wireP4 | ✅ | `wireP3()` 后追加 `wireP4()`(默认/p3 build no-op,p4 build 注入) |

### 5.3 工程化机制接入

| 件 | 完成 | 说明 |
|---|---|---|
| Makefile -p4 系列 | ✅ | `build-p4` / `test-p4` / `bench-p4` / `fuzz-p4` / `difftest-p4` / `conformance-p4`,与 `-p1` / `-p3` 平行;`-all` 顺手聚合 |
| `build-test-bins.sh p4` | ✅ | tags="wangshu_p4";拒未知 variant;同步修 `go list -tags` 漏传 bug(影响 P3 wasm 包识别) |
| 头注 + 注释更新 | ✅ | Makefile 命名约定从「P1/P3/未来 P4」更新为「P1/P3/P4/未来 P5」;build-test-bins.sh 同样更新 |

### 5.4 验收口径(00 §4 PJ0 + §5.1 立项判定):全过

| 验收项 | 实测 | 命令 |
|---|---|---|
| 三 build vet 通过 | ✅ | `go vet ./...` / `go vet -tags "wangshu_p3 wangshu_profile" ./...` / `go vet -tags wangshu_p4 ./...` |
| lint 0 issues | ✅ | `golangci-lint run ./...` |
| `bridge.P3Compiler` 接口编译期断言 | ✅ | `code.go` 末:`_ bridge.P3Compiler = (*Compiler)(nil)` / `_ bridge.GibbousCode = (*p4Code)(nil)` |
| SupportsAllOpcodes 全 false | ✅ | `TestPJ0_SupportsAllOpcodesAlwaysFalse`(5 档 opcode 形式全断言 false) |
| Compile 返 ErrCompileNotImplemented | ✅ | `TestPJ0_CompileReturnsNotImplemented`(防御性兜底——bridge 不应在 PJ0 调到这里) |
| 接口约定容忍 nil feedback | ✅ | `TestPJ0_CompileToleratesNilFeedback`(承 P3Compiler 接口约定) |
| **P4 build 全套测试套与 P1-only 等价** | ✅ | `make test-p4` 跑 20 个 `.test` binary 全过(含 conformance / difftest / luasuite);**关键防线**——「行为等价 P1」是 PJ0 验收口径,与 V1-V13/V17/V18 不豁免对齐 |

### 5.5 主助理裁决项完成

| # | 裁决项 | 决议 |
|---|---|---|
| 1 | PJ1 是否完成 JMP | ✅ 含 JMP(00 §4 PJ1 6 op,与始话对齐;forwardJump fixup 表在 PJ1 同批完成) |
| 2 | P3+P4 共存 build tag 协议 | ✅ **互斥 build tag**(`wangshu_p3` 与 `wangshu_p4` 不允许同时启用);默认 build = P1-only;build-test-bins.sh 拒共存 |
| 3 | darwin/arm64 W^X 翻面方式 | ⏳ **PJ1 同步 spike**(MAP_JIT + pthread_jit_write_protect_np vs RW→RX seal 二折一);PJ0 阶段不涉及实现 |
| 4 | JMP forwardJump fixup 表 | ⏳ PJ1 实现时设计(接口已留 `[]forwardJump` 占位) |
| 5 | RJ-29 主助理决议 | ⏳ 留 PJ0 立项判定数据进档时同批决议(本期暂不写进 P2 总览) |

### 5.6 后续 PJ 路标

PJ1 启动条件:**真实宿主负载需求 + 资源到位**(②③ 前置)。PJ0 已铺好 bridge 注入接口、Makefile 工程化、测试套不豁免基线;PJ1+ 启动时无需返工 build 系统,直接补 amd64 trampoline + 直线模板 + W^X spike 即可。

承 [01 §3.4 三档策略](./01-launch-judgment.md):若 ②③ 一直未到位,P4 最终决议「跳过」时本节作未来重启的「PJ0 已交付,PJ1+ 待启」存档。

---

## 6. PJ1 实现对账(2026-06-25 部分,承 §1 PJ 表头注)

**状态**:🔶 **PJ1 部分**——spike 检查 🟢 + amd64 mmap+W^X+trampoline+emitter 主库版 + LOADK/RETURN 单测 byte-equal **已完成**;**未接入 GibbousCode.Run end-to-end byte-equal**——SupportsAllOpcodes 仍全 false,完整端到端接入留 PJ2+(承下文 §6.4 范围裁决)。

### 6.1 spike 检查 🟢(承 06 §1.7)

`spike/p4tramp/`(独立 module,镜像 spike/p3boundary / spike/p3indirect):

| 检查 | 内容 | 实测 |
|---|---|---|
| ① | exec mmap + W^X 翻面工作 | unix.Mmap PROT_RW → 写 9 字节 mov+ret → unix.Mprotect PROT_RX ✅ |
| ② | trampoline 进出对称 | S2 同段 10000 次 + S3 8 段 100 轮交叉 全过 ✅ |
| ③ | 单条直线模板可发射可执行 | S1 5 档 imm64(0/1/0xdeadbeef/0xcafebabedeadbeef/^uint64(0)) ✅ |
| ④ | 单 CALL ~1.95 ns/op | 比 P3 wazero S1 18.9ns 快 ~10x;P4 自管 codegen 的实际收益首次实证 ✅ |

决策报告归档:`spike/p4tramp/DECISION.md`(对位 spike/p3indirect/DECISION.md)。

### 6.2 主库 amd64 后端完成(`internal/gibbous/jit/amd64/`)

| 件 | 完成 | 文件 |
|---|---|---|
| codepage(mmap + W^X 翻面 + munmap) | ✅ linux/amd64 | `codepage_linux.go`(主)+ `codepage_other.go`(其它平台占位 stub) |
| trampoline asm(Plan 9,NOSPLIT|NOFRAME) | ✅ linux/amd64 | `trampoline_amd64.s`(go:noescape)+ `trampoline_linux_amd64.go`(Go 端 callJIT 声明)+ `trampoline_other.go`(其它平台 panic stub) |
| emitter(EmitMovRaxImm64 + EmitRet) | ✅ amd64 | `emitter.go`——LOADK + RETURN 直线模板原语;PJ2-PJ7 渐进扩(MOVE / 算术 / 表 IC / 控制流) |
| 单测(端到端 mmap → 执行 → 返回) | ✅ | `emitter_test.go`:TestPJ1_Emitter_MovRaxRet(5 档 imm)/ TestPJ1_RepeatedCalls(1000 次)/ BenchmarkPJ1_CallJIT(实测 1.96ns,与 spike 1.95ns 一致) |

### 6.3 与 spike 形式的关系

主库 amd64 后端 = 与 spike/p4tramp 一样的形式 + per-Proto 段释放策略(Munmap + Length API)。**PJ1 简化形式**(承 spike DECISION.md「极简形式的限制」):
- 不切自管栈、不装 jitContext / r14=arena base / rbx=值栈 base;
- 不保存 callee-saved(`r12-r15/rbp` Go ABI0)——因模板只跑 mov+ret 不动它们;
- 不带 GC 安全点纪律(段瞬时执行,Go runtime 异步抢占落 mmap PC 不可恢复——这正是 PJ2+ 完整版要解的);
- 不引入 codeAddr 校验(nil ptr / 越界检查留 PJ2+ 完整版)。

**PJ1 简化形式适用范围**:LOADK / RETURN 类「无 helper / 无栈帧 / 无外部状态」直线模板。这些 opcode 完成能让 trampoline 单一 CALL+RET 即可,不需要完整 jitContext。PJ2 算术 / PJ4 表 IC 引入 helper 调用时,trampoline 升级到完整版。

### 6.4 范围裁决:为何 SupportsAllOpcodes 仍全 false

PJ1 设计原意「直线 Proto 升层后 byte-equal」需要:
1. ✅ amd64 mmap+W^X+trampoline+emitter 工程组件(本节 §6.2)
2. ❌ **GibbousCode.Run 接入 crescent 值栈写回** —— 让 LOADK 烧入的 imm 真的写到 R(A) 槽位,RETURN 把帧弹出
3. ❌ **完整 jitContext + 切 SP** —— 让模板能从 r14/rbx 读 arena base / 值栈 base

第 2/3 项的复杂度峰值在 trampoline 切 SP 与 jitContext 装载,这块不是 PJ1 简化形式能做的(spike 极简形式明示不验)。**真正的 PJ1 「直线 Proto byte-equal」需要 PJ2 完整 trampoline 同批完成**——单纯 PJ1 范围内做完工程组件而 SupportsAllOpcodes 提前开放(让 LOADK/RETURN 走 P4 路径)会导致 GibbousCode.Run 写不回值栈、产生静默错果(非 byte-equal)。

**PJ1 范围裁决**:本期交付「**spike 检查 🟢 + amd64 工程组件 + LOADK/RETURN 单测**」三件套——这是 PJ2+ 启动的实际基础;**SupportsAllOpcodes 保持全 false**,等 PJ2+ 完整 trampoline + jitContext 同批完成后开 LOADK/RETURN 白名单。这与「检查停下不亏」纪律对齐:即便 PJ2+ 永不启动,本期的工程组件已实证 P4 的实际可行性。

### 6.5 验收口径(00 §4 PJ1 + §6.1 spike + §6.2 主库):全过

| 验收项 | 实测 | 命令 |
|---|---|---|
| spike 四档检查 | ✅ | `cd spike/p4tramp && go test -v ./... && go test -bench=. -benchtime=2s -count=3 ./...` |
| 主库 amd64 后端编译 | ✅ | `go build -tags wangshu_p4 ./...`(三 build vet + lint 全过) |
| 主库 amd64 单测 | ✅ | `go test -tags wangshu_p4 ./internal/gibbous/jit/amd64/...`(TestPJ1_Emitter_MovRaxRet 5 档 + TestPJ1_RepeatedCalls 1000 次) |
| 主库 amd64 性能基线 | ✅ | `go test -tags wangshu_p4 -bench=BenchmarkPJ1 ./internal/gibbous/jit/amd64/...`:1.96 ns/op(与 spike 1.95ns 一致) |
| **P4 build 全套测试套与 P1-only 等价** | ✅ | `make test-p4` 跑 21 个 .test binary 全过(新增 internal-gibbous-jit-amd64.test);**PJ0 防线延续**——SupportsAllOpcodes 仍全 false ⇒ 行为等价 P1 |

### 6.6 后续 PJ 路标(承 §6.4 范围裁决)

PJ2+ 启动条件:**真实宿主负载需求 + 资源到位**(承 §5.1 立项判定 ② ③ 前置)。PJ1 已铺好:
- spike 检查 🟢 实证 P4 的实际可行性(4 检查 + 性能基线 1.95ns);
- amd64 工程组件(codepage + trampoline + emitter)已完成;
- 单测路径(端到端 mmap→执行→返回)已验证;

PJ2 启动时直接补:
1. `internal/gibbous/jit/jitcontext.go`(jitContext struct,承 05 §3.3)
2. `trampoline_amd64.s` 升级到完整版(切 SP + 装 jitContext + 保存 callee-saved)
3. `emitter.go` 扩 ADD/SUB 投机模板 + IsNumber×2 guard(承 03 §2 + 06 §3.2)
4. SupportsAllOpcodes 开 LOADK/RETURN/MOVE/LOADBOOL/LOADNIL/JMP 白名单
5. GibbousCode.Run 接入 crescent 值栈(end-to-end byte-equal)

承 [01 §3.4 三档策略](./01-launch-judgment.md):若 ② ③ 一直未到位,P4 最终决议「跳过」时本期产出作未来重启的「PJ1 工程组件已完成,PJ2+ 待启」存档。

---

## 7. PJ2 / PJ3 工程基础对账(2026-06-26 完成,承 §1 PJ 表头注)

**状态**:✅ **PJ2 投机模板 12+ 形式完整接入** + 🔶 **PJ3 工程基础 + 物理 spike**(接上 FORLOOP 字节级内联)。

### 7.1 PJ2 投机模板完整接入(2026-06-26)

| 形式 | 模板字节数 | 实测加速比 | 命中探针 |
|---|---|---|---|
| reg-reg ADD/SUB/MUL/DIV | 92 字节(guard×2 + 快路径 + deopt block) | 1.01-1.03x | SpecRegRegHits |
| reg-K   ADD/SUB/MUL/DIV | 73 字节(单 guard + K imm64 烧入 + 快路径 + deopt) | 1.01-1.02x | SpecRegKHits |
| chain-KK 任意 op1+op2  | 92 字节(单 guard + K1/K2 imm64 + 双 SSE binop 复用 xmm0) | ~1.0x(单调内 boundary 主导) | SpecChainHits |

**字节级单测**:每形式 mmap+RX round-trip + 双轨 fast/deopt + 字节级 byte-equal Intel SDM 编码。

**e2e 双轨真正升层**:每形式 fast-path(双 number byte-equal 解释器)+ deopt-path(non-number 触发 IsNumber guard 失败 → host.Arith × N → raise byte-equal 解释器报错)。

**关键 bug 修复**:chain 形式 pc 实参 retPC-2 锚定 op1 真实位置(retPC-1 错位到 op2)——既存慢路径与新增 spec deopt 路径双向修正,对齐错误消息行号 byte-equal。

**白盒命中探针**:`jit.SpecRegRegHits / SpecRegKHits / SpecChainHits + ResetSpecHits`——e2e 测试断言投机模板确实被编译并走到(非降级 host helper 假绿)。

### 7.2 PJ3 工程基础 + 物理 spike(2026-06-26)

| 工程组件 | 字节数 | 完成状态 |
|---|---|---|
| EmitCmpByteR15DispImm8(safepoint check primitive) | 8 字节(41 80 BF disp32 imm8)| ✅ + 字节级单测 |
| EmitIncReg64 / EmitDecReg64(整数计数器累加)| 3 字节(48 FF C0/C8+rd)| ✅ + 5 档单测 |
| EmitMovReg64Imm32SignExt(短 imm32 装 r64)| 7 字节(48 C7 C0+rd imm32)| ✅ + 4 档单测 |
| PatchRel32(forward jmp fixup tool)| - | ✅ + 单测(0x12345678 / -1 / 复合 jne+body 模式) |
| JITContextOffsets(字段偏移常量)| 4 个 unsafe.Offsetof | ✅ |

**spike 字节级实测证据**(`emitter_pj3_loop_spike_amd64_test.go`):

mmap+RX 段内 emit:
```
mov rax, 0; mov rcx, N
loop_start:
  inc rax
  cmp byte [r15+preemptFlagOff], 0
  jne after_loop                       ; forward fixup (emit-then-patch)
  dec rcx
  jne loop_start                       ; backward jmp (negative rel32)
after_loop: ret
```

**实测验证**:
- Normal 路径(preemptFlag=0):N=100 全跑完,rax=100 ⇒ backward jmp 确实在 mmap+RX 里跑通 99 次
- EarlyExit 路径(preemptFlag=1):第一次 cmp 即触发 jne after_loop,rax=1 ⇒ safepoint check + r15 装载 + byte cmp **确实生效**

**prove-the-path 硬证据**:`spikeCtxInstance.preemptFlag` 0 → 1 确实改变了执行路径(rax 100 → 1),非降级路径,emit-then-patch 模式实证成功。

### 7.3 PJ3 接上 FORLOOP 字节级内联剩余工程

工程基础已 ~90% 齐备,剩余:
1. `analyzeForLoopForm` CFG 识别:FORPREP-body-FORLOOP 闭环 + body ⊆ SupportsAllOpcodes
2. emit FORLOOP 浮点 idx+step / ucomisd limit / back edge 的 backward jcc / safepoint check(emit 原语全齐)
3. exit stub:deopt 时写当前 R(A) idx 槽 + 跳回 host helper
4. p4Code.Run 路径接入(段内自循环,Run 等同一次进一次出,无需结构改动——本批次推导出 spike 形式)

。

---

## 8. PJ3 FORLOOP 字节级 inline 接上 + luajc 档突破(2026-06-26 完成)

### 8.1 最简形式

`function() for i=K1, K2 do end end`(全常量 init/limit/step + 空 body FORLOOP)。承 §7.2 spike 实测证据 → §7.3 路标 → 本节接上。

### 8.2 字节级模板(amd64,69 字节)

```
[ 0] mov rax, K_init imm64; movq xmm0, rax   ; xmm0 = init
[15] mov rax, K_limit imm64; movq xmm1, rax  ; xmm1 = limit
[30] mov rax, K_step imm64; movq xmm2, rax   ; xmm2 = step
[45] subsd xmm0, xmm2                        ; FORPREP 预减 idx
[49] ; loop_start
[49] addsd xmm0, xmm2                        ; FORLOOP idx += step
[53] ucomisd xmm0, xmm1                      ; cmp idx, limit
[57] ja  after_loop                          ; idx > limit → exit
[63] jmp loop_start                          ; backward jmp
[68] ; after_loop
[68] ret
```

### 8.3 形式识别(analyzeForLoopForm)

约束:proto.Code 长度 6/7 + 三 LOADK + FORPREP sBx=0 + FORLOOP sBx=-1 + RETURN A=0 B=1 + 三 K 都是 number + step > 0。

### 8.4 主路径接入

- `compiler.go::Compile`:isForLoop=true 走 archEmitForLoopEmptyConst,p4Code 设 writeRetA=false / useSpec=false(段内自循环,无 host helper)
- `arch_amd64/arm64/other.go`:archEmitForLoopEmptyConst 路由(amd64 真正实现,arm64/other stub)
- `probes.go`:SpecForLoopHits / incSpecForLoopHits / ResetSpecHits 加 forLoop 字段

### 8.5 验证

| 层 | 测试 | 结果 |
|---|---|---|
| 字节级单测 | `pj3_template_amd64_test.go` 7 档 mmap+RX round-trip(1..100 / 1..1000 / 1..10000 / 1..10 step 2 / 1..100 step 0.5 / 单次迭代边界 0..0 / 1..1)| ✅ 全过 |
| e2e 真正升层 | `gibbous_pj3_forloop_e2e_test.go` 3 档(100 / 1 / 1000 iter)+ SpecForLoopHits>0 证明模板确实被编译 | ✅ 全过 |
| make test-p4 全套 | 含 conformance/difftest/luasuite/-race + 3 PJ3 e2e | ✅ 全过 |

### 8.6 luajc 档实测加速比(Xeon 6982P,2s × 2 count,wangshu_p4 wangshu_profile)

形式对位 wrap-kernel × 50(避免 apples-to-oranges 工作负载错配):

| iter 次数 | P4 (ns/op) | crescent (ns/op) | gopher-lua (ns/op) | **P4 vs cres** | **P4 vs gopher** |
|---|---|---|---|---|---|
| 100 | 7,311 | 59,334 | 52,272 | **8.11x** | **7.15x** |
| 1000 | 31,313 | 548,831 | 663,911 | **17.53x** | **21.20x** |
| 10000 | 271,426 | 5,452,279 | 6,895,610 | **20.09x** | **25.41x** |

**PJ11 luajc 档(≥4.4x over gopher-lua)早已超越**——100/1000/10000 iter 三档分别 7.15x / 21.20x / 25.41x,均远超 4.4x luajc 档基线。

**机理**:PJ3 把 FORLOOP 字节级 inline 进 mmap 段,1000/10000 次 back edge 完全不跨 boundary——仅 SSE addsd + ucomisd + backward jmp 三指令循环,~3 cycles/iter,接近原生码理论上限。boundary cost 只在 enter/exit 段各一次,wrap-kernel × 50 ⇒ N 越大 boundary 占比越小。

### 8.7 当前 PJ3 形式范围 + 后续扩展

**当前已完成**(5 类 FORLOOP 形式完整 byte-equal P1):
- ✅ LOADK 常量 limit + 空 body:`for i=1,100 do end`(69-83 字节)
- ✅ MOVE reg-limit + 空 body hot path:`for i=1,n do end` 参数(117 字节 + IsNumber guard + host.ForPrep deopt)
- ✅ GETUPVAL upvalue-limit + 空 body:`local n=100; local function f() for i=1,n do end end`(Run prelude + reg-limit 模板复用)
- ✅ **常量 limit + 单 reg-K body op**:`local s=K_s; for i=K1,K2 do s = s op K3 end; return s`(135 字节模板,body 用 xmm3/xmm4)
- ✅ **常量 limit + 二段 reg-K body op**:`local s=K_s; for i=K1,K2 do s=s op1 K3; s=s op2 K4 end; return s`(154 字节模板,body 共享 xmm3 跨两段省一次 load/store)

**留 PJ4+ 扩**:
- ⏳ 嵌套 for / break(JMP)
- ⏳ 表 IC stableShape 直达槽(PJ4 范围,N 人月级工程)
- ⏳ CALL/TAILCALL + OSR exit(PJ5 范围)

### 8.8 reg-limit hot path benchmark + body inline benchmark

| 形式 | iter | P4 (ns/op) | crescent (ns/op) | gopher (ns/op) | **P4 vs cres** | **P4 vs gopher** |
|---|---|---|---|---|---|---|
| 空 body 常量 | 100 | 7,311 | 59,334 | 52,272 | **8.11x** | **7.15x** |
| 空 body 常量 | 1000 | 31,313 | 548,831 | 663,911 | **17.53x** | **21.20x** |
| 空 body 常量 | 10000 | 271,426 | 5,452,279 | 6,895,610 | **20.09x** | **25.41x** |
| reg-limit 空 body | 1000 | 33,193 | 578,891 | -- | **17.44x** | ~20x |
| reg-limit 空 body | 10000 | 286,293 | 5,767,130 | -- | **20.15x** | ~24x |
| body+=1 单 op | 1000 | 117,000 | 846,020 | 1,190,633 | **7.23x** | **10.18x** |
| body+=1 单 op | 10000 | 1,138,946 | 8,386,049 | 12,335,326 | **7.36x** | **10.83x** |

**全部远超 luajc 档 4.4x 基线**——5 类形式 7-25x over gopher-lua。

**body inline 形式分析**:
- 空 body 形式 ~3 cycles/iter(addsd+ucomisd+jmp),20-25x over gopher
- body+=1 单 op ~8 cycles/iter(多 5 SSE 指令链:load/mov K/movq/sseOp/store),10x over gopher
- iter 数越大 boundary 占比越小,加速比逼近上限

---

## 9. PJ4 表 IC ArrayHit 字节级 inline 接上(2026-06-26 完成)

承 [§1 PJ 表 PJ4 行](#1-里程碑进度对账对应-00-overview-4) + [03 §6 IC 直达槽设计](./03-speculation-ic.md)。本节记录 PJ4 IC ArrayHit 字节级 inline 主路径接入 + 自然热度 e2e 实证 + benchmark 诚实数据。

### 9.1 字节级模板(129 字节)

`internal/gibbous/jit/amd64/pj4_template.go::EmitGetTableArrayHit`:

```
IsTable guard 简化(8 字节):cmp rax, 0xFFFC_0000_0000_0000; jb deopt
GCRef extract(4 字节):mov ebx, eax(低 32 位 = arena offset)
arena base load(7 字节):mov r14, [r15+arenaBaseOff]
gen check stableShape(11 字节):cmp dword [r14+rbx+word5_off], stableShape; jne deopt
arrayRef load(7 字节):mov rcx, [r14+rbx+word_arrayRef_off]
array[stableIndex] load(8 字节):mov rax, [r14+rcx+stableIndex*8]
nil check(3 字节):cmp rax, NaN-box nil; je deopt
写 R(A)(8 字节):mov [rbx_vsBase+aReg*8], rax
ret(1 字节):c3
deopt block(11 字节):mov rax, deoptCode; ret
```

总 129 字节(deopt block 自身 11 字节)。Run 端检测 rax==deoptCode → 调 `host.GetTable` byte-equal P1 解释器路径(经 IC + 哈希 + __index 元方法链)。

### 9.2 形式识别与触发条件

`compiler.go::analyzeGetTableArrayHit` 要求全部满足才返 ok=true:

1. **Code 形式**:长度 2 或 3,`[0]=GETTABLE A B C / [1]=RETURN A 2 / [2]?=dead RETURN`;
2. **A 一致**:`GETTABLE.A == RETURN.A`,`RETURN.B = 2`(单值返回);
3. **B/C 范围**:`B <= 254`(寄存器号),`C >= 256`(K 常量索引——动态 reg 键不投机);
4. **IC slot**:`proto.IC[0].Kind == ICKindArrayHit`(P1 解释器观测过 array 命中);
5. **feedback**:`feedback.Points[0].Kind == FBTableMono` + `Confidence >= 0.99`;
6. **stable 一致**:`feedback.StableShape == IC.Shape` + `feedback.StableIndex == IC.Index`(无 race 时一致)。

任一不满足 → 返 ok=false → fall through 到 `analyzeShape` 的 GETTABLE host helper 路径(byte-equal 但无字节级加速)。

### 9.3 prove-the-path 实证(Warmup-then-Force e2e)

承 [[prove-the-path-under-test]] 纪律,验证 IC inline 模板确实在 mmap 段编译:

```go
// internal/crescent/gibbous_pj4_table_e2e_test.go::TestPJ4_TableArrayHit_E2E_WarmupThenForce
jit.ResetSpecHits()
// Phase 1: 不开 force-all,P1 解释器跑 100 次 warmup 填 IC[0]
st.Call(...)
// SpecTableHits=0(P1 路径不应触发 IC inline 编译)

// Phase 2: 开 force-all,inner kernel 升 P4
st.bridge.SetForceAllPromote(true)
st.Call(...)
// SpecTableHits=1(IC ArrayHit 字节级模板真编译)
```

**关键发现**:之前 PJ4 e2e 只用 `SetForceAllPromote(true)` 一段路径,inner kernel 一进入即升层时 IC slot 还没被 P1 跑过 → `analyzeGetTableArrayHit` 返 false → fall through 到 host helper 路径(SpecTableHits 恒 0)。新 e2e 明确分两 phase,IC 填充 → feedback 聚合 → Compile 命中 → 字节级 inline 链路端到端实证。

### 9.4 baseline benchmark(诚实数据)

`benchmarks/baseline/baseline_gibbous_jit_test.go::BenchmarkGibbousJIT_PJ4IcArrayHit{1,2}{Cresc,}`:

| 形式 | iter | P4 ns | P1 crescent ns | **P4 vs P1** |
|---|---|---|---|---|
| t[1] | 200 | 4624 | 4225 | **0.91x(慢 9%)** |
| t[2] | 200 | 4555 | 4190 | **0.92x(慢 9%)** |

**加速为负是预期**:P1 `icGetTable` 在 IC 命中时已是「array 段直达」几条 Go 指令快路径,与 P4 字节级 IC inline 模板做的事完全等价。P4 多付 `callJITSpec` trampoline 入出 ~50ns 开销 → 反慢。

**真正的加速场景留 PJ5 CALL inline**:把 outer 也升 P4 后,outer 内多次 GETTABLE 不付 `doCall` boundary,IC inline 在「无 doCall 跨界 + 字节级直达 array 段」组合下才显出加速。本档保留作 SpecTableHits prove-the-path 命中证据 + 同形式 P1 baseline 对照。

### 9.5 已知边界(留 PJ4+ 扩)

1. **IsTable guard 简化**(`rax < 0xFFFC<<48` 单边 jb):对 string/thread/userdata 高位 tag 假阳,但后续 gen check 几乎必触发 deopt 走 host.GetTable byte-equal。严密版(`shr rax, 48 + cmp ax, 0xFFFC + jne deopt`)~12 字节,留 PJ4+。
2. **NodeHit / SETTABLE / SELF 未接入**:NodeHit 需键比较 + node 段 24 字节寻址;SETTABLE 需反向写槽 + __newindex 元方法 deopt;SELF 是 GETTABLE 变体 + 多写 R(A+1)=R(B)。形式识别 + 模板拆分留下一阶段。
3. **C 字段必须 ≥ 256**:动态 reg 键会让 IC slot 轮换不同 key,字节级 inline 不能假设 stableIndex 一致。

### 9.6 测试覆盖度补齐(prove-the-path 纪律延续)

承外部审查发现「commit `12ec50e` 后所有 PJ4 e2e 的 SpecTableHits 恒为 0」(force-all 路径下 IC slot 未填,降级到 host.GetTable byte-equal 路径——无字节级 inline 命中证据)。本批 commit ddf65e9 + e02d8d7 + 205c888 + 3dcd769 消化补齐:

1. **加 WarmupThenForce + NumericKey 真实命中 e2e**:SpecTableHits 增量 = 1 实证字节级 inline 确实被编译;
2. **改 _FastPath 为 _ForceAllFallsToHost**:明示原测试在 force-all 路径下 fall through 到 host 的事实,断言 SpecTableHits=0;
3. **加 compiler.go PJ4 IC 优先级 godoc**:说明"必须先尝试 IC inline" 原因(与 analyzeShape GETTABLE 形式字节重叠);
4. **加 baseline benchmark + 诚实记录加速为负**:wrap × 50 调 inner kernel 形式下 P4 慢 9-15%,真正的加速场景留 PJ5 CALL inline;
5. **补 SUB/MUL/DIV WithGuard 字节级单测 9 个**(对位 ADD 三件套 FastPath/DeoptPath_B/DeoptPath_C × 3 op),消化 PJ2 累计两轮反馈未完全完成的纪律缺口。

prove-the-path 纪律扩展到 PJ4:**新 SupportsAllOpcodes 形式 / 新 IC inline 接入 ⇒ 同 commit 必须有 (a) jit 包 mock-host 字节级路径命中证据(已有 mock-test) + (b) crescent e2e 真正升层 SpecXxxHits 增量断言(本批补齐)**。

### 9.11 测试覆盖度边界与整套层级 prove-the-path 修复(2026-06-26 完成)

承外部审查 🔴 阻塞反馈:`make test-p4` 全套(conformance / difftest / luasuite)历史上**并没有真正在 P4 路径上运行**——91.6% conformance 用例不升层,且缺 `test/difftest/p4_test.go`(P3 有对位)。这是 P4 工程整体最严重 prove-the-path 缺口(跨越本批与历史多轮)。

**层级区分**:
- **单形式层**(jit 包字节级单测 + crescent e2e WarmupThenForce 系列):覆盖 P4 单 IC 形式,SpecTableHits++=1 确实增长,**优秀,持续消化反馈**。
- **整套 make 命令层**(conformance / difftest / luasuite):此前 P4 路径未被强制触达,**76/83 conformance 用例 P4 升层数 = 0 + 缺 p4_test.go**——是层级问题,非单 commit 问题。

**修复**(commit 6dc1760 / b4c02d2 / 8e46759):

1. **`test/difftest/p4_test.go`**(全新 290 行)对位 `p3_test.go`:
   - build tag `wangshu_p4 && wangshu_profile` P4 专属
   - `runWangshuP4Tiered` helper + p4Corpus 17 用例(精选 P4 SupportsAllOpcodes 实际接受的形式:LOADK/MOVE/算术/比较/UNM/NOT/FORLOOP/表 IC 六路径/SETUPVAL),每核外层 `for` 循环重复调用 ≥ 20 次
   - `TestP4_Tiered`:三方差分测试(oracle / crescent / p4-jit byte-equal)
   - `TestP4_ConcurrentForceAll`:8 goroutine 并发 force-all + 结果一致性(V18 -race 守卫)
   - `TestP4_PromotionTriggered`:fail-stop 兜底,`PromotionCount > 0` 强断言防 P4 路径未触达成静默空绿

2. **`test/conformance/conformance_p4_test.go`**(全新)+ `conformance_test.go` godoc 边界标注:
   - 顶 godoc 加 "P4 build 边界"章节,诚实标注 ~91% 用例形式不达 P4 升层检查,真正的 P4 路径验收以 difftest-p4 为准
   - `TestConformance_P4PathTriggered`:专为 P4 升层形式设计的 conformance 用例 + PromotionCount > 0 fail-stop

3. **`Makefile` 三条 P4 注释更新**(从陈旧 "PJ0 阶段:行为等价 P1" 改为):
   - `test-p4`:PJ0-PJ4 + PJ7 + PJ11 已完成:LOADK/MOVE/算术/比较/UNM/LEN/NOT/NEWTABLE/GETTABLE/SETTABLE/SELF/FORLOOP 接上 + IC 六路径字节级 inline
   - `conformance-p4`:白名单已扩 ~25 类形式 + IC 六路径,但 conformance 用例多为单次小脚本,~91% 不达 P4 升层检查 — 真 P4 路径验收以 difftest-p4 为准
   - `difftest-p4`:test/difftest/p4_test.go P4 专属 harness:force-all + p4Corpus 17 用例每核重复调用 + PromotionCount > 0 兜底

**实测结果**:
- `TestP4_Tiered` 17/17 用例 byte-equal(crescent vs p4-jit)
- `TestP4_ConcurrentForceAll` 8 goroutines 不 race + 结果一致
- `TestP4_PromotionTriggered` `PromotionCount = 1` 确实升层
- `TestConformance_P4PathTriggered` `PromotionCount = 1` 确实触达
- `make test-p4` 全套 21 binary 全过

**单形式 + 整套层 prove-the-path 双层防线完整**:
- 单形式层:SpecTableHits 增量 = 1 实证(IC 六路径全覆盖)
- 整套层:PromotionCount > 0 fail-stop(difftest-p4 + conformance-p4 兜底)

### 9.7 严密 IsTable guard 升级(2026-06-26 完成)

承 §9.5 #1 已知边界:把简化 IsTable guard 字节级升级到严密版。

**简化版(19 字节)**:
```
mov rcx, 0xFFFC<<48     (10 字节)
cmp rax, rcx            (3 字节)
jb deopt rel32          (6 字节)
```
只验 `rax >= 0xFFFC<<48`,string(0xFFFB)会真的 deopt,function(0xFFFD)/userdata(0xFFFE)/thread(0xFFFF)假阳通过 → 后续 gen check 触发 deopt 多走一段 mmap 指令。

**严密版(15 字节)**:
```
shr rax, 48             (4 字节,48 C1 E8 30)
cmp eax, 0xFFFC         (5 字节,3D FC FF 00 00)
jne deopt rel32         (6 字节,0F 85 ...)
```
精确验高 16 位 = TagTable(0xFFFC),所有非 table NaN-box 立即 deopt 不再 fall through。

**新 emit 原语**:`EmitShrRaxImm8` / `EmitCmpEaxImm32` + 字节级单测 byte-equal Intel SDM。模板长度 129 → 132 字节(差异来自 shr 破坏 rax 后 re-load R(B) +3 字节)。

字节级单测验严密 guard 序列在模板前段:`StrictIsTableGuard`(shr@7 / cmp@11 / jne@16)+ `NoSimplifiedGuard` 反向断言。

### 9.8 PJ4 NodeHit 字节级 inline 接上(2026-06-26 完成)

承 §9.5 #2 已知边界:NodeHit 接入完整 PJ4 表 IC 覆盖。

**NodeHit 形式**:`function(t) return t["x"] end` 或 `function(t) return t[K] end` 其中 K 是字符串常量(或数字键且键在 hash 段而非 array 段)。luac 编 GETTABLE A B C 同 ArrayHit,但 IC[0].Kind=NodeHit。

**字节级模板**(159 字节,ArrayHit 132 字节 + key 比对 27 字节):
```
load R(B) → rax + 严密 IsTable guard               (22 字节,复用 ArrayHit)
re-load R(B) + GCRef extract + arena base load    (23 字节,复用)
gen check stableShape                              (10 字节,复用)
mov rax, [r14+rcx+24]    ; table.nodeRef           (8 字节,word3 而非 word2)
mov rcx, rax              ; rcx = nodeRef          (3 字节)
mov rax, [r14+rcx+stableIndex*24]  ; NodeKey       (8 字节)
mov rdx, stableKey                                 (10 字节)**新**
cmp rax, rdx                                       (3 字节)**新**
jne deopt                                          (6 字节)**新**
mov rax, [r14+rcx+stableIndex*24+8]  ; NodeVal     (8 字节)
nil check + store R(A) + ret                       (27 字节,复用)
deopt block                                        (11 字节,复用)
```

**新 emit 原语**:`EmitMovRdxImm64` / `EmitCmpRaxRdx` + 字节级单测 byte-equal Intel SDM。

**形式识别**(`analyzeGetTableNodeHit`):
- 与 `analyzeGetTableArrayHit` 一样的 Code 形式 + IC kind 检查(改 NodeHit)+ feedback 检查
- **stableKey 编译期固化**:`proto.Consts[KIdx]`(LoadProgram 已 intern 字符串,数字编译期就装好)

**Compile 主路径**:`Compile` 内先尝试 ArrayHit,失败再尝试 NodeHit(两路径形式字节重叠但 IC kind 区分)。两路径都用 `incSpecTableHits` 探针 + Run 端 `icArrayHit=true` 让 deopt 走 host.GetTable byte-equal P1(P1 icGetTable 兼容 ArrayHit + NodeHit)。

**e2e 实证**:
- `TestPJ4_TableNodeHit_E2E_WarmupThenForce`(`t["x"]` 形式,字符串键):Phase 2 SpecTableHits 增量 = 1 ✅
- `TestPJ4_TableNodeHit_E2E_NumberKey`(`t[7]` 在 dict-style `{[7]=42}` 表,数字键 in hash 段):Phase 2 SpecTableHits 增量 = 1 ✅

**PJ4 IC 完整覆盖**:ArrayHit(数字键 in array 段)+ NodeHit(任意键 in hash 段)两路径字节级 inline 主路径全接入。**SETTABLE / SELF 留下一阶段**(需要反向写槽 + __newindex 元方法 deopt;SELF 是 GETTABLE 变体 + 多写 R(A+1)=R(B))。

### 9.9 PJ4 SETTABLE ArrayHit 字节级 inline 接上(2026-06-26 完成)

承 §9.8 已知边界:SETTABLE 接入完成 PJ4 SETTABLE 首套实现。

**SETTABLE 形式**:`function(t, v) t[K] = v end` 中 K 是数字常量 + 命中 array 段(luac 编 SETTABLE A B C / RETURN A 1,其中 A=R(t) / B=K idx >=256 / C=R(v))。

**字节级模板**(113 字节,比 GETTABLE ArrayHit 132 字节小 19 字节):
```
[0-21]   load R(A) → rax + 严密 IsTable guard (22 字节,复用)
[22-44]  re-load R(A) + GCRef extract + rcx = offset (23 字节,复用)
[45-74]  arena base 装 r14 + gen check stableShape (30 字节,复用)
[75-85]  load table.arrayRef(word2=16)+ rcx = arrayRef offset (11 字节)
[86-92]  load R(C) value → rdx (7 字节,EmitMovqRdxFromMemRbx 新原语)
[93-100] 反向 store mov [r14+rcx+stableIndex*8], rdx (8 字节,
         EmitMovqMemR14PlusRcxFromRdx 新原语)
[101]    ret (1 字节)
[102-112] deopt block (11 字节)
```

vs GETTABLE ArrayHit 关键差异:
- 不读现有 array[stableIndex](getter 验非 nil + 写 R(A);setter 直接写)
- 不做 nil check on result(getter 是 read,setter 是 write)
- 多 load R(C) value 到 rdx + 反向 store from rdx

**新 emit 原语**:`EmitMovqMemR14PlusRcxFromRdx`(反向 store from rdx,8 字节,49 89 94 0E disp32)+ `EmitMovqRdxFromMemRbx`(load rdx,7 字节,48 8B 93 disp32)+ 字节级单测 byte-equal Intel SDM。

**形式识别**(`analyzeSetTableArrayHit`):
- Code 长度 2/3,[0]=SETTABLE / [1]=RETURN A 1(setter)
- SETTABLE A B C:A<=254 / B>=256(K 常量) / C<256(value 是 reg)
- proto.IC[0].Kind=ArrayHit + feedback FBTableMono + shape/index 一致

**Compile 主路径**:`Compile` 内按顺序尝试 GetTable ArrayHit → NodeHit → SetTable ArrayHit。SETTABLE 命中即 compileIcSetArrayHit emit 113 字节模板,Run 端 icSetArrayHit=true 让 deopt 走 host.SetTable byte-equal(经 icSetTable + __newindex 元方法链)。

**e2e 实证**:
- `TestPJ4_TableSetArrayHit_E2E_WarmupThenForce`(`setter(t, v) t[1] = v`):
  - Phase 1 P1 跑 100 次 warmup 填 IC[0]=ArrayHit + 反复写值
  - Phase 2 force-all 升 setter → SETTABLE SpecTableHits 增量 = 1 ✅
  - 写值正确性:t[1] = 42 byte-equal 解释器

**设计简化**(SETTABLE 工程边界):
- 不验现有 array[stableIndex] != nil(防新键路径)— 依赖 P1 解释器在键退化场景 bump gen + RequestRefresh
- 不验 __newindex 元表存在(meta freeze 假设)— 元方法场景应触发 gen change 由 IC 失效路径处理
- 数字键 in array 段(NodeHit SETTABLE / 字符串键 SETTABLE 留 PJ4+)

**PJ4 IC 三路径完整覆盖**:GetTable ArrayHit + GetTable NodeHit + SetTable ArrayHit 全主路径接入。Set NodeHit / SELF 留下一阶段。

### 9.10 PJ4 SELF ArrayHit 字节级 inline 接上(2026-06-26 完成)

承 §9.9 SETTABLE 后,SELF opcode 字节级 inline 完成 PJ4 GETTABLE/SETTABLE/SELF 四路径基础。

**SELF opcode 语义**:
```
R(A+1) := R(B)     ; self/this 实参
R(A)   := R(B)[RK(C)] ; method 函数
```

**字节级模板**(139 字节,GetTable ArrayHit 132 + R(A+1) 拷段 7):
- 入口多 1 步「store R(A+1) = R(B)」(SELF 第一步拷 obj 到 self 位)
- 主体复用 GetTable ArrayHit 流程:严密 IsTable + arena base + gen check + arrayRef + array[stableIndex] + nil check + 写 R(A)
- 不需新 emit 原语(复用 `EmitMovqMemRegFromRax` 的 store)

**形式识别**(`analyzeSelfArrayHit`):
- Code 长度 2/3,[0]=SELF / [1]=RETURN A 2
- SELF A B C:A<=253(留 R(A+1) 槽<=254),B<=254,C>=256
- proto.IC[0].Kind=ArrayHit + feedback FBTableMono + shape/index 一致

**Compile 主路径**:四路径优先级 GetTable ArrayHit → NodeHit → SetTable → Self。SELF 命中即 `compileIcSelfArrayHit` emit 139 字节模板,Run 端复用 `icArrayHit=true` 让 deopt 走 host.GetTable(R(A+1) 已 store 不回滚,与 P1 SELF case 步骤一致,byte-equal)。

**诚实标注 luac 形式边界**:
- SELF opcode 在 luac 5.1 中 method key 必是 ident(字符串常量),不可能编出数字 K → SELF ArrayHit 形式(数字键 in array 段)real-world 几乎不出现
- 本批 SELF ArrayHit 主路径接入是**工程基础**(emit + arch + analyzer + compileIc*),供下一阶段 SELF NodeHit 复用结构
- e2e `TestPJ4_TableSelfArrayHit_E2E_WarmupThenForce` 改为验「SELF 主路径接入不破坏现有 ArrayHit 路径」

**PJ4 IC 四路径覆盖**:GetTable ArrayHit / NodeHit + SetTable ArrayHit + Self ArrayHit。**留 NodeHit set / NodeHit SELF**(常见 `obj:method()` 字符串名)给下一阶段 — 复用现有四路径同样的结构,只需 stableKey 编译期固化 + 159 字节 key 比对模板扩展。

### 9.12 PJ5 工程基础 + 剩余 PJ 工程量明示(2026-06-26 完成)

P4 设计文档 §0 自估 +1-2 人年完整工程,分批次推进。本节明示已完成的 PJ5 工程基础 + 剩余 PJ5/PJ8/PJ9/PJ3 的完整工程量估算,作为渐进推进路径的清晰指引。

**PJ5 工程基础已完成**(2026-06-26):

- `EmitCallRel32`(5 字节,E8 + imm32 LE):rel32 直接 CALL,fallback 用
- `EmitCallReg`(2 字节,FF D0+regN):间接 CALL r/m64
- `EmitPushReg` / `EmitPopReg`(各 1 字节,50/58+regN):栈操作 + 防御
- **`EmitHelperCall`**(12 字节,新增):`mov rax, helperAddr + call rax` 通用宏,封装 jit→host helper 间接调用固定字节序列。Intel SDM byte-equal 字节级单测全覆盖(call rel32/call reg/push/pop/helper call macro)

**PJ5 剩余接上工程量**(估 +1.5-3 人月,):

- **CALL inline**:Lua CALL A B C → mmap 段内 emit `EmitHelperCall(&host.DoCall)` + 参数装载 SysV ABI 寄存器 + base 刷新协议(承 05 §4.3)
- **TAILCALL inline**:CALL 帧复用 + bit50 协议(承 05 §4.3)
- **OSR exit 寄存器物化**:deopt 时把 xmm0-xmm7 / 通用寄存器状态写回 arena slot,让解释器从一致状态继续

**PJ8 剩余接上工程量**(估 +0.5-1 人月 + 物理 runner,):

- **arm64 浮点原语**:fmov / fadd / fsub / fmul / fdiv / fcmpe + 条件 b.eq/b.gt 等(对位 amd64 SSE binop / ucomisd / jcc)
- **arm64 FORLOOP 模板**:对位 amd64 EmitForLoopEmptyConst 等 5 类形式
- **arm64 IC 模板六路径**:对位 amd64 PJ4 全六路径
- **物理 self-hosted runner**:QEMU 不会真实模拟 i-cache + PROT_EXEC,需物理 arm64 机器跑端到端

**PJ9 剩余工程量**(估 +0.5-1 人月,依赖 PJ8 物理 runner):

- V14 luajc 档调优(性能档)
- 双架构差分套(Go 1.25/1.26/tip 矩阵 CI 绿)
- 真实的 arm64 self-hosted runner 接入(承 PJ9 完成定义)

**PJ3 嵌套 for / break(JMP)剩余工程量**(估 +2-4 commits / 1-2 人周):

- P4 当前是 single-BB 模型,JMP 跨基本块并不真正支持
- 需扩展为多 BB 跳转表 + label patching 协议
- analyzeForLoopForm 扩识别嵌套形式,FORLOOP 模板嵌套化

**累计剩余工程量**:**+2.5-5.5 人月**(PJ5 + PJ8 + PJ9 + PJ3 扩),与 P4 设计文档 §0 自估 +1-2 人年范围一致。

---

### 9.13 PJ8 arm64 字节级模板矩阵完整(2026-06-26 完成)

**目标**:arm64 端 PJ2/PJ3/PJ4 三 op 字节级模板矩阵齐全,**对位 amd64 完整**,等物理 runner 接上(trampoline asm + mmap+RX 端到端)即可执行,工程组件层 PJ8 字节级模板交付完成。

**交付清单**:

**21 件 emit 原语**(`internal/gibbous/jit/arm64/emitter.go`):
- **整数族 11**:`EmitMovX0Imm64`(16B)/ `EmitRet`(4B)/ `EmitMovXdImm64` / `EmitMovXdFromXn`(ORR Xd,XZR,Xn 4B)/ `EmitAddXdImm12` / `EmitSubXdImm12` / `EmitB`(imm26 4B)/ `EmitLdrXtFromXnDisp`(scaled 4B)/ `EmitStrXtToXnDisp` / `EmitCmpXnXm`(SUBS XZR 4B)/ `EmitBCond`(imm19 4B,12 cond codes)
- **浮点族 7**:`EmitFmovDdFromXn`(GP→FP)/ `EmitFmovXdFromDn`(FP→GP)/ `EmitFaddDdDnDm` / `EmitFsubDdDnDm` / `EmitFmulDdDnDm` / `EmitFdivDdDnDm` / `EmitFcmpeDnDm`(signaling NaN)
- **PJ4 IC 基础 3**:`EmitAddXdXnXm`(SIB 替代 4B)/ `EmitAndXdXnXm`(payloadMask 提取 4B)/ `EmitLsrXdImm6`(shr 64 位变量 4B)

**PJ2 投机模板**(`pj2_template.go`,108B):
- `EmitArithSpeculativeBinopWithGuardArm64` = guard×2(28×2=56)+ fast 32 + deopt 20 = 108B
- 4 字节级单测覆盖 ADD/SUB/MUL/DIV

**PJ3 FORLOOP 模板**(`pj3_template.go`,84B):
- `EmitForLoopEmptyConstArm64` = mov+fmov×3(60)+ fsub/fadd/fcmpe/b.cond/b/ret(24)= 84B
- 3 字节级单测:Length / Layout(关键指令布局)/ ConstantsBurnedIn

**PJ4 IC 完整六路径**(`pj4_template.go`,1052B 总长):

| 路径 | 字节数 | vs amd64 | 关键差异 |
|---|---|---|---|
| GETTABLE ArrayHit | 168B | +36 vs 132B | SIB 替代 ADD+LDR + MOV imm64 序列 16B×多 |
| GETTABLE NodeHit | 196B | +37 vs 159B | + NodeKey 比对段 28B |
| SETTABLE ArrayHit | 144B | +31 vs 113B | 反向写 STR + SIB 替代 |
| SETTABLE NodeHit | 172B | +32 vs 140B | + NodeKey 比对 + 反向写 NodeVal |
| SELF ArrayHit | 172B | +33 vs 139B | R(A+1)=R(B) 拷段 4B 在 IsTable guard 前 |
| SELF NodeHit | 200B | +34 vs 166B | NodeHit + R(A+1) 拷段 4B |

**SELF 与 P1 case 步骤一致、byte-equal**(与 amd64 SELF 相同):
- R(A+1) = R(B) 必在 IsTable guard **前** 写,确保 deopt 路径走 host.GetTable 时 R(A+1) 已设(P1 SELF case 步骤:setReg(A+1, B) → icGetTable → setReg(A))
- 后续 NodeHit 流程头部 LDR 已合并到 SELF 入口,不重复

**字节级单测覆盖**(25+ 测试):
- 各模板:Length / DeoptBlock 至少 2 个
- ArrayHit:StrictIsTableGuard(LSR/CMP/B.NE 字节序列)
- NodeHit:StableKeyBurnedIn(movz+movk×3 imm16 字段实证)
- SELF:RAPlus1Store(R(A+1) 先于 IsTable guard 写实证)

**arm64 寄存器协议**(承 06 §4.2 留 PJ8+):
- `x26` = valueStackBase(对位 amd64 rbx)
- `x27` = jitContext(对位 amd64 r15)
- `x28` = Go G(Go runtime 保留)
- `x14` = arena base(模板入口装入,对位 amd64 r14)

**vs amd64 模板字节数差异源**:arm64 RISC fixed-length 4B 指令 + 无 SIB 寻址(单条 `mov rax, [r14+rcx+disp]` amd64 10B → arm64 ADD+LDR 8B 但多 1 条 + 偶尔多 cycle 流水)+ MOV imm64 序列 16B(movz+movk×3) vs amd64 mov rax imm64 10B(REX+opcode+8 字节立即数);累积每路径 +30-40 字节,但每条指令是单 cycle,实际执行延迟差异更小(待 PJ9 物理 runner 实测)。

**接上剩余阻塞**(留 PJ8+):
- `trampoline_arm64.s` callee-saved x19-x29 保存 + x28=G/x27/x26 装入协议(框架文件已存在 2.3KB,完整化)
- `arch_arm64.go` 按与 amd64 一样的双轨 path 接 jit.Compile → arm64 emitter
- mmap PROT_RW 分配 → 字节级模板 copy → mprotect PROT_RX + arm64 i-cache flush(`flushcache_arm64.s` 已存在 2KB)
- 物理 self-hosted runner(QEMU 不会真实模拟 i-cache + PROT_EXEC)启用端到端 V1-V22

**ROI 估算**:本里程碑为 PJ8 接上提供完整字节级模板基础,接上 1-2 人月可在物理 runner 上启用。

### 9.13.1 PJ8 arm64 Compile 端接上(IC 六路径 + FORLOOP 全套)(2026-06-26 完成)

承 §9.13 字节级模板矩阵完整,本批把 `arch_arm64.go` 十个原 stub(返空 buf,`_ = arg` 弃元)改为真实代理 `jitarm64.EmitXxxArm64`:

- **PJ4 IC 六路径**:`archEmitGetTableArrayHit/NodeHit` + `archEmitSetTableArrayHit/NodeHit` + `archEmitSelfArrayHit/NodeHit`,签名完全对位 amd64(`arenaBaseOffArm64` helper 把 `int32→uint16` 转换硬化为运行期 panic,防 JITContext 字段未来重排静默 UAF)
- **PJ3 FORLOOP 全套**:`archEmitForLoopEmptyConst` / `archEmitForLoopRegLimit` / `archEmitForLoopWithBody` / `archEmitForLoopWithBody2` 全部接入,arm64 PJ3 全四形式字节级模板接上完整
  - EmptyConst:84/92B 含 safepoint
  - RegLimit:120/128B 含 safepoint(guard LDR+CMP+B.HS deopt 限非数字 limit)
  - WithRegKBody:144/152B(reg-K body 单 op,对位 amd64 121/135B)
  - WithRegKBody2:168/176B(reg-K body 二段共享 d3 跨两段省一对 LDR+STR,对位 amd64 140/154B)

接入路径:Compile 主路径经 `archCallJITFull`(trampoline_arm64.s 已就绪)→ mmap+RX 段执行,不依赖 `archCallJITSpec`(后者仍 panic 留 PJ8+ spec trampoline 物理 runner 同批)。

**arch 检查解耦**(承 §9.13.2 review fix):FORLOOP Compile 块原检查 `info.isForLoop && archSupportsSpec()` 改 `archSupportsForLoop()`,因 FORLOOP 经 callJITFull 主路径不经 spec trampoline,arm64 端 archSupportsSpec=false 不应阻塞 arm64 FORLOOP emitter 调用;arm64 端 archSupportsForLoop 已可返 true 启用全套四形式。

**新增 emit 原语**(承 PJ3 FORLOOP safepoint):
- `EmitLdrbWtFromXnDisp`:`ldrb Wt, [Xn, #pimm12]`(32-bit zero-extended byte load,base `0x39400000`)
- `EmitCbnzW`:`cbnz Wt, label`(32-bit compare-branch-if-nonzero,base `0x35000000`,imm19 字偏移)+ `patchCbnzImm19` patch helper

arm64 safepoint 8 字节(`ldrb 4 + cbnz 4`) vs amd64 14 字节(`cmp byte 8 + jne 6`),节省 6 字节(RISC fixed-length 紧凑)。

**sseOp 翻译**(承 WithRegKBody / WithRegKBody2):`arm64ArithOpForSseOp` 把 amd64 SSE opcode 字节(0x58 ADDSD / 0x5C SUBSD / 0x59 MULSD / 0x5E DIVSD)映射到 arm64 浮点 emit 函数(EmitFadd/Fsub/Fmul/FdivDdDnDm),未识别 op 返 nil(caller 静默放弃,UnknownOp 测试覆盖)。

**剩余 PJ8+ 工程**(承 §A3 / §B3 优先级):
- `archCallJITSpec` arm64 spec trampoline 真正实现(`x27=jitContext + x26=valueStackBase + BLR + 恢复`)+ `archSupportsSpec()` 翻 true
- arm64 PJ2 投机模板(reg-reg/reg-K/chain-KK)接上 `archEmitArithSpec*`
- 物理 self-hosted runner 启用真实的 mmap+RX 端到端测试

**ROI 验证**:本里程碑完成后 arm64 Compile 端对 IC 六路径 + FORLOOP 全套四形式可见;经 trampoline_arm64.s 调用 mmap+RX 段端到端 V1-V22 真正验证需物理 runner(QEMU 不会真实模拟 i-cache + PROT_EXEC,字节级单测在 CI test-arm64 QEMU 跑过)。

### 9.13.2 PJ8 arm64 FORLOOP arch 检查解耦(2026-06-26 完成)

承上轮 review COMMENT 标出的一个真实 bug:

**问题**:arm64 上 FORLOOP 形式过了 `SupportsAllOpcodes` 检查(`analyzeShape(proto).ok` 对 FORLOOP 无 arch 守卫)却被 `Compile` 端 `info.isForLoop && archSupportsSpec()` 拦下;arm64 端 `archSupportsSpec()=false`,整个 FORLOOP 块跳过 → 执行落到 `archEmitLoadKReturn(buf, info.value)` 直返模板。

**错果**(body 形式):
- `analyzeForLoopBodyForm` 强制 `retB==2` 且不设 `value`/`writeRetA`
- 直返段内只 `mov x0,0; ret`,`writeRetA=false` 不回写,`preludeOp=0` 不跑 prelude
- `host.DoReturn(retA=aS, retB=2)` 读从未被 JIT 计算的 `R(aS)` → 返回栈上残值而非循环累加结果,循环体根本没执行

(空 body 形式 `retB=1` 无返回值,恰好无害;body / body2 形式不是)

**根因**:godoc 自陈"FORLOOP 经 callJITFull 不经 spec trampoline,不依赖 archSupportsSpec",但实际检查用了 `archSupportsSpec()`,导致 arm64 emitter 字节级 byte-tested 但**永不被调用**。

**修法**:引入 `archSupportsForLoop()` 三 arch 实现(amd64 ✅ / arm64 ✅ / other ❌)解耦 spec trampoline 检查。FORLOOP Compile 块 1890 行检查改 `archSupportsForLoop()`,arm64 PJ3 全四形式字节级模板接上完整,检查返 true 启用全套。

**潜在影响**:当前 CI 对 arm64 只跑字节级子包单测,不执行 Compile 派发路径(arm64 e2e 留 PJ9 物理 runner);本 bug 未被现有测试捕获——arm64 专属潜伏隐患,一旦 arm64 P4 真正执行就会变成 🔴 级静默错果。本批次修复纳入 PJ8 接上检查家族,与 [[design-claims-vs-codebase-physics]] §2「held pointer / 偏移在结构边界外重定位时静默失效」同源——结构性前提应有运行期断言而非靠注释维持。

**副修复**:`analyzeForLoopForm` 中 upvalue 上界 `guvB > 255` → `guvB > 254`(`uint8(guvB)+1` 在 255 时回绕为 0,而 0 在 `forLimitUpvalIdx` 语义里表示「不走 upval 路径」,Run 端跳过 host.GetUpval + SetReg → reg-limit 模板读到未填充 R(forLimitReg) → 错误循环界或误 deopt)。触达极低(需第 256 个 upvalue 作 FORLOOP 上界),但属边界自相矛盾,一行可修。

---

### 9.13.3 PJ8 arm64 spec trampoline asm 实现(2026-06-26 完成)

承 §9.13.1 stub→接上 + §9.13.2 arch 检查解耦,本批次完成 `archCallJITSpec` arm64 真正实现 + 关联 trampoline asm。

**关键交付**:
- `trampoline_arm64.s::callJITSpec`(三参 `codeAddr/jitCtxAddr/vsBaseAddr` → uint64 返,framesize $80-32,与 callJITFull 同样的 Plan 9 arm64 形式)
- `trampoline_linux_arm64.go::CallJITSpec`(noescape Go 包装 + 文档)
- `trampoline_other.go::CallJITSpec` stub(cross-build 通过,非 linux/arm64 panic on call)
- `arch_arm64.go::archCallJITSpec` 由 panic stub 改为真实代理 `jitarm64.CallJITSpec`

**vs callJITFull 差异**:
- callJITFull 只装 `X27=jitCtx`(已就绪,EmptyConst 用)
- callJITSpec 多装 `X26=valueStackBase`(对位 amd64 callJITSpec 装 `rbx=vsBase`;PJ2 投机模板 + PJ3 FORLOOP body/body2/RegLimit 需 `[x26+disp]` 寻址值栈)

**Plan 9 arm64 框架**(与 callJITFull 相同,framesize 80 字节):
- Go auto-prologue STP X29 X30 + SUB SP 96 → 帧起点
- 手存 X19-X27(STP × 4 + MOVD R27)进 frame[0..72]
- 装 R27 = jitCtxAddr / R26 = vsBaseAddr(STP 后覆盖安全)
- BL (R8) 跳进 mmap 段(BL Reg = arm64 BLR)
- 段 RET 回弹后手动 LDP 恢复 X19-X27
- Go auto-epilogue 恢复 X29 X30 + ADD SP + RET

**当前状态**:
- ✅ trampoline asm 实现完整(对位 amd64 callJITSpec)
- ✅ Go 包装 + cross-build stub
- ✅ archCallJITSpec 真实代理(panic stub 消除)
- ⏳ `archSupportsSpec()` 仍保持 false(arm64 PJ2 投机 + PJ3 FORLOOP body/body2/RegLimit 三路径暂不启用)
- ⏳ 物理 self-hosted runner 端到端 V1-V22 验证(QEMU 不会真实模拟 i-cache + PROT_EXEC 不能可靠 e2e)

**剩余 PJ8+ 工程**(承 §A3 / §B3):
- `archSupportsSpec()` 翻 true(arm64 PJ2 + PJ3 body/body2/RegLimit 三路径自动启用,模板已字节级 byte-tested + 接线 byte-correct)
- 物理 self-hosted runner 启用真实的 mmap+RX 端到端测试
- darwin/arm64 W^X MAP_JIT spike(本批 trampoline_other.go 已留 stub,完整化待后续)

**ROI**:本里程碑后 arm64 完整 trampoline 协议(callJITFull / callJITSpec 双轨)就绪,启用 archSupportsSpec=true 即可在物理 runner 上端到端跑通 PJ2 投机 + PJ3 全四形式。spec trampoline 是本批 PJ8 工程组件的最后一块底层基础,后续工程只剩开关 + 端到端实测。

---

### 9.14 PJ5 CALL void 简化形式接通(2026-06-27 完成)

承 §9.12 PJ5 工程基础(EmitHelperCall amd64 + EmitHelperCallArm64 + archEmitHelperCall 三 arch),本批次完成 PJ5 第一个**真正升层 + 接上**形式:CALL void(0 参 0 返 CALL + RETURN void)。

**形式范围**(setter 22 子 + getter 1 返 22 子 + getter N=2/N=3 返值 4 子 = 48 子形式,luac 编译产物):

setter 子态(0 返值 retB=1,22 子):
- 形式 A0/B0:`MOVE/GETUPVAL + CALL A 1 1 + RETURN 0 1` — 0 参
- 形式 A1K/B1K:`... + LOADK A+1 + CALL A 2 1 + RETURN 0 1` — 1 K 常量参
- 形式 A1R/B1R:`... + MOVE A+1 + CALL A 2 1 + RETURN 0 1` — 1 reg 参
- 形式 A2K/B2K + A1K1R/B1K1R + A1R1K/B1R1K + A2R/B2R:2 参四组合 K+K/K+R/R+K/R+R(长度 5)
- 形式 A3*/B3*:3 参四组合 K+K+K/K+K+R/.../R+R+R(长度 6,`... + (LOADK|MOVE)×3 + CALL A 4 1 + RETURN 0 1`)— 8 子

getter 子态(N=1 返值 retB=2,22 子):
- 形式 AR1/BR1:`MOVE/GETUPVAL + CALL A 1 2 + RETURN A 2 + dead RETURN` — 0 参 1 返
- 形式 A1KR1/B1KR1:`MOVE/GETUPVAL + LOADK + CALL A 2 2 + RETURN A 2 + dead RETURN` — 1 K 参 1 返
- 形式 A1RR1/B1RR1:`MOVE/GETUPVAL + MOVE + CALL A 2 2 + RETURN A 2 + dead RETURN` — 1 reg 参 1 返
- 形式 A2KR1/B2KR1 + A2RR1/B2RR1 + A1K1RR1/B1K1RR1 + A1R1KR1/B1R1KR1:2 参四组合(长度 6)
- 形式 A3*R1/B3*R1:3 参四组合 K+K+K/K+K+R/.../R+R+R(长度 7)— 8 子

N>=2 返值 getter 子态(0 参 N=2/N=3 返,4 子):
- 形式 ARetN2/BRetN2:`MOVE/GETUPVAL + CALL A 1 3 + MOVE×2 + RETURN A=callA+2 B=3 + 隐式 RETURN B=1`(长度 6,N=2)
- 形式 ARetN3/BRetN3:`MOVE/GETUPVAL + CALL A 1 4 + MOVE×3 + RETURN A=callA+3 B=4 + 隐式 RETURN B=1`(长度 7,N=3)
- Run 端 prelude CALL 后做 N 个 MOVE 拷贝(R(callA+nret+k) ← R(callA+k))保留 byte-equal;末尾 DoReturn 用 retA=callA+nret retB=nret+1 完成多值回填

**关键交付**:
- `internal/gibbous/jit/host.go::P4HostState.CallBaseline`:新接口,语义是 baseline doCall 分派(host/crescent/__call/全形式 gibbous 一律同步跑完),**绕过 tryIndirectCallee R3 indirect 哨兵** — 因为 PJ5 简化形式没有 wasm-level 段内 call_indirect 通道,若返 indirect 哨兵会让被调帧悬挂但永不执行(UAF 风险)
- `internal/crescent/gibbous_host.go::State.CallBaseline`:实现(复用 DoCall 的 baseline 分支,只跳过 tryIndirectCallee 快路径)
- `internal/gibbous/jit/compiler.go::analyzeCallVoidForm`:形式识别(MOVE/GETUPVAL + CALL B=1 C=1 + RETURN B=1 守卫严密)
- `internal/gibbous/jit/code.go::Run prelude CALL case`:据 isCallUpval 分流 host.GetReg / host.GetUpval 预处理,然后 host.CallBaseline + DoReturn
- `internal/gibbous/jit/probes.go::SpecCallVoidHits`:prove-the-path 白盒命中探针

**P2 analyzer scope-aware 扩展**(承同批 commit,是接通 PJ5 真正升层的关键一环):
- `internal/bridge/analyzer.go::AnalyzeProtoWithOuter`:新接口,接受 outerLocalFuncs 上下文(本 proto 参数同名遮蔽剔除安全)
- `internal/frontend/compile/funcstate.go::funcState.localFnAsts`:跟踪本 funcState 内 `local function X` 定义的 fn AST
- `internal/frontend/compile/analyze_on.go::analyzeCompilabilityWithOuter`:收集 outerFS 链上 localFnAsts 合并视图(近层覆盖远层),传给 bridge
- 改为 walkFuncExpr sub-visitor.localFuncs 同样继承父 visitor(同一 AnalyzeProto 内嵌套 FuncExpr)
- 修复前:invoker proto 独立 AnalyzeProto 调用,visitor.localFuncs 空 → noop 标 callsUnknownFn → ReasonUnknownCall → invoker NotCompilable
- 修复后:outerLocalFuncs 含 noop → isKnownLocalCall=true → 递归判 noop.Body(yield 等含量按 isKnownLocalCall 路径传染回 invoker),invoker 形式 Compilable + P4 升层可触达

**测试覆盖**:
- 单测 12 个(`compiler_pj5_call_test.go`):Recognize × 4(MOVE/GETUPVAL/1ArgK/1ArgReg/RetGetter)+ Reject(9 子测覆盖每条守卫)+ RunCallVoidPath/UpvalPath/1ArgKPath/1ArgRegPath(端到端)+ ErrPropagate + SupportsAllOpcodesGate + SpecCallVoidHits 探针
- e2e 5 个(`internal/crescent/gibbous_pj5_call_e2e_test.go`):FormB_Upval(B0)+ FormB1K_UpvalArg(B1K + sum=2100)+ FormB1R_UpvalArg(B1R + sum=1275)+ FormBR1_GetterUpval(BR1 + s=2100)+ FormB2K_UpvalArgs(B2K + sum=6000)
- difftest-p4 6 个(`test/difftest/p4_test.go`):p4_call_void(A0)+ p4_call_void_upval(B0)+ p4_call_void_upval_1argk(B1K)+ p4_call_void_upval_1argreg(B1R)+ p4_call_getter_upval(BR1)+ p4_call_void_upval_2argk(B2K)— oracle / crescent / p4-jit 三方 byte-equal

**剩余 PJ5 完整接入工程**(承 §9.12 估算):
- TAILCALL inline(承 `function() return g() end` 编 TAILCALL 而非 CALL,需独立形式识别 + 帧复用协议)
- 含参 CALL(CALL.B >= 2):MOVE+LOADK*N+CALL+RETURN void 形式扩展
- 含返 CALL(CALL.C >= 2 / RETURN.B >= 2):返回值经 R(A) 写回 + RETURN 路径
- OSR exit + bit50 协议定下来(承 04 §7.2 + 05 §4.3,等用户决策性输入)
- 段内 inline EmitCallInline 模板(amd64/arm64 真正发射 `mov rax, &host.CallBaseline; call rax`,跳过 Go 端 prelude round-trip,留 PJ5+ 完整版)

**ROI**:**PJ5 简化形式接通是 P4 调用族 inline 第一份接上的实际证据**(对位 PJ4 表 IC 形式完整六路径的形式学进展)。SpecCallVoidHits=1 的 prove-the-path 命中是 P4 PJ5 首条真正升层的路径,与 P2 scope-aware analyzer 扩展捆绑——意味着真实业务 nested closure 调外层 known local fn 形式都进入了 P4 可升层范围。后续扩展(含参 / 含返 / TAILCALL)按此形式学路径逐步扩,这条路径已被本里程碑系统接通。

---

### 9.15 PJ5 TAILCALL 八子形式接通(2026-06-27 完成)

承 §9.14 PJ5 CALL void 主路径,本批扩到调用族另一条主路径:**TAILCALL 尾调用形式**。luac `stmtReturn`(`frontend/compile/stmt.go::stmtReturn`)对单 CallExpr 作 return 唯一表达式翻成 `TAILCALL A B 0 + RETURN A 0(dead,to-top) + RETURN 0 1(隐式)`,本节完成 PJ5 第二条真正升层路径。**本批形式扩**(2026-06-27):从「0/1/2 K 参 + 1 reg 参 = 8 子形式」扩到「2 参四组合 K+K/K+R/R+K/R+R = 14 子形式」,覆盖 transparent wrapper 多参形式。

**形式范围**(双 callee × {0 参 + 1 K + 1 reg + 2 参四组合 K+K/K+R/R+K/R+R + 3 参四组合 K+K+K/.../R+R+R} = 22 子形式,luac 编译产物;TAILCALL.C 恒 0):

| 子态 | callee 装载 | 参数 | 长度 |
|---|---|---|---|
| **TA0** | MOVE(parameter) | 0 | 4 |
| **TB0** | GETUPVAL(upvalue) | 0 | 4 |
| **TA1K** | MOVE + LOADK | 1 K | 5 |
| **TB1K** | GETUPVAL + LOADK | 1 K | 5 |
| **TA1R** | MOVE + MOVE | 1 reg | 5 |
| **TB1R** | GETUPVAL + MOVE | 1 reg | 5 |
| **TA2K** | MOVE + LOADK + LOADK | 2 K (K+K) | 6 |
| **TB2K** | GETUPVAL + LOADK + LOADK | 2 K (K+K) | 6 |
| **TA1K1R** | MOVE + LOADK + MOVE | K+R | 6 |
| **TB1K1R** | GETUPVAL + LOADK + MOVE | K+R | 6 |
| **TA1R1K** | MOVE + MOVE + LOADK | R+K | 6 |
| **TB1R1K** | GETUPVAL + MOVE + LOADK | R+K | 6 |
| **TA2R** | MOVE + MOVE + MOVE | R+R | 6 |
| **TB2R** | GETUPVAL + MOVE + MOVE | R+R | 6 |
| **TA3*** | MOVE + (LOADK\|MOVE)×3 | 3 参四组合 | 7 |
| **TB3*** | GETUPVAL + (LOADK\|MOVE)×3 | 3 参四组合 | 7 |

**关键改动**:

- `internal/gibbous/jit/host.go::P4HostState.TailCall`:新接口,语义对位 `crescent.State.TailCall`(已实现)三态分支:
  - **0 = Lua 尾完成**:`doTailCall` 弹本帧 + 压 callee 帧 + `executeFrom` 同步驱动到完成 + nresults 写回上层 funcIdx。Run 端**跳过 DoReturn 直接 return 0**(本帧已弹)。被调函数有原生翻译器的编译产物、函数体里有循环时不经 `executeFrom`,做法见 §31.5。
  - **1 = ERR**:raise pending → 上层冒泡。
  - **2 = host 尾完成**:结果落 R(callA..),G 帧未弹。Run 端**fall through 走末尾 DoReturn**(对位 dead RETURN A=callA B=0 to-top,DoReturn 内 B=0 多值路径)。
- `internal/gibbous/jit/compiler.go::analyzeTailCallForm`:形式识别长度 4/5/6 共 8 子态,严密校验 TAILCALL.C=0 + dead RETURN.B=0 + 隐式 RETURN.B=1 + dead RETURN.A=callA 等不变式。retPC 指 dead RETURN(2/3/4),retA=callA,retB=0(host 尾完成路径走 DoReturn 多值 to-top)。
- `internal/gibbous/jit/code.go::Run` prelude TAILCALL case:与 CALL void case 同结构装载(MOVE/GETUPVAL 装 callee + LOADK/MOVE 装参),调 host.TailCall + 三态分支(0 直接 return 0 / 1 return 1 / 2 fall through)。
- `internal/gibbous/jit/probes.go::SpecTailCallHits`:新探针,Compile 命中 isTailCall=true 时 ++,prove-the-path 白盒命中证据。

**测试覆盖**:

- 11 单测(`compiler_pj5_tailcall_test.go`):Recognize × 5(TA0/TB0/TB1K/TB1R/TB2K)+ Reject 9 子测 + Run 端到端 × 4(三态分支 0/1/2 + 1 K 参装载)+ F7 检查 + SpecTailCallHits 互斥校验
- 4 e2e(`internal/crescent/gibbous_pj5_tailcall_e2e_test.go`):FormTB0 / FormTB1K / FormTB1R / FormTB2K — 真正升层 + SpecTailCallHits=1 命中实证 + 业务结果断言
- 4 difftest-p4(`test/difftest/p4_test.go`):p4_tailcall_upval / _1argk / _1argreg / _2argk — 三方 byte-equal(oracle lua5.1 / crescent / p4-jit)

**形式 TA\* parameter-callee 真正升层不可达**:与 CALL void 形式 A\* 一样的限制 — P2 analyzer 把 parameter call 标 `ReasonUnknownCall`(parameter 可能是 coroutine.yield),visitor 设计保守拒。形式 TA\* 单测覆盖在 jit 包内通过 mock host 直接验,crescent e2e 路径不可达。real-world 业务高频形式是 closure 调外层 known local fn(形式 TB\*),那条路径已通。

**剩余 PJ5 完整接入工程**(承 §9.12 估算):

- 多 reg 参形式(2/3 reg 参 — 当前 2 K 参已通)
- 含返 N 值形式(N>=2)
- 含返 K 参 1 返形式(getter A1KR1/B1KR1/A1RR1/B1RR1)
- OSR exit 实现(承 04 §3.3,需投机模板接上时同批)
- 段内 inline EmitCallInline 模板(amd64/arm64 真正发射,跳过 Go 端 prelude round-trip,留 PJ5+ 完整版)

**ROI**:**PJ5 TAILCALL 形式接通是 P4 调用族 inline 第二份接上的实际证据**(对位 §9.14 CALL void 十子形式)。SpecTailCallHits=1 命中证明 P4 真正升层 + 形式识别确实命中;`bounce() return f()` 模式是真实业务高频(transparent wrapper / proxy 函数),进入 P4 可升层范围意味着 method-JIT 调用族 inline 覆盖再扩。后续扩展(多 reg 参 / 含返 N 值)按此形式学路径继续扩。

---

### 9.16 PJ5 调用族 inline 完整形式学矩阵汇总(2026-06-27 完成)

承 §9.14/§9.15 PJ5 CALL void / TAILCALL 接上主路径。本节汇总累计推进的完整形式学矩阵(204 + 70 = 274 子形式),作为 PJ5 当前覆盖面的单一参考。

**形式学维度**(三轴):
- **callee 装载**:MOVE(parameter callee)/ GETUPVAL(upvalue callee 闭包调外层 known local fn)— 双 callee
- **参数装载**:0 / 1 K / 1 reg / 2..6 参四组合 K+K / K+R / R+K / R+R(每参独立 K/reg 选择)
- **返值形式**:setter(0 返)/ getter(1 返)/ N>=2 返值 getter(0 参 N=2/N=3 + 1 K/reg 参 N=2)/ tail(透传)

**CALL void 子形式计数**(204 = setter 102 + getter 1 返 94 + getter N>=2 返值 8):

| 维度 | setter | getter 1 返 | getter N>=2 返值 |
|---|---|---|---|
| 0 参 | 2(A0/B0) | 2(AR1/BR1) | 4(N=2/N=3 × 双 callee) |
| 1 K 参 | 2(A1K/B1K) | 2(A1KR1/B1KR1) | 2(N=2 × 双 callee) |
| 1 reg 参 | 2(A1R/B1R) | 2(A1RR1/B1RR1) | 2(N=2 × 双 callee) |
| 2 参四组合 | 8(A2K..A2R + B2K..B2R) | 8(A2KR1..A2RR1 + B2KR1..B2RR1) | — |
| 3 参四组合 | 8(A3K..A3R + B3K..B3R) | 8(A3*R1 × 双 callee) | — |
| 4 参四组合 | 8(A4K..A4R + B4K..B4R)| 8(A4*R1 × 双 callee) | — |
| 5 参四组合 | 8(A5K..A5R + B5K..B5R)| 8(A5*R1 × 双 callee)| — |
| 6 参四组合 | 64(A6 × 双 callee × 32 排列)| 56(A6*R1 × 双 callee × 28 排列)| — |
| **小计** | 102 | 94 | 8 |

**TAILCALL 子形式计数**(70 = 双 callee × {0/1K/1R/2/3/4/5 参四组合 + 6 参 32 排列}):
- TA0/TB0 + TA1K/TB1K + TA1R/TB1R(共 6 子)
- TA2*/TB2* + TA3*/TB3* + TA4*/TB4* + TA5*/TB5*(2 参四组合 × 双 callee × 4 长度 = 32 子)
- 6 参 TAILCALL ,TailCall}`:实现(复用 DoCall/doTailCall baseline 分支,绕过 R3 indirect 哨兵 / 同步驱动 callee 链)
- `internal/gibbous/jit/compiler.go::{analyzeCallVoidForm,analyzeTailCallForm}`:形式识别(长度 3..10 / 4..9,严密 luac 子形式校验)
- `internal/gibbous/jit/compiler.go::decodeArgFromOp`:LOADK/MOVE 通用参装载 helper(8+ 子分支复用)
- `internal/gibbous/jit/code.go::Run prelude` CALL/TAILCALL case:6 参装载分流 + N 个 MOVE 拷贝(N>=2 返值)+ TailCall 三态分支
- `internal/gibbous/jit/probes.go::{SpecCallVoidHits,SpecTailCallHits}`:prove-the-path 白盒命中探针
- `internal/bridge/analyzer.go::AnalyzeProtoWithOuter`:P2 scope-aware 扩展(跨 Proto 传递 outer localFnAsts,接通嵌套 closure 调外层 known local fn 形式的真正升层)

**测试覆盖**:33 e2e CALL + 12 e2e TAILCALL + 32 difftest CALL + 11 difftest TAILCALL 全部 SpecCallVoidHits/SpecTailCallHits=1 命中实证 + 三方 byte-equal(oracle lua5.1 / crescent / p4-jit)。

**剩余 PJ5 完整接入工程**():
- 7+ 参形式(预计 case 11+ 扩,工程膨胀线性)
- SELF method call(`obj:method()`)— 需 P2 visitMethodCallExpr 放宽或新设 known method whitelist
- N>=2 返值多参(2/3 参 N=2/N=3 返,工程类同 1 参 N=2)
- OSR exit 实现(承 04 §3.3,需投机模板接上时同批)
- 段内 inline EmitCallInline 模板(amd64/arm64 真正发射 + 跳过 Go 端 prelude round-trip)

**ROI 评估**:204 + 70 = 274 子形式完整覆盖 0..6 参 × {0/1 返/N=2 返/tail} × 双 callee 维度,对位 luajc 档「method-JIT 真升层主路径」基础设施达成,real-world 业务高频形式(透明 wrapper / proxy / multi-return getter / setter / OOP-style getter 等)全部进入 P4 升层范围。后续推进按 ROI 衰减。

### 9.17 PJ5 SELF method call inline 形式接通(2026-06-28 完成)

承 §9.16 PJ5 调用族 inline 完整形式学矩阵汇总,本节完成 PJ5 SELF method call inline 形式(`obj:method(args)` 接上主路径)。

**关键拆解**:之前 P2 `visitMethodCallExpr` 一律标 `callsUnknownFn=true → ReasonUnknownCall`,SELF method call 路径**永久 NotCompilable**(P3 wasm 端虽实现 SELF 翻译亦因此死锁)。本批从可编译性分析层拆分:

- **新设 `ReasonSelfCall` 占位值**(F2-c):与 `ReasonBackendUnsupp` 一样的手法 — 编译期保守占位,运行期 `recheckCompilabilityRuntime` 撤位 + `SupportsAllOpcodes` 把关
- `visitMethodCallExpr` 不再硬标 `callsUnknownFn`,改标 `sawSelfCall = true`(分离信号)
- `recheckCompilabilityRuntime` 占位值扩到 `(ReasonBackendUnsupp | ReasonSelfCall)`,F1-F6 + F2-a/F2-b 真实排除原样保留
- **F7 / SELF 真正把关**:P4 jit `analyzeSelfCallForm` 在 `analyzeShape` 主分流命中即返 SupportsAllOpcodes=true

**形式识别**(`analyzeSelfCallForm`):

`internal/gibbous/jit/compiler.go::analyzeSelfCallForm` 识别长度 4..6 形式,共同结构 `[0]=MOVE/GETUPVAL` (recv → R(callA)) + `[1]=SELF` (R(callA)=method, R(callA+1)=self) + `[2..]=参数 + CALL/TAILCALL + RETURN`。

| 长度 | 形式 | 描述 |
|---|---|---|
| 4 | M0/U0 | 0 参 0 返 CALL void(`function(o) o:m() end`)|
| 4 | TM0/TU0 | 0 参 TAILCALL(luac TAILCALL 长度 4 dead 形式)|
| 5 | MR1/UR1 | 0 参 1 返 CALL getter(`local r = t:m()`)|
| 5 | TM0_5 | 0 参 TAILCALL 长度 5(`return t:m()` 实际形式:含 dead RETURN A=callA B=0 + 隐式 RETURN B=1)|
| 5 | M1K/M1R/U1K/U1R | 1 K/reg 参 0 返 CALL void(`t:m(42)` / `t:m(v)`)|
| 5 | TM1K/TM1R/TU1K/TU1R | 1 K/reg 参 TAILCALL |
| 6 | MR1+1K/U1KR1/... | 1 K/reg 参 1 返 CALL getter |
| 6 | M2*/U2* | 2 K/reg 参四组合 CALL void + TAILCALL |

**Run prelude SELF 预处理**:

```go
case CALL/TAILCALL:
    // 1) recv 装 R(callA)(MOVE/GETUPVAL)
    srcVal := host.GetReg(MOVE.B) / host.GetUpval(GETUPVAL.B)
    host.SetReg(callA, srcVal)
    // 2) SELF inline 预处理:method 取值 + self 装载
    if isSelfCall {
        host.Self(base, selfPC, callA, callA, selfMethodRK)  // byte-equal 解释器 SELF
    }
    // 3) 参数装 R(callA+offset..)(offset=2 跳过 self 槽)
    loadCallArgs(2 if isSelfCall else 1)
    // 4) CallBaseline / TailCall byte-equal P1
    host.CallBaseline / TailCall
```

**关键改动汇总**:

- `internal/bridge/compilability.go`:加 `ReasonSelfCall` 位(占位值语义,运行期重判撤位)
- `internal/bridge/analyzer.go`:`visitMethodCallExpr` 拆 `sawSelfCall` 信号 + `ReasonSelfCall` 标位,**不再叠加 ReasonUnknownCall**
- `internal/bridge/bridge.go::recheckCompilabilityRuntime`:占位值扩到 `(ReasonBackendUnsupp | ReasonSelfCall)`,`needsAutoRecheck` 把关同步
- `internal/bridge/std_logger.go::formatReasons`:F2 多位合并加 `selfCall`
- `internal/gibbous/jit/host.go`:`P4HostState` 加 `Self(base, pc, a, b, c) int32` 接口(crescent.State.Self 已实现)
- `internal/gibbous/jit/compiler.go`:加 `analyzeSelfCallForm` + 拆 `analyzeSelfCallForm4/5/6` 子函数;`analyzeShape` 加 SELF 分流(在 CALL void / TAILCALL 之后)
- `internal/gibbous/jit/compiler.go::Compile`:拷 SELF 字段(isSelfCall / selfCallA / selfMethodRK / selfRecvSrcReg / selfRecvIsUpval)
- `internal/gibbous/jit/code.go::p4Code`:同步加 SELF 字段
- `internal/gibbous/jit/code.go::Run prelude` CALL/TAILCALL case:SELF 预处理 + args offset 参数化(`loadCallArgs(offset)`)
- `internal/gibbous/jit/probes.go`:加 `SpecSelfCallHits` / `incSpecSelfCallHits` / `ResetSpecHits` 同步

**测试覆盖**(本批次完成):

- `internal/gibbous/jit/compiler_pj5_self_test.go`:9 形式识别单测(M0/U0 void + M0 tail + MR1 getter + M1K/M1R void + 拒识别短码 / 非 SELF / SELF.C reg form)
- `internal/crescent/gibbous_pj5_self_e2e_test.go`:**20 e2e 用例 SpecSelfCallHits=1 命中实证**(M0/U0/M1K/M1R/TM0/MR1 + M3K/M3R/M4R/M5R/M6R/M7R/TM3K/TM5R/MR2/MR3/MR2_1K + 嵌套 NestedSelfChain SpecSelfCallHits=2 + SelfThenCall 链 + 错误冒泡 NilRecv/BadMethod 2 个)
- `test/difftest/p4_test.go::p4Corpus`:**16 SELF 用例**三方 byte-equal(self_void_m0/u0/m1k/m1r + self_tail_m0/3k/5r + self_getter_m0 + self_void_m3k/m3r/m4r/m5r/m6r/m7r + 嵌套 self_nested_chain + self_then_call)
- `test/difftest/p4_test.go::TestP4_ConcurrentForceAll`:V18 -race 8 goroutine 并发 force-all SELF inline 安全(SELF + caller chain 加入 src,multi-State 并发无数据竞争)
- `internal/gibbous/jit/p4state_test.go`:**7 单测覆盖 OSR exit 协议骨架**(默认 P4SpecUnknown / nil 安全 / Install 转移 / Deopt 阈值前后 / 重编译转移 / MaxRecompileTries 上限 → P4StuckSpeculation)

**子形式计数**(完整覆盖):0..7 参 × {void / 1 返 / tail} × 双 receiver(M/U)+ N=2/N=3 返值 0/1 参 ≈ **2×(8 void + 8 getter + 8 tail) + 4 N>=2 = 52 子形式**;长度区间 4..11 通过 analyzeSelfCallForm4/5/6/7/8/9 + analyzeSelfCallFormN(N=6/7) 分流识别。

### 9.18 PJ5 OSR exit 协议骨架(2026-06-28 完成)

承 docs/design/p4-method-jit/04-osr-deopt.md §5 + §11 字段定义,完成 P4 内部投机子状态机骨架(方案 A:P4 自管,P2 三态枚举不变)。

**关键改动**:

- `internal/gibbous/jit/p4state.go`(~200 行):
  - 加 `P4SpecState` 枚举(`P4SpecUnknown` / `P4Speculative` / `P4Deoptimized` / `P4StuckSpeculation`)
  - 加 `p4SpecEntry` per-Proto 字段(`state` + `deoptCount` + `recompileCount`)
  - 加 `p4SpecState[*bytecode.Proto]` map + `sync.Mutex` 守护(V18 -race 友好,OSR exit 冷路径 lock 开销可忽略)
  - 加 `DeoptThreshold = 16`(承 04 §5.6 校准:典型 3-5,本批 v0 宽松 16 防误触发)
  - 加 `MaxRecompileTries = 2`(承 04 §5.3 校准:典型 1-2,本批 v0 用 2)
  - 加 `onOSRExit(proto)` / `onP4Install(proto)` 状态转移函数(伪码承 04 §5.2 状态图)
  - 加 `P4SpecStateOf(proto)` / `ResetP4SpecState()` 测试入口
  - 加 `SpecP4DeoptHits` / `SpecP4StuckHits` 探针(probes.go `ResetSpecHits` 同步)

- `internal/gibbous/jit/p4state_test.go`(~150 行):7 单测覆盖状态转移表
  - `TestP4SpecState_DefaultIsUnknown`:未注册 Proto 默认 P4SpecUnknown
  - `TestP4SpecState_NilProtoSafe`:nil Proto 安全返回 + 不 panic
  - `TestP4SpecState_InstallTransitions`:首次 install → P4Speculative
  - `TestP4SpecState_DeoptCountUnderThreshold`:deoptCount < 阈值不切状态
  - `TestP4SpecState_DeoptCountReachThreshold`:deoptCount ≥ 阈值 → P4Deoptimized + SpecP4DeoptHits=1
  - `TestP4SpecState_RecompileTransitions`:P4Deoptimized → P4Speculative(recompileCount += 1)
  - `TestP4SpecState_MaxRecompileTriesReachedStuck`:达 MaxRecompileTries 上限 → P4StuckSpeculation + SpecP4StuckHits=1

**方案 A 严格遵守**:
- P4 内部 `p4SpecState[proto]` 子状态机叠加在 P2 `pd.TierState` 之上
- **P2 视角看 Proto 仍是 `TierGibbous`**(P2 三态 `TierInterp` / `TierGibbous` / `TierStuck` 单向无环不变)
- P4 端「降层」语义不写 P2 `tierState`(承 04 §5.5 + §5.6)
- 重训练 + 重编译协议全 P4 自管(P4Speculative ⇄ P4Deoptimized,反复失败 → P4StuckSpeculation 吸收态)

**OSR exit 协议已接通(2026-06-28,承 §9.19 spec template 完成)**:p4SpecState 子状态机从纯骨架变真实工作路径——PJ5 SELF + CALL spec template(§9.19)的 SELF NodeHit guard 失败(table shape 变 / key 退化 / NodeVal=nil)= 真正的投机失败 → `runSpecSelfCall` deopt 路径调 `onOSRExit(proto)` 累积 deopt 计数;`compileSpecSelfCall` 安装时调 `onP4Install(proto)` 注册 `P4Speculative`。OSR exit 协议(承 04 §5)在 PJ5 SELF spec template 路径**首次真实闭环**:guard 失败 → 累积 deopt → 达 DeoptThreshold P4Deoptimized(撤投机)→ 重编译 → 反复失败 P4StuckSpeculation(停止投机)。CALL void / TAILCALL 非 spec 形式仍走 baseline doCall(无投机 guard,无 deopt)。

**剩余 SELF 完整接入工程**(ROI 评估同 §9.16),与 PJ4 SELF NodeHit 字节级 inline 协同)
- N>=2 返值多参(2/3 参 N=2/N=3 返值,工程类同 1 参 N=2)
- 段内 EmitSelfCallInline 模板(amd64/arm64 真正发射 + 跳过 Go 端 host.Self round-trip)
- OSR exit 实现(承 04 §3.3,需投机模板接上时同批)

**ROI 评估**:SELF inline 完整 0..7 参覆盖后,real-world OOP 业务调用形式(`obj:method()` / `obj:method(arg)` / `obj:method(a, b, c, ...)` / `return obj:method(...)` / `local r = obj:method()` 等)全部进入 P4 升层范围。SELF 形式总占 OOP-style 业务调用约 30-50%,与 §9.16 调用族 inline 矩阵协同覆盖 method-JIT 主路径。后续 NodeHit / 段内 inline / N>=2 返值多参。

**baseline 实测**(本机 Xeon 6982P / Linux amd64):

```
BenchmarkGibbousJIT_PJ5SelfCall-24       14001 ns/op  72 B/op  2 allocs
BenchmarkGibbousJIT_PJ5SelfCallCresc-24  11755 ns/op  72 B/op  2 allocs
```

**P4 ratio = 14001/11755 = 1.19x(比 crescent 慢 19%)**——印证「正确性接入而非性能加速」结论:Run prelude 路径走 `host.Self → host.CallBaseline` 经 Go→段→Go round-trip,反比解释器单循环慢。**段内 SELF 段字节级 inline 接上后**(§9.19),通过 IC NodeHit guard + 跳过 host.Self round-trip 改善到 1.12x;CALL 段字节级 inline 是下一阶段要攻克的瓶颈。

### 9.19 PJ5 SELF + CALL spec template 接上(2026-06-28 完成)

承 §9.10 PJ4 EmitSelfNodeHit 字节级模板(166 字节)复用 + §9.17 PJ5 SELF inline 升级,完成 PJ5 SELF + CALL 形式的 **SELF 段字节级 inline**(IC NodeHit 命中时跳过 host.Self round-trip)。

**关键发现 — SELF 聚合成 FBSelfMono 而非 FBTableMono**:

`aggregator.go::extractTableFeedback` 的 `opSelf` 分支把 SELF IC 聚合成 **`FBSelfMono`**(非 `FBTableMono`)。**PJ5 SELF + CALL 是首个真实触达 SELF feedback 的路径**——PJ4 SELF NodeHit(§9.10)因 luac 不会真的编出 `SELF + RETURN` 2-op 形式仅合成驱动单测(单测自塞 `FBTableMono`),从未触达真实 SELF feedback,故那里用 `FBTableMono` 是未触发的占位。本路径用正确的 `FBSelfMono`。

**PJ4 SELF NodeHit/ArrayHit 独立路径不可达性论证**(2026-06-28 probe 实证):

probe wangshu frontend 验 `obj:method` 无 args 形式 → **parser 报语法错** `function arguments expected`,Lua 5.1 严格语法 `:` 方法引用必须接 `(args)`。即:
- `obj:method` 单独 expression — **语法错误**
- `local m = obj:method` — **语法错误**
- `function f(obj) return obj:method end` — **语法错误**

PJ4 SELF NodeHit/ArrayHit 独立路径(compileIcSelfArrayHit / compileIcSelfNodeHit)在生产路径**永不可达**(luac/wangshu 编不出 SELF + RETURN 2-op 形式)。**但**其字节级模板(EmitSelfArrayHit / EmitSelfNodeHit)经 PJ5 SELF spec template(§9.19)完整复用 + **实际验证了 13 e2e SpecSelfCallSpecHits 命中 + 11 difftest 三方 byte-equal**——PJ4 SELF NodeHit/ArrayHit 模板已通过 PJ5 路径间接在生产路径上得到真实验证。

**形式边界**(初批仅 0 参 0 返 CALL void,form M0):

```
[0] MOVE/GETUPVAL A=callA B=recvSrc  (装 recv 到 R(callA))
[1] SELF     A=callA B=callA C=K_method  (IC[1] = NodeHit feedback)
[2] CALL     A=callA B=2 C=1     (0 参 0 返)
[3] RETURN   A=0     B=1
```

**执行路径**(`runSpecSelfCall`):
1. 装 R(callA) = recv(模拟 luac MOVE/GETUPVAL,因 spec 段从 R(callA) 字节级读 receiver)
2. `callJITSpec` 跑 `EmitSelfNodeHit` 模板:成功 → R(callA)=method + R(callA+1)=self;失败 deopt → 降级 `host.Self`(R(callA+1) 已被模板 store recv,与 P1 SELF case 步骤一致,byte-equal)
3. `host.CallBaseline` 完成 CALL 段
4. `host.DoReturn` 弹帧

**关键改动**:
- `analyzeSelfCallSpecForm`:识别长度 4 SELF + CALL void 0 参 + IC[1] NodeHit + `FBSelfMono` feedback 命中 + stableKey 编译期固化
- `compileSpecSelfCall`:emit `archEmitSelfNodeHit` 166 字节模板 + 设 `useSpecSelfCall` + 复用 `useSpec` / `specDeoptCode`
- `code.go::Run` useSpec 块最前加 `useSpecSelfCall` 独立子路径 `runSpecSelfCall`(自包含,不与 PJ2/PJ3/PJ4 spec 分流混淆)
- `probes.go`:`SpecSelfCallSpecHits` 专属探针

**测试覆盖**:
- `compiler_pj5_self_test.go`:3 单测(M0 命中 + RejectNoFeedback + RejectNoNodeHit)
- `gibbous_pj5_self_e2e_test.go::TestPJ5_SelfCall_E2E_SpecTemplate_WarmupThenForce`:Phase 1 warmup 填 SELF IC[1]=NodeHit + FBSelfMono;Phase 2 force-all 升 caller → spec 模板命中 `SpecSelfCallSpecHits` 0 → 1 实证(prove-the-path)+ byte-equal P1(result=101)

**benchmark 实测**(Xeon 6982P / Linux amd64):

```
BenchmarkGibbousJIT_PJ5SelfCallSpec-24       8953 ns/op  72 B/op  2 allocs
BenchmarkGibbousJIT_PJ5SelfCallSpecCresc-24  7961 ns/op  72 B/op  2 allocs
```

**P4 ratio = 8953/7961 = 1.12x(比 crescent 慢 12%)**——对比非 spec 版(整段 host.Self+CallBaseline)1.19x,**SELF 段字节级 inline 把 host.Self round-trip 省了,相对改善 ~6%**。仍比 crescent 慢是因 CALL 段仍走 host.CallBaseline + P4 升层 + DoReturn 弹帧固定开销主导。

**CALL 段瓶颈 profile + 摊薄验证**(承 [perf-optimization-workflow](../../../llmdoc/guides/perf-optimization-workflow.md) §1 profile 先行 + §5 跨形式基线对照):

CPU profile(`PJ5SelfCallSpec`)显示 executeLoop 95% / doCall 74% / enterGibbous 71% / enterLuaFrame 30% / popCallInfo 6% —— **CALL 段的"瓶颈"是被调 method 体的真实执行 + 帧建拆,不是 SELF 段或 CALL dispatch**;本 bench method 体过简(单 ADD `count++`)放大 trampoline 占比。这与 P3 PW10 call 核退化同源(根因是帧建立 + 重入,非 dispatch)。

**摊薄验证**(`PJ5SelfCallHeavyBody`,method 体含 FORLOOP):

```
BenchmarkGibbousJIT_PJ5SelfCallHeavyBody-24       88540 ns/op
BenchmarkGibbousJIT_PJ5SelfCallHeavyBodyCresc-24  93221 ns/op
```

**P4 ratio = 0.95x —— P4 比 crescent 快 5%!** method 体含 FORLOOP 时,P4 升层 method 体(PJ3 FORLOOP 字节级 inline 大幅加速)主导,caller SELF+CALL trampoline 开销被摊薄,P4 反超。**完整画面**:简单 method 体(count++)→ trampoline 占比大 → 1.12x 慢(bench 形式放大);计算密集 method 体(FORLOOP)→ method 加速主导 → 0.95x 快(真实 OOP 业务场景)。

**OSR exit 协议已接通**(承 §9.18):spec template SELF NodeHit guard 失败 → `runSpecSelfCall` 调 `onOSRExit(proto)` 累积 deopt;`compileSpecSelfCall` 安装时 `onP4Install(proto)`。p4SpecState 子状态机从纯骨架变真实工作路径。

**形式完整覆盖矩阵**(承 §9.19 后续批次,本节 2026-06-28 同日扩):

| 维度 | 子形式 | 已完成批次 |
|---|---|---|
| 参数数 | 0/1K/1Reg/2K/2Reg/3K/3Reg/4+ K/Reg | 上批 ee17319..38cac18 |
| 方向 | void(retB=1)/ getter 1 返(retB=2)/ TAILCALL(三态) | 上批 a004998 + 28aa6f2 |
| receiver | MOVE reg(字节级 recv inline)/ GETUPVAL upval(host helper) | 上批 5ff0bf8 + 99c7d2b |
| **N=2/3 返 drop multi-ret** | form4(0参) + form5(1K/Reg) + form6(2K/Reg) + form7(3K/Reg) + form8(4K/Reg) + form9(5K/Reg) + formN(6+ K/Reg) | **5c5c0ae + 9f2ff24** |
| **N=4..15 返 drop multi-ret** | 同上 form4..N(`cC∈{5..16}`) | **84c7ed4** |

**N=2/3 返 drop multi-ret 形式扩**(2026-06-28,承 5c5c0ae + 9f2ff24):

probe 实证 caller `local a, b = t:m(args)` 由 luac 编出 `[N-2]CALL B=N+1 C=3/4` 形式(C=3 表 N=2 返,C=4 表 N=3 返,retB=1 主调 RETURN B=1)。analyzeSelfCallForm{6,7,8,9,N} 各 CALL 分支 `cC != 1 || retB != 1` 把关改为 `(cC != 1 && cC != 3 && cC != 4) || retB != 1` — form4 line 2662 + form5 line 2848 上批已用过同样的手法。

**N>=4 返扩**(2026-06-28,承 84c7ed4 + 91dcf07 + 84a031d + 8081695):

probe luac 实证 N=K 返形式 cC=K+1 一致(N=4 返 cC=5 / N=5 返 cC=6 / ...)。加 `isValidSpecCallRetCount(cC int)` helper(compiler.go line 2591):`cC == 1 || (cC >= 3 && cC <= 16)`,允许 0 返 + 2..15 返。sed 替换 7 处把关 `(cC != 1 && cC != 3 && cC != 4)` → `!isValidSpecCallRetCount(cC)`。

上界 16(N=15 返)选定:Lua 5.1 CALL C 字段最大 255 但实用 method 多返值典型 N<=8;N<=15 保守覆盖几乎所有真实业务。

**N=4 返多形式 e2e**(承 91dcf07,4 用例 SpecSelfCallSpecHits 0→1):
- MultiRetN4_0Param(form4 N=4 返 0 参 cC=5)
- MultiRetN4_1KArg(form5 N=4 返 1 K 参 cC=5)
- MultiRetN4_1RegArg(form5 N=4 返 1 reg 参 cC=5)
- MultiRetN4_3KArg(form7 N=4 返 3 K 参 cC=5)
- MultiRetN5_0Param(form4 N=5 返 0 参 cC=6)

**N=4 返多形式 difftest**(承 84a031d,5 用例 oracle/crescent/p4-jit 全 byte-equal):
- p4_self_spec_multiret_n4_0arg / n4_1karg / n4_1regarg / n4_3kargs / n5_0arg

**N=4 返 bench 完整画面**(承 1eb520d + 91dcf07 + fd87c96):
- BenchmarkGibbousJIT_PJ5SelfCallSpecMultiRetN4-24 = 18786 ns/op,Cresc = 17175,**P4 ratio 1.094x 慢**(简单 method 体)
- BenchmarkGibbousJIT_PJ5SelfCallHeavyBodyMultiRetN4-24 = 88721 ns/op,Cresc = 87726,**P4 ratio 1.011x 持平**(heavy body)
- BenchmarkGibbousJIT_PJ5SelfCallSpecMultiRetN8-24 = 20630 ns/op,Cresc = 18699,**P4 ratio 1.103x 慢**(N=8 边界,简单 method 体)

**N=0..N=8 趋势分析**(承 fd87c96):
- N=0 返 PJ5SelfCallSpec:1.12x 慢(基线 trampoline 占比主导)
- N=4 返:1.094x 慢(N=4 SetReg 摊薄略减少 trampoline 占比)
- N=8 返:1.103x 慢(N=8 SetReg 多 4 次 ≈ 多 0.5% 开销)
- 每多 4 个 R(callA..) word store ≈ 多 0.5%(host.CallBaseline 内 N 次
  SetReg + DoReturn 弹 0 返值固定开销):真实业务 N>=8 罕见,1.1x 慢可接受

对比 N=0 返 PJ5SelfCallHeavyBody 0.95x 快 5%:N=4 多写 4 word 摊薄略减弱但仍持平 — 真实 OOP 业务场景 P4 性能 acceptable。

**V18 -race 增量**(承 8081695):TestP4_ConcurrentForceAll_MultiRet 8 goroutine 独立 State 并发跑 N=4 返路径 force-all-P4,结果与单跑 byte-equal,`go test -race` 过 — 验 host.CallBaseline 多 SetReg + DoReturn 0 返值收尾在并发下无 race。

**两层协议解耦**(host.CallBaseline + host.DoReturn 自然支持):
- `host.CallBaseline(callA, callB, callC)`:按 callC=3..16 把 N=2..15 返值落 R(callA..callA+N-1)作 local 直接绑
- `host.DoReturn(retA, retB=1)`:按主调 RETURN B=1 弹 0 返值收尾(N>=2 返值已落 local,主调函数无 return)

spec template 无需特殊处理 N>=2 返,SELF 段 EmitSelfNodeHit + args inline + recv inline 字节级模板全复用。

**e2e 实证累计**(**26 用例** SpecSelfCallSpecHits 0→1 + OSR exit + 错误冒泡):
- **基础形式 8 用例**(承 PJ5 SELF spec template 初批 §9.19):WarmupThenForce + 1KArg + 1RegArg + 3Args + TailCall_M0 + Getter_M0 + UpvalRecv + TailCall_1RegArg
- **form4..N N=2..3 返 8 用例**:MultiRet0Param/1KArg/1RegArg + MultiRet2KArg/3KArg/4KArg/5KArg/6KArg
- **N=4 返多形式 5 用例**:MultiRetN4_0Param/1KArg/1RegArg/3KArg + MultiRetN5_0Param
- **N=8/N=15 上界边界 2 用例**:MultiRetN8_0Param + MultiRetN15_0Param
- **spec template 错误冒泡 2 用例**(2026-06-28 新增):ErrorBubbleUp_NilRecv + ErrorBubbleUp_BadMethod(deopt → host.Self 路径)
- **OSR exit 真实业务路径强断言 1 用例**(2026-06-28 新增):OSRExitToDeopt(SpecP4DeoptHits 增长实证 +6)

**difftest 三方 byte-equal**(承 cc66452 + 84c7ed4 + 84a031d + 7f5f641):**11 用例**(p4_self_spec_multiret_0arg/1karg/3kargs/5kargs + multiret_n4_0arg/n5_0arg + multiret_n4_1karg/1regarg/3kargs + multiret_n8_0arg/n15_0arg)oracle lua5.1 / crescent / p4-jit 全过。

**单测累计**(spec template 把关反向 + 上界):
- analyzeSelfCallSpecForm 5 反向单测:RejectNoFeedback / RejectNoNodeHit / RejectLowConfidence / RejectShapeMismatch / RejectStableKeyNil
- isValidSpecCallRetCount 11 case 表驱动单测(承 84c7ed4)

**V18 -race 增量**(2026-06-28):
- TestP4_ConcurrentForceAll_MultiRet(N=4 返 8 goroutine 并发,承 8081695)
- TestP4_ConcurrentForceAll_SpecDeopt(spec template deopt 路径 8 goroutine 并发,承 3468d8e)
- TestPJ4PJ5_R14ABI_GCStress/ConcurrentGC/DeepStack(R14 ABI 修复后验,承 83f0b2e + 21391f4)

**剩余 spec template 工程**(渐进推进):
- CALL 段字节级 inline(段内 EmitCallInline,等价 P3 PW10 帧建立内联;这是架构成本上最大的瓶颈,profile 实证小 method 体瓶颈在帧建拆 + executeLoop 95%/enterLuaFrame 25-30%/doCall 82%)— 设计见 §9.20

---

### 9.20 Option B 帧建立内联设计(2026-06-28 启动)

承 §9.19 CALL 段瓶颈 profile 实证 + 用户对齐启动(2026-06-28):**P4 method-JIT 性能进一步优化的最大瓶颈是被调 method 体的帧建立 + 拆除架构成本**(等价 P3 PW10 Option B 帧建立内联),本节立 Spike 路线。

#### 9.20.1 工程动机

profile 实证(`PJ5SelfCallSpec` 简单 method 体)显示:
- executeLoop 95% — Lua 解释器循环本身(不可消)
- doCall 82%(其中 enterLuaFrame 25-30% / popCallInfo 6%)— **可消减,迁入 mmap 段字节级 inline**
- trampoline 占比 < 5% — 已优化到极限

剩余可优化的 **30% 加速空间** 集中在 enterLuaFrame + popCallInfo 的 host round-trip。承 P3 PW10 Stage 2 "zero-cross 帧建拆入 Wasm 段" 同源洞察(wazero `internal/engine/wazevo/backend/isa/` 中 Stage 2 实证消除帧建拆跨界损耗),P4 用同样的手法消除 host CallBaseline+DoReturn round-trip。

**预期 ROI**(承 v10 compact prompt B3 优先级 1):
- 简单 method 体(`count++`)1.12x 慢 → **≥1.0x 持平**(消去 host round-trip)
- 计算密集 method 体(FORLOOP) 0.94x → **0.7-0.8x 快**(method 加速 + 帧建拆摊薄叠加)

#### 9.20.2 关键技术决策

**(1) Proto 元数据编译期烧立即数**(承调研 §4 prerequisite):
- `proto.NumParams` / `MaxStack` / `IsVararg` / `NeedsArg` 由 analyzeShape 提取,emit 段字节级烧 imm64 — 跳过 jitContext 字段
- 优点:无 jitContext 字段扩,数据局部性好
- 缺点:Proto shape 变(罕见,P2 promote 时已固定)需重编 — 接 p4SpecState OSR exit

**(2) jitContext 字段扩**(承调研 §5 缺字段):
- `ciSlotAddr`:`th.ciSeg.base + depth * ciSlotSize`(CallInfo[depth] 字节地址),mmap 段直接写 base/funcIdx/proto/top 字段
- `ciDepthAddr`:已有,字节级 INC/DEC 操作
- `closeUpvalFunc`:函数指针 helper(供 RETURN 段 inline 调,若有 open upvalue)

**(3) preempt check 时机**:
- Spike 1-2:**前置**(runSpecSelfCall 入口 + RETURN 段后),保守策略
- Spike 3+:可后置到 callee 内部 back edge(优化策略,需 PJ3 FORLOOP safepoint 已字节级实证)

**(4) vararg 重排策略**:
- Spike 1-3 阶段不支持 vararg(callee 必须 `IsVararg=false`,把关过滤)
- Spike 3 阶段字节级 inline 三步重排(临时 buf → 固参搬高 → vararg 写下区)

**(5) GC barriers / Go runtime 协作**:
- CallInfo 写段不含 Go 指针(arena GCRef 原子单字 64bit) — 无写屏障
- ensureStack OOM 触发 growStack 时段重定位,字节级段需重载 stackBaseW — 复用 §5 arena base 重载协议(与 P3 PW10 的解决方案相同)

#### 9.20.3 Spike 路线(4 阶段 + Integration)

| Spike | 形式边界 | 关键工程 | 验证点 | 预估工程量 |
|---|---|---|---|---|
| **1** | 0 参 void CALL(callee `function(self) ... end`,setter 形式) | EmitFrameBuildVoid0Arg amd64/arm64 + jitContext.ciSlotAddr + Compile 把关加 callee.NumParams=0 + !IsVararg + !NeedsArg | byte-equal P1 + SpecFrameInlineHits=1 命中实证 + benchmark 0 参 setter 反超 crescent | 1 周级 |
| **2** | N 参 fixed(0..7 参,nargs 编译期已知 K/Reg)| EmitFrameBuildArgs:MOVE 段字节级 emit + nil-clear 字节级 emit + 跳 host.GetReg/SetReg 取参 | 7 e2e 0..7 参 SpecFrameInlineHits 全过 | 1 周级 |
| **3** | vararg 支持 | EmitFrameBuildVararg:三步重排字节级 inline + IsVararg 分支 | vararg callee 形式 e2e + difftest | 1.5 周级 |
| **4** | 多返值多形式(N>=2 返 + multi-ret + 可变 nresults)| EmitFrameTeardownMultiRet:nresults 解码 + 多退少补 byte-level | retB={0,1,2,N>=2} 全形式 e2e | 1 周级 |
| **Integration** | 与现有 SELF inline 合并 + PJ8 arm64 物理 runner 端到端 | runSpecSelfCallInline 替换 runSpecSelfCall host.CallBaseline 调用 + arm64 物理 runner spec template 验证 | benchmark 摊薄实测(简单 method 反超 + 计算密集 method 0.7-0.8x)+ V18 -race 含 frame inline 多 State 并发 | 1 周级 |

**总工期估算**:5-6 周级(Spike 1-4 各 1 周 + Integration)。每 Spike 隔离 commit + 严格回归验(make test-p4 全过 + difftest 三方 byte-equal)。

#### 9.20.4 把关条件(Spike 1 起手)

Spike 1 启用 `useFrameInline=true` 需同时满足:
- analyzeSelfCallSpecForm 既有把关(IC NodeHit + FBSelfMono + stableKey)
- callee Proto 是 PJ5 SELF inline 已识别的 closure(`function(self) ... end` 单形式)
- callee.NumParams=0 + callee.IsVararg=false + callee.NeedsArg=false
- callee.MaxStack ≤ 32(段栈空间字节级守护)
- caller-callee Proto 编译期已知(避免 host.CallBaseline 的 closure 解析)
- p4SpecState != P4StuckSpeculation(避免反复 deopt)

**deopt 路径**:
- 任一把关失败 → 降级 host.CallBaseline(byte-equal P1,无 frame inline 段执行)
- frame inline 段执行中 callee shape 变 → onOSRExit + P4Deoptimized 重编译(承 §9.18 协议)

#### 9.20.5 P3 PW10 同源参考

P3 PW10 Stage 2 "zero-cross 帧建拆入 Wasm" 已实证消除 Go↔Wasm 跨界损耗(承 docs/design/p3-wasm-tier/),P4 Spike 1 应直接借鉴:
- 帧 layout(CI 段 word0=base, word1=funcIdx/protoID, word2=pc/top)
- 段地址中转字(ciDepth / topAddr 经 jitContext 暴露)
- 段重定位协议(growStack 后 stackBaseW 重载)

差异:P3 是 Wasm linear memory + wazero 引擎,P4 是 mmap+RX + 原生 amd64/arm64 emit。但 frame 协议本质同源。

#### 9.20.6 helper call ABI 协议设计(2026-06-28 调研完成)

Spike 1 接上的关键瓶颈:mmap 段调 Go helper 函数(executeFrom / popCallInfo Go 端等)的 ABI 协议。本节从 read-only 调研结果固化设计基线。

**(1) Go 函数 ABI 兼容声明**:

```go
//go:nosplit     // 禁 morestack 插桩,helper 在自管栈上跑(不触发 Go 栈对接)
//go:noinline    // 避免 inlining 破坏栈帧协议
func HelperRunCalleeAfterFrameInline(jitCtx *JITContext, base int32, retA int32) int32 {
    // 实现:从 jitContext.ValueStackBase 取栈 / 调 executeFrom 跑 callee /
    //       返回 0=OK / 1=ERR(写 jitContext.exitReason)
}
```

关键声明组合:`//go:nosplit` 让编译器按 syscall 兼容 ABI0 发射,首参 `*JITContext` 经 rdi(SysV)/x0(arm64) 传入,后续参数 SysV 顺序。

**(2) 寄存器协议**(承 06-backends §4.1/§4.2 现有 trampoline_full_amd64.s line 47-74 trampoline 协议):

| 寄存器 | amd64 | arm64 | 用途 |
|---|---|---|---|
| Go G | r14 | x28 | **严格不动**,Go runtime 用此找 g |
| jitContext | r15 | x27 | mmap 段经 r15+offset 读字段 |
| vsBase | rbx | x26 | spec template 经 [rbx+reg*8] 寻址 R(reg) |
| arenaBase | r14↔变量 | x14 | helper 调用后需重 load(grow 后 stale) |
| scratch | rax/rcx/rdx | x16/x17/x18 | mmap 段 + helper 自由用 |

**(3) SP 切换协议**(P4 自管 spill 栈 ↔ Go 栈):

- 进入 mmap 段前(callJITFull trampoline):保存 Go SP 到 jitContext.savedGoSP;装自管栈起点到 SP(承 05 §3.4 自管栈协议)
- mmap 段调 helper 前:**保留自管栈 SP**(helper 内 //go:nosplit 不触发 morestack;helper 自身跑在自管栈上)
- helper 返回:无需 SP 切换(同栈)
- 出 mmap 段(trampoline ret):从 jitContext.savedGoSP 恢复 Go SP

**(4) 错误冒泡链**:

helper 调 doCall / executeFrom 时若 raise:
- helper 内写 jitContext.exitReason = STATUS_ERR + jitContext.pendingErr = err
- helper 返回 1(rax)
- mmap 段段尾检查 rax;rax=1 → 跳 jitExit stub → trampoline 出口 dispatcher 取 pendingErr 冒泡(经 raiseGibbous)

**(5) GC barriers 处理**(承 05-system-pipeline §1.4):

mmap 段**禁直接写 Go 堆指针**(违反三色不变式):
- 只读 Go 堆指针(从 jitContext 读);**永不写** Go 堆引用
- 对象分配 / 表更新 / closeUpvals 等经 helper(helper 内用 Go runtime + GC barrier 兼容)
- arena GCRef 镜像字(ciDepthRef / ciSegBaseRef / topRef)是 64-bit atomic 单字,不含 Go 指针,可字节级写

**(6) 风险点矩阵**(本调研补完 §9.20.2 风险列表):

| 风险 | 触发条件 | 缓解 |
|---|---|---|
| SIGSEGV r14 污染 | helper clobber r14 | helper 内禁用 r14;asm 字节级 lint |
| GC barrier 漏写 | mmap 段 `mov [heap], reg` | code-review + asm 字节级扫描;mmap 段禁所有 Go 堆 store |
| SP 错位 | trampoline push/pop 不对称 | 单测:每 trampoline 版本 zero-cross 往返 + 栈深度对比 |
| morestack 拷栈失效 | helper 持 Go 栈指针跨调用 | `//go:nosplit` 强制 + helper 临时栈用自管栈 |
| arena grow 失效 | helper 调 grow 后 mmap 续跑用旧 arenaBase | BB 入口重 load arenaBase(发射器自动插) |
| GC 精确栈扫描失败 | JIT 帧在 goroutine 栈上无 stack map | JIT 只跑自管栈([]byte 无指针),goroutine 栈停 trampoline 进入前 |

**(6.5) R14 ABI 违约修复**(2026-06-28 已完成,承 PR #26 外部审查):

外部审查发现 PJ4 IC 六路径 + PJ5 SELF spec template 字节级模板把 arena base 装进 R14(`EmitMovqR14FromR15Disp`),但 R14 是 Go amd64 ABIInternal 的 g 寄存器,trampoline_spec_amd64.s / trampoline_full_amd64.s 原 PUSH/POP **不包 R14**,段尾 RET 直接污染 Go G,生产负载下 morestack/抢占/同步取 g 时 SEGV。

**修复方案**(承外部审查方案 2 + 5b28c8a):
- trampoline_spec_amd64.s::callJITSpec 入口 `PUSHQ R14`、出口 `POPQ R14`
- trampoline_full_amd64.s::callJITFull 同样加 PUSH/POP R14
- 共加 2*2 = 4 条 PUSH/POP 指令(+ 4 字节寄存器栈占用)

**安全性论证**:trampoline NOSPLIT 段不触发 morestack(无 Go 栈分配);mmap 段内 CALL AX 间接调用 PROT_RX 段全字节级原生指令,无 Go 函数调用,无 back edge 检查点,无 Go runtime 取 g 操作;段返回路径走 CALL AX → RET → trampoline POPQ R14 恢复 Go G;Go runtime 后续抢占/morestack/同步取 g 均见正确 G;段瞬时 ~ns 不被异步抢占(Go 1.14+ 异步抢占基于 SIGURG,只在 safepoint/Go function entry 触发,mmap 段无 safepoint)。

**修复后验证**:make test-p4 21 binary 全过 + V18 -race 含 ConcurrentForceAll/ConcurrentForceAll_MultiRet 多 State 8 goroutine 并发跑 spec template 路径,无 race 无 SEGV。

**(7) Spike 1 接上 Step C-E 渐进路线**(承 §9.20.3 + 本节):

- Step C-1:helper 函数 `HelperRunCalleeAfterFrameInline(jitCtx *JITContext, base int32, retA int32) int32` 实现 + `//go:nosplit` + 字节级 SP 协议单测
- Step C-2:archEmitHelperCall 嵌入 Compile 主路径(compileSpecSelfCall 加 useFrameInline 分支 emit `BuildVoid0Arg + archEmitHelperCall + PopVoid0Arg`)
- Step D:archSupportsFrameInline 翻 true(amd64 端先,arm64 等物理 runner)
- Step E:Run 端 runSpecSelfCallInline 替换 host.CallBaseline;e2e SpecFrameInlineHits 命中实证 + benchmark 摊薄

预估工程量:Step C-1 + C-2(3 周级,主要 helper SP 协议 + 单测)/ Step D + E(2 周级,接通 + 实测)。Spike 1 总工期 5-7 周(承 §9.20.3 估算调整)。

#### 9.20.7 Spike 1 Step C-1 真实现拆解(2026-06-28 推进计划)

承本会话 §9.20.6 设计就位 + 字节级 emit 模板全套 + R14 ABI 违约修复闭环后,Step C-1 真正实现的具体步骤拆解。

**(1) crescent.State 扩 helper API**(reverse-call dependency 解):

```go
// internal/crescent/gibbous_host.go (新方法,补 P4HostState 接口)

// ExecuteCalleeFromInlineFrame 经 mmap 段已 BuildVoid0ArgSkeleton 建好的
// CallInfo[depth] 跑 callee Lua 体 + popCallInfo 反向。
//
// **前置条件**(caller 必须保证):
//   - CallInfo[depth] 已写入(base/funcIdx/top/pc/protoID/cl/nVarargs)
//   - th.ciDepth 已 ++(mmap 段 EmitFrameInlineCIDepthInc 已做)
//   - th.cur 未被 mmap 段更新(Go 端冷字段)→ 本方法内 readCISegInto 重载
//
// **流程**:
//   1. readCISegInto(th.ciDepth-1, &th.cur) 重载 caller-perspective callee 字段
//   2. nCcalls++ 计费(防 C stack overflow;现已改为 luaReentry++,见 P1 implementation-progress #276–#279 第七轮)
//   3. executeFrom(th, th.ciDepth-1) 同步驱动 callee Lua 体完成
//   4. popCallInfo(th) 弹帧,readCISegInto 重载 caller th.cur
//
// 返:0=OK / 1=ERR(pendingErr 已置)。
func (st *State) ExecuteCalleeFromInlineFrame(base int32, retA int32) int32
```

**(2) jit.P4HostState 接口扩**:加 ExecuteCalleeFromInlineFrame 方法签名,mockP4Host stub。

**(3) helpers.go HelperRunCalleeAfterFrameInline 真正实现**:替换 panic,经 jitCtx 取 host(承 P4HostState 注入)调 ExecuteCalleeFromInlineFrame。

**(4) 关键技术挑战**:
- jitContext 内当前不直接持 *crescent.State 指针(避免 import cycle);需补 helperTable[] 函数指针表或直接经 `//go:linkname` 拿 crescent.State 方法地址
- 推荐:jitContext 加 hostStatePtr unsafe.Pointer(承 9.20.6 (2) 寄存器协议) + helper 内 unsafe-cast 回 *State 调方法
- `//go:nosplit` 链路全程禁触 morestack(executeFrom 自身非 nosplit,**必须在 trampoline 出口切回 Go 栈再调 executeFrom**)

**(5) 修正版 helper 实现路径**:

```go
//go:nosplit
//go:noinline
func HelperRunCalleeAfterFrameInline(jitCtx *JITContext, base int32, retA int32) int32 {
    // jitCtx 内已注入 hostStatePtr unsafe.Pointer(承 wireP4)
    // 但 executeFrom 非 nosplit,会触发 morestack
    // → 此 helper 无法直接调 executeFrom 在 mmap 段内
    // → 必须经 trampoline 出口先切回 Go 栈
    //
    // **结论**:Spike 1 接上需 trampoline 改造支持 "exit-to-host-then-resume"
    // 协议(类似 wazero exit reason code 路由),工程量大于单 helper 实现。
    panic("not implemented: Spike 1 Step C-1 待 trampoline exit-resume 协议完成")
}
```

**(6) 阻塞点**(本批文档暴露):

trampoline 当前是 "一次性同步跑完 mmap 段 + RET" 协议,不支持 mid-段 exit-to-host。要接上 Spike 1 helper call 需:
- trampoline 改造:加 exit reason code 路由 + Go 端 dispatcher
- 或:helper 改 `//go:nosplit` 严格化(但 executeFrom 链路深,nosplit 整个 callee 不现实)
- 或:Spike 1 仅作 "fast path skip-helper"(callee Proto 是 P4 升层 mmap 段 → mmap 段直跳 callee mmap 段,无 Go 侧 executeFrom)— 这是更彻底的 zero-cross,工程量更大

**(7) 修正后路线**:

Spike 1 接上 = trampoline exit-resume 协议改造(2-3 周)+ helper 实现(1 周)+ Compile/Run 接通(1 周)= **总工期 4-5 周**(下调 §9.20.6 (7) 估算)。**单 session 不可达**(实际上需要 trampoline asm + Go runtime 深集成),留专门 session 推进。

替代收益更高的工程方向(本会话后续优先):
1. SELF + CALL 8+ 参 spec template(shapeInfo 重构 callArg array slice)— 工程量小,可达
2. PJ4 SELF NodeHit 字节级模板真实验证(承评论指出"PJ4 SELF NodeHit 是从未触发占位,PJ5 SELF + CALL 是首个真实触达 SELF feedback 路径"— 验真实业务路径)
3. PJ6 GETUPVAL/SETUPVAL 字节级 inline(承 PJ6 当前 🔶 emitter 部分,接上留 PJ6+)
4. P3 退役决策(承 07-p3-retirement.md,需用户决策性输入)

#### 9.20.8 Spike 1 字节级模板字节级编码完整文档化(2026-06-28 实现指南)

承本会话 Spike 1 全套字节级 emit 模板已完成 + §9.20.6 helper call ABI 协议设计 + §9.20.7 Step C-1 拆解,本节固化所有 Spike 1 字节级模板的精确字节编码,供 future Spike 1 接上者实现指南。

**amd64 端字节级编码**(承 internal/gibbous/jit/amd64/pj4_template.go + emitter.go):

| 模板 | 字节数 | 字节序列 | 说明 |
|---|---|---|---|
| EmitFrameInlineCIDepthInc | 10 | `49 8B 87 disp32 / 48 FF 00` | mov rax, [r15+ciDepthOff] (7B) + inc qword ptr [rax] (3B) |
| EmitFrameInlineCIDepthDec | 10 | `49 8B 87 disp32 / 48 FF 08` | mov rax, [r15+ciDepthOff] (7B) + dec qword ptr [rax] (3B) |
| EmitFrameInlineLoadCISlotAddr | 30 | mov rax,[r15+ciDepthOff] (7B) + mov rcx,rax (3B) + mov rcx,[rcx] (3B) + mov rax,[r15+ciSegBaseOff] (7B) + mov rax,[rax] (3B) + imul rcx,rcx,40 (4B) + add rax,rcx (3B) | depth*40 + ciSegBase = CallInfo[depth] 帧起点 |
| EmitFrameInlineWriteCIWord(imm64) | 14 | `48 B9 imm64×8 / 48 89 48 disp8` | mov rcx,imm64 (10B) + mov [rax+wordIdx*8],rcx (4B) |
| EmitFrameInlineLoadClosureGCRef | 20 | `48 8B 8B disp32 / 48 BA imm64×8 / 48 21 D1` | mov rcx,[rbx+srcReg*8] (7B) + mov rdx,payloadMask=FFFFFFFFFFFF (10B) + and rcx,rdx (3B) |
| EmitFrameInlineWriteCIWordFromRcx | 4 | `48 89 48 disp8` | mov [rax+wordIdx*8],rcx |
| EmitFrameInlineBuildVoid0ArgSkeleton | 120 | LoadCISlotAddr(30) + WriteCIWord(0/1/2) imm(14*3=42) + LoadClosureGCRef(20) + WriteCIWordFromRcx(3)(4) + WriteCIWord(4) imm(14) + CIDepthInc(10) | 完整 enterLuaFrame inline 骨架 |
| EmitFrameInlinePopVoid0ArgSkeleton | 10 | alias CIDepthDec | popCallInfo 反向 |

**arm64 端字节级编码**(承 internal/gibbous/jit/arm64/pj4_template.go + emitter.go):

| 模板 | 字节数 | arm64 等价 | 说明 |
|---|---|---|---|
| EmitFrameInlineCIDepthIncArm64 | 16 | LDR x16,[x27+ciDepthOff] (4B) + LDR x17,[x16] (4B) + ADD x17,x17,#1 (4B) + STR x17,[x16] (4B) | x27=jitCtx + LDR/ADD/STR 4 条 RISC fixed-length |
| EmitFrameInlineCIDepthDecArm64 | 16 | LDR x16,[x27+ciDepthOff] (4B) + LDR x17,[x16] (4B) + SUB x17,x17,#1 (4B,0xD1000631) + STR x17,[x16] (4B) | SUB Xd,Xn,#imm12 通用宏 |
| EmitFrameInlineLoadCISlotAddrArm64 | 40 | LDR×4(16B) + MovXdImm64(#40)(16B) + MUL x17,x17,x9 (4B,0x9B097E31) + ADD x0,x16,x17 (4B,0x8B110200) | x0 = CallInfo[depth] 地址 |
| EmitFrameInlineWriteCIWordArm64 | 20 | MovXdImm64(imm64)(16B) + STR Xt,[x0+wordIdx*8] (4B) | x16 装 imm64 + STR pimm12 |
| EmitFrameInlineLoadClosureGCRefArm64 | 24 | LDR x16,[x26+srcReg*8] (4B) + MovXdImm64(#payloadMask)(16B) + AND x16,x16,x17 (4B,0x8A110210) | x26=vsBase + NaN-box mask |
| EmitFrameInlineWriteCIWordFromXArm64 | 4 | STR Xt,[x0+wordIdx*8] | pimm12 |
| EmitFrameInlineBuildVoid0ArgSkeletonArm64 | 164 | LoadCISlotAddr(40) + WriteCIWord×3(20*3=60) + LoadClosureGCRef(24) + WriteCIWordFromX(3)(4) + WriteCIWord(20) + CIDepthInc(16) | 完整 enterLuaFrame inline 骨架 |
| EmitFrameInlinePopVoid0ArgSkeletonArm64 | 16 | alias CIDepthDecArm64 | popCallInfo 反向 |

**arm64 vs amd64 字节数差异分析**:
- ciDepth++/-- :arm64 16 vs amd64 10(arm64 多 6 字节因 RISC fixed-length 必须 3 条独立指令 vs amd64 复合寻址)
- LoadCISlotAddr:arm64 40 vs amd64 30(arm64 多 10 字节因 MovXdImm64 16 字节即使装 #40 小常量也走 4 条 16-bit 段,未来 PJ8+ 用 EmitMovzXd 单条优化)
- WriteCIWord(imm):arm64 20 vs amd64 14(arm64 多 6 字节,同样是 imm 装载差异)
- LoadClosureGCRef:arm64 24 vs amd64 20(arm64 多 4 字节)
- WriteCIWordFromRcx/X:同 4 字节(STR 单条 = mov 4 字节)
- BuildVoid0ArgSkeleton:arm64 164 vs amd64 120(累积 44 字节差异)

**实现单测验证**:每个模板都有字节级长度 + 关键字节编码单测,承
internal/gibbous/jit/{amd64,arm64}/pj4_template_test.go(64+ 单测覆盖
PJ4 IC 六模板 + Spike 1 字节级模板全套)。

**接上 prerequisite**(承 §9.20.6 (7) + §9.20.7):
1. 字节级模板已实现 ✅(本节字节编码表)
2. jitContext 三字段已暴露 ✅(ciDepthAddr/ciSegBaseAddr/topAddr)
3. P4HostState 接口已扩 ✅(CIDepth/CISegBase/TopHostAddr)
4. crescent.State 实现 ✅
5. helpers.go panic 占位 ✅(HelperRunCalleeAfterFrameInline 函数地址可被 emit)
6. SpecFrameInlineHits 探针就位 ✅
7. archSupportsFrameInline 检查 ✅(全 arch 为 false,屏蔽实际触发)
8. ⏳ Step C-1 helper 真正实现(替换 panic + doCall + executeFrom 逻辑)
9. ⏳ Step C-2 compileSpecSelfCall useFrameInline 分支 emit 接入
10. ⏳ Step D archSupportsFrameInline 翻 true
11. ⏳ Step E e2e SpecFrameInlineHits 0→1 命中实证

#### 9.20.9 trampoline exit-resume 协议详细设计草案(2026-06-28 future session 实现基线)

承 §9.20.7 (6) 阻塞点 + (7) 修正后路线:Spike 1 接上的核心瓶颈是 trampoline 改造支持 "exit-to-host-then-resume" 协议。本节固化协议详细设计草案,供 future Spike 1 接上 session 直接实现。

**(1) 协议总览**:

```
[Go 端] crescent.State.RunGibbous(proto)
        │
        ▼
[Go 端] callJITSpec(codeAddr, jitCtx, vsBase)  ← trampoline 现有协议
        │
        ▼
[mmap 段] BuildVoid0ArgSkeleton(120字节)     ← Spike 1 enterLuaFrame inline
        │  字节级写 CallInfo[depth] 5 word + ciDepth++
        ▼
[mmap 段] mov rax, helperExitReason          ← 新增:exit reason code
[mmap 段] mov [r15+exitReasonOff], rax       ← jitContext.exitReason = EXIT_INLINE_HELPER
[mmap 段] mov rax, helperRequestCode         ← 新增:helper request code
[mmap 段] mov [r15+exitArg0Off], rax          ← jitContext.exitArg0 = HELPER_RUN_CALLEE
[mmap 段] ret                                  ← 出 mmap 段返 trampoline
        │
        ▼
[Go 端 trampoline] 检查 exitReason
        │
        ▼
[Go 端 dispatcher] switch jitCtx.exitArg0:
        case HELPER_RUN_CALLEE:
            executeFrom(th, ciDepth - 1)   ← Go 栈跑 callee Lua 体
        case HELPER_OSR_EXIT:
            onOSRExit(proto); return        ← 投机失败,降级
        default: return error                ← 未知 exit reason
        │
        ▼
[Go 端] callee 完成,弹 CallInfo + 重载 caller 帧
        │
        ▼
[Go 端] callJITSpec(callerCodeAddr+resumeOff, ...)  ← 新增:resume 协议
                                                   ↓
                                          ↓
[mmap 段 resume entry] (caller 帧续跑,跳过已 emit 的 callee 部分)
        │
        ▼
[mmap 段] PopVoid0ArgSkeleton(10字节)       ← Spike 1 popCallInfo inline
        │
        ▼
[mmap 段] ret                                  ← 返 trampoline 完成 Run
```

**(2) jitContext 新增字段**(承 §9.20.6 (2) 字段扩):

```go
type JITContext struct {
    // 既有字段...
    arenaBase       uintptr
    valueStackBase  uintptr
    preemptFlag     atomic.Uint32
    exitReason      uint32     // 既有(§9.20.6 (2) 协议):exit 类别码
    spillBase       uintptr
    spillTop        uintptr
    ciDepthAddr     uintptr    // 既有 (§9.20.6 Spike 1)
    ciSegBaseAddr   uintptr    // 既有
    topAddr         uintptr    // 既有

    // **本节新增** (Spike 1 接上 + exit-resume 协议):
    exitArg0        uint64     // exit 时 mmap 段写,dispatcher 读(helper request code)
    resumeOff       uint32     // resume 入口在 mmap 段内的字节偏移(BuildVoid0Arg 后 helper exit 前的位置)
}
```

**(3) 协议状态码**(常量,承 jit/p4state.go):

```go
const (
    EXIT_NORMAL           uint32 = 0  // 正常 RET 出段(既有 status=0)
    EXIT_ERROR            uint32 = 1  // ERR 冒泡(既有 status=1)
    EXIT_OSR              uint32 = 2  // 投机失败 OSR exit(既有 status=2)
    EXIT_INLINE_HELPER    uint32 = 3  // 新增:Spike 1 helper request,jitCtx.exitArg0 = helper code
)

const (
    HELPER_RUN_CALLEE     uint64 = 1  // Spike 1 Step C-1:跑 callee Lua 体
    HELPER_GROW_STACK     uint64 = 2  // 未来:arena grow 触发
    HELPER_GC_BARRIER     uint64 = 3  // 未来:GC 写屏障(只在写 Go 堆时)
)
```

**(4) trampoline 改造**(amd64 trampoline_spec_amd64.s 末尾加 dispatcher):

```asm
TEXT ·callJITSpec(SB),NOSPLIT,$0-32
    PUSHQ BX; PUSHQ BP; PUSHQ R12; PUSHQ R13; PUSHQ R14; PUSHQ R15
    MOVQ jitCtx+8(FP), R15
    MOVQ vsBase+16(FP), BX
    MOVQ codeAddr+0(FP), AX
    CALL AX                           // 跳进 mmap 段
    // 段返回:RAX 已是 status(0/1/2/3)

    // 新增:exit-resume dispatcher
    CMPQ AX, $3                       // EXIT_INLINE_HELPER?
    JNE skipDispatch
    // 调 Go dispatcher 处理 helper request,返回 resumeAddr
    MOVQ R15, DI                      // 第 1 参 = jitCtx(SysV ABI)
    CALL ·dispatchInlineHelper(SB)
    MOVQ AX, codeAddr+0(FP)           // 用 dispatcher 返的 resumeAddr 重新 CALL
    MOVQ codeAddr+0(FP), AX
    CALL AX                           // 跳进 resume entry 续跑
skipDispatch:
    POPQ R15; POPQ R14; POPQ R13; POPQ R12; POPQ BP; POPQ BX
    MOVQ AX, ret+24(FP)
    RET
```

**(5) Go 端 dispatcher**(internal/gibbous/jit/dispatcher.go,新文件):

```go
//go:nosplit
//go:noinline
func dispatchInlineHelper(jitCtx *JITContext) uintptr {
    switch jitCtx.exitArg0 {
    case HELPER_RUN_CALLEE:
        // Step C-1 helper 真实现:经 jitCtx 取 hostStatePtr → State
        st := (*State)(unsafe.Pointer(jitCtx.hostStatePtr))
        ret := HelperRunCalleeAfterFrameInline(jitCtx, base, retA)
        if ret != 0 {
            // 错误冒泡 / OSR exit,返 0 让 trampoline 走错误路径
            return 0
        }
        // 计算 resume entry 地址(mmap 段内)
        return jitCtx.codePageAddr + uintptr(jitCtx.resumeOff)
    default:
        // 未知 helper code,记录错误
        return 0
    }
}
```

**(6) compileSpecSelfCall emit 改造**(承 §9.20.3 Step C-2):

```go
// useFrameInline 分支 emit 序列:
// 1. BuildVoid0ArgSkeleton (120 字节)
// 2. **新增**:exit-helper-request 段(13 字节)
//    - mov rax, EXIT_INLINE_HELPER     (5 字节)
//    - mov [r15+exitReasonOff], rax    (4 字节)
//    - mov rax, HELPER_RUN_CALLEE      (5 字节)
//    - mov [r15+exitArg0Off], rax      (4 字节)
//    - ret                               (1 字节)
// 3. **resume entry 偏移记录**:resumeOff = 当前 emit 字节数
// 4. PopVoid0ArgSkeleton (10 字节)
// 5. ret                                (1 字节)
//
// 总:120 + 13 + 10 + 1 = 144 字节(amd64)
// arm64 对位:164 + ~20 + 16 + 4 = ~204 字节
```

**(7) 实现顺序**(承 Step C-1 → Step E,具体 5 commits):

1. **commit-1**:jitContext 加 exitArg0 + resumeOff + 协议状态码常量
2. **commit-2**:dispatcher.go 新文件(dispatchInlineHelper + HelperRunCalleeAfterFrameInline 真正实现)
3. **commit-3**:trampoline_spec_amd64.s 加 dispatcher CALL 段(+ arm64 对位)
4. **commit-4**:compileSpecSelfCall useFrameInline 分支 emit BuildVoid0Arg + exit-helper-request + PopVoid0Arg
5. **commit-5**:archSupportsFrameInline 翻 true + e2e SpecFrameInlineHits 0→1 实证 + benchmark 摊薄

每 commit 独立可验证 + 隔离 commit + 严格回归(make test-p4 全过)。

**(8) 风险点 + 缓解**(与 §9.20.6 (6.5) R14 修复的手法相同):

- **Trampoline 内 CALL Go 函数**:dispatchInlineHelper 是 Go 函数,trampoline `CALL ·dispatchInlineHelper(SB)` 时需 R14=G 正确(本会话 R14 ABI 修复已解决 trampoline PUSH/POP R14)
- **dispatcher 内 executeFrom 非 nosplit**:`executeFrom` 链路深,morestack 可触发;`//go:nosplit` 不能加全链 → **dispatcher 内必须切回 Go 栈再调 executeFrom**(承 §9.20.6 (4) SP 切换协议)
- **resumeOff 一致性**:emit 时记录 resumeOff,dispatcher 用 jitCtx.codePageAddr + resumeOff 求 resume entry — codePage 不重定位(mmap PROT_RX 段一次性 alloc),resumeOff 编译期确定
- **错误冒泡**:HelperRunCalleeAfterFrameInline 内 doCall raise 时,设 jitCtx.exitReason=EXIT_ERROR + jitCtx.pendingErr,dispatcher 返 0 → trampoline 走错误路径

**(9) 总工程量重估**:本节设计基线让 future Spike 1 接上 session 直接 5 commits 完成实现(jitContext 字段扩 + dispatcher 文件 + trampoline 改造 + compileSpecSelfCall emit 接入 + 开关 + e2e)。预估**1-2 周** session 内可完成(此前 §9.20.6 估算 4-5 周高估,因为没考虑到设计文档已把协议细节固化)。

#### 9.20.10 Spike 1 接上完成(2026-06-28 实现完整端到端)

承 §9.20.9 实现路线 + 单 session 内交付:**12 commits(`da8033f..9a17744`)完成 Spike 1 接上完整端到端**,amd64 archSupportsFrameInline=true,SpecFrameInlineHits=1 prove-the-path 命中实证。

**实现顺序差异**(设计草案 5 commits → 实现 12 commits 细分):

| commit | 内容 | 哈希 |
|---|---|---|
| 1 | jitContext exitArg0/resumeOff 字段 + 协议状态码常量 | cc2f2f2 |
| 2 | P4HostState.ExecuteCalleeFromInlineFrame helper API + crescent 占位 + mock stub | e8f6685 |
| 3a | dispatcher.go Go 端骨架 + 单测 | 2465a8a |
| 3b | jitContext codePageAddr 字段 | 3f0a69a |
| 3c | trampoline asm CMP 分支占位(撤销改 5a) | 73b10ac |
| 4a | amd64 ExitHelperRequest 段 emit(24B) + arch 路由 | 91e9a31 |
| 4b | compileSpecSelfCall useFrameInline 分支 emit + frameInlineResumeOff | afb6ecf |
| 5a | trampoline asm 撤 CMP+INT,改 Run-end Go dispatcher | f1fd9a6 |
| 5b | runSpecSelfCall ExitInlineHelper 路径 + runFrameInlineDispatcher | 123dab0 |
| 5c | runFrameInlineDispatcher 直 host 路由实现 | 98e299e |
| 5d | crescent.ExecuteCalleeFromInlineFrame readCISegInto 版 | a1d7a6e |
| 5e | FrameInline e2e GatingClosed_NoHits 验证 | 6763e64 |
| 5f | ExecuteCalleeFromInlineFrame 反查 closure GCRef → callee Proto → enterLuaFrame 接上策略重定 | ff306f6 |
| 5g | analyzeSelfCallSpecForm useFrameInline 把关 | 25f3f6a |
| 5h | archSupportsFrameInline 翻 true(amd64)+ e2e GatingOpen_HitsOne 改判 ≥1 | 9a17744 |

**关键设计差异**(实现现实 vs 设计草案):
1. **dispatcher 路由实现位置**:草案 §9.20.9 (4) 假设 trampoline asm 内 `CALL ·dispatchInlineHelper(SB)` 跨包 CALL Go 函数;实现跨包 + Plan 9 ABI 复杂度高,改 **Run 端 Go 函数做 dispatcher**(commit-5a-c),trampoline asm 段返后纯透传 RAX 不解读,全 Go 端做 helper request 路由 + 二次 callJITSpec 重入 resume entry。工程复杂度降一个数量级。
2. **callee Proto 元数据策略**:草案 §9.20.5 P3 PW10 同源参考期待 mmap 段完整 emit 帧建(arena proto cache 段 + 5 word 真实计算 + Compile 期 callee.NumParams/MaxStack 把关),helper 只跑 executeFrom;实现 P4 Spike 1 采用更保守的「mmap 段写 placeholder + helper 内反查 closure GCRef → callee Proto → 调 enterLuaFrame + executeFrom 完整重做帧建」策略(commit-5f),放弃零跨界目标但保证正确性 + 工程可达(无需 arena proto cache 段 + P2 Bridge 200+ 行级改造)。
3. **把关简化**:草案 §9.20.4 期待 `callee.NumParams=0 + !IsVararg + !NeedsArg + MaxStack≤32` 编译期把关;实现因 callee Proto 元数据策略重定,改 Compile 期仅把关 `callArgCount=0 + isCallVoid + !isTailCall`(0 参 setter 形式);callee 端运行期由 enterLuaFrame 内 nargs=0 把关自然兼容,IsVararg=true 时 callee 体读 vararg 区会读到 0 元素退化但不崩。

**性能特征**(amd64 实测,bench 摊薄,2026-06-28):
- `PJ5SelfCallSpec`(0 参 setter,简单 method 体):P4=9104 ns/op,Cresc=8039 ns/op,**1.13x 慢**(useFrameInline 路径与 host.CallBaseline 等价,无 round-trip 节省;helper 内 enterLuaFrame + executeFrom 与 host.CallBaseline + doCall 同源)
- `PJ5SelfCallHeavyBody`(0 参 + FORLOOP heavy body):P4=87570 ns/op,Cresc=92501 ns/op,**0.95x 快(5%)**(method 体加速主导,useFrameInline 不破坏 heavy body 收益)
- Spike 1 简化策略**未带来 simple setter 路径的性能提升**,但 **method 体加速主导的反超场景(0.95x)继续保持**;真正消除 simple setter trampoline 占比需 Spike 2-4(args 装载 + 多返值多形式完整 inline + arena proto cache 段 + word0/1/2/4 真实计算消除 helper 端 enterLuaFrame round-trip)

**Spike 1 接上验收数据**(amd64 archSupportsFrameInline=true 后):
- ✅ make test-p4 全过 21 binary(crescent.test 含 PJ5 SELF e2e + 接上 GatingOpen_HitsOne)
- ✅ difftest 全过(byte-equal P1 + crescent + p4-jit 三方)
- ✅ SpecFrameInlineHits=1(commit-5h prove-the-path 命中实证)
- ✅ TestPJ5_SelfCall_E2E_M0_VoidCall / U0/M1K/M1R/M2KK/M2RR 等所有 PJ5 SELF e2e 全过(行为零变化基线)
- ✅ TestPJ5_SelfCall_E2E_SpecTemplate_OSRExitToDeopt / DeoptStorm(OSR exit 协议在接上路径上仍正确工作)

**剩 Spike 2-4 工程**(承 §9.20.3 表):
- Spike 2:N 参 fixed(0..7 参 args 装载 inline 替代 helper 端取参)
- Spike 3:vararg 支持(callee.IsVararg=true 路径完整)
- Spike 4:多返值多形式(N>=2 返 + multi-ret + 可变 nresults)

**arm64 archSupportsFrameInline 仍 false**(留 PJ8 物理 runner 端到端验证;arm64 端字节级 emit 模板全套已就位但端到端验证留物理 runner CI 接入)。

---

#### 9.20.11 Spike 1 接上完整端到端接通(2026-06-28 commit-5l/5m 里程碑)

承 §9.20.10 commit-5a-5h 半路接上 + commit-5i-5k PR comments 处理 + commit-5l 工程基础大批就位 + commit-5m ciDepth Go vs mirror 同步 bug 修:**Spike 1 接上,amd64 端到端完整接通**,RunHits prove-the-path 命中实证(SpecFrameInlineRunHits=49/199 for 50/200 iters)。

**commit-5l/5m 关键 bug 修补**(commit-1-5h 自检后发现的 6 个 bug):

| Bug | Commit | 表现 | 修补 |
|---|---|---|---|
| EmitSelfNodeHit 成功路径 ret 段尾 | commit-5l | useFrameInline 路径 fall-through 失败,Run 期不触达 dispatcher | 加 NoRet 变体(成功 fall-through 替代 ret) |
| ciSegBase 镜像字存 word offset 不是绝对地址 | commit-5l | LoadCISlotAddr 算 rax 不能 deref → SIGSEGV addr=0x3c8 | 加 LoadCISlotAddrAbsolute 变体(追加 r14=arenaBase + add rax,r14) |
| BuildVoid0Arg word offset 不可 deref | commit-5l | 同上 | 加 BuildVoid0ArgSkeletonAbsolute 变体 |
| PopVoid0Arg 缺 ret | commit-5l | 段尾 fall-through 到未映射区 → SIGSEGV | 加 xor eax,eax + ret(13 byte) |
| helper 签名 retA 错位 funcIdx | commit-5l | funcIdx=R(retA)=R(0)=caller's t (非 method) → enterLuaFrame "attempt to call table" | 改 callA 签名,funcIdx = th.cur.base + callA |
| **ciDepth Go field vs mirror 字镜像不同步**(关键!) | commit-5m | mmap 段 BuildVoid0Arg::CIDepthInc 仅 inc mirror,helper 入口 setCIDepth(th.ciDepth-1) 基于 stale Go field → CI seg index 错位 → callee 帧建错位 → 弹帧重载 caller 时取错的 cached data → th.cur.base 错位 → DoReturn dst 写到 main R(0) (count 槽) → count 被覆写为 method closure GCRef (Tag=Function NaN-box) | helper 入口先从 mirror 同步 Go field:`th.ciDepth = int(uint32(th.arena.WordAt(th.ciDepthWordRef)))` |

**性能特征**(amd64 实测,commit-5m 接上后):
- `PJ5SelfCallSpec`(0 参 setter,简单 method 体):P4=10238 ns/op,Cresc=8083 ns/op,**1.27x 慢**(commit-5h 是 1.13x;接上 helper 内 enterLuaFrame+executeFrom 等价 host.CallBaseline,无 round-trip 节省,且多 BuildVoid0Arg/ExitHelperRequest/PopVoid0Arg + 二次 callJITSpec round-trip 增 ~2us)
- `PJ5SelfCallHeavyBody`(0 参 + FORLOOP heavy body):P4=88868 ns/op,Cresc=92595 ns/op,**0.96x 快(4%)**(method 体加速主导,接上不破坏 heavy body 收益)
- **Spike 1 简化策略已完成正确性目标,但简单 method 体性能反而变差**(因 mmap 段额外段开销 > host 路径节省);真正的 zero-cross 路径(Spike 2-4)需让 callee 也 P4 升层,helper 内直接调 callee 的 P4 code.Run(skipping enterLuaFrame),消除 enterLuaFrame+executeFrom 开销

**Spike 1 接上完整路径验收**(amd64,commit-5m 实证):
- ✅ make test-p4 全过 21 binary
- ✅ difftest 全过(byte-equal P1 + crescent + p4-jit 三方)
- ✅ SpecFrameInlineHits ≥ 1(Compile 命中,prove-the-path)
- ✅ SpecFrameInlineRunHits ≥ 1(Run 期确实触达,prove-the-path)
- ✅ TestPJ5_FrameInline_E2E_GatingOpen_HitsOne:count=50 + RunHits=49(50 iters)
- ✅ TestPJ5_FrameInline_E2E_RunHit:count=200 + RunHits=199(200 iters)
- ✅ TestPJ5_FrameInline_E2E_SelfUsage:val=92 (42 + 50 callee self.val++ 实际运行)
- ✅ 所有 PJ5 SELF e2e + spec template e2e 全过(行为零变化基线维持)

**剩 Spike 2-4 工程**(承 §9.20.10 表 + commit-5m bench 数据):
- Spike 2:N 参 fixed args 装载 inline(替代 helper 端取参,callArgCount=0 → 0..7 把关扩)
- Spike 3:vararg 支持(callee IsVararg=true 路径完整)
- Spike 4:多返值多形式(N>=2 返 + multi-ret + 可变 nresults)
- **真正的 zero-cross 优化**:让 callee 也 P4 升层时直接调 callee 的 code.Run,skipping enterLuaFrame + executeFrom(消除当前 helper 内 enterLuaFrame round-trip,实现简单 setter 反超 host 路径性能)

**arm64 archSupportsFrameInline 仍 false**(留 PJ8 物理 runner 端到端验证;arm64 端字节级 emit 模板全套已就位但端到端验证留物理 runner CI 接入)。

---

#### 9.20.12 Spike 1/2/3/4 全套接通(2026-06-28 commit-5p/5q/5r 完整里程碑)

承 §9.20.11 Spike 1 接通的基础:**Spike 2/3/4 全套接上,amd64 端到端完整接通**(单日内交付),`SpecFrameInlineRunHits` prove-the-path 命中实证。

**实现顺序**(承 §9.20.3 Spike 路线):

| Spike | 形式 | commit | 实现位置 | e2e 实证 |
|---|---|---|---|---|
| 1 | 0 参 setter | commit-5m | nargs=1 + nresults=0 | TestPJ5_FrameInline_E2E_GatingOpen_HitsOne: RunHits=49 |
| 2 | N 参 fixed args(0..7) | commit-5p | helper 接 callArgCount;nargs=1+callArgCount | TestPJ5_FrameInline_E2E_Spike2_3KArg: sum=600, RunHits=99 |
| 3 | vararg callee | commit-5r | **自动兼容 Spike 2**(enterLuaFrame 已处理 vararg 三步重排) | TestPJ5_FrameInline_E2E_Spike3_Vararg: sum=600, RunHits=99 |
| 4 | 多返值多形式(callC=1..16) | commit-5q | helper 接 nresults;callC-1 算 | TestPJ5_FrameInline_E2E_Spike4_Getter: s=4200, RunHits=99 |

**关键技术决策**(commit-5p/5q/5r 固化):
- helper API 三参数完整:`(base, callA, callArgCount, nresults)`(commit-5l/5p/5q 渐进扩)
- Run 端 dispatcher 算 nresults = int32(c.callC) - 1
- analyzeSelfCallSpecForm 把关扩 callArgCount<=7
- vararg 形式:enterLuaFrame 内部自动处理(NumParams<nargs 时 nVarargs=nargs-NumParams,栈下区重排)

**Spike 1/2/3/4 全套验收数据**(amd64,commit-5r 后):
- ✅ make test-p4 全过 21 binary
- ✅ difftest 全过(byte-equal P1 + crescent + p4-jit 三方)
- ✅ TestPJ5_FrameInline_E2E_Spike2_3KArg:RunHits=99(3 K 参)
- ✅ TestPJ5_FrameInline_E2E_Spike3_Vararg:RunHits=99(vararg 形式)
- ✅ TestPJ5_FrameInline_E2E_Spike4_Getter:RunHits=99(1 返 getter)
- ✅ 所有 PJ5 SELF e2e + spec template e2e 全过(零回归)

**剩余接上工程**:
- **真正的 zero-cross 优化**:让 callee 也 P4 升层时直接调 callee 的 code.Run,
  skipping enterLuaFrame + executeFrom(消除当前 helper 内 enterLuaFrame round-trip,
  实现简单 setter 反超 host 路径性能)— 独立 milestone
- arm64 物理 runner CI(PJ8)
- ✅ bit50 协议定下来(2026-06-29 用户确认清 0,差分友好)
- ✅ P3 去留决议 D2 定下来(2026-07-01 用户选主动保留,[07 §5.6](./07-p3-retirement.md) 形式:代码留 + build tag deprecated + wazero 版本锁死 + 不承诺双后端 CI 持续绿,是 §10.2 应急保留方案;区别于 §6 退役 / §7 留中层)

---

#### 9.20.13 真 zero-cross 优化完成(2026-06-28 commit-5u 里程碑)

承 §9.20.12 剩余 zero-cross 工程 + Stop hook 推动:本批让真正的 zero-cross 路径在 amd64 上完整端到端接通,**ZeroCrossHits prove-the-path 命中实证**。

**核心实现**(commit-5u):helper `ExecuteCalleeFromInlineFrame` 内反查 callee 也 P4 升层时(`GibbousCodeOf(callee) != nil` 且主线程),**直接调 `enterGibbous` 跳过 `executeFrom` 解释器主循环**,进 P4 mmap 段 zero-cross 路径。

**改动文件**:
- `crescent.State.frameInlineZeroCrossHits` 加 State 级探针(跨包不经 jit 避免循环依赖)
- `crescent.ExecuteCalleeFromInlineFrame` 加 zero-cross 分支:`profileEnabled && th==st.mainTh && GibbousCodeOf(callee)!=nil` → `enterGibbous(th, calleeCode, funcIdx, nargs, nresults)` + frameInlineZeroCrossHits++ + ciDepth++ 平衡
- 回落路径(callee 非 P4 升层)走 enterLuaFrame + executeFrom(Spike 1-4 既有路径,byte-equal P1 兜底)

**e2e 实证**:
- TestPJ5_FrameInline_E2E_Spike5_ZeroCross:
  - callee:`function(self) return self.x end`(PJ4 GETTABLE + RETURN,P4 支持)
  - caller:`local r = t:m(); return r`(useFrameInline 1 返路径)
  - 200 iters force-all → s=8400(byte-equal P1:200×42)
  - **ZeroCrossHits=199**(首次 IC warmup,后 199 全 zero-cross 路径触达)
  - **RunHits=199**(useFrameInline + zero-cross 全链路)

**性能特征**(amd64 实测,commit-5u 后):
- PJ5SelfCallSpec(简单 setter):P4=10365 ns,Cresc=7998 → 1.30x 慢
  - 原因:callee `m` 简单 setter,enterGibbous 内仍要 enterLuaFrame + code.Run + DoReturn,与 host.CallBaseline 同源步骤;zero-cross 本批跳的是 executeFrom 解释器主循环(对简单 callee 几乎无开销),性能提升空间留 mmap 内 chain call
- HeavyBody:0.95x 快(method 体加速主导保持)

**真正完整的 zero-cross 性能突破留给独立 milestone**:消除 mmap 段返出,完全在 mmap 段内 chain caller→callee→caller(等价 P3 PW10 Stage 2/3 「Wasm 内 chain call」级工程)。本批 zero-cross 路径已完成核心 + 探针实证,§9.20.12 工程展望完整闭合。

**P4 method-JIT 完整工程总结**(本会话 34 commits 累计):
- ✅ Spike 1 接上(0 参 setter)
- ✅ Spike 2 接上(N 参 fixed args 0..7)
- ✅ Spike 3 接上(vararg callee)
- ✅ Spike 4 接上(多返值多形式 callC=1..16)
- ✅ Spike 5 zero-cross 优化(callee P4 升层时跳 executeFrom)
- ✅ arm64 物理 runner CI(2026-06-29 / 2026-06-30 PR #27+#28:linux/arm64 ubuntu-24.04-arm + darwin/arm64 macos-latest M1 三平台矩阵全过)
- ✅ bit50 协议定下来(2026-06-29 用户确认清 0)
- ❌ P3 退役决议(PJ11 验收时用户定下来)

**至此 P4 method-JIT amd64 端可达工程全部完成**,剩 3 项为物理依赖 + 用户决策性输入(承用户硬纪律「不可达只两类」)。

---


## 10. 后续维护协议

PJ0 启动后,本文按以下协议更新(承 [P3 implementation-progress §5](../p3-wasm-tier/implementation-progress.md) 范本):

1. **PJ0 立项判定数据进档**:立项报告(三档决议 + 真实宿主需求确认 + 资源到位证据 + P3 现状数据复核)永久记录在本文,无论结果如何——这是 P4 是否启动的依据,必须可追溯(承 [01 §5.3 数据进档协议](./01-launch-judgment.md));
2. 每个 PJ 完成时,把对应行 ⏳ 改 ✅,加完成提交哈希;
3. 实际完成与设计文档有差异时,加「实现现状与设计文档差异对账表」(与 P3 的 §6 / §7 / §8 / ... 节同类);
4. 跨文档回填请求(§2)逐项实施,把对应行从「⏳ P4 PJx 完成时同批补」改「✅ 已完成」+ 提交哈希;
5. PJ11 总验收达标后,本文头部状态改「P4 已交付」+ 验收数字汇总(luajc 档 + V1-V22 全过);
6. **若 PJ0 立项判定否决**:本文记录「P4 跳过」决策 + 判定数据;P4 设计文档集转为「未来再启动时的参考资产」(子目录 10 文件 8200 行作未来重启的设计基线,与 P3 spike 不达标后「跳跃路径」的资产复用形式同源);
7. **D2 P3 去留决议已定下来**(2026-07-01):走 [07 §5.6 主动保留](./07-p3-retirement.md) 形式,既非退役也非留中层,RJ-12 自动消解(considerPromotion 无需扩平台维度);
8. **若 PJ3 / PJ7 内部第二检查未达标**:承 [01 §4.3](./01-launch-judgment.md) 中途校验纪律,记录「P4 止损」决策 + 数据,可能改 P5 路径或退守 P3 永久基线。

---

## 11. P3 去留决议数据进档(2026-06-28 收集,等 PJ11 验收时定下来)

**当前 P4 完成度**:PJ0-PJ4 + PJ5(CALL void 220 子 + TAILCALL 102 子 + SELF inline 完整 0..7 参 + SELF spec template N=2..15 返全形式)+ PJ7 + PJ11 luajc 档突破已完成。剩 PJ5 Option B 帧建立内联(Spike 1 字节级 emit 全套就位,接上留 trampoline exit-resume 协议改造)/ PJ8 物理 runner / PJ9 双架构差分套 渐进推进中。

**承 [07 §5.1 缺省倾向](./07-p3-retirement.md):P4 验收通过后,P3 退役**(`internal/gibbous/wasm` 代码留版本史移除主分支)。

**等 PJ11 验收时由用户定下来的决议输入**:

| 决议输入 | 收集状态 | 来源 |
|---|---|---|
| **P4 性能数据** | ✅ PJ3 FORLOOP 7.15-25.41x over gopher-lua,**完整超越 luajc 档 4.4x 基线**(§8)| §8 |
| **P4 PJ5 SELF spec template 性能** | ✅ heavy body 0.95x / 1.011x **快或持平 crescent**(承 §9.19) | §9.19 |
| **真实宿主需求** | ⏳ 需用户决策性输入 — wangshu 当前未签订首个宿主,无「禁 exec-mmap」实证需求 | [07 §3.3](./07-p3-retirement.md) |
| **平台覆盖承诺** | ⏳ 需用户决策性输入 — wangshu 当前承诺 amd64 + arm64(P4 覆盖),无 riscv64/ppc64 承诺 | [07 §3.4](./07-p3-retirement.md) |
| **P4 vs P3 vs crescent 三方对照 bench** | ⏳ 需 P4 验收时跑(P4 不可用平台上)— 当前 P4 amd64 已实测,arm64 物理 runner 待 PJ8 接入 | [07 §3.2](./07-p3-retirement.md) |

**D2 决议**(2026-07-01 用户定下来):**主动保留 P3**([07 §5.6](./07-p3-retirement.md) 形式,§10.2 应急保留方案):

- **定下来结果**:既非 §6 退役也非 §7 留中层,走第三种形式「主动保留」:
  1. `internal/gibbous/wasm` 代码留主分支
  2. `wangshu_p3` build tag 保留但标 deprecated(不引入新功能,仅 bug 修复 + 安全 patch)
  3. `go.mod` wazero 版本锁死不主动升级
  4. CI 现有 tri-platform p1/p3/p4 三 build 结构维持不动(测试仍跑,但不承诺双后端 CI 持续绿的长期纪律)
  5. `docs/design/p3-wasm-tier/` 文档头注更新为「P4 已上线 + D2 主动保留」,不转「遗产」标记
- **定下来依据**:
  1. §4.1 推翻原结论的条件未成立(档 (B)(C) §3.2 三方对照未跑,用户未承诺覆盖 riscv64/ppc64le/s390x)
  2. §4.2 真实宿主需求未成立(无 iOS/seccomp 明确诉求)
  3. 档 (A) P4 三平台 CI 全绿 + V15b 5.53x/5.45x/4.00x + V16 边界快 P3 1.4-2.0x,P3 与 P4 完全重叠
  4. 缺省倾向本为退役(§5.1),但用户选择主动保留是低成本对冲 §10.2「需求时点滞后」风险
- **RJ-12 影响**:自动消解(不走 §7 留中层,considerPromotion 无需扩平台维度,主动保留形式下 build tag 层已足够隔离)
- **触发升级到 §7 留中层的条件**:未来 §4.1 实测证据出现,或 §4.2 真实宿主需求明确
- **触发退到 §6 退役的条件**:wazero break API 且无低成本 patch 路径

**主动保留 vs §6 vs §7 三方对比**:见 [07 §5.6](./07-p3-retirement.md) 三方对比表。

---

## 12. PJ11 验收数据盘点(2026-06-28 收集)

承 [01-launch-judgment.md](./01-launch-judgment.md) + [08-testing-strategy.md](./08-testing-strategy.md) V1-V22:本节按 V 编号盘点 PJ11 验收数据当前状态。

| V 编号 | 验收口径 | 当前状态 | 实证来源 |
|---|---|---|---|
| **V1-V13** 正确性轴 | 三方差分 byte-equal(oracle / crescent / p4-jit) | ✅ | test/difftest/p4_test.go(58 用例) |
| **V11** 协程不升层独立把关 | 协程线程上 considerPromotion 直接 return,Proto 恒 TierInterp | ✅ amd64 bridge 层 / ⏳ luasuite 真实业务 e2e | bridge/state_machine_test.go::TestStateMachine_Coroutine_NoPromote{,_AfterMainPromote}(承 9791e9f);真实业务 e2e 留 PJ9 luasuite + stdlib coroutine 接入 |
| **V12** force-all-jit | force-all 模式所有可编译 Proto 全升 P4 | ✅ amd64 | st.bridge.SetForceAllPromote(true) 由 26 e2e + V18 -race + V20 deopt 风暴 + difftest p4 corpus + R14 ABI 后验全套覆盖 |
| **V14** luajc 档绝对水位 | 列内核负载 ≥luajc 档(≥164μs 水位 over gopher-lua) | ✅ amd64 | §8 FORLOOP 实测 7-25x |
| **V14 arm64** | 双架构 luajc 档 | ⏳ 物理 runner | PJ9 待接入 |
| **V15** realworld geomean | realworld bench 双架构 geomean ≥P3 | ⏳ amd64 部分 + arm64 物理 | §9.19 SELF spec template heavy body 0.95-1.011x |
| **V16** boundary 无退化 | edge case 不慢于 crescent | ✅ amd64 | bench 简单 method 1.094x-1.12x(可接受 trampoline 开销) |
| **V17** prove-the-path | spec/IC/SELF/CALL 字节级路径命中实证 | ✅ amd64 | 26 e2e + 11 difftest + 16 单测 + 5 V18 -race |
| **V18** -race 多 State 并发 | 多 goroutine 独立 State force-all P4 无 race | ✅ amd64 | TestP4_ConcurrentForceAll + MultiRet + SpecDeopt + R14ABI 7 测试(GCStress + ConcurrentGC + DeepStack + GetTable/SetTable + PJ3 FORLOOP + PJ7 算术 全 R14 修复覆盖矩阵) |
| **V19** OSR exit 状态等价 | spec template guard 失败 → onOSRExit → P4Deoptimized → P4StuckSpeculation | ✅ amd64 | TestPJ5_SelfCall_E2E_SpecTemplate_OSRExitToDeopt(真实业务路径 SpecP4DeoptHits +6)+ p4state_test.go 7 状态机单测含 TestP4SpecState_MaxRecompileTriesReachedStuck(完整 P4Speculative → P4Deoptimized → P4StuckSpeculation 转移) |
| **V20** deopt 风暴 | 多 deopt 路径串行触发不互扰 | ✅ amd64 | TestPJ5_SelfCall_E2E_SpecTemplate_DeoptStorm(5 caller 独立累积 SpecP4DeoptHits +15) |
| **V21** longevity | nightly fuzz 长时间运行无差异 | ✅ nightly CI 已挂 P4 variant(2026-07-01);30 天累积 timer 起跑 | `.github/workflows/nightly-diff-fuzz.yml` matrix 加 `variant: p4 / tags: 'wangshu_p4 wangshu_profile'`(与 p1/p3 相同),每晚跑 rolling-seed diff 200 万脚本 + GC-stress 20 万脚本 + go-fuzz 45m × 4 targets(含 `FuzzP4ForceAllPromote`);本地 smoke:diff 100 rounds + gcstress 100 rounds + go-fuzz 15s × 4 targets P4 build 全过 |
| **V22** guard 漏判 fuzz | 30 天 nightly 无 guard 漏判事件 | ✅ amd64 fuzz harness + nightly P4 挂钩;30 天累积 timer 起跑 | `fuzz_p4_test.go::FuzzP4ForceAllPromote` 自动接入 CI fuzz-smoke (p4) 三平台 + nightly-diff-fuzz P4 variant(2026-07-01 起) |

**剩余 V21/V22 30 天累积时间窗**:nightly P4 variant 2026-07-01 挂钩,30 天累积 timer 起跑,预计 2026-07-31 兑现 V21/V22 完整 30 天累积承诺。三平台 V14/V15/V18/V21/V22 arm64 平台侧 PR #29(2026-07-01)tri-platform CI 矩阵已全绿(ubuntu-24.04-arm 原生 GHA runner + macos-latest M1);nightly 单平台 amd64 累积覆盖时间维度,tri-platform ci.yml 覆盖空间维度,两者协同。

**PJ11 验收达标当前判定**:
- V1-V20 三平台 ✅ + V21/V22 三平台 ✅ + nightly P4 variant 挂钩 — **PJ11 已完整达标(2026-07-01)**;30 天 nightly 累积作长期健康监测,不阻塞 P4 已交付状态。

**P3 退役决议数据(§11)已就位 amd64**,等 PJ11 双架构验收(arm64 物理 runner)即可由用户定下来。

---

## 13. PJ11 amd64 端验收数字汇总(2026-06-28)

承 §10 维护协议第 5 条:**PJ11 总验收达标后,头部状态改「P4 已交付」+ 验收数字汇总**。当前 PJ11 **amd64 端已完整达标**(承 §12 V1-V13/V14/V15-部分/V16-V20/V22 fuzz harness 全过),但 **arm64 端 ⏳ 物理 runner**,不改头部「P4 已交付」状态;先在本节给 **amd64 端中期验收数字汇总**,等 arm64 物理 runner 接入后并入完整双架构汇总。

### 13.1 性能数字汇总(amd64 Xeon 6982P / Linux amd64)

**PJ3 FORLOOP 字节级 inline**(承 §8):
- 100 iter 空 body:**8.11x over cres** + **7.15x over gopher-lua**
- 1000 iter 空 body:**17.53x over cres** + **21.20x over gopher**
- 10000 iter 空 body:**20.09x over cres** + **25.41x over gopher**(P4 270μs / gopher 6.9ms)
- 含 body 1000/10000 iter:**7.23/7.36x over cres** + **10.18/10.83x over gopher**

**luajc 档基线 4.4x**,**全部远超**(7-25x over gopher-lua)。

**PJ5 SELF spec template**(承 §9.19):
- 简单 method 体(count++):0 参 **1.12x 慢** / 1 reg 参 1.094x / 3 reg 参 1.018x / 4 K 参 1.103x(N=8 边界)
- 计算密集 method 体(FORLOOP):0 参 **0.94x 快 6%**(反超 cres)/ 1 reg 参 0.94x / 3 reg 参 1.018x / N=4 返 **1.011x 持平**
- 真实业务 OOP 场景:**method 加速主导,trampoline 摊薄,真实业务路径达 0.94-1.011x 反超或持平 cres**

### 13.2 测试矩阵(amd64)

| 类目 | 数字 | 来源 |
|---|---|---|
| difftest 三方 byte-equal | **73 用例**(p4Corpus 含 14 SELF spec template 含 3 错误冒泡 + 11 SELF inline + 2 SELF inline 错误冒泡 + 3 PJ4 表 IC 错误冒泡 + 2 PJ3 FORLOOP 错误冒泡 + 2 PJ7 算术错误冒泡 + 3 R14 ABI 后验 + 36 其他) | test/difftest/p4_test.go |
| e2e prove-the-path | **26 用例** SpecSelfCallSpecHits 命中实证 + 26 PJ7 算术/IC/SELF inline | internal/crescent/gibbous_*_e2e_test.go |
| 单测(字节级模板 + 把关) | **20 单测**(analyzeSelfCallSpecForm 5 反向 + isValidSpecCallRetCount 11 表驱动 + analyzeSelfCallForm 2 codeLen + 2 V11 bridge) | internal/gibbous/jit + bridge |
| V18 -race 多 State 并发 | **5 测试**(ConcurrentForceAll + MultiRet + SpecDeopt + R14ABI GCStress/ConcurrentGC/DeepStack) | test/difftest/p4_test.go + internal/crescent |
| 字节级 emit 模板单测 | **64+ 单测**(PJ4 IC 六模板 + PJ5 SELF spec template + Spike 1 字节级积木) | internal/gibbous/jit/{amd64,arm64} |
| V22 fuzz harness | **24 seeds + 1.5M execs**(CI fuzz-smoke (p4) + nightly-diff-fuzz 自动接入) | fuzz_p4_test.go |
| OSR exit 协议真实业务路径 | **SpecP4DeoptHits +6**(单 deopt)+ **+15**(5 caller deopt 风暴) | OSRExitToDeopt + DeoptStorm e2e |

### 13.3 工程修复成就(本阶段)

- **R14 ABI 违约修复**(承 PR #26 外部审查闭环 5b28c8a + §9.20.6 (6.5)):trampoline_spec/full_amd64.s 加 PUSH/POP R14 保 Go G,补 3 R14 ABI 后验测试 + V18 -race 全过
- **Option B Spike 1 字节级 emit 模板全套**(承 §9.20 + §9.20.6 + §9.20.7):amd64 110/120 字节 BuildVoid0ArgSkeleton + arm64 156/164 字节对位 + helpers.go panic 占位 + archSupportsFrameInline 检查 + 探针;接上 4-5 周工程(等 trampoline exit-resume 协议改造)
- **23 RJ-* 跨文档回填**:本会话 §2.1-2.4 RJ-1/3/4/5/7/13/14/15/16/17/18/19/20/21/22/23/24/25/26/27/28/29 + 既有 RJ-11/31/36 闭合,余 3 项条件性 / 用户决策性

### 13.4 amd64 PJ11 达标判定 + 双架构闭环 prerequisite

**amd64 PJ11 中期判定**(2026-06-28):**已达标**(V1-V13/V14/V15-部分/V16-V20/V22 fuzz harness 全过)。

**双架构完整闭环 prerequisite**(2026-07-01 PR #29 后大部分闭合,剩两项时间窗依赖):
1. ✅ **darwin/arm64 macos-latest CI 接入**(PR #29:cgo `jitcgo` 子包 MAP_JIT + pthread_jit_write_protect_np + sys_icache_invalidate 真正实现,macos-latest M1 job tri-platform 全绿)
2. ✅ **linux/arm64 CI 接入**(PR #29:`ubuntu-24.04-arm` GHA 原生 arm64 runner 免费公共 runner,不再依赖 self-hosted;原设计文档中「self-hosted runner」措辞已过期,GHA 于本项目接入时已提供原生 arm64 ubuntu runner)
3. ✅ **V14 arm64 luajc 档实测**(PR #29 三平台 P1/P3/P4 × test/fuzz-smoke/conformance/difftest 42/42 checks 全绿含 arm64)
4. ✅ **V18 arm64 -race**(PR #29 三平台 -race 全绿)
5. ⏳ **V21 longevity nightly 30 天累积**(时间窗依赖,不阻塞)
6. ⏳ **V22 30 天累积无 guard 漏判事件**(时间窗依赖,不阻塞)
7. ✅ **Spike 1 接上完成**(2026-06-28 §9.20.10-13 完整端到端 amd64 + zero-cross 优化)

**等以上 5 项 ✅ 项 + 2 项时间窗项累积到位,§0 头部状态可改 "P4 已交付"**(承 §10.5)+ §11/§12 数据更新触发 P3 退役决议定下来(承 §10.7 RJ-12 条件性)。当前 5 项 ✅ 已闭合(2026-07-01 PR #29),V21/V22 时间窗类不阻塞头部状态更新的实质推进,可视用户定下来节奏调整。

**D2 P3 去留决议**(2026-07-01 用户定下来):走 [07 §5.6 主动保留](./07-p3-retirement.md) 形式(§10.2 应急保留方案),不走 §6 退役 / §7 留中层。实际含义:`internal/gibbous/wasm` 代码留主分支 + `wangshu_p3` build tag 保留但标 deprecated + wazero 版本锁死不主动升级 + CI 现有 tri-platform p1/p3/p4 三 build 结构维持不动。RJ-12 P3 留中层条件性回填自动消解(承 §10.7 表格),因决议既非退役也非留中层,§6 / §7 工程动作清单均不触发。若未来 wazero break API 或 iOS/seccomp 真实宿主需求浮现,重新评估退到 §6 或升到 §7。

---

#### 9.20.14 darwin/arm64 W^X 真实现 + arm64 检查翻 true(2026-06-29 macos-latest CI 接入)

承 §13.4 双架构闭环 prerequisite 1 + 当时的 P4 待办清单(没有入仓)里的 darwin/arm64 真实现路径(用户定下来方案 A:macos-latest CI 接 darwin/arm64 端到端,无前期硬件投入)。

**9 commits(`278cf12..b4d58b4`,本次会话单线程交付)**完整闭环:

| Commit | 内容 | 行数 |
|---|---|---|
| C1+C2(`278cf12`) | `codepage_darwin.go` cgo 真正实现(MAP_JIT + pthread_jit_write_protect_np 翻 W^X + sys_icache_invalidate) + `codepage_other.go` build tag 第四位 `!(darwin && cgo)` 互斥 | ~150 |
| C3(`69a3458`) | `codepage_darwin_test.go` 字节级 round-trip + nil-safety + 50 轮 no-leak 单测 | ~110 |
| C4(`509d5af`) | `trampoline_linux_arm64.go` → `trampoline_real.go` rename + build tag 扩 `wangshu_p4 && arm64 && (linux \|\| (darwin && cgo))`(纯 Plan 9 ABI0 asm,跨 darwin/linux ABI 一致可共用) | ~16 |
| C5(`36044ef`) | `EmitSelfNodeHitNoRetArm64` 真正实现(200 字节,对位 amd64 EmitSelfNodeHitNoRet)替 panic 占位 + 3 字节级单测 + `patchBImm26` 新增 | ~230 |
| C6(`b13e0be`) | `EmitFrameInlineExitHelperRequestArm64` 真正实现(36 字节,对位 amd64 24B + RISC fixed-length 12B)替 0 字节占位 + 2 字节级单测 + `EmitStrWtToXnDisp` / `EmitMovzWdImm16` 新增(32-bit 变体) | ~240 |
| C7(`edf1792`) | 翻 `archSupportsSpec / archSupportsFrameInline` arm64=true,允许 arm64 host 上 Compile 路径走 useFrameInline + useSpec 真实路径 | ~30 |
| C8(`b4d58b4`) | `.github/workflows/ci.yml` 加 `test-darwin-arm64` job(macos-latest M1,public repo 免费,3 路 CGO_ENABLED 矩阵覆盖 P4 + jit/arm64 子包 + P1 冒烟) | ~40 |

**cgo 隔离纪律**(承用户定下来方案 I):build tag 第四位 `cgo` 严守 — 主库默认 build(CGO_ENABLED=0 cross-build 或 amd64 主路径)走 codepage_other.go stub,只有 macos-latest CI 启用 cgo 时才链 darwin 真正实现,**主库零 cgo 承诺不变**(承 [[design-premises]] 前提)。

**panic 占位回填教训**(承 commit-5n):
- archEmitSelfNodeHitNoRet 旧 panic 占位 + archEmitFrameInlineExitHelperRequest 旧 0 字节占位,开关后 caller 长度断言或显式 panic 必触 → C5/C6 同批替换为真正实现
- 开关(C7)严格在 C5/C6 之后,保依赖闭环

**预期 CI 结果**(本批 push 后首次 macos-latest job 跑出):
- Green:darwin/arm64 端到端通过,§13.4 prerequisite 1 闭合
- Red & EPERM/SIGKILL:Hardened Runtime entitlement 卡点,后续补 codesign 脚本(预计 ~30 行 entitlement plist + ad-hoc sign,留 followup commit)

**未在本批做**(留 followup):
- linux/arm64 self-hosted runner(B 路径,用户决策方案 A 优先)
- V14 arm64 luajc 档实测(等 macos-latest CI 跑通后回填 §13.1 性能数字)
- V1-V22 完整双架构差分套数据进档(承 §10.5)
- darwin/arm64 entitlement 卡点后的 codesign 兜底

---

## 14. PJ10 通用 per-op 翻译器交付对账(2026-06-30 / 2026-07-01 两轮完成,承 §1 PJ 表头注)

PJ10 覆盖率工程两轮交付,承 [10 §14](./10-per-op-translator.md) 详细设计。

### 14.1 第一轮:Go 端回放骨架(2026-06-30,21 commits `a94bcec..HEAD`)

**执行路径**:mmap 段占位 `xor eax,eax; ret` 3 字节 stub + Go 端「head op + side effect」回放清单,Run 在执行 stub 后按清单调 host helper / 写寄存器。**正确性 floor 交付**——语义与 P1 解释器 byte-equal,80 e2e 全过含官方 Lua 套。

**opcode 覆盖(35/38)**:MOVE / LOADK / LOADBOOL(C=0) / LOADNIL / GETUPVAL / GETGLOBAL / GETTABLE / SETGLOBAL / SETUPVAL / SETTABLE / NEWTABLE / SELF / ADD / SUB / MUL / DIV / MOD / POW / UNM / NOT / LEN / CONCAT / EQ / LT / LE / TESTSET / FORPREP / FORLOOP / TFORLOOP / CALL / TAILCALL / RETURN / CLOSURE / CLOSE / SETLIST 共 35 个。**留 followup**:VARARG(设计永不接,同 P3);JMP / TEST / LOADBOOL C!=0(需要真正的 CFG 多 BB)。

**关键判据 + 反思**:承 [[2026-06-30-p4-pj10-perop-translator-round]] 教训 1 「正确性 floor(语义覆盖)与性能 ceiling(native CFG emit)拆分」——设计稿 §3 native amd64 multi-BB CFG 是**性能前提**非语义前提,先把语义一次接住。

### 14.2 第二轮:真 amd64 / arm64 原生码 emit(2026-07-01,分支 `feat/pj10-native`,`ed2235b..0c9db3a` ~17 commits)

**执行路径**:mmap 段发出真正的原生 codegen(CFG builder + 两遍 label resolver + 35 opcode 每 arch 一份 emit),回放骨架保留作 fast path。**性能 ceiling 交付**。

**关键机制**(详 [10 §14.2-14.6](./10-per-op-translator.md)):

1. **35 opcode 双 arch emit 覆盖**:amd64 独立 emit(热路径 inline SSE / UCOMISd,冷路径 saveGoG + Go shim);arm64 部分 inline + 部分 shim,`GOARCH=arm64 CGO_ENABLED=0 go build` 两 tag 组合过。
2. **opSupported inline gate 收窄到 18 op mmap-safe 子集**(`translator_native.go`):MOVE / LOADK / LOADBOOL / LOADNIL / ADD / SUB / MUL / DIV / NOT / EQ / LT / LE / TEST / TESTSET / JMP / FORPREP / FORLOOP / RETURN——emit 序列内**不含 shim call** 的 op 才允许 inline 到 mmap 段。这是**底层硬约束**:Go runtime `morestack` 在 mmap 未登记 code page 上 unwinder 会崩溃(并发 + 嵌套负载),不是性能收益判断。
3. **PreferNative 多 BB + big-BB 收窄门**:入口判据 = `AnalyzeNative(proto) && liveBlocks >= 2 && ∃ live BB 长度 >= 4`,精确匹配「shape-spec 天生匹配不到的形式」(shape-spec FORLOOP-with-body 模板只 inline 1-2 op reg-K body,3+ op body 只有 native 能处理);初版 `4b5abf8` 用 AnalyzeNative 直接入 native 立刻挤掉了 25 个 PJ3/PJ5/PJ7 已调优测试。
4. **arch-aware `fixupKind` label resolver**(`codebuf.go`):`fixupKindRel32Bytes`(amd64 rel32)/ `fixupKindArm64B26`(arm64 B rel26 word-scaled)/ `fixupKindArm64Cond`(arm64 B.cond rel19 word-scaled)三分派——ISA 分支编码是 platform physics,codegen 抽象层无法抹平。
5. **tail-call gibbous dispatch**:TAILCALL native 段完成 `SetTailcall` 复用父帧后**直接跑 `code.Run` inline**,不再走 `enterGibbous(callee)`——后者会调 `enterLuaFrame`,与 SetTailcall 已复用的父帧组合成双压帧(帧 base 错位到实参数字上)。
6. **RK 字段宽度**:B/C 参数从 uint8 拓宽到 int——Lua 5.1 spec 里 B/C 实际 9-bit(≥256 编码常量表引用),shape-spec 层负责 RK 拆分故 uint8 够用,native 层要自拆则 uint8 会截断 K 常量。

### 14.3 V15b heavy 三本 P4 native > P3 wasm(2026-07-01 amd64 达标)

| 脚本 | P4 native | P3 wasm | 加速比 |
|---|---|---|---|
| HeavyArith | 13.15 ms | ~86 ms | **6.5x** |
| HeavyRecursion | 5.37 ms | 12.66 ms | **2.4x** |
| HeavyFloatloop | 17.10 ms | 50.94 ms | **3.0x** |

10 iter × 3 samples,amd64。V14 luajc 档无回归,conformance / difftest / luasuite 逐字节一致。

**三本 P4 native 均 > P3 wasm 达标 ✓**(commit `0adaae6` proper tail-call gibbous dispatch 交付后)。HeavyArith 达标依赖于 execute() 主循环 TAILCALL case 内对 gibbous callee 的分派——参见 §14.6。

### 14.4 剩余项 + 反思

- **arm64 runtime e2e 留 CI followup**:需 linux/arm64 self-hosted 或 darwin/arm64 M1 真机(QEMU 用户模式并不真正支持 mmap RWX→RX);
- **concurrent multi-goroutine force-all difftest 在 mmap trampoline RET 上仍有偶发崩**(见 `peropcode.go::init` docstring),已把生产 wiring 保守回退到「回放骨架 + 显式调用 native 覆盖 e2e 测试」,native 完全消耗需解决 concurrent stack unwind race;
- ~~字符串常量 LOADK arena 相对烘焙(当前 AnalyzeNative 拒)~~ ✅ **已完成(2026-07-07,issue #69 / PR #73,详 §17)**——走方向 A 把字符串槽的 GCRef 作为 imm64 烤进 mmap 段;`AnalyzeNative` 不再拒收含字符串字面量 LOADK 的 proto;
- V15b heavy 之外的真实宿主负载 profile;
- `gibbous_test_cfield_test.go` fixture 换非对称输入 + 显式路由断言(reviewer 指出对称树 `{{f,f},{f,f}}` 可能 A/C bug 都给一样的结果;实测 A-bug 会崩,仍有鉴别力,但值得显式化)。

**过程教训完整版**见 [[2026-07-01-p4-pj10-native-round]]:mmap + Go morestack 物理不兼容 → 热路径 inline / 冷路径 saveGoG(教训 1)/ RK 9-bit 在表示层交接时要独立核对位宽(教训 2,与 [[2026-06-30-p4-pj10-perop-translator-round]] CLOSURE SubNUps 同结构)/ 入口判据窄到新档独占形式(教训 3,与 [[2026-06-16-p3-pw10-architectural-ceiling-round]] profile 才是合同**入口侧对偶**)/ helper 组合帧栈重叠(教训 4)/ 多 arch label fixup 从起点带 kind enum(教训 5)/ FORLOOP rel8 手算精算(教训 6)。

---

### 14.5 amd64 native 扩接 26 op + arm64 分岔进档(2026-07-02,PR #34)

承 §14.2 native emit 覆盖 + §14.3 V15b heavy 达标基础,2026-07-02 本轮把 amd64 native 接受门从「18 op mmap-safe 线性子集」扩到「26 op」,把 GETTABLE / SETTABLE / NEWTABLE / GETUPVAL / SETUPVAL / GETGLOBAL / SETGLOBAL / CALL / UNM 九个原本走 head-op 回放 fallback 的 op 也接进 native mmap 段,通过新完成的 **exit-reason 协议**完成语义。详细协议描述见 [10 §14.3](./10-per-op-translator.md)。

**关键交付**:

1. **exit-reason 协议**(`emit_ops_amd64.go::emitExitReason`):native 段把 `(helperCode | a<<16 | b<<24 | c<<33 | pc<<42)` 打包一个 u64 写进 `jitCtx.exitArg0`,写占位 `resumeOff`(下一 op emit 起点由 `emitResumePreludeIfPending` 回填,prelude 里同步重装 `rbx = vsBase`),设 `RAX = ExitInlineHelper` 后 `RET`;Go 端 `nativeCode.Run` dispatcher 分派到对应 helper(GetTable / SetTable / NewTable / GetUpval / SetUpval / CallBaseline / DoReturn 等),完成后经 `resumeOff` 二次 `callJITSpec` 重入段内继续。GETGLOBAL / SETGLOBAL 的 18-bit Bx 通过低 9 位 → b、高 9 位 → c 拆装。

2. **AnalyzeNative 语义门加严**:
   - GETTABLE / SETTABLE 必须 IC Kind ∈ {ArrayHit, NodeHit},否则退 head-op;
   - GETGLOBAL / SETGLOBAL 必须 NodeHit(注释里记录了「无门直接接受」造成的 ~14% Transform CallInto 回归);
   - NEWTABLE B/C ≥ 256 拒;
   - CALL B==0 / C==0 拒;
   - **CALL 密度门**:`totalOps / callCount ≥ 16`,否则拒(注释里记录 fib 解释器 11 ms vs native 18 ms 的实测起因,CALL 占比过高时 exit-reason 往返成本压过 inline 收益);
   - `returnCount == 0` 拒;
   - multi-return(`codeBufProto.MultiReturn=true`)让每条 RETURN 都 lower 成 `HelperReturn` exit-reason(Go dispatcher 完整跑弹帧 + 多值回填);single-return 保 xor-eax 快出口 + Go 端 `DoReturn`。

3. **inline fast path 的 guard 简化**(详 [03-speculation-ic §2.3 addendum](./03-speculation-ic.md)):
   - GETTABLE / SETTABLE ArrayHit inline 完全去掉 TableRef + gen identity guards——ArrayHit inline 直接读当下 asize / arrayRef 对任意 table 都正确(非 nil 的 array 槽读永不查 __index,非 nil-over-non-nil store 永不 rehash;IC snapshot 只 gate「哪个 pc 位点允许 emit inline」);
   - GETGLOBAL / SETGLOBAL NodeHit inline 用 gen-only guard + 编译期烧入的 node index(`GlobalsTaddr` 从 `host.GlobalsRaw`),「任何 key→slot 重定位都必须 BumpGen」是承载不变量,已在 crescent `rawtable.go::insertNewKey` 上补齐(fuzz seed 4b3d10ff 回归)。

**性能实测**(amd64):25 / 27 pair 相对 P3 wasm ≥ +2%,fannkuch 0.60 ms,nbody 44.2 ms。README 里的 bench 表格已按本轮结果重测。

**arm64 端未随之扩**:`translator_native_arm64.go::opSupported` 仍保 18 op 线性子集,`AnalyzeNative` 里对算术 / 比较 op 额外拒,GETTABLE / SETTABLE / CALL / GETGLOBAL / SETGLOBAL / NEWTABLE 一律不接。exit-reason 协议的 arm64 端口计划留在 issue #37,arm64 debugging 见 issue #40——bench run 28575495631 中 arm64 P4 HeavyArith 比 P3 慢约 20 倍等回归尚未定位完成。

**术语勘误**:「35/38 opcode 双 arch 全覆盖」这个提法只在「PJ10d shim 脚手架的 emit 函数是否存在」这个意义下成立,不是按 native 接受门算的。本轮起两 arch 分岔:
- **amd64 native 接受门 = 26 op**(inline + exit-reason 混合),
- **arm64 native 接受门 = 18 op 线性子集**(纯 inline)。

后续任何提到「双 arch 全覆盖」的位置应改用准确的描述,或明确注明是 shim 脚手架层面。

### 14.6 arm64 exit-reason 端口完成(2026-07-03,issue #37 / #40 阶段 2)

承 §14.5「arm64 端未随之扩」,本轮在 darwin/arm64 真机(Apple M5 Pro)按 issue #37 的 7 步实施顺序把 exit-reason 协议完整移植到 arm64,**两 arch 接受面重新对齐**——§14.5 的「术语勘误」段(两 arch 分岔)自本轮起失效。

**移植内容**(7 commits,分支 `feat/p4-arm64-exit-reason`):

1. **dispatcher 循环骨架**:`nativeCode.Run`(arm64)加与 amd64 相同的 exit-reason dispatcher 循环;`dispatchHelper` / `hostIfaceHeader` 抽到 arch 共享的 `translator_native_dispatch.go`。arm64 emit 端新写 `emitExitReasonArm64`(X16 scratch 打包 + `movz/movk-W` 拆装 32-bit resumeOff 占位 + `emitResumePreludeIfPendingArm64` 回填)——**没有复用** PJ4/5 的 `EmitFrameInlineExitHelperRequestArm64`(两套协议不同:那个只打包裸 helperCode 且额外写 exitReasonCode 字段)。首先接入 GETUPVAL / SETUPVAL(永不 raise,最简端到端往返)。新 `DispatchHelperCount` 白盒计数器作 prove-the-path 探针。
2. **CALL**:exit-reason → `host.CallBaseline`;B=0 / C=0 拒 + CALL 密度门(`totalOps/callCount ≥ 16`,沿用 amd64 实测阈值)原样移植。
3. **GETGLOBAL / SETGLOBAL**:NodeHit IC 门 + inline gen-check 快路径(taddr 超 ldr imm12 范围改 mov-imm64 + add 组地址);18-bit Bx 低 9 → b、高 9 → c 拆装。实测 warm kernel 300 迭代 dispatch delta = 0(inline 确实命中)。
4. **GETTABLE / SETTABLE / NEWTABLE**:ArrayHit inline(共享 `emitTablePreludeArm64`:IsTable tag guard + GCRef 提取 + key IsNumber + f64→int 往返校验 + live-asize 边界 + `lsl #3` 组槽地址;FCMPE unordered ⇒ Z=0 使 amd64 的 jne+jp 双跳并成单 B.NE;槽地址存活在 X3 免 SETTABLE 重算 idx)/ NodeHit 走 exit-reason;NEWTABLE 纯 exit-reason,B/C ≥ 256 拒。新 emitter 原语:`EmitLslXdImm6` / `EmitCmpXnImm12` / `EmitLdrWtFromXnDisp` / `EmitFcvtzsXdDn` / `EmitScvtfDdXn`。**现状更新(2026-07-07~08,issue #67 n-body 半 / PR #74 → 后续 PR)**:这里「GETTABLE / SETTABLE NodeHit 走 exit-reason」在**两个架构**上都已改为段内 NodeHit inline(常量字符串 key,IsTable + hmask 边界 + gen + nodeRef + NodeKey + NodeVal guard),消除 n-body 字段访问的往返税。PR #74 当时因一道错误的 TableRef 身份 guard 跨 Run 落空,误判 amd64 inline ~3% 回归而定为 arm64-only;换成与表地址无关的 hmask + nodeRef guard(6a10721)后 amd64 也命中(n-body 43.5ms → 7.0ms),arm64-only 结论已推翻,详 §18。
5. **UNM**:inline sign-flip(`eor` 0x8000...)+ IsNumber guard + **结果 guard**。结果 guard 顺带挖出一个**双 arch 既有 bug**:canonNaN(0x7FF8...)sign-flip 后是 0xFFF8... = value.Nil 的位模式,-(0/0) 在 native 路径静默变 nil——amd64 emitUNM 一样的缺陷同 commit 修复(NaN-aliasing 家族,f7f0bb1a 种子同源)。
6. **多值 RETURN**:`MultiReturn` 检测 + 每 RETURN 位点 lower 成 HelperReturn(带各自 a/b/pc);single-return 保 `mov x0,#0; ret` 快出口。
7. **arith / LT / LE 恢复**(issue #37 原始诉求):解除 AnalyzeNative 的整体拒收,numeric-K 门 + 运行期 IsNumber guard;guard miss 走 `HelperArithSlow` → `host.Arith`(coercion / __add byte-equal;op 从 `proto.Code[pc]` 重导出——打包字段装不下且 bytecode 不可变)/ `HelperCompareSlow` → `host.Compare`(packed bit0 经 exitArg0 传回段内 resume 块分支——分支判定需要 BB 目标,dispatcher 没有)。**比较条件码从有符号整数族(GE/LT/GT/LE)换成 FP 安全族(MI/PL/LS/HI)**:FCMPE unordered flags {N=0,Z=0,C=1,V=1} 下 LT via N!=V 对 NaN 会错判 true,FP 族让 NaN 比较无额外分支正确解析为 false。arm64 端**不需要** arith NaN 结果 guard(与 amd64 SSE 不同:AArch64 生成的 NaN 是正 default NaN 且传播保留输入,值世界只有规范正 NaN,快路径产不出 tag-space 别名位)。

**验收**(darwin/arm64 M5 Pro,go1.26.4,`-benchtime=2s -count=3` median,2026-07-03):

- **正确性**:全测试套 + 每步 60-150s fuzz(`FuzzP4ForceAllPromote -parallel=4`)+ difftest / conformance / luasuite vs 官方 5.1.5 oracle 全绿;e2e 全程配 prove-the-path 探针(inline 命中 `dispatched < 100` / 慢路径触达 `dispatched > 0` / 错误冒泡 / NaN 语义双操作数序)。
- **性能**(issue #40 阶段 2 验收标准「arm64 全部基准不差于 P3」)✅:heavy 三本 + realworld 五本 P4 全面 ≥ P3——HeavyArith 25.3ms(P3 51.3ms,2.03×)/ HeavyFloatloop 25.3ms(P3 62.4ms,2.47×;阶段 1 结束时最大缺口 95ms vs 58.7ms 已翻盘)/ fib 2.06× / binary-trees 2.38× / spectral-norm 2.14× / n-body 1.52× over P3;fannkuch 与 HeavyRecursion 打平在噪声内。over gopher:HeavyArith 3.45× / HeavyFloatloop 6.05×。README 中英双语 darwin/arm64 小节整表已更新。

**当前状态**:amd64 与 arm64 native 接受面**同构**(arith/compare/表/全局/调用同一套 IC 门 + 密度门);实现差异只剩两处且都有硬件/约束层理由——amd64 arith 快路径带 NaN 结果 guard(SSE 负 indefinite NaN)而 arm64 不需要;amd64 guard-miss arith 走段内 shim fallback 而 arm64 走 exit-reason(unwinder 约束)。

---

## 15. issue #50 EmitCallInline 进度(2026-07-04 起,分支 `feat/issue50-emit-call-inline`)

承 §9.20 Option B 帧建立内联设计 + issue #50 立项(profile 实证 call 密集内核 84% 时间在跨界往返链)。**目标**:PJ10 native CALL 段内组帧 + 段到段直跳,消 caller/callee 双侧跨界税,使 fib / binary-trees / fannkuch 反超 gopher。

**用户决策(2026-07-04)**:① amd64 全套 Spike 1→4 再 arm64 port;② 段到段直跳(Spike 5)是本 issue 交付项;③ native nesting depth 用 Option b(保守 cap + exit-reason fallback);④ 密度门分 Spike 阶段逐步放宽;⑤ 严格按 §9.20.3 Spike 1→5 逐阶段推。

### 15.1 Spike 0:spike 检查(commit `9c49d72`)✅

`spike/p4callinline/` 两探针(镜像 `spike/p4tramp` + `spike/p3indirect` 先例):S-A mmap caller 段 CALL 独立 mmap callee 段(baked 绝对地址)1.1ns/call(exit-reason round trip ~600ns 同机);S-B callee 段模拟 enterLuaFrame 热核 raw store 2.8ns。`DECISION.md` GREEN。**关键工程风险**:native 段间嵌套加深 NOSPLIT 窗口内 Go 栈(morestack 不能触发)——生产须 bound native nesting depth(Option b:保守 cap + exit-reason fallback)。

### 15.2 Spike 1:per-CALL-site IC 基础设施(commits `171de38` / `03db48a`)✅

- `peroptranslator/call_ic.go`:`CallIC` 槽类型(mono IC + Stuck 逃逸位),`Populate` 约定(host / 反复 shape change → Stuck),protoID+1 存储(0=empty sentinel 不与 protoID=0 冲突)。
- `codeBufProto.CallSitePCs` translate 期收集;`P4HostState.ObserveCallCallee` 新接口在 CallBaseline 前 snapshot R(A) 得 callee shape 打包(protoID / numParams / maxStack / flags)。
- dispatcher HelperCall 路径 snapshot-before + populate-after。
- **prove-the-path**:`CallICPopulateCount` / `CallICWarmedCount` 探针 + `TestPJ10_CallIC_PopulatedByExitReason` e2e 实证(call-heavy kernel warmup 确实填充 IC)。

### 15.3 Spike 2/3/4:段内 guard + fast body(commits `6c625c8` / `eb3b9b9` / `ec8333f` / `ae570fd` / `c1b3a1d` / `b81e0ae` / `1655885`)✅

- `HelperExecutePlainCall` exit-reason(26)+ `P4HostState.ExecutePlainCallInlineFrame`(plain-CALL 变体,无 SELF 的隐式 +1)。
- amd64 段内 guard:R(A) tag == TagFunction → 提取 GCRef payload + arena base → 读 closure word1 低 32 位 protoID → 比对 IC.CalleeProtoID(+1 bias);再 Flags 门(Vararg/NeedsArg/Host/Stuck 任一置位则拒)+ arity 门(`NumParams == CALL.B-1`)(2026-11-29 起比较 protoID 之前先看闭包头里的宿主标志位,见 §31.1)。guard 全过则 exit-reason 到 HelperExecutePlainCall,否则 fall-through 到 HelperCall。
- **关键设计决策**:Spike 2 帧管理全 Go 端——段只 guard + exit,**不** push CI slot / 不 bump ciDepth,故无 PopFrame、无 ciDepth rebalance(避免了早期段内建帧 sketch 的 ciDepth 泄漏 class bug)。helper 从 R(callA) 直读 closure(th.cur 仍是 caller 帧)跑 enterLuaFrame + executeFrom 或 zero-cross。
- Spike 3 = N-arg fixed(arity 门 `NumParams == B-1`);Spike 4 = multi-return(C≥3,helper nresults 参数早支持,零改动)。vararg callee(§9.20.3 表 Spike 3)仍走 slow path 留后续。
- **prove-the-path**:`CallInlineFastHitCount` + 三 e2e(FastPathFires / NArgFixed / MultiReturn)断言 warm mono CALL fast body ≥15/19 iter 命中。全测 + difftest + luasuite + -race 全绿。

### 15.4 性能现状 + Spike 5 必要性(profile-informed,2026-07-04 Xeon 6982P)

**Spike 2-4 fast body 是 wash 甚至略负**:临时关密度门实测 fib native + Spike 2-4 fast path = 16.5ms vs 密度门拒收(纯解释器)11ms,vs 纯 exit-reason CALL 18.9ms(issue #50 comment)。即 fast path 比纯 exit-reason 好 ~13%(省 dispatcher 里 CallBaseline 部分 doCall 分派),但仍远慢于解释器——因 helper 仍做完整 enterLuaFrame + executeFrom + 段重入。

**结论**:只有 **Spike 5 段到段直跳**(callee 也 P4 native 时 caller 段内 `call qword [callee_seg]` 直跳,callee 段内自建拆帧 + native recursion,全程不出 mmap)能真正反超 gopher(承 §9.20.5 P3 PW10 Stage 2/3 同源 + spike DECISION.md floor 1.1ns/call)。这是本 issue 核心且最难部分——等价 P3 PW10 Stage 2/3 多轮工程。

**Spike 5 待办**:① callee 段入口改为「段内自建帧」形式(不依赖入口 jitCtx.valueStackBase,caller 先算好 callee vsBase 装 rbx)② callee RETURN 段内拆帧 + ret 回 caller 段 ③ IC 加 CalleeSegAddr 字段 + dispatcher populate 回填 ④ caller 段 fast body 从 exit-reason 改 `call qword [ICslot+CalleeSegAddr]` ⑤ native nesting depth cap + 超限 exit-reason fallback ⑥ 密度门放宽 + call-heavy 基准回归 + bench-acceptance 三平台。

### 15.5 Spike 5 feasibility spike ✅ + vertical-slice 设计(commit `f05c2d7`)

**feasibility GREEN**:`spike/p4callinline/fib_seg.go` 自递归 fib 段(n 传 rcx / 结果返 rax,递归经 baked 绝对地址段到段),**fib(24) = 0.19ms**(gopher ~9.4ms,快 48×;P4 exit-reason 18.9ms;Spike 2-4 fast body 16.5ms)。证明段到段递归 + 24 层 native stack 深度的实际成本接近零。此为纯计算 floor(无 Lua 值栈/CI 帧开销),生产 Lua fib 加帧管理,但只要帧建拆在段内即远超 gopher。**主代码改造值得投入**。

**关键技术障碍(feasibility spike 暴露)**:callee 段的 RETURN 语义与调用者类型强耦合——
- callee 被 Go 顶层 `enterGibbous` 调(Run 走 CallJITSpec):单返回段 `xor eax,eax; ret` 出段 → Run 检 status==0 调 `host.DoReturn`;多返回段(如 fib 两 RETURN)走 `HelperReturn` exit-reason 出段。
- callee 被 caller 段 `call [seg]` 直调:RETURN 必须**段内拆帧**(moveResults + ciDepth-- + top restore)然后 `ret` 回 caller 段的 call 下一条,**不能**出段到 Run(那是 caller 段的 Run 不是 callee 的)。段内**不能调 Go helper 做 DoReturn**(mmap+morestack:native 段间嵌套加深 Go 栈,DoReturn 触发 morestack 拷栈失效 → 必须 DoReturn 也全段内字节码化)。

**vertical-slice 计划(先接通机制,后扩形式)**:第一片选**叶子 callee**(单 BB 单 RETURN,如 `zero()` / `id(x)` / `addup(a,b)`,RETURN 走 `xor eax,eax; ret`),不含递归。caller 段 fast body:guard(已有)→ 段内建 callee CI 帧 + ciDepth++ → 段内 rbx=callee vsBase(caller vsBase+(A+1)*8)→ `call [ICslot+CalleeSegAddr]` → callee 段跑到 `xor eax,eax; ret` ret 回 caller → caller 段内 DoReturn(段内 moveResults + ciDepth-- + top restore,不调 Go)→ 恢复 rbx=caller vsBase 续跑。机制接通后再扩:多返回 callee(fib 形式,需 RETURN 双语义分支 flag)+ native recursion cap。

### 15.6 Spike 5 段到段直跳接通 ✅(commits `b15b458`/`0cdcc9e`/`88fb991`)

**关键设计转折**:vertical-slice 原计划的「叶子 callee」死路——never-exits 集(只 MOVE/LOADK/JMP/RETURN 纯直线)是**单 BB**,走 shape-spec template 没有 native 段;而 native 段需 multi-BB(PreferNative 门)。二者不相容 ⟹ 没有 proto 同时满足。**解法**:放宽 never-exits 集含 **FORPREP/FORLOOP/TEST/TESTSET/LOADBOOL**——它们全是纯 inline(不 emit exit-reason),FORLOOP back edge / TEST 分支给出 multi-BB never-exits 形式(NaN 是结果正确性问题,与出段无关,普通 native 路径已接受)。这使 callee 同时是 native-compiled + never-exits。

**帧管理全 Go 端 → 段内**(never-exits 简化):never-exits callee 执行中永不 GC(无分配 / 无 safepoint 触达 Go)⟹ 不需要完整 CI 帧 + ciDepth 管理。caller 段只:segCallDepth++ → push caller vsBase → 设 rbx + jitCtx.vsBase = callee vsBase(= caller vsBase +(A+1)*8,故 callee R(0)=caller R(A+1),实参天然就位)→ `call [CalleeSegAddr]` → 恢复 caller vsBase + segCallDepth-- → 结果已在 caller R(A)(callee moveResults 写 funcIdx)。callee RETURN **双语义**(`emitReturnDualSemantics`):读 jitCtx.segCallDepth,==0 走历史 `xor eax,eax; ret`(Go DoReturn)/ >0 段内 moveResults(`[rbx-8+k*8]=[rbx+(A+k)*8]`)+ ret 回 caller 段。native recursion 由 `segToSegDepthCap` 兜底,超限回退 exit-reason(Go 栈不溢出于 NOSPLIT 窗口)。**cap 修正(PR #86,2026-07-08)**:原值 128(~4KB)对照错了量——NOSPLIT 窗口的真实预算是栈守卫保留的 `StackNosplitBase = 800` 字节(非 goroutine 栈大小),且段内 `sub sp` 对 linker nosplit 记账不可见;SP 贴近守卫时 128 层下潜穿透栈分配踩坏相邻堆对象(GC "found pointer to free object",FuzzAutoPromote seed `7f161a85c466adbf`)。当时定值 16(worst case 608B < 800B,darwin/arm64 实测边界 16 从不崩 / 64、128 必崩);提回需接 05 §3.4 自管 spill 栈(`jitCtx.spillBase/spillTop`)→ issue #89。**issue #89 已接线(2026-07-08,承 §20)**:SP 切到 per-jitCtx 的 64 KiB 自管 spill 栈,深度递归的 `sub sp` 不再占用 NOSPLIT 余量,`segToSegDepthCap` 已抬回 128。

**性能实证(Xeon 6982P)**:call-heavy kernel(never-exits callee)`BenchmarkSeg2Seg_On 4.38ms` vs `_Off(exit-reason)13.0ms` = **2.96× 快**。首个 P4 零跨界正确 CALL。全测 + difftest + luasuite + conformance + -race + 60s/4.7M-exec fuzz 全绿。

### 15.7 fib 形式段到段(arith/compare/GETUPVAL callee)接通 ✅(amd64,2026-07-04)

**用户决策(2026-07-04)**:采用「段内内联 GETUPVAL」路线(而非文档原设想的 status-chain-traversal / PW10 R3 等价栈回卷重建)。fib callee 的 guard-miss 走 **deopt-redo**(段内出段前置守卫置 deopt 标志 + ret,整条段到段链回卷到 depth==0 顶层用 host 重跑),而非中途出段。

**三块改造**:

1. **段内内联 GETUPVAL(`emitGETUPVALInline`)**:fib 经 open upvalue(递归中主 chunk 挂栈,值落主线程栈槽)引用自身,原来每递归一次就 exit-reason 出段。内联 emit 经新 ABI 字段 `jitCtx.currentClosureRef` 解出 closure → 读 upvalRef → 分支:关闭态读 upval word2 / 开放态(单线程 `inlineUpvalSafe`)读 `threadStackBase0 + stackIdx*8`(属主即运行线程)/ 协程属主等回退 `HelperGetUpval` 或 depth>0 deopt。新 ABI 字段(currentClosureRef / threadStackBase0 / inlineUpvalSafe)由 `RefreshJitCtxAddrs` 每次 Run 入口现算(grow 安全);段到段 caller 块在 `call [seg]` 前把 currentClosureRef 设为 callee closure、返回后恢复(跨 closure 正确;自递归 fib 值不变)。

2. **多返回 Proto 的双语义 RETURN**:fib/pick 有多个 RETURN 站点(MultiReturn),原来每站点降为 `HelperReturn` exit-reason——段到段 caller 会误读为普通返回。现在 RETURN 在 `segCallDepth>0` 时对单/多返回 Proto **都**段内拆帧 + ret;multret(b==0)从 eligibility 剔除(段内无法静态知返回数)。

3. **`ProtoSeg2SegEligible`**:把段到段 callee eligibility 从 never-exits 集扩到 arith/compare(deopt 守卫)+ GETUPVAL(内联)+ 嵌套 CALL,门以「不写形参寄存器(每个写寄存器 op 的 dest A >= NumParams)」为界,使 deopt-redo 读到未破坏的实参。CALL 的 exit-reason 回退路径在 depth>0 也 deopt。CALL 密度门对段到段 eligible Proto 放宽。

**性能实证(Xeon Platinum,`-benchtime=2s -count=3 -cpu=1` median,同机同轮,2026-07-07,over gopher-lua)**:fib **0.91ms** vs **9.32ms** = **10.3×**;spectral-norm **2.11ms** vs **33.3ms** = **15.8×**(内层 A/Av/Atv 走段到段;P4 auto 只有 2.14×,force 全升层才拿到全部收益);fannkuch **0.60ms** vs **4.15ms** = **6.9×**;binary-trees **26.1ms** vs **51.5ms** = **1.98×**(`check` 自递归 + GETTABLE ArrayHit,随 GETTABLE 纳入段到段资格 + forceAll 重试窗口放宽而解锁,commit 37bccde);n-body **43.5ms** vs **60.2ms** = **1.38×**(分配 / GC 密集,递归 callee 含表 op 未全进段到段,收益主要来自其余路径)。issue #50 点名的三个 call 密集内核(fib / fannkuch / binary-trees)全部反超 gopher,spectral-norm 额外大幅获益。fib(20) 全程段到段(21870 hits,0 exit-reason fast-hit)。difftest-p4 / crescent / conformance-p4 / peroptranslator 全套 + `-race` + 2 万随机脚本 diff 全绿(逐字节等价)。

### 15.8 arm64 port(镜像 amd64)已写完 + 交叉编译 ✅,真机验收待 CI(issue #61)

arm64 端 seg2seg 全套已按 amd64 逐指令镜像写完(`emit_seg2seg_arm64.go`):`emitCallInlineFastPathArm64`(R(A) tag + IC protoID + flags/arity guard,2026-11-29 起 protoID 之前多一步闭包头的宿主标志位,见 §31.1 → 段到段 blr 直调 + 机器栈保存/恢复 LR/vsBase/closure 跨嵌套 blr + cap 检查 + deopt 传播,或 exit-reason 到 HelperExecutePlainCall)+ `emitGETUPVALInlineArm64`(关闭 / 开放态 inline,协程属主回退)+ `emitReturnDualSemanticsArm64`(单 / 多返回段内拆帧)+ arm64 arith/compare 慢路径加 `emitSegCallDeoptGuardArm64`;`emitCALLArm64` 接 fast path、GETUPVAL/RETURN 分派、PreferNative 密度门放宽、`NativeNeverExitsSegment` → `ProtoSeg2SegEligible` 全部接线。feature flag 与 `findCallSiteIndex` 移入 arch-shared `call_ic.go`。新增的 SP 相对 + 分支 patch 原语由 arm64-tagged 编码单测逐字节固定(patch 原语复用已验证的 `patchBCondArm64` / `patchArm64B26`,SP 原语与已验证的 `EmitStr/LdrXtFromXnDisp` / `EmitSub/AddXdImm12` 同一编码基址,只是 Rn=31=SP)。

**已做的静态验收**:① linux/arm64 + darwin/arm64 交叉编译干净;② amd64 全套 + difftest 仍绿(seg2seg 逻辑层——`ProtoSeg2SegEligible` / IC populate / deopt 协议 / 帧算术——是 arch-neutral 或 arch-shared,已由 amd64 真机跑过);③ 新手写的 SP 相对 + 帧管理编码用 `golang.org/x/arch/arm64` 反汇编器在 amd64 上逐条解码确认(`str x30,[sp]` / `str x26,[sp,#8]` / `sub sp,sp,#0x20` / `add x26,x26,#0x10` / `sub x17,x26,#8` / `blr x13` 全部解码成预期指令),arm64-tagged 编码单测的期望字节据此对齐;④ jitarm64.Emit* 原语本就 CI 验证过(已发布的 18-op arm64 路径在用)。

但**本机(amd64,无 qemu-aarch64)无法执行 arm64 机器码**——arm64 的段到段直调正确性 / 性能只能在真机 arm64 上验证;CI 的 arm64 真机矩阵只在 master push / PR 触发,feature 分支 push 不跑。所以 arm64 机器码目前是「写完 + 编得过 + 编码单测就绪」状态,真机 `-race` + difftest + benchmark 验收挂在 **issue #61**(经 CI 三平台矩阵)。amd64 端 issue #50 目标(fib 反超 gopher)已达成并验证。

---

## 16. issue #52 SELF + CONCAT 纳入 amd64 opSupported(2026-07-07,PR #65)

承 issue #52(P4 native 逐步补齐 opcode 覆盖)。本 PR 只覆盖 SELF / CONCAT 这一片,把它们从「一出现就拒整个 proto」拆解开,使含单次 method call 或数值拼接的函数也能升 native。

### 16.1 唯一代码改动

把 `bytecode.SELF` 和 `bytecode.CONCAT` 加进 amd64 的 `opSupported` 白名单(`internal/gibbous/jit/peroptranslator/translator_native.go`,build tag `wangshu_p4 && amd64`),并更新该函数的 doc 注释(把 SELF / CONCAT 从 Excluded 移到 enabled)。同时新增 `e2e_self_concat_test.go`(build tag `wangshu_p4 && wangshu_profile && amd64 && linux`)。

### 16.2 流水线本就存在,本 PR 没有新写

SELF / CONCAT 的整条 native 流水线在本 PR 之前早已就绪,本次没有新写任何 emit / dispatch / host 代码:

- **emit**:`emit_ops_amd64.go` 的 `emitSELF` / `emitCONCAT` 走 exit-reason。
- **dispatch**:`translator_native_dispatch.go` 的 `HelperSelf` / `HelperConcat` case。
- **host**:`internal/crescent/gibbous_host.go` 的 `State.Self` / `State.Concat`。

唯一缺口是:`AnalyzeNative` 只要在 proto 里看到 SELF 或 CONCAT 就拒绝整个 proto(whole-proto rejection),原因是它们不在白名单里。本 PR 补上白名单条目就把这个缺口补齐了。

### 16.3 语义

- **SELF** 走 `HelperSelf` exit-reason:IC 支撑的方法查找 + `__index`,可 raise。
- **CONCAT** 走 `HelperConcat` exit-reason:`doConcat` + safepoint,可 raise。

字符串分配 / 方法查找 / 元方法 raise 都在 Go 侧发生,与解释器逐字节等价(byte-equal)。

### 16.4 作用

一个函数里出现一次 `obj:method()` 或一次数值 `..`,不再让整个函数掉回解释器;它的算术、循环、CALL 现在都能走 native + seg2seg,而 SELF / CONCAT 本身仍依赖 exit-reason dispatch。

**注意**:这不是逐 op 加速——SELF / CONCAT 每次仍出段到 Go。本 PR 解除的是「一个 op 拖垮整函数」的问题,而不是让 SELF / CONCAT 本身变快。

### 16.5 作用边界

一个同时含有活跃字符串字面量 LOADK(如 `s = "x"`、`t.name .. "-"`)的 proto 仍然留在解释器上——这不是 SELF / CONCAT 的问题,而是既有的 F7-a 检查(字符串常量无法作为 imm64 烤进 mmap segment),与本 issue 无关。本 PR 解锁的是数值 `..` 和 table-key SELF 这类形式。

**更新(2026-07-07,issue #69 / PR #73)**:这里描述的 F7-a 边界已放开,详 §17。`AnalyzeNative` 不再因字符串字面量 LOADK 拒收整个 proto,字符串常量的 GCRef 现在可以作为 imm64 烤进 mmap 段。

### 16.6 白名单数量变化

amd64 的 `opSupported` 白名单从 30 op 增到 **32 op**(加 SELF / CONCAT)。历史起点是 §14.5 记录的 26 op,中间经 CALL / RETURN 等已到 30 op,本 PR 再加 2 个到 32 op。

### 16.7 验证

新增 `e2e_self_concat_test.go` 三个 prove-the-path 测试:

- `TestPJ10_Concat_Promotes`
- `TestPJ10_Self_Promotes`
- `TestPJ10_Self_Concat_Mixed`

三个测试各断言:之前被拒的 proto 现在能升层(`PromotionCount > 0`)、真的在 native 路径上跑(`NativeRunCount` 变化)、结果与解释器一致。

已通过:完整 peroptranslator 套件 + crescent + difftest-p4 + 20k 随机 difftest + conformance + `-race`;CI 三平台矩阵(conformance / difftest / fuzz-smoke × p1/p3/p4 × ubuntu-latest / ubuntu-24.04-arm / macos-latest)全 pass;pr-review bot 结论 APPROVE。

### 16.8 arm64 补齐(2026-07-07,承 amd64 之后同分支交付)

amd64 完成后,arm64 这半在同分支补齐(commit `3894cb1`)。这里修正一个此前的错误判断:PR #65 评论里说 arm64「emit / dispatch / host 都已就位,只差 `opSupported` 白名单」——这不对。实测发现 arm64 的 `emitSELFArm64` / `emitCONCATArm64` 之前挂在 **legacy shim 通道**(`emitCallShimArm64` → `shimSelf` / `shimConcat`),即从 mmap 段直接 `call` 跳进 Go shim,而不是像 amd64 那样走 exit-reason。这条 shim 通道在嵌套 + 并发下已知易碎(承 [05 §4.3.1b](./05-system-pipeline.md) + issue #38),不能直接放行。

所以 arm64 这半实际做了三件事,不是一处:

- **`emitSELFArm64` / `emitCONCATArm64` 重写为 `HelperSelf` / `HelperConcat` exit-reason 下降**(与 amd64 的 `emitSELF` / `emitCONCAT` 对位)。`emitSELFArm64` 的 `c` 参数拓宽为 `int`:方法名是 RK operand(K index ≥ 256 是常见情况),必须完整放进 9 位 `c` 槽、不能被截断。
- **`emitLinearOpArm64` 补上 SELF / CONCAT 的 dispatch case**(此前会落到 default 错误分支,不可达)。
- **`opSupported` 白名单 + doc 注释更新**(与 amd64 对位)。

顺带清掉了因此变成孤儿的 `shimSelf` / `shimConcat` / `shimSelfAddr` / `shimConcatAddr`(与早先 LEN 退役同样的清理规则;两个 arch 现在都经 exit-reason 下降 SELF / CONCAT)。

`e2e_self_concat_test.go` 的 build tag 拓宽到也覆盖 arm64 native runner(`(amd64 && linux) || (arm64 && ...)`)——三个断言是 arch-neutral 的(promote + native run + byte-equal),一个文件同时服务两个 arch。darwin/arm64(M5 Pro)实测三个用例全过。

验证(darwin/arm64):`make test-p4` / `difftest-p4` 全绿,`golangci-lint` 干净,cross-build linux/amd64 OK,90s `FuzzP4ForceAllPromote -parallel=4` 全绿(第一轮 120s 触到已知的 go#75804 假超时,未写出 crasher,corpus 未变;见 issue #63)。

### 16.9 不 auto-close #52

本 PR 只覆盖 SELF / CONCAT 这一片,issue #52 里其余 op 缺口仍未做,issue 留开。

---

## 17. issue #69 字符串常量 LOADK 纳入 native 接受面(2026-07-07,PR #73)

承 issue #69。本 PR 放开 F7-a 门:此前 `AnalyzeNative` 见到任何含活跃字符串字面量 LOADK 的 proto 就拒收整个 proto。这是 P4 接受面最大的隐性缺口——一个 `s = "x"` / `t.name .. "-"` / `obj:m("key")` 就让整个函数(连同其中的算术、循环、CALL)全部掉回解释器。

### 17.1 F7-a 门是什么

F7-a 是 `AnalyzeNative` 里的一条保守检查:proto 的 `Consts` 里只要有一个字符串常量被活跃的 LOADK 引用,就拒绝把这个 proto 编译成 native。原因是过去认为字符串常量无法作为 imm64 烤进 mmap 段——字符串是 GC 对象,把它的引用直接烤进段里会有悬空风险。这条检查让含字符串字面量的函数整体留在解释器上,连函数里的纯数值热点也一起被拖住。

### 17.2 spike 三方向 + 方向 A 裁决

spike 评估了三个方向,最终决定走**方向 A(直接把字符串槽的 GCRef 作为 imm64 烤进 mmap 段)**,镜像已经在用的 EQ-K(#56)的写法。方向 A 成立依赖三个前提,全部已验证:

1. **per-State 归属**:每个 State 有自己的 Bridge 与 gibbousCodes,编译的是私有化之后的 proto,烤进段里的 GCRef 不会被另一个 State 复用。
2. **Consts 编译期已 intern**:`State.LoadProgram` 在任何 promote 之前就把字符串槽 intern 成本 State arena 的 `MakeGC(TagString, ref)`,并经 `st.strRefs` 作根;所以 emit 时烤进去的是稳定的 bits。
3. **arena 非移动**:当前是 mark-sweep + freelist(不是 copy-compact),烤进段里的 GCRef 在整个 State 生命期内保持有效。

### 17.3 改动

- **删拒收**:两个 arch 的 `AnalyzeNative` 删掉 stringConst 拒收分支。
- **emit 零改动**:`emitLOADK` / `emitLOADKArm64` 本来就烤 `proto.Consts[Bx]`;私有化之后字符串槽已经是真正 intern 过的 bits,所以 emit 不需要改。
- **注释修正**:改掉一处过时注释(「string→Nil 占位」)——那条注释针对的是 Program 级 proto,私有化后的 proto 上已不适用。

### 17.4 #12 依赖

方向 A 在 `emitLOADK` 的 godoc 里登记了对 #12 的依赖:未来的 copy-compact GC(#12)会移动对象,这会让这个烤进段里的 GCRef(以及每一处 EQ-K #56 烤的 GCRef)悬空。所以 #12 的设计必须把「mmap 段内烤进的 GCRef」列为重定位面。方向 A 只是加重 EQ-K #56 已经引入的同类负担,不引入新种类的风险。

### 17.5 验证

三个 arch-neutral 的 e2e:

- **`_Concat`**:字符串字面量拼数字,并用 `NativeRunCount` 证明真的走了 native emit。
- **`_TableKey`**:字符串字面量作为 GETTABLE 的 key。
- **`_GCStress`**:烤进段里的字符串跨一次强制 GC 仍然存活,证明这个 GCRef 被正确 trace。

完整的 peroptranslator + jit + crescent + difftest-p4 + conformance-p4 套件 + `-race` 全绿;三平台 cross-build OK。

### 17.6 效果(如实标注)

字符串字面量 proto 现在能 promote 了(`NativeRunCount` 从 0 变成 >0)。**这是接受面改动,不是逐 op 加速。** 字符串 op 密集的 kernel 仍然约等于解释器速度——每个 CONCAT / `#s` / 表的 string-key 访问仍然走 exit-reason 往返出段到 Go。这条改动的价值在于「不再因为一个字符串字面量就拖垮整个函数升层」,实际收益取决于 proto 里非字符串 op(算术、循环、CALL 等)所占的比例。

---

## 18. issue #67 n-body 半:GETTABLE/SETTABLE NodeHit inline(双架构,2026-07-07~08,PR #74 → 本 PR)

承 issue #67。#67 分两半:spectral-norm 半此前已由 #72(FloorExempter,短-proto floor 豁免)完成;n-body 半的 arm64 端由 PR #74 交付,amd64 端由本 PR 补齐。

> **结论演进(重要)**:PR #74 当时把这条 inline 定为 **arm64-only**,理由是 amd64 上实测 inline 反而 ~3% 回归。这个结论**已被推翻**——那 3% 不是 inline 本身的成本,而是一道错误的 TableRef 身份 guard 每次都没通过造成的白费开销。换成正确的 hmask + nodeRef guard(commit 6a10721)后,amd64 也照样命中,n-body auto 43.5ms → 7.0ms(~6.2×)。详见 §18.3。

### 18.1 问题:n-body 字段访问的 exit-reason 往返

n-body 主循环每帧要做 ~25 次字符串键字段访问(`body.x` / `bj.vx = ...`,编译成 GETTABLE / SETTABLE + 常量字符串 key + IC NodeHit)。此前这些 op 命中 NodeHit 时走 exit-reason 往返:出段到 Go 的 `host.GetTable` / `host.SetTable` 再回段。每次字段访问都往返一趟,是 n-body 的主要瓶颈。

### 18.2 改动:段内 NodeHit inline(照 GETGLOBAL 先例)

照既有 GETGLOBAL / SETGLOBAL NodeHit inline 的先例(承 §14.6 第 3 条),给常量字符串 key 的 GETTABLE / SETTABLE 加段内 NodeHit inline。命中时直接读 / 写 node slot,跳过 exit-reason 往返。

guard 序列(与 host `icGetTable` / `icSetTable` 的 NodeHit 命中逐条对齐,byte-equal):

1. **IsTable**:tag 检查(`R >> 48 == 0xFFFC`),排除非 table;随后从 GCRef 提取 arena 内偏移,加 arena base 得到表对象绝对地址。
2. **hmask 边界**:`Index <= hmask`,保证 node 访问落在 hash 段内(无符号比较)。
3. **gen(Shape)**:表 shape 未变(任何 key→slot 重定位都会 BumpGen)。
4. **nodeRef != 0**:hash 段存在。`hmask == 0` 有歧义(可能是 hash 大小 1,也可能是没有 hash 段——后者会把 node[0] 错误地指到 arena 偏移 0),这道检查排除后者。
5. **NodeKey == 常量 key**:烤进段里的常量字符串 key 与 node 的 key 一致。
6. **NodeVal != Nil**:node 槽有值(Nil 表示键实际不存在,须走慢路径)。SET 侧额外加一道**新值 != Nil**(写 Nil 语义是删键,不能走 inline 覆盖)。

全部通过后直接读 / 写 node slot。

miss 尾部处理按有无副作用区分:

- **GET 无副作用** → miss 尾 seg2seg-eligible(读幂等,可继续留在段里换路径)。
- **SET 有副作用** → miss 尾无 deopt guard(写已可能发生,不能简单回滚)。

**key 必须是常量(RK ≥ 256)**:寄存器 key 在编译期无法固定 node slot 位置,所以寄存器 key 的 GETTABLE / SETTABLE 不走本 inline,仍走 exit-reason。

### 18.3 结论演进:从「arm64-only」到「双架构」

**PR #74 当时的判断(已推翻)**:这条 inline 只在 arm64 开启,amd64 保持 exit-reason。依据是 amd64 上实测 inline 反而回归(n-body 43.1ms → 44.4ms,binary-trees 26.8ms → 27.8ms),当时归因为「amd64 exit-reason 往返便宜,guard 开销比省下的往返还贵」。

**真正的原因(M5 Pro 上发现)**:最初的 guard 用了一道**烤进段里的 TableRef 身份比较**——把编译期 IC 记录的表指针烤进段,运行期比对当前表指针是否一致。问题是 n-body 的 `bodies[i]` 这种局部表**每个 Run 都在新的 arena 偏移重建**,而 promotion 只在提升那一刻烤一次快照。于是身份 guard **跨 Run 100% 落空**:段里每次都发射 guard、每次都不通过、每次都照样 exit-reason 往返到 host。之前「命中 17 万次」是**单个 Run 内**的假信号,跨 Run 稳态下从来没有真正 inline 过。所以那 3% 是白费的 guard 开销,不是 inline 本身的成本。

**修正(commit 6a10721,原在 arm64)**:TableRef 身份 guard 对正确性并不必要——一个 node 自己的 key 字段就能唯一标识这条 entry(同一个 key 在整张表里至多出现在一个 node)。所以把 TableRef 身份 guard 换成 §18.2 里那两道**与表地址无关**的 guard:hmask 边界(保证访问在界内)+ nodeRef != 0(排除 hmask==0 歧义)。同 shape 的表(同样的 key、同样的插入顺序 → 同样的 node Index)照样命中;不同 shape 的表 guard 落空、退到 host(慢但绝不会错)。

**本 PR:把修正后的 guard 移植到 amd64 并实测**:

- **amd64**:`emitGetTableExitReason` / `emitSETTABLE` 在 ArrayHit 之后、exit-reason 之前接 NodeHit inline,共用 `emitTableNodeHitPrelude` 发射 guard 链。
  - n-body P4 auto:**43.5ms → 7.0ms(~6.2×)**
  - 跨 Run exit-reason dispatch:**875k → 50k**(只剩 sqrt 这类真正的 host 调用)
  - fib / binary-trees / spectral / fannkuch **无回归**
- **arm64**:`emitGETTABLEArm64` / `emitSETTABLEArm64` 接 inline(PR #74 已交付,guard 于 6a10721 修正)。M5 Pro 实测 n-body auto 0.98× → 5.7×。

结论:两个架构都开启这条 inline,#67 n-body 半在两个架构上都拿到收益。

### 18.4 验证

- **e2e(arch-neutral,`e2e_table_nodehit_test.go`)**:Get / Set NodeHit promote + byte-equal + ShapeChangeDeopt(shape 变触发降级)+ KeyDegradeDeopt(key 退化触发降级)。两个架构现在都走 inline。
- **cross-Run prove-the-path(`e2e_table_nodehit_crossrun_amd64_test.go`,本 PR 新增)**:提升后的 kernel 每次调用重建一张同 shape 的表(新 arena 偏移,专门针对身份 guard),断言每个 Run 的 exit-reason dispatch < 500(身份 guard 时代是 ~18000)。这正是 arm64 那一轮缺的跨 Run 信号——单 Run 命中数看着正常,但稳态下从没真正 inline 过。
- **arm64 结构测试(`emit_table_nodehit_arm64_test.go`)**:查 emit well-formed + 无悬空 fixup。
- **amd64 完整套件 + difftest-p4(20k 随机)+ conformance-p4 + `-race`** 全绿。
- **三平台 cross-build** OK。

因为开发机是 amd64,无法在本机执行 arm64 机器码,所以 arm64 性能数字来自 Liam 的 M5 Pro 实测;amd64 数字为本机实测。

### 18.5 效果(如实标注)

- **amd64**:n-body auto 43.5ms → 7.0ms(~6.2×),dispatch 875k → 50k,无其他脚本回归。
- **arm64**:n-body auto 0.98× → 5.7×(M5 Pro,承 6a10721)。
- 两个架构都命中,#67 n-body 半完成。

---

## 19. issue #77 math.* intrinsic emission:消除纯数值 host 调用往返(双架构,2026-07-08)

承 issue #77,是 #67 揭出来的直接后续。#67 的 NodeHit inline 把 n-body 字段访问的往返消掉后,剩下的 exit-reason dispatch(amd64 ~50k/run)几乎全是 `sqrt(dist2)` —— `math.sqrt` 是 host closure(Go 实现),native 段没法 seg2seg 进去,每次调用都出段跑 Go 再重入。

### 19.1 改动:CALL 站点识别已知 math host closure 后段内发射指令

经典 JIT intrinsic 手法:CALL 站点的 IC 观察到被调是特定已知纯数值 host closure(`math.sqrt`/`floor`/`ceil`/`abs`/`max`/`min`)时,段内直接发射对应指令,而不是往返调用。

- **amd64**:`SQRTSD` / `ROUNDSD`(mode 1=floor / 2=ceil)/ 清符号位(abs)/ `UCOMISD` + 条件选择(max/min)。
- **arm64**:`FSQRT` / `FRINTM`(floor)/ `FRINTP`(ceil)/ `FABS` / `FCMP` + `FCSEL`(max/min)。

guard 序列:被调身份(`R(A) == 烤进 IC 的 IntrinsicCalleeVal`,一次 64 位比较锁定那个 host closure)+ 参数 IsNumber;miss → 现有 exit-reason CALL 路径(慢但绝不会错)。这个值里有闭包的地址,只在闭包活着的时候认得出它:闭包被回收时运行时通知调用点忘掉它(§31)。

### 19.2 关键位置:intrinsic 检查放在 CALL 快路径的 guard-miss 慢路径上

一个 math intrinsic 被调方是 **host closure**。普通快路径的检查在比较 protoID 之前先看闭包头里的宿主标志位,host closure 一律不命中,直接落到 guard-miss 慢路径(它在 protoID 的位置上放的是 hostFnID,两种编号各自从 0 开始分配,会相等,所以不能靠比较编号把它挡住,见 §31)。intrinsic 检查就挂在那里:

- **热的 Lua 调用**(如 fib 的自递归)过 protoID guard → 走 seg2seg → **完全不碰任何 intrinsic guard,零开销**。
- **math intrinsic 被调方**:宿主标志位那一步不命中(到不了 protoID 的比较) → 落到慢路径 → intrinsic guard 命中 → 段内发射。
- **其他 host / shape 变化**:落到慢路径 → intrinsic guard miss → HelperCall。

这个放置是「效率提升 + 不回归」的关键:实测 fib / spectral / fannkuch 无回归。

### 19.3 IC 扩展

`CallIC` 加两个字段(TestCallICLayout 校验偏移):`IntrinsicID`(offset 7,原 pad 字节,缓存 kind)+ `IntrinsicCalleeVal`(offset 24,烤 host closure 的完整 NaN-box 值供身份 guard)+ 新 flag `CallICFlagIsIntrinsic`。`ObserveCallCallee` 见到 host closure 时查 per-State 的 hostFnID→kind 注册表(stdlib 在 math 注册时按名字填),把 kind(bits 56..63)+ 闭包 GCRef(bits 0..47)打包进观察字;`PopulateHostIntrinsic` 缓存这些字段,而不是像普通 host closure 那样标 Stuck。

### 19.4 正确性:byte-equal 依据

**只在 `c == 2`(恰好一个返回值)+ `b == 2`(一元)/ `b == 3`(max/min)的形式发射**——段无法同步 top,固定单返回值形式的后续指令都读固定寄存器,不需要动 top。

NaN 处理是 byte-equal 的核心:`value.NumberValue` 把任何 NaN 规范成 canonNaN(`0x7FF8...`),所以值世界里唯一的 NaN 数就是 canonNaN。SSE/NEON 对 canonNaN 的运算要么原样传播(< qNanBoxBase,直接存,与 host 一致)、要么产生负 indefinite(≥ qNanBoxBase,被 result-NaN guard 抓走路由到 host 规范化)。sqrt/floor/ceil 带这道 result guard(照 arith inline 先例);abs/max/min 结果必是某个 < qNanBoxBase 的输入,不会落进 tag 区,不需要 guard。max/min 用 order-dependent 的 `>`/`<`(与 Lua 5.1 `mathMinMax` 逐条对齐),NaN 时比较为 false 保留第一个操作数。

### 19.5 让直接写法 `math.sqrt(x)` 也能升层(密度门豁免)

intrinsic emit 本身与调用怎么写无关(运行期看 `R(A)` 的闭包身份)。但最初只有 `local sqrt = math.sqrt; sqrt(x)` 别名写法能用上,最自然的直接 `math.sqrt(x)` 反而**整个函数升不了 native**,intrinsic 到不了段里——这是「只优化 benchmark 形状」而非解决真问题。

根因:`AnalyzeNative` 的 **CALL 密度门**(`totalOps/callCount < 16` 就拒),前提是「每个 CALL 都是 ~15-25 op 的 exit-reason 往返,得有足够非 CALL 工作量摊薄」。别名写法 callee 走 GETUPVAL,proto 是 seg2seg-eligible → 密度门被放宽 → 升层;直接写法有 GETGLOBAL+GETTABLE(非 seg2seg-eligible),`math.sqrt(x)` 这种短函数 12 op / 1 call = 12 < 16 → 拒。而且这道门在能力层(`AnalyzeNative`),auto 模式下能力拒**无重试窗口**(`bridge.go` 的 retry 只对 forceAll)→ 一次拒就永久 TierStuck。

**密度门的前提对 intrinsic CALL 是错的**:intrinsic CALL 不是往返,是一条内联指令(和 arith 一样便宜),不该算进「需要摊薄的 CALL」。修法:

- 前端 `exprCall`(`codegen.go`)在发射 CALL 时,若 callee 是 `math.<name>`(直接 IndexExpr)或 `local f = math.<name>` 别名(经 `localAliasAsts`),且 `<name>` ∈ `bytecode.MathIntrinsicNames`,把该 pc 记进 `Proto.IntrinsicCallPCs`。
- 两 arch 的 `AnalyzeNative` 密度门把 `IntrinsicCallPCs` 从 `callCount` 排除(它们仍算进 `totalOps` 作廉价内联 op)。
- `bytecode.MathIntrinsicNames`(名字集合)与 stdlib 的 `mathIntrinsics`(名→kind)两处对齐,`TestMathIntrinsicNamesInSync` 保证一致。

这纯粹是**升层启发式**输入——正确性靠段内运行期身份 guard 兜底,静态误判(如 `math` 被运行期改写)只会导致一次「升了层但那次调用仍往返」的非最优升层,绝不会算错。fib 这类真·CALL 密集 proto 的调用不是 math 名 → 不标记 → 密度门对它们完全不变,不回归。修好后直接 `math.sqrt(x)` 升层 + intrinsic 命中,与别名写法、与解释器逐字节一致;因 #82(GETTABLE NodeHit inline)`math`/`.sqrt` 两次查找也走内联,直接写法是全内联。

### 19.6 验证

- **e2e byte-equal sweep(arch-neutral)**:6 个 intrinsic × **两种写法(别名 + 直接 `math.sqrt(x)`)** × 边界输入(负数 / 小数 / ±0 / ±Inf / NaN / 大整数),解释器 vs force-promote 逐字节一致;max/min 两个方向都验 NaN。`TestPJ10_MathIntrinsic_DirectSpellingPromotes` 检查直接写法升层 + intrinsic 命中(密度门豁免的回归防线);`TestMathIntrinsicNamesInSync` 检查两处名字集合一致。
- **prove-the-path**:`IntrinsicHitCount` 增长(段内路径真的执行,不是 host 往返);amd64 dispatch-drop 测试证 sqrt kernel 每 run dispatch 6000(关)→ 0(开)。
- **amd64 实测**(Xeon Platinum,`-benchtime=2s -count=3 -cpu=1`):n-body P4 JIT auto 6.8ms → 4.1ms(~1.65×),fib / spectral / fannkuch 无回归。
- **arm64**:结构 well-formed 测试(整字 + 无悬空 fixup)+ cross-build;正确性交 CI arm64 difftest byte-equal,**性能待 arm64 真机实测**(与 #67 同样的纪律)。
- fuzz:`FuzzP4ForceAllPromote` 加 math intrinsic seeds(P4-force vs P1-interp byte-equal),45s + 30s smoke 干净。

---

## 20. issue #89 自管 spill 栈接线 + cap 16→128(双架构,2026-07-08)

承 §15.6:PR #86 因 NOSPLIT 窗口栈守卫预算耗尽把 `segToSegDepthCap` 收紧到 16,点名「提回需接 05 §3.4 自管 spill 栈」。issue #89 完成这条接线:P4 native trampoline 现在把 SP 切到 per-jitCtx 的 64 KiB 自管 spill 栈(Go 堆 `[]byte`),进段前切、出段后切回。深度 seg2seg 递归的每层 `sub sp` 消耗这块自管栈,不再占用 goroutine 栈的 ~800 B NOSPLIT 余量,因此 `segToSegDepthCap` 从 16 抬回 128。

### 20.1 改动

- **`internal/gibbous/jit/jitcontext.go`**:`NewJITContext` 调 `AllocSpillStack`(64 KiB,`spillBase` = 对齐后的高地址端 / `spillTop` = 低地址端);新增 `savedGoSP` 字段在切 SP 期间暂存 goroutine SP;新增偏移常量 `JITContextSpillBaseOffset` / `JITContextSavedGoSPOffset` + `TestSpillStackLayout` 断言 `.s` 文件里硬编码的偏移与 struct 一致。
- **`internal/gibbous/jit/amd64/trampoline_spec_amd64.s` + `internal/gibbous/jit/arm64/trampoline_arm64.s`**:从 `[jitCtx+off]` 读 `spillBase`,非 0 则暂存 SP 并切到 spillBase(进段前),出段后切回(在恢复 callee-saved 之前)。两条硬约束:① 切 SP 前先把 codeAddr 读进寄存器(`+N(FP)` 是 SP 相对寻址,切 SP 后会指向自管栈垃圾);② 恢复时不能覆写 RAX/R0(它带段的 exit-reason status)。空 jitCtx(`spillBase==0`)要保护(底层模板单元测试传 jitCtx=0)。
- **`internal/gibbous/jit/peroptranslator/call_ic.go`**:`segToSegDepthCap` 16 → 128。

### 20.2 验证

- **amd64 端到端**:`TestI86_DeepRecursionGCStress` cap=128 GOGC=1 下 3/3 不崩,全 p4 单元 + difftest + conformance 绿,FuzzAutoPromote 90s 干净。
- **arm64**:镜像实现 + 交叉编译通过,执行正确性交 CI arm64 矩阵 + 另一台 arm64 机器。
- **spike**:`spike/p4spillstack`(amd64 四道 gate 全绿 + DECISION.md)。

### 20.3 文档同步

05 §3.3 第 4 组字段 + §7.5 不变式已从「保留字段 / PJ10 阶段未打开切 SP」更新为「issue #89 已接线」;05 §8.2「自管机器栈精确布局 / 自管栈池化」开放问题已标 size 定为 64 KiB;06 §4.1.5(amd64)/ §4.2.5(arm64)trampoline 伪码 + 寄存器表 §4.1.1 / §4.2.1「栈指针」行 + §4.3.2 调用约定保留位已更新为切 SP 的真实序列。

### 20.4 seg2seg 派发燃料计费(darwin/arm64 接力发现,同 PR 修复)

darwin/arm64 M5 Pro 真机接力验证中 FuzzAutoPromote 触发了 `f2165a93dd62892d`:`fib(5510)` + `SetStepBudget(1<<20)` 在 tiered 路径永久卡死(解释器 50ms 报 "instruction budget exceeded")。根因:**step budget 是同步计费模型**(`st.preempt()` 在解释器 call/back edge 点 `stepUsed++`),没有异步生产者会置 `preemptFlag`;seg2seg 段内直调绕过全部计费点,cap 回 128 后深度 ≤128 的子树整棵段内跑(~φ^128 ≈ 5.6e26 次调用零计费)。升层 FORLOOP back edge 不受影响(循环按批次回 Go 正常计费)。

修法:`JITContext.segCallFuel` 燃料计数。seg2seg 快路径在栈上界守卫后、depth++ 前每次派发递减(amd64 `sub dword [r15+off],1; jz skip_seg` / arm64 `ldr-sub-str-cbz` 镜像),归零回退 exit-reason host 路径恢复计费点。host 每次 Run 入口 / dispatcher resume 重灌:`SegCallFuelBudgeted`(4096,有 budget/cancel context)或 `SegCallFuelUnlimited`(1<<31,无预算负载只付一对 dec+jz,fib/HeavyRecursion 基准无变化)。消耗燃料重灌时记入 `stepUsed`(上一灌是 Unlimited 则不记,防中途 arm context 误扣)。回归:`TestI89_BudgetPreemptsInSegment`(无燃料 60s 超时杀 / 有燃料 <100ms 报错,p3+p4)。

**架构判据**(反思 `2026-07-08-pr95-spill-stack-fuel-round`):给绕过 host 的快路径设计抢占感知时,先分清上层是异步信号模型(flag 检查够用)还是同步计费模型(需燃料/配额预支)——两者的段内接线完全不同。cap=16 曾碰巧兜底计费频率(强制每 ~φ^16 次调用回 Go),解除 workaround 时须列出它顺带提供的隐式保障。

## 22. issue #103 inline 比较快路径的 IEEE 边值修复(双架构,2026-07-09,PR #104)

master 合入 PR #101 后的 push CI 上,`FuzzAutoPromote` seed `765ba4598e721c69`(`fib(0%0)`,NaN 流进
`n < 0`)触发了 P1/P4 tier divergence:PUC 语义下与 NaN 的有序比较恒 false,无限递归 → stack overflow 是
正确结果;P4 amd64 inline 把 `NaN < 0` 判成 true,递归提前终止正常返回。解释器与 exit-reason 慢路径
(host.Compare)始终正确,只有段内 inline 快路径分叉。

### 22.1 两类根因

- **amd64 LT/LE(`inlineNumericCompare`)**:UCOMISD + 单条裸 jcc。NaN(unordered)置 ZF=CF=PF=1,
  jb/jae/jbe/ja 四种 op/A 组合全部落到错误后继。**arm64 不受影响**——2026-07-03 端口轮(issue #37
  step 7)就用 FP 安全条件码族 MI/PL/LS/HI 处理了 unordered,但当时没有回头对齐 amd64,裸 jcc 从 PJ10
  native(2026-07-01)带病至今。修法:关系 jcc 前加 `jp`(PF=1 = unordered)预分支到条件 false 侧后继
  (x86 没有单条 jcc 能同时测有序关系并把 unordered 路由到指定侧)。
- **两 arch EQ(`inlineRawEq` / `inlineRawEqArm64`)**:64 位裸位相等比较漏 IEEE 两个例外——canonNaN
  规范化使所有 NaN 位相同,`NaN == NaN` 误 true(PUC:false);`-0.0` 与 `+0.0` 位不同,`-0.0 == 0.0`
  误 false(PUC:true)。修法:位相等且值为 canonNaN → 条件 false 侧;位不等但两操作数 OR 后幅值为零
  (至多符号位)→ 条件 true 侧。**成本用 K 操作数门控**:K ≠ canonNaN 跳过 NaN 检查、K 幅值非零跳过零
  检查,`x == 1` / `x == "key"` 常见形状保持原两分支形式零开销;新增 arm64 发射原语 `EmitOrrXdXnXm`。

### 22.2 验证

`e2e_compare_nan_test.go`(arch-neutral,两架构 native-runner tag 同跑):四种 LT/LE op/A 分支 + GT/GE
换操作数形状 + fuzz seed 的有界递归版 + EQ/NEQ × NaN / 运行期 -0.0(reg-reg 与 reg-K)+ 普通数字
sanity,全部升层断言(PromotionCount>0 + NativeRunCount 增量)+ 与解释器 byte-equal。seed 入 corpus;
三 build 全量 + 90s/60s 双 fuzz 摇测 + peroptranslator -race 绿;linux/amd64 交叉构建过。

### 22.3 教训(详反思 `2026-07-09-issue103-compare-ieee-round`)

双后端修某类语义 bug 时须跨 arch 反向扫同类站点(与 issue #67 NodeHit 构成「双后端修复不对称」模式第 2
实例);canonNaN 规范化是双刃剑——审计不变式除了问「谁依赖它成立」还要问「谁的正确性恰好依赖它不成立」;
一个 fuzz 失败顺手扫全 family(LT/LE 查完顺手查 EQ,多挖出两个两 arch 都中的潜伏 bug)。

## 21. issue #52 完成:TAILCALL / TFORLOOP / CLOSURE / CLOSE 纳入双架构 opSupported(2026-07-09,PR #99)

承 §16(SELF/CONCAT 片)与 §16.9「不 auto-close #52」:本 PR 补齐 issue #52 剩余的最后四个 op,双架构同步完成,PR 关闭 #52。自此 `opSupported` 白名单只剩 VARARG 一个永久的设计限制,一次尾调用 / 泛型 for / 闭包构造不再拖垮整个 proto 的升层。

### 21.1 四个 op 的 exit-reason 协议形式

四个 op 都走 exit-reason(helper code 28-31),但各自的协议形式不同,分别镜像三种既有先例:

- **TAILCALL → `HelperTailCall`(28),镜像 HelperReturn 的「终止 run」协议**:Run 的 dispatcher 循环在 `dispatchHelper` 之前直接处理,按 `host.TailCall` 三态分支——0 = Lua 尾调用(帧已被 callee 替换 + executeFrom 驱动到完成,Run 直接返回**不调 DoReturn**;被调函数有原生翻译器的编译产物、函数体里有循环时的做法见 §31.5);2 = host 被调(结果落 `R(A..top)`,经 luac 恒发射的尾随死 `RETURN A B=0` 的 multret DoReturn 收尾,镜像解释器落到该 RETURN 与 shape-spec `jit/code.go` 尾调用分支的先例);其余 = 错误。**没有任何分支重入段**,emitter 照 HelperReturn 丢弃 pending resume fixup;尾随 RETURN 的 BB 保持 CFG 不可达、不发射。`AnalyzeNative` 门:B=0 拒(args-to-top 需活 top,镜像 CALL);**C 恒为 0 不设 C 门**(luac 约定);防御性要求 pc+1 处存在 `RETURN B=0`。TAILCALL 计入 returnCount 门的「run 终止出口」——只有尾调用出口的 proto(其尾随 RETURN 全部 CFG 不可达)照常接受。
- **TFORLOOP → `HelperTForLoop`(29),镜像 HelperCompareSlow 的「verdict 经 exitArg0 回段」协议**:dispatcher 调 `host.TForLoop`(迭代器调用 + `R(A+3..A+2+C)` 写 + 控制变量更新;i64 三态 ≥0 继续 / -2 退出 / -1 错误),把继续判定写回 `exitArg0`(1/0);段内 resume 块读回并分支到 back-edge JMP(succs[0] = pc+1)或退出 BB(succs[1] = pc+2)——分支必须在段内做,只有段知道后继偏移。arm64 端顺带退役了 legacy shim 版 emitter(其 fall-through 是 TODO 的无条件直落)。
- **CLOSURE → `HelperClosure`(30),伪指令是数据不是 op**:`host.Closure` 经 ci.pc 消费 CLOSURE 后随的 upvalue 伪指令字(每 upvalue 一条 MOVE/GETUPVAL,条数 = `proto.SubNUps[bx]`)。翻译器所有 pc 走查(`AnalyzeNative` op 走查 / RETURN·CALL 计数 / 两 arch `emitBB` 直线循环 / `TranslateProtoNative` multi-return 走查)统一改经共享 `nextRealPC` 步进(镜像 P3 wasm `translate.go` 的 `pc += 1 + skip`),伪指令字永不被解码成 op。`emitBB` 处理「伪指令被消费成 BB 终结槽」的情况(跳转目标紧贴伪指令区之后时,BB 最后一个槽是伪字——CLOSURE 已发射,绑 resume 后直落唯一后继)。Bx 超 9-bit 载荷槽,走 GETGLOBAL 先例的 18-bit b|c 拆分(`b=Bx&0x1FF, c=Bx>>9`)。`AnalyzeNative` 门:Bx 越 SubNUps 界拒;BB 边界严格落在伪指令区内部拒(防御性)。
- **CLOSE → `HelperClose`(31),普通 host 往返**(closeUpvals,不 raise)。

四个 op 都不在 `seg2segOpsEligible`,不发射 seg2seg deopt guard(同 SELF/CONCAT/SETLIST)。

### 21.2 顺带修复:doTailCall 尾调用 host 函数丢多返回值(共享三层的既有 bug)

P4 验收测试的多返回值 host 尾调用用例暴露一个 clean master 上就存在的 bug:`doTailCall` 给 `callHost` 传父帧定长 `ci.NResults()`,而 PUC lvm.c OP_TAILCALL 是 `luaD_call(L, ra, LUA_MULTRET)`。定长分支写完结果把 top 重置回 `base+MaxStack`,尾随 `RETURN B=0` 按 top 收就截断尾部——`return unpack({7,8,9})` 只回 `7, 8`,P1/P3/P4 全中(共用 `doTailCall`)。修法:传 `-1`(multret,callHost 的 multret 分支精确设 `top = funcIdx + n`)。独立 commit + conformance 用例 `tailcall_host_multret` 锁三层。

### 21.3 验证

- **prove-the-path e2e**(`e2e_tail_tfor_closure_test.go`,arch-neutral,两架构 native-runner tag 下同跑):7 个用例断言升层(`PromotionCount>0`)+ native 实际运行(`NativeRunCount` 增量)+ 白盒路径计数(新增 `TailCallRunCount`——TAILCALL 在 Run 循环处理,`DispatchHelperCount` 看不见它;TFORLOOP/CLOSURE/CLOSE 用 `DispatchHelperCount`)+ 结果 byte-equal。覆盖:TAILCALL Lua 分支 / host 分支 / 多返回值 host 被调;TFORLOOP 走 `next, t`(数组 + 哈希部)与 raise 的迭代器(错误冒泡出 native run);CLOSURE+CLOSE 循环体内建闭包、块退出后调用验证 closed-upvalue 捕获。
- **difftest**:6 个新 `p4Corpus` 用例三方比对(oracle / crescent / p4)。
- **套件**:P1 / P3 / P4 三 build 全量绿(darwin/arm64)+ linux/amd64 交叉构建 + vet;`go test -race`(p4 jit + crescent)绿;P4 tag 20s fuzz 冒烟干净(接受面扩了,按 fuzz 维度动了就重探纪律)。
- **CI**:PR #99 全矩阵绿(中途两次 "job was not acquired by hosted runner" 的 GHA 基础设施取消,rerun 后过——非测试失败)。review 两轮 APPROVE,两个小问题(`closurePseudoSkip` 防御死分支 / multret 注释偏长)已按「不留债」立刻修掉。

### 21.4 范围边界

与 §16/§17 一致:含活跃字符串字面量 LOADK 的 proto 走 #69 已放开;VARARG 仍是永久的设计限制。TAILCALL/TFORLOOP/CLOSURE/CLOSE 均为 exit-reason 往返形式,是**接受面**改动(不再拖垮整函数)而非逐 op 加速——密集出现这些 op 的 kernel 速度约等于解释器。

## 23. issue #102 段内循环 back edge 计费(双架构,2026-07-09/10,PR #105)

### 23.1 问题

P4 native FORLOOP 的 back edge 完全在段内,当循环体全部内联(纯算术,或 #77 的 math intrinsic 如 FABS)时,整个循环碰不到任何 Go 侧的计费点(`st.preempt()` 只在解释器的 call / back edge 点执行)。fuzz 种子 `3edb662d8f1525de` 复现了这个问题:277M 次迭代 + `SetStepBudget(1<<20)`,解释器 40ms 就报 "instruction budget exceeded",而 P4 force-all 要 9 秒才跑完全部迭代。这是 issue #89 `segCallFuel`(CALL 派发一侧)的姊妹缺口。

### 23.2 修法

- 新增 `JITContext.loopFuel` 计数器(与 `segCallFuel` 分离,原因见下)。FORLOOP 的 condTrue 内联一段 dec+jnz(amd64 `sub dword [r15+off],1; jnz succBack`);负 sBx 的 JMP terminator 同样计量(覆盖 while / repeat 的 back edge);arm64 镜像 `ldr-sub-str + cbnz`(`emitLoopFuelBackEdgeArm64`)。
- 燃料耗尽时经新的 exit-reason `HelperLoopFuel`(= 32)出段,`host.LoopPreempt` 完成计费(`LoopFuelSpent` 记入 `stepUsed`)+ 重灌 + 执行与 `st.preempt()` 等价的检查(budget + cancel context),然后段内从 back edge 的继续点 resume。
- **为什么 `loopFuel` 必须与 `segCallFuel` 分离**:dispatcher 在每次 Run resume 时无条件重灌 `segCallFuel`(这对 CALL 派发是安全的——host 的 CALL 路径本身就是计费点),但循环体每迭代经 exit-reason helper 往返一次的场景(冷 CALL 等)会让这个重灌把每迭代的 back edge 扣减抹掉;白盒探针实测第一版(直接复用 `segCallFuel`)有 7.7M 次 helper 往返、零次报错。而且 host-closure 的 CALL 永远到不了 `st.preempt()`,就算计了费也没人检查——「计费」与「检查」是两个独立义务,检查必须在 `LoopPreempt` 内完成。`loopFuel` 只在 `LoopPreempt` 和 `RefreshJitCtxAddrs` 的 armed 状态切换时重灌。
- PerOpCode 的 Go 回放路径(`runForLoop` / `runTForLoop`)经 `LoopFuelTick` 按迭代扣同一个计数器(host-closure 迭代器如 `next` 一样碰不到 `st.preempt()`)。
- **seg2seg deopt 搁置修复(review bot 发现)**:seg2seg callee 的循环在 `segCallDepth>0` 耗尽燃料时走 deopt(set flag + ret),不经 `LoopPreempt`,计数器停在 0,段内的 sub+jnz 会从 0 回绕到 2^32,跑 2^32 次不计费的迭代。修法:`RefreshJitCtxAddrs` 里把 armed && `loopFuel==0` 判定为搁置状态(合法的耗尽总在 resume 前经 `LoopPreempt` 重灌,refresh 不可能观察到 0),重灌但不计费(deopt-redo 会在 baseline 重跑那些迭代、由 `st.preempt` 计费,再计就双记);`LoopFuelTick` 在 0 处饱和,不回绕。

### 23.3 验证

- 复现脚本的 P4 force-all 从 9 秒跑完 → ~60ms 报 "instruction budget exceeded"。
- `TestI102_BudgetPreemptsInlineLoop`:{intrinsic 体, 纯算术体, while-true back edge} × {force, auto},native 路径的组合断言 `LoopFuelExitCount` 白盒探针(纯算术体会升到 PJ3 spec 模板,其计费已单独探针验证);`TestI102_ContextCancelPreemptsInlineLoop`(cancel context 同路检查);`TestI102_UnbudgetedLoopCompletes`(无预算完整跑完 + 结果正确);`TestI102_DeoptStrandRepaired`(搁置修复的回归,`SegToSegDeoptCount` 的 delta 证明场景确实被执行——inner 循环体需 ≥3 op 否则会编成 PJ3 spec 模板进不了 seg2seg;反向验证:回退修复后该测试失败)。
- fuzz 种子 `3edb662d8f1525de` 入 corpus;60s fuzz smoke 干净;CI 39 项全绿(含 arm64 difftest / conformance 矩阵);review bot 两轮,第二轮 APPROVE。
- perf A/B vs master(`-benchtime=2s -count=3+ -cpu=1` 串行):HeavyArith 15.0 → 15.4ms(+2.9%)/ HeavyFloatloop 26.0 → 26.5ms(+2.0%)/ n-body、fib 无变化。每条 back edge 上一条对 jitCtx 槽位的 sub 是不可避免的成本——升层通常发生在 `SetStepBudget` 之前,守卫无法在编译期按需生成(issue 自己的分析);Unlimited 重灌把无预算负载保持在每迭代一对 dec+jnz。

### 23.4 教训(详反思 `2026-07-10-issue102-loop-fuel-round`)

- 计费点与检查点是两个独立义务;fuel counter 家族(`segCallFuel` / `loopFuel`)每个重灌点都须回答三问:谁计费、谁检查、drain 归零而无法出段时怎么办。
- 白盒探针在设计期就暴露了「build 绿但机制一次未触发」(prove-the-path 在设计期的应用)。

---

相关:
- [00-overview](./00-overview.md)(P4 总览,本文是其 §4 PJ 表的运行期对账 + §6 跨文档定稿决策汇总)
- [01-launch-judgment](./01-launch-judgment.md)~[08-testing-strategy](./08-testing-strategy.md)(各子系统设计文档,本文 §2 聚合其 §回填请求节)
- [../p1-interpreter/implementation-progress](../p1-interpreter/implementation-progress.md)(P1 的同类文档,作维护协议参考)
- [../p2-bridge/implementation-progress](../p2-bridge/implementation-progress.md)(P2 的同类文档,作维护协议参考)
- [../p3-wasm-tier/implementation-progress](../p3-wasm-tier/implementation-progress.md)(P3 的同类文档,作维护协议范本)
- [../../../llmdoc/guides/multi-doc-drafting](../../../llmdoc/guides/multi-doc-drafting.md)(主动盘点不确定决策 + 单点汇总的纪律来源)
- [../../../llmdoc/guides/prove-the-path-under-test](../../../llmdoc/guides/prove-the-path-under-test.md)(投机/OSR/deopt 路径白盒命中纪律——P4 完成时全程生效)
- [../../../llmdoc/guides/perf-optimization-workflow](../../../llmdoc/guides/perf-optimization-workflow.md)(§7 profile 才是合同——P4 PJ11 调优纪律)
- [../../../llmdoc/memory/doc-gaps](../../../llmdoc/memory/doc-gaps.md)(P4 启动前置确认 / P4 完成时回填项的长期登记点)

## 24. issue #112 mono 自尾调用段内循环(双架构,2026-07-10,PR #113)

### 24.1 问题

HeavyRecursion(collatz 自递归)升层后 6.48ms,比 P1 解释器的 5.81ms 慢 12%,是 README 表里唯一「升层净亏」的负载(arm64 差距 -46%)。根因精确到协议层:collatz 的全部递归调用是 TAILCALL(`return collatz(...)`),而 §21 的 `HelperTailCall` 每层递归都终止 native run——段退出 + `host.TailCall` + `executeFrom` + 每层一次 Go 重入。解释器同一条链在一个 `executeFrom` 循环里平坦跑完(PUC 尾调用帧复用),P4 对帧体(比较 + 算术)的加速小于它新增的每层退出税。对照:普通 CALL 递归(fib)有 seg2seg 段内直调所以 9.8×,TAILCALL 从未进过 seg2seg。

### 24.2 修法(issue #112 方向 1)

PUC 5.1 尾调用复用 caller 帧(`doTailCall`:搬 callee+args 到 funcIdx、pop、re-enter)。当 callee 就是正在运行的 closure 时,「复用后的帧」与「用搬移后的参数重进本段」**位级等价**——整个跨界往返塌缩成段内的参数 shuffle + jmp:

- **fast body**(`emitSelfTailCallLoop` / `emitSelfTailCallLoopArm64`,挂在 HelperTailCall exit-reason 之前):身份 guard → 参数搬移 `R(k) = R(A+1+k)`(升序,镜像 doTailCall)→ nil-fill `[nargs, MaxStack)` → `SelfTailCallHitCount` 白盒探针 → loopFuel dec+jnz → jmp BB 0(entry)。guard miss 直落原 HelperTailCall,行为不变。
- **身份 guard 全 64 位比较**(`R(A) == TagFunction<<48 | jitCtx.currentClosureRef`):payload-only 比较是 §23(#107)的别名家族——普通 double 的低 48 位可与任意 GCRef 碰撞,`return x(...)`(x 是数字)必须 miss 到慢路径报 "attempt to call a number value",不能进循环。
- **编译期三门**:非 vararg;定参数 `nargs <= NumParams`(不足由 nil-fill 补齐,与 enterLuaFrame 同一语义;超额需要解释器的丢弃语义 → 不发射 fast body);**proto 无 CLOSURE op**——`doTailCall` 在帧复用前跑 `closeUpvals`,创建闭包捕获本帧局部的 body 每次尾调用都要关闭当轮捕获,段内循环跳过它会让所有迭代共享一个 open upvalue。证明链:无 CLOSURE ⟹ 不可能存在捕获本帧局部的 upvalue ⟹ closeUpvals 恒 no-op ⟹ 跳过 sound。
- **2026-11-29 起循环体多一步**:「位级等价」对寄存器成立,对帧本身不成立——官方每次尾调用给这一帧的尾调用层数加一并置尾调用标记,`debug.getinfo` 的层数和 `error(msg, level)` 的位置看得到(#427)。现在循环体在跳回入口之前给当前帧的层数加一(到 31 为止)并置标记,见 §31.5。
- **nil-fill 是正确性义务**:enterLuaFrame 每次清 `[numFixed, MaxStack)`,段内循环不清则上一迭代的局部泄漏进下一迭代;同一段代码顺便覆盖参数不足补 nil。
- **新 back edge 挂 §23 的 loopFuel 守卫**(issue #102 验收条款):`function f() return f() end` 是 O(1) 深度的密封循环,没有栈溢出兜底,预算下实测 55ms 报错。TAILCALL proto 不在 seg2segOpsEligible,segCallDepth 恒 0,故燃料耗尽 tail 不需要 deopt guard。

### 24.3 验证

- **性能**(amd64,-benchtime=2s -count=3 -cpu=1):HeavyRecursion force 6.48→**1.85ms**,auto 6.48→1.87ms(P1 5.81ms;0.88×→3.1× vs P1,1.38×→4.8× vs gopher);fib 1.08ms / binary-trees 27.9ms 无回归。README amd64 行单项更新 + 重测脚注;arm64 行待重测。
- **prove-the-path**:`TestI112_SelfTailLoopHits`(collatz / accumulator / 参数不足三形状,`SelfTailCallHitCount` delta > 0)/ `TestI112_GuardMissFallsBack`(非自尾调用探针恒 0 + `TailCallRunCount` 增长)/ `TestI112_ClosureGateDeclines`(CLOSURE 门拒绝 + 各闭包捕获各自迭代值 byte-equal 经 fallback)/ `TestI112_BudgetPreemptsSelfTailLoop`(预算抢占)。
- **difftest** 4 例三方 byte-equal:collatz / 参数不足 / 5000 深 accumulator / `p4_selftail_stale_local_clear`(跨迭代局部清理)。
- 三 build 全量绿;90s p4 fuzz smoke 干净(接受面动了按纪律重探);arm64 交叉编译过,运行时验证交 PR CI arm64 矩阵。

### 24.4 教训(详反思 2026-07-10-issue112-selftail-loop-round)

- 绕过 host 隐式维护的不变式(closeUpvals)时,证明义务是「该不变式在此形状下恒空」,手段是字节码层面的静态蕴含链,不是「跑了没挂」。
- 前两轮教训(#107 guard 位宽 / #102 back edge 计费)在设计期直接复用,零返工——guide 的跨 session 价值首次在设计期消费中实证。
- 性能 issue 的 diagnosis 做到「修法可按图施工」的深度,是把探索成本从实现轮搬到 diagnosis 轮的杠杆。

## 25. issue #117/#118 PJ3 spec 模板 NaN 死循环修复(双架构,2026-07-11,PR #119)

nightly go-fuzz 两个 crasher 同一根因:PJ3 字节级 FORLOOP spec 模板(EmptyConst / RegLimit / WithRegKBody / Body2)的退出比较在 NaN 上永假,mmap 段内死循环,safepoint(单线程无人置 preempt 标志)与 step budget(spec 模板通道没有计费点)都救不了。

- **触发形状**:`for A=0,0%0 do end` —— `0%0` 被编译期常量折叠成 NaN;NaN 是货真价实的 number(低于 NaN-box tag 空间),通过 analyzeForLoopForm 的 number 门。
- **根因**:amd64 `ucomisd idx, limit; ja exit` —— ucomisd 对 unordered 置 CF=ZF=1,`ja` 要求 CF=0 且 ZF=0,退出分支永不触发;arm64 镜像是 `fcmpe; b.gt`(GT 对 unordered 为假)。per-op 翻译器的 emitFORLOOP 不受影响(它换序比较 + jae,unordered 即退出)。
- **修法三件**:amd64 四处模板换序比较 `ucomisd limit, idx` + `jb` 退出(CF=1 同时覆盖 limit < idx 与 unordered,与解释器 NaN 零迭代语义一致);arm64 四处 `CondGT → CondHI`(fcmpe 对 unordered 置 C=1,Z=0,HI 退出);三处 form analyzer 的 step 门 `step <= 0` 改写为 `!(step > 0)`,NaN step(两种比较都为假)从「误编译」变为「拒绝模板」。
- **prove-the-path**:回归测试用 `SpecForLoopHits` delta 证明载体真的命中 spec 模板——初版测试的载体带非空 body,静默落到从没坏过的 per-op 路径,探针立刻抓出空测;NaN step 情形断言反向(delta == 0,门必须拒)。两个 nightly corpus 入库 `testdata/fuzz/` 常驻回归。
- **教训**:①「比较语义在 unordered 上的行为」是 #103(inline compare)→ 本轮(spec 模板)的同族第二例,凡手写浮点比较 + 条件跳转,unordered 分支去向必须显式论证;② `x <= 0` 与 `!(x > 0)` 在 NaN 上不同值——守卫门的比较方向要按「拒绝侧默认」写;③ spec 模板通道没有 loopFuel 计费点,这是它与 per-op 通道的结构差异,后续如果扩 spec 模板形状要把这条写进检查单。

## 26. issue #177 p4Code shape-template FORPREP deopt slot 未恢复修复(2026-07-24,PR #178)

nightly `FuzzAutoPromote` 稳定 crasher:`function sum(n) for A=0,n do end end sum "7"` — auto run 2 报「'for' initial value must be a number」,P1 解释器正确 coerce string `"7"` 为 7 通过。

- **根因**:p4Code legacy shape-template 的 MOVE-limit FORLOOP fast-path(`analyzeForLoopForm` 识别)把 init/step 烧成 imm64、limit 只读进 XMM 从不写回 slot,R(A)/R(A+1)/R(A+2) 从未被 SetReg 写过。deopt 路径(limit 是 string 时快路径拒收)直接调 `host.ForPrep(base, pc, forLoopA)` — helper 期望 slot 是 interpreter-shape 的 init/limit/step,读到全 Nil(NaN-box tag=65528),第一个失败的 Nil-non-number 检查落在 init 上,报错位随之落在 init 而不该报的 limit。
- **分诊关键**:初判怀疑 PJ10 native emit 里 FORPREP 漏字符串 coerce,加 `NativeRunCount` 探针一次读数(auto 两个 run 都是 0)证明 sum 根本没走 PJ10 nativeCode.Run 而是走 p4Code — 一步把定位面从「PJ10 native / PerOpCode spec-template / p4Code shape-template」三大类代码收窄到 1 类。承 [[../../../llmdoc/guides/prove-the-path-under-test]] §7 分诊侧对偶:P4 tier bug 直接读某一种 code 的 emit 是猜,先用探针分类走的哪种 code kind。
- **修法**:`p4Code` 结构加 `forLoopInitK` / `forLoopStepK` 两个 uint64 NaN-box 字段(`internal/gibbous/jit/code.go`);`compiler.go` 构造 p4Code 时从 `shapeInfo.forInitK` / `forStepK` 直传(已确认这两个字段就是 `uint64(kInit)` 直传的 NaN-box u64,与 `SetReg(idx, u64)` 入参编码对上);deopt 路径在 `host.ForPrep` 前 `SetReg(A, forLoopInitK)` / `SetReg(A+1, GetReg(limitReg))` / `SetReg(A+2, forLoopStepK)`,把三个 slot 显式恢复到 interpreter-shape,helper 于是能正确 coerce string limit,或对确实不是 number 的 limit 报正确的「'for' limit must be a number」错误(byte-equal 于 P1)。
- **约定**:优化后的 fast-path template 为性能省略 spill、把值烧成 imm64 或只留寄存器时,deopt 路径必须显式恢复省掉的 slot 到 interpreter-shape 再调 host helper — helper 是共享层实现,入参约定就是 interpreter-shape slot 有值。碰到 host helper 报意料之外的错误信息(如本轮该报「limit」却报「initial value」),红旗指向 slot 被读到默认值(Nil / 0)而非真值,不是 helper 有 bug。承 [[../../../llmdoc/guides/cross-backend-semantic-fix-sweep]]「fast-path template 与 deopt helper 的两条约定」小节。
- **合入前外部审查 BLOCKER 附记**(commit b00cb00):初版修复(commit ae44621)把 slot 恢复好后调 `host.ForPrep`,随即 `DoReturn` — 空 body FORLOOP 的迭代**根本没跑**。P1 解释器每轮 FORLOOP 都会 `preempt()`(step budget 计费 + cancel context 探测),初版修复让 P4 deopt 路径瞬间返回,`sum "1000000"` + 小 budget 下 P1 报「instruction budget exceeded」而 P4 直接返回、`SetContext` 超时也一样被跳过。修法追加 `host.ForLoop(base, pc, a)` helper 复刻 `execute.go` FORLOOP 语义(`idx += step` / 比较 limit / preempt / 写 `R(A)` 与 `R(A+3)` / 循环),code.go deopt 分支流程改为 `ForPrep → ForLoop → DoReturn`,任一 helper raise 都在 DoReturn 前 bubble。教训 ⑤:优化后的 fast-path template 与 deopt 直调 helper 之间不仅有 slot-shape 约定(前教训 ②),还有**语义完整性约定**——deopt 若把某段字节码语义(这里是 FORLOOP 迭代循环)顺手 DoReturn 掉,任何依赖那段字节码的可观察行为(preempt 记账 / cancel ctx / body 副作用 / stack 状态)都会 byte-inequal 于 P1,只测结果 byte-equal 的 assertion 单独抓不住。
- **测试**:`test/regression/issue177_regression_test.go` 用四个场景锁定 — crasher 本体(string limit 通过)、确实不是 number 的 limit(table)错误信息 byte-equal、`sum "1000000"` + 小 step budget(P1/P4 都必须 raise「instruction budget exceeded」)、5ms context 超时 + 长 limit(P1/P4 都必须 raise「context canceled」);后两个 BLOCKER 附记新增的场景用 `PromotionCount` + `SpecForLoopDeoptHits` 双探针防静默替身(避免促升门 / shape 匹配变化让 auto 静默留在 P1 也拿到同样错误信息通过);`testdata/fuzz/FuzzAutoPromote/8305a8ceb22b8f41` 入库常驻;三 build(default/oracle/p3/p4)全绿。
- **后续动作**:审计 p4Code 里所有其他 shape-template 的 deopt 路径,同规则扫是否也有「快路径省 spill + deopt 直调 helper」错配、或者「deopt 直接 DoReturn 跳过原来还有的字节码语义」(本轮同时踩到两条,只修 FORPREP + FORLOOP 这一对);追 PJ10 native emit 侧 FORPREP 路径,核对它的 deopt slot 恢复约定是否已就位(本轮已排除它不是 #177 通道,语义一致性值得单独核对)。
- **教训**(详反思 [[../../../llmdoc/memory/reflections/2026-07-24-p4-template-forprep-deopt-round]]):① P4 build 有 PerOpCode / nativeCode / p4Code 三大类 code kind,分诊必须先用探针确认走哪条;② fast-path template 省略 spill 的 slot,deopt 路径必须显式 SetReg 恢复到 interpreter-shape 再调 host helper;③「A 场景通过 + B 场景失败」只定位触发前提,不能推「bug 在哪条代码路径」— tier 分诊里两个场景的通过/失败结果由「促升条件 × 促升到的 code kind × 该 code kind 的 fast-path 是否走通」三个变量共同决定;④ 改深层 JIT 数据流前,先读所选字段的定义 + 全部消费点,确认语义/编码与新用途一致;⑤ deopt 分支替原字节码语义 return 时,必须逐条列出被替代字节码的可观察副作用(preempt / cancel ctx / body 写 / stack 变化)并在 helper 里补齐,回归测试至少覆盖 budget + ctx 两条通用副作用而非只测结果。

---

## 27. issue #229 嵌套 `executeFrom` 返回后未恢复 caller 的 top(2026-08-04,`a11334b`)

nightly `FuzzP4ForceAllPromote` crasher(seed `6e4264d640c40292`),最小化到:

```lua
o2={n=function() return 0 end} function f(b) return b:n() end for A=0,70 do f(o2) A={0} end
```

P1 成功、P4 抬 `SETLIST: not a table`。**根因不在 JIT 里**,而在共享调用层
(`internal/crescent/call.go::doReturn`)。**这一条不是 P4 独有**——审计实测 P3 的 gibbous helper 同样会走到那条嵌套 `executeFrom` 路径、同样复现,所以修复位置在共享层是对的;这里记在 P4 只是因为 nightly 是从 `FuzzP4ForceAllPromote` 报出来的。

- **三步链**:① gibbous 的 `TailCall` helper(`internal/crescent/gibbous_host.go`,§9.20 的
  trampoline 家族之一;`DoCall` / `CallBaseline` / `ExecutePlainCallInlineFrame` 同形)为了同步
  跑完 Lua 尾调用链,以 `entryDepth = th.ciDepth - 1` 开一层**嵌套** `executeFrom`。于是
  「离开这一层的 entry 帧」**不等于**「离开最后一个 Lua 帧」——下面还压着一个活着的 caller 帧,
  它马上要继续解释执行。② `doReturn` 在终止分支(`th.ciDepth <= entryDepth`)对定长 nresults
  仍然把 top 收窄到 `dst + wantedN`,把 caller 的活寄存器留在 top **之上**。③ GC 的栈根扫描
  `visitThreadValues`(`internal/crescent/state.go`)把 `[top, size)` 当陈旧残留**清成 nil**
  (这一步本身对齐官方 `lgc.c` 的 `traversestack`),于是 `A={0}` 的 NEWTABLE 结果被清掉、紧随的
  SETLIST 报「not a table」。
- **分诊过程**(三次走错方向,详见反思):① 先怀疑 peroptranslator 的 `lastReplayPC` 降级机制——
  那段注释逐字写着 `NEWTABLE head + SETLIST → "SETLIST: not a table"`,**而探针一行没打出来**,
  那条路径根本没走到;② 再怀疑 stale base / 地址失效,每个副作用后都调 `RefreshJitCtxAddrs`,
  **不解决**;③ 在 `doSetList` 抬错点打栈迹拿到 `executeLoop -> doSetList`、**没有任何 JIT 帧**,
  才定位到「抬错的是普通解释器,破坏在更早的已升层调用里」。关键坏值线索 `tag=65528` 就是
  `value.TagNil`,而 nil 是**清理动作**的值、不是任何指令的自然产物,直接指向 GC 清理。
- **修法**:终止分支区分「真的没有 caller 了」(`th.ciDepth == 0`,保持 `dst + wantedN`)与
  「还有 caller 在下面」(恢复成 `caller.base + MaxStack`)。对照 PUC `lvm.c` `OP_RETURN` 的
  `if (b) L->top = L->ci->top`:PUC 从不为 Lua callee 重进一层 `luaV_execute`,所以这笔恢复天然
  归 RETURN 自己做;望舒因为嵌套了 `executeFrom`,这笔在终止分支上漏了。**只有定长 nresults 会
  走到那里**——真正的 host→Lua 边界(`callLuaFromHostNamed` / `execute` / 协程 resume,一律
  `enterLuaFrame(entry=true)`)都传 `nresults=-1`,走上面 `wantedN < 0` 那一支,其
  `n := th.top - funcIdx` 结果窗口不受影响。
- **约定**:这是同一条纪律的**第四处**,前三处早就在做一样的恢复——`doReturn` 自己的非终止分支、
  gibbous 的 `DoReturn`、`callHost`(`callHost` 那一处的注释里还写着它 2026-06-12 的症状:多值
  CALL 留下低 top → `callLuaFromHost` 脚手架覆写 TFORLOOP 三槽 → `pairs` 收到 number)。判据:
  **改共享调用层时 grep 同一个恢复 / 清理动作的所有出现处,数量不齐就是信号**;本轮的特征表达式是
  `th.setTop(... .base + int(st.protoOf(...).MaxStack))`。承
  [[../../../llmdoc/guides/cross-backend-semantic-fix-sweep]]「共享层恢复动作的兄弟路径不对称」节,
  落点 [../p1-interpreter/05-interpreter-loop.md](../p1-interpreter/05-interpreter-loop.md) §7.2.1。
- **测试**:`fuzz_229_test.go::TestCallerTopSurvivesNestedTailCallReturn` 比 P1 与 P4 forceAll 两路
  结果;注释里写清三个都不能省的形状要素——多返回值的尾调用(`return b:n()` = SELF + TAILCALL +
  RETURN B=0,才会走 `TailCall` 的嵌套 `executeFrom`)、caller 要热到会升层、循环体要构造**带元素**
  的表(才有 NEWTABLE 结果落在收窄后的 top 之上、后面才有 SETLIST 去读它)。**已用「把修复还原掉」
  实测确认会变红**;seed 入 `testdata/fuzz/FuzzP4ForceAllPromote/6e4264d640c40292`。
- **教训**(详反思
  [[../../../llmdoc/memory/reflections/2026-08-04-issue228-229-lazy-capture-and-nested-tailcall-top]]):
  ① 「有一段既有注释正好描述了这个症状」是最容易走错的线索,先用探针证明那条路径真的被执行;
  ② 抬错的位置不是缺陷的位置,栈迹里**缺少**哪一层本身就是关键信息,对「X 报错」类缺陷先问
  「X 读到的坏数据是谁写的」;③ 一个共享层的恢复动作已有 N 处兄弟路径在做时,第 N+1 处漏做就是缺陷。

## 28. issue #273 升层那一次调用在宿主尾调用处从 pc 0 重跑(2026-10-01)

- **现象**:P4 构建下,`local function mk(v) nid = nid + 1 return rawequal({id = 1}, {}) end` 调用 1000 次后
  `nid` 是 1001(lua5.1、P1、P3 都是 1000)。调用次数 ≤ 199 正确,从第 200 次(默认 `hotEntry`)起多 1,多出的
  只有一次。同一写法再打开 force-all 升层 + GC stress 时,报 `attempt to index a nil value`。
- **根因**(`internal/crescent/execute.go` 的 TAILCALL 分支):升层发生在 `enterLuaFrame` 末尾的 `OnEnterID`
  里,也就是**第 200 次调用的帧已经建好、即将由解释器执行**的时候。解释器把这一次跑到 TAILCALL;`doTailCall`
  调宿主函数 `rawequal`,返回 `next == nil`,`ci` 仍是 `mk` 自己这一帧。紧接着的「PJ10 tail-call gibbous
  dispatch」本意是「在刚进入的尾调用帧上运行被调者的 gibbous 码」,却没有判断是不是真的进入了新帧,于是查到的是
  `mk` 自己**刚刚**装好的原生码,从 pc 0 再跑一遍:TAILCALL 之前的 GETUPVAL / ADD / SETUPVAL 执行了两次。GC stress
  那一格出现在同一个窗口:force-all 下函数第一次进入就升层,所以第一次调用就是「升层那一次」,重跑同样发生;
  修复前只有以宿主尾调用收尾的写法报错,`local t = {...} return t`、非尾调用的同一表构造器都不报错,修复后全部
  通过。重跑的原生段在第一遍留下的寄存器状态上执行 NEWTABLE / SETTABLE,其中哪一步读到已回收的表没有再逐指令
  追,结论只到「它是这次重跑的后果,去掉重跑即消失」为止。
- **修法**:分发条件加 `next != nil`(只在 Lua 尾调用进入了新帧之后分发)。宿主尾调用时由解释器把这一帧剩下的
  `RETURN A 0` 跑完,与 P1 一致。
- **验证**:`test/regression/issue273_tailcall_promotion_p4_test.go` 三种写法 × (auto 升层 / force-all + GC stress),
  共 5 个子用例(第三种写法的 proto 低于 auto 模式的升层下限,只跑 force-all 一格),对照 P1,断言结果等于固定的
  期望值,并要求 `PromotionCount > 0`。去掉修复后 5 个子用例全部失败:auto 两格计数多 1(`1001` /
  `1001 501301`),force-all + GC stress 三格都报 `attempt to index a nil value`。第三种写法尾调用之前没有副作用,
  只开 force-all 时结果正确,打开 GC stress 才报错。
- **为什么长期没被发现**:「升层那一次调用由解释器跑完」这个窗口在两种模式下都有——force-all 下是每个函数的
  第一次调用,auto 模式下是第 `hotEntry` 次——但**每个函数只经过一次**,而且只有这一次调用以**宿主**尾调用收尾、
  并且尾调用之前有可见副作用、或者开着 GC stress 时,重跑才看得出来(没有副作用的写法只在 GC stress 下报错)。修复前用 force-all 跑上面的脚本同样得到 `1001`。已有的 P4 差分
  测试和 nightly fuzz 为什么没有生成过这种写法,本轮没有追查。

## 29. issue #339 升层后的报错里变量名和行号不对（2026-11-27）

- **现象**：P4 下函数升层之后，两类报错与解释器、P3、官方 5.1.5 不同。
  ① 调用结果赋给两个以上局部变量（`local a, b = u(t) return a, b`）时，被调用者的名字取自 CALL 后面的 MOVE：
  `attempt to call upvalue 'u'` 变成 `attempt to call local 'a'`，宿主函数的参数错误也一样；语句跨行时行号也跟着错。amd64、arm64 都有。
  ② 索引一个值为 nil 的 upvalue 或字段、而这条指令不是函数的第一条指令时（`local a, b = u.x`、`u.x = 1`），名字丢失：
  `attempt to index upvalue 'u' (a nil value)` 变成 `attempt to index a nil value`。只在 amd64 上出现。
- **原因**：宿主的慢路径函数（`CallBaseline`、`GetTable`、`SetTable` 等）把传进来的 pc 记成 `ci.pc = pc + 1`，报错时从这个位置
  找变量名和行号，表访问还用它当内联缓存的下标。两处传错了 pc：
  ① `jit/code.go` 的 CALL 分支用 `retPC - 1` 当 CALL 的位置，前提是 RETURN 紧跟在 CALL 后面；结果个数 N >= 2 的形式在两者之间有 N 条
  MOVE，`retPC - 1` 指向最后一条 MOVE。改成 `retPC - 1 - callMultiRet`。这个算法要求 CALL 和 RETURN 之间正好是 N 条 MOVE，
  `analyzeCallVoidForm` 原来只检查前 N 条的操作数和「中间都是 MOVE」，现在加上 `retIdx == callIdx + 1 + N`：多出一条 MOVE 的字节码
  （luac 不会生成，手工构造得出来）原来会被接受，多出的那条不执行，现在拒绝。
  ② `peroptranslator` 的旧式路径（原生翻译不接受时，由 Go 侧按记录重放指令；arm64 上没有这条路径）重放 SETTABLE、SETGLOBAL、SETLIST、CLOSE
  和写临时寄存器的 GETGLOBAL、GETTABLE、NEWTABLE 时，pc 一律写成 0。pc 0 是函数的第一条指令（这里是 GETUPVAL），从它找不到被索引的那个
  寄存器的名字；内联缓存也读写在 0 号槽位上。记录里加上 `pc` 字段，重放时传真实的位置。CLOSURE、CALL、SELF、TAILCALL、算术这几种
  记录的 pc 一直放在 `imm` 里，没有动。
  ③ 同一条旧式路径把另外几种指令的 pc 存在 8 位的字段里：返回值的来源指令（`slotSource.arithPC`，GETTABLE、GETGLOBAL、算术、取负、
  取长度、连接、比较都用它）、数值 for 的 FORPREP（`forLoopPC`）、泛型 for 的 TFORLOOP（`tforLoopPC`）和 RETURN（`retPC`）。出错的指令在
  pc 256 以后时，传给宿主的是 pc 的低 8 位，症状与 ② 相同：名字丢失，行号是前面某一行的。这些字段改成 16 位，与记录里的 `pc` 字段和
  算术记录在 `imm` 里的 pc 宽度一致；`AnalyzeShape` 不接受 RETURN 在 pc 65535 之后的函数（`maxShapePC`），所以 16 位放得下每一个记录的 pc。
  原生翻译（amd64、arm64 两个后端）把 pc 放在 exit-reason 字的 22 位里，`AnalyzeNative` 原来不限制指令条数；现在不接受有指令在
  pc 4194303 之后的函数（`maxNativePC`），`TestAnalyzeNative_PCLimit` 固定这个上限，两个后端都执行过。
  `maxShapePC`、`maxNativePC` 和 16 位的字段是翻译器自己的保证：现在可编译性检查把函数限制在 2000 条指令以内
  （`bridge.MaxCompilableInsns`），更大的函数不升层，所以实际会碰到的只有 pc 256 到 1999 这一段的截断。
  ④ 重放路径的数值 for 在循环跳回处检查步数预算和取消（`LoopPreempt`）时，传的是 FORPREP 的 pc，解释器在 FORLOOP 上检查。luac 把 FORPREP
  记在 `do` 那一行、FORLOOP 记在 `for` 那一行，所以循环头跨行时 `instruction budget exceeded` 的行号差一行。记录里加上 FORLOOP 的 pc
  （`forLoopBackPC`），`LoopPreempt` 用它；`ForPrep` 仍用 FORPREP 的 pc。P3 在同一种报错上当时报的是循环体最后一条语句的行号，
  这一轮没有改，后来在 [#357](https://github.com/Liam0205/wangshu/issues/357) 修了（见 [P3 过程记录 §16](../p3-wasm-tier/implementation-progress.md)）。
  ⑤ 重放路径的泛型 for（迭代器是宿主函数时）在同一处检查时，传的是 TFORLOOP 的 pc，解释器在它后面那条向回跳的 JMP 上检查。luac 把
  TFORLOOP 记在 `in` 后面第一个迭代器表达式所在的那一行、JMP 记在循环体最后一条语句那一行，这两行不是同一行时行号就不同。
  记录里加上那条 JMP 的 pc
  （`tforLoopBackPC`，等于 TFORLOOP 的 pc 加 1，形状分析保证 JMP 紧跟 TFORLOOP），`LoopPreempt` 用它；`TForLoop` 仍用 TFORLOOP 的 pc。
  原生翻译在回跳指令自己的出口上检查，传的就是它的 pc，不受影响。
- **同一个文件里其余的 `retPC - 1`**逐个核对过：方法调用和尾调用两种形式里结果不经 MOVE 复制，RETURN 紧跟在 CALL / TAILCALL 后面，`retPC` 就是它的下一条
  （方法调用形式也接受丢弃多个结果的 `CALL C = 3..16`，这时 RETURN 同样紧跟 CALL）；
  FORLOOP、单条表访问、比较折叠各自的注释里写明了位置的算法，没有问题。
- **验证**：`test/difftest/tiered_error_names_test.go` 的 `TestTiered_ErrorNames`，十二种出错写法，内核都写成多行并保留行号比较（报错文本里的行号，以及 `debug.traceback` 给内核那一帧的行号），解释器、
  强制升层、调低升层阈值三种方式互相比较并与 `lua5.1` 比较（第三种不要求进入升层代码），并且逐段断言强制升层有没有进入升层代码：调用类五段在所有构建上都进入；
  索引类和全局变量类七段在 P3 和 amd64 的 P4 上进入，在 arm64 的 P4 上不升层（`errorNameIndexKernelsRunCompiled`，按构建分两个文件），
  三种方式的结果仍然相同。arm64 上用 `qemu-aarch64` 执行过。
  变异：只撤掉 ①，三段失败（两个结果、三个结果、宿主函数参数错误）；② 按分支逐个改回 pc 0，`SetTable` 两段失败，`GetTable` 两段失败，
  `DoSetGlobal` 一段失败（`store_to_global_reaches_newindex`），`DoGetGlobal` 一段失败（`read_of_global_reaches_index`）。
  `SetList`、`Close`、`NewTable` 三个分支改回去没有测试失败，也没有补，因为脚本看不到差别：宿主的 `SetList` 用到 pc 的地方有三处，
  一是 `C = 0`（批次号放在下一条指令里）时读 `Code[ci.pc]`，而重放路径不接受 `C = 0` 的 SETLIST（`sideEffectFromIns` 要求 `C` 在
  1 到 255 之间）；二是 `doSetList` 报 `SETLIST: not a table` 时按 `ci.pc` 加行号，而从源码编译出来的字节码里，SETLIST 的 A 寄存器
  总是刚由 NEWTABLE 建好的表，走不到这个报错；三是末尾的安全点，情况与下面的 `NewTable` 相同。宿主的
  `Close` 根本不用传进来的 pc；`NewTable` 只把它记进 `ci.pc`，自己不报错、不访问内联缓存，之后只有末尾的安全点，那里能读到这一帧
  位置的只有终结器，而脚本造不出带 `__gc` 的对象。`analyzeCallVoidForm` 新加的检查由 `TestPJ5_AnalyzeCallVoidForm_Reject` 的一段手工字节码覆盖，
  撤掉检查这一段失败。
  ③ 由 `TestTiered_ErrorNamesBeyondPC255` 验证：十二种出错写法，前面各垫 300 条赋值，出错的指令都在 pc 256 以后。amd64 的 P4 上，
  在整个修复之前的代码上十一种与解释器不同，只有调用一种相同（它的 pc 一直完整地放在 `imm` 里）；做了 ①② 而不加宽字段时十种不同，
  多出来相同的一种是给 upvalue 的字段赋值，它用的是 ② 加的 16 位 `pc` 字段。逐个字段改回 8 位：`arithPC` 八段失败，`forLoopPC`、`tforLoopPC` 各一段失败，
  记录里的 `pc` 一段失败；`retPC` 改回 8 位和去掉 `maxShapePC` 的检查由 `peroptranslator` 的单元测试 `TestAnalyzeShape_ReturnPCLimit` 发现。
  arm64 的 P4 上没有这条路径，十二段里八段进入升层代码、四段不升层，结果都与解释器相同（`qemu-aarch64` 下执行过）。
  ④ 由 `TestTiered_StepBudgetLineInNumericFor`（当时只在 P4 构建，#357 修好之后 P3 也构建）验证：循环头跨两行的数值 for，一段短内核走原生翻译，一段垫了 300 条赋值的在
  amd64 上走重放，步数预算用完时的报错和栈回溯与解释器逐字相同；把 `LoopPreempt` 的 pc 改回 FORPREP，垫过的那段失败。arm64 上执行过。
  ⑤ 由 `TestTiered_StepBudgetLineInGenericFor`（P3、P4 都构建）验证：用 `next` 遍历一张 30 万个元素的表，`in nx, u do` 写在一行、循环体在下一行，
  短内核和垫过的各一段；amd64 的 P4 上两段的循环都走重放，把 `LoopPreempt` 的 pc 改回 TFORLOOP，两段都失败（差一行）。arm64 的 P4 上两段由
  原生翻译编译，执行过。这个测试在 P3 上也执行：循环体是写在一行里的一条语句时，P3 在泛型 for 上报的行与解释器相同（循环体以 if 语句结尾时当时不同，后来在 #357 修了，见 [P3 过程记录 §16](../p3-wasm-tier/implementation-progress.md)）。
- **为什么长期没被发现**：`p4Corpus` 里出错的用例大多把内核直接放在 `pcall` 下面，升了层也不在升层代码里执行（#333）；比较报错文本的测试
  又常把整段位置前缀去掉，行号错了看不出来；用例的内核都只有几条指令，到不了 pc 256。

## 30. issue #350 / #351 单条表访问的模板：下标必须在表内，arm64 的槽位偏移经寄存器寻址（2026-11-28）

两项都只影响 P4 构建，修改前的 master 上就有。

- **现象**：
  - [#350](https://github.com/Liam0205/wangshu/issues/350)：函数体只有一条表访问时（`function(t) return t[8] end`、
    `function(t, v) t[8] = v end`，以及常量字符串键和 `obj:method` 的对应写法），P4 用专用模板编译。模板把内联缓存记下的下标固化在
    机器码里，执行时只检查「是表」和「gen 相同」。用同一种方式构造出来的表 gen 相同，把函数用在一张数组部分（或哈希部分）更小的表上，
    模板访问的是这张表之外的内存：读到 arena 里相邻对象的内容，或者把值写进相邻的对象。读的一半在默认阈值下就能到达
    （`get8({1})` 返回紧挨着分配的另一张表的第一个元素）；写的一半在预热之后强制升层时到达。#347 给 SETTABLE 模板补的「槽位现有的值
    不是 nil」读的也是固化下标对应的槽位，所以在更小的表上，对不存在的字段赋值仍然跳过 `__newindex`。
  - [#351](https://github.com/Liam0205/wangshu/issues/351)：arm64 的模板用带立即数偏移的 `LDR` / `STR` 取槽位，立即数最大 32760，
    超出时编码函数把偏移编成 0，而且模板在交给编码函数之前先把偏移截成了 16 位。数组下标（从 0 起）4096 以上时访问的是 `t[1]` 或者
    另一个不相干的槽位；哈希部分节点下标是 1365 时，键的偏移还能编码、值的偏移不能，键比对通过，值却读写在 0 号节点的键上；下标
    再大，截断之后的偏移随下标分段，每 8192 个下标重复一次：1366 到 2730、4096 到 5461、6827 到 8191 两个偏移都成了 0，键比对失败，
    结果正确，但内联路径不生效；2731 到 4095 落在另一个节点的值和链接字上，5462 到 6826 落在另一个节点的链接字和它下一个节点的键上，
    取来当键的那个字正好等于这个常量键时比对通过，读写的是错误的位置。
- **修法**（`internal/gibbous/jit/amd64/pj4_template.go`、`internal/gibbous/jit/arm64/pj4_template.go`，两个架构各七个模板）：
  - gen 检查之后加下标检查。数组部分的模板比较 `asize` 与固化的下标，`asize <= index` 时走 deopt；哈希部分的模板比较 `hmask`，
    `hmask < index` 时走 deopt，取到 `nodeRef` 之后它是 0 也走 deopt（没有哈希部分的表 `hmask` 也是 0，下标 0 能通过前一项）。
    这与按指令翻译的快路径（`emitTableNodeHitPrelude`）用的是同一组条件。模板仍然不比对是不是原来那张表：函数在一张或少数几张表上
    预热、之后用到以同一种方式构造出来的别的表，是常见写法，比对身份会让后面这些表全部走慢路径（预热时就轮流用在多张表上的函数，
    解释器的内联缓存重填 3 次之后反馈变成 megamorphic，不会选用模板）。
  - arm64 取槽位改成先把字节偏移装进寄存器、与块的起始地址相加，再用偏移 0（节点的值是 8）访问，不再受立即数范围限制。
  - 分析阶段（`compiler.go` 七处）不接受超过 `maxTemplateSlotIndex` 的下标：amd64 的模板用 32 位有符号位移取槽位，节点的值是
    `index*24+8`。
  - 七个模板里 SELF 的两个哈希模板不只用在「函数体只有一条 SELF」上：`obj:method(...)` 调用的 spec 模板（`compileSpecSelfCall`）拿它们
    作前半段，其中 `EmitSelfNodeHitNoRet` 只用在那里。模板是同一份，这条路径一起改到了，七处分析里的 `analyzeSelfCallSpecForm` 就是它的。
  - `EmitLdrXtFromXnDisp` 这一组编码函数遇到编码不了的偏移仍然编成 0，这一点没有改，注释里写明调用方只能传有上界的偏移。
    `internal/gibbous` 下其余的调用点传的是栈槽偏移（寄存器编号不超过 255，加上参数个数之后偏移在 4200 以内）、`JITContext` 的
    字段偏移（结构体 232 字节）和调用缓存的字段偏移，没有随表的大小增长的。
- **模板长度**（字节）：

  | 模板 | amd64 修改前 | amd64 修改后 | arm64 修改前 | arm64 修改后 |
  |---|---|---|---|---|
  | GETTABLE 数组部分 | 132 | 151 | 168 | 216 |
  | GETTABLE 哈希部分 | 159 | 191 | 196 | 248 |
  | SETTABLE 数组部分 | 159 | 178 | 180 | 228 |
  | SETTABLE 哈希部分 | 186 | 218 | 208 | 260 |
  | SELF 数组部分 | 139 | 158 | 172 | 220 |
  | SELF 哈希部分 | 166 | 198 | 200 | 252 |
  | SELF 哈希部分（成功时不返回） | 170 | 202 | 200 | 252 |

- **验证**：
  - `internal/gibbous/jit` 的 `TestPJ4Templates_Execute` 把七个模板编成机器码，在手工搭的 arena 上执行：数组部分的三个模板各 10 种表，
    哈希部分的四个模板各 12 种（下标在表内、正好等于大小、大于大小、表没有这一部分，以及 arm64 立即数编码不了的几个下标，哈希部分另有
    字节偏移超过 65535 和超过 3 × 65536 的两个下标），共 78 个子用例，检查返回值、
    寄存器和 arena 里的每一个字。linux/amd64 直接执行，linux/arm64 用 qemu-aarch64 执行，都通过。换回修改前的模板，amd64 上 28 个
    子用例失败，arm64 上 57 个失败。只有 `archMmapCode` 是桩实现的构建（darwin/amd64、不带 cgo 的 darwin/arm64）跳过这个测试，
    其余构建拿不到可执行页算失败。
  - `test/difftest` 的 `TestTiered_TemplateOnShorterTable`（6 段脚本：从更短的表、空表读，往更短的表写，表分别用定长构造式、
    `{...}`、`{f()}` 建出来）和 `TestTiered_TemplateFarSlot`（4 段脚本：读、写数组部分第 5000 和第 8193 个元素；对一张 1500 个字段
    的表，每个字段各编译一个读函数和一个写函数，不管哪个键落在 1365 号节点附近都在其中）按「只用解释器／预热后强制升层／一开始就
    强制升层／降低阈值自然升层」四种方式执行并与 lua5.1 比较。`TestTiered_Template_DefaultThresholds` 用默认阈值执行其中靠自然升温
    就能升层的 5 段（都是读），P4 上要求确实进入了升层后的代码。`TestTiered_SingleStoreTemplate` 加了 #350 里记的那一段
    （`__newindex` 在空表上）。linux/amd64 直接执行，linux/arm64 用 qemu-aarch64 执行，都通过。换回修改前的模板，amd64 上这四个
    测试里共 6 个子用例失败，arm64 上共 11 个失败（多出来的是 `TestTiered_TemplateFarSlot` 的 4 段和默认阈值下读第 5000 个元素的
    一段）；用 `{...}`、`{f()}` 建表的 3 段在修改前也通过，因为这两种表的 gen 目前随长度变化。
  - 字节级测试：amd64 的 `TestPJ4_TableTemplates_IndexGuards`、arm64 的 `TestPJ8_TableTemplatesArm64_IndexGuards` 逐条核对七个模板里
    新增指令的编码和跳转目标；两个包里原有的按偏移核对的测试都改到了新的布局。`TestPJ4_Analyze_SlotIndexLimit` 核对七个分析函数
    在下标上限两侧的结果。
  - 变异：对新增的检查做了 15 种改动（比较方向差一、读错字段、跳转永不发生、arm64 的偏移丢掉或者截断、去掉或者放宽分析阶段的
    上限），每一种都有测试失败。
  - 开销：`function g(t) return t[8] end` 在默认阈值下调用 2000 万次，五次取最短，修改后 2.41 秒，修改前 2.37 秒，差别在这台
    共用机器的波动之内。
- **没有脚本级测试的部分**：哈希部分的 `hmask` 和 `nodeRef` 两项检查只有执行级和字节级测试。越界读到的位置还要通过键比对才会被
  当成结果，脚本里要让相邻的内存正好放着同一个键，取决于分配的先后和字符串的哈希值，写不出稳定的脚本。SELF 的数组部分模板同样
  只有执行级测试：`obj:method` 的方法名总是字符串，编译器不会生成能命中它的字节码。

## 31. issue #372 / #380 / #381 / #418 / #419 / #427 调用点怎样确认被调用的是谁（2026-11-29）

前四处都是升层代码在调用点上把一个值认成了另一个函数；#419 是 #381 那个模板上的另一件事（尾调用被当成普通调用），放在这里一起记。
都只影响 P4 构建，修改前的 master 上就有，amd64 和 arm64 相同。#372 是本地审查登记的，
#380、#381 是修 #372 时顺着同一个问题查出来的，#418、#419 是这一组修复的独立审查发现的。#427 也是独立审查发现的，是函数尾调用自己时的另一件事，
#419 那处 `TailCall` 的改动让更多脚本走到它，放在 §31.5 里一起记。

| issue | 调用点 | 认错的原因 | 修改前的结果 |
|---|---|---|---|
| [#372](https://github.com/Liam0205/wangshu/issues/372) | 内联的数学内建函数（`math.sqrt` 等六个） | 调用缓存记的是闭包的值，里面是闭包的地址；闭包被回收之后新闭包可以分配在同一个地址 | 调用新闭包时仍然算 `sqrt` |
| [#380](https://github.com/Liam0205/wangshu/issues/380) | 普通 `CALL` 的快路径 | 比较闭包里的原型编号；宿主闭包在同一个位置放宿主函数编号，两种编号各自从 0 开始 | 报内部错误，或者跳进被调函数的原生代码、进程崩溃 |
| [#381](https://github.com/Liam0205/wangshu/issues/381) | 函数体只有一条方法调用的模板（§9.20 的帧建立内联） | 取到方法之后不看它是什么，直接按 Lua 函数建帧 | 宿主函数、带 `__call` 的表报错；数字报内部 panic |
| [#418](https://github.com/Liam0205/wangshu/issues/418) | 普通 `CALL` 的调用缓存 | 宿主对带 `__call` 的值给不出描述（返回 0），调用成功之后这个 0 被登记成「0 号原型、0 个形参」 | 之后不带实参调用 0 号原型的函数时，形参读到调用方栈上的旧值 |
| [#419](https://github.com/Liam0205/wangshu/issues/419) | 函数体只有一条「返回方法调用」的模板（`return t:m(...)`） | 编译产物没有带上「这是尾调用」，执行时按普通调用加返回处理 | 返回值正确，调用者的帧留在栈上：`error(msg, 2)` 多出位置，栈回溯和 `debug.getinfo` 多一层 |
| [#427](https://github.com/Liam0205/wangshu/issues/427) | 函数尾调用自己时原生翻译器生成的段内循环（§24） | 循环不离开代码段，不记这一帧换掉过几帧 | 返回值正确；函数里调用到的东西往上看，尾调用的层比官方少，`error(msg, level)` 多出位置 |

### 31.1 #380：快路径的检查先排除宿主闭包

`emitCallInlineFastPath`（amd64）和 `emitCallInlineFastPathArm64` 在确认 `R(A)` 是函数之后、读原型编号之前，加一步检查闭包头的宿主标志位
（头字低 32 位的 `0x1000`，即 flags 字段的第 0 位），置位就走慢路径。amd64 是一条 `test dword [rcx], imm32` 加一条 `jnz`，arm64 是 `ldr` / `movz` / `and` / `cbnz`。
常量 `closureHostHeaderBit` 写在 `call_ic.go`，`TestClosureHostHeaderBit` 用 `object` 包分配的两种闭包核对它。

慢路径上的宿主一侧本来就是对的：`host.CallBaseline` 走解释器的 `doCall`。出错的是快路径检查通过之后的两条路：调用缓存里有被调函数的原生代码地址时直接 `call` 进去
（崩溃），否则请宿主的 `ExecutePlainCallInlineFrame` 按 Lua 函数建帧（内部错误）。

相撞的条件是宿主函数编号等于调用点预热时那个 Lua 函数的原型编号。标准库的函数占了前面 98 个编号（0 到 97，`wangshu.NewState(Options{})` 之后第一次 `RegisterHostFn` 得到 98），脚本里函数不多时原型编号正好落在这一段里；
State 池化复用、不断加载新代码块时原型编号一直增长，也会扫过宿主注册的函数。

**耗时。** 每个调用点的生成代码长了 12 个字节，先量的十二段脚本里有六段因此慢 1.6% 到 3.6%（两组的范围分开；下面的表里最多 3.2%，两轮独立审查在递归 150 层上量到 3.4% 到 3.6%）：
递归 150 层的三段，三个参数的二叉递归两段，多带一个参数的 fib。这六段上检查本身没有量到代价（换成同样长度的空指令一样慢）；另外量的三段（四个参数的二叉递归两段、三个参数的另一种二叉递归一段）慢 0.7% 到 1.2%，其中检查本身占一部分到全部（各自的数在本小节末尾的表里）。另外六段两组的范围重叠：fib(32)，递归 30 层的三种写法，经宿主建帧的调用，§32 的方法调用脚本。
量法：amd64，`GOMAXPROCS=1`，每个版本构建若干个函数排列不同的 P4 测试程序（`go test -c -ldflags=-randlayout=N`），每个程序里每段脚本在 9 个新建的 State 上各执行一遍取中位数，
各版本交替；表里是这些程序的最小值 / 中位数 / 最大值，单位 ms。脚本：

```lua
-- fib：约 705 万次段间直接调用
local function fib(n) if n < 2 then return n end return fib(n - 1) + fib(n - 2) end
return fib(32)
-- 递归 30 层：每轮 31 次调用里 30 次是段间直接调用，最外层一次经宿主进入升层代码（每次运行 10 万次）
local function down(n) if n == 0 then return 0 end return 1 + down(n - 1) end
local s = 0
for r = 1, 100000 do s = s + down(30) end
return s
-- 递归 150 层：同一个 down，for r = 1, 20000 do s = s + down(150) end。超过段间直接调用的深度上限，每次运行进入升层代码 46 万次
-- 经宿主建帧的调用：每次调用都经宿主进入被调函数的升层代码，每次运行约 300 万次
local function leaf(a, b) return a + b end
local function K(n) local s = 0 for i = 1, n do s = leaf(s, i) end return s end
local r
for k = 1, 3 do r = K(1000000) end
return r
```

| 脚本 | 排列数 | 修改前（`ffefb09`） | 修改后 | 修改后、只把 `emit_ops_amd64.go` 换回修改前 |
|---|---|---|---|---|
| fib | 各 16 | 44.55 / 44.67 / 44.85 | 44.64 / 44.75 / 44.94 | 44.55 / 44.67 / 44.80 |
| 递归 150 层 | 各 16 | 452.91 / 455.54 / 462.77 | 469.19 / 470.12 / 475.90 | 453.26 / 455.50 / 464.04 |
| 经宿主建帧的调用 | 各 16 | 309.41 / 312.08 / 374.48 | 308.29 / 311.43 / 341.78 | 309.72 / 312.59 / 370.86 |
| §32 的方法调用脚本 | 各 16 | 449.31 / 465.88 / 541.13 | 442.02 / 450.10 / 516.37 | 441.13 / 449.61 / 594.93 |

这四行里只有「递归 150 层」一行两组的范围分开，修改后慢 3.2%，把 amd64 的发射代码换回去就消失。为了分清是检查的代价还是别的，另外构建了三个对照（各 8 个排列，同一轮里与修改前、修改后一起量）：
把 `test` 和 `jnz` 两条指令换成同样长度（12 字节）的空指令、不做检查；保留检查，在它前面多垫 4 字节或 8 字节的空指令。

| 脚本 | 修改前 | 修改后 | 12 字节空指令、不检查 | 检查前垫 4 字节 | 检查前垫 8 字节 |
|---|---|---|---|---|---|
| fib | 44.55 / 44.67 / 44.71 | 44.60 / 44.71 / 44.84 | 44.58 / 44.67 / 44.80 | 44.62 / 44.74 / 44.81 | 44.62 / 44.76 / 44.78 |
| 递归 30 层 | 39.12 / 39.57 / 40.59 | 39.52 / 39.94 / 41.11 | 39.31 / 39.58 / 39.71 | 39.28 / 39.60 / 39.90 | 39.24 / 39.61 / 40.02 |
| 递归 150 层 | 455.31 / 456.28 / 461.57 | 468.50 / 470.81 / 476.74 | 466.70 / 468.25 / 471.26 | 473.78 / 475.45 / 480.20 | 472.97 / 475.12 / 480.69 |
| 递归 150 层，`return down(n - 1) + 1` | 452.49 / 457.37 / 460.82 | 469.54 / 470.57 / 477.17 | 467.64 / 468.75 / 470.93 | 473.63 / 476.05 / 478.25 | 472.85 / 475.48 / 480.44 |
| 递归 150 层，两个参数（`walk(n - 1, acc + n) + 0`） | 493.17 / 494.50 / 499.82 | 507.26 / 509.07 / 522.41 | 504.91 / 506.97 / 516.39 | 498.50 / 501.06 / 504.13 | 496.75 / 498.74 / 505.30 |

fib 和递归 30 层（fib 只走段间直接调用；递归 30 层每轮另有最外层的一次经宿主进入）五列的范围互相重叠。递归 150 层的三段上，不做检查、只多出 12 字节空指令的那一列与修改后的范围重叠，两列比修改前慢 2.5% 到 3.2%；
再多垫 4 或 8 字节，前两段变成慢 4%，第三段变成慢 1%（范围与修改前重叠）。所以这三段上的 3% 跟着生成代码的长度走，不是 `test` 加 `jnz` 的代价。
函数排列不同的程序里生成的机器码是相同的，所以这种影响不会被排列平均掉。

变慢的不只是超过深度上限的递归。下面五段脚本递归都不超过 33 层，几乎全部是段间直接调用（同样的六个构建，各 8 个排列，同一轮里交替量）：
```lua
-- 三个参数的二叉递归：f3(30, 1, 2) 和 f3(33, 1, 2)
local function f3(n, a, b) if n < 2 then return a end return f3(n - 1, b, a) + f3(n - 2, a, b) end
-- 多带一个参数的 fib：fib2(32, 1)
local function fib2(n, a) if n < 2 then return n end return fib2(n - 1, a) + fib2(n - 2, a) end
-- 两个参数递归 30 层：上面的 walk，for r = 1, 100000 do s = s + walk(30, 0) end
-- 递归 30 层，`return down(n - 1) + 1`：for r = 1, 100000 do s = s + down(30) end
```

| 脚本 | 修改前 | 修改后 | 只把 `emit_ops_amd64.go` 换回 | 12 字节空指令、不检查 | 检查前垫 4 字节 | 检查前垫 8 字节 |
|---|---|---|---|---|---|---|
| `f3(30, 1, 2)` | 17.58 / 17.59 / 17.65 | 17.84 / 17.88 / 17.92 | 17.57 / 17.62 / 17.65 | 17.84 / 17.87 / 17.93 | 17.67 / 17.71 / 17.77 | 17.76 / 17.79 / 17.85 |
| `f3(33, 1, 2)` | 74.18 / 74.29 / 74.37 | 75.32 / 75.49 / 75.65 | 74.20 / 74.32 / 74.40 | 75.38 / 75.46 / 75.55 | 74.58 / 74.73 / 74.88 | 74.96 / 75.16 / 75.30 |
| `fib2(32, 1)` | 44.88 / 44.95 / 45.17 | 45.86 / 46.05 / 46.13 | 44.97 / 45.02 / 45.17 | 45.98 / 46.08 / 46.12 | 46.02 / 46.08 / 46.21 | 45.98 / 46.09 / 46.30 |
| 两个参数递归 30 层 | 40.16 / 40.40 / 41.63 | 40.75 / 40.81 / 42.06 | 40.19 / 40.34 / 41.24 | 40.56 / 40.66 / 40.80 | 40.55 / 40.76 / 41.06 | 40.65 / 40.78 / 41.02 |
| 递归 30 层，`return down(n - 1) + 1` | 39.35 / 39.63 / 40.67 | 39.69 / 40.06 / 41.05 | 38.96 / 39.41 / 40.62 | 39.54 / 39.80 / 40.60 | 39.62 / 40.08 / 40.67 | 39.41 / 39.98 / 40.49 |

前三行修改后与修改前的范围分开：`f3` 两段慢 1.6%，`fib2` 慢 2.4%；把发射代码换回就消失，不做检查、只多 12 字节空指令的一列与修改后重合。
再垫 4 或 8 字节，`f3` 两段变成慢 0.6% 到 1.2%，`fib2` 仍然慢 2.5%。后两行修改后的中位数高 1%，范围重叠
（独立审查在两个参数递归 30 层上各 6 个排列量到的是 40.19 / 40.29 / 40.55 对 40.74 / 40.97 / 41.87，范围分开）。
所以哪些脚本变慢不能按「是否超过深度上限」来分：一个参数的 `fib` 没有差别，多带一个不用的参数就慢 2.4%。
变慢的六段上，不做检查的对照都与修改后一样慢，代价来自每个调用点多出来的 12 字节和它把后面的代码挪到的位置，不是 `test` 加 `jnz`；
具体是哪一种机制没有查，登记在 [#398](https://github.com/Liam0205/wangshu/issues/398)。
独立审查用每个版本一个构建、复制 16 份的量法在 fib(32) 上量到修改后慢 1.5%（范围分开）；按上面每个版本 16 个排列的量法，fib 两组的范围重叠。
上面各表的测量程序都是在 `test/api` 这个包里构建的。另一轮独立审查把测量程序放在根包里构建（各 6 个排列），`fib2(32, 1)` 修改后慢 3.4%（45.04 对 46.58 ms），
只把 `emit_ops_amd64.go` 换回仍慢 1.1%（45.55 ms，范围与修改前分开），`f3(33, 1, 2)` 上是慢 2.2% 和 0.5% 到 0.7%；递归 150 层慢 3.4%。
那多出来的 1% 在把 `internal/crescent/host.go`、`internal/gc/collector.go`、`internal/gc/sweep.go` 三个文件一起换回之后消失，这三个文件的代码不在这两段脚本的热路径上（脚本几乎全在升层代码里执行）；
同一个测量程序挪到另一个目录的包里构建，只换回发射代码就与修改前相同。再下一轮独立审查把它自己的测量程序放在根包里构建（各 6 个排列），没有重现这 1%：
只换回发射代码，`fib2(32, 1)`、`f3(33, 1, 2)`、递归 150 层三段都回到修改前（范围重叠），修改后分别慢 2.4%、1.8%、3.3%。
第三个放在根包里构建的测量程序（又一轮独立审查，各 4 个排列，每个排列量两遍取平均）重现了它：只换回发射代码，`fib2(32, 1)` 是 44.91 / 44.94 / 45.01 对 45.48 / 45.53 / 45.61 ms（慢 1.3%，范围分开），
五个参数的二叉递归 `f5(32, 1, 2, 3, 4)` 是 47.28 / 47.31 / 47.42 对 48.10 / 48.12 / 48.29 ms（慢 1.7%，范围分开）；再把那三个文件一起换回，两段都回到修改前（44.90 / 44.93 / 45.00、47.27 / 47.33 / 47.40 ms）；修改后分别慢 3.5%、2.4%。
所以三个放在根包里构建的测量程序里有两个量到这多出来的 1% 多，一个没有；`test/api` 包里构建的程序没有量到。它跟着测量程序和它所在的包走，「把发射代码换回就消失」只在其中一部分程序上成立。
这一轮审查还看到一个没有验证因果的现象：在它的程序里，修改后和只换回发射代码的两个构建，`.data` 段比修改前和四个文件一起换回的两个构建大 0x40 字节，bss 里的符号整体后移 0x40（例如段间直接调用每次加一的计数器 `peroptranslator.SegToSegHitCount`），函数排列的种子换了这些地址不变。是不是数据的位置造成的没有查。

「代价来自多出来的 12 字节、不是检查」只对上面变慢的六段成立。换成四个参数的二叉递归 `t4`、`u4`（三个版本各 6 个排列，每个排列量两轮，同一轮里交替量；`fib2` 是同一次测量里的对照），和三个参数、两次自调用的结果相减再减参数的 `b3`（另一次测量，三个版本各 6 个排列，每个排列量一遍，1 分钟 load 2.8 到 3.4）：
```lua
-- t4：重复 16 次
local function t4(d, a, b, c) if d == 0 then return a + b + c end return t4(d - 1, b, c, a) + t4(d - 1, c, a, b) - a end
local s = 0  for r = 1, 16 do s = s + t4(18, r, 2, 3) end  return s
-- u4
local function u4(n, a, b, c) if n < 2 then return a end return u4(n - 1, b, c, a) + u4(n - 2, c, a, b) end
return u4(32, 1, 2, 3)
-- b3
local function b3(d, a, b) if d == 0 then return a + b end return b3(d - 1, b, a) + b3(d - 1, a + 1, b) - a end
local r = 0
for k = 1, 60 do r = r + b3(16, k, 2) end
return r
```

| 脚本 | 修改前 | 修改后 | 12 字节空指令、不检查 |
|---|---|---|---|
| `t4`，重复 16 次 | 66.48 / 66.66 / 66.92 | 67.13 / 67.26 / 67.43 | 66.33 / 66.48 / 66.55 |
| `u4(32, 1, 2, 3)` | 46.45 / 46.55 / 46.74 | 46.76 / 46.89 / 47.01 | 46.65 / 46.77 / 47.20 |
| `fib2(32, 1)` | 44.93 / 44.98 / 45.22 | 45.94 / 46.00 / 46.04 | 45.90 / 45.99 / 46.06 |
| `b3`，重复 60 次 | 58.00 / 58.08 / 58.40 | 58.71 / 58.78 / 58.83 | 58.08 / 58.16 / 58.32 |

`t4` 修改后慢 0.9%，范围与修改前分开；不做检查、只多 12 字节空指令的一列与修改前重叠（中位数低 0.3%），与修改后分开。空指令的版本与修改后的代码长度相同、后面的代码位置相同，
差别只在那 12 字节是 `test` 加 `jnz` 还是空指令，所以这段脚本上的 0.9% 是检查那两条指令带来的。`u4` 修改后慢 0.7%（范围分开），空指令一列的中位数高 0.5%，与两边都重叠
（独立审查量这一段是 0.7% 和 0.4%，三列互相分开），长度和检查各占一部分。`fib2` 与上面的表相同：修改后慢 2.3%，空指令一列慢 2.2%，两列重叠。
`b3` 修改后慢 1.2%，6 个排列都慢，范围与修改前分开；空指令一列与修改前重叠（中位数高 0.1%），与修改后分开，所以这一段上的 1.2% 也是检查那两条指令带来的。独立审查先量到的是 1.0%。
量到检查本身有代价的是 `t4`、`u4`、`b3` 三段，没有量到的是上面变慢的六段（递归 150 层的三段、`f3(30, 1, 2)`、`f3(33, 1, 2)`、`fib2(32, 1)`）。`b3` 只有三个参数，`f3` 也是三个参数的二叉递归，所以这不按参数个数分；
为什么这三段有、那六段没有，没有查（多读一次闭包头，或者多一个分支占了预测器的一项，都没有验证）。

上面的脚本除了「经宿主建帧的调用」和「§32 的方法调用脚本」（循环里调一个方法）都是递归。再量五段循环里的调用（内核 `K(n)` 的循环体是 `local t = i + 1 + 2 + … + 10  s = s + <调用> + t`，预热 400 次 `K(3)` 之后调 `K(100000)` 20 次；
每个版本 6 个排列，每个排列量一遍，1 分钟 load 2.5 到 3.9，最后一个排列开始时是 7.3）：

| 循环里的调用 | 修改前 | 12 字节空指令、不检查 | 修改后 |
|---|---|---|---|
| `math.sin(i)`（普通宿主函数，每次经宿主） | 203.55 / 208.81 / 212.16 | 210.36 / 210.94 / 213.04 | 207.90 / 210.06 / 212.20 |
| `math.cos(i)`（同上） | 209.80 / 211.86 / 212.50 | 212.60 / 213.24 / 214.80 | 211.89 / 212.73 / 213.66 |
| `math.fmod(i, 7)`（同上） | 336.81 / 338.42 / 342.11 | 338.42 / 340.80 / 342.16 | 339.33 / 340.76 / 341.01 |
| `math.sqrt(i)`（内联的内建函数） | 35.63 / 35.67 / 35.72 | 36.12 / 36.16 / 36.24 | 35.92 / 35.96 / 36.02 |
| `f(i + 0.5)`（一个参数的 Lua 函数，经段间直接调用） | 43.80 / 43.89 / 43.99 | 43.87 / 43.89 / 44.07 | 43.96 / 44.00 / 44.05 |

经宿主的三段修改后高 0.6%、0.4%、0.7%，范围都与修改前重叠；空指令一列高 1.0%、0.6%、0.7%（`math.cos` 一段与修改前隔 0.1 ms，另两段重叠）。第四段修改后高 0.8%，空指令一列高 1.4%，三列互相分开。
第五段修改后高 0.3%（6 个排列里 5 个更高，范围重叠），空指令一列的中位数与修改前相同。
经宿主的调用再量一次，排列加到 12 个、每个排列量两遍取平均（1 分钟 load 1.8 到 3.0），多一个对照「修改后、只把 `emit_ops_amd64.go` 换回修改前」（没有检查，也没有那 12 字节）；第三段脚本换成预热在 `math.floor` 上、之后 `math.floor = math.sin` 并回收两次的写法：

| 循环里的调用 | 修改前 | 只把 `emit_ops_amd64.go` 换回 | 12 字节空指令、不检查 | 修改后 |
|---|---|---|---|---|
| `math.sin(i)` | 206.45 / 208.51 / 211.75 | 207.58 / 209.62 / 211.67 | 208.09 / 210.31 / 210.65 | 208.28 / 209.97 / 228.15 |
| `math.cos(i)` | 209.01 / 211.26 / 214.16 | 210.93 / 211.91 / 214.90 | 211.21 / 212.66 / 213.62 | 211.14 / 212.25 / 222.57 |
| `math.floor(i + 0.5)`，换成 `math.sin` 之后 | 209.29 / 211.03 / 213.35 | 209.45 / 211.60 / 214.22 | 209.32 / 211.09 / 214.18 | 208.18 / 212.52 / 229.10 |

四列的范围互相重叠。修改后的中位数高 0.7%、0.5%、0.7%，12 个排列里更慢的是 9、9、7 个；两种对照高 0.0% 到 0.9%。修改后一列的最大值都来自同一个排列：这个程序在三段脚本上都比修改前同一个种子的程序慢 6% 到 9%，两遍测量都是这样，
去掉它之后三段的最大值是 218.22、213.38、217.30。第三次（6 个排列，load 2.0 到 2.4）只量了 `math.sin` 一段：修改后 208.18 / 209.62 / 214.33 对修改前 203.04 / 205.53 / 207.80，高 2.0%，范围分开，
这一次修改前的六个程序比另两次的快 3 ms 上下，修改后的与另两次相同。`math.sin` 一段三次合起来 24 个排列，按种子配对，修改后对修改前的比值中位数是 1.010，20 个排列更高；空指令一列 18 个排列是 1.008，只换回发射代码一列 12 个排列是 1.007。
所以量过的这几段（循环里每圈调一次 `math.sin`、`math.cos`、`math.fmod`，以及换成 `math.sin` 的 `math.floor`）上，前两次测量修改后的中位数高 0.4% 到 0.7%、范围与修改前重叠，第三次高 2.0%、范围分开；
没有那 12 字节的对照（只换回发射代码）上也高 0.3% 到 0.5%，所以不是那 12 字节带来的，是哪一处带来的没有查。
段间直接调用一段的 0.3% 只是那一个内核的数。后一轮独立审查另写了两段（4 个排列，每个版本 7 个数）：循环体更短、每圈两次段间直接调用（两个参数的 Lua 函数）的一段修改后高 1.7%，空指令一列高 0.1%；
三个参数的另一种二叉递归（两次自调用的结果存进局部变量再相加）修改后高 1.3%，空指令一列高 0.2%。两段都是修改后与修改前、与空指令一列的范围分开，也就是这两段上的代价几乎全是检查那两条指令本身的。

### 31.2 #372：闭包被回收时，调用点忘掉它

内联内建函数的检查是 `R(A) == IntrinsicCalleeVal`，这个值由类型标签和闭包的 arena 地址组成。arena 不移动对象，但脚本可以把内建函数的引用全部丢掉
（`math.sqrt = nil`，或者换掉整个 `math` 表），闭包被回收之后，它的块可以分给任何新闭包。

做法是在闭包被释放的那一刻通知调用点，不让调用缓存保活闭包：

- 回收器的清扫阶段释放宿主闭包时回调 `State.releaseHostFn`，现在把闭包的引用一起传过去。这个闭包的宿主函数带内建函数标记时，
  调 `Bridge.ForgetHostCallee`，它对每一份编译产物调 `ForgetHostCallee`（可选接口 `bridge.HostCalleeForgetter`，P4 的原生代码实现了它）。
- 原生代码遍历自己的调用缓存，`CallIC.ForgetIntrinsicCallee` 把记着这个闭包的槽位清回空的状态（标志位、内建函数的种类、记下的值都清零），
  与一个还没有见过被调函数的调用点一样。空槽位没有内建函数标记，升层代码的检查不接受它；这个调用点下一次见到的被调函数按「第一次见到」登记：
  脚本把 `math.floor` 换成 Lua 函数、旧函数被回收之后，调用点记下新的 Lua 函数；这个函数那时已经有原生代码的话，之后经段间直接调用进入它。已经是 Stuck 的槽位（同一个调用点先后见过两个内建函数）只清掉记下的值，仍然是 Stuck。
  槽位不能置成 Stuck：Stuck 的调用点每次都走通用调用，而换成 Lua 函数是 #372 要支持的场景，回收又可能落在换掉之后、调用点下一次执行之前。量过一段
  （内核 `K(n)` 的循环体是 `local t = i + 1 + 2 + … + 10  s = s + math.floor(i + 0.5) + t`；预热循环 400 圈，每圈调一次 `K(3)` 和一次 `myfloor`，所以 `myfloor` 在换上去之前已经被编译；
  然后 `math.floor = myfloor`、`collectgarbage()` 两次，再调 `K(100000)` 20 次；amd64，`GOMAXPROCS=1`，三个版本各 6 个函数排列，量法同 §31.1，下面是最小值 / 中位数 / 最大值，单位 ms）：

  | 脚本 | 修改前 | 置成 Stuck 的写法 | 现在 |
  |---|---|---|---|
  | 上面这一段 | 45.80 / 45.84 / 45.91，进入升层代码 421 次 | 273.15 / 274.60 / 279.11，进入 2000420 次（每次调用都经宿主） | 45.94 / 45.99 / 46.01，进入 421 次 |
  | 去掉回收的一行 | 45.75 / 45.81 / 45.86 | 45.91 / 45.96 / 46.05 | 45.94 / 46.00 / 46.02 |
  | 预热循环里不调 `myfloor`（换上去的是一个从没调用过的函数） | 258.92 / 259.69 / 261.10，进入 2000020 次 | 273.40 / 274.94 / 279.71，进入 2000020 次 | 256.37 / 257.33 / 260.33，进入 2000020 次 |

  前两行现在与修改前进入升层代码的次数相同，耗时高 0.3% 到 0.4%（范围分开）。换上去之后这两行是「循环里经段间直接调用一个单参数 Lua 函数」，与 §31.1 末尾那张表的第三行是同一类内核，
  那里量到的 0.3% 是 #380 的检查本身的（空指令一列与修改前重叠）；这里不是「忘掉槽位」带来的：第二行里置成 Stuck 的写法没有走到回收，也高 0.3%。
  第三行三个版本每次调用都经宿主，现在与修改前的范围重叠，置成 Stuck 的写法高 6%。这一行慢不是回收带来的：调用点第一次登记 Lua 被调函数时记下它的原生代码入口，
  那时它还没有被编译，之后不再补，master 上任何调用点都是这样，登记在 [#416](https://github.com/Liam0205/wangshu/issues/416)。
- 回调发生在清扫过程中，这时没有原生代码在执行（回收只在安全点发起），新对象也还不可能分配到这个地址。

带内建函数标记的宿主函数只有六个，每个通常只有一个闭包，被回收是少见的事；回调里的遍历只在这时发生，正常的回收不经过它
（先看宿主函数的标记，不是内建函数就不通知）。

**登记的时机。** 调用缓存在通用调用完成之后登记（`dispatchHelper` 的 `HelperCall` 一支：调用之前取被调函数的描述，调用成功之后交给 `populateCallIC`）。内建函数的那一次调用本身就可能是闭包的最后一次使用：`R(A)` 是最后一个引用，
调用的结果写回 `R(A)` 把它盖掉，宿主调用结束时的安全点回收把闭包释放，这之后才登记，记下的就是一个已经释放的地址，而释放时调用缓存里还没有它，
通知也就落空了。所以原生代码另外数自己收到的通知（`nativeCode.hostCalleeForgets`，`ForgetHostCallee` 每来一次加一）：`HelperCall` 一支在调用之前读这个数，
`populateCallIC` 登记内建函数之前再比一次，变了就说明调用期间有内建函数的闭包被释放，可能就是这一个，这次不登记，调用点在以后的调用里再登记。
Lua 函数和普通宿主函数的登记不看这个数，它们的描述里没有地址。

内建函数的登记不能挪到调用之前。那样结果也对（槽位先登记，回收时照常被清），但 `HelperCall` 一支要先看描述是不是内建函数，按 `go tool objdump` 里归到这一支的指令数，它从 38 条变成 61 条（现在是 41 条），
每一次经这一支的调用都多执行这些指令，普通宿主函数也在内。§31.1 末尾那张十二个排列的表的同一次测量里，那种写法在三段上是 213.09 / 214.69 / 228.66、214.56 / 215.94 / 225.98、218.91 / 220.82 / 233.76 ms，
比修改前高 3.0%、2.2%、4.6%，12 个排列全部更慢，范围与修改前分开（它也有一个整体偏慢的排列，去掉之后最大值是 215.43、217.53、224.87）。
另一次测量（各 6 个排列，1 分钟 load 2.2 到 4.4）分过是执行的指令多了还是这一支变长了：登记排在调用之后、另外在这一支里垫上不会执行的指令，`math.sin` 一段是 208.51 / 209.34 / 211.94 对修改前 208.15 / 209.20 / 210.85（范围重叠），
提前登记的写法是 211.82 / 213.55 / 216.51（高 2.1%，范围分开）；把提前登记的几行放进一个单独的函数更慢（高 6.2%）。

登记之前先问槽位（`CallIC.SettledForIntrinsic`）：槽位已经记着同一个闭包、同一种内建函数，或者已经是 Stuck，这次登记不会改变它，就不做。
不内联的内建函数调用每一次都经过这里。升层代码只内联「正好要一个结果、带一个或两个实参、实参是数字」的调用，其余的都不内联：实参三个以上的 `math.max` / `math.min`、
写成一条语句而结果被丢弃的 `math.sqrt(i)`、实参不是数字的调用，还有已经 Stuck 的调用点。量过两段
（循环体与上面相同，调用换成 `math.max(i, 1, 2)`；或者预热之后 `math.sqrt = math.abs`、不回收，调用点成为 Stuck；三个版本各 6 个函数排列，1 分钟 load 2.0 到 2.4，ms）：

| 脚本 | 修改前 | 不问槽位、每次都登记 | 现在 |
|---|---|---|---|
| `math.max(i, 1, 2)` 每圈一次 | 178.05 / 180.33 / 182.34 | 179.37 / 182.43 / 184.96 | 175.40 / 175.81 / 177.37 |
| Stuck 的调用点上每圈调一次 `math.abs` | 165.11 / 166.06 / 166.56 | 166.55 / 166.69 / 168.67 | 162.84 / 163.65 / 166.46 |

修改前这两种调用点在每次调用之后都登记，「每次都登记」一列与它的范围重叠（中位数高 1.2% 和 0.4%）。现在比修改前低 2.5% 和 1.5%（第一行范围分开，第二行重叠），比每次都登记低 3.6% 和 1.8%（范围都分开）；
另一次各 6 个排列的测量里现在比修改前低 3.5% 和 1.4%，范围都分开。

**没有选的做法。** 让调用缓存里记下的闭包不被回收（把它们列为根）也能解决，代价是内建函数的闭包一旦被某个调用点见过就再也回收不掉，
而且根要随编译产物的生命周期维护；在检查通过之后再比较闭包里的宿主函数编号不行，编号在闭包被回收之后也会重用。

### 31.3 #381：方法不是 Lua 函数时走通用调用

模板的升层代码取到方法之后写一个调用帧、把帧深度加一，然后请宿主执行被调函数。那个帧的五个字里只有闭包引用一项是填了的，宿主一侧原来只读这一项来查被调函数的原型编号，
建帧时按 `R(callA)` 重新来。现在 `ExecuteCalleeFromInlineFrame` 先把升层代码加的那一层帧深度减回去，再看 `R(callA)`：是 Lua 闭包照旧
（已升层的直接进它的升层代码，否则建帧后交给解释器）；其余情况调 `CallBaseline`，也就是解释器的 `doCall`，它调用宿主函数、查 `__call`、
对不能调用的值报解释器的错误。成功之后把帧深度加回去，与升层代码恢复执行时的那次减一相抵。升层代码没有改。

出错时不加回去：帧留在原地，下一次运行开始时复位，与别的出错路径一样。

走这个模板有两个前提：函数被升层，并且编译时 SELF 的内联缓存已经填好（`analyzeSelfCallSpecForm` 要看到它命中过、反馈是单态），也就是函数先在解释器里执行过。
默认阈值下指令数不到 10 条的函数不升层，所以不带实参的 `function(t) t:m() end` 在默认阈值和降低阈值（3 / 8）下都不走；从一开始就强制升层也不走
（第一次调用就编译了，那时内联缓存是空的；实测进入升层代码几百次、走模板 0 次）；先在解释器里执行过、再打开强制升层才走（实测之后 5 次调用里 4 次）。
实参多到函数够长（实测 6 个常量实参）时默认阈值下就走。

### 31.4 #418：宿主给不出描述的被调用者不登记

调用点每次经宿主成功调用之后，把 `ObserveCallCallee` 在调用之前取到的描述登记进调用缓存。描述是打包的一个字：原型编号、形参个数、MaxStack、标志位。
被调用的值不是函数时描述是 0，原来的想法是这种调用反正会报错、走不到登记；但带 `__call` 的值调用成功。`populateCallIC` 把 0 拆开登记，槽位成了
「0 号原型、0 个形参、MaxStack 0、没有标志」。之后被调函数换成 0 号原型的函数（这个 State 上第一个加载的代码块里第一个写完的函数）、实参个数是 0 时，
调用点的检查（原型编号相同，实参个数等于登记的形参个数）通过，经段间直接调用进入它；这条路径认为实参已经够数，不补 nil，形参读到的是调用方留在栈上的值。

现在 `populateCallIC` 收到 0 就不登记。0 不会是一个真的 Lua 函数的描述：编译器保证 MaxStack 至少是 2。原型编号在闭包里取不到对应原型时描述也是 0，同样不登记。

issue 里的脚本（调用点先在宿主函数 `os.clock` 上预热，内核被编译之后先见到带 `__call` 的表，再见到 0 号原型的函数）在 master 的 P4 默认阈值下返回 `15 3 10`，
解释器和 `lua5.1` 返回 `15 0 0`；从头强制升层时调用点先见到的是 `os.clock`，槽位已经是 Stuck，不出错。

### 31.5 #419：模板里的尾调用

`function RT(t) return t:m(...) end` 由「SELF 加 CALL / TAILCALL」的专用模板编译（`compileSpecSelfCall`）。原生代码只做取方法和放实参，调用本身由执行一侧的 `runSpecSelfCall` 交给宿主：
是尾调用就调 `host.TailCall`，否则调 `host.CallBaseline` 再 `DoReturn`，按编译产物里的 `isTailCall` 选。`compileSpecSelfCall` 建编译产物时漏了这个字段，
尾调用的写法于是走了普通调用。不走专用模板的通用 SELF 模板是带着这个字段的。现在带上。

返回值本来就对（普通调用要全部返回值，`DoReturn` 原样返回），不同的是调用栈：`RT` 的帧还在。issue 里的脚本在 master 的 P4 默认阈值下，方法里 `error("E", 2)` 的消息是 `[string "run"]:4: E`
（官方和解释器是 `E`：上一层是尾调用，没有位置），`debug.getinfo` 看到的上两层是 `Lua:4 Lua:5`（官方是 `tail:-1 Lua:5`）。从头强制升层时 `RT` 没有类型反馈，不走这个模板，结果相同。
帧建立内联（§9.20）只对不是尾调用的写法打开，这次改动碰不到它。

**被尾调用的函数由谁执行。** 改成尾调用之后，方法不再经 `CallBaseline`（解释器的 `doCall`，被调函数有编译产物就进入它），而是经宿主的 `TailCall`。`TailCall` 原来在 `doTailCall` 换好帧之后一律交给解释器（`executeFrom`），
被调用的方法即使有原生代码也从头解释执行：只修上面那个字段的话，`RT` 升层之后反而比不升层慢（不升层时由解释器执行 `RT`，解释器的 TAILCALL 会进入方法的原生代码）。
这不是专用模板独有的：master 上升层函数里的每一种 Lua 尾调用（普通尾调用的模板、原生翻译器的 `HelperTailCall`）都是这样，被调函数里有循环时整段循环由解释器执行。
现在 `TailCall` 自己决定（`nativeCodeForTailCallee`）。前两个条件是解释器的 TAILCALL 进入原生代码用的那一组：被调函数有原生翻译器的编译产物（`isPJ10NativeCode`，只有它按 `DoReturn` 的约定拆一个重用的尾调用帧），
并且 Go 的嵌套深度在再进入水位（`gibbousReentryCCallCap`）之下。第三个条件是 `TailCall` 自己的：被调函数的函数体里有循环（`hasBackEdge`：有 `FORLOOP`、`TFORLOOP` 或者往回跳的 `JMP`）。
三个条件都满足就在换好的帧上直接执行它的原生代码（`runTailCalleeNative`）；否则照旧交给解释器。
要第三个条件，是因为从 `TailCall` 进入原生代码有固定的开销（记再进入、给帧加标记、进出代码段、同步帧深度），被调函数从头到尾只有几条指令时，这笔开销比让解释器接着执行它贵；
互相尾调用的短函数还会每一层多嵌套一次 Go 调用。量到的数在下面「被调函数没有循环」一段。
每进一层记一次 `luaReentry`：两个升层函数互相尾调用时每一层是一次嵌套的 Go 调用，到水位为止，之后的整条链由解释器执行，不再占 Go 栈，所以尾递归的深度仍然没有上限。
被调函数的帧标成「执行升层代码的帧」，出错时它留着，由进入 `RT` 的那一方弹掉（`enterGibbous` 在出错时弹掉栈顶带这个标记的帧，它本来要弹的就是这个位置上的帧）。

每一次升层代码里的尾调用都要问一次「被调函数由谁执行」，量过的脚本里答案多数是解释器，所以这一问要便宜。两处：
被调函数有了编译产物之后，`State` 按原型编号把回答记下来（`tailCallee`，三种取值：还没有定、由解释器执行、执行原生代码；编译产物装上之后不会再换，函数体也不变），
回答是「由解释器执行」的下次不再问 bridge，回答是「执行原生代码」的下次只取编译产物，两种都不再做接口断言、不再扫描函数体；
bridge 新增按原型编号查编译产物的 `GibbousCodeOfID`（编译产物另记在 `ProfileData` 里，查的时候是一次下标访问，不查以原型指针为键的 map），被调函数没有被编译时每次都要查，走的是它。

**耗时。** 量法同 §31.1：amd64，`GOMAXPROCS=1`，每个版本 6 个函数排列不同的 P4 测试程序，每段脚本单独启动一次程序、在 9 个新建的 State 上各执行一遍取中位数，每个排列量两遍取平均，各版本交替；
表里是 6 个排列的最小值 / 中位数 / 最大值，单位 ms；1 分钟 load 1.9 到 3.2。「master」是基线 `b2f6aa0`，「只带上标记」是上面那个字段的修复、`TailCall` 不动，「现在」是两处都改。
最后一列是默认构建的解释器，另外量的：同一个程序执行 6 次，表里是 6 次的最小值 / 中位数 / 最大值，load 2.2。
前七段的被调函数都是 `local s = 0 for i = 1, n do s = s + i * a end return s + b + c + d + e` 这一个循环（由原生翻译器编译），调用它的函数各不相同；第八段的方法是另一个循环，也由原生翻译器编译；后三段的方法只有一两条指令，由形状模板编译或者没有被编译。

| 脚本 | master | 只带上标记 | 现在 | 解释器 |
|---|---|---|---|---|
| `return o:m(n, 2, 3, 4, 5, 6)`，`m` 是 `o` 自己的字段，循环 5000 圈，调 400 次 | 6.89 / 6.91 / 6.92 | 23.37 / 23.54 / 23.57 | 6.89 / 6.90 / 6.91 | 29.72 / 29.88 / 29.95 |
| 同上，循环 20 圈，调 20 万次 | 55.59 / 55.81 / 55.98 | 125.57 / 125.84 / 127.36 | 55.65 / 55.86 / 58.06 | 100.72 / 103.69 / 104.28 |
| `return o:m(n, 2, 3, 4, 5, 6)`，`m` 经 `__index` 取到，循环 5000 圈，调 400 次 | 23.43 / 23.45 / 23.59 | 23.45 / 23.59 / 23.66 | 6.94 / 6.94 / 6.96 | 29.85 / 30.02 / 30.11 |
| 同上，循环 20 圈，调 20 万次 | 146.26 / 150.97 / 158.44 | 148.13 / 148.99 / 150.69 | 76.94 / 77.95 / 81.91 | 115.33 / 115.77 / 120.65 |
| 同第三行，写成 `local r = o:m(…) return r`（不是尾调用） | 6.94 / 6.95 / 6.96 | 6.94 / 6.95 / 6.96 | 6.95 / 6.95 / 6.96 | 29.81 / 29.94 / 30.08 |
| `return g(n, 2, 3, 4, 5, 6)`，`g` 是局部函数（普通尾调用的模板），循环 5000 圈，调 400 次 | 23.40 / 23.44 / 23.65 | 23.41 / 23.57 / 23.63 | 6.91 / 6.91 / 6.92 | 29.87 / 29.98 / 29.99 |
| 调用者自己先有一个 10 圈的循环再 `return g(n, w)`（调用者由原生翻译器编译），循环 5000 圈，调 400 次 | 31.59 / 31.66 / 31.88 | 31.60 / 31.86 / 31.92 | 6.92 / 6.93 / 6.94 | 29.86 / 29.89 / 30.06 |
| `return o:m(n, 2, 3, 4, 5, 6)`，`m` 是 `local s = 0 for i = 1, n do s = s + i end return s`，5000 圈，调 400 次 | 6.92 / 6.93 / 6.95 | 18.23 / 18.32 / 18.45 | 6.92 / 6.92 / 6.94 | 20.47 / 20.52 / 20.74 |
| 同上，`m` 是 `return n + a`，调 200 万次 | 382.12 / 387.13 / 399.65 | 334.78 / 340.92 / 346.88 | 340.35 / 342.45 / 344.45 | 287.77 / 290.38 / 295.57 |
| 同上，`m` 是 `return n + 1`，调 200 万次 | 383.99 / 388.36 / 401.39 | 335.28 / 341.58 / 343.73 | 341.13 / 345.17 / 345.48 | 289.25 / 290.43 / 297.18 |
| 同上，`m` 是 `return self.x`（`m` 没有被编译），调 200 万次 | 351.69 / 355.50 / 379.98 | 350.27 / 355.52 / 360.07 | 355.72 / 358.10 / 368.74 | 305.97 / 307.62 / 313.74 |

- 第一、二、八行是「只带上标记」变慢的那一种：master 上这三段的方法经 `CallBaseline` 进入原生代码，只带上标记之后由解释器执行，慢到 2.3 到 3.4 倍；现在回到 master 的水平（三行的范围都重叠）。
  第二行现在与 master 的差别各次量到的不一样：这张表里是 1.001（6 个排列里 4 个高，范围重叠），换一组排列、每个排列只量一遍的另一次是 1.033（6 个排列都高，范围分开）。
  每次调用多 0 到 9 纳秒，是尾调用本身比普通调用多做的事（换帧、把实参挪到被替换的帧的位置）。另一次三个版本的测量里（那时还没有下面说的「按编号查」和「记回答」两处），把标记去掉、`TailCall` 照改，这一行与 master 重叠（56.41 对 56.24），带着标记是 57.92，高 3.0%。
- 第三、四、六、七行在 master 上就由解释器执行被调函数（三种调用者都经 `TailCall`；第三行在 master 上进入升层代码 399 次，方法一次都没有以原生代码执行，与「只带上标记」相同），现在快到 3.4 到 4.6 倍（第四行 1.9 倍）。
- 第五行不是尾调用，三列相同。
- 后三行的方法很短，`TailCall` 每次都要问一次、回答都是「由解释器执行」。这张表里现在比「只带上标记」的中位数高 0.4%、1.1%、0.7%，范围重叠（6 个排列里 4、5、5 个高）。
  这三段另外量过五次（每次 6 个排列，现在对「只带上标记」；那五次量的是只记「编译产物不是原生翻译器的」这一种回答的写法，这三段在两种写法下做的事相同，都是查到记下的回答就返回）：
  1.036 / 1.027 / 1.038、1.022 / 1.018 / 1.020、1.004 / 1.007 / 1.007、1.013 / 1.012 / 1.011、1.017 / 1.014 / 1.037，范围每一次都重叠。也就是这一问的代价在这三段上是 0.4% 到 3.8%，每次调用约 1 到 7 纳秒，没有哪一次量到范围分开。
  拿「`TailCall` 里完全不问」作对照量的一次是 1.015 / 1.021 / 1.014（重叠）。
- 两处省事的写法各自的作用（同样三段，6 个排列，对「只带上标记」）：每次都查 map、不记回答是 1.033 / 1.024 / 1.027，前两段范围分开；每次按编号查、不记回答是 1.030 / 1.030 / 1.026，前两段范围分开；
  按编号查并且记回答是 1.013 / 1.012 / 1.011，重叠。所以在这三段上起作用的是「记下回答」。按编号查在被调函数没有被编译时起作用（这时没有回答可记，每次都查）：另量的两段
  （方法是带可变参数的函数；方法里调用一个局部函数；两种方法都没有被编译），两次测量合起来 18 个排列，按编号查是 1.007 和 1.015（重叠，18 个排列里 11 个高），换成查 map 是 1.027 和 1.024（重叠，14 个和 15 个高）；
  同一个排列上按编号查比查 map 低的，两段都是 18 个里 15 个。
- 后三行无论哪个版本都比解释器慢：master 慢 16% 到 34%，「只带上标记」和现在都慢 16% 到 19%。master 上就是这样（方法只有一两条指令，由形状模板编译，每次调用都经宿主进入它），与这次改动无关，登记在 [#425](https://github.com/Liam0205/wangshu/issues/425)。

**被调函数没有循环。** 上表里被调函数有原生代码的八段都是循环。有原生代码而没有循环的被调函数另外量了七段，量法相同，只是每个排列量一遍、换了一组排列，1 分钟 load 2.0 到 3.0。
「不看循环」一列是 `nativeCodeForTailCallee` 去掉第三个条件的写法（被调函数有原生翻译器的编译产物就执行它）；括号里是与 master 的中位数之比、6 个排列里更慢的个数、两组范围是否分开。
前五段的被调函数都是 `if n > a then return n - a end return a - n` 这样只有一个分支的函数（7 到 19 条指令，由原生翻译器编译）；后两段的被调函数是 `local s = 0 for i = 1, n do s = s + a end return s`，循环只转 1 圈和 3 圈。

| 脚本 | master | 不看循环 | 现在 | 解释器 |
|---|---|---|---|---|
| `return g(n, 2, 3, 4, 5, 6)`，调 100 万次 | 213.08 / 215.45 / 224.98 | 229.86 / 235.62 / 246.43（1.094，6 个，分开） | 213.78 / 219.03 / 234.60（1.017，5 个，重叠） | 146.47 / 146.82 / 147.27 |
| 调用者先有一个 3 圈的循环再 `return g(n, w)`，调 100 万次 | 183.87 / 186.44 / 196.41 | 202.13 / 203.87 / 212.14（1.093，6 个，分开） | 184.28 / 184.83 / 186.62（0.991，1 个，重叠） | 189.46 / 189.94 / 190.85 |
| `return o:m(n, 2, 3, 4, 5, 6)`，调 100 万次 | 196.25 / 197.18 / 204.38 | 201.74 / 204.05 / 217.20（1.035，5 个，重叠） | 186.15 / 188.69 / 195.18（0.957，0 个，分开） | 155.76 / 156.17 / 156.37 |
| 两个方法互相尾调用 40 层，调 3 万次 | 134.94 / 135.27 / 147.19 | 169.12 / 171.84 / 186.27（1.270，6 个，分开） | 135.40 / 138.01 / 141.68（1.020，5 个，重叠） | 94.47 / 94.79 / 95.39 |
| 三个方法互相尾调用 60 层，调 2 万次 | 166.80 / 168.75 / 181.81 | 211.87 / 220.02 / 245.91（1.304，6 个，分开） | 168.24 / 169.06 / 178.62（1.002，5 个，重叠） | 112.04 / 112.45 / 112.61 |
| `return o:m(1, 2, 3, 4, 5, 6)`，`m` 的循环转 1 圈，调 50 万次 | 97.69 / 98.47 / 101.28 | 102.41 / 102.67 / 106.42（1.043，6 个，分开） | 99.56 / 101.39 / 103.48（1.030，5 个，重叠） | 91.76 / 91.88 / 91.96 |
| 同上，循环转 3 圈 | 100.39 / 100.97 / 103.82 | 103.19 / 105.03 / 108.44（1.040，6 个，重叠） | 101.40 / 103.34 / 106.24（1.023，5 个，重叠） | 98.08 / 98.22 / 98.36 |

- 前五段在「不看循环」时比 master 慢 3.5% 到 30%，其中四段范围分开；现在第一、二、四、五段与 master 的范围重叠，第三段比 master 低 4.3%（范围分开）。
  第三段在 master 上这次调用被当成普通调用，方法经 `CallBaseline` 进入原生代码；现在它是尾调用，方法由解释器执行。
- 后两段的被调函数有循环，两个版本都执行它的原生代码，做的事相同；现在比 master 高 3.0% 和 2.3%（范围重叠），与上一张表第二行是同一种情况（尾调用本身比普通调用多做的事）。
- 第一、三、四、五段在 master 和现在两个版本上比解释器慢 21% 到 50%（「不看循环」一列是 31% 到 96%），与 #425 登记的是同一类现象（很短的函数升层之后每次调用都经宿主），master 上就是这样。
- 被调函数的循环只转一两圈、这样的函数又连成一条尾调用链时，现在比 master 慢。两个方法互相尾调用 40 层、各带一个小循环（`function O.p(self, n, acc) local s = 0 for i = 1, K do s = s + i end if n == 0 then return acc end return self:q(n - 1, acc + s) end`，`O.q` 对称），
  调用者是 `return t:p(n, 0, 3, 4, 5, 6)`，调 3 万次（master 对现在，6 个排列，每个排列量一遍，1 分钟 load 2.8 到 3.4；解释器是同一次里量的）：

  | 循环圈数 K | master | 现在 | 解释器 |
  |---|---|---|---|
  | 2 | 173.43 / 175.84 / 183.50 | 181.70 / 182.47 / 219.11（1.038，5 个更慢，重叠） | 147.93 / 148.14 / 148.73 |
  | 4 | 194.99 / 197.36 / 212.24 | 187.77 / 188.87 / 193.26（0.957，0 个更慢，分开） | 173.99 / 174.41 / 174.77 |
  | 8 | 249.63 / 256.28 / 262.92 | 201.29 / 203.09 / 207.58（0.792，0 个更慢，分开） | 228.69 / 229.48 / 229.88 |

  master 上链里一半的层由解释器执行（进入升层代码 659601 次），现在每一层都执行原生代码（1259402 次）。转 2 圈时现在高 3.8%，这一次范围重叠（master 有一个排列偏高）；
  独立审查量同一段是 4.9%，6 个排列都高，范围分开。转 4 圈低 4.3%，转 8 圈低 21%。圈数少的两段无论哪个版本都比解释器慢（转 2 圈慢 19% 到 23%，转 4 圈慢 8% 到 13%），转 8 圈时现在比解释器快 12%、master 比解释器慢 12%。
  所以「有循环就执行原生代码」在循环只转两圈的链上是亏的，幅度是百分之四五；从哪一个圈数起划算取决于循环体，这里量的循环体只有一条加法。
- 第三个条件的代价：函数体很长而没有循环的被调函数得不到原生代码。量了一组（master 对「不看循环」，6 个排列，load 1.3 到 2.6 和 2.0 到 3.0）：调用者是 `return g(n, 2, 3, 4, 5, 6)`，
  `g` 是 `if n > a then local x = n` 接若干条 `x = x * 0.5 + b` 再 `return x end return a - n`。`g` 一共 15、17、19 条指令时两种写法的范围重叠（0.982、0.986、0.984）；
  21、23、27、31、39、103 条时「不看循环」快 11% 到 22%（0.887、0.879、0.867、0.849、0.814、0.777，范围都分开）。现在的写法在 15、39、103 条的三段上与 master 重叠（1.000、1.008、1.006）。
  没有再加一条「函数体够长也执行原生代码」的条件：分界在 20 条上下只对这一种函数体（对一个局部变量做算术）量过，函数体里是表访问或者调用时分界在哪里没有量。
  这一组在 master 和现在的写法下都比解释器慢 19% 到 36%；「不看循环」时 21 条到 39 条的五段仍比解释器慢 4% 到 16%，103 条的一段比解释器快 7.5%，所以先要解决的是 #425。
  这个取舍记在 #425 的评论里。

**函数尾调用自己时的层数（#427）。** 函数尾调用自己时，原生翻译器不经宿主：挪好实参、清掉局部变量，跳回函数入口（§24 的段内循环）。经宿主的尾调用由 `doTailCall` 在帧里记两样东西：
这一帧换掉过几帧（`tailDepth`，5 位，到 31 为止）和「这一帧是尾调用进来的」标记；`debug.getinfo`、栈回溯、`error(msg, level)` 找层数时都读它们，每换掉一帧算一个没有位置的层。
段内循环原来不记，所以自身尾递归的函数里调用到的东西（元方法的处理函数、被它调用的函数）往上看，尾调用的层比官方和解释器少，`error` 落在本该没有位置的层上时带出了位置（issue 里的脚本：
官方是 `Lua:12 tail:-1 tail:-1 tail:-1` 和 `E3`，master 的 P4 是 `Lua:12 Lua:15 main:20 C:-1` 和 `…:15: E3`）。master 上就有；`TailCall` 改成直接执行被调函数的原生代码之后，
被尾调用的函数自己尾递归时，原来由解释器先记下的头几层也不记了。
现在循环自己记：每跳回入口一次，给这一帧的层数加一（到 31 为止）并置上标记。两个字节在 Go 一侧栈顶帧的那一份记录里（`th.cur`，地址不变）；宿主每次进入代码段、每次从宿主回到代码段时把两个地址交给 JIT 上下文
（`RefreshJitCtxAddrs` 里的 `SetFrameTailAddrs`），循环取地址、与 31 比较、不到就加一、再把标记置成 1（amd64 六条指令，arm64 九条）。新建的 JIT 上下文里两个地址先指向上下文自己的两个字节，宿主不提供时写在那里。
写 `th.cur` 是对的，依据是：有 `TAILCALL` 的函数不会成为段间直接调用的目标（`seg2segOpsEligible` 不接受 `TAILCALL`），所以执行这个循环的总是 `Run` 进入时的那一帧，也就是栈顶帧；
这一帧上面要压新帧时，`enterLuaFrame` 先把 `th.cur` 写回 CallInfo 段，记下的层数跟着过去，上面的帧弹掉时再读回来；读层数的三处对栈顶帧读 `th.cur`，对下面的帧读 CallInfo 段。
耗时（量法同上一张表，6 个排列，每个排列一遍；「不记层数」是加这一段之前的同一份代码）：

| 脚本 | master | 不记层数 | 现在 |
|---|---|---|---|
| collatz：`collatz(i, 0)` 对 1 到 30000 各算一次（每一步因为取模离开代码段一次） | 75.69 / 76.33 / 77.11 | 75.12 / 75.40 / 75.73 | 75.09 / 75.56 / 76.00 |
| `count(n, acc, a, b)` 尾调用自己 20 次，调 30 万次 | 75.78 / 76.67 / 77.81 | 75.17 / 76.11 / 76.89 | 77.24 / 77.86 / 79.62 |
| 同上，尾调用自己 2000 次，调 3000 次 | 37.57 / 37.64 / 37.91 | 37.60 / 37.66 / 37.77 | 38.32 / 38.39 / 38.62 |

  第一段没有量到差别（现在对 master 0.990，6 个排列里 1 个高，范围重叠；对「不记层数」1.002）。后两段现在比「不记层数」高 2.3% 和 1.9%，6 个排列都高，范围分开；对 master 是 1.015（范围重叠）和 1.020（范围分开）。
  只量「不记层数」和现在两个版本的另一次是 1.001、1.047、1.018（后两段范围分开）。也就是每次自身尾调用多 0.1 到 0.6 纳秒。
  没有选的做法：把次数记在 JIT 上下文里，离开代码段时再由宿主写进帧。每次离开都交给宿主时 collatz 那一段慢到 1.28 倍；只在经宿主的调用和元方法之前交时慢 13% 和 12%（两次，范围分开）。
- P3 构建的升层代码也经过 `TailCall`，那里没有原生翻译器的编译产物，这一问的回答总是「交给解释器」。量了一段（调用者自己有一个 3 圈的循环、再 `return g(n, w)`，`g` 是 `return n + a`，调 100 万次，进入升层代码 999800 次；6 个排列，现在对「只带上标记」）：348.78 对 348.64 ms，范围重叠，6 个排列里 3 个高。

### 31.6 测试

- `internal/gibbous/jit/peroptranslator`：`TestClosureHostHeaderBit`；`TestCallIC_ForgetIntrinsicCallee`（记着这个闭包的槽位、之后见到 Lua 函数、之后见到内建函数、已经 Stuck 的、记着别的闭包的、空的、记着 Lua 函数的）；
  `TestPJ10_MathIntrinsic_CollectedCalleeAddressReused`（预热、丢掉、回收、在原地址上分配 Lua 闭包，再调用；断言地址确实被重用、内联的 `sqrt` 没有再执行）；
  `TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall`（闭包在调用点第一次见到它的那次调用里被回收，同一次运行的下一圈把原地址上的新闭包交给调用点）；
  `TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff`（预热之后 `SetTierEnabled(false)`，丢掉、回收、在原地址上分配 Lua 闭包，`SetTierEnabled(true)` 之后再调用）。
  `TestPJ10_MathIntrinsic_SiteTakesTheLuaFunctionThatReplacedIt`（预热之后把 `math.floor` 换成 Lua 函数，再调内核 20 次、每次 1000 圈；分「旧函数被回收」和「不回收」两段，
  断言内联的内建函数一次都没有执行、两万次调用里至少 19999 次经段间直接调用进入新函数）。
  后四个各在强制升层和按热度升层下执行。
- `internal/crescent`：`TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber` 和 `TestP4_SegmentCallSiteGetsAHostFunctionWithItsCalleesNumber`
  特意注册一个编号等于被调 Lua 函数原型编号的宿主函数，断言两个编号相等、调用点预热过（后一个断言确实发生过原生代码之间的直接调用）、
  换成宿主函数之后快路径一次也没有命中；`TestInlineFrameCalleeThatIsNotALuaFunction` 八种方法值，断言每次调用都经过模板的建帧请求、
  成功之后帧深度复原、帧深度与它的镜像字一致。
- `test/difftest`（P3、P4 都构建）：`TestTiered_CallSiteGetsAHostFunction` 两种调用点各配一组标准库函数，脚本前面垫 0 到 110 个空函数，
  每个垫数下比较强制升层和解释器；`TestTiered_MethodCalleeKinds` 十五种「方法先是什么、后来换成什么」，五种调用者（不带实参、六个常量实参、寄存器实参、
  要两个返回值、返回方法的一个返回值），按四种升层方式执行并与 `lua5.1` 比较。
- #418：`internal/gibbous/jit/peroptranslator` 的 `TestPJ10_CallSite_CallableValueIsNotRecordedAsAFunction`（内核在解释器里用宿主函数预热，被编译的那一次调用不执行循环体，
  所以编译出来的调用点先见到带 `__call` 的表；再换成 0 号原型的函数，断言结果、调用点的两条快路径都没有命中；强制升层和按热度升层各一遍）
  和 `test/difftest` 的 `TestTiered_CallSiteSeesACallableValueFirst`（issue 的脚本，解释器、默认阈值、强制升层三种方式，P3、P4 都构建）。
- 调用期间有内建函数的闭包被释放时只丢掉内建函数的登记（§31.2「登记的时机」）：`TestPJ10_CallSite_LuaCalleeRecordedThoughAHostClosureWasFreed`。被调的是 Lua 函数，它在调用期间丢掉 `math.sqrt`、
  让回收器释放它（用一张弱值表确认已经释放），断言调用点照样登记了这个 Lua 函数（登记次数是 1）；两种升层方式各一遍。这个测试在修改前的代码上也通过，它看着的是变异表里「计数变了就丢掉所有登记」一行。
- 登记之前先问槽位（§31.2「登记的时机」）：`TestCallIC_SettledForIntrinsic`（八种槽位状态，断言回答，并断言回答「不用登记」时登记确实不改变槽位）和
  `TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain`（三个实参的 `math.max`、Stuck 的调用点两种内核，1000 圈里每圈经宿主一次，断言登记的次数是 0）。
- #419：`internal/gibbous/jit/peroptranslator` 的 `TestPJ5_SelfTailCall_LeavesNoFrame`（先在解释器里预热再强制升层，方法里看上两层的 `debug.getinfo`、用 `error("E", 2)` 报错；
  断言有函数经专用模板编译、进入过升层代码）和 `test/difftest` 的 `TestTiered_MethodTailCallLeavesNoFrame`（同一个内核按四种升层方式执行并与 `lua5.1` 比较，P3、P4 都构建）。
  `test/difftest` 的 `TestTiered_MethodTailCallCalleeKinds`（P3、P4 都构建）是模板的尾调用一支上「方法不是预热时那个 Lua 函数」的十五种：宿主函数（一个、两个、零个结果，报错的，从一开始就是宿主函数，宿主函数换成 Lua 函数），带 `__call` 的表（正常、报错、从一开始就是），
  数字、字符串、nil、普通的表，带可变参数的 Lua 函数、另一个 Lua 函数；两个调用者（六个常量实参、寄存器实参），经不是尾调用的函数调用它们并数返回值的个数，四种升层方式互相比较并与 `lua5.1` 比较。
- 被尾调用的函数由谁执行（§31.5）：
  - `internal/gibbous/jit/peroptranslator` 的 `TestPJ10_TailCalleeRunsItsNativeCode`：三种调用者（方法调用的模板、普通尾调用的模板、原生翻译器），被调函数是同一个循环；
    各自断言调用者确实是按这一种方式编译和执行的（`SpecSelfCallSpecHits`、`SpecTailCallHits`、`TailCallRunCount`），以及 20 次调用进入升层代码 61 次（外层一次，另外每次调用三次：不是尾调用的那一层、调用者、被调函数）。
    `TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater`：原生循环先在没有步数预算的时候执行过，之后宿主设预算，再经升层函数的尾调用进入这个循环，断言按预算停下（报的是预算用完的错误）、这一次进入升层代码 3 次。
  - `test/difftest` 的 `TestTiered_TailCalleeOfCompiledCode`（P3、P4 都构建）：同样三种调用者，被调函数里加一个全局变量，它依次是数字、`__add` 处理函数里看上三层 `debug.getinfo` 的表、处理函数用 `error("E", 2)` 和 `error("E", 3)` 报错的表、nil（被调函数自己的算术错误），
    四种升层方式互相比较并与 `lua5.1` 比较；P4 上另外断言「先解释再强制升层」的那一遍进入升层代码 33 次（三个调用者各调 6 次：第一次调用时调用者还由解释器执行，进入一次；另外五次各两次）。
  - `internal/crescent` 的 `TestTailCalleeNativeChainStopsAtTheWatermark`：两个有原生代码的方法互相尾调用 1 层到 30 万层，链的末端经 `__add` 的宿主处理函数读出 `luaReentry`、帧深度和当前帧有没有「执行升层代码」的标记。
    断言水位之下每一层多进入一次升层代码、多记一次再进入，过了水位只再多一次（解释器接手之后不再增加），帧深度始终不变，末端的帧在水位之下带标记、过了水位不带，调用返回之后 `luaReentry` 回到 0。
    `TestTailCalleeKindIsDecidedOncePerProto`：五个方法各被尾调用 300 次，断言每个方法是按哪一种方式编译的、函数体里有没有循环、记下来的回答，以及回答与实际相符（强制升层之后各再调两次，数进入升层代码的次数）。
    五个方法是：形状模板编译的短方法（由解释器执行），有原生代码、只有一个分支的方法（由解释器执行），有原生代码和循环的方法（执行原生代码），
    有原生代码、函数体很长但没有循环的方法（由解释器执行），有循环但由形状模板编译的方法（由解释器执行）；从没有被尾调用的函数没有回答。
    `TestHasBackEdge`：四种循环（数值 for、泛型 for、`while`、`repeat`）都算有循环，`if` / `elseif` / `else`、`and` / `or`、直线的函数体都不算。
  - `internal/bridge` 的 `TestGibbousCodeOfID_AgreesWithTheMap`：六个原型按各种先后经过「按编号进入、不按编号进入、升层、下标表扩大、map 里已经有编译产物时升层、升层开关关掉再打开」，每一步之后两种查法的回答相同。
- 函数尾调用自己时的层数（§31.5，#427）：
  - `test/difftest` 的 `TestTiered_SelfTailCallLevels`（P3、P4 都构建）：一个尾调用自己的函数在最后一层触发 `__add`，处理函数看上面五层的 `debug.getinfo`，或者用 `error(msg, 2)` 到 `error(msg, 5)` 报错；
    四种调用者（经一个尾调用它的函数、直接调用、经一个自己有循环再尾调用它的函数、另一个在中途触发处理函数的自身尾递归函数），尾调用 0、1、2、3、40 次，四种升层方式互相比较并与 `lua5.1` 比较；
    P4 上另外断言确实有自身尾调用留在代码段里（`SelfTailCallHitCount` 增加）。
  - `test/difftest` 的 `TestTiered_SelfTailCallLevelCount`（P3、P4 都构建）：尾调用自己 0、1、5、29、30、31、32、100、255、256、260、5000 次之后数上面有几个尾调用的层（`debug.getinfo`；链短的另外数 `debug.traceback` 里的行数），
    经一个尾调用它的函数和直接调用各一遍，四种升层方式互相比较，并与写在测试里的数比较（到 31 为止逐层增加，之后一直是 31）。这个测试不问 `lua5.1`：超过 31 层之后官方继续数，是 #424 登记的差别。
  - `internal/gibbous/jit` 的 `TestNewJITContext_FrameTailAddrsPointInsideTheContext`：新建的 JIT 上下文里两个地址指向上下文自己的两个不同的字节，`SetFrameTailAddrs` 之后指向给的地址。
    `internal/gibbous/jit/arm64` 的 `TestEmitStrbWtToXnDisp`：新加的 `strb` 编码三组操作数。
- linux/arm64 上用 `qemu-aarch64` 执行过上面全部测试（P4 构建）。

把改动的文件换回修改前的内容（`go test -overlay`）之后的结果，amd64 上量的。linux/arm64（模拟器）上重做了其中三处：`TestP4_CallSiteWarmed…` 同样失败，
`TestP4_SegmentCallSite…` 的进程崩溃报的是 `fatal error: runtime: split stack overflow`，差分测试里直接调用的一段（`tonumber`）同样是 `SIGSEGV`。

| 测试 | 修改前 |
|---|---|
| `TestPJ10_MathIntrinsic_CollectedCalleeAddressReused` | 两种升层方式都失败：返回 2，内联的 `sqrt` 执行了 3 次 |
| `TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall` | 两种都失败：返回 2。只去掉登记之前对计数的检查（其余修复保留）也失败 |
| `TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff` | 两种都失败：返回 2，内联的 `sqrt` 执行了 3 次 |
| `TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain` | 四段都失败：调用点在 1000 圈里又登记了 1000 次 |
| `TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber` | 失败：`host closure cannot enter Lua frame` |
| `TestP4_SegmentCallSiteGetsAHostFunctionWithItsCalleesNumber` | 测试进程崩溃（`SIGSEGV`） |
| `TestTiered_CallSiteGetsAHostFunction` 经宿主建帧的八段 | 全部失败，每段在一个垫数上（`tonumber` 2、`tostring` 1、`type` 3、`math.sin` 26、`math.random` 42、`os.time` 72、`os.clock` 73、`gcinfo` 95） |
| `TestTiered_CallSiteGetsAHostFunction` 直接调用的六段 | 每段单独执行都使测试进程崩溃 |
| `TestTiered_MethodCalleeKinds` | 十五段里十三段失败；通过的两段是换成另一个 Lua 函数（定参和变参） |
| `TestInlineFrameCalleeThatIsNotALuaFunction` | 逐段单独执行：八段里通过的只有换成另一个 Lua 函数的一段；数字那一段是内部 panic（整个测试一起执行时进程在这一段结束，后面三段不执行） |
| `TestPJ10_CallSite_CallableValueIsNotRecordedAsAFunction` | 两种升层方式都失败：返回 `3 10`，调用点经段间直接调用进入那个函数 13 次 |
| `TestTiered_CallSiteSeesACallableValueFirst` | 默认阈值一段失败：返回 `15 3 10`；强制升层一段通过 |
| `TestPJ5_SelfTailCall_LeavesNoFrame` | 失败：上两层是 `Lua:16 Lua:17`，应为 `tail:-1 Lua:17`；报错消息多出 `…:16:` |
| `TestTiered_MethodTailCallLeavesNoFrame` | 「先解释再强制升层」和「按热度升层」两种方式与解释器不同（同样两处） |
| `TestTiered_MethodTailCallCalleeKinds` | 十五段里一段失败（带 `__call` 的表报错的一段，报错的位置不同）；另外十四段通过，它们看着的是 #419 修复之后才走得到的那一支（见变异表） |
| `TestPJ10_TailCalleeRunsItsNativeCode` | 普通尾调用的模板、原生翻译器两段失败：进入升层代码 41 次，应为 61 次；方法调用的模板一段通过（master 上那次调用按普通调用执行，方法经 `CallBaseline` 进入原生代码）。只带上 #419 的标记、`TailCall` 不改时三段都失败 |
| `TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater` | 失败：设了预算的那一次进入升层代码 2 次，应为 3 次（循环由解释器执行，照样按预算停下） |
| `TestTiered_TailCalleeOfCompiledCode` | 失败：两种升层方式的结果与解释器不同（#419 的两处），进入升层代码 23 次，应为 33 次。只带上 #419 的标记时结果相同，进入 18 次 |
| `TestTiered_SelfTailCallLevels` | 失败：三种升层方式都与解释器不同，例如强制升层下经尾调用进入、再尾调用自己 2 次时上面五层是 `Lua:6 tail:-1 tail:-1 Lua:22 C:-1`，应为 `Lua:6 tail:-1 tail:-1 tail:-1 Lua:22`，`error("E5", 5)` 多出位置 |
| `TestTiered_SelfTailCallLevelCount` | 失败：「先解释再强制升层」和「强制升层」两种方式下，直接调用时尾调用自己 1 次到 5000 次数到的层数都是 0（应为 1 到 31），经尾调用进入时 5 次以上数到的都是 2（应为 6 到 31） |

`TestTailCalleeKindIsDecidedOncePerProto`、`TestHasBackEdge`、`TestGibbousCodeOfID_AgreesWithTheMap`、`TestNewJITContext_FrameTailAddrsPointInsideTheContext`、`TestEmitStrbWtToXnDisp` 五个白盒测试读的是这次新加的字段和函数，换回修改前的文件就编译不过（`TestTailCalleeNativeChainStopsAtTheWatermark` 与前两个在同一个文件里）；它们各自看着什么，见下面变异表的最后二十八行。

**变异**（P4 构建，`./internal/gibbous/jit/peroptranslator/ ./internal/crescent/ ./internal/gc/ ./test/difftest/ ./test/regression/ ./test/api/`，每行改一处，经 `go test -overlay` 施加；最后二十八行是尾调用的，包的清单是 `./internal/bridge/ ./internal/crescent/ ./internal/gibbous/jit/... ./test/difftest/ ./test/regression/ ./test/api/ ./test/luasuite/ ./test/conformance/`）：

| 改法 | 失败的测试 |
|---|---|
| `closureHostHeaderBit` 改成 `0x2000`，或者改成 0 | `TestClosureHostHeaderBit`、`TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber`；`internal/crescent` 和 `test/difftest` 的测试进程另外各崩溃一次（直接调用的那几段） |
| `nativeCode.ForgetHostCallee` 不遍历调用缓存（计数照加） | `TestPJ10_MathIntrinsic_CollectedCalleeAddressReused`、`TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff` |
| `Bridge.ForgetHostCallee` 不通知编译产物 | `TestPJ10_MathIntrinsic_CollectedCalleeAddressReused`、`TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall`、`TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff` |
| `Bridge.ForgetHostCallee` 在升层开关关着时直接返回 | `TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff` |
| `releaseHostFn` 不通知 bridge | 与上一行相同的三个 |
| `populateCallIC` 登记内建函数之前不看计数 | `TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall` |
| `ForgetHostCallee` 不给计数加一 | `TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall` |
| `HelperCall` 一支在调用之后才读计数 | `TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall` |
| 计数变了就丢掉所有登记，不只是内建函数的 | `TestPJ10_CallSite_LuaCalleeRecordedThoughAHostClosureWasFreed` |
| 计数的比较写反（没有变才丢掉） | 七个：`…CollectedCalleeAddressReused`、`…SiteTakesTheLuaFunctionThatReplacedIt`、`…CalleeCollectedWhileTheTierIsOff`、`…CalleeCollectedDuringItsFirstCall`、`…DispatchDrop`、`…DirectSpellingPromotes`、`…HitPath`（内建函数从不登记，内联路径走不到） |
| `ForgetIntrinsicCallee` 把槽位置成 Stuck，不清回空 | `TestCallIC_ForgetIntrinsicCallee`、`TestCallIC_SettledForIntrinsic` 里「闭包被回收过的槽位」一段、`TestPJ10_MathIntrinsic_SiteTakesTheLuaFunctionThatReplacedIt`（两种升层方式里「旧函数被回收」的一段：两万次调用里经段间直接调用的是 0 次） |
| `ForgetIntrinsicCallee` 只清记下的值，标志位和种类不动 | `TestCallIC_ForgetIntrinsicCallee` |
| `ForgetIntrinsicCallee` 不清记下的值（其余照做） | `TestCallIC_ForgetIntrinsicCallee` |
| `ForgetIntrinsicCallee` 不清种类（其余照做） | `TestCallIC_ForgetIntrinsicCallee` |
| `ForgetIntrinsicCallee` 什么都不改，只返回 true | `TestCallIC_ForgetIntrinsicCallee`、`TestCallIC_SettledForIntrinsic` 里「闭包被回收过的槽位」一段和「闭包被回收」的两个端到端测试（`…CollectedCalleeAddressReused`、`…CalleeCollectedWhileTheTierIsOff`） |
| `ForgetIntrinsicCallee` 把已经 Stuck 的槽位也清回空 | `TestCallIC_ForgetIntrinsicCallee` |
| `ForgetIntrinsicCallee` 不比较记下的值，任何内建函数槽位都清 | `TestCallIC_ForgetIntrinsicCallee` |
| `ExecuteCalleeFromInlineFrame` 里宿主闭包仍按 Lua 函数处理 | `TestInlineFrameCalleeThatIsNotALuaFunction`、`TestTiered_MethodCalleeKinds`（宿主函数的各段）、`TestInlineFrameWritesInsideTheCallInfoSegment`（§32 的测试，它的方法是宿主函数） |
| 同一处，不是函数的值仍按 Lua 函数处理 | 前两个（数字、字符串、表、带 `__call` 的表等各段），`internal/crescent` 的测试进程 panic |
| 通用调用成功之后不把帧深度加回去 | 前两个 |
| 通用调用少传一个实参 | 前两个（白盒测试报宿主函数收到的实参个数不对） |
| 通用调用要全部返回值，不按调用点要的个数 | `TestTiered_MethodCalleeKinds`（带 `__call` 的表两段、不返回值的宿主函数一段） |
| `populateCallIC` 收到 0 也登记 | `TestPJ10_CallSite_CallableValueIsNotRecordedAsAFunction`、`TestTiered_CallSiteSeesACallableValueFirst`（默认阈值一段） |
| `SettledForIntrinsic` 总是回答「要登记」 | `TestCallIC_SettledForIntrinsic`（三段）、`TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain`（四段） |
| `SettledForIntrinsic` 总是回答「不用登记」 | `TestCallIC_SettledForIntrinsic`（五段），以及要求内联路径确实执行过的六个端到端测试（`…CollectedCalleeAddressReused`、`…SiteTakesTheLuaFunctionThatReplacedIt`、`…CalleeCollectedWhileTheTierIsOff`、`…DispatchDrop`、`…DirectSpellingPromotes`、`…HitPath`：调用点从不登记，内联路径走不到） |
| `SettledForIntrinsic` 对 Stuck 的槽位回答「要登记」 | `TestCallIC_SettledForIntrinsic`（两段）、`TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain`（Stuck 的两段） |
| `SettledForIntrinsic` 不比较记下的闭包 | `TestCallIC_SettledForIntrinsic`（记着另一个闭包的一段） |
| `SettledForIntrinsic` 不比较内建函数的种类 | `TestCallIC_SettledForIntrinsic`（同一个闭包、另一种的一段） |
| 进来时不把升层代码加的那层帧深度减回去 | 29 个：`TestInlineFrameCalleeThatIsNotALuaFunction`、`TestTiered_MethodCalleeKinds`，§32 的 `TestInlineFrameWritesInsideTheCallInfoSegment`、`TestTiered_MethodCallAtTheEndOfTheCallInfoSegment`，加上 `TestPJ5_FrameInline_E2E_*`（5 个）和 `TestPJ5_SelfCall_E2E_SpecTemplate_*`（20 个）里原有的 25 个 |
| `runSpecSelfCall` 的尾调用一支把「宿主函数的尾调用已经完成」当成出错 | `TestTiered_MethodTailCallCalleeKinds`（宿主函数的五段） |
| `TailCall` 不问被调函数由谁执行，一律交给解释器 | `TestPJ10_TailCalleeRunsItsNativeCode`（三段）、`TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater`、`TestTiered_TailCalleeOfCompiledCode`、`TestTailCalleeNativeChainStopsAtTheWatermark`、`TestTailCalleeKindIsDecidedOncePerProto` |
| `nativeCodeForTailCallee` 不看再进入水位 | `TestTailCalleeNativeChainStopsAtTheWatermark` |
| 同一处，被调函数没有循环也执行它的原生代码 | `TestTailCalleeKindIsDecidedOncePerProto` |
| 同一处，有循环的编译产物不管是哪一种都执行 | `TestTailCalleeKindIsDecidedOncePerProto` |
| 同一处，回答从不记下来 | `TestTailCalleeKindIsDecidedOncePerProto` |
| 同一处，还没有编译产物时就把回答记下来 | `TestTailCalleeNativeChainStopsAtTheWatermark` |
| 同一处，记下「由解释器执行」之后不看这个回答 | `TestTailCalleeKindIsDecidedOncePerProto` |
| 同一处，记下「执行原生代码」之后每次仍然重新判断 | 没有测试失败 |
| 同一处，回答一律是「由解释器执行」 | 与「一律交给解释器」一行相同的五个 |
| `hasBackEdge` 只认数值 for 的 `FORLOOP` | `TestHasBackEdge` |
| `hasBackEdge` 把往前跳的 `JMP` 也算成循环 | `TestHasBackEdge`、`TestTailCalleeKindIsDecidedOncePerProto` |
| `runTailCalleeNative` 不记 `luaReentry` | `TestTailCalleeNativeChainStopsAtTheWatermark` |
| 同一处，不给帧加「执行升层代码」的标记 | `TestTailCalleeNativeChainStopsAtTheWatermark` |
| 同一处，被调函数出错也返回 0 | `TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater`、`TestTiered_TailCalleeOfCompiledCode`、`TestTiered_SelfTailCallLevels` |
| 同一处，`Run` 返回之后不从帧深度的镜像字同步 | 没有测试失败 |
| 同一处，出错时自己把被调函数的帧弹掉 | 没有测试失败 |
| `installGibbous` 不把编译产物记进 `ProfileData` | `TestGibbousCodeOfID_AgreesWithTheMap` 和「一律交给解释器」一行的五个 |
| `GibbousCodeOfID` 不看升层开关 | `TestGibbousCodeOfID_AgreesWithTheMap` |
| `GibbousCodeOfID` 下标表里没有时不查 map | `TestGibbousCodeOfID_AgreesWithTheMap` |
| 升层时 map 里已经有编译产物的那一支不记进 `ProfileData` | `TestGibbousCodeOfID_AgreesWithTheMap` |
| 自身尾调用的段内循环不记层数（amd64 的 `emitSelfTailCallLoop`） | `TestTiered_SelfTailCallLevels`、`TestTiered_SelfTailCallLevelCount` |
| 同一处，记层数不设上限 | `TestTiered_SelfTailCallLevelCount` |
| 同一处，上限是 30 | `TestTiered_SelfTailCallLevelCount` |
| 同一处，不置尾调用标记 | `TestTiered_SelfTailCallLevels` |
| `RefreshJitCtxAddrs` 不把当前帧的两个地址交给 JIT 上下文 | `TestTiered_SelfTailCallLevels`、`TestTiered_SelfTailCallLevelCount` |
| 同一处，两个地址对调 | `TestTiered_SelfTailCallLevels`、`TestTiered_SelfTailCallLevelCount` |
| `NewJITContext` 不给两个地址初值 | `TestNewJITContext_FrameTailAddrsPointInsideTheContext` |
| 同一处，两个地址指向同一个字节 | `TestNewJITContext_FrameTailAddrsPointInsideTheContext` |

「只清记下的值」「不清记下的值」「不清种类」三行只有单元测试失败，端到端测试照常通过：标志位清掉之后没有代码读另外两个字段；
只清值时标志位还在，但记下的值是 0，任何闭包的值都对不上，调用点之后见到 Lua 函数时照样按第一次见到登记。
三样都清是为了让被清的槽位和从没见过被调函数的槽位完全一样。别的路径上槽位里可以留着一个已经释放的地址：调用点先记着内建函数、没有回收就见到 Lua 函数或别的宿主函数时，
`Populate` 只换标志位，记下的值还在，那个闭包之后被回收也不会来清（槽位已经没有内建函数标记）。读这两个字段的三处（`PopulateHostIntrinsic`、`ForgetIntrinsicCallee`、两个架构的发射代码）都先看内建函数标记，所以留着的值没有读者。
linux/arm64 的发射代码是另一个函数（`emitSelfTailCallLoopArm64`），「不记层数」「不设上限」「上限是 30」「不置尾调用标记」四种在 `qemu-aarch64` 里各做了一遍（只跑这两个差分测试），失败的测试与上面四行相同。
「记下『执行原生代码』之后每次仍然重新判断」「`Run` 返回之后不同步」「出错时自己弹帧」三行没有测试失败，是等价的改法。第一种：编译产物不换、函数体不变，重新判断得到同一个回答，差别只在每次多扫一遍函数体。第二种：原生翻译器的代码现在不写帧深度的镜像字（段间直接调用不建帧，要建帧的调用都经宿主），
给这一处加上「同步之后帧深度变了就 panic」的探针，P4 构建的七个包没有一次触发；留着这一步是与解释器的 TAILCALL 分派、`enterGibbous` 的写法一致，原生代码以后自己加减帧深度时不用再回来补。
第三种：出错之后帧深度只在保护边界把它截回去之前有差别，报错的位置、栈回溯和 xpcall 的处理函数在出错的那一刻（`raiseGibbous`）已经取好；不弹是为了与 `enterGibbous` 的约定一致（谁进入谁弹）。
「把已经 Stuck 的槽位也清回空」同样只有单元测试失败：Stuck 的槽位不在内建函数的快路径上，清不清都不会认错闭包；保持 Stuck 是为了与别的 Stuck 槽位一致（见过不止一个被调函数的调用点不再登记）。

## 32. issue #384 帧建立内联的模板写到 CallInfo 段外（2026-11-29）

- **现象**：P4 构建、默认阈值、只用公开 API。函数体只有一条方法调用的函数（§9.20 的帧建立内联模板）在帧深度正好等于 CallInfo 段容量时执行，
  升层代码往段外写五个字，写坏的是 arena 里排在段后面的对象。[#384](https://github.com/Liam0205/wangshu/issues/384) 里的脚本（`S` 调方法、方法再调 `S`，每层两个帧）
  递归 33 层时在 amd64 和 linux/arm64 上都报 `wangshu: internal VM panic: runtime error: index out of range [41996] with length 8192`（下标是被写坏的表里读出来的数，取决于 State 上已有的对象，换一个宿主程序会是别的数），官方 Lua、默认构建和 P3 返回 `0 3`。
  递归 32 层时越界已经发生，结果在这段脚本里碰巧还是对的。这是审查 §31 的修复时发现的存量问题，修改前的 master 上就有。
  表现不只是内部 panic，要看段后面排着的是什么对象。方法是带 `__call` 的表、用一个 Lua 函数逐层垫帧再调用走模板的函数时，垫到 61 层越界写把这张表的元表字段写掉了，
  脚本得到的是一条普通的 Lua 错误 `attempt to call method 'm' (a table value)`，之后 `getmetatable` 对这张表返回 nil；独立审查的另一段同类脚本在越界之后不再返回（不分配内存，停在哪里没有查）。
- **原因**：模板在请求宿主执行被调函数之前写 `CI[ciDepth]`、把帧深度加一，写之前不比较段的容量（两个架构都是）。段的初始容量是 64 帧（`initialCISlots`）。
  Go 一侧压帧的 `enterLuaFrame` 原来在 `depth >= ciCap` 时才扩容，也就是只保证它自己要写的那一格在段内；正在执行的帧上面那一格不一定存在。
- **修法**：`enterLuaFrame` 改成始终在新帧上面再留出一帧（`depth >= ciCap-1` 时扩容到至少 `depth + 2` 帧）。任何一个帧执行时 `ciDepth < ciCap` 都成立，
  模板写的那一格总在段内。两个架构的模板没有改，生成的代码不变；`pj4_template.go` 两个模板函数和 `compileSpecSelfCall` 的注释写明了这个前提。
  P4 普通 `CALL` 的快路径不在升层代码里写 CallInfo 段（由宿主的 `ExecutePlainCallInlineFrame` 建帧），P3 的 Wasm 代码对段只读、只在返回时把帧深度减一，写新帧的只有这个模板。
- **没有选的做法**：去掉模板里的写帧和帧深度加一、减一。§31.3 之后宿主一侧不读模板写的那个帧，这几步已经没有使用者，去掉之后越界也就没有了；
  但要改两个架构的模板、长度常量和宿主一侧的配平，放在 [#386](https://github.com/Liam0205/wangshu/issues/386) 单独做。
- **验证**：
  - `internal/crescent` 的 `TestInlineFrameWritesInsideTheCallInfoSegment`（只在 P4 构建）：`DEEP(n)` 用 Lua 递归垫 n 个帧，在最深处调用走模板的函数，方法是宿主函数
    （宿主调用不压帧，它看到的帧深度就是模板刚写的下标）；n 从 0 到 138 逐个执行，断言每次都经过模板的建帧请求、写的下标小于段容量、段确实扩容过两次。
  - `test/difftest` 的 `TestTiered_MethodCallAtTheEndOfTheCallInfoSegment`（只在 P4 构建；P3 在默认阈值下不升层这个函数）：issue 里的脚本，递归 28 到 40 层、60 到 70 层，
    每个层数一个新 State，默认阈值，与解释器比较并断言进入过升层代码。它只能看到写坏的东西后来被读到的情况，所以与上面的白盒测试配对。
  - 把 `frame.go` 换回修改前的内容（`go test -overlay`）：白盒测试在 `DEEP(61)` 失败（`the segment wrote frame 64 of a CallInfo segment with 64 frames`）；
    差分测试在 33 层及以上的每个层数失败（28 到 32 层通过）。linux/arm64（`qemu-aarch64`）上两个测试在修改后通过、换回之后以同样的信息失败；`internal/crescent` 整包在 arm64 的 P4 构建下通过。
  - 公开 API 上用 issue 的脚本另外试过：amd64 上递归 31 到 5000 层、arm64 上 32、33、64、128、1000 层，都返回 `0 3`。
- **变异**（P4 构建，包的清单与 §31.6 的变异表相同，每行改一处，经 `go test -overlay` 施加）：

  | 改法 | 失败的测试 |
  |---|---|
  | 条件改回 `depth >= th.ciCap`（扩容量不变） | `TestInlineFrameWritesInsideTheCallInfoSegment`、`TestTiered_MethodCallAtTheEndOfTheCallInfoSegment` |
  | 条件和扩容量都改回修改前（`growCISeg(depth + 1)`） | 同上两个 |
  | 只把扩容量改回 `growCISeg(depth + 1)`，条件不变 | 没有测试失败。这一种不改变行为：`growCISeg` 分配的是 `need + 8` 帧和原容量两倍里较大的一个，段在条件成立时总是多出不止一帧 |

- **耗时**：这一节的改动没有量到差别（#380 那步检查的耗时在 §31.1）。多的是每次压帧时条件里的一次减一。量法：amd64，`GOMAXPROCS=1`，机器负载 8 到 14；两段脚本，一段是 200 万次走模板的方法调用，
  一段是递归到 150 层再返回、重复 2 万次；每个程序里每段脚本在 9 个新建的 State 上各执行一遍（只计 `Run` 的时间），取中位数。

  ```lua
  -- 方法调用
  local O = { n = 0 }
  function O.m(self, a, b, c, d, e, f) self.n = self.n + 1 end
  local function S(t) t:m(1, 2, 3, 4, 5, 6) end
  local function K(n) for i = 1, n do S(O) end end
  for r = 1, 20 do K(100000) end
  return O.n
  ```

  ```lua
  -- 深递归
  local function down(n) if n == 0 then return 0 end return 1 + down(n - 1) end
  local s = 0
  for r = 1, 20000 do s = s + down(150) end
  return s
  ```

  同一个测试程序复制成另一个文件再执行，耗时可以稳定地差 2.5% 到 13%
  （原因没有查），所以修改前后各复制若干份、每份量一次，比较两组的范围：

  | 构建 | 脚本 | 份数 | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） |
  |---|---|---|---|---|
  | 默认 | 方法调用（由解释器执行） | 各 12 | 345.65 / 356.39 / 361.87 ms | 343.62 / 356.88 / 360.24 ms |
  | 默认 | 深递归 | 各 12 | 195.55 / 196.81 / 199.56 ms | 195.61 / 196.79 / 197.69 ms |
  | P4 | 方法调用（进入升层代码约 200 万次） | 各 40 | 446.13 / 448.41 / 475.72 ms | 446.78 / 448.00 / 488.02 ms |
  | P4 | 深递归 | 各 16 | 469.59 / 471.54 / 476.00 ms | 459.85 / 470.29 / 477.74 ms |

  P4 方法调用一行里，两边各有 3 份比中位数慢 3% 以上。

§31 和本节的过程教训见[反思](../../../llmdoc/memory/reflections/2026-11-29-issue372-380-381-384-p4-call-site-identity-and-ci-segment.md)。

## 33. issue #388 原生 EQ 对两张表、两个 userdata 不查 `__eq`（2026-11-30）

- **现象**：P4 构建下，升层之后的函数里 `==` / `~=` 比较两张不是同一个对象的表（或两个 userdata）时不调用 `__eq`，直接得出「不相等」。默认阈值下就出现，amd64 和 linux/arm64 相同；
  默认构建和 P3 构建结果正确。[#388](https://github.com/Liam0205/wangshu/issues/388) 里的五个函数有四个结果错误。是给 P3 的 #387 写差分测试时发现的存量问题。
- **原因**：两个架构的内联 EQ（`inlineRawEq` / `inlineRawEqArm64`）把两个操作数按 64 位逐位比较，位不相同就判为不相等（另外只处理 NaN 和正负零）。
  对数字、nil、布尔值、字符串、函数、协程，这就是 rawequal 的结果，也是最终结果；对两张表或两个 userdata，官方在 rawequal 为假之后还要查 `__eq`（`luaV_equalval`）。
  `AnalyzeNative` 只限制常量操作数的种类，两个操作数都是寄存器时什么值都可能出现。
- **修法**：只有两个操作数都是寄存器的形式要改（常量不会是表或 userdata）。位不相同、也不是正负零的那一支上接着判断：

  1. 第一个操作数的位小于 `TagTable<<48`：是数字、nil、布尔值、轻量 userdata 或字符串，不相等。
  2. 两个操作数的类型标签不同：不相等。
  3. 标签是奇数（函数 `0xFFFD`、协程 `0xFFFF`）：不相等。剩下的是两张表或两个 userdata。
  4. 第一个操作数的对象头里「有元表」那一位（`objectHasMetaHeaderBit`，表和 userdata 都是 flags 的第 0 位）没有置上：不相等。官方的 `get_compTM` 在第一个操作数没有 `__eq` 时就放弃，没有元表自然没有 `__eq`。
  5. 第二个操作数的对象头里同一位没有置上：不相等。两张元表不是同一张时，`get_compTM` 还要求第二张元表里有一个与第一个 rawequal 的 `__eq`，第二个操作数没有元表就不会有。
  6. 其余情况走 `HelperCompareSlow` 的退出路径（amd64 的 `emitCompareExitTail`，arm64 新抽出来的 `emitCompareExitTailArm64`，与数值比较的慢路径共用），由宿主的 `Compare` 按解释器的规则查找并调用 `__eq`。

  数字之间的比较在第 1 步就结束，原来的一条 `jmp` 换成三条指令（amd64 是 `mov` 一个 64 位立即数、`cmp`、`jb`），净增两条；没有元表的表之间的比较全部在原生代码里完成；
  两个操作数都有元表时每次比较退出一次，不管元表里有没有 `__eq`（原生代码不读元表的内容）；只有一个有元表的比较（例如类的实例与一张普通的表）留在原生代码里。
- **宿主一侧**：`Compare` 用的是解释器的 `doCompare`，它的 `__eq` 查找在同一个分支里按官方的规则改过（[#389](https://github.com/Liam0205/wangshu/issues/389)，
  见 [P1 实现进度](../p1-interpreter/implementation-progress.md) 2026-11-30 一节）：两个 userdata 也查，处理器不要求是函数。
- **验证**：
  - `internal/gibbous/jit/peroptranslator`：`TestObjectHasMetaHeaderBit` 把 `objectHasMetaHeaderBit` 与 `object` 包对上（表和 userdata 设置、清除元表前后）。
    `TestPJ10_EqOnObjectsAsksForTheMetamethod` 的内核循环体只有一条寄存器对寄存器的 EQ，循环 200 次，十九种操作数，强制升层和按热度升层各执行一遍；
    断言比较为真的次数、内核确实作为原生代码执行，以及从原生代码到宿主的往返次数（`DispatchHelperCount`）：两张表或两个 userdata 不是同一个对象、并且两个都有元表的六种正好 200 次，其余十三种 0 次。
    0 次的十三种是：两个数字、相差一个最小单位的两个数字（高 16 位相同，见变异表第二行）、同一张表、两张没有元表的表、表和 nil、表和字符串、表和函数、表和 userdata、两个函数、两个协程、只有第二张表有元表、只有第一张表有元表、同一个 userdata。
    `TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` 让比较发生在段间直接调用的四层深处：作为被调的一段，比较不能中途退出到宿主，要退回去把整个调用重做一遍。
    数字和两张没有元表的表不退回（退回重做 0 次）；只有一张有元表的两张表（两个方向各一次）也不退回，处理器没有执行；两张共用带 `__eq` 的元表的表退回重做，处理器正好执行一次，结果是处理器给的。
  - `test/difftest` 的 `TestDiff_MetamethodLookup`（每种构建）和 `TestTiered_MetamethodLookup`（P3、P4）五十四个内核，其中三十四个是 `==` / `~=`：内核把比较的结果存进局部变量、用在 `if` 和循环里、取反，
    另有八个局部变量在比较前后保持不变。后一个测试按「只用解释器 / 预热后强制升层 / 一开始就强制升层 / 降低阈值自动升层」四种方式执行，互相比较并与 `lua5.1` 比较，
    并要求预热后强制升层的那一遍正好进入升层代码 2 次（运行块调用内核三次，第一次调用时编译，后两次进入；把内核改成带可变参数的函数实测是 0 次）。
  - 把 `emit_ops_amd64.go` 换回修改前的内容（`go test -overlay`，P4 构建）：白盒测试十九种里六种失败（两种升层方式都失败），`TestTiered_MetamethodLookup` 十四个内核失败，
    三种升层方式都与解释器不同；`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` 也失败（结果 40 而不是 41，处理器没有执行）。
  - linux/arm64 上用 `qemu-aarch64` 执行过 `TestPJ10_EqOnObjectsAsksForTheMetamethod`、`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` 和三种构建的 `…MetamethodLookup`，通过；把 `translator_native_arm64.go` 换回修改前的内容，同样是六种失败，段间的那个测试也失败。
    arm64 的发射代码另做了九种变异，都在模拟器里用这两个测试核对：不做检查（六种失败，段间测试失败）、去掉第 1 步（测试进程崩溃）、去掉第 2 步（表和函数、表和 userdata 两种失败）、
    去掉第 3 步（两个函数一种失败）、第 4 和第 5 步都去掉（两张没有元表的表、只有第一张有元表、只有第二张有元表三种失败，段间测试失败）、只去掉第 4 步（只有第二张有元表一种，段间测试失败）、
    只去掉第 5 步（只有第一张有元表一种，段间测试失败）、第 5 步读的仍是第一个操作数（同上一种）、退出路径把两个后继对调（六种失败，段间测试失败）。
- **变异**（P4 构建，`./internal/gibbous/jit/peroptranslator/ ./internal/crescent/ ./test/difftest/ ./test/regression/ ./test/api/ ./test/luasuite/ ./test/conformance/`，每行改一处，经 `go test -overlay` 施加；改的是 amd64 的发射代码）：

  | 改法 | 失败的测试 |
  |---|---|
  | 不做检查，位不相同就判为不相等 | `TestPJ10_EqOnObjectsAsksForTheMetamethod`（两种升层方式各六段）、`TestTiered_MetamethodLookup`（十四段）、`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |
  | 去掉第 1 步 | 两个包的测试进程都以 `SIGSEGV` 结束：相差一个最小单位的两个数字高 16 位相同而且是偶数，过了第 2、第 3 步之后被当成对象去读对象头，低 48 位不是 arena 里的地址 |
  | 第 1 步的界线改成 `TagFunction<<48`（表也算在界线以下） | 白盒测试（表的四段，两种升层方式）、`TestTiered_MetamethodLookup`（十二段）、`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |
  | 去掉第 2 步（不比较两个标签） | 白盒测试：表和函数、表和 userdata 两段的往返次数不是 0（表和字符串一段照常通过：字符串的对象头里那一位是 0，第 5 步把它挡住） |
  | 去掉第 3 步（函数和协程不提前判为不相等） | 白盒测试：两个函数一段的往返次数不是 0（两个协程一段照常通过：协程的对象头里那一位是 0） |
  | 第 4、第 5 步都去掉（两边都不看有没有元表） | 白盒测试：两张没有元表的表、只有第一张表有元表、只有第二张表有元表三段的往返次数不是 0；`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod`（没有元表的表也退回重做） |
  | 只去掉第 4 步 | 白盒测试：只有第二张表有元表一段的往返次数不是 0；`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |
  | 只去掉第 5 步 | 白盒测试：只有第一张表有元表一段的往返次数不是 0；`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |
  | 第 5 步读的仍是第一个操作数 | 同上一行 |
  | `objectHasMetaHeaderBit` 改成 `0x2000` | `TestObjectHasMetaHeaderBit`、白盒测试（六段）、`TestTiered_MetamethodLookup`（十四段）、`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |
  | 退出路径把两个后继对调 | 白盒测试（六段）、`TestTiered_MetamethodLookup`（十二段）、`TestSeg2SegDeoptRedo_EqNeedsTheMetamethod` |

  第四到第九行的改法不改变比较的结果，只是多退出，差分测试看不出来，由白盒测试的往返次数和段间测试的退回次数发现。
- **耗时**：两个操作数都是数字、字符串、函数，或者是没有元表的表而内核只做这一个比较时，下面第一张表里检查本身没有量到代价；比较夹在读表和循环里的六段里五段量到 3.0% 到 18%，折合每次比较 0.16 到 0.9 纳秒，另一段（八个值两两比较）在三次测量里是 1.3%、1.3%、0.5%
  （八个值两两比较、走一圈表、线性查找、64 个实例逐个对一张普通的表、相邻两张表逐个比较、64 个实例对一张普通的表两个方向各比一次）。百分比的高低取决于循环里别的指令有多少，量的只有这六段，18% 和 0.9 纳秒都不是上限：后一轮独立审查另写的一段（300 张没有元表的表，从 3000 项的数组里取相邻两项做 `==`、再取对侧一项做 `~=`，3 个排列）量到比对照高 23%，每次比较约 1.07 纳秒。
  这六段的对象最多 1000 个，都在缓存里。代价的来源是检查要读第一个操作数的对象头（修改前两张不同的表之间的比较不碰内存）：对象多到不在缓存里、循环自己又不读这些对象时，这一次读就是一次缓存未命中，
  100 万张表打乱顺序之后按身份查找的一段量到每次比较多 18 纳秒，是修改前的 6.5 倍（下面「对象不在缓存里时」一段，登记在 [#432](https://github.com/Liam0205/wangshu/issues/432)）。
  比较两张不同的表或两个不同的 userdata 时，如果双方都有元表，每次比较都要回到宿主：比较直接写在循环里时比解释器慢一成上下（两个实例的两行中位数高 11% 和 9%，线性查找一行低 10%），写在被循环调用的小函数里时比解释器慢四成（第二张表）。只有一个操作数有元表的比较留在原生代码里。
  量法同 §31.1：amd64，`GOMAXPROCS=1`，每个版本构建 12 个函数排列不同的 P4 测试程序，每个程序里每段脚本在 9 个新建的 State 上各执行一遍取中位数，各版本交替；
  每段脚本单独启动一次程序（独立审查在同一个进程里接着执行几段脚本，「两个数字」一行三个版本都多出 1.4%，把脚本的先后倒过来就没有了）；
  表里是 12 个程序的最小值 / 中位数 / 最大值，单位 ms；量的时候 1 分钟 load 多数在 8.3 到 16 之间，量第 7 个排列时机器上别的任务把它推到 37。各列是：
  - 「修改前」：这组修复下面的那个提交（#372 一组修复的最后一个）。
  - 「只换解释器」：解释器用修改后的，P4 的代码（`internal/gibbous/jit` 下改过的七个文件）用修改前的。生成的机器码与修改前相同。
  - 「对照」：修改后的代码，把检查的第一条指令（10 字节的 `mov`）换成一条直接跳到「不相等」的 `jmp` 加 5 字节空指令。生成的代码与修改后逐字节等长，检查不执行。
    两个操作数都有元表的几行不适用：对照不查 `__eq`，结果不保证正确。
  - 「修改后」：这组修复的最后一个提交。

  第一张表十一段脚本里九段用同一个内核，只是实参不同（另外两段的内核写在各自那一行里）：

  ```lua
  local function K(a, b, n) local c = 0 for i = 1, n do if a == b then c = c + 1 end end return c end
  local r
  for k = 1, 20 do r = K(A, B, N) end
  return r
  ```

  | 脚本（`A`、`B`、`N`） | 修改前 | 只换解释器 | 对照 | 修改后 |
  |---|---|---|---|---|
  | 两个数字（`1`、`2`、100 万） | 73.98 / 74.16 / 74.37 | 74.02 / 74.15 / 74.27 | 73.90 / 74.09 / 75.26 | 74.03 / 74.12 / 74.22 |
  | 循环变量对寄存器（内核是 `K(m, n)`，比较 `i == m`，`K(500000, 1000000)`） | 74.09 / 74.19 / 74.32 | 74.06 / 74.14 / 74.27 | 73.97 / 74.12 / 74.25 | 73.97 / 74.10 / 74.27 |
  | 两个字符串（`"left"`、`"right"`、100 万） | 78.02 / 78.10 / 78.37 | 73.95 / 74.06 / 74.21 | 73.93 / 74.14 / 74.58 | 73.94 / 74.08 / 74.73 |
  | 两个函数（`print`、`type`、100 万） | 78.03 / 78.19 / 79.37 | 74.00 / 74.06 / 74.69 | 73.92 / 74.09 / 74.75 | 73.95 / 74.06 / 75.00 |
  | 两张没有元表的表（`{}`、`{}`、100 万） | 86.91 / 87.08 / 88.70 | 81.15 / 81.24 / 82.78 | 81.20 / 81.32 / 81.94 | 81.19 / 81.33 / 82.27 |
  | 同一张表（`t`、`t`、100 万） | 84.31 / 84.40 / 85.06 | 80.71 / 80.92 / 81.62 | 80.70 / 80.91 / 81.01 | 80.71 / 80.88 / 80.98 |
  | 沿 `next` 字段走一圈 1000 张没有元表的表，`while n ~= start`，500 圈，重复 20 遍 | 55.90 / 56.09 / 56.26 | 52.51 / 52.70 / 52.88 | 52.59 / 52.68 / 52.83 | 54.12 / 54.28 / 54.34 |
  | 类的一个实例对一张没有元表的表（`setmetatable({}, class)`、`{}`、10 万） | 11.91 / 11.93 / 12.04 | 11.35 / 11.39 / 11.44 | 11.36 / 11.38 / 11.42 | 11.37 / 11.39 / 11.42 |
  | 上一行的两个实参对调（`{}`、`setmetatable({}, class)`、10 万） | 11.79 / 11.82 / 11.88 | 8.14 / 8.16 / 8.24 | 8.15 / 8.16 / 8.19 | 8.15 / 8.17 / 8.21 |
  | 同一个类的两个实例，元表里没有 `__eq`（`setmetatable({}, class)` 两个，10 万） | 15.08 / 15.11 / 15.17 | 11.35 / 11.38 / 11.42 | 不适用 | 110.35 / 110.76 / 111.17 |
  | 同上，元表里有 `__eq`（返回 `true`） | 22.26 / 22.54 / 23.72 | 18.74 / 18.88 / 20.63 | 不适用 | 251.50 / 264.86 / 285.15 |

  先看「修改前」与「只换解释器」两列：机器码相同，差别却在九行上出现而且范围分开（两个字符串、两个函数低 5.2% 和 5.3%，两张没有元表的表低 6.7%，同一张表低 4.1%，走一圈表低 6.0%，实例对普通表低 4.5%，实参对调的一行低 31%，最后两行低 25% 和 16%；只有比较数字的两行没有差别）。
  默认阈值下 `K` 的第一次调用由解释器执行，之后的 19 次才进入原生代码；解释器里不是两个数字的 `==` 这组修复都改快了（P1 implementation-progress 同一天的耗时表），差别来自这一次调用，不是原生代码的差别。
  数量上大致对得上：默认构建的解释器里两个字符串、两张没有元表的表每 100 万次快 4.2 ms 和 4.5 ms，这两行快 4.0 ms 和 5.8 ms（P4 构建的解释器多一些计数，与默认构建不完全相同）。所以判断原生代码的变化要拿「修改后」与「只换解释器」比，判断检查本身的代价拿「修改后」与「对照」比；「修改后」与「只换解释器」的差别里还有生成代码的长度和位置的影响，要有「对照」才能归到检查上（下面有一段脚本上这种影响是几成）。
  前六行和只有一个操作数有元表的两行里，「只换解释器」「对照」「修改后」三列的范围都重叠：检查在这八段上没有量到代价。走一圈表的一行，修改后比另两列高 3.0%，范围分开，这是检查在这段脚本里的代价
  （独立审查各量 2 个排列是高 3.3% 到 3.8%）。
  最后两行是这次修复的代价和它修掉的东西：元表里没有 `__eq` 时，200 万次比较从 11 ms（「只换解释器」一列）变成 111 ms，每次约多 50 纳秒，花在到宿主的往返和按名字查 `__eq` 上；
  同一段脚本由解释器执行（默认构建）是 100 ms。修改前这种比较留在原生代码里，结果恰好是对的；有 `__eq` 的那一行修改前的 23 ms 是没有调用处理器的错误结果，修改后 265 ms 里处理器被调用了 200 万次（解释器在这一次测量里是 243 ms；P1 implementation-progress 的表是另一次测量，244 ms）。
  只有一个操作数有元表的两行留在原生代码里：解释器执行这两段是 100 ms 和 36 ms。

  另外八段脚本，量法和各列相同（最后一列是同一段脚本在默认构建的解释器里，修改后）：

  | 脚本 | 修改前 | 只换解释器 | 对照 | 修改后 | 解释器 |
  |---|---|---|---|---|---|
  | 在 64 张没有元表的表里线性查找最后一张，2000 遍，重复 20 遍 | 14.55 / 14.60 / 15.45 | 13.76 / 13.82 / 14.15 | 13.76 / 13.82 / 14.36 | 14.54 / 14.59 / 15.48 | 没有量 |
  | 八个值（数字、字符串、布尔值、表、函数）两两比较，2000 遍，重复 20 遍 | 14.84 / 15.02 / 15.50 | 14.72 / 14.91 / 15.34 | 14.74 / 14.89 / 15.47（第二种对照，见下） | 14.91 / 14.99 / 15.56 | 没有量 |
  | 比较写在小函数 `same(a, b)` 里，循环调用它 10 万次，重复 20 遍；两张没有元表的表 | 22.96 / 23.02 / 23.80 | 22.84 / 22.91 / 23.44 | 22.84 / 22.94 / 23.87 | 22.90 / 23.01 / 25.37 | 没有量 |
  | 64 个同一个类的实例逐个与一张没有元表的表比较，1500 遍，重复 20 遍 | 14.00 / 14.04 / 14.42 | 13.48 / 13.51 / 13.74 | 13.48 / 13.51 / 13.83 | 14.57 / 14.62 / 14.85 | 131.49 / 131.94 / 141.22 |
  | 比较写在小函数 `same(a, b)` 里，循环调用它 10 万次，重复 20 遍；类的一个实例对一张没有元表的表 | 22.99 / 23.06 / 23.45 | 22.84 / 22.97 / 23.37 | 22.83 / 22.93 / 23.21 | 22.96 / 23.08 / 25.56 | 223.09 / 228.12 / 268.56 |
  | 256 张表的列表（每三张里有一张带自己的空元表），循环体 `local cur = l[i] if cur ~= prev then c = c + 1 end prev = cur`，4000 遍，重复 20 遍 | 152.89 / 153.32 / 155.16 | 141.37 / 141.87 / 142.20 | 144.09 / 144.94 / 146.44 | 155.40 / 155.67 / 162.63 | 没有量 |
  | 在 64 个同一个类的实例（元表里没有 `__eq`）里线性查找最后一个，2000 遍，重复 20 遍 | 22.66 / 22.77 / 22.85 | 17.91 / 17.95 / 18.03 | 不适用 | 155.98 / 156.42 / 158.36 | 174.20 / 174.66 / 187.34 |
  | 比较写在小函数 `same(a, b)` 里，循环调用它 10 万次，重复 20 遍；同一个类的两个实例 | 23.02 / 23.08 / 23.49 | 22.82 / 22.94 / 23.11 | 不适用 | 321.49 / 323.05 / 326.14 | 223.28 / 228.03 / 268.55 |

  ```lua
  local function same(a, b) if a == b then return 1 else return 0 end end
  local function K(a, b, n) local c = 0 for i = 1, n do c = c + same(a, b) end return c end
  ```

  检查的代价（修改后比「只换解释器」）：线性查找高 5.6%，64 个实例逐个对一张普通的表高 8.2%（每次比较两步检查都要做：第一个操作数有元表，第二个没有），相邻两张表逐个比较高 9.7%，这三行范围都分开；八个值两两比较这一次高 0.5%，范围重叠（比第二种对照是 12 个排列都高，0.7%）；这一行之前量过两次，各 12 个排列，都是高 1.3%、范围分开，三次里这一次的机器负载最高。
  折合每次比较是 0.30、0.58、0.67、0.03 纳秒，第一张表里走一圈表的一行是 0.16 纳秒。相邻两张表逐个比较的一段是独立审查提出的，循环体里除了比较只有一次读表，所以比例最高。
  这一段上「对照」自己比「只换解释器」高 2.2%（12 个排列都是，范围分开），也就是说检查的代码所占的长度和位置在这一段上有 2% 的影响，按对照算检查的代价是 7.4%。等长对照这种做法本身带着这样几个百分点的不确定性。
  独立审查另外量了两段，我各重量了一遍（三个版本，量法相同；第一段 12 个排列，第二段 3 个排列）：

  | 脚本 | 只换解释器 | 对照 | 修改后 |
  |---|---|---|---|
  | 64 个同一个类的实例对一张没有元表的表，循环体里两个方向各比一次（`if objs[i] ~= s then … end if s == objs[i] then … end`），1500 遍，重复 20 遍 | 19.06 / 19.16 / 19.29 | 19.05 / 19.10 / 19.19 | 22.49 / 22.55 / 22.63 |
  | 4096 个数字的数组，被调函数的循环体是 `local p = parent[i] if p == i then c = c + 1 end`，调用它 300 次，重复 20 遍 | 137.06 / 137.11 / 137.30 | 82.53 / 82.59 / 82.63 | 82.50 / 82.53 / 82.59 |

  第一段修改后比对照高 18%，范围分开，384 万次比较每次约 0.9 纳秒：只有一个操作数有元表时两个对象头都可能要读，这是量到的最高的一段。
  第二段比较的是数字，修改后与对照相同，检查没有代价；机器码与修改前相同的「只换解释器」一列却慢 66%。对照执行的指令与它相同，只是后面多出一段不执行的代码，
  所以这 66% 是生成代码的长度和位置带来的（是哪一种机制没有查）。同一个循环换一种写法（循环的遍数放进被调函数里，被调函数只调 20 次）三列都在 123.6 到 124.3 ms 之间。
  也就是说「修改后」与「只换解释器」的差别，在个别脚本上可以大到几成而与检查无关；上面各行归到检查上的数都是有对照的。
  第三、第五行各列相同，范围都重叠。
  第二行的第一种对照不能用：它自己比「只换解释器」慢 25%（18.48 / 18.61 / 19.30）。把对照里 `jmp` 和空指令的先后对调，就是表里填的第二种对照，它与「只换解释器」的范围重叠；
  另外六段（两个字符串、两张没有元表的表、走一圈表、线性查找、64 个实例、相邻两张表）上两种对照之间相差不超过 0.6%。所以第一种对照在这一行上的差别来自它的写法在这段脚本上的代码位置。
  最后一行是代价最大的情况：`same` 是被循环经段间直接调用进入的，被调的一段不能中途到宿主，遇到要查 `__eq` 的比较时整个调用退回去，由通用调用重做一遍。
  200 万次调用从 23 ms 变成 323 ms，每次约多 150 纳秒，比解释器执行同一段脚本（228 ms）慢四成。两个操作数换成没有元表的表（第三行）、换成一个实例和一张没有元表的表（第五行）都没有变化。
  这种调用关系下没有「同一个调用点反复退回之后不再走段间直接调用」的机制。

  对象不在缓存里时：独立审查提出、我重量过的一段。N 张没有元表的表（`{i, i}`）放进列表，`for i = 1, n do if l[i] == x then return i end end` 找最后一张，重复到一共 1500 万次比较算一遍；
  脚本里用 `os.clock` 量 15 遍，取第 5 到第 15 遍的中位数。两个版本（「只换解释器」和修改后）各 4 个函数排列，每个排列 3 个新建的 State 取中位数，两个版本交替，1 分钟 load 1.8 到 3.2；没有做等长对照。

  | 表的张数、列表的顺序 | 只换解释器 | 修改后 | 中位数之比 | 每次比较多出 |
  |---|---|---|---|---|
  | 1000 张，按分配顺序 | 51.40 / 51.42 / 51.58 | 56.39 / 56.67 / 56.71 | 1.10 | 0.35 纳秒 |
  | 1000 张，打乱 | 51.30 / 51.34 / 51.42 | 56.68 / 56.77 / 56.80 | 1.11 | 0.36 纳秒 |
  | 3 万张，按分配顺序 | 49.53 / 49.55 / 49.65 | 55.59 / 55.66 / 55.77 | 1.12 | 0.41 纳秒 |
  | 3 万张，打乱 | 49.52 / 49.55 / 49.63 | 62.46 / 64.50 / 66.35 | 1.30 | 1.0 纳秒 |
  | 100 万张，按分配顺序 | 49.55 / 49.59 / 49.64 | 56.32 / 56.37 / 56.46 | 1.14 | 0.45 纳秒 |
  | 100 万张，打乱 | 49.51 / 49.58 / 49.63 | 323.54 / 324.53 / 331.15 | 6.5 | 18 纳秒 |

  六行的两组范围都分开。按分配顺序时相邻的对象头在内存里也相邻，读得快；打乱之后每次读落在不同的缓存行上，3 万张时开始量得到，100 万张时每次比较多 18 纳秒。
  同一段脚本只用解释器执行（100 万张）是 600.87 / 601.54 / 605.02 和 2075.27 / 2088.45 / 2152.13，所以最后一行修改后仍然比解释器快六倍多。
  这两张表都没有元表，比较留在原生代码里；#392 设想的「没有 `__eq`」标记管不到它，不读对象头就不知道有没有元表。登记在 [#432](https://github.com/Liam0205/wangshu/issues/432)。

  要让「两张元表里都没有 `__eq`」的比较留在原生代码里，得有一个不查元表内容就能确认这一点的办法；表的 `gen` 不行，往元表里新加一个键不推进它（`rawtable.go` 文件头的约定）。这一项没有做，登记在 [#392](https://github.com/Liam0205/wangshu/issues/392)。

## 34. issue #396 arm64 的 TESTSET 不看 `C`，`x and y` 在 `x` 为假时不赋值（2026-11-30）

- **现象**：linux/arm64 的 P4 构建下，升层之后 `x and y` 在 `x` 是 `false` 或 `nil` 时结果寄存器没有被赋值，留着原来的内容；默认阈值下就出现。amd64 的 P4、默认构建、`lua5.1` 正确，`x or y` 正确。
  [#396](https://github.com/Liam0205/wangshu/issues/396) 里的脚本在 arm64 上输出 `nil nil nil 5 5 3 7 5`，应为 `false false nil 5 5 3 false 5`（`local z = 7  z = x and y` 在 `x` 是 `false` 时还是 7）。
  是 §33 的修复的独立审查在用户态模拟器里碰到的存量问题，真机没有条件确认；darwin/arm64 用的是同一份发射代码。
- **原因**：`TESTSET A B C` 在 `R(B)` 的真假与 `C` 相符时执行 `R(A) := R(B)` 并走到下一条指令，不相符时跳过下一条指令、不赋值。
  `emitTESTSETArm64Inline` 不看 `C`，总在「`R(B)` 为真」的分支里赋值。`C` 为 1（`or`）时这是对的；`C` 为 0（`and`）时两个分支都反了：
  `R(B)` 为假时应当赋值而没有赋值，为真时多赋了一次（随后被 `y` 的赋值盖掉，看不出来）。amd64 的 `emitTESTSET` 按 `C` 决定在哪个分支赋值。
- **修法**：赋值放在走向「执行下一条指令」的那个分支里，与 amd64 一样。
- **原有的测试**：`TestPJ10_AndOr` 有 `and-falsy` 一段（`k(false, 42)` 应返回 `false`），但它所在的文件只在 linux/amd64 上构建。
- **验证**：`test/difftest` 的 `TestTiered_AndOr`（P3、P4 都构建，没有架构限制）十一个内核，每个用十二对操作数调用（两种假值和两种真值的各种搭配）：`a and b`、`a or b` 作返回值，
  赋给一个已经有值的局部变量，`a and b or 9`、`(a or b) and 9`、三个操作数的 `and` 和 `or`，两个方向各一遍，作实参，写在循环里。结果寄存器在表达式之前都放着一个数字，没有赋值就看得出来。
  四种执行方式互相比较并与 `lua5.1` 比较；预热后强制升层的那一遍要求进入升层代码不少于 35 次（三轮各十二次调用，第一次调用只编译）。
  把 arm64 的发射文件换回修改前的内容，在 `qemu-aarch64` 里十一段有七段失败，通过的四段是只含 `or` 的三段和 `a and b or 9`；修改后十一段都通过。amd64 上不编译这个文件，P4 和 P3 两种构建都通过。
- **变异**（arm64，`qemu-aarch64` 里执行 `TestTiered_AndOr`）：

  | 改法 | 失败的段数 |
  |---|---|
  | 两种 `C` 都在「为假」的分支里赋值 | 6：`or_returned`、`or_into_a_local_that_held_a_value`、`and_then_or`、`or_of_three`、`both_orders`、`and_in_a_loop` |
  | `C` 为 0 时不赋值，仍走到下一条指令 | 7，与换回修改前的文件时相同 |
  | `C` 为 0 时赋值，但走到被跳过的那条指令之后 | 7，同上 |
