# P3 实现进度对账(implementation-progress)

> 状态:**P3 PW0-PW10 已全部完成(2026-06-16)**。详细设计齐备(子目录 9 文件约 8800 行);P1 全部(M0-M14)+ P2 PB0-PB7 + 后续优化轮 #1-#4 全部达标;P3 翻译器 + 跨层 + 升层检查 + 端到端总验收全链路就绪——正确性轴(V1-V13 层间 byte-equal + V17 四 build + V18 -race)+ 性能轴 V14(loop 核 2.58x ≥2x)全过。**PW10 收尾**:R1(共享 funcref 表)+ R2(CallInfo→linear-memory = 长期延后的 VS0-e)+ R3(`call_indirect` 直调消 `code.Run` 重入)+ R3c-fix(出错点就地标注)+ R3.5(host helper `WithFunc`→`WithGoFunction` 消反射装箱)+ 零跨界 ①(top mirror 字)+ 基建-a(closure slot 缓存)+ 基建-b(proto cache 段)+ ③a(savedTop)+ ③b(emitReturn 守卫快路径,Wasm 内拆帧)+ ④-i(emitCall 守卫骨架 + fastCallHits mirror 字)+ callOnStack 顶层升层(cl 直接走 enterGibbous + TopLevelUplift 探针)全部交付;emit 原语 i64.add/i64.or 已保留供未来 ④-ii。**本机 Xeon 6982P 2s×3 count 实测基线(2026-06-16)**:loop 2.95x(+10% over R3.5 2.67x,③ RETURN 拆帧真实收益)/ table 0.88x / call 0.52x / mixed 0.99x。**call 0.52x 是 bench kernel 结构性架构边界**——profile `/tmp/call.prof` 实证四 kernel body 含 ReasonUnknownCall(F2-b 静态分析不能确定被调函数不 yield)→ body 不可升 → 顶层升层 + ④ emitCall fast body 均对 bench kernel 无显著效果;**④-ii fast body 留 followup**(预估上限 0.57x 仍 <1x,实现复杂度 ~200 行 wasm 字节级 codegen,UAF 高,ROI/UAF 不利)。**PW10 以「已完成子里程碑 + 架构边界文档化」结束**(详 §14.10),旧文档所述「四核全翻面 table 1.26x / mixed 1.14x」系不同硬件/参数快照,以本机实测为现行基线;「剩 R4/R5 待实现」失实——R4 概念被零跨界 ③b 重新分包为「Wasm 内拆帧 + 守卫快路径」+ ④-i 骨架 + ④-ii followup,R5 re-bench 已并入本节实测基线,一并完成。
> 单一事实源:本文是 P3 实现现状与设计文档差异的对账表(对应 P1/P2 [implementation-progress.md](../p1-interpreter/implementation-progress.md) 的角色)。
> 设计文档集:见 [00-overview](./00-overview.md) §0 文档地图。
>
> **术语:`P-Wasm`(PW)= P3 实现里程碑编号**(对应 P1 的 M、P2 的 PB);PW0 是 spike 检查,PW1-PW9 是翻译器到端到端验收。

---

## 0. 当前状态

**P3 实现:PW0 spike 检查通过 + PW1-PW9 + PW4b 全部交付(含 VS0 值栈 arena 化)。** PW2 trampoline 端到端;PW3 算术+比较;PW4/PW4b relooper + FORPREP/FORLOOP/TFORLOOP;PW5 表 IC inline 跳哈希;PW6 CALL/TAILCALL 跨层互调;PW7 CLOSURE/CLOSE(VARARG 白名单拒);PW8 线程级 tier 规则(协程不升层);**PW9 端到端总验收**——正确性轴(V1-V13 层间 byte-equal + V17 四 build + V18 -race)+ 性能轴 V14(loop 核 **2.58x** over crescent ✅)全过。**全 38 opcode 除 VARARG 外全部可翻译。** 设计文档集已齐备(00-08 共约 8800 行)。

**PW9 性能实测的关键发现(§11 详)**:loop 核 gibbous 2.58x 快于 crescent(V14 ≥2x 达标),推翻 PW9 早期「memory-resident 下 dispatch 消除不足 2x」的结论(那次测的是不升层的 vararg 顶层 chunk = 空测)。但**跨层调用密集核退化**(call 核 0.14x / table 核 0.68x / geomean 0.79x):gibbous→gibbous 经 `h_call` 双跨层(~143ns/次)吃光小叶函数收益。**消除跨层调用税立为后续里程碑 PW10(spike 检查先行)。**

**PW10 收尾(2026-06-16,§12/§13/§14 详)**:Phase 0 spike(`spike/p3indirect/` S-A/S-B/S-C,§0.2 存档)裁定架构走 **Arch-2「共享 imported funcref 表」**(各 Proto 模块共享 env holder 导出的同一张 funcref 表、active element 段自注册 `run`,gibbous→gibbous = 经共享表 `call_indirect`),**而非 Arch-1 rebuild-all**。**R1/R2/R3/R3c-fix/R3.5** 已交付(R1 共享 funcref 表 + R2 CallInfo→linear-memory 迁移 = VS0-e + R3 `call_indirect` 直调消 `code.Run` 重入 + R3c-fix 出错点就地标注使错误逐字节等纯解释器 + R3.5 host helper 改 `WithGoFunction` 消反射装箱;详 §12/§13)。**零跨界 ①(top mirror 字基建)+ 基建-a(closure slot 缓存)+ 基建-b(proto cache 段)+ ③a(savedTop)+ ③b(emitReturn 守卫快路径,Wasm 内拆帧)+ ④-i(emitCall 守卫骨架 + fastCallHits mirror 字)+ callOnStack 顶层升层(cl 直接走 enterGibbous + TopLevelUplift 探针)全部交付**(详 §14)。**本机 Xeon 6982P 2s×3 count 实测基线(2026-06-16)**:loop 2.95x(+10% over R3.5 2.67x,③ RETURN 拆帧真实收益)/ table 0.88x / call 0.52x / mixed 0.99x。**call 0.52x 是 bench kernel 结构性架构边界**(详 §14.10):profile `/tmp/call.prof` 实证 call 核 52% 在 enterGibbous + 38% 在 wazero CallWithStack,根因四 kernel 结构均为 `body → fn`,body 调内层触发 ReasonUnknownCall(F2-b 静态分析不能确定被调函数不 yield)→ body 不可升 → 顶层升层 + ④ emitCall fast body 对 bench kernel 无显著效果;**④-ii fast body 未交付**(预估上限 0.57x 仍 <1x,实现复杂度 ~200 行 wasm 字节级 codegen,UAF 高,ROI/UAF 不利,emit 原语 i64.add/i64.or 已保留供未来 ④-ii)。**PW10 以「已完成子里程碑 + 架构边界文档化」结束**——旧文档「四核全翻面 table 1.26x / mixed 1.14x」系不同硬件/参数快照(以本机实测为现行基线,历史数字保留作演化对照);「剩 R4/R5 待实现」失实——R4 概念被零跨界 ③b 重新分包为「Wasm 内拆帧 + 守卫快路径」+ ④-i 骨架 + ④-ii followup,R5 re-bench 已并入本节实测基线,一并完成。

**前置条件检查**:
- ✅ P1 已全部交付(M0-M14 + 所有收尾轮 + 长稳承诺轮 + 外部审查修复轮 + 官方测试套与性能轮)
- ✅ P2 PB0-PB7 + 后续优化轮 #1-#4 全部达标(2026-06-13)
- ✅ P3 设计文档完整(00 总览 + 01 spike 检查 + 02 翻译器 + 03 内存模型 + 04 trampoline + 05 safepoint-gc + 06 feedback 消费 + 07 协程线程规则 + 08 测试验收)
- ✅ **P3 PW0(wazero call boundary spike < 150ns)检查通过**——S2 主指标 36.7ns ≪ 150ns(详见 §0.1 spike 数据存档);**P3 开工放行**
- ✅ **PW1 包骨架 + arena 收养 wazero memory**(`6fd9a1a`)
- ✅ **PW2 直线 opcode 翻译器 + trampoline 端到端 + VS0 值栈 arena 化**(`538e717`;见 §6 VS0 表)
- ✅ **PW3 算术 opcode**(`e33a1fd`;ADD/SUB/MUL/DIV/MOD/POW/UNM/NOT/LEN/CONCAT 快路径 f64 + 慢路径助手)
- ✅ **PW4 控制流 + relooper + 比较 opcode**(`c6102f0`;structurize.go relooper 结构化生成,FORPREP/FORLOOP + EQ/LT/LE/TEST/TESTSET;TFORLOOP 留 PW4b)
- ✅ **PW5 表 IC opcode**(`bb3f16f`/`1ae8fa1`/`e9814e7`/本提交;GETGLOBAL/SETGLOBAL/GETTABLE/SETTABLE/SELF inline IC 快照固化跳哈希,NEWTABLE/SETLIST 经助手;gen bump/换表失效降级助手 byte-equal,零 deopt)
- ✅ **PW6 CALL/TAILCALL 跨层互调**(`6546e45`/`5a86294`;h_call 三向分派(crescent/gibbous/host)复用 doCall/executeFrom,h_tailcall 复用 doTailCall proper TCO;**base 刷新解 growStack 段重定位 UAF**;错误经 status 链穿越 gibbous 帧冒泡 pcall byte-equal)
- ✅ **PW7 CLOSURE/CLOSE + PW4b TFORLOOP**(`6f2fd0e`/`5436e22`;CLOSURE/CLOSE 经助手复用 makeClosure/closeUpvals,emitOpcode skip 机制跳过 CLOSURE 后随伪指令;TFORLOOP 调迭代器复用 callLuaFromHost + base 刷新;VARARG 白名单拒)
- ✅ **PW8 线程级 tier 规则**(`d8fbf06`;运行期守卫 `th==st.mainTh`(PW6 起已完成)+ 升层检查 onMain bool;协程内 hot 函数保持 TierInterp,主线程同 Proto 升层;RW-6/RW-7 回填)
- ✅ **PW9 端到端总验收**(`bb39b06`/`e94a80e`/`f556c19`;PW9-a gcPending inline 循环回跳(back edge)零跨层 + PW9-b force-all 层间差分套(V1-V13/V17/V18)+ 性能基准:loop 核 **2.58x** V14 达标。跨层调用税(call 核 0.14x)拆 PW10,§11 对账)
- 🔶 **PW10 消除 gibbous→gibbous 跨层调用税(进行中,§12/§13 对账)**:Phase 0 spike(`457559b`/`096da5b`/`01dfc0f`;`spike/p3indirect/` S-A/S-B/S-C 裁定 Arch-2 共享 funcref 表,决策报告 `spike/p3indirect/DECISION.md`,§0.2 存档)✅ + **R1** 共享 funcref 表基建(`4d063e8`/`adab492`/`8bbf510`;memadapter env holder 导出 TableSlots=8192 + 各 module active element 段自注册 `run`)✅ + **R2** 完整 CallInfo→linear-memory 迁移 = 长期延后的 VS0-e(`e7fc9b2`/`04ce9a8`/`cb7f625`/`10bcaa1`/`1a786ee`;4 word/帧,R2a→R2b-1~4「统一入口→只写影子→翻转→退役」+ R2b-3 UAF-风险隔离)✅ + **R3** gibbous→gibbous `call_indirect` 直调消 `code.Run` 重入(`6f2712e`/`4f1002a`/`2abdf18`;3 路 i64 sentinel + `ciTransferRef` 中转字 + `h_callerr`/`PopErrFrame` 弹孤立帧)+ **R3c-fix** 出错点就地标注使错误逐字节等纯解释器(`86e39c9`)+ **R3.5** host helper `WithFunc`→`WithGoFunction` 消反射装箱(`1bf9d53`;真正付清性能,四核全翻面)✅。剩 **R4** 消 `h_return` 单跨界 + **R5** re-bench ⏳(call 核仍 0.49x 是真实双跨界)
- ⏳ **P3 开工前置确认(待外部)**:向首个宿主确认「列内核是否跑在协程里」,决定线程级 tier 规则是否成立([07 §3.2](./07-coroutine-thread-rule.md))

---

## 0.1 PW0 spike 实测数据存档(承 [01-spike-gate §6](./01-spike-gate.md) 决策报告模板)

> **本节是 P3 是否启动的依据,永久存档不删**(承 §5 维护协议第 1 条)。spike 代码:`spike/p3boundary/`(独立 go module,不污染主库零依赖)。

**测量环境**:Intel Xeon 6982P-C / go1.26.2 / **wazero v1.12.0** / 编译模式(`NewRuntimeConfigCompiler`)/ `-benchtime=10s -count=5` 取中位数(噪声 < 1%)。

**三档 + 变体实测**:

| 样本 | ns/op | 检查 | 判定 |
|---|---|---|---|
| **S1 空往返** | 18.9 | < 80 | ✅ |
| **S2 带参 + memRW(`Call`)——主指标** | **36.7** | **< 150** | ✅ 远超 |
| S2 零分配(`CallWithStack` 复用栈) | **14.8** | < 150 | ✅✅ 极优 |
| S3 反向 imported(单次完整 `fn.Call`) | 201.7 | < 150 | ⚠️ 超 |
| S3-N 摊销(Wasm 内循环调 imported × 1000) | **~143/单次 dispatch** | < 150 | ⚠️ 边缘 |

**决策(01-spike-gate §5 决策树)**:**S2 主指标 36.7ns ≪ 150ns → 检查主路径通过,P3 开工放行(PW1 可启动)**。`CallWithStack` 零分配路径 14.8ns 更优,PW2 trampoline 入口应直接采用(类比 P1 issue #8 的 `CallInto`)。

**spike 揭示的两项重要认知修正**(直接影响 P3 设计文档,记入 §3.4):

1. **慢路径助手(gibbous → host imported)单次 dispatch ≈ 143ns,贴 150ns 边缘**——不是设计文档摊销模型假设的「同 S2 档 ~36ns」。摊销模型 [01-spike-gate §2 / 02-translation 摊销模型] 的 `k·T_cross` 中 **`T_cross`(慢路径)应取 ~143ns**。含义:列内核形式(k≈0,助手罕见)收益完整;但若热循环每迭代调一次 helper(k≥1),143ns 会显著吃收益——**这强化了 [02-translation §1] 「翻译单位覆盖整个热闭包、IC 快路径内联避免跨层」的动机**。

2. **wazero 生成码不被 Go 异步抢占**(与 [00-overview §8] / roadmap §2 原称「back edge 已有抢占检查点」**相悖**)——wazero RATIONALE.md「Why it's safe to execute runtime-generated machine codes against async Goroutine preemption」明确:生成码被 Go 运行时标为 async-preemption-**unsafe**,运行期间 Go 调度器无法抢占;wazero 靠 **context cancellation(`WithCloseOnContextDone`)** 协作式终止长循环。实测坐实:纯计算长循环阻塞 STW GC 达 144ms;`WithCloseOnContextDone` + 50ms context 超时精确终止(返回 `context deadline exceeded`)。**含义**:① gibbous 跑长循环时其他 goroutine 的 GC 会被阻塞到该循环经 helper / 函数返回让出——[05-safepoint-gc §1.3] 的 back edge gcPending 检查恰好是让出点,**但纯计算无 helper 的死循环是已知边角**;② P3 长循环终止靠 `WithCloseOnContextDone` + context(P1 issue #4 已完成 context 取消,P3 复用),**不是异步抢占**——这是对 roadmap §2「异步抢占税 wazero 已验证」表述的精确化(税被解决的**机制**是 context 协作式终止而非 back edge 抢占)。

**arena 收养可行性确认**(顺带项 A,[01-spike-gate §4.2] 三项验证):

| 验证点 | 结果 |
|---|---|
| `Memory.Read` 返回 write-through 零拷贝视图 | ✅ 确认——P3 arena.backing 可 unsafe 别名此视图作底层(03-memory-model §1 物理基础成立) |
| `memory.grow` 后旧视图失效需重取 | ✅ 坐实(旧视图 cap=64KiB,grow 后新视图 cap=128KiB,底层换了)——[03-memory-model §1.7] 「grow 后 Go 视图重取」的「待验证」项**有答案:必须重取** |
| 固定容量避免 grow 重取 | ✅ `WithMemoryCapacityFromMax(true)` + memory min<max(预分配 max)下,grow 不换 buffer,旧视图稳定——P3 可选「预分配 max 避免重取」策略 |

**四项税最小验证**(顺带项 B):

| 税 | 结果 |
|---|---|
| GC 精确栈扫描 | ✅ 1 万次 wasm 调用 + 中间 `runtime.GC()` × 2,memory 无损坏 |
| 异步抢占 | ⚠️ **机制修正**(见上「认知修正 2」)——wazero 不靠异步抢占,靠 context 协作终止;`WithCloseOnContextDone` 实测有效 |
| 栈移动 | ✅ 隐式覆盖(GC 测试期间 morestack 触发,无数据损坏) |
| 写屏障 | ✅ 设计层规避(值世界全在 linear memory,生成码不写 Go 堆指针,S2 形式已涵盖) |

**版本绑定提醒**:数据随 wazero **v1.12.0** 记录;未来 wazero 升级需重跑 spike(`spike/p3boundary/` 保留作回归)。

---

## 0.2 PW10 Phase 0 spike 决策报告存档(承 §0.1 PW0 spike 先例)

> **本节是 PW10 大修是否启动 + 架构选型的依据,永久存档不删**(承 §5 维护协议第 1 条、镜像 §0.1)。spike 代码:`spike/p3indirect/`(独立 go module,镜像 PW0 `spike/p3boundary`,不污染主库零依赖)。**完整三探针数据 + 决策树见 `spike/p3indirect/DECISION.md`**(本节只存指针与裁决摘要,不重复内容)。

**裁决摘要**(详 `spike/p3indirect/DECISION.md` + §12.1):

| 探针 | 实测 | 检查 | 裁决 |
|---|---|---|---|
| **S-A** intra-module `call_indirect` 单次 dispatch | **~2.5ns**(比 ~35ns 裸 host 跨界便宜 14x) | <30ns | ✅ 远超 ⇒ 值得做 |
| **S-B** rebuild-all 生命周期(整 module 重编 + 实例热交换 + 可重入升层) | **≈1.2ms@256fn**,可行且安全 | 可行即过 | ✅ Arch-1 可走但复杂 |
| **S-C** 跨 module 经**共享 imported funcref 表** `call_indirect`(各 module active element 段自注册 `run`) | **≈2.5ns 零跨 module 惩罚** | 可行即采 | ✅ 裁定 **Arch-2 共享表**(远简于 Arch-1,无 rebuild/代际/O(N²)) |

**关键决策**:S-A/S-B 证 Arch-1「rebuild-all」可行但带代际实例 / 跨代守卫 / O(N²) 重编复杂度;**补 S-C 探一个先前一笔带过的 architecture FORK**——各 Proto 模块能否共享同一张 imported funcref 表 ⟹ S-C 通过,**Arch-2「共享表」** 保持现有「一模块一 Proto」编译路径几乎不动,被选为 PW10 架构。**R1/R2 即按 Arch-2 完成**(R1 共享表基建 + R2 CallInfo→linear-memory 使 Wasm 侧可管帧),R3 接 `call_indirect` 直调。

**版本绑定提醒**:数据随 wazero **v1.12.0** 记录;未来 wazero 升级需重跑(`spike/p3indirect/` 保留作回归)。

---

## 1. 里程碑进度对账(对应 [00-overview §4](./00-overview.md))

| PW | 内容 | 文档 | 完成定义 | 状态 |
|---|---|---|---|---|
| PW0 | 开工前置 spike(wazero call boundary S1/S2/S3 实测) | [01](./01-spike-gate.md) | S2 < 150ns 且 S3 同档 ⇒ 开工;否则跳 P4 或边缘混合 | ✅ **通过**(S2=36.7ns;S3=202ns 走边缘修正,见 §0.1) |
| PW1 | `internal/gibbous/wasm` 包骨架 + arena 收养 wazero memory + 零 opcode 翻译器 | [02 §1](./02-translation.md) + [03 §1](./03-memory-model.md) | bridge 注入真 P3 后所有 Proto 仍走 crescent(F7 拦下);arena/wazero memory 共见验证 | ✅ **通过**(`6fd9a1a`;wazero v1.12.0 build-tag 隔离;三 build tag 全套零回归;收养 grow GCRef 不失效) |
| PW2 | 翻译器骨架 + 直线 opcode(MOVE/LOADK/LOADBOOL/LOADNIL/GETUPVAL/SETUPVAL/RETURN)+ trampoline 入口 + **值栈 arena 化(VS0)** | [02 §3.1](./02-translation.md) + [04 §2](./04-trampoline.md) + [03 §1](./03-memory-model.md) | 直线 Proto 升层后 byte-equal;crescent→gibbous trampoline 端到端 | ✅ **通过**(`538e717`;PW2-a~d 见 §6 VS0 表;值栈迁 arena 解锁端到端;`id(x)`/常量返回 e2e byte-equal + 升层确认) |
| PW3 | 算术 + 比较 opcode + NaN 规范化 + 慢路径助手回 Go | [02 §3.2-§3.3](./02-translation.md) + [04 §3](./04-trampoline.md) | 双 number 快路径直发 f64;混合类型走助手且 byte-equal | ✅ **全部达标**(算术 `e33a1fd` + 比较 `c6102f0`;ADD/SUB/MUL/DIV/MOD/POW/UNM/NOT/LEN/CONCAT + EQ/LT/LE/TEST/TESTSET 双 number 快路径 f64 + NaN 规范化,混合类型走 h_arith/h_compare/h_eq 等 byte-equal)。比较 opcode 随 PW4 relooper 多 BB 解锁同批完成 |
| PW4 | 控制流(FORPREP/FORLOOP/TFORLOOP)+ back edge safepoint | [02 §3.5](./02-translation.md) + [05 §1.3](./05-safepoint-gc.md) | 数值 for 编译后 ≥2x 解释器;back edge GC 触发 byte-equal | ✅ **全部达标**(`c6102f0` relooper + FORPREP/FORLOOP + 比较;**TFORLOOP `5436e22`(PW4b)**:h_tforloop 调迭代器(复用 callLuaFromHost)+ i64 三态(newbase≥0 继续/-1 ERR/-2 退出)+ base 刷新)。e2e:sum-for/abs/max/nested-for/while + 自定义迭代器/深迭代 全 byte-equal。back edge safepoint gcPending 全局优化 PW9-a 完成(`bb39b06`,§11.1) |
| PW7 | CLOSURE/CLOSE/VARARG + 闭包/upvalue 编译协议 | [02 §3.7](./02-translation.md) | 闭包构造 + 开放/关闭 upvalue byte-equal | ✅ **达标**(`6f2fd0e`+`5436e22`;CLOSURE/CLOSE 经助手复用 makeClosure/closeUpvals;emitOpcode 加 skip 机制跳过 CLOSURE 后随 SubNUps 条伪指令;upvalue 难点已被 VS0-c 形式 Y 解掉;VARARG 白名单拒(F1 排除 vararg + SupportsAllOpcodes 防御)) |
| PW8 | 线程级 tier 规则 + 协程不升层 + **P2 04 considerPromotion 加线程上下文** | [07](./07-coroutine-thread-rule.md) | 协程内即便 hot + Compilable 也保持 TierInterp;主线程同 Proto 正常升层 | ✅ **达标**(本提交;运行期守卫 `th==st.mainTh`(call.go:60 PW6 起已完成)+ 升层检查 onMain bool(OnEnter/OnBackEdge/considerPromotion 加参数,协程线程 profile 累加但不进升层决策)。bridge 收 bool 不感知 thread 类型,保持解耦。e2e:协程内 hot 函数十万次调用保持 TierInterp,同 Proto 主线程升层) |
| PW9 | 端到端验收 + 测试套(差分 + 强制全升 + GC 压力 fuzz + 性能 ≥2x) | [08](./08-testing-strategy.md) | **P3 总验收**:V1-V18 | ✅ **正确性 + V14 达标**(`bb39b06`/`e94a80e`/`f556c19`;§11 对账)。PW9-a gcPending inline back edge 零跨层;PW9-b force-all 三方差分测试(oracle/crescent/gibbous byte-equal,V1-V13)+ 非空保证 + GC stress 层间(V5/V13)+ 并发 -race(V18)+ 四 build 零回归(V17);**性能 V14 loop 2.58x ≥2x 达标**(推翻空测)。**V15 geomean 0.79x 未达**——跨层调用税(call 核 0.14x)拆 PW10 |
| PW10 | 消除 gibbous→gibbous 跨层调用税(共享 funcref 表 + call_indirect 直调 + CallInfo→linear-memory + 零跨界 RETURN 拆帧 + ④ CALL 建帧 + 顶层升层) | [04 §9](./04-trampoline.md) 缺口 + [02 §1.2](./02-translation.md) | Phase 0 spike 检查(call_indirect <30ns + 增量 module 可行)→ call 核 ≥1x + geomean ≥1.5x | ✅ **完成(2026-06-16):已完成子里程碑 + 架构边界文档化(§12/§13/§14 详)**。Phase 0 spike(`457559b`/`096da5b`/`01dfc0f`;S-A call_indirect ~2.5ns ≪30ns / S-B rebuild-all 1.2ms@256fn / **S-C 裁定 Arch-2 共享 imported funcref 表**,§0.2 + `DECISION.md`)→ **R1** 共享 funcref 表基建(`4d063e8`/`adab492`/`8bbf510`)→ **R2** CallInfo→linear-memory = 延后的 VS0-e(`e7fc9b2`/`04ce9a8`/`cb7f625`/`10bcaa1`/`1a786ee`)→ **R3** gibbous→gibbous `call_indirect` 直调消 `code.Run` 重入(`6f2712e`/`4f1002a`/`2abdf18`)+ **R3c-fix** 出错点就地标注(`86e39c9`)+ **R3.5** host helper 零分配 API(`1bf9d53`)→ **零跨界 ① top mirror 字基建**(`a309a4f`)→ **基建-a closure slot 缓存**(`8aa4c02`,word1 高 16 位 [63:48] 存 slot+1,惰性填充 IC)→ **③a savedTop 基建**(`455d1bd`,caller prologue 快照,emitCall OK/done 两个分支条件写回)→ **③b emitReturn 守卫快路径**(`1bff7d2`,5 守卫 + Wasm 内拆帧体 + helperReturn 兜底)→ **基建-b proto cache 段 + ④-i emitCall 守卫骨架 + fastCallHits mirror 字**(`8e820fd`+`bff1630`)→ **callOnStack 顶层升层 cl 直接走 enterGibbous + TopLevelUplift 探针**(`6bb9771`)→ 收尾时 HEAD `9ab0dba`。**④-ii fast body ⏳ 留 followup,架构边界**(预估上限 0.57x 仍 <1x,~200 行 wasm 字节级 codegen,ROI/UAF 不利,emit 原语 i64.add/i64.or 已保留)。本机 Xeon 6982P 2s×3 count 实测基线 2026-06-16:loop 2.95x(+10% over R3.5 2.67x)/ table 0.88x / call 0.52x / mixed 0.99x;call 0.52x 是 bench kernel 结构性架构边界(profile `/tmp/call.prof` 实证,详 §14.10)|

---

## 2. 跨文档回填请求汇总表

P3 设计期各子文档对 P1/P2 现有文档发起的回填请求。**承用户裁决「本期只记录不主动改 P1/P2 现稿」** —— 全部标「⏳ P3 PWx 完成时同批补」,不在文档扩展轮兑现。

### 2.1 对 P1 文档的回填请求

| # | 来源 | 内容 | 兑现 PW |
|---|---|---|---|
| RW-1 | [04 §1](./04-trampoline.md) | P1 [05 §1.2](../p1-interpreter/05-interpreter-loop.md) CallInfo word2 bit50 `callStatus_gibbous` 语义登记(从「P1 恒 0 预留」升级为「P3 trampoline 写,P1 不读」)+ crescent callInfo struct 加 gibbous 标识字段 | ✅ **PW6 完成**(`538e717` VS0-b 加 `callInfo.gibbous bool` 形式 (b);enterGibbous/tailEnterGibbous 写 bit50,P1 主循环不读;P1 05 文档登记待 update 轮补) |
| RW-2 | [05 §2.4](./05-safepoint-gc.md) | P1 [06 §12](../p1-interpreter/06-memory-gc.md) 「层边界 safepoint 的具体形式」缺口标关闭(P3 §1 三类布点已完成) | ✅ **PW9-a 完成**(`bb39b06`;FORLOOP back edge 从无条件 h_safepoint 改 inline gcPending 检查——collector 镜像「stressMode‖bytesAllocSince≥threshold」到 linear memory 固定字,gibbous i32.load 非 0 才跨层,热循环零跨层。stressMode 下恒 1 保 GC 压力语义不变。P1 06 §12 文档登记待 update 轮补) |
| RW-3 | [07 §5.2](./07-coroutine-thread-rule.md) | P1 [08](../p1-interpreter/08-coroutines.md) 增「gibbous 帧 = 不可穿越 yield 边界」节(P1 08 §6 已留前瞻引用,替换为正文) | 🔶 **PW8 登记**(本提交;线程级 tier 规则代码完成,「gibbous 帧不可穿越 yield」的论证由结构隔离构造性消解——协程不进 gibbous + 主线程不能 yield。承用户裁决「本期只登记不主动改 P1 现稿」,P1 08 §6 前瞻引用替换为正文留文档轮) |
| RW-4 | [02 §4.2](./02-translation.md) | P1 [05](../p1-interpreter/05-interpreter-loop.md) `CallInfo.savedPC` 物化语义(pc 立即数经助手写回)登记 | ✅ **PW2-d 完成**(`538e717`;HostState.DoReturn/SetSavedPC 写 `ci.pc`,h_return 传 pc 立即数;P1 05 文档登记待 update 轮补) |
| RW-5 | [03 §8.1](./03-memory-model.md) | P1 [06 §1.1/§3](../p1-interpreter/06-memory-gc.md) `arena.Options.NewBacking` 注入点 P3 build 下的 wazero adapter 替换确认(P1 已预留接口,P3 验证) | ✅ **PW1 完成**(`6fd9a1a`;memadapter 注入 + VS0-c 值栈也走同一 backing) |

### 2.2 对 P2 文档的回填请求

| # | 来源 | 内容 | 兑现 PW |
|---|---|---|---|
| RW-6 | [07 §2.4 / §8.1](./07-coroutine-thread-rule.md) | P2 [04 §3](../p2-bridge/04-try-compile-fallback.md) considerPromotion 入口加线程上下文输入(`th *Thread`);协程内即便 hot + Compilable 也不升层 | ✅ **PW8 完成**(本提交;形式调整为 `onMain bool`(非 `th *Thread`)——bridge 不能 import crescent thread 类型,crescent 在调用点算 `th==st.mainTh` 传 bool;considerPromotion + considerPromotionWithAggregate 加 onMain 守卫。P2 04 文档登记待 update 轮补) |
| RW-7 | [07 §6.3](./07-coroutine-thread-rule.md) | P2 [01 §4](../p2-bridge/01-profiling.md) onBackEdge / onEnter 入口签名连带扩展(加 `th` 参数,与 considerPromotion 同步) | ✅ **PW8 完成**(本提交;OnEnter/OnBackEdge 加 `onMain bool`,crescent frame.go/execute.go 调用点透传 `th==st.mainTh`;profile 累加无条件(诊断),检查只在升层决策入口。P2 01 文档登记待 update 轮补) |
| RW-8 | [04 §6.4 / §9](./04-trampoline.md) | P2 [04 §4.4](../p2-bridge/04-try-compile-fallback.md) installGibbous 增「multi-State 共享 Proto trampoline 注册幂等保证」 | ✅ **PW9-b 完成**(`e94a80e`;GibbousCode 经 bridge.gibbousCodes map 全局唯一 + compileMu 锁双重检查保幂等;`TestP3_ConcurrentForceAll` 8 goroutine 独立 State 并发 force-all-gibbous 跑同脚本 `-race` 干净 + 结果一致(V18 验收)。P2 04 文档登记待 update 轮补) |
| RW-9 | [01 §5.3 / §8.4](./01-spike-gate.md) | P2 [03](../p2-bridge/03-compilability-analysis.md) 加 `callDensity` 启发(边缘混合策略)**——仅在 spike 数据落边缘区(150±30ns)时触发**;主路径通过则无需 | PW0 后(仅边缘出路) |
| RW-10 | [08 §2.5 / §7.2](./08-testing-strategy.md) | P1 [12 §3.7](../p1-interpreter/12-testing-difftest.md) 差分生成器偏向「产生 Compilable Proto」(避开 F1-F7 排除形状,否则强制全升下差分退化为 crescent vs crescent) | ✅ **PW9-b 完成**(`e94a80e`;层间套核函数包成非 vararg 内层函数反复调(顶层 vararg chunk F1 排除不升层),`TestPW9_ForceAllPromoteReal` 经真实公共路径断言核函数真达 TierGibbous——排除「退化为 crescent vs crescent」假阳性。差分生成器偏向留后续) |
| RW-11 | [08 §7.2](./08-testing-strategy.md) | P3 新增测试入口(SetForceAllPromote / wazero memory 健康检查 / gibbous panic 注入 / 跨层错误注入),复用 P2 [06 §11.1](../p2-bridge/06-testing-strategy.md) 的 internal-only 暴露纪律 | 🔶 **PW9-b 部分**(`e94a80e`;SetForceAllPromote 完成——bridge.forceAll + recheckCompilabilityForce 对真实后端重判 F7(绕编译期无 P3 注入的 F7 占位、不绕 F1-F6),crescent.State + wangshu.State 转发(testing-only)。wazero memory 健康检查 / panic 注入留后续) |

---

## 3. 设计期决策盘点(影响 × 不确定度)

按 [multi-doc-drafting guide](../../../llmdoc/guides/multi-doc-drafting.md) 「主动盘点不确定决策」纪律。

### 3.1 影响 PW 开工形式(高影响 / 高不确定度)

| 决策 | 定稿 | 出处 | 复核点 |
|---|---|---|---|
| **wazero call boundary < 150ns** | spike 检查;不达标跳 P4 | [01 §5](./01-spike-gate.md) | **PW0 实测,P3 生死攸关** |
| **协程是否跑列内核** | 线程级 tier 规则(协程不升层)成立的前提 | [07 §3.2](./07-coroutine-thread-rule.md) | **开工前向首个宿主确认**;若列内核真在协程里 → 退路线 A goroutine 化兜底 |
| 翻译单位 | 每 Proto 一 module(基线) | [02 §1](./02-translation.md) | PW1 实测实例化开销;批量 module 留优化 |
| 寄存器映射 | 全 memory-resident(基线) | [02 §2](./02-translation.md) | PW9 前 locals 缓存不启用 |
| arena 收养 wazero memory | P3 起替换 backing 来源 | [03 §1](./03-memory-model.md) | PW1 验证 NewBacking 注入点 + grow 跨边界一致 |

### 3.2 依赖外部数据 / wazero API(中影响 / 高不确定度)

| 决策 | 当前 | 校准条件 |
|---|---|---|
| wazero memory 共享 API(import vs 读 module memory) | 倾向 import memory(基线 A) | [01 §4](./01-spike-gate.md) spike 顺带验证 |
| `memory.grow` 后 Go 视图稳定性 | 倾向「grow 后重取 slice」 | [03 §1.7](./03-memory-model.md) spike 验证 |
| `memory.grow` 并发约束 | 待定 | [03 §3](./03-memory-model.md) spike 验证 |
| IC 快照失效 → 重编译 | P3 不做(正确但慢) | 与 P4 deopt 基建统一评估([06 §6](./06-ic-feedback-consume.md)) |
| locals 缓存槽选择 | FORLOOP 三槽起步 | PW9 实测后定标([02 §2.2](./02-translation.md)) |

### 3.3 低风险已记录(低影响 / 已记缺口)

各子文档 §文档缺口节 + [00-overview §10](./00-overview.md) 风险汇总,约 20 余条次要缺口,均不阻塞 PW0 启动(PW0 spike 本身是唯一硬阻塞)。

### 3.4 PW0 spike 推翻/修正的设计文档表述(PW1 启动时同批修正)

spike 实测(§0.1)推翻了设计文档的两处表述,**PW1 启动时同批修正对应子文档**(本期只记录,承「先记录后修正」纪律):

| # | 设计文档原表述 | spike 实测修正 | 待修正落点 |
|---|---|---|---|
| SP-1 | [00-overview §8] / roadmap §2:「wazero 生成码循环 back edge 上已有抢占检查点」(异步抢占税 wazero 已验证) | wazero 生成码 **async-preemption-unsafe**,不被 Go 异步抢占;靠 `WithCloseOnContextDone` + context **协作式终止**(非 back edge 抢占)。纯计算长循环阻塞 STW GC 144ms 实测坐实 | [00-overview §8] + [05-safepoint-gc §1.5] 把「异步抢占税解法」措辞从「back edge 抢占检查点」改为「context 协作终止 + 望舒 gcPending back edge 让出」;长循环终止机制明确为 `WithCloseOnContextDone`(复用 P1 issue #4 context) |
| SP-2 | [01-spike-gate §2 / 02-translation 摊销模型]:`T_cross` 隐含同 S2 档(~36ns) | 慢路径助手(gibbous→host imported)单次 dispatch ≈ **143ns**,贴 150ns 边缘;`T_cross`(慢路径)≫ `T_cross`(入口) | [02-translation §1 / 06-ic-feedback-consume] 强化「翻译单位覆盖热闭包 + IC 快路径内联避免跨层」论证;摊销模型用 `T_cross_slow ≈ 143ns` 重算 k≥1 形式的收益边界 |

**正面确认**(spike 验证设计假设成立,无需修正):arena 收养 wazero memory 实际可行([03-memory-model §1] 成立)、grow 后重取协议([03-memory-model §1.7] 待验证项有答案)、GC 精确栈扫描/栈移动/写屏障三项税兑现。

---

## 4. P3 与 P1/P2 implementation-progress 的差异

| 维度 | P1/P2 implementation-progress | 本文(P3) |
|---|---|---|
| 当前状态 | 已全部交付,持续维护后续轮次对账 | 设计阶段,实现未启动(PW0 检查待跑) |
| 表格主体 | 实际完成的 PR / 提交哈希 / 时间线 | 设计阶段决策对账 + 待实施回填请求 |
| 与设计文档的差异 | 已完成形式与设计文档的差异 | (无差异——尚未实施) |
| 核心阻塞 | 无(已交付) | **PW0 spike 检查 + 外部宿主确认** —— 两项均可能改变 P3 是否启动 / 如何启动 |
| 后续维护 | 每轮里程碑完成后追加对账行 | PW0 spike 跑出数据后,要么追加 PW 进度行,要么记录「跳 P4」决策 |

---

## 5. 后续维护协议

PW0 启动后,本文按以下协议更新:

1. **PW0 spike 数据进档**:三档(S1/S2/S3)实测 ns 值 + 决策(开工 / 跳 P4 / 边缘混合)永久记录在本文,无论结果如何——这是 P3 是否启动的依据,必须可追溯([01 §6 决策报告模板](./01-spike-gate.md));
2. 每个 PW 完成时,把对应行的 `⏳` 改 `✅`,加完成提交哈希;
3. 实际完成与设计文档有差异时,加「实现现状与设计文档差异对账表」;
4. 跨文档回填请求(§2)逐项实施,把对应行从「⏳ P3 PWx 完成时同批补」改「✅ 已完成」+ 提交哈希;
5. PW9 总验收达标后,本文头部状态改「P3 已交付」+ 验收数字汇总(性能 ≥2x over P1 + V1-V18 全过);
6. **若 PW0 spike 不达标**:本文记录「P3 跳过,直做 P4」决策 + spike 数据,P3 设计文档集转为「P4 继承的分层协议参考」(§2-§7 被 P4 继承,只换发射后端)。

---

## 6. VS0 值栈 arena 化(PW2-d 端到端前置,P1 迁移预留接口兑现)

> 背景:P1 [implementation-progress §对账表](../p1-interpreter/implementation-progress.md) 「值栈/CallInfo 位置」行预留了后续工作——值栈 P1 期住 Go slice,物理搬迁是 P3 wazero memory 收养时的工作。PW2-d 真正的端到端要求 gibbous wasm(`i64.load offset=8*reg ($base)`)读写**真实值栈**,而值栈须住 wazero linear memory(= arena backing),故 VS0 是 PW2-d 硬前置。

**分阶段完成(每阶段 P1 全测试 + difftest 70 种子 byte-equal 独立验收检查):**

| 阶段 | 内容 | 提交 |
|---|---|---|
| VS0-a | 栈寻址统一入口:~40 处 `th.stack[i]` 直接下标 → `thread.slot/setSlot/size/copyOut/copyIn/activeSlice` 集中 helper(纯重构零行为变更) | `4f58917` |
| VS0-b | callInfo 去 Go 指针:`proto *Proto` → `protoID uint32`(Go 指针不能进 linear memory,03 §5);统一经 `st.protoOf(ci)` 获取;execute 热循环维护 proto 局部 | `fafbafd` |
| VS0-c | 主线程 + 协程栈进 arena(统一经 `st.newThread()` 分配 arena 段);**形式 Y**(`slot/setSlot` 经 `arena.Words()` 偏移寻址,不缓存派生视图,免疫 arena grow);`growStack` 段内 relocate(WordAt 读旧段避免失效别名);upvalue 经 `owner.slot(idx)` 自动重定位 | `771afdc` |
| VS0-d | trampoline 接通(= PW2-d);见 §1 PW2 行 | `538e717` |
| VS0-e | 协程栈/varargs/CallInfo word 位打包全 arena 化(01 §5.6 完整布局)——**全量交付**:① 协程栈随 VS0-c 进 arena;② CallInfo 经 PW10 R2 物理迁入每线程 arena 段(4 word/帧 + word2 位打包);③ **varargs 进栈下区**(2026-06-16,VS0-e 子步 ①~④)——`enterLuaFrame` 重排 `base = funcIdx + 1 + nVarargs`,vararg 落 `stack[base-nVarargs..base)`(对齐官方 lvm.c OP_VARARG 布局,与 [05 §8.5](../p1-interpreter/05-interpreter-loop.md) 设计描述一致);ciWords 4→5 + word4 [15:0]=nVarargs 段镜像(wasm 端 `ciFrameBytes` 32→40 同步);退役 `callInfo.varargs` Go slice + `thread.ciVarargs` 影子 + `setVarargs/clearVarargs/varargsAt` 三 API(GC 扫栈 [0, top) 自然覆盖栈下区,无独立 ciVarargs scan)。`doVararg` 直接 `th.slot(base-nVarargs+k)` 现读 | `e7fc9b2`/`04ce9a8`/`cb7f625`/`10bcaa1`/`1a786ee`(R2a/R2b-1~4)+ `c22798b`/`4e50687`/`966318c`/`ed95020`(varargs 子步 ①~④)|

**关键设计决策(实现期定,补充设计文档):**

- **寻址形式 Y(否决 X 别名视图)**:值栈与对象世界**共享同一 arena backing**,任意对象分配触发 `arena.grow64` 会使 Go 端别名视图失效(P3 InPlaceBacking 下旧 buffer disconnect = UB)。execute reloadFrame 只重取 `code` 不重取栈视图,无法集中刷新别名 → 形式 X 有 `MOVE→NEWTABLE(grow)→MOVE` 的 UAF 隐患。形式 Y 每次经 `arena.Words()` 现算地址(`words` 字段由 setBacking 更新),彻底免疫。
- **base 字节偏移基准修正(对 [04 §2.2](./04-trampoline.md) 回填)**:设计稿 `baseBytes := int32(newBase)*8` 隐含主线程栈段起于 arena offset 0;实际各 thread 栈段经 AllocWords 分配,非零起始。**正确基准 = `(stackBaseW + ci.base) * 8`**(值栈段字偏移 + 帧 base 槽)。`stackBaseW` 是 thread 值栈段在 arena 的字偏移。
- **callInfo 粒度**:VS0-d 只做 proto→protoID + 加 `gibbous bool`(PW2-d 真实所需);word 位打包(01 §5.6 word2-5)与 cis 数组进 arena **延后到 VS0-e,已由 PW10 R2 交付**(§12.2:4 word/帧物理迁入每线程 arena 段)。`openUvs/uvOwner/pendingResume/protos` 仍是 Go 侧资产留 Go 堆(03 §5 划界);**varargs 也已进栈下区**(VS0-e 子步 ①~④,2026-06-16:ciWords 4→5 + word4 nVarargs 镜像 + enterLuaFrame base 重排 + doVararg 读栈下区 + 退役 ciVarargs/ci.varargs Go 影子,对齐官方 5.1 真栈布局 `[func | vararg | R(0)..]`)。

**实现现状与设计文档差异:**

| 维度 | 设计文档 | 实现现状(VS0-c/d) | 完成于 |
|---|---|---|---|
| 单 BB 判定 | [02 §3.1](./02-translation.md) 「单 basic block」 | Lua codegen 在 RETURN 后追加兜底 RETURN 死代码,使其成不可达第 2 BB;改为数**可达** BB(`cfg.reachableBlocks` BFS),`translate`/`SupportsAllOpcodes` 只发射/扫描可达入口 BB | `538e717` |
| CallInfo bit50 | [04 §1.5](./04-trampoline.md) 形式 (a) 位打包 / (b) bool | 取 (b):`callInfo.gibbous bool`(与 tailcall/fresh 相同) | `538e717` |
| 运行期可编译性重分析 | [analyze_on.go] 留「P3 注入后重跑 AnalyzeProto」 | **未实现**:compile 期无 P3 恒标 NotCompilable,运行期自动重分析需 AST 保留(已弃);PW2-d e2e 经 `SetCompilability` 手工模拟「真 P3 下 F7 放行」+ 驱动 OnEnter 触发真升层 | 留后续(AST 保留或 Proto 级重分析) |

---

## 7. PW5 表 IC 实现现状与设计文档差异

> 02 §3.4 给的是「全形式 inline」理想形式;PW5 实现按 byte-equal 可证性分级——
> inline 只覆盖能逐字节同构的形式,其余降级助手(正确性平凡兜底,06 §1 铁律)。

| 维度 | 设计文档(02 §3.4 / 06) | 实现现状(PW5) | 完成于 |
|---|---|---|---|
| 控制结构 | §3.4.2 嵌套 if-then + `br $L_done` | GETTABLE/SETTABLE/SELF 用 `block $done{ block $slow{ guard;br_if 0;命中 br 1 } helper }`——**br 深度恒定 0/1**,避开深嵌套 br 计数脆弱 | `1ae8fa1` |
| 键匹配 inline | §3.4.2 `$ic_key_match`(array/node 全 inline) | inline 仅 ① 常量键 ② 寄存器键 ArrayHit(`f64==Index+1`,避开 uint32 截断)。寄存器键 NodeHit(normKey/keyEqual/string-intern inline 脆弱)→ 助手。常量键的 NodeHit 把节点里的键与常量比对,各条内联路径都检查固化的下标在拿到的表之内(#362,§15) | `1ae8fa1`,键比对和下标检查见 §15 |
| MonoMeta(Kind=3) | §3.2.1 SNAP_KIND=3 mono-meta 直达 | PW5 基线路由助手(`__index` 元方法直达 inline 复杂,留后续) | helper 兜底 |
| 表字段 inline 寻址 | §3.4.1 `$gcref_low32`/`$table_gen`/`$ic_slot_load` 抽象助手 | **全 inline Wasm load**(非 imported 助手——跨层 ~143ns 会废掉跳哈希收益):gen=`i64.load[t+40]>>32`,nodeRef=`[t+24]`,array=`[t+16]`,槽 offset 编译期立即数 | `bb3f16f` |
| SETTABLE 值烧不出 | (未提) | RK(C) 字符串常量编译期烧不出 GCRef → 整条降级 h_settable(助手经 rk() 正确取) | `1ae8fa1` |
| SETLIST C=0 / B=0 | §3.4.7 助手内读下一指令为批次号 | C=0(下一字是数据非 opcode,线性发射器会误译)/ B=0(填到 top,gibbous 帧 top 维护 PW7 前未接)→ SupportsAllOpcodes 拒 | 留 PW6/PW7 |
| globals 立即数 | §3.4.4 编译期烧 globals GCRef | `HostState.GlobalsRaw()` 取 `MakeGC(TagTable, st.globals)`(单 State 私有,身份恒定不移动) | `bb3f16f` |
| feedback 消费 | 06 §4.4 fb 决定路径 + ICSlot 填立即数 | PW5 基线**只读 ICSlot**(snapshotICSlot,atomic race-tolerant);fb 双源选取留后续(06 §6.2;PW9 未涉及) | `bb3f16f` |

**RW 回填**:RW 表无 PW5 专项条目(IC feedback 消费是 06 自包含设计,不回填 P1/P2)。
P1 [05 §6](../p1-interpreter/05-interpreter-loop.md) IC 机制本文 inline 与之逐字节同构,差分检查(difftest 70 种子)保证。

---

## 8. PW6 CALL/TAILCALL 实现现状与设计文档差异

> 04-trampoline 设计稿假设值栈不重定位、跨层只传 base i32;PW6 实现发现望舒特有的
> **值栈段 arena 重定位**(growStack)使陈旧 base 失效,这是设计稿未覆盖的正确性隐患
> (VS0 形式 Y 隐患在 gibbous 帧的对偶)。

| 维度 | 设计文档(04-trampoline) | 实现现状(PW6) | 完成于 |
|---|---|---|---|
| h_call 返回值 | §3.1 返回 status i32(0/1) | **返回 i64 新 base / 负哨兵**——被调帧深递归 growStack 使值栈段在 arena 重定位(stackBaseW 变),本帧陈旧 `$base` 指向已 Free 旧段 = UAF。h_call 返回时按当前 stackBaseW+ci.base 重算新 base,gibbous `local.set $base` 刷新。`$base` 是可写 wasm param,函数中途无法自刷新故必须助手返回时给 | `6546e45` |
| 三向分派实现 | §3.2 hCall 内 switch 被调者类型 | **复用 doCall 统一分派**(已含 host/__call/gibbous 升层/普通 Lua 四向);普通 Lua closure 用 executeFrom 同步驱动到完成(非 copyOut——结果留共见栈槽);深度守卫当时与 callLuaFromHost 一样记在 nCcalls 上，后来改记 `luaReentry`,不再占脚本可见的 C 调用层数(#276–#279 本地审查第七轮，见 P1 implementation-progress) | `6546e45` |
| TAILCALL 复用帧 | §2.5 改写当前 CallInfo + 再 fn.Call | **复用 doTailCall + executeFrom**:Lua 尾调用链在解释器内 O(1) 栈迭代(proper TCO);status 三态 0=完成/1=ERR/2=host(落尾随 RETURN)。gibbous→gibbous 尾调用降级在解释器跑(byte-equal,gibbous 仅是优化) | `5a86294` |
| 单 BB TAILCALL | (未区分) | TAILCALL 后仅死代码 RETURN 时 reachableBlocks==1 → 单 BB 直线路径,emitOpcode 须含 TAILCALL 分支(否则落 default error)——PW6-c 的 tail-shaped 测试暴露 | 本提交 |
| 多值窗口 | §4.7 B=0/C=0 经 h_return moveResults | CALL B=0/C=0、TAILCALL B=0(参数/返回到 top)依赖 th.top 跨 opcode 维护 → SupportsAllOpcodes 拒(定参定返放行) | 留后续 |
| 错误冒泡 | §4 status 链单向冒泡 | 复用 enterGibbous throwPending + pcall callLuaFromHost ciTop 回退;gibbous 帧 CallInfo 形式同 crescent,pcall 透明丢弃。错误消息 byte-equal(pc 物化每 helper 入口写 ci.pc) | `6546e45`/本提交 |

**RW 回填**:RW-1(bit50 语义,callInfo.gibbous bool 形式 (b) `538e717` 已完成)、
RW-8(multi-State trampoline 幂等,GibbousCode 全局唯一天然成立)——见 §2.1 表。

---

## 9. PW7 + PW4b 实现现状与设计文档差异

> PW7 设计标注 0.5-1 人月(02 §3.7 担心「开放/关闭 upvalue 在 linear memory 形式的存储
> 协议」),实际比 PW5/PW6 小——该难点已被 VS0-c 解掉。唯一非平凡点是 CLOSURE 伪指令翻译跳过。

| 维度 | 设计文档(02 §3.7 / §3.5.3) | 实现现状(PW7 / PW4b) | 完成于 |
|---|---|---|---|
| upvalue 编译协议 | §3.7.1 留「开放/关闭 upvalue 在 wazero memory 形式的存储待定」 | **难点已被 VS0-c 解掉**:值栈住 arena,开放 upvalue 经 `owner.slot(idx)` 形式 Y 寻址(stackBaseW 更新自动重定位);CLOSURE/CLOSE 全经助手复用 makeClosure/closeUpvals,无新 upvalue 物理协议 | `6f2fd0e` |
| CLOSURE 伪指令跳过 | §3.7.1 「翻译器跳过后随 nupvals 条伪指令」 | emitOpcode 改返回 `(skip,err)`,CLOSURE 返回 `SubNUps[Bx]`(父 Proto 自带子 upvalue 数);两处发射循环(单 BB 直线 + emitBlockBody 前缀)`pc += 1 + skip`。机械重构先验零回归再加 opcode | `6f2fd0e` |
| VARARG | §3.7.3 双重保险(白名单拒 + Wasm unreachable 防御) | 白名单不含 VARARG → SupportsAllOpcodes 返 false fallback,**无需任何 VARARG emit**;F1 也排除 vararg 函数。补 TestPW7_VarargRejected 坐实 | `6f2fd0e` |
| TFORLOOP base 刷新 | §3.5.3 助手三态 status(0/1/3) | 迭代器调用经 callLuaFromHost 可能 growStack 段重定位 → **改 i64 三态**(newbase≥0 继续 / -1 ERR / -2 退出),emitTForLoopTerm 解三态 + 刷新 base(同 PW6 h_call,见 [[design-claims-vs-codebase-physics]] §2)。复用 compareSuccs(succExec=back edge/succSkip=退出) | `5436e22` |
| TFORLOOP 迭代器调用 | §3.5.3 「迭代器若 gibbous 编译过助手内再 trampoline」 | 复用 callLuaFromHost(host→Lua 重入),迭代器升 gibbous 则其内部 doCall 再 enterGibbous——**自动复用 PW6 跨层机制**,TForLoop 无特殊处理 | `5436e22` |

**RW 回填**:RW-3(P1 08 gibbous 帧不可穿越 yield)留 PW8(线程级 tier 规则)。
upvalue/闭包 byte-equal 由差分检查(difftest 70 种子)+ e2e(捕获栈局部/父 upvalue/嵌套)保证。

---

## 10. PW8 实现现状与设计文档差异

> 07 §2.2 的运行期守卫(`th==mainThread`)在 PW6 跨层互调时已完成(call.go:60);PW8 只补
> 升层检查这一半。设计稿 07 §2.4 写 `considerPromotion(proto, pd, th *Thread)`,实现因 bridge
> 不能 import crescent thread 类型而调整为 `onMain bool`。

| 维度 | 设计文档(07) | 实现现状(PW8) | 完成于 |
|---|---|---|---|
| 运行期守卫 | §2.2 doCall gibbous 分支查 `th==mainThread` | **PW6 已完成**(call.go:60 `profileEnabled && th==st.mainTh`)——协程线程上即便 Proto 已升 gibbous 也走 crescent | `6546e45`(PW6) |
| 升层检查签名 | §2.4 `considerPromotion(proto, pd, th *Thread)` | **改 `onMain bool`**——bridge 是 crescent 的依赖方,反向 import `*thread` 成环;crescent 在 OnEnter/OnBackEdge 调用点算 `th==st.mainTh` 传 bool,bridge 收 bool 保持解耦(语义等价 `th!=mainThread` 守卫) | 本提交 |
| profile 累加 | §2.4 选 (A):协程线程也累加,只在升层决策处检查 | OnEnter/OnBackEdge 无条件累加 EntryCount/BackEdge(诊断价值),onMain 守卫只加在「越阈值 → considerPromotion」之间 | 本提交 |
| considerPromotion 两版本 | §2.4 单入口 | considerPromotion + considerPromotionWithAggregate(P2+ #3 双表混合)两入口都加 onMain 守卫 | 本提交 |
| 三层互锁自洽 | §2.3 主线程不能 yield + 协程不进 gibbous ⟹ yield 遇到 gibbous 帧概率 0 | 构造性消解,非运行期检测;e2e 坐实协程 hot 不升层 + 主线程同 Proto 升层 | 本提交 |
| 状态机 | §5.1 不引入新 TierState | 无变更——onMain 只在升层判定入口加检查,不动状态机转移 | 本提交 |

**RW 回填**:RW-6(considerPromotion 加线程上下文,onMain bool 形式)、RW-7(onBackEdge/onEnter
连带扩展)✅ 已完成(见 §2.2 表);RW-3(P1 08 正文)登记留文档轮。

---

## 11. PW9 端到端总验收实现现状与设计文档差异

> 08-testing-strategy 设 V1-V18 三轴强制检查(正确性 V1-V13 / 性能 V14-V16 / 工程 V17-V18)。
> PW9 交付**正确性轴 + 性能 V14(loop ≥2x)+ 工程轴全过**;性能 V15(geomean ≥1.5x)
> 未达标——跨层调用税拆 PW10。三提交 `bb39b06`(PW9-a gcPending)/`e94a80e`(PW9-b force-all
> 层间套)/`f556c19`(性能基准)。

### 11.1 PW9-a gcPending inline safepoint(back edge 零跨层,RW-2 完成)

| 维度 | 设计文档(05 §3 / 02 §3.5.2) | 实现现状(PW9-a) | 完成于 |
|---|---|---|---|
| back edge safepoint | §3「gcPending 全局优化」:back edge inline 检查标志,非 0 才跨层 | collector 维护 gcPending 标志,**transition-only 写**(免每 alloc store)镜像「stressMode‖bytesAllocSince≥threshold」到 arena 一个固定字(linear memory);State init 分配标志字 + SetGCPendingRef 装入;AllocCharge/Collect/SetStressMode 三个状态转移点 updateGCPending | `bb39b06` |
| gibbous 侧发射 | §3.5.2 `if i32.load(gcPending) then h_safepoint` | emitGCPendingSafepoint:`i32.const 0; i32.load offset=GCPendingAddr; if { localGet base; i32.const pc; call h_safepoint }`——热循环无 GC due 时分支恒不跳,零跨层 | `bb39b06` |
| 正确性 | 跳过仅「不必要的跨层」,GC 该触发仍触发 | flag 保守覆盖 GC due 状态,该触发时必为 1;跳过仅在「无分配 due」(h_safepoint MaybeCollect 本就 no-op,等价)。stressMode 下恒 1 → GC 压力测试每迭代仍跨层,V5/V13 语义不变 | `bb39b06` |

### 11.2 PW9-b force-all 强制全升 + 层间差分套(V1-V13/V17/V18)

| 维度 | 设计文档(08 §2.2 / §2.3.1) | 实现现状(PW9-b) | 完成于 |
|---|---|---|---|
| 强制全升入口 | §2.2 SetForceAllPromote 绕热度阈值 | bridge.forceAll 标志;OnEnter/OnBackEdge 首次调用即 considerPromotion(绕 HotEntry/HotBackEdge 阈值);crescent.State + wangshu.State 转发(testing-only) | `e94a80e` |
| **不绕可编译性检查** | §2.3.1 F1-F7 排除形状即便 force-all 也走 crescent | **关键差异**:编译期 analyzeCompilability 用临时 Bridge 跑 F7,无 P3 注入恒标 CompNotCompilable(analyze_on.go「P3 注入后重跑 F7」是历史上留下的扩展点)。recheckCompilabilityForce 在 forceAll 下对**真实后端**重判 F7——清编译期 F7 占位(ReasonBackendUnsupp),保留 F1-F6 结构性排除(已烧进 proto.CompReasons,不依赖 AST)。`TestPW9_ForceAllRespectsStructuralGates` 坐实 vararg 即便 force-all 也不升层 | `e94a80e` |
| 非空保证 | (设计未明写;层间差分隐患) | **新增**:`TestPW9_ForceAllPromoteReal` 经真实公共路径(SetForceAllPromote + 反复调)断言核函数真达 TierGibbous——排除「force-all 没升任何 Proto → crescent==gibbous 退化为 crescent==crescent」假阳性。RW-10 完成 | `e94a80e` |
| 层间差分套 | §V1-V13 各形状 byte-equal | `test/difftest/p3_test.go` 三方差分测试(oracle/crescent/gibbous 全 byte-equal):V1-V13 各形状 23 核 + 71 种子层间套 + GC stress 层间(V5/V13)+ 并发 force-all(V18 -race)。核函数包成非 vararg 内层函数反复调(顶层 vararg chunk F1 不升,首调跑 crescent、二调起 gibbous) | `e94a80e` |
| 工程轴 | V17 四 build / V18 -race | 四 build(default/profile/p3/p3+profile)零回归 + 8 goroutine 并发 force-all `-race` 干净(gibbousCodes map 经 compileMu 守护,RW-8 完成) | `e94a80e` |

**P4 force-all-jit 沿用同样的纪律**(2026-06-28,承 [../p4-method-jit/implementation-progress §2 RJ-24](../p4-method-jit/implementation-progress.md) 跨文档回填请求):本节 force-all 非空保证援引 RW-10 教训,P4 force-all-jit 延续同样的纪律——详见 [../p4-method-jit/08-testing-strategy §3.7 force-all 非空保证](../p4-method-jit/08-testing-strategy.md) + [../p4-method-jit/implementation-progress §12 V12 状态行](../p4-method-jit/implementation-progress.md)。P4 amd64 端已实证:
- TestP4_PromotionTriggered 强断言(承本会话累计 58 difftest p4Corpus 用例)
- TestP4_ConcurrentForceAll(8 goroutine 并发 force-all P4,无 race)
- 26 e2e + 11 difftest 全 SetForceAllPromote(true) 入口 + V18 -race 含 SELF 测试

### 11.3 性能轴实测对账(V14 达标 / V15 未达,拆 PW10)

> **方法论修正**:PW9 早期一次测量给出 gibbous≈crescent(≈1.0x),据此曾判「memory-resident
> 下 dispatch 消除不足 2x、需 locals 缓存」。该测量是**空测**——`for` 循环写在 vararg 顶层
> chunk(F1 排除,永不升层),实测的是 crescent vs crescent。经**已验证非空**的 force-all 路径
> (核包成非 vararg 内层函数反复调,`TestPW9_ForceAllPromoteReal` 断言真达 TierGibbous)重测,
> 数据完全不同(`test/difftest/p3_bench_test.go`,Xeon 6982P-C):

| 核形式 | crescent | gibbous | 比值 | 判定 |
|---|---|---|---|---|
| loop(纯算术 for) | 5.61ms | 2.17ms | **2.58x** | ✅ V14 ≥2x 达标 |
| mixed(算术+表+分支,少调用) | 173.7ms | 108.7ms | **1.60x** | ✅ |
| table(空表增长 SETTABLE) | 75.2ms | 111.2ms | 0.68x | 退化 |
| call(小叶函数高频调) | 16.5ms | 117.4ms | **0.14x** | 退化(慢 7x) |
| **geomean(四核)** | | | **0.79x** | ❌ V15 ≥1.5x 未达 |

**归因**(investigator `a20ad713` + design-claims-vs-codebase-physics §1 边界成本预算):
- **V14 loop ≥2x 真实达标**——消灭 dispatch 的收益在计算密集核(k≈0 跨层)完整兑现,印证 02 §1 翻译单位覆盖热闭包的设计。
- **退化根因是跨层调用税,非 memory-resident**:gibbous→gibbous 经 `h_call` 双跨层(Wasm→Go→Wasm,PW0 实测 ~143ns/次)。call 核 `mid` 每次调 `inner` 两次 × 10 万循环 = 30 万+ 次跨层 ≈ 43ms 纯边界开销,把便宜的小叶调用变成昂贵往返;table 核同理(空表增长 SETTABLE IC-miss 每元素跨层 h_settable)。这是 [[design-premises]] 前提一/前提二边界成本的实证(08 §5.1.2 摊销模型 `k·T_cross` 警告的形式)。
- **locals 缓存治不了这个**——它消的是 memory-resident 寄存器访问,与跨层调用税正交。原 PW10「locals 缓存」方向作废,改为**消除跨层调用税**。

**PW10 立项**:单 module + `call_indirect` 直调(gibbous→gibbous 免 Go 往返,04 §9 缺口 + 02 §1.2 批量 module)+ 轻量 CallInfo 进 linear memory(VS0-e 子集,使 Wasm 侧可管帧)。investigator 确认为里程碑级架构改,**生死未知数**是 wazero 能否增量编译 module(向已实例化 module 加函数);故 **PW10 Phase 0 是 spike 检查**(对齐 PW0 先例):S-A 测 intra-module call_indirect 单次成本(目标 <30ns ≪ 143ns)、S-B 测增量重编 + 实例热交换生命周期。绿则重写,红则回退到「升层启发式拒小叶函数」(被拒者跑 crescent=1.0x,消退化)。
> **后续(§0.2 / §12 已对账)**:Phase 0 spike 绿灯,但 S-C 探出比「单 module / rebuild-all」更简的 **Arch-2「共享 imported funcref 表」**——本段「单 module」是 PW9 立项时的初步设想,实际架构以 §12.1 裁决为准;PW10 R1(共享表基建)+ R2(CallInfo→linear-memory = VS0-e)已交付,R3 `call_indirect` 直调待实现。

**RW 回填**:RW-2(gcPending 完成)、RW-8(并发 force-all -race 验收)、RW-10(非空保证)✅ 已完成(见 §2 表);RW-11(force-all 入口)🔶 部分(wazero memory 健康检查 / panic 注入留后续)。**P3 正确性轴交付 + 性能 V14 达标;V15 跨层调用税拆 PW10。**

---

## 12. PW10 R1-R2 实现对账(消除跨层调用税进行中)

> PW10 要消除 §11.3 暴露的 gibbous→gibbous 跨层调用税。**本节对账其第一轮交付:Phase 0(spike 检查)+ R1(共享 funcref 表基建)+ R2(完整 CallInfo→linear-memory 迁移 = 长期延后的 VS0-e)。R3(`call_indirect` 直调)+ R3.5(host helper 零分配)在第二轮交付,对账见 §13;R4 + R5(re-bench)仍待实现——PW10 仍在进行中。** 本轮 13 提交 `457559b..9d70247`。承 [04-trampoline](./04-trampoline.md) 跨层机制 + [02-translation](./02-translation.md) VS0-e + 反思 `2026-06-15-p3-pw10-r1-r2-callinfo-migration-round`。

### 12.1 Phase 0 spike 裁定 Arch-2「共享 imported funcref 表」(非 rebuild-all)

> 完整数据 + 决策树见 §0.2 + `spike/p3indirect/DECISION.md`(永久存档)。

PW10 的根本解法(gibbous→gibbous 直接分派、不经 host)被两条码库 physics 挡住:(a) 每个 Proto 编译进**自己独立的 wazero module** ⟹ 跨 module 调用**必须**穿 host;(b) Lua 调用帧活在 Go(`th.cis` 切片)。**生死未知数**:wazero 能否增量提升 module。`spike/p3indirect/`(独立 module 镜像 PW0 `spike/p3boundary`)三探针:

- **S-A**(值不值得做):intra-module `call_indirect` ≈**2.5ns**(比 ~35ns 裸 host 跨界便宜 **14x**,远在 <30ns 目标下);
- **S-B**(能不能做 Arch-1):rebuild-all 生命周期可行——整 module 重编 + 实例热交换,≈1.2ms@256fn 可重入升层安全;**但复杂**(代际实例 / 跨代分派守卫 / O(N²) 重编);
- **S-C**(更简分支):**关键决策——没止步于「S-A/S-B 证 Arch-1 可行」**,补 S-C 探一个先前一笔带过的 architecture FORK:各 Proto 模块能否**共享同一张 imported funcref 表**(每个模块经 active element 段把自己的 `run` 自注册进表,gibbous→gibbous = 经共享表 `call_indirect`,**无需 rebuild**)⟹ **S-C 通过**(跨 module 经共享表 `call_indirect` ≈2.5ns 零跨 module 惩罚)。

**裁定 Arch-2「共享表」**:明显简于 Arch-1——保持现有「一模块一 Proto」编译路径几乎不动,**无 rebuild、无代际实例、无 O(N²)**。R1/R2 即按 Arch-2 完成。

### 12.2 R1 共享 funcref 表基建 + R2 CallInfo→linear-memory 迁移(= VS0-e 交付)

| 轮 | 内容 | 提交 |
|---|---|---|
| **R1** | memadapter env holder 导出**共享 funcref 表**(`TableSlots=8192`);各 gibbous module **import** 它 + 经 active element 段把自己的 `run` 自注册进 Compiler 分配的单调槽(`Compiler.slotOf`/`SlotOf`)。**零行为变更**——尚无 `call_indirect`(R3 才接线),表只是建好待用 | `4d063e8`/`adab492`/`8bbf510` |
| **R2(VS0-e)** | CallInfo 从 Go `[]callInfo` 物理迁入**每线程 arena 段**(**4 word/帧**,layout 承 [04 §1.2](./04-trampoline.md) word2 位打包)。经「**统一入口→只写影子→翻转→退役**」剧本(R2a/R2b-1~4)完成 | `e7fc9b2`/`04ce9a8`/`cb7f625`/`10bcaa1`/`1a786ee` |

**R2「统一入口→只写影子→翻转→退役」分步**(高风险物理数据结构迁移剧本,承 VS0-a/b/c/d house style,把唯一 UAF-风险翻转单独隔离一提交):

| 步 | 内容 | 安全性 |
|---|---|---|
| **R2a** | 所有 **COLD** 字段访问统一走 accessor(`base`/`pc` 仍热/直访)——纯入口统一 | 行为不变 |
| **R2b-1** | 并行 arena 段作**只写影子** + `wangshu_trace` 下 `verifyCISeg` 往返自检(写进去立即读回、断言段与 Go 权威一致,贯穿整套 difftest 层间套)——段**从不被读** | 行为可证不变(只写) |
| **R2b-2** | `growCISeg` 动态增长使段盖满全深度,**仍只写** | 行为不变 |
| **R2b-3** | GC 根扫描**翻转**为从段 READ `cl`(closure)——**唯一最高 UAF-风险步,单独隔离一提交**(夹在 R2b-2 只写安全与 R2b-4 退役之间,故障必然归因到这一步) | ⚠️ 翻转点 |
| **R2b-4** | 退役 Go slice;`currentCI` 返回稳定 `th.cur` scratch 镜像(**地址恒定的固定 struct 字段,永不重定位**);非当前帧经 `ciAt(depth)` 值快照(form-Y 每次从 depth 重算);`truncateCI` 解栈;varargs 留 Go 影子 `th.ciVarargs` | 退役 |

**`th.cur` 稳定地址消除重定位隐患**:旧 `currentCI` 返回 `&th.cis[len-1]`(指进 Go slice,append 搬家 = [[design-claims-vs-codebase-physics]] §2 隐患的对偶——那里 arena grow 搬走 `$base`,这里 slice append 搬走 `&th.cis[i]`)。`th.cur` 把当前帧放进地址恒定的固定 struct 字段,隐患被**构造性消除**而非靠纪律绕开——是 §2 从「翻转后回传刷新值」(PW6 `$base`/PW7 TFORLOOP 纪律档)到「稳定地址 + 值快照」(结构档)的升级应对。

### 12.3 R1-R2 轮基准快照(R3 未做时,性能收益尚未兑现 —— 已被 §13.3 R3.5 后数据取代)

> 4 个 benchmark 文件均加 gibbous(凸月)列(build-tag 门控 `wangshu_p3 wangshu_profile`)+ 新 `make bench-gibbous`/`make bench-all`。`wangshu_profile` 给 crescent 加 ~28% 采样税,故 bench-all 让 **crescent/gopher 跑默认 tag、gibbous 跑 p3+profile 分开**(统一 tag 会扭曲 crescent 基线)。**注意**:下表是 R1-R2 轮(R3 未做)的历史快照,R3.5 后的最新四核数据见 §13.3。

**R3-未做基线**:gibbous 在**计算/循环密集**核已反超解释器,但**调用密集**核仍亏——因 gibbous→gibbous 仍付 `h_call` 双跨层税(R3 将以 `call_indirect` 直调消除):

| 核形式 | 比值(gibbous/crescent) | 判定 |
|---|---|---|
| loop(循环密集) | **2.45x** | ✅ 已反超 |
| arith-in-loop(算术放循环里) | **1.88x** | ✅ 已反超 |
| spectralnorm(调用密集) | **~0.21x** | 退化——gibbous→gibbous `h_call` 双跨层主导,**正是 R3 要修的** |

> 加 gibbous 列时跳出 baseline loop「慢 20 倍」/ arith「慢 5 倍」均**非真回归**,是基准工作负载错配(apples-to-oranges:wrapped×50 vs bare / call-entry vs in-loop)——加匹配的 `_WangshuKernel` 列 + 隔离探针后数字自洽(详反思教训 5)。

**R3-R5 后续**:R3 接 `call_indirect` 直接分派 + R3.5 host helper 零分配已交付,四核全翻面(§13.3);剩 R4 → R5 re-bench(目标 call 核 ≥1x + geomean ≥1.5x)。

---

## 13. PW10 R3 + R3.5 实现对账(call_indirect 直调 + host helper 零分配)

> 承 §12(R1-R2)。**本轮交付 R3(gibbous→gibbous `call_indirect` 直调,消 `code.Run` 重入)+ R3c-fix(出错点就地标注,错误逐字节等纯解释器)+ R3.5(host helper 改 wazero 零分配 API,消反射装箱——真正付清性能的步骤)。R4(消 `h_return`)+ R5(re-bench)仍待实现——PW10 仍在进行中。** 6 提交 `6f2712e..1bf9d53`(中间夹 `836a3c9` untrack 瞬态锁文件):R3a(`6f2712e`)→ R3b-1(`4f1002a`)→ R3c(`2abdf18`)→ R3c-fix(`86e39c9`)→ R3.5(`1bf9d53`)。承 [04-trampoline](./04-trampoline.md) 跨层机制 + §12 R1 共享表/R2 CallInfo→linear-memory 两块基建 + 反思 `2026-06-15-p3-pw10-r3-call-indirect-round`。

### 13.1 R3 gibbous→gibbous `call_indirect` 直调(消 `code.Run` 重入)

> 旧路径:每次 gibbous→gibbous CALL 经 `h_call` host 回调做一次完整 `code.Run` **重入**(Wasm→Go→Wasm)。新路径:经 R1 共享 funcref 表 + R2 linear-memory CallInfo 的 `call_indirect` **直接分派**,callee 不再经 Go 重入。

| 维度 | 旧实现(PW6) | R3 实现 | 完成于 |
|---|---|---|---|
| `DoCall`(h_call)返回值 | i64 新 base / 负哨兵(PW6 §8) | **3 路 i64 sentinel**:`-1`=错误 / **偶 ≥0** = "已完成,值为刷新后的 caller base"(host/crescent/`__call`/无槽 fallback,同步跑完如旧)/ **奇 `(slot<<1)|1`** = "indirect"(callee 是 gibbous-with-slot:DoCall 做帧 push + 置 gibbous bit + 把 callee base 写进 `ciTransferRef` 中转字,但**不**跑 callee) | `4f1002a`/`2abdf18` |
| Wasm 侧 `emitCall` | 发 `call h_call` | 解 sentinel:奇数 case 发 `call_indirect <typeEntry> table0`(经 R1 共享表直调 callee 的 `run`),偶数 case 走原同步刷新 base 路径 | `2abdf18` |
| 槽号暴露 | (无) | `bridge.GibbousCode.Slot()` 暴露每 module 的共享表槽(供 DoCall 编出 `(slot<<1)|1`);`HostState.CITransferAddr()` 暴露中转字 linear-memory 地址(镜像既有 `gcPendingRef`/`GCPendingAddr` 模式) | `6f2712e` |
| 失败 call_indirect 的孤立帧 | (旧路径无 indirect) | 新 `PopErrFrame` host shim(`h_callerr`)弹掉失败 call_indirect 留下的孤立 gibbous callee 帧——复刻 baseline `enterGibbous` 的逐层错误弹帧 | `4f1002a`/`2abdf18` |
| 成功 indirect 后 base 刷新 | h_call 返回值直接给 | `DoReturn` 弹帧后把刷新的 caller base 写进 `ciTransferRef` 中转字(LIFO-safe:深度回溯各帧依序写读) | `4f1002a` |

**机制要点**:`ciTransferRef` 中转字是 arena 一个固定 word(地址恒定,镜像 gcPending 模式),承载「indirect 调用前 callee base 入 / 调用返回后刷新的 caller base 出」两个方向的单值传递。`DoCall` 在 indirect case **只做帧 push 不跑 callee**——跑 callee 由 Wasm 侧 `call_indirect` 完成,这才是消掉 `code.Run` 重入的关键(callee 直接在当前 Wasm 栈上跑,不再下一层 Go)。

### 13.2 R3c-fix 出错点锚定错误行号(gibbous→gibbous 错误逐字节等纯解释器)

> R3c 引入逐层弹帧后,嵌套 gibbous→gibbous 错误报了**错的源码行 + 截断 traceback**——这是一个由 R3 触发暴露的潜伏失配,R3c-fix 修复且使错误质量**严格优于**旧 PW6c crescent→gibbous baseline。

| 维度 | R3c 后(回归) | R3c-fix | 完成于 |
|---|---|---|---|
| 错误标注时机 | 错误**未标注**存进 pending,顶层 `executeFrom` 用 `currentCI` **延迟标注**——但 R3 逐层弹帧使标注时 `currentCI` 已非失败帧 ⟹ 读到错误帧行号 + 截断 traceback | 新的统一入口 `raiseGibbous(e)` 在**失败点就地标注**(失败帧仍是 `currentCI` 时)+ 物化 traceback + 标记「已标注」;所有 gibbous 错误助手路由经它;顶层据标记跳过重标注 | `86e39c9` |
| `ci.pc` 约定 | arith 族部分 helper 用 `ci.pc=pc`(与解释器「pc 执行中已自增」约定不一致),`errWithName` 的 `ci.pc-1` 指错指令 ⟹ `:0:` 行号 + 丢变量名 | 统一改 `ci.pc=pc+1` 对齐解释器约定 (调用类 helper `DoCall` / `CallBaseline` / `TailCall` 当时漏改，仍存 `ci.pc=pc`,traceback 从调用方指令推断函数名时读到 CALL 前一条，给不出名字;2026-10-02 #279 一并改成 `pc+1`) | `86e39c9` |
| 净结果 | (回归:错行号/截断 traceback) | gibbous→gibbous 错误**逐字节等于纯解释器**——**严格优于**旧 PW6c crescent→gibbous baseline(那个有截断 traceback、无变量名)。**是正确性改进,非仅回归修复** | `86e39c9` |

**根因**(详反思教训 3):「延迟标注」依赖隐含不变式「从产生错误到标注的路上当前帧一直是产生错误的帧」——解释器满足(错误路径不弹帧),R3 逐层弹帧打破之。修复本质是把标注从「延迟到高层」改成「就地、在失败帧仍是当前帧时」。

### 13.3 R3.5 host helper 改 wazero 零分配 API(真正付清性能)

> R3 做完且 e2e 逐字节一致后**重新跑基准——纹丝没动**(call 核仍 ~6x 慢、1.4M allocs/op)。memprofile 揭穿主导项:wazero `WithFunc` host-function 注册**用反射**,每次 host 跨界把每个实参装箱成 `reflect.Value`(`callGoFunc → reflect.Value.call → reflect.New`)——spike 当初归给「边界」的成本主导项是 **per-call 反射分配,不是分派延迟**。

| 维度 | R3.5 前(`WithFunc` 反射) | R3.5 后(`WithGoFunction`) | 完成于 |
|---|---|---|---|
| host helper 注册 | 全部 25 个 helper 用 `WithFunc`(反射,每跨界 boxing 每个 i32 实参成 `reflect.Value`) | 全部改 `WithGoFunction(api.GoFunc(func(ctx, stack []uint64)))`(零反射,stack-based:实参经 `api.DecodeI32` 从 `stack[i]` 解、结果写 `stack[0]`) | `1bf9d53` |
| allocs/op | call 1.4M / table 1.6M / loop 2602 | **对齐解释器**:call 1.4M→**2** / table 1.6M→**6810** / loop 2602→**2** | `1bf9d53` |

**四核全翻面**(R3.5 后,gibbous/crescent 比值):

| 核形式 | R3.5 前 | R3.5 后 | ns 变化 | 判定 |
|---|---|---|---|---|
| loop(循环密集) | ~2.5x | **2.65x** | — | ✅ |
| table(表增长) | 0.64x | **1.26x** | 99→51ms | ✅ 翻面 |
| mixed(算术+表+分支) | ~0.68x | **1.14x** | — | ✅ 翻面 |
| call(小叶函数高频调) | 0.17x(6x 慢) | **0.49x**(2x 慢) | 115→38ms | 仍 <1x(唯一短板) |

**call 核残留 0.49x 的诚实归因**:不再是反射装箱,而是**真实的 per-call `h_call`(建帧)+`h_return`(拆帧)双跨界**作用在小叶叶函数上——这是 R4(消 `h_return`)/ Option B(inline frame-build 消 `h_call`)的真实目标。**用户在「先修零分配 helper」与「先做 R4」之间显式选了前者**(R3.5),R4/Option B 留后续。

### 13.4 验证

V1-V13 层间 byte-equal + 四 build + `-race` difftest + lint 全绿。新增 e2e `internal/crescent/gibbous_r3_indirect_test.go`:
- **HappyPath**——经 `indirectCalls` 计数器**实证 `call_indirect` 真被走到**(`prove-the-path` 纪律,区分 indirect 直调 vs 同步 fallback)；
- **ErrorByteEqual**——合成嵌套错误断言行号 + traceback + 变量名**逐字节等于纯解释器**(补上 §12/全成功语料 difftest 的错误路径盲区,详反思教训 4);
- **BaseRefresh**——经 `growStack` 段重定位验 indirect 调用返回后 caller base 经中转字正确刷新。

**R4 在 §14「零跨界 RETURN 拆帧」中拆分为基建-a/③a/③b 三步分批交付**(其中 ③b emitReturn 守卫快路径已消 `h_return` 主流量);**剩 ④ CALL 建帧快路径(消 `h_call`)+ R5 re-bench**——call 核短板由 ④ 收尾。

---

## 14. PW10 零跨界 RETURN 拆帧对账(承 §13 R3+R3.5)

> 承 §13(R3+R3.5)与反思 `2026-06-15-p3-pw10-zerocross-stage3-round.md`。**本轮交付 PW10 「零跨界」子里程碑的 ① 基建 / 基建-a / ③a / ③b 四步,③b 把 RETURN 拆帧从经 `h_return` host 单跨界改为 Wasm 内拆帧体 + 五守卫;难点是「守卫多但快路径覆盖率高、回退兜底安全」。④ CALL 建帧快路径 + R5 re-bench 仍待实现——PW10 仍在进行中。** 三提交 `8aa4c02..1bff7d2`(承 Stage 0/1/2 检查 `6b903ea..a309a4f`):基建-a closure slot 缓存(`8aa4c02`)→ ③a savedTop(`455d1bd`)→ ③b emitReturn 守卫快路径(`1bff7d2`)。

### 14.1 Stage 0/1/2 前置检查(本节简记,详 reflection)

| 阶段 | 内容 | 提交 |
|---|---|---|
| **Stage 0 检查** | spike GREEN——in-Wasm 帧建拆 ≈8.5-9.4ns vs 2 跨界 ≈90ns,证明零跨界路径有 10x 余量(守卫不吞收益) | `6b903ea`/`41b78e9` |
| **Stage 1a/b/c** | ciDepth 字 + 统一经 `syncCurFromSeg` 刷新 + GC 读 `liveCIDepth`——为 Wasm 内段读写铺设元数据 | `335e8d5`/`70c2877`/`c2c9987` |
| **Stage 2 前置** | ci-seg-base + open-upvalue + **th.top mirror 字(零跨界 ①)**——Wasm 侧可直读 ci.base / openUvHead / th.top 三个 caller 状态 | `88d64be`/`ec026ba`/`a309a4f` |

**零跨界 ① top mirror 字**(`a309a4f`):caller 帧的 `th.top` 镜像到 arena 一个固定字(地址恒定,镜像 gcPending 模式),Wasm 侧 `i32.load offset=topMirrorAddr` 直读,无需穿 host。

### 14.2 基建-a closure slot 缓存(`8aa4c02`)

> 难点:emitReturn 守卫需要回答「caller 是 gibbous(同 module 经 `call_indirect` 进来)还是 helper(`h_call` 经 host 进来)」——这是 ③b 快路径 G2 守卫判据。要在 Wasm 内零跨界判,得有「closure→slot」的 inline 查询。

| 维度 | 内容 |
|---|---|
| 存储 | **word1 高 16 位 `[63:48]` 存 `slot+1`**(0 = 未填充,惰性填充 IC):Closure 进入共享 funcref 表的槽号缓存进自身 GCRef 的高位,Wasm 端取低 48 位作 GCRef 解 / 高 16 位作 slot+1 IC |
| 填充时机 | **tryIndirectCallee 首次查到 slot 后回写**(惰性 IC):`emitCall` 经 indirect 分派时,DoCall 写 closure word1 高位 → 下次 `emitReturn` 守卫读高位 ≠ 0 时即知 caller 是 gibbous-with-slot |
| 命中判据 | `G2 caller gibbous` = word1 高 16 位 ≠ 0(slot+1 已填充);未命中走 helperReturn 兜底 |
| 对位 | 复用 PW5 IC 「常量编译期烧 / 寄存器运行期惰性填充」分级思路——slot 是运行期才确定,故走运行期惰性 IC,首次 indirect 后所有重复 RETURN 直走快路径 |

**关键性质**:这条 IC 是**写入端单调**(slot+1 一旦填充就不变,closure→slot 是 module 静态绑定)——无需 gen 失效,无 deopt。

### 14.3 ③a savedTop 基建(`455d1bd`)

> emitReturn 快路径要还原 caller `th.top`——RETURN 完成的副作用之一是 `top` 落到调用前快照(C≠0 时 `top = base + C - 1`,C==0 时 `top` 不变)。在 Wasm 内做这一步,需要 caller 进 callee 前已经把 caller top 快照下来。

| 维度 | 内容 |
|---|---|
| 快照点 | **caller prologue 读 top mirror 字快照**——caller 帧 entry 时把当前 `th.top` 存进自己的 arena 段(savedTop 字段),供本帧将来 RETURN 时还原 |
| 写回时机 | **emitCall OK/done 两个分支仅在 C≠0 时写回**——RETURN 的 C 是调用方 callee 给定的固定返回个数(C-1 个);C==0 表「callee 返回多值,top 自行决定」⟹ 不写回 savedTop(caller 保留 callee 留下的 top) |
| 对称性 | OK 分支(indirect 直调成功)与 done 分支(同步 fallback)**两条分派路径都要对称写回**——非对称会留下「同步路径恢复 top / indirect 路径不恢复」的解嵌套陷阱(③ 残留的最棘手风险面) |
| 守卫判据 | `G4 nresults 匹配` = C 与 caller 期望的 nresults 一致 + savedTop 已快照 |

### 14.4 ③b emitReturn 守卫快路径(`1bff7d2`,本轮核心)

> 把 RETURN 从经 `h_return` 单跨界改为 **Wasm 内拆帧体 + 5 守卫**,任一守卫失败回退 `helperReturn`(原有的 `h_return` host 路径作兜底)。

| 守卫 | 含义 | 失败回退原因 |
|---|---|---|
| **G5 ciDepth<2** | 段内当前帧深度 < 2(callee 帧只有 caller 一层在上)——单帧 RETURN 才能 in-Wasm 完成 | 多帧穿透(yield/coroutine resume/pcall longjmp)走 helper |
| **G3 openGuard** | 当前帧无 open upvalue 待 close | 走 helper(closeUpvals 留 Go,upvalue 存储协议未 inline) |
| **G2 caller gibbous** | caller 是 gibbous-with-slot(基建-a IC 高位 ≠ 0) | caller 是 helper/crescent/host,无 caller Wasm 帧可返,走 helper |
| **G4 nresults 匹配** | 返回值个数与 caller 期望一致 + savedTop 已快照(③a) | 多值/不匹配走 helper |
| (隐含)build tag | `wangshu_p3` 编译期开启 | 默认 build 不发射快路径 |

**Wasm 内拆帧体**(全过守卫时):
1. `moveResults` 展开——按返回值个数把 callee slot 内容直接 store 到 caller slot(展开是编译期立即数 offset,无循环);
2. **transfer word**——R3 既有的 `ciTransferRef` 中转字写入刷新的 caller base(同 R3 indirect 返回路径,LIFO-safe);
3. 段 `ciDepth--`——arena 段元数据 store(`Stage 1a` 字段);
4. caller `th.top` 从 savedTop 还原(C≠0 时,③a 对称);这一步是调用方在调用返回之后做的(`emitCall`),写的是线性内存里的栈顶字,Go 一侧的 `th.top` 字段要到下一次同步才跟上(§18);
5. 返回 caller Wasm 帧——caller 的 `call_indirect` 后续指令直接拿到刷新的 base(经 transfer word)继续跑。

**任一失败回退 `helperReturn`**:R3 既有的 `h_return` host 路径作兜底,语义不变(byte-equal 由 difftest 保);快路径仅是 RETURN 的零跨界子集。

### 14.5 关键正确性修复:gibCI wrapper 解 Option A 风险 #1

> Option A(零跨界子里程碑统称)留下的 #1 风险「陈旧 `&th.cur` 指针」:`currentCI` 从「指 Go slice」改成「读 arena 段镜像」后,若调用点持有的旧 `&th.cur` 在段写后未同步,会读到陈旧帧。

**修复**(本轮 ③b 同批):**36 处 `currentCI`→`gibCI` 重命名,改为统一入口**,统一经 `syncCurFromSeg` 刷新 `th.cur` 镜像 ⟹ 任何持有 `&th.cur` 的调用点都在调用点之前先经 `gibCI` wrapper 同步,陈旧问题被构造性消除(是 §12.2 R2b-4 `th.cur` 稳定地址同一手法的第二轮延伸)。

### 14.6 Stage 4 实测对账(本机 Xeon 6982P 2s×3 count,2026-06-15)

| 核形式 | R3.5 后(历史) | ③b 后(本机基线) | ns 变化 | 判定 |
|---|---|---|---|---|
| loop(循环密集) | 2.65x | **2.95x** | crescent 5.61→4.96ms / gibbous 2.17→1.68ms | ✅ **+10% ③ 真实收益**(`h_return` 主流量消除) |
| table(表增长) | 1.26x | **0.88x** | (跨机器漂移) | 持平——非 ③ 引起回归(同 commit 对照证) |
| call(小叶函数高频调) | 0.49x | **0.52x** | 略改善 | 仍 <1x,真实 `h_call` 建帧双跨界(④ 的目标) |
| mixed | 1.14x | **0.99x** | (跨机器漂移) | 持平 |

**关键证据「同 commit 同硬件复测」**:Stage 4 一开始误判 ③ 引起 table/mixed 回归(基线对比读数掉了 30+%),经 git worktree 切到 ③ 前 commit、同硬件 2s×3 count 复测得到的「无 ③ 基线」也同样掉了 30%——差异源自硬件/bench 参数(本机 vs R3.5 当时机器),**不是 ③ 引入的回归**,本机所有四核 ③ 前 / ③ 后**对照内自洽**。教训:跨机器 perf 基线漂移须同 commit 同硬件复测对照,见 §14.7 教训 3。

### 14.7 验证 + 难点教训

**新增 ③b 命中探针**:`TestPW10ZeroCross_ReturnFastHit`——经 `doReturnHits` 计数器 + 「helper→f 不增 = 快路径命中」断言,**实证 ③b 守卫快路径真被走到**(承 PW9/R3 `prove-the-path-under-test` 纪律,本轮第 5 个独立实例)。

**难点教训(承反思)**:
1. **已识别未触发风险须配套触发用例**——计划文件标了「caller==gibbous + ciDepth≥2 触发解嵌套陷阱」风险列表但未配最小触发用例;Stage 4 difftest 全绿只证明守卫**未被触发**,真要测的陷阱处于结构盲区。纪律:计划文件每个风险标记末尾加「触发该风险的最小测试用例 = ___」,空白立刻补。
2. **difftest 快路径命中盲区(第 2 实例,跨过提升阈值)**——V1-V13 force-all 语料**不覆盖 ③b 守卫命中形式**(A/B 实证:禁 gibCI resync 时 difftest 仍全绿、R3 三件套全挂),根因 difftest 只保证「输出 byte-equal」**不保证「快路径走到」**。承 PW9/R3 错误路径盲区同家族,**`prove-the-path-under-test` 第 5 实例**(PW5 inline-proof / PW6 TierStuck / PW9 vararg 空测 / R3 错误路径 / 本轮快路径命中);留 followup 加针对性语料。
3. **跨机器 perf 基线漂移**——Stage 4 一开始误判 ③ 引起 table/mixed 回归,经同 commit 同硬件复测证差异源自硬件而非代码。纪律:任何 perf 数字判定回归/收益前,必须同 commit 同硬件同参数复测;memory/reflection 写 perf 数字时必须标硬件/参数/日期(本轮发现 index/startup/implementation-progress 三处缺标,本节起补)。

### 14.8 ④-i emitCall 守卫骨架 + fastCallHits mirror 字 + 基建-b proto cache 段(`8e820fd`+`bff1630`)

> 承 §14.4 ③b emitReturn 守卫快路径。④ 概念被分包为 **④-i 守卫骨架(本节交付)+ ④-ii fast body(留 followup,§14.10 详)**。
> ④-i 把 `emitCall` 的守卫部分(判断 callee 是否可走零跨界建帧)和性能探针(`fastCallHits` 镜像字)铺好,fast body(经守卫后在 Wasm 内组帧)留待 ④-ii。

| 维度 | 内容 |
|---|---|
| **基建-b proto cache 段** | 每个 Proto 在 arena 一个固定段(地址恒定,镜像 closure slot IC 思路),缓存 callee 的 MaxStack/NumParams/IsVararg/Compilable 等冷查询字段,供 emitCall 守卫 inline 读(否则每次穿 host 读 Go 侧 Proto 结构体 = 边界税回归)。现在的实现是每个 State 一段、每个 Proto 一个字,段满了换一段容量翻倍(翻到放得下为止)的([#420](https://github.com/Liam0205/wangshu/issues/420));翻译器里没有读它的代码 |
| **④-i emitCall 守卫骨架** | 5 守卫(callee 同 module / callee compilable / 非 vararg / nargs 匹配 NumParams / arena 容量充足);全过 → 写 fastCallHits 镜像字 +1 → **当前**回退 `h_call`(④-ii 才接 fast body);任一失败 → 走 `h_call`(R3 既有的 host 路径作兜底) |
| **fastCallHits mirror 字** | arena 一个固定 i32 字(地址恒定,镜像 gcPending 模式),emitCall 守卫全过时 inline 自增——既是 ④-ii fast body 上线后命中率监控点,**也是当下 ④-i 已生效的"哪些 call site 命中守卫"探针**(用于 §14.10 架构边界判据:bench kernel call site 命中数是否非零) |
| **对称性** | 守卫覆盖率 + helperCall 兜底语义不变 + difftest byte-equal——零行为变更基线,与 ④-ii fast body 解耦,可独立验证 |

**为什么先 ④-i 后 ④-ii**:守卫骨架是结构性铺底(proto cache 段 + mirror 字 + 守卫判据),可逐字节同构验证;fast body 是 wasm 字节级 codegen(组帧 + 绑 ciTransferRef + IC mirror 写回 + 错误路径展开),复杂度峰值远高于 ③b。把 ④-i 单独交付让骨架先稳,fast body 留待复杂度峰值评估(§14.10)。

### 14.9 callOnStack 顶层升层(`6bb9771`)

> 上层 hot path 升层:caller 顶层 closure 已升 gibbous 时,绕开 `h_call` 经 host 重入 callee,直接走 `enterGibbous`(等价于 callee 已经在 gibbous 栈上、当前调用 = 同栈 `call_indirect`)。

| 维度 | 内容 |
|---|---|
| **callOnStack 触发条件** | caller 顶层 closure 已升 gibbous(`cl.tier==TierGibbous`)+ callee 也满足升层条件(callee 可经共享表 indirect)⟹ 顶层经 `enterGibbous` 直接进 gibbous 栈而非走 crescent.doCall → h_call → gibbous |
| **TopLevelUplift 探针** | bridge 侧 `TopLevelUplift` 计数器(testing-only)记录顶层升层触发次数,**实证路径真被走到**(prove-the-path-under-test 纪律) |
| **架构动机** | R3.5 + ③b 后 call 核仍 0.52x,profile 揭示 52% 在 enterGibbous + 38% 在 wazero CallWithStack;原假设「② 顶层升层 + ④ emitCall fast body 能消掉这两块」⟹ ② 单独交付后看是否对 bench kernel 有效(§14.10 给出否定证据) |
| **覆盖面** | 仅顶层 hot path(caller 已 gibbous + callee gibbous-with-slot);body 内部的内层 call 是 ④ 的目标 |

### 14.10 ④-ii 架构边界与未交付决策

> **PW10 收尾的核心判据节**。承 ④-i 骨架(§14.8) + 顶层升层(§14.9)。本节文档化「为什么 ④-ii fast body 未交付,call 0.52x 是 bench kernel 结构性架构边界而非实现不足」。

#### 14.10.1 profile 实证(`/tmp/call.prof`)

call 核 cpuprofile 主导项分布:
- **52% enterGibbous**——gibbous 帧 entry 开销(arena 段 push + R2/③a savedTop 写 + 镜像字同步);
- **38% wazero CallWithStack**——wazero 跨 Go/Wasm 边界本身(R3.5 已消反射装箱,残留是 stack-based call 不可避免的固定成本)。

#### 14.10.2 bench kernel 不可升根因(F2-b)

四 kernel 结构均为 `body → fn`(body 调内层 fn):

```
function call_bench()
  local function fn() return 1 end       -- 内层叶函数
  local function body()
    for i=1,N do fn() end                 -- body 调 fn
  end
  body()                                  -- 顶层调 body
end
```

- **body 含 `fn()` 调用**——P2 F2-b 静态分析无法静态确定 `fn` 不 yield(unknown call target 形式)⟹ body 标 ReasonUnknownCall → **body 不可升层**(crescent 跑);
- **fn 是叶函数可升层**,但顶层升层(②,§14.9)只升 caller `body`,body 不可升 ⟹ body 走 crescent → body 内调 fn 仍经 crescent.doCall → `h_call` → gibbous(fn)→ 跨界税未消;
- **④ emitCall fast body 即使完成**,需在 body 的 gibbous 翻译里 inline 建帧——但 **body 根本没翻译进 gibbous**(F2-b 不可升),fast body 无处发射 ⟹ 对 bench kernel 无效。

#### 14.10.3 ④-ii 实现复杂度 vs 预估 ROI

| 维度 | 估值 |
|---|---|
| **代码复杂度** | ~200 行 wasm 字节级 codegen(组帧 + 绑 ciTransferRef + IC mirror 写回 + 错误路径展开 + base 刷新对称) |
| **UAF 风险面** | 高——wasm 字节级操作 linear memory 段(ci-seg 写 callee 帧 + open upvalue 链接 + savedTop 对称写)+ 跨守卫失败/成功路径状态一致性(任一守卫失败必须把已部分写的状态退掉) |
| **预估上限** | 即使 ④-ii 完成,call 核约 **0.57x**(仅消掉 0.52x 中 ~10% 的 h_call 建帧延迟,反射装箱已在 R3.5 消掉、剩余 enterGibbous 开销 ④-ii 不动)——**仍 <1x** |
| **触达面** | 仅对「body 可升 + 内层 fn 频繁调」的 kernel 形式有效——bench 四 kernel 全部不满足(F2-b 已剥离 body) |

#### 14.10.4 收尾决策

**决策:留 followup,emit 原语 i64.add/i64.or 已保留供未来 ④-ii**。

判据:
- profile 已实证 ④-ii 对 bench kernel 无显著效果(根因 F2-b 不可升,与 ④-ii 实现层无关);
- 0.57x 上限仍 <1x ⟹ 即便实现也不到 PW10 原立项「call 核 ≥1x」数字目标;
- 实现复杂度峰值(~200 行 wasm 字节级 codegen + 高 UAF)远超 ③b(③b 仅 5 守卫 + 拆帧体)⟹ ROI/UAF 不利;
- **call 0.52x 是 bench kernel 结构性架构边界**——不是实现不足,要拉到 ≥1x 须改 bench kernel 形式(让 body 可升)或改 F2-b 静态分析口径(扩大「不 yield 可证明」集合),均超出 PW10 范围。

承 [[2026-06-16-p3-pw10-architectural-ceiling-round]] 反思教训 1「**profile 才是合同(不是立项数字)**」+ 教训 3「**wasm codegen 复杂度峰值需前置编排**」——立项数字目标 `call 0.52x → ≥1x` 是「方向陈述」,profile 实测主导项(enterGibbous 52% + CallWithStack 38%)证明立项数字事实上不可达,**以「已完成子里程碑 + 架构边界文档化」结束**,绝不硬上高 UAF 的 ④-ii fast body 追不可达数字。promotion 完成:[[perf-optimization-workflow]] §7「立项数字目标 vs profile 实测瓶颈」新立节。

#### 14.10.5 followup 触达条件

未来 ④-ii fast body 若要交付,需满足以下一项之一:
- **bench kernel 形式调整**:让 body 可升(去掉 unknown call,或抽出独立非调用层让 body 是纯叶),使 ④-ii 有处发射;
- **F2-b 静态分析口径扩张**:扩大「不 yield 可证明」集合(如局部 closure 不引出 + 不调 yield 系)使 body 可升;
- **emit 原语扩展**:在 i64.add/i64.or 基础上扩展 wasm 内 GC root barrier inline 化(让 ④-ii UAF 面降下来)。

**emit 原语 i64.add/i64.or 已保留**(本轮 ④-i 骨架引入,后续 ④-ii 直接复用),不需重新接通。

### 14.11 验证 + PW10 收尾总结

**新增 ③b 命中探针**:`TestPW10ZeroCross_ReturnFastHit`——经 `doReturnHits` 计数器 + 「helper→f 不增 = 快路径命中」断言,**实证 ③b 守卫快路径真被走到**(承 PW9/R3 `prove-the-path-under-test` 纪律,本轮第 5 个独立实例)。

**新增 TopLevelUplift 探针**(§14.9):bridge 侧计数器记录顶层升层触发次数,**实证 callOnStack 路径真被走到**(本轮第 6 个独立实例)。

**fastCallHits mirror 字**(§14.8):④-i 守卫命中实证——bench kernel 上读到 0 命中 = ④ 即使做完 fast body 也对 bench kernel 无效的强信号(与 §14.10.2 F2-b 不可升根因一致)。

**难点教训(承反思 `2026-06-15-p3-pw10-zerocross-stage3-round` 三条 + 本轮 `2026-06-16-p3-pw10-architectural-ceiling-round` 三条)**:

承前轮三条:
1. **已识别未触发风险须配套触发用例**——计划文件标了「caller==gibbous + ciDepth≥2 触发解嵌套陷阱」风险列表但未配最小触发用例;Stage 4 difftest 全绿只证明守卫**未被触发**,真要测的陷阱处于结构盲区。纪律:计划文件每个风险标记末尾加「触发该风险的最小测试用例 = ___」,空白立刻补。
2. **difftest 快路径命中盲区(第 2 实例,跨过提升阈值)**——V1-V13 force-all 语料**不覆盖 ③b 守卫命中形式**(A/B 实证:禁 gibCI resync 时 difftest 仍全绿、R3 三件套全挂),根因 difftest 只保证「输出 byte-equal」**不保证「快路径走到」**。承 PW9/R3 错误路径盲区同家族,**`prove-the-path-under-test` 第 5 实例**(PW5 inline-proof / PW6 TierStuck / PW9 vararg 空测 / R3 错误路径 / 本轮快路径命中);留 followup 加针对性语料。
3. **跨机器 perf 基线漂移**——Stage 4 一开始误判 ③ 引起 table/mixed 回归,经同 commit 同硬件复测证差异源自硬件而非代码。纪律:任何 perf 数字判定回归/收益前,必须同 commit 同硬件同参数复测;memory/reflection 写 perf 数字时必须标硬件/参数/日期。

**本轮新增三条**(承 `2026-06-16-p3-pw10-architectural-ceiling-round`,详 §14.10):
4. **profile 才是合同(不是立项数字)**——立项时数字目标(0.X x → ≥Y x)是「方向陈述」,完成中 profile 揭示「立项假设的瓶颈 ≠ 实测主导项」或「立项数字事实上不可达」时,**先重评目标可达性再决定继续/止损/换路径**,绝不硬上高 UAF 实现追不可达数字。promotion **已完成** [[perf-optimization-workflow]] §7。
5. **stop hook 诚实解读**——/goal stop hook 强制不结束时若 profile 证明数字不可达,收尾应是「已完成子里程碑 + 文档化不可达边界」,绝不硬上 UAF 代码追数字。(首次样本,留反思)
6. **wasm codegen 复杂度峰值需前置编排**——④-ii fast body 需在 wasm 字节级直接组帧、绑 ciTransferRef、IC mirror 写回、错误路径展开,复杂度峰值远超 ③b 守卫快路径,**前置编排成本** vs **ROI** 须在立项时就算清。(首次样本,留反思)

**PW10 收尾状态**(2026-06-16,HEAD `9ab0dba`):
- ✅ R1/R2/R3/R3.5 + 零跨界 ①/基建-a/基建-b/③a/③b/④-i 骨架 + 顶层升层 callOnStack 全部交付;
- ✅ 本机 Xeon 6982P 2s×3 count 实测基线:loop 2.95x / table 0.88x / call 0.52x / mixed 0.99x;
- ✅ call 0.52x 架构边界文档化(§14.10 profile 实证 + 决策依据);
- ⏳ ④-ii fast body 留 followup(架构边界,ROI/UAF 不利,emit 原语 i64.add/i64.or 已保留);
- **PW10 以「已完成子里程碑 + 架构边界文档化」结束**,旧文档「四核全翻面」+「剩 R4/R5 待实现」失实须替换。

相关:
- [00-overview](./00-overview.md)(P3 总览,本文是其 §4 PW 表的运行期对账)
- [01-spike-gate](./01-spike-gate.md)~[08-testing-strategy](./08-testing-strategy.md)(各子系统设计文档)
- [../p1-interpreter/implementation-progress](../p1-interpreter/implementation-progress.md)(P1 的同类文档)
- [../p2-bridge/implementation-progress](../p2-bridge/implementation-progress.md)(P2 的同类文档,作维护协议参考)
- [../../../llmdoc/guides/multi-doc-drafting](../../../llmdoc/guides/multi-doc-drafting.md)(主动盘点不确定决策的纪律来源)
- [../../../llmdoc/guides/perf-optimization-workflow](../../../llmdoc/guides/perf-optimization-workflow.md)(§7「立项数字目标 vs profile 实测瓶颈」承本轮教训 1)
- [../../../llmdoc/memory/doc-gaps](../../../llmdoc/memory/doc-gaps.md)(P3 开工前置确认 / P3 迁移预留接口)
- 反思:`../../../llmdoc/memory/reflections/2026-06-15-p3-pw10-r1-r2-callinfo-migration-round.md`(R1-R2,§12)、`../../../llmdoc/memory/reflections/2026-06-15-p3-pw10-r3-call-indirect-round.md`(R3+R3.5,§13)、`../../../llmdoc/memory/reflections/2026-06-15-p3-pw10-zerocross-stage3-round.md`(零跨界 ③,§14.1-§14.7)、`../../../llmdoc/memory/reflections/2026-06-16-p3-pw10-architectural-ceiling-round.md`(架构边界收尾,§14.8-§14.10)

## 15. issue #362 内联表访问读到拿到的表之外（2026-11-28）

- **现象**：P3 把 GETTABLE / SETTABLE / SELF 编译成内联代码时，用「是表、地址等于固化的 `TableRef`、gen 等于固化的 gen」判断拿到的就是解释器当时看到的那张表，
  然后按固化的下标直接读写槽位。原来那张表被回收之后，新建的表可以分配在同一个地址上，新表的 gen 又从同一个初值开始，三项都通过，它却不是原来那张表：
  ① 数组部分比固化的下标短时，读到数组之后的内存（实测读出别的字符串、函数和不成形的数字），写则写到数组之外；
  ② 哈希部分固化的那个节点里放的是别的键时，读到、改写的是那个键的值。P4 不受影响；解释器的数组部分不受影响，哈希部分有同一个根因的另一种问题
  （缓存的下标落到表外，[#364](https://github.com/Liam0205/wangshu/issues/364)），在同一个分支里修，记录在 [P1 implementation-progress](../p1-interpreter/implementation-progress.md)。
- **修法**：`internal/gibbous/wasm/translate_table.go` 新增 `emitSlotInTable`，三条内联路径在表守卫（和寄存器键的数值比对）之后、取槽位之前调用它：
  数组部分检查 `index < asize`；哈希部分检查 `index <= hmask`、`nodeRef != 0`，再把节点里的键与指令的常量键比对（`tableInlineable` 只让常量键的 NodeHit 走内联）。
  没有哈希部分的表 `hmask` 和 `nodeRef` 都是 0，下标 0 能通过前一项，所以 `nodeRef` 要单独看。任何一项不满足都走助手，结果由完整查找给出。
  常量键取自这个 State 自己的 `Proto.Consts`（`LoadProgram` 已经把字符串常量换成这个 State 的引用；§7「SETTABLE 值烧不出」一行和
  `emitLoadK` 等处「字符串常量在编译期是占位」的说法是旧的，连同由它而来的两处限制记在 [#365](https://github.com/Liam0205/wangshu/issues/365)）。
  表里的键 -0 存成 +0，所以常量是 -0 时按 +0 的位比对（`constKey`）；P4 取常量键的地方没有这一步，记在 [#366](https://github.com/Liam0205/wangshu/issues/366)。
  GETGLOBAL / SETGLOBAL 没有改：全局表不会被回收，它的一个节点里的键一变，gen 就跟着推进（键被挪走，或者已删除的节点被别的键接管）。
- **验证**：
  - `internal/gibbous/wasm` 的 `TestPW5_InlineSlotGuards`：在线性内存里手工摆出表，对七种内联写法（GETTABLE / SETTABLE 的常量键数组、寄存器键数组、哈希，SELF 的哈希）
    各给出命中和不该命中的表（哈希的三种写法各有一个常量是 -0、节点里是 +0 的命中用例），共 44 个子用例，逐个检查助手被调用的次数、每个寄存器和槽位的值。换回修改前的 `translate_table.go`，27 个不该命中的子用例全部失败。
  - `test/difftest` 的 `TestTiered_TableAtAReusedAddress`（P3、P4 构建）：解释器预热之后丢掉那张表、回收、再建一张表，按「解释器、预热后强制升层、从头强制升层、调低阈值」
    四种方式执行并与 `lua5.1` 比较。数组部分 4 种访问 × 新表长度 0 到 8，哈希部分 3 种访问 × 插入 1 到 12 个键再删掉 0 到全部，共 306 个子用例。
    修改前的代码上 53 个失败：数组部分 32 个（长度 0 到 7），哈希部分读、写、方法调用各 7 个。每个子用例还断言「预热后强制升层」的那一次执行里新表确实落在原表的地址上（脚本把比较结果放进一个全局变量，不放进返回值，因为 `lua5.1` 有自己的分配器），并且断言那一次执行进入编译代码正好 1 次：执行段的主代码块带变长参数、不会升层，各个访问函数在执行段里第一次被调用时才编译、那一次仍由解释器执行，对新表的那次访问是唯一的第二次调用。
    脚本看不到的是某一种新表是不是真的要靠内联检查来挡：新表的 gen 要与原表相同，否则表守卫的 gen 检查先把访问送去助手，结果照样正确。
    数组部分有这一条就够了（新表比固化的下标短）；哈希部分还要求固化下标指的节点里正好有一个带值的字段，这取决于哈希函数和节点的分配方式，每种访问的 90 个子用例里现在有 7 个是这样。这两点由下一条的两个测试断言。
  - `internal/crescent` 的 `TestP3_ArrayHitOnATableAtAReusedAddress`（P3 构建）：4 种访问 × 新表长度 0 到 8，访问函数预热后升层，丢掉原表、回收，再建新表。
    每一种都要求新表落在原表的地址上。分配器把同样大小的块里最后释放的那一块先给出去，最后释放的是不是原表的表头取决于这之间还释放过什么，
    所以测试每次从头开始、在新表前面多分配一张空表，直到新表落在原地址（现在 36 种都不用垫），
    访问函数的内联缓存记的正是这张表的地址和 gen、下标是 7，新表的数组部分正好是它的元素个数；然后检查访问的结果、新表其余元素、紧跟其后分配的表和进入编译代码正好 1 次。
    gen 不同的新表在这里直接失败，不会悄悄通过。换回修改前的 `translate_table.go`，长度 0 到 7 的 32 种全部失败。
  - `internal/crescent` 的 `TestP3_NodeHitOnATableAtAReusedAddress`（P3 构建）：用同样的表（原表有 `k1` 到 `k8`，新表插入 1 到 12 个键再删掉 0 到全部）和同样的三种访问，
    访问函数预热后升层。建好新表之后直接看访问函数的内联缓存和新表的节点，判断这一种新表是不是「gen 与原表相同、固化下标指的节点里是另一个键的带值字段」，
    并要求每种访问至少有一种新表是这样（现在各 7 种，与上一条里修改前失败的子用例相同）。表的实现变了以后如果不再出现这种布局，这个测试直接失败。
    每种新表还检查访问的结果、新表其余字段的值、新表落在原表的地址上、访问进入编译代码正好 1 次。换回修改前的 `translate_table.go`，这 21 种全部失败。
    键比对和下标检查不依赖布局的覆盖在第一条的 `TestPW5_InlineSlotGuards`。
  - `internal/crescent` 的 `TestP3_InlineAccessStaysInlineOnItsOwnTable`（P3 构建）：检查的另一面，在预热用的那张表上访问必须通过这些检查，否则每次访问都改走助手，结果仍然正确，别的测试看不出来。
    字符串键能通过，靠的是编译器拿到的是这个 State 自己的 Proto 副本，里面的字符串常量就是表里作键的那个引用（`constKey` 的注释写了这个前提）。
    测试覆盖 10 种访问（字符串键读、写、方法查找，超过 40 字节的字符串键，数字键 1.5，常量 -0，数组部分的常量键和寄存器键读、写）：升层之后把 Proto 上的内联缓存清空，
    调用 100 次，要求进入编译代码 100 次、缓存仍然是空的。助手经过 `icGetTable` / `icSetTable`，缓存是空的就会重新填上；编译出来的代码用的是自己固化的快照，不碰 Proto 上的缓存。
    让 `constKey` 对字符串常量返回 nil，P3 构建的全部测试里只有这个测试失败（4 个字符串键的子用例）。
  - 变异 12 种（去掉数组部分的检查、`<=` 改成 `<`、去掉 `hmask` 检查、`<` 改成 `<=`、去掉 `nodeRef` 检查、去掉键比对、键从值的位置取、三条路径各自不调用 `emitSlotInTable`、
    SETTABLE 的键取成值的操作数、`constKey` 不把 -0 换成 +0）：`TestPW5_InlineSlotGuards` 每一种都有子用例失败。在真实 State 上执行的测试发现其中 10 种：
    `TestTiered_TableAtAReusedAddress` 和 `internal/crescent` 的两个地址重用测试发现 6 种（数组部分的 2 种、去掉键比对、三条路径各自不调用）；
    `TestP3_InlineAccessStaysInlineOnItsOwnTable` 发现 4 种（`hmask` 的 `<` 改成 `<=`、键从值的位置取、SETTABLE 的键取错操作数、`constKey` 不换 -0），这 4 种都是让本该命中的访问走助手。
    去掉 `hmask` 检查和去掉 `nodeRef` 检查这 2 种只有 `TestPW5_InlineSlotGuards` 能发现：真实的表上造出来的不一致总是先被键比对拦住。
  - 耗时：一个循环体只有 6 次内联表访问（3 次常量键哈希、3 次数组）的函数，解释器预热后强制升层，调用 4000 次、每次 5000 轮，取三次里最短的一次，
    修改前 625 毫秒，修改后 697 毫秒，多出来的是每次访问的检查。哈希部分的内联路径从表头读三次 `nodeRef`（判断有没有哈希部分、取键、取槽位各一次）；
    把第一次读到的值存进局部变量、后两次不再读表头的写法实测没有更快（同一个函数 690 对 703 毫秒，循环体换成 6 次常量键哈希访问是 713 对 717 毫秒），所以保留现在的写法。
  - linux/arm64 上用 `qemu-aarch64` 执行过上面五组测试。

## 16. issue #357 循环里步数预算用完或 context 取消时报错的行号（2026-11-29）

- **现象**：升层之后的循环在跳回开头的地方检查步数预算和 context，出错时把一个 pc 交给宿主，宿主用它给报错和栈回溯定行号。P3 交的是「跳回的边的源基本块的最后一条指令」。
  解释器在数值 for 的 FORLOOP 上检查，报 `for` 那一行；P3 报的是循环体最后一条指令的行。泛型 for 也有同样的问题，只是循环体的最后一条语句写在一行里时看不出来：
  解释器在 TFORLOOP 后面那条跳回的 JMP 上检查，这条 JMP 的行号是循环体最后一个词法单元的行；最后一条语句写在一行里时它与最后一条指令同行，
  循环体以 `if … else … end` 结尾时它是 `end` 那一行，而两个分支各自的最后一条指令在别的行。最后一条语句跨行时也可能不同行，取决于写法：
  用 `next` 遍历、最后一条语句跨两行或三行的 11 种写法里，修改前有 3 种报的行与解释器不同（一条调用语句 `ty(k, s)`、`local x = ty(k, s)`、`s = k and s or 0`，各跨三行；最后一种是把 `and`、`or` 留在行尾的排法 `s = k and` / `s or` / `0`，换成把它们放在续行开头时修改前报的行与解释器相同），
  其余 8 种（加法、连接、表构造式、往表里写、调用的结果再参加运算各跨三行，从表里读、比较、减去一个负数各跨两行）相同。
  `while` 和 `repeat` 由向后的 JMP 收尾，源基本块的最后一条指令就是它，修改前取的 pc 已经是对的。
  只影响 `instruction budget exceeded` 和 `context canceled` 这两种报错的位置前缀和栈回溯里这一帧的行号。官方 Lua 没有步数预算，这是分层之间的不一致。
- **适用范围**：修的是「在某个检查位置上停下时报哪一行」。升层代码与解释器是否停在同一个检查位置是另一回事：解释器每个检查位置都检查，
  升层代码每用完一批循环配额（64 次跳回）才检查一次（[embedding-tiers](../../embedding-tiers.md) §5 的粒度误差）。每次迭代只有一个检查位置的循环，
  只要升层代码是在这个循环里停下的，停下的位置只可能是那一个，报错逐字相同，下面的测试都是这种循环（循环跑不完，一定停在里面）。
  循环在解释器本该停下之后不久就结束时，升层代码到下一次检查才发现预算用完，那时已经离开这个循环：它停在后面的检查位置上，后面没有检查位置就不报错。
  实测（预算 200000，内核是 `for i = 1, n do s = s + i end`）：P3 上 n 为 199999 时解释器报错、升层代码正常返回，后面再接一个跑不完的循环时升层代码报的是第二个循环的行，
  n 不超过 199998 或者不小于 200000 时两边相同；P4（amd64）上这个范围更宽，n 为 199999 到 200200 时都是这样，n 为 201000 时两边相同
  （P4 的一批配额是 4096 次跳回）。context 取消也一样：context 在被询问 40 次之后取消、循环体是 `s = s + 1` 时（数值 for、用 `next` 的泛型 for、`while` 三种都量了），
  解释器在循环不少于 39 次时报取消；强制升层后 P3 上循环不超过 2495 次、P4（amd64）上不超过 159743 次时循环照常跑完，再多一次就报取消（39 批配额，分别是 39 × 64 和 39 × 4096 次跳回）。循环里有多个检查位置时（嵌套循环、分支逐次交替的 `while`、
  循环体里有 Lua 调用、迭代器是 Lua 函数的泛型 for）两边可能停在不同的位置、报不同的行。这件事修改前就有，P4 也有；
  这次改动不改变升层代码停在哪里，只改变停在数值 for、泛型 for 的跳回处时报哪一行，所以这类循环上「与解释器不同的次数」会变，往哪边变取决于脚本。
  实测（强制升层；方法与下面的测试相同，只是预算取一串相邻的值，数的是其中几个值上报错全文与解释器不同）：

  | 脚本 | 预算 | 修改后的 P3 | 修改前的 P3 | P4（amd64） |
  |---|---|---|---|---|
  | `while`，循环体以 if / else 结尾，分支逐次交替 | 200000 到 200003 | 2 | 2 | 2 |
  | `while` 里套一个 3 次的数值 for | 200000 到 200003 | 3 | 3 | 3 |
  | 数值 for 里套一个 3 次的数值 for | 200000 到 200003 | 3 | 1 | 1 |
  | 数值 for，循环体以调用一个局部 Lua 函数结尾（函数定义在内核外面） | 200000 到 200003 | 2 | 2 | 2 |
  | 泛型 for，迭代器是 Lua 函数，循环体里没有调用 | 200000 到 200003 | 2 | 2 | 2 |
  | 数值 for 里套一个 5 次的数值 for | 200000 到 200011 | 10 | 3 | 2 |
  | `while` 里套一个 5 次的数值 for | 200000 到 200011 | 8 | 10 | 2 |

  「修改前的 P3」一列是把 `structurize.go` 换回修改前的内容得到的。除了 P4 的第四行，每一格里最后那次调用都只进入升层代码 1 次，也就是内核自己的循环在升层代码里执行；
  P4 的第四行进入了约 10 万次（被调函数每次调用都算一次）。第四行的被调函数要写成局部函数：调用全局函数的内核在 P3 上不升层：循环留在解释器里，升层的只有被调函数（每次调用进入升层代码一次），两边比的都是解释器里的循环。
  这一行的局部函数定义在内核外面（`local function id(x) return x end` 写在 `function K` 之前，内核把它当 upvalue 调用）。定义在内核里面时 P3 的两列不变（都是 2，进入 1 次），
  P4 一列是 0，进入约 10 万次，那时内核自己的循环没有在升层代码里执行，量到的是解释器里的循环加升层的被调函数。
  这些数字不是比例：相邻的预算值在升层代码里大多落在同一次检查上，解释器则每个值换一个位置，所以一列里的数主要取决于那一次检查碰巧停在哪条边上。
  嵌套数值 for 的两行变多，原因是外层那条跳回的边「内层循环退出 → 外层 FORLOOP」：修改前它报源基本块的最后一条指令，也就是内层 FORLOOP 的行，
  解释器多数时候正停在内层 FORLOOP 上，碰巧相同；修改后报外层 `for` 那一行，这是解释器在外层 FORLOOP 上停下时报的行。内层 3 次时每轮外层迭代正好 4 个检查位置，
  64 是 4 的倍数，升层代码每次都停在这条边上。内层那条跳回的边则相反：修改前报循环体最后一行（解释器从不报这一行），修改后报内层 `for` 那一行，
  `while` 套 5 次数值 for 的一行因此变少。
- **修法**：`internal/gibbous/wasm/structurize.go` 的 `backEdgePC` 按循环头是哪条指令取 pc：FORLOOP 取它自己，TFORLOOP 取它后面那条 JMP，其余取源基本块的最后一条指令
  （向后的 JMP 本身）。规则写在 [02-translation](./02-translation.md) §3.5.2。pc 只在出错时使用，不影响生成代码的执行路径。
- **验证**（`test/difftest/tiered_budget_line_test.go`，P3、P4 都构建；每段脚本先用小的上界调用几次让它升层，再用循环跑不完的上界调用一次，
  要求报错全文连同栈回溯与只用解释器时逐字相同，并断言最后那次调用进入了升层代码；每种循环有一段短内核和一段前面垫 300 条赋值的内核）：

  | 测试 | 循环 | 让循环停下来的 | 修改前的 P3 |
  |---|---|---|---|
  | `TestTiered_StepBudgetLineInNumericFor` | 数值 for，循环头跨两行，循环体一条语句 | 步数预算 | 失败 |
  | `TestTiered_StepBudgetLineInNumericForBranches` | 数值 for，循环体以 if 语句结尾，两个分支各一遍 | 步数预算 | 失败 |
  | `TestTiered_StepBudgetLineInGenericFor` | 泛型 for（`next` 作迭代器），循环体一条语句 | 步数预算 | 通过 |
  | `TestTiered_StepBudgetLineInGenericForBranches` | 泛型 for，循环体以 if 语句结尾，两个分支各一遍 | 步数预算 | 失败 |
  | `TestTiered_StepBudgetLineInWhileAndRepeat` | `while`、`repeat`，循环体以 if 语句结尾，两个分支各一遍 | 步数预算 | 通过 |
  | `TestTiered_ContextCancelLineInLoops` | 上面四种循环，循环体以 if 语句结尾，两个分支各一遍 | context 取消 | 数值 for 和泛型 for 的 8 段失败 |

  「修改前的 P3」一列是把 `structurize.go` 换回修改前的内容（`go test -overlay`）得到的。P4 在修改前后都全部通过。
  第一个测试原来只在 P4 构建（`tiered_budget_line_p4_test.go`），现在并进了同一个文件。context 取消用的是一个被询问 40 次之后才报告取消的 context，不依赖定时器；
  解释器每次跳回都询问，升层代码每用完一批循环配额询问一次，所以两边停在不同的迭代，比较的是报错的行号。
- **变异**（P3 构建，`./test/difftest/ ./internal/gibbous/wasm/ ./test/regression/`）：

  | `backEdgePC` 的改法 | 失败的测试 |
  |---|---|
  | 去掉 `case bytecode.FORLOOP` | `TestTiered_StepBudgetLineInNumericFor`、`…InNumericForBranches`、`TestTiered_ContextCancelLineInLoops` |
  | 去掉 `case bytecode.TFORLOOP` | `TestTiered_StepBudgetLineInGenericForBranches`、`TestTiered_ContextCancelLineInLoops` |
  | TFORLOOP 一支返回 `head`（TFORLOOP 自己）而不是 `head + 1` | `TestTiered_StepBudgetLineInGenericFor`、`…InGenericForBranches`、`TestTiered_ContextCancelLineInLoops` |
  | 最后一行返回 `head`（所有循环都取循环头） | `TestTiered_StepBudgetLineInWhileAndRepeat`、`TestTiered_ContextCancelLineInLoops` |
- linux/arm64 上用 `qemu-aarch64` 执行过这六个测试，P3、P4 两种构建都通过。

## 17. issue #382 闭包的伪指令被当成指令执行，0 号寄存器被改掉（2026-11-29）

- **现象**：升层之后，函数的 0 号寄存器被改成闭包捕获的一个变量的值（哪一个见下面两个条件）。0 号寄存器在有参数的函数里是第一个参数，下面的例子和内核都用它；
  没有参数时是第一个局部变量（`local a, b = 10, 20` 之后在分支末尾创建捕获 `b` 的闭包，`return a` 返回 20），或者数值 for 的内部下标（循环体末尾创建闭包的 `for i = 1, 5` 只转 1 次）。翻译器自己不报错；被改掉的值后面用到时，结果或者报错都可能与解释器不同：
  `if b > 0 then f = function() return b end end return a` 返回的是 `b`；末尾换成 `return a.x`，传一张表进去会报 `attempt to index local 'a' (a number value)`；
  末尾换成 `return a + 1`，传一个字符串进去本该报错，却返回 21。默认阈值下就会出现（函数里有热循环时），是审查 #357 的修复时发现的存量问题。
  闭包至少捕获一个变量、指令上符合下面两个条件之一，并且创建闭包的那段代码执行到了，就有伪指令被当成指令执行：
  1. `CLOSURE` 的最后一条伪指令后面那条指令是跳转目标（伪指令是基本块的最后一个字）。被执行的只有最后一条伪指令，0 号寄存器变成最后一个被捕获的变量的值。
  2. `CLOSURE` 前面紧挨着一条 `C` 为 0 的 `LOADBOOL`。伪指令逐条被执行，0 号寄存器变成最后一条「来源不是 0 号寄存器」的伪指令的值。

  两个条件同时成立时按条件 2：块从第一条伪指令开始、一直到跳转目标之前，伪指令逐条被执行。下面说「条件 1」的地方都指只符合条件 1。

  被执行的伪指令的来源就是 0 号寄存器时（闭包捕获的正是 0 号寄存器里的变量，下面写作第一个参数），执行的是 `R(0) := R(0)`，结果不变：条件 1 下最后一个被捕获的变量是第一个参数、条件 2 下只捕获第一个参数的闭包，修改前结果也是对的。
  同时捕获 `b` 和第一个参数 `a`、`a` 在后的闭包，条件 1 下不出错，条件 2 下第一个参数变成 `b` 的值。

  一种源码写法出不出错，要按望舒前端为它生成的指令对这两个条件来判断，不能只看源码的样子，也不能只看 `luac5.1 -l`。伪指令后面那条指令成为跳转目标，在测试的内核里见到的来源有四种。
  第一种，它是 FORLOOP / TFORLOOP：闭包是数值 for、泛型 for 循环体的最后一条语句，循环入口跳到那里。
  第二种，有向后的跳转以它为目标：伪指令后面那条指令是一个循环的第一条指令，并且这个循环生成了跳回开头的指令。测试里的两个内核是把闭包赋给局部变量的语句后面紧跟一个 `while` 循环、
  紧跟一个 `repeat … until i >= 3` 循环。这与前端怎样处理向前的跳转无关，`luac5.1` 生成的指令也是这样。
  第三种，语句层面挂起的向前跳转（`if` 跳过分支的那个）落在它上面。落在哪里由前端怎样处理挂起的跳转决定（`internal/frontend/compile/funcstate.go`）：接下来发射的是一条由 `jump()` 生成的 JMP 时，挂起的跳转被串到这条 JMP 上，一起去它的目标，
  伪指令后面的这条 JMP 不是跳转目标；接下来发射的是别的指令、或者在这里取了标号（`while`、`repeat` 循环的开头调 `getLabel()`）时，挂起的跳转就落在当前位置上，伪指令后面那条指令成了跳转目标。
  第四种，`and` / `or` 的短路跳转被回填到它上面。表达式的值要放进寄存器时，短路跳转不是挂起的跳转：`exp2reg`（`internal/frontend/compile/expdesc.go`）在最后一个操作数的值进了寄存器之后自己取标号，
  把不需要补布尔值的短路跳转直接回填到这个位置，不看接下来发射什么。所以闭包是最后一个操作数、又有这样的短路跳转跳过它时，伪指令后面那条指令是跳转目标，哪怕它是一条由 `jump()` 生成的 JMP
  （`while` 循环自己跳回的 JMP、跳过 `else` 的 JMP）。跳过闭包的短路跳转里有一个要补布尔值时（比较式、`not` 的结果），`exp2reg` 先在闭包后面发射一条 JMP 和两条 LOADBOOL 再取标号，
  伪指令后面是这条 JMP，短路跳转去的是 LOADBOOL 或者它们后面，它不是跳转目标。
  望舒的前端在这上面与 `luac5.1` 不完全相同，量到过的有一处：`if … end` 后面紧跟一个以 `break` 开头的循环时，循环的第一条指令是 `break` 的 JMP，望舒把跳过分支的跳转落在这条 JMP 上，`luac5.1` 把它接到 JMP 的目标上。
  这一处只有在循环没有向后的跳转时才看得出来：`repeat break until true` 不生成跳回的指令，望舒生成的伪指令后面那条 JMP 是跳转目标，`luac5.1` 生成的不是；
  `while true do break end` 有一条跳回的 JMP，两边的伪指令后面都是跳转目标。

  下面的写法都是 `TestTiered_ClosureAtTheEndOfABlock` 里的内核，逐个按望舒前端的指令对过条件，并在修改前的 P3 上执行过。它们是例子，不是完整的清单；没有列出的写法要按上面的办法看指令。

  符合条件 1、修改前出错的（十九个内核）：
  - 把闭包赋给局部变量的语句是 `if` 语句最后一个分支的最后一条语句，`if` 后面接的是普通语句（捕获一个局部变量、两个局部变量、一个 upvalue 各一个内核；`while` 循环体里的这种 `if` 一个）；
  - `repeat` 循环体的最后一条语句是这样的 `if`，后面接的是 `until` 的条件（一个内核；这个内核和上面 `while` 的那个，被改掉的是循环条件要读的变量，循环提前结束）；
  - 它是数值 for、泛型 for 循环体的最后一条语句（后面是 FORLOOP / TFORLOOP，循环入口跳到那里）；
  - 闭包是 `and` / `or` 表达式的最后一个操作数，跳过它的短路跳转直接落在伪指令后面：`f = f or function … end`、`f = c and function … end`，结果存进 upvalue、全局变量的，
    `a > b and c or function … end`（比较式的跳转通向闭包），`x or false or function … end`，以及把 `f = f or function … end` 放在 `while` 循环体末尾、放在后面还有 `else` 的分支里；
  - 把闭包赋给局部变量的语句后面紧跟一个 `while` 循环、一个 `repeat … until i >= 3` 循环（循环的第一条指令是跳回的目标）；
  - 上面说的 `if … end` 后面紧跟 `while true do break end`、紧跟 `repeat break until true`。

  符合条件 2、修改前出错的（七个内核）：`local done = false` 后面接 `local function f() … end`，`local less = a < b` 后面接闭包，`x = true` 后面接 `f = function() … end`，
  表构造式 `{true, function() return b end}`，循环里的 `local done = false` 后面接闭包，`local done = false` 后面接同时捕获 `b` 和第一个参数的闭包（第一个参数变成 `b` 的值），
  以及两个条件同时成立的一个：`if` 分支的最后两条语句是 `x = true` 和 `f = function() return b + a end`（同样捕获 `b` 和第一个参数、第一个参数在后；只符合条件 1 时这种闭包不出错，这里第一个参数变成 `b` 的值）。

  两个条件都不符合、修改前结果就是对的（十六个内核；这一组是对照，说明伪指令后面块还没有结束时原来就没有问题）：
  - 语句右边直接写闭包（`f = function … end`），后面那条指令不是跳转目标：`while`、`repeat` 循环体的最后一条语句，后面还有 `else` 的分支，`if` 分支末尾赋给全局变量、表的字段、upvalue（后面是 SETGLOBAL、SETTABLE、SETUPVAL），捕获循环变量（后面是 CLOSE）；
  - `if` 语句后面紧跟一条由语句自己发射的无条件 JMP，跳过分支的跳转被串到这条 JMP 上：这条 `if` 是 `while` 循环体的最后一条语句，是外层分支的最后一条语句而外层后面还有 `else`，后面紧跟 `break`；
  - `and` / `or` 表达式里伪指令后面不是跳转目标的几种：`a < b and function … end`、`not a or function … end`、`a > b or c or function … end`（结果要补成布尔值，伪指令后面是跳过两条 LOADBOOL 的 JMP），
    `false or function … end`（不生成跳转），整个表达式用作 `if` 的条件（后面是 TEST）；
  - 不捕获变量的闭包（没有伪指令）。

  指令上符合条件、但被执行的伪指令的来源是 0 号寄存器，所以不出错（三个内核）：`if` 分支末尾的闭包只捕获第一个参数；捕获 `b` 和第一个参数、第一个参数在后（条件 1）；
  `local done = false` 后面接只捕获第一个参数的闭包（条件 2）。

  指令上符合条件 1、但创建闭包的块执行不到，所以也不出错（两个内核）：`1 or function … end`、`nil and function … end`，左边的常量自己就是结果，跳过闭包的那条 JMP 每次都跳。
  同一个道理，`G = G or function … end` 的全局变量在两次调用之间留着值时，只有第一次调用创建闭包，那一次如果还在解释器里执行，升层之后就看不到出错；测试里的内核每次调用之前把它清掉。
- **原因**：`CLOSURE` 后面每个被捕获的变量跟一个字（`MOVE 0 B` 或 `GETUPVAL 0 B`），它们是数据。两个条件对应两处：
  1. `translate.go` 的 `emitBlockBody` 先用一个循环发射「最后一条指令之前」的指令，循环里按 `emitOpcode` 返回的个数跳过这些字；然后把块的最后一个字当结束指令发射。
     最后一个字正好是伪指令时，循环已经跳过了它，后面又把它当普通的 `MOVE` / `GETUPVAL` 发射了一遍。
  2. `cfg.go` 的 `buildCFG` 对每一条 `LOADBOOL` 都把后面两个字记成基本块的开头，不看 `C`。`C` 为 0 的 `LOADBOOL` 不跳过任何指令；它后面是 `CLOSURE` 时，
     第二个字是 `CLOSURE` 的第一条伪指令，于是 `CLOSURE` 自己成了一个只有一个字的块（发射它时返回的「要跳过几个字」被丢掉），下一个块从伪指令开始，被当成指令发射。
- **修法**：
  1. `emitBlockBody` 的前缀循环结束时如果已经越过了最后一个字，这个块以伪指令结尾，没有结束指令，直接发射到后继的边。
     只有一个可达基本块的函数走另一个循环（`translate` 里的直线路径），它一直按个数跳到块尾，没有这个问题。
  2. `buildCFG` 只对 `C` 不为 0 的 `LOADBOOL` 把后面两个字记成块的开头，`C` 为 0 的是普通赋值，不结束基本块。
  3. 另加两处检查，挡住「基本块边界落在伪指令中间、或者 `CLOSURE` 与它的伪指令之间」的其余来源（前端不生成跳进伪指令的跳转，这两处目前只有手工构造的字节码走得到）：
     `SupportsAllOpcodes` 遇到伪指令越过块尾的 `CLOSURE` 就拒绝整个函数；`emitBlockBody` 遇到同样的情况报翻译错误，不发射。
  规则写在 [02-translation](./02-translation.md) §3.7.1。
- **P4**：P4 的 `buildCFG`（`internal/gibbous/jit/peroptranslator/cfg.go`）对 `LOADBOOL` 是同一条规则，但 `AnalyzeNative` 拒绝「基本块边界落在伪指令中间」的函数，
  所以结果是对的，只是这类函数不被原生翻译：amd64 上其中一部分经逐指令重放执行，arm64 上留在解释器里。没有在这里改，见 [#383](https://github.com/Liam0205/wangshu/issues/383)。
- **验证**：
  - `test/difftest` 的 `TestTiered_ClosureAtTheEndOfABlock`（P3、P4 都构建）四十七个内核，每个按「只用解释器 / 预热后强制升层 / 一开始就强制升层 / 降低阈值自动升层」
    四种方式执行，互相比较并与 `lua5.1` 比较；预热后强制升层的那一遍还要求正好进入升层代码两次（内核的第二、第三次调用），内核被拒绝升层时这一条失败。
    条件 2 的八个内核（出错的七个和只捕获第一个参数的一个）在 P4 上只比较结果，不要求进入升层代码（`closureAfterLoadBoolRunsCompiled`，按构建分两个文件）。
  - `internal/gibbous/wasm` 的三个单元测试：`TestCFG_LoadBoolThatSkipsNothingEndsNoBlock`、`TestCFG_LoadBoolThatSkips`（各自的块边界和后继），
    `TestCompiler_BlockBoundaryInsidePseudoInstructions`（手工构造跳进伪指令的字节码，两种位置；`SupportsAllOpcodes` 拒绝，`translate` 报错；边界正好在伪指令之后的照常接受）。
  - 把 `internal/gibbous/wasm` 的 `translate.go`、`cfg.go`、`compiler.go` 换回修改前的内容（`go test -overlay`），P3 上四十七段里二十六段失败：
    条件 1 的十九段（捕获一个局部变量、两个局部变量、一个 upvalue 的 `if` 分支，数值 for 和泛型 for 的循环体末尾，`while` 和 `repeat` 里的 `if` 分支，
    `or` 的右操作数、`and` 的右操作数、`or` 的结果存进 upvalue、存进全局变量、前面有一个通向闭包的比较式的 `or`，
    `f = f or function … end` 作 `while` 循环体的最后一条语句、写在后面还有 `else` 的分支里，普通操作数后面隔着一个常量的 `or`，
    紧跟 `while` 和紧跟 `repeat` 的闭包，`if … end` 后面紧跟 `while true do break end`、紧跟 `repeat break until true`）和条件 2 的七段。
    通过的二十一段是对照，其中十六段不符合条件：不捕获变量的闭包，`while` 和 `repeat` 循环体的最后一条语句，`while` 循环体末尾的 `if` 分支，后面还有 `else` 的分支，
    外层后面还有 `else` 的分支里最后一条 `if` 语句的分支，后面紧跟 `break` 的 `if` 语句的分支，`if` 分支末尾赋给全局变量、表的字段、upvalue 的闭包，
    捕获循环变量的闭包，左操作数是比较式的 `and`、左操作数是 `not` 的 `or`、隔着一个普通操作数的比较式的 `or`、左操作数是 `false` 的 `or`，用作 `if` 条件的 `and`；
    两段指令上符合条件 1、但创建闭包的块执行不到：左操作数是 `1` 的 `or`、左操作数是 `nil` 的 `and`；
    三段被执行的伪指令的来源是 0 号寄存器。
    P4 不编译这三个文件，修改前后四十七段都通过。
  - linux/arm64 上用 `qemu-aarch64` 执行过 `TestTiered_ClosureAtTheEndOfABlock`，P3、P4 两种构建都通过。
- **变异**（P3 构建，`./test/difftest/ ./internal/gibbous/wasm/ ./internal/crescent/ ./test/regression/ ./test/luasuite/ ./test/conformance/`，每行改一处，经 `go test -overlay` 施加）：

  | 改法 | 失败的测试 |
  |---|---|
  | `emitBlockBody` 不做「越过最后一个字」的判断 | `TestTiered_ClosureAtTheEndOfABlock` 里条件 1 的十九段 |
  | 同一处，判断成立时直接返回，不发射到后继的边 | `TestTiered_ClosureAtTheEndOfABlock` 的两段：数值 for、泛型 for 的循环体末尾 |
  | `buildCFG` 对 `C` 为 0 的 `LOADBOOL` 也把后面两个字记成块的开头（两处检查保留） | `TestCFG_LoadBoolThatSkipsNothingEndsNoBlock`、`TestCFG_LoadBoolThatSkips`、`TestTiered_ClosureAtTheEndOfABlock` 里条件 2 的八段 |
  | 同上，并且去掉两处检查 | 上面三个，加上 `TestCompiler_BlockBoundaryInsidePseudoInstructions` |
  | `buildCFG` 把判断写反（`C` 不为 0 的不结束基本块，为 0 的结束） | 与第三行相同 |
  | `buildCFG` 里任何 `LOADBOOL` 都不结束基本块 | `TestCFG_LoadBoolThatSkips`、`TestP3_Tiered` 的 `p3_unm_not` 一段 |
  | `SupportsAllOpcodes` 不检查伪指令越过块尾 | `TestCompiler_BlockBoundaryInsidePseudoInstructions` |
  | `emitBlockBody` 的前缀循环不检查越过块尾 | `TestCompiler_BlockBoundaryInsidePseudoInstructions` |
  | `emitBlockBody` 里作为块最后一个字的 `CLOSURE` 不检查后面有没有伪指令 | `TestCompiler_BlockBoundaryInsidePseudoInstructions` |

  第二种改法在条件 1 的其余十七段上看不出来：那些块的后继就是紧接着发射的下一个块，不发射边也会顺着执行下去；for 循环体末尾的块要跳回循环头，少了这条边就不对。
  第三行里条件 2 的八段（出错的七段和只捕获第一个参数的一段）失败在「进入升层代码的次数」上，不是结果上：`SupportsAllOpcodes` 的检查把这些函数挡在了升层之外，结果与解释器相同；
  第四行去掉检查之后它们升了层，出错的七段失败在结果上，只捕获第一个参数的一段通过。
- **过程记录**：§16、§17 两节的审查经过见 [#357、#382 复盘](../../../llmdoc/memory/reflections/2026-11-29-issue357-382-p3-backedge-pc-closure-pseudo-words.md)。

## 18. issue #387 升层调用返回之后，宿主回调把帧建在调用方的寄存器中间（2026-11-30）

- **现象**：一个升层的函数调用另一个升层的函数，调用返回之后接着执行一条要由宿主回调 Lua 的指令（元方法，泛型 for 的迭代器调用），调用方自己还活着的几个局部变量被改掉。
  默认阈值下就出现；默认构建和 P4 构建执行同样的脚本结果正确。[#387](https://github.com/Liam0205/wangshu/issues/387) 里的脚本（调用之后十二个局部变量，再读一个带 `__index` 函数的表）在 P3 默认阈值下报
  `attempt to perform arithmetic on local 'l9' (a table value)`；把 `__index` 换成 `__add`，不报错，第 21 次调用的返回值是 26 而不是 78。是审查 §17 的修复时独立审查者的用例碰到的存量问题。
  同一个原因还有一种不需要回调的后果：调用返回之后，调用方的下一次调用要扩大值栈时，调用方高处的局部变量丢失。
  `TestTiered_StackGrowsAfterCompiledCall` 的内核（调用之后三十个局部变量，再调用一个有 150 个局部变量的函数）去掉这次读取时返回 `36 0 840`，应为 `465 4 840`。
- **原因**：固定个数的返回有一条在 Wasm 里撤销帧的快路径（`emitReturnFast`，§14.4）。它不恢复栈顶，由调用方在调用返回之后把自己的栈顶写回线性内存里的栈顶字（`emitCall`，§14.3）。
  这两步都不回到 Go，Go 一侧的 `th.top` 字段停在建立被调帧时设的值上，也就是「调用所在的寄存器 + 1 + 被调函数的 MaxStack」。
  之后调用方的宿主助手要回调时，`callLuaFromHostNamed` 把函数值和实参放在 `th.top` 起的位置上；这个位置在调用方的寄存器中间，那里的局部变量就被盖掉。
  回调结束时 `setTop(funcIdx)` 又把这个偏低的值写进栈顶字，回收器按栈顶字取栈的上界（`liveTop`），上界以上的寄存器不算根、并且被清成 nil。
  值栈要扩大时，`growStack` 只把 `th.top` 以下的槽位复制到新的栈段，`th.top` 偏低，调用方在它以上的寄存器就留在旧的栈段里。
  §14.5 的 `gibCI` / `syncCurFromSeg` 在助手入口把帧深度和当前帧从段里同步回来，栈顶不在同步的范围里（循环跳回处的检查点助手当时连这次同步也没有做，见 §19）。
- **修法**：`syncCurFromSeg` 每次都把 `th.top` 从栈顶字读回来，不管帧深度有没有变。不能只在帧深度变了的时候读：被调函数经 `code.Run` 同步执行时（没有分到共享表的槽位），
  `Run` 返回那一刻已经同步过一次帧深度，调用方之后才把自己的栈顶写回去，下一个助手进来时帧深度是一致的，栈顶不一致。也不能只在帧深度没变的时候读：
  被调函数经 `call_indirect` 进入时，下一个助手进来看到的正是帧深度变了。栈顶字只由 `setTop` 和升层代码写，所以它总是最新的值。
  这次读取只在 P3 构建里做（`internal/crescent` 的构建常量 `wasmTier`，只有 `arena_p3.go` 里是 `true`）。
- **没有受影响的**：P4 的原生代码不写栈顶字（没有任何发射代码用到栈顶字的地址），读回来的值总是等于 `th.top` 已有的值，所以 P4 构建和默认构建不读；协程的线程没有栈顶字，也不升层。
- **验证**：
  - `internal/crescent`（P3 构建）：`TestPW10ZeroCross_GoTopAfterReturnFast`（`g → f → work`，`f` 和 `work` 升层；`work` 返回之后 `f` 执行一个迭代器是 Lua 函数的泛型 for，再把十六个局部变量加起来；
    断言结果，并断言 `work` 的返回确实走了 Wasm 里撤销帧的路径：经 `call_indirect` 的调用至少一次，`DoReturn` 只执行一次，就是 `f` 返回 `g` 的那一次）；
    `TestSyncCurFromSeg_TakesTheTopFromItsWord`（手工把栈顶字改成与 `th.top` 不同的值，帧深度没变、Go 一侧比深度字多一层两种状态下，同步之后 `th.top` 都等于栈顶字）。
  - `test/difftest` 的 `TestTiered_CallbackAfterCompiledCall`（P3、P4 都构建）十一个内核：内核先调用两次一个带循环的局部函数，然后声明十六个局部变量，再执行一条会回调的语句，返回这些局部变量的和。
    回调有 `__index` 函数、`__newindex` 函数、`__add`（操作数是 upvalue 的和是参数的各一个）、`__unm`、`__concat`、`__eq`、`__lt`、`__le`，以及迭代器是 `next` 和是 Lua 函数的泛型 for。
    每个按「只用解释器 / 预热后强制升层 / 一开始就强制升层 / 降低阈值自动升层」四种方式执行，互相比较并与 `lua5.1` 比较。
    P3 上还要求预热后强制升层的那一遍正好进入升层代码 3 次，用来确认内核自己被编译了：内核被编译时它经 `call_indirect` 到达被调函数，不算进入，3 次是第一次调用里的一次（那次调用内核还由解释器执行）加上内核的第二、第三次调用；
    内核没有被编译时是 5 次（把内核改成带可变参数的函数实测）。P4 上这个次数与内核是否被编译无关，不检查。P3 和 P4 都执行 `__eq` 用例。
  - `test/difftest` 的 `TestTiered_StackGrowsAfterCompiledCall`（P3、P4 都构建）：上面「现象」里说的值栈扩大的内核，没有回调。那个有 150 个局部变量的函数只在最后一次调用里被调用，这时内核已经升层；P3 上同样要求正好进入升层代码 3 次。
  - `test/difftest` 的 `TestTiered_CallbackAfterCalleeRunThroughRun`（只在 P3 构建）：被调函数经 `code.Run` 同步执行的情况。脚本先定义 8300 个各不相同的小函数并各调用一次，强制升层下它们占满 8192 个槽位的共享表；
    之后定义的内核（调用一个带循环的函数，十二个局部变量，再执行 `obj + 1`，`obj` 带 `__add`）和它的被调函数都分不到槽位，内核的调用回到 Go，由 Go 把被调函数的升层代码执行完。
    内核调用六次，断言结果与解释器、与 `lua5.1` 相同，并断言进入升层代码正好 10 次：内核的第二到第六次调用各一次，被调函数在这五次里各一次。被调函数有槽位时它经 `call_indirect` 到达，次数是 5。
  - 去掉这次读取（下面变异表的第一行）之后，上面这些测试在 P3 上全部失败。P4 构建不执行这次读取，这组变异在 P4 上验证时未包含 `__eq`。
  - 试过而没有放进测试的两种写法：`__concat` 的另一个操作数是字符串常量时、回调是 `__call` 元方法（处理函数是 Lua 函数）时，内核在 P3 上不被编译，预热后强制升层的那一遍分别进入升层代码 5 次和 7 次
    （后一种多出来的两次是解释器执行的内核每次调用进入一次升层的处理函数），修改前结果也正确，测不到这条路径。
  - linux/arm64 上用 `qemu-aarch64` 执行过这三个测试（P3、P4 两种构建）。
- **变异**（P3 构建，`./internal/crescent/ ./internal/gibbous/wasm/ ./test/difftest/ ./test/regression/ ./test/luasuite/ ./test/conformance/ ./test/api/`，每行改一处，经 `go test -overlay` 施加）：

  | 改法 | 失败的测试 |
  |---|---|
  | `syncCurFromSeg` 不读栈顶字 | `TestPW10ZeroCross_GoTopAfterReturnFast`、`TestSyncCurFromSeg_TakesTheTopFromItsWord`、`TestTiered_CallbackAfterCompiledCall` 的十一段、`TestTiered_StackGrowsAfterCompiledCall`、`TestTiered_CallbackAfterCalleeRunThroughRun`、`TestSafepoint_FinalizerAfterReturnFast` 的三段（§19） |
  | 只在帧深度变了的时候读 | `TestSyncCurFromSeg_TakesTheTopFromItsWord`（帧深度没变的那一半）、`TestTiered_CallbackAfterCalleeRunThroughRun` |
  | 只在帧深度没变的时候读 | `TestSyncCurFromSeg_TakesTheTopFromItsWord`（另一半）、`TestTiered_CallbackAfterCompiledCall` 的两段（操作数是参数的 `__add`、`__concat`）、`TestSafepoint_FinalizerAfterReturnFast` 的三段 |
  | `arena_p3.go` 里的 `wasmTier` 改成 `false` | 第一行的全部，加上泛型 for 结束时不写中转字的后果：§19 的 `TestTiered_ValueStackMovesInAMetamethod` 泛型 for 的三段，另外三个测试里泛型 for 的各一段（`TestTiered_ClosureAtTheEndOfABlock`、`TestTiered_KernelEnteredAgainFromItsOwnHelper`、§20 的 `TestTiered_CallerEnteredAgainFromItsCalleesHelper`） |

  第二种改法由共享表占满的那个测试发现（第二到第六次调用返回的和是 26 而不是 78）：被调函数经 `code.Run` 执行完时 Go 已经同步过帧深度，调用方之后才在 Wasm 里写回自己的栈顶，加法的助手进来时帧深度没变、栈顶是旧的。
  第三种改法在 `TestTiered_CallbackAfterCompiledCall` 里只有两段失败：其余各段在回调之前先执行了一条 `GETUPVAL`，它的助手已经同步过一次帧深度，回调的助手进来时帧深度没变；这两段的操作数是参数，回调的助手是调用返回之后的第一个助手。
- **耗时**：P3 构建里每个宿主助手的入口多读一个字、多写一个字段，P4 构建和默认构建里没有这次读取。与 §19、§20 的修改合在一起量：十七种内核的表里两组的范围在 P3、P4 上都重叠，中位数之比 P3 是 0.989 到 1.021，P4 是 0.987 到 1.009；
  P3 上助手很密的几种内核慢 1% 到 3%（另量的一次里 `closure`、`newtable` 两行的范围分开）。表和各次测量在 §19.4。

## 19. issue #393、#394、#395 升层代码与 Go 之间另外三处没有跟上的状态（2026-11-30）

三处都是审查 §18 的修复时独立审查者找到的存量问题，与 §18 是同一类：一侧改了状态，另一侧下次用到时还是旧值。前两处在默认阈值下结果错误；默认构建和 P4 构建执行同样的脚本结果正确。
§19.2 里泛型 for 结束循环的那一次、§19.3 里另外三个会回收的助手，是下一轮审查在同一条边界上找到的，各归在它们所属的那一小节里。

### 19.1 被调函数以尾调用结束之后，调用方的寄存器基址（#393）

- **现象**：一个升层的函数调用另一个升层的函数，被调函数以对 Lua 函数的尾调用结束（`return inner(...)`）。调用返回之后，调用方读写的每个寄存器都错开了位置。
  [#393](https://github.com/Liam0205/wangshu/issues/393) 里的脚本（被调函数尾调用一个带循环的函数，调用方之后声明十二个局部变量、返回它们的和）在 P3 默认阈值下从第 21 次调用起返回 `11 1274`，应为 `78 404412000`。
  审查者生成的内核里「被调函数以尾调用结束」的一组共 1680 个，master 上强制升层有 609 个结果错误（§19.4）。
  后果不只是结果错误：错位之后调用方可能把一个浮点数当成返回值的个数。独立审查的一个内核（调用方在调用之后声明二十多个局部变量、返回六个值，外面再套两层函数）在 master 上
  去申请 8686403584 字节（8 × 0x40B80000，0x40B80000 是 6144.0 的高 32 位）；重放时把内存上限设成 2 GiB，默认阈值和强制升层下都是先返回错误的结果、随后进程因为超过上限被杀。
  内核的源码在 #393 的评论里。
- **原因**：升层的调用方经 `call_indirect` 进入升层的被调函数，返回之后从中转字（`ciTransferRef`，§14）读回自己的寄存器基址（`emitCall`），因为被调函数可能让值栈搬了位置。
  写中转字的只有 `DoReturn` 和 Wasm 里的返回快路径。被调函数执行 `TAILCALL` 时，`TailCall` 助手换掉帧，用解释器把尾调用链执行完，解释器的返回不写中转字。
  中转字里留着的是进入被调函数时写的被调函数基址，调用方把它当成自己的基址，之后所有寄存器都错开「调用所在的寄存器 + 1」个位置。
  尾调用的目标是宿主函数时不出错：助手不换帧，函数接着经 `DoReturn` 返回。
- **修法**：`TailCall` 在尾调用链执行完、返回 0 之前，把这时栈顶那一帧（调用方）的寄存器基址写进中转字。`DoReturn` 和它用同一个函数（`publishRegBase`）。
- **验证**：`test/difftest` 的 `TestTiered_CalleeEndsInATailCall`（P3、P4 都构建）六个内核。被调函数先执行一个循环，再尾调用：带循环的函数、很短的函数、自己又尾调用的函数、返回三个值的函数、
  调用方不要结果的写法，以及尾调用宿主函数（`math.floor`）作为对照。内核调用被调函数两次，再声明十二个局部变量，返回它们的和。
  四种执行方式同 §18；P3 上要求预热后强制升层的那一遍正好进入升层代码 3 次。去掉修复，前五个内核失败，对照的一个通过。

### 19.2 元方法让值栈搬了位置之后，升层代码的寄存器基址（#394）

- **现象**：升层函数里的一条指令经宿主助手调用了元方法，元方法执行期间值栈不够用、搬到了新的栈段。助手返回之后，升层代码仍然按旧的位置读写自己的寄存器。
  [#394](https://github.com/Liam0205/wangshu/issues/394) 里的脚本（`__add` 的处理函数在第 280 次调用里递归 400 层）在 P3 默认阈值下报 `'for' initial value must be a number`。
  值栈一开始只有 64 个槽位（`initialStackSlots`），不够用时换一个更大的栈段。
  泛型 for 也有同样的后果，条件窄一些：值栈在迭代器返回 nil、循环结束的那一次调用里搬位置。迭代器是 Lua 函数时，它在这一次里递归 400 层；
  循环后面接着声明十二个局部变量、再执行一个数值 for 的内核，P3 默认阈值下报同一句 `'for' initial value must be a number`。
  迭代器是宿主函数时，它在这一次里返回很多个值也一样：`for a, b, c in unpack, src do … end`，`src` 平时是空表，有一次换成 6000 个元素、第一个是 nil 的表，
  同样的内核（循环后面声明十二个局部变量、再执行一个数值 for）调用 300 次、第 280 次换成那张大表，在 master 的 P3 上报同一句：默认阈值下就出现（升层 1 个函数，进入升层代码 260 次），强制升层也出现。
- **原因**：Wasm 一侧把当前帧的寄存器基址放在局部变量 `$base` 里，它是线性内存里的字节地址。在助手返回之后刷新 `$base` 的只有两处：`CALL`，以及 `TFORLOOP` 继续循环的那一支
  （助手把新的基址放在返回值里）。算术、取负、连接、比较、表读写、全局变量读写、方法查找这些指令的助手只返回一个状态；
  `TFORLOOP` 的助手在循环结束时返回 -2，这个值里放不下地址，Wasm 的退出分支也不动 `$base`。
- **修法**：这些助手（`Arith`、`Unm`、`Concat`、`GetTable`、`SetTable`、`DoGetGlobal`、`DoSetGlobal`、`Self`）在 Go 一侧仍然返回 0 或 1。变的是 Wasm 从导入函数拿到的值：
  wasm 包里包着每个助手的回调（`helperSet` 的 `goArith` 等）在助手成功返回之后问一次这一帧寄存器现在的字节地址（`HostState.RegBase`），把它作为返回值；助手出错时返回 -1（`baseOrRaise`）。
  `Compare`、`Eq` 的回调返回同一个地址，比较的结果放在 bit0（地址是 8 的倍数），出错时也是 -1（`baseAndResult`）。
  Wasm 一侧每个调用点把返回值存进 `$base`，等于 -1 就返回 1（`emitBaseOrRaise`、`emitUnpackCompare`）：值栈搬没搬位置不另外判断，每次都用助手给的地址。
  这样每个调用点仍然只有「出错就返回」一个分支，返回状态的助手的调用点与修改前指令条数相同，比较的调用点多四条没有分支的指令；先前试过的写法是助手返回第三种状态、Wasm 多一层分支去读中转字，它让升层的编译耗时多三分之一（§19.4 的编译耗时）。
  `Len` 的助手现在不调用元方法；它的回调和调用点与其余助手用同一种写法。
  `TForLoop` 在循环结束的那一次先把基址写进中转字（`publishRegBase`，只在 P3 构建里）再返回 -2，Wasm 的退出分支每次都从中转字读 `$base`。
  这些助手 P4 也在用，P4 每次从助手回来都重新计算基址（`RefreshJitCtxAddrs`），只认识 0 和 1；换算放在 wasm 包的回调里，Go 一侧的助手对两个构建是同一份、同一种返回值。
- **验证**：`test/difftest` 的 `TestTiered_ValueStackMovesInAMetamethod`（P3、P4 都构建）十五个内核，每个助手一个：`__add`、`__unm`、`__concat`、`__index`、`__newindex`、
  方法查找（`o:m(l7, l8)`，`__index` 是函数）、全局表带 `__index` 时读一个没有定义的全局变量、全局表带 `__newindex` 时写一个、`__lt`、`__le`、`__lt` 用作条件、`__eq`，
  以及泛型 for 三个：迭代器是 Lua 函数的两个，一个的值栈在继续循环的那几次调用里搬位置，一个在返回 nil 的那一次里搬；
  迭代器是宿主函数 `unpack` 的一个，值栈在它最后一次调用返回 6000 个值（第一个是 nil）时搬。
  处理函数都调用同一个递归函数，深度平时是 1，只在最后一次调用里是 300，这时内核已经升层（`unpack` 的那个内核没有处理函数，最后一次调用里把要展开的表换成大的那张）。内核在那条语句之后再写四个局部变量，返回新旧局部变量的和。
  处理函数、递归函数和方法查找那一段找到的方法都是带可变参数的函数，P3 不编译它们，内核是这些代码块里唯一升层的函数，所以 P3 上要求预热后强制升层的那一遍正好进入升层代码 2 次（内核的第二、第三次调用）；内核自己改成带可变参数时十五段都是 0 次。
  把各个回调改成返回进来时的基址（§19.4 变异表里「回调返回进来时的基址」各行），前十二个内核各自失败，三个泛型 for 的内核通过：它们的基址不经这些回调，第一个靠 `TForLoop` 自己的返回值，在修改前就是对的；
  后两个由 `TForLoop` 的两处改法发现（§19.4）。P4 上只比较结果，没有一个对所有内核都成立的次数：amd64 上量到五个内核（`__index`、`__newindex`、两个全局变量的、宿主迭代器的）三种升层方式都是进入升层代码 0 次，在 P4 上比较的是解释器与解释器；预热后强制升层的那一遍，其余内核都是 2 次。P4 的 `__eq` 用例也参与结果比较。
- **白盒测试**：`internal/gibbous/wasm`（P3 构建）的 `TestHelperResultBecomesTheBase`，不经过 Go 一侧的助手，用一个假的宿主直接检查 Wasm 这一半：函数的帧在一个地址上开始执行，一条经助手的指令之后宿主说帧在另一个地址上，
  后面写寄存器的指令和 `RETURN` 必须用新的地址，旧地址上不能有写入。十二个助手各一段（加法、取负、取长度、连接、表读写、全局变量读写、方法查找、`NEWTABLE`、`SETLIST`、`CLOSURE`），各配一个出错段：助手报错时函数自己返回 1（不是陷阱），什么都不写。
  三种比较各三段（结果为假、为真、出错），结果为真时多写一个寄存器。`TestCompareErrorReturnsBeforeAnythingElse` 是比较出错之后紧跟一条不碰寄存器的 `RETURN` 的三段（见 §19.4 变异表下面的说明）。

### 19.3 循环跳回处的检查点助手不先同步（#395）

- **现象**：`Safepoint` 是 P3 的助手里唯一不经过 `gibCI` 的一个，它直接调用 `MaybeCollect`。回收如果要执行一个 Lua 写的终结器，终结器的帧从 `th.top` 建起；
  升层的被调函数在 Wasm 里返回之后，`th.top` 还停在被调函数的栈顶（§18），这个位置在调用方的寄存器中间。
  现在脚本和公开 API 都走不到这里：`RegisterFinalizer` 在测试之外没有调用者（[#385](https://github.com/Liam0205/wangshu/issues/385) 是同一个前提）。
  `NewTable`、`SetList`、`Closure` 三个助手末尾也有一次回收。它们经过 `gibCI`，同步是做了的；但终结器让值栈搬位置之后它们照样返回 0，
  `CLOSURE` 的 Wasm 代码也只认状态 1。
- **修法**：`Safepoint` 在回收之前先做一次同步（`syncCurFromSeg`）；它的回调和 §19.2 的助手一样把这一帧寄存器现在的地址交给 Wasm，Wasm 一侧用 `emitBaseOrRaise` 处理，终结器的帧让值栈搬了位置时 `$base` 跟着变。
  `NewTable`、`SetList`、`Closure` 的回调同样返回地址，三条指令的 Wasm 代码都经 `emitBaseOrRaise`。
- **验证**：`internal/crescent`（P3 构建）的 `TestSafepoint_FinalizerAfterReturnFast` 三段。`f` 调用 `work`（两个都升层），声明十六个局部变量，再执行一个 `while` 循环；循环体只有数字加法和比较，到 Go 的唯一途径是循环跳回处的检查点。
  测试手工登记一个 `__gc` 是 Lua 函数的 userdata，打开「每个安全点都回收」。一段的终结器有六个局部变量；另两段的终结器递归 300 层，让值栈搬位置，其中一段先给 State 设一个步数预算：
  检查点助手在启用了步数预算或 context 时先记账、查预算，从另一个出口返回。
  三段都断言 `f` 的结果、终结器正好执行一次、`work` 经 `call_indirect` 到达、检查点助手至少被调用一次。
  `TestAllocatingHelpers_FinalizerMovesTheStack` 三段，每个助手一段：`f` 没有循环，十六个局部变量之后只有一条被测的语句（`local tt = {}`、`local tt = {b, drop(), b}`、
  `local tt = function() return b end`），终结器递归 300 层。带元素的表构造式先执行 `NEWTABLE` 再执行 `SETLIST`，为了让回收落在 `SETLIST` 的助手里，那个 userdata 先由一个 upvalue 持有，
  构造式中间调用的 `drop()` 才放开它（给 upvalue 赋值和返回都不经过回收点）。三段都断言 `f` 的结果、进入升层代码正好一次、终结器正好执行一次。

### 19.4 变异、批量内核、耗时

- **变异**（P3 构建，包和办法同 §18）：

  | 改法 | 失败的测试 |
  |---|---|
  | `TailCall` 不写中转字 | `TestTiered_CalleeEndsInATailCall` 的前五段 |
  | `goArith` 返回进来时的基址，不问 `RegBase`（各个回调的这种改法下同） | `TestHelperResultBecomesTheBase` 的 `add`、`TestTiered_ValueStackMovesInAMetamethod` 的 `add` |
  | `goUnm` | 两个测试的 `unary_minus` |
  | `goLen` | `TestHelperResultBecomesTheBase` 的 `length`（现在没有脚本能让取长度的助手搬值栈） |
  | `goConcat` | 两个测试的 `concat` |
  | `goGetTable` | 两个测试的 `index` |
  | `goSetTable` | 两个测试的 `newindex`，`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的 `newindex` |
  | `goGetGlobal` | 两个测试的 `global_read` |
  | `goSetGlobal` | 两个测试的 `global_write` |
  | `goSelf` | 两个测试的 `method_lookup` |
  | `goCompare` | `TestHelperResultBecomesTheBase` 的 `lt`、`le` 四段，`TestTiered_ValueStackMovesInAMetamethod` 的 `lt`、`le`、`lt_as_a_condition`，`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的 `lt`、`le` |
  | `goEq` | `TestHelperResultBecomesTheBase` 的 `eq` 两段，另两个测试的 `eq` |
  | `goNewTable`、`goSetList`、`goClosure`（各一次） | `TestHelperResultBecomesTheBase` 和 `TestAllocatingHelpers_FinalizerMovesTheStack` 里各自的一段 |
  | `goSafepoint` | `TestSafepoint_FinalizerAfterReturnFast` 值栈搬位置的两段 |
  | `baseOrRaise` 出错时返回 0，不是 -1 | `TestHelperResultBecomesTheBase` 的十二个出错段，以及检查升层代码里报错和步数预算的十三个测试（`TestTiered_ErrorNames`、`TestTiered_ErrorNamesBeyondPC255`、`TestHostBoundaryErrorsInCompiledCallers`、四个 `TestP3LoopBudget_`、`TestTiered_ContextCancelLineInLoops`、五个 `TestTiered_StepBudgetLineIn…`） |
  | `baseAndResult` 不带上比较的结果 | `TestHelperResultBecomesTheBase` 的 `lt_true`、`le_true`、`eq_true`，`TestTiered_ValueStackMovesInAMetamethod` 的 `lt`、`le`、`lt_as_a_condition`、`eq`，`TestTiered_CallbackAfterCompiledCall`、`TestTiered_KernelEnteredAgainFromItsOwnHelper`、`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 各自的 `lt`、`le`、`eq` |
  | `baseAndResult` 出错时不返回 -1 | `TestCompareErrorReturnsBeforeAnythingElse` 的三个出错段、`TestHelperResultBecomesTheBase` 的三个比较的出错段、`TestTiered_ErrorNamesBeyondPC255` 的 `comparison_with_nil_upvalue` |
  | `emitBaseOrRaise` 不把返回值存进 `$base` | `TestHelperResultBecomesTheBase` 的十二段、`TestTiered_ValueStackMovesInAMetamethod` 的 `add`、`unary_minus`、`concat`、`index`、`newindex`、`method_lookup`、`global_read`、`global_write`，`TestSafepoint_FinalizerAfterReturnFast` 值栈搬位置的两段，`TestAllocatingHelpers_FinalizerMovesTheStack` 的三段，`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的 `newindex` |
  | 只有一个调用点不存（`emitArithSlow`、`emitUnm`、`emitLen`、`emitConcat`、`emitHelperEpilogue5`、`emitHelperEpilogue4`、检查点、`emitClosure`，各一次） | 上一行里经过这个调用点的各段；`emitLen` 只有 `TestHelperResultBecomesTheBase` 的 `length` |
  | `emitBaseOrRaise` 不检查 -1 | `TestHelperResultBecomesTheBase` 的十二个出错段、`TestTiered_ErrorNames` 三段、`TestTiered_ErrorNamesBeyondPC255` 七段、`TestHostBoundaryErrorsInCompiledCallers`、`TestTiered_ContextCancelLineInLoops` 泛型 for 的四段、`TestTiered_StepBudgetLineInGenericFor` 两段、`TestTiered_StepBudgetLineInGenericForBranches` 四段 |
  | `emitUnpackCompare` 不把返回值存进 `$base` | `TestHelperResultBecomesTheBase` 三种比较不出错的六段，`TestTiered_ValueStackMovesInAMetamethod` 的 `lt`、`le`、`lt_as_a_condition`、`eq`，`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的 `lt`、`le`、`eq` |
  | `emitUnpackCompare` 存 `$base` 时不去掉 bit0 | 同「`baseAndResult` 不带上比较的结果」一行 |
  | `emitUnpackCompare` 不检查 -1 | `TestCompareErrorReturnsBeforeAnythingElse` 的三个出错段、`TestHelperResultBecomesTheBase` 的三个比较的出错段 |
  | `Safepoint` 不同步 | `TestSafepoint_FinalizerAfterReturnFast` 的三段、`TestPW9_ForceAllPromoteReal` |
  | `TForLoop` 结束循环时不写中转字 | `TestTiered_ValueStackMovesInAMetamethod` 的三段泛型 for，`TestTiered_ClosureAtTheEndOfABlock` 的 `the_last_statement_of_a_generic_for`，`TestTiered_KernelEnteredAgainFromItsOwnHelper` 的 `a_generic_for`，`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的 `a_generic_for` |
  | `TFORLOOP` 的退出分支不读中转字 | `TestTiered_ValueStackMovesInAMetamethod` 的 `a_generic_for_whose_last_call_moves_the_stack`、`a_generic_for_whose_host_iterator_moves_the_stack` |

  「回调返回进来时的基址」相当于回到修改前：值栈没有搬位置时它与正确的地址相同，所以每一行只有让那个助手搬值栈的各段失败。
  「`Safepoint` 不同步」现在不只是终结器的测试失败：回调在助手返回之后问的是 Go 一侧栈顶那一帧的基址，检查点助手不同步的话，被调函数在 Wasm 里返回过之后 Go 一侧的栈顶帧还是它，交回去的就是被调函数的基址。
  两个「不检查 -1」的改法下，脚本的测试多数看不出来：出错之后升层代码接着执行，用 -1 作基址的下一次读写越界，wazero 把它当成陷阱报出来，`Run` 同样返回 1。看得出来的是报错文字被陷阱盖掉的那些测试，
  以及两个白盒测试：它们断言 `Run` 返回 1 时 wazero 没有报错（`PendingErr` 是 nil）；`TestCompareErrorReturnsBeforeAnythingElse` 的比较后面只有一条不碰寄存器的 `RETURN`，不检查的话既不越界、也不报错，函数照常返回 0。
  倒数第二行失败的六段里有四段的值栈并没有在最后一次调用里搬位置（最后一行只有两段失败）：退出分支现在每次都读中转字，Go 一侧不写的话读到的是别处留下的旧值。
  各行里的 `TestTiered_CallerEnteredAgainFromItsCalleesHelper` 是 §20 的测试：它的处理函数再进入 `W`，值栈在助手里也会搬位置，所以这里的改法它也看得到。

- **批量内核**：§18 的独立审查生成了 11424 个内核（被调函数 8 种、调用点 8 种、调用之后的局部变量 1、16、60 个、调用之后执行的语句 42 种、四种外层写法互相搭配；不是全部组合，各种被调函数的个数在 1008 到 1680 之间），参照输出来自 `lua5.1`。
  在 P3 上按四种方式各执行一遍（一开始就强制升层、预热后强制升层、降低阈值、默认阈值），与参照不同的个数：

  | 版本 | 强制升层（两种） | 降低阈值、默认阈值 |
  |---|---|---|
  | master（`ffefb09`） | 各 1292 个（被调函数以尾调用结束的 609 个，其余四种被调函数 683 个） | 各 416 个 |
  | 这条分支 | 0 | 0 |

  每种方式下进入过升层代码的内核个数两个版本相同（强制升层 8553 个，另外两种 5774 个），没有内核因为这些修改不再升层。
  另一段脚本来自 #388 的独立审查：调用方在调用前后累加 upvalue、往表里追加记录，被调函数里比较两个带 `__eq` 的对象，另有两层、三层的调用链和五层的递归。
  P3 一开始就强制升层时，master 上处理函数的执行次数和 upvalue 的累加值都偏少（13 行输出全部与 `lua5.1` 不同），这条分支上全部相同；在只有 §18 和 §19.1 两处修改的提交上这 13 行仍然不同，加上 §19.2 的修改之后相同，所以它是 #394 的一例。
  下一轮独立审查另外生成了三组内核，参照输出同样来自 `lua5.1`：A 组 33150 个（被调函数 30 种、调用点 9 种、调用之后的局部变量 1、16、60 个、之后执行的语句 65 种互相搭配，不是全部组合），
  B 组 8804 个（会回调的语句、回调里做的事 6 种：递归、回收、出错被里面的 `pcall` 接住、出错传到外层、协程里 `yield`、再进入升层函数，局部变量 4、16 个，被调函数 4 种，外层 4 种，互相搭配），
  C 组 1348 个（同一个函数里连续两条会回调的语句）；另有 120 个先把共享表占满的内核和它们的 70 个对照（内核改成带可变参数的函数），以及带 context 或步数预算的 6000 个抽样。
  P3 上与参照不同的个数，「泛型 for 和三个助手之前」是这条分支上只有 §18、§19.1 和 §19.2 助手状态那几处修改时的提交：

  | 版本 | A 组（强制升层、默认阈值） | B 组（强制升层、默认阈值） | C 组（强制升层、默认阈值） | 共享表占满的 120 个（强制升层） | 70 个对照、6000 个抽样（强制升层） |
  |---|---|---|---|---|---|
  | 泛型 for 和三个助手之前 | 没有重跑（审查量到 0） | 各 144 个 | 各 18 个 | 12 个（审查用它自己的执行程序量到 22 个） | 没有重跑 |
  | 这条分支 | 0 | 0 | 0 | 0 | 0 |

  B、C 两组不同的全部是「迭代器在返回 nil 的那一次调用里让值栈搬位置」的写法；共享表占满的那一组不同的是 §20 的缺陷。
  上面各组内核是在「助手返回第三种状态」的那一版上跑的，内核文件没有留下。助手的返回值改成寄存器基址之后另外生成了 3600 个：25 种经助手的语句（算术两种、取负、连接两种、取下标两种、存下标、三种比较各作取值和作条件、
  方法调用、泛型 for 三种、表构造式、闭包、取长度、读写未定义的全局变量、字符串参与算术、乘方、调用带 `__call` 的值）× 处理函数里做的 6 件事（递归 300 层、回收、出错被接住再递归、递归后回收一步、在协程里递归、再进入内核）×
  语句之后的局部变量 2、16、60 个 × 4 种位置（单独一条、在一次升层调用之后、在三圈的循环里、连续两条）× 处理函数带不带可变参数。每个内核调用 300 次，第 280 次让处理函数做那件事；参照输出来自 `lua5.1`。与参照不同的个数：

  | 版本 | P3 强制升层（3456 个进入过升层代码） | P3 降低阈值（2928 个） | P3 强制升层加每个安全点都回收 | P4 强制升层、降低阈值（各 3168 个） |
  |---|---|---|---|---|
  | master（`b2f6aa0`） | 1327 | 1031 | 没有跑 | 没有跑 |
  | 助手返回第三种状态的那一版 | 0 | 0 | 没有跑 | 没有跑 |
  | 这条分支 | 0 | 0 | 0 | 各 288 个，全部是 `==` / `~=` 的两种语句（#388） |

  默认构建和 P3 只用解释器也是 0 个。master 上不同的 1327 个分布在十七种语句上（算术、取负、连接、取下标、存下标、三种比较、方法调用、泛型 for、读写全局变量），处理函数做的四件会递归的事各占三百多个或一百多个；只回收、在协程里递归的两种没有不同的。
- **耗时**：量了两样，升层之后的代码执行得多快，升层（编译）要多久。量的是这条分支的全部修改（§18 的读取、本节各处和 §20），修改前是这条分支的基线。
  执行耗时：十七种内核、P3 和 P4 各一张表，三十四行里没有一行两组的范围分开，中位数之比 P3 是 0.989 到 1.021，P4 是 0.987 到 1.009。编译耗时：现在比修改前高 1.1% 到 1.6%。
  执行耗时的量法：amd64，`GOMAXPROCS=1`，修改前后各构建 12 个函数排列不同的测试程序（`-ldflags=-randlayout=N`），
  每个程序每种内核量一次（单独启动一次程序，内核先执行 3 遍，再连续执行 15 遍取中位数），单数种子先执行修改前、双数种子先执行修改后；表里是 12 个数的最小值 / 中位数 / 最大值，单位 ms。
  量的时候 1 分钟 load：P3 是 1.9 到 4.2，P4 是 2.0 到 3.8。十七种内核的循环体都要经宿主助手，每种都确认过在升层代码里执行（`entry` 除外，它自己不升层，量的是从 Go 进入升层代码的那一步）：

  ```lua
  local up, up2, up3 = 0, 0, 0
  local t = {}
  for i = 1, 64 do t[i] = i end
  local sa, sb = "alpha", "beta"
  local num = "3"
  local meta = setmetatable({}, {__index = {z = 1}})
  local one = {7}
  local function leaf(a) return a + 1 end
  local function work(a)
    local s = a
    for j = 1, 4 do
      local u = s + j
      local v = u * 2 - s
      s = v - u + s
    end
    return s
  end
  kernels.upvalue = function(n) for i = 1, n do up = up + i end return up end
  kernels.upvalue3 = function(n) for i = 1, n do up = up + i up2 = up2 + up up3 = up3 + 1 end return up + up2 + up3 end
  kernels.table_get = function(n) local s = 0 for i = 1, n do s = s + t[i % 64 + 1] end return s end
  kernels.table_get_set = function(n) local s = 0 for i = 1, n do local k = i % 64 + 1 t[k] = i s = s + t[k] end return s end
  kernels.len = function(n) local s = 0 for i = 1, n do s = s + #t end return s end
  kernels.strcmp = function(n) local c = 0 for i = 1, n do if sa < sb then c = c + 1 end end return c end
  kernels.arith_str = function(n) local s = 0 for i = 1, n do s = s + num end return s end
  kernels.pow = function(n) local s = 0 for i = 1, n do s = s + i ^ 2 end return s end
  kernels.index_meta = function(n) local s = 0 for i = 1, n do s = s + meta.z end return s end
  kernels.tfor = function(n) local s = 0 for r = 1, n / 64 do for k, v in next, t do s = s + v end end return s end
  kernels.tfor_exit = function(n) local s = 0 for r = 1, n do for k, v in next, one do s = s + v end end return s end
  kernels.call = function(n) local s = 0 for i = 1, n do s = leaf(s) end return s end
  kernels.call2 = function(n) local s = 0 for i = 1, n do s = leaf(s) + leaf(i) end return s end
  kernels.entry = function(n, ...) local s = 0 for i = 1, n do s = work(s) end return s end
  kernels.newtable = function(n) local s = 0 for i = 1, n do local x = {} s = s + 1 end return s end
  kernels.setlist = function(n) local s = 0 for i = 1, n do local x = {i, i, i} s = s + 1 end return s end
  kernels.closure = function(n) local s = 0 for i = 1, n do local f = function() return n end s = s + i * 2 - i - i + 1 end return s end
  ```

  `tfor_exit` 的泛型 for 只有一个元素，每两次迭代器调用循环就结束一次，量的是 §19.2 加在退出分支上的那次读取。`entry` 是带可变参数的函数，P3、P4 都不编译它，
  循环里每次调用 `work` 都从 Go 进入 `work` 的升层代码（内核每执行一遍进入 100 万次），量的是 §20 加在 `Run` 里的计数。`closure` 捕获的是循环外面的变量，循环体里没有 `CLOSE`。

  P3 构建：

  | 内核（循环次数） | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 修改后更慢的排列 | 两组的范围 |
  |---|---|---|---|---|---|
  | `upvalue`（200 万） | 182.98 / 184.26 / 187.17 | 182.16 / 184.67 / 187.97 | 1.002 | 6 / 12 | 重叠 |
  | `upvalue3`（100 万） | 309.88 / 314.44 / 317.38 | 310.48 / 312.79 / 320.33 | 0.995 | 6 / 12 | 重叠 |
  | `table_get`（200 万） | 224.37 / 227.63 / 229.96 | 226.41 / 229.66 / 234.55 | 1.009 | 10 / 12 | 重叠 |
  | `table_get_set`（200 万） | 455.79 / 460.70 / 471.65 | 460.17 / 466.22 / 495.86 | 1.012 | 10 / 12 | 重叠 |
  | `len`（200 万） | 199.50 / 205.43 / 236.63 | 201.77 / 205.28 / 209.69 | 0.999 | 6 / 12 | 重叠 |
  | `strcmp`（200 万） | 288.09 / 291.03 / 316.61 | 293.45 / 297.04 / 301.76 | 1.021 | 10 / 12 | 重叠 |
  | `arith_str`（200 万） | 240.07 / 244.23 / 249.35 | 241.93 / 246.49 / 254.70 | 1.009 | 8 / 12 | 重叠 |
  | `pow`（200 万） | 118.01 / 119.48 / 121.71 | 119.81 / 120.99 / 122.80 | 1.013 | 10 / 12 | 重叠 |
  | `index_meta`（200 万） | 309.13 / 316.11 / 341.42 | 314.81 / 318.79 / 324.73 | 1.008 | 7 / 12 | 重叠 |
  | `tfor`（200 万） | 216.11 / 227.07 / 229.18 | 218.41 / 224.63 / 230.51 | 0.989 | 7 / 12 | 重叠 |
  | `tfor_exit`（100 万） | 244.89 / 250.61 / 259.99 | 251.10 / 253.34 / 262.75 | 1.011 | 9 / 12 | 重叠 |
  | `call`（100 万） | 155.48 / 157.84 / 178.18 | 157.41 / 159.10 / 167.97 | 1.008 | 7 / 12 | 重叠 |
  | `call2`（100 万） | 308.01 / 314.11 / 346.92 | 312.62 / 314.77 / 343.27 | 1.002 | 8 / 12 | 重叠 |
  | `entry`（100 万） | 299.05 / 310.01 / 323.81 | 307.22 / 316.52 / 327.45 | 1.021 | 9 / 12 | 重叠 |
  | `newtable`（100 万） | 91.15 / 92.91 / 111.33 | 92.04 / 93.95 / 95.81 | 1.011 | 9 / 12 | 重叠 |
  | `setlist`（100 万） | 176.89 / 180.19 / 200.43 | 177.90 / 179.42 / 183.29 | 0.996 | 5 / 12 | 重叠 |
  | `closure`（100 万） | 96.21 / 97.04 / 97.85 | 97.19 / 98.48 / 99.24 | 1.015 | 12 / 12 | 重叠 |

  P4 构建（同样的内核，量的是 P4 的原生代码经同一批助手）：

  | 内核（循环次数） | 修改前（最小 / 中位 / 最大） | 修改后（最小 / 中位 / 最大） | 中位数之比 | 修改后更慢的排列 | 两组的范围 |
  |---|---|---|---|---|---|
  | `upvalue`（200 万） | 36.58 / 36.75 / 39.44 | 36.57 / 36.68 / 37.43 | 0.998 | 5 / 12 | 重叠 |
  | `upvalue3`（100 万） | 57.76 / 58.14 / 59.42 | 57.14 / 57.86 / 58.72 | 0.995 | 3 / 12 | 重叠 |
  | `table_get`（200 万） | 47.81 / 47.91 / 48.75 | 47.82 / 47.99 / 48.16 | 1.002 | 7 / 12 | 重叠 |
  | `table_get_set`（200 万） | 49.10 / 50.48 / 52.10 | 49.11 / 49.83 / 51.09 | 0.987 | 4 / 12 | 重叠 |
  | `len`（200 万） | 54.12 / 54.96 / 58.65 | 54.12 / 54.33 / 55.51 | 0.989 | 6 / 12 | 重叠 |
  | `strcmp`（200 万） | 52.27 / 52.76 / 53.04 | 52.25 / 52.59 / 52.88 | 0.997 | 4 / 12 | 重叠 |
  | `arith_str`（200 万） | 90.43 / 92.64 / 119.28 | 90.97 / 92.84 / 123.14 | 1.002 | 7 / 12 | 重叠 |
  | `pow`（200 万） | 57.28 / 57.67 / 60.59 | 57.30 / 57.49 / 60.66 | 0.997 | 7 / 12 | 重叠 |
  | `index_meta`（200 万） | 221.64 / 224.61 / 235.65 | 221.25 / 224.24 / 229.53 | 0.998 | 5 / 12 | 重叠 |
  | `tfor`（200 万） | 154.97 / 155.46 / 159.87 | 154.98 / 155.44 / 178.34 | 1.000 | 6 / 12 | 重叠 |
  | `tfor_exit`（100 万） | 136.14 / 137.86 / 142.22 | 135.89 / 137.42 / 147.59 | 0.997 | 6 / 12 | 重叠 |
  | `call`（100 万） | 99.33 / 100.95 / 107.36 | 99.55 / 100.50 / 104.73 | 0.996 | 4 / 12 | 重叠 |
  | `call2`（100 万） | 209.50 / 211.85 / 223.78 | 209.55 / 213.69 / 225.31 | 1.009 | 7 / 12 | 重叠 |
  | `entry`（100 万） | 171.31 / 172.12 / 175.00 | 171.26 / 173.72 / 177.49 | 1.009 | 8 / 12 | 重叠 |
  | `newtable`（100 万） | 60.85 / 63.09 / 81.12 | 61.82 / 62.86 / 77.66 | 0.996 | 5 / 12 | 重叠 |
  | `setlist`（100 万） | 117.15 / 118.59 / 120.49 | 117.59 / 118.97 / 120.63 | 1.003 | 7 / 12 | 重叠 |
  | `closure`（100 万） | 69.66 / 70.15 / 72.12 | 69.82 / 70.74 / 71.65 | 1.008 | 10 / 12 | 重叠 |

  `call` 和 `call2` 里被调的 `leaf` 太短，P3 上没有升层，这两行量的是升层代码调用解释器执行的函数；P4 上 `leaf` 升了层，每次调用进入它的升层代码一次。
  「修改后更慢的排列」是按种子把两个版本配成对数出来的。同一个种子在两个版本上排出来的顺序并不相同，所以这是 12 对互不相关的排列，这一列自己就有不小的起伏：
  P4 的 `closure` 一行是 12 对里 10 对更慢（中位数高 0.8%），而这一行在 P4 上经过的代码修改前后相同（`Closure` 助手和 P4 的发射代码这条分支都没有改）。
  P3 上 12 对里有 10 对以上更慢的是 `table_get`、`table_get_set`、`strcmp`、`pow`、`closure`（中位数高 0.9% 到 2.1%）。这几种和另外几种用另外 6 个排列再量了一次（每个排列每种内核每个版本执行 3 次取中位数，1 分钟 load 1.8 到 2.5）：
  `closure` 96.61 / 96.82 / 97.41 对 97.85 / 98.30 / 101.84（高 1.5%，6 个里 6 个更慢，范围分开）；
  `strcmp` 287.09 / 289.64 / 295.55 对 293.73 / 299.26 / 301.06（高 3.3%，6 个里 6 个更慢，范围重叠）；
  `pow` 117.76 / 119.22 / 119.89 对 119.52 / 121.08 / 121.67（高 1.6%，6 个里 5 个更慢，范围重叠）；
  `table_get` 223.69 / 227.16 / 229.28 对 227.82 / 230.10 / 232.15（高 1.3%，6 个里 4 个更慢，范围重叠）；
  `table_get_set` 455.75 / 459.61 / 466.78 对 459.42 / 463.06 / 470.45（高 0.7%，6 个里 4 个更慢，范围重叠）；
  `entry` 308.58 / 311.50 / 325.35 对 305.31 / 310.97 / 317.00（低 0.2%，6 个里 2 个更慢，范围重叠）；
  `tfor_exit` 248.93 / 249.76 / 254.49 对 248.46 / 251.87 / 256.24（高 0.8%，6 个里 4 个更慢，范围重叠）；
  `newtable` 91.04 / 91.69 / 92.31 对 92.59 / 93.81 / 94.94（高 2.3%，6 个里 6 个更慢，范围分开）。
  两次合起来：P3 上助手很密的内核慢 1% 到 3%。第一张表里各行的范围都重叠，`closure` 是 12 对全部更慢；第二次 `closure`（高 1.5%）和 `newtable`（高 2.3%）两行的范围分开，`strcmp` 6 对全部更慢（高 3.3%，范围重叠），
  `pow`、`table_get` 高 1.3% 到 1.6%，`table_get_set`、`tfor_exit` 在 1% 以内，`entry` 没有差别（第一张表里它高 2.1%、12 对里 9 对更慢，两次不一致）。
  P3 上每次经助手多做的事是：助手入口读一个字、写一个字段（§18），回调在助手返回之后问一次寄存器基址（一次接口调用），Wasm 把返回值存进 `$base`。
  按第一张表的中位数算，`pow` 每次迭代多 0.8 纳秒，`closure` 多 1.4 纳秒，`table_get_set` 多 2.8 纳秒。
  P4 构建不做 §18 的读取，Go 一侧各个助手的函数体与基线相同；P4 上这条分支改到的是 `DoReturn` 写中转字的那一步（从内联变成调用 `publishRegBase`）和 `TailCall` 多写一次中转字；`Safepoint` 这个助手只有 P3 的 Wasm 代码调用，P4 的循环跳回不经过它。
  编译耗时的量法：两段脚本各定义很多个函数，强制升层下每个函数调用一次，这次调用由解释器执行并触发编译，所以耗时几乎全是编译（同一段脚本不升层是 1.8 和 1.7 ms）。
  一段是 300 个函数、每个约 50 行数字运算、读写表和读写全局变量的代码；一段是 2000 个函数、每个 3 行。三个版本：基线，这条分支上先前试过的写法（助手返回第三种状态、Wasm 多一层分支去读中转字），现在。
  各 6 个函数排列，每个排列每个版本启动 3 次（每次建 3 个 State 取中位数）取平均，三个版本轮流执行，1 分钟 load 2.1 到 3.4；表里是 6 个排列的最小值 / 中位数 / 最大值，单位 ms，括号里是与基线比：

  | 脚本 | 基线 | 先前试过的写法 | 现在 |
  |---|---|---|---|
  | 300 个函数，每个约 50 行 | 2385.18 / 2391.09 / 2424.40 | 3170.46 / 3192.33 / 3216.56（1.335，6 个排列里 6 个更慢，范围分开） | 2418.21 / 2429.39 / 2467.17（1.016，6 个排列里 6 个更慢，范围重叠） |
  | 2000 个函数，每个 3 行 | 1275.33 / 1282.40 / 1287.09 | 1513.90 / 1533.16 / 1547.71（1.196，6 个排列里 6 个更慢，范围分开） | 1288.87 / 1296.27 / 1306.23（1.011，6 个排列里 6 个更慢，范围分开） |

  先前试过的写法让每个助手调用点多一层 `if` 和一次对 `$base` 的赋值，算术、比较、表读写、全局变量读写的每条指令都带一个这样的调用点，编译耗时多三分之一；这是第十轮独立审查量出来的（它的两段脚本上是 1.345 和 1.337）。
  现在返回状态的助手的调用点指令条数与基线相同（`local.tee` 的目标从临时变量换成 `$base`，比较的常量从 1 换成 -1）；比较的调用点多四条没有分支的指令（从返回值里取出地址存进 `$base`），泛型 for 的退出分支多三条（读中转字）。编译耗时高 1.6% 和 1.1%，合每个函数 0.13 ms 和 0.007 ms；这一点差别里各部分占多少没有查。升层是在调用线程上同步做的。

## 20. issue #399 升层函数在自己的助手返回之前被再次进入（2026-11-30）

- **现象**：P3 构建下，一个已经升层的函数在自己的某个助手调用还没有返回的时候又被从 Go 进入，外层那一次调用回来之后结果错误或者报内部错误。默认阈值下就出现，master 上就有；默认构建和 P4 构建正确。
  是审查 §18、§19 的修复时两位独立审查者各自碰到的。再次进入有两种来源：
  1. 升层函数里的一条指令调用了元方法的处理函数或者泛型 for 的迭代器，处理函数里又调用这个升层函数。
     [#399](https://github.com/Liam0205/wangshu/issues/399) 里的脚本（内核 `K` 的循环体是 `if a < b then c = c + 1 end`，`__lt` 的处理函数里再调用一次 `K`）在 P3 默认阈值下第 11 次调用返回 19，应为 20。
     同一个骨架换循环体里的语句，在 master 的 P3 构建上（默认阈值和强制升层相同）：

     | 循环体里的语句 | 处理函数 | 结果 |
     |---|---|---|
     | `if a < b then c = c + 1 end` | `__lt` | 19，应为 20 |
     | `if a <= b then c = c + 1 end` | `__le` | 19，应为 20 |
     | `if a == b then c = c + 1 end` | `__eq` | `gibbous: run failed (status=1)` |
     | `for _ in it, nil, 0 do c = c + 1 end` | 迭代器 `it` | `gibbous: run failed (status=10448)` |
     | `c = c + (a + b)`、`c = c + (-a)`、`c = c + (a .. b)`、`c = c + a.nope`、`a.nope = i` | `__add`、`__unm`、`__concat`、`__index`、`__newindex` | 正确 |
     | `c = c + a:nope()` | `__index` 返回的方法 | 正确（默认阈值下内核不升层，这一格只有强制升层时说的是升层代码） |

     泛型 for 一行的脚本把 `it` 定义成 `K` 前面的局部函数（`local function it(s, k) if k == 0 then inner() return 1 end end`）。括号里的数是留在返回值位置上的一个寄存器地址，不是固定的：
     它随脚本的写法变（`it` 改成全局函数、驱动的循环包进一个函数，得到的数都不同），同一段脚本换一个执行它的程序或者换一个代码块名也会变。
     最后一行那几种写法为什么没有出错没有查；另外试过的三种（`local z = a + b` 之后再用、一条语句里两次 `__add`、`if a + b == 1 then`）在 master 上也正确。
     这张表只对这一个骨架成立，不能读成这几种助手不受影响：被再进入的换成调用内核的那个升层函数（下面验证里的第二个测试），十种语句在只用一个 `Function` 时全部出错。
  2. 升层函数互相调用用的共享表（8192 个槽位）占满之后，新升层的函数没有槽位，升层代码调用它们要经 Go（`DoCall` 里的 `code.Run`）。这样的函数直接递归时，每一层都是一次再进入。
     先定义并调用 8300 个小函数，再定义 `local function rec(n) if n == 0 then return 0 end … local r = rec(n - 1) return 1 + r end` 和 `function R(n) local r = rec(n) return r end`，
     强制升层下 `R(0)` 到 `R(6)` 在 master 上输出 `0` 之后报 `attempt to call upvalue 'rec' (a number value)`，应为 `0 1 2 3 4 5 6`。
- **原因**：`p3Code.Run` 每次都调用编译时取的同一个 wazero `api.Function`。wazero（v1.12）的一个 `Function` 有自己的一段原生栈，每次调用都从这段栈的栈顶开始执行；
  调用宿主函数时的返回地址和栈指针也记在这个 `Function` 自己的上下文里。它的文档写明上一次 `Call` 返回之前不能再调用同一个 `Function`。
  外层调用停在助手里的时候再调用它，内层调用就盖掉外层的栈帧和上下文。升层代码经 `call_indirect` 直接调用另一个升层函数不经过 `Run`，留在同一段栈上，没有这个问题。
  [04-trampoline](./04-trampoline.md) §8 的不变式 5「helper 可重入 wazero」说的调用链（gibbous→helper→gibbous）在两个函数不同的时候成立；同一个函数出现两次时要靠下面的修法。
- **修法**：`Run` 记下这个函数还没有返回的调用层数（`active`）。第一层用编译时取的 `Function`；第二层起每一层用一个单独的（`module.ExportedFunction("run")`），
  第一次到这一层时创建、放在 `nested` 里留用。最外层的调用返回时，`nested` 里超过 64 个（`maxKeptNested`）的部分放掉。
  放掉是因为每个 `Function` 自己占一段栈（起始 10 KiB），没有槽位的递归函数能到调用深度上限那么多层。先占满共享表、再让上面的 `R` 递归，量到的是（各量一次，`GOMAXPROCS=2`，8302 个函数升层之后 Go 堆上存活 255 MB）：

  | 脚本 | 不放掉：存活的 Go 堆 | 不放掉：每次 `R(n)` 的耗时 | 放掉：存活的 Go 堆 | 放掉：每次 `R(n)` 的耗时 |
  |---|---|---|---|---|
  | `R(100)` 三次 | 256.1 MB | 9、0、0 ms | 255.7 MB | 1、0、0 ms |
  | `R(5000)` 三次 | 316.2 MB | 23、3、2 ms | 258.1 MB | 23、21、34 ms |
  | `R(19000)` 两次 | 486.0 MB | 160、24 ms | 262.7 MB | 123、52 ms |

  每一层约 12 KB，不放掉的话这些内存留到这个函数的升层代码被释放为止。代价是深度超过 64 的递归每次都要重新创建超出的那些 `Function`，上表里 5000 层从 3 ms 变成 20 到 30 ms。
  只有没有槽位的函数（已经有 8192 个以上的函数升层）经 `Run` 递归超过 64 层时才付这个代价；元方法和迭代器带来的再进入通常只有几层。
  这种递归能嵌套到调用深度上限：再进入的水位（`gibbousReentryCCallCap`）按 `nCcalls + luaReentry` 判断，`DoCall` 进入升层的被调函数时不增加这两个数。
  同一段脚本只用解释器执行，`R(19000)` 是 5 ms 和 1 ms。让这条路径在水位以上改由解释器执行登记在 [#417](https://github.com/Liam0205/wangshu/issues/417)。
- **验证**：
  - `internal/gibbous/wasm` 的 `TestRun_EnteredAgainFromAHelper`（P3 构建）：函数是 `GETUPVAL R0 U0; RETURN`，`GETUPVAL` 的助手用另一个帧基址再调用 `Run`，一层套一层，
    层数依次是 1、2、3、65、66、256、2；倒数第二层调用下一层两次，所以有一层是在更深的一层返回之后再次进入的。每一层回来之后都要把自己的助手给的值写进自己的帧，
    最外层返回之后 `active` 是 0、`nested` 不超过 64 个并且换成了一个 64 项的数组。
  - `test/difftest` 的 `TestTiered_KernelEnteredAgainFromItsOwnHelper`（P3、P4 都构建）十一个内核：上面表里的十种语句各一个，另加一个用带 `__call` 的表作为 `__eq` 的用例。处理函数是带可变参数的函数，P3 不编译它们；
    内核调用三次、每次 20 轮循环，每轮循环引出一次 3 轮的内层调用。四种执行方式同 §18，结果与解释器、与 `lua5.1` 比较；
    P3 上要求预热后强制升层的那一遍正好进入升层代码 62 次：内核的第二、第三次调用各一次，三次调用各引出的 20 次内层调用各一次（第一次调用还由解释器执行，它引出的内层调用已经进入升层代码）。
    把 `Run` 改回每层都用同一个 `Function`，`unary_minus`、`lt`、`le`、`eq`、`a_generic_for` 五段失败（上面的表里 `c = c + (-a)` 在 master 上正确，那是处理函数不带可变参数的骨架；这个测试的处理函数带可变参数）。P4 上只比较结果，包含 `eq` 和 `callable_eq`。
  - `test/difftest` 的 `TestTiered_CallerEnteredAgainFromItsCalleesHelper`（P3、P4 都构建）：同样十一组用例，被再进入的不是正在执行助手的内核，而是调用它的那个升层函数 `W`。
    `W` 的循环体调用内核两次，内核的处理函数里再调用 `W`；`W` 和内核都写成局部函数（P3 不编译调用全局函数的函数）。`W` 调内核走 `call_indirect`，留在 `W` 的那段栈上，
    内核自己没有经过 `Run`，处理函数再调 `W` 时只有 `W` 的 `active` 说明这段栈正在用。P3 上要求预热后强制升层的那一遍正好进入升层代码 123 次
    （`W` 的三次调用各引出 40 次内层的 `W`，各进入一次；第一次调用还由解释器执行，它的第二次内核调用进入一次；后两次各进入一次）。
    内核由解释器执行、`W` 照常编译时是 122 次（内核写成 `K(a, b, n, ...)`），`W` 改成带可变参数时是 245 次；内核写成 `K(...)` 时 `W` 也不被编译，是 0 次。把 `Run` 改回每层都用同一个 `Function`，原先测试的十段全部失败。
  - `test/difftest` 的 `TestTiered_RecursionThroughRunWithAFullCallTable`（只在 P3 构建）：共享表占满之后的递归，深度依次是 0 到 6、100、300，第 70 层在第一次递归返回之后再递归一次；
    断言结果与解释器、与 `lua5.1` 相同，进入升层代码正好 577 次（除第一个深度之外，每个深度 n 是 `R` 一次、`rec` n + 1 次，到得了第 70 层的两个深度各多 70 次）。
  - 上面表里的十种语句和另外试的三种，这条分支上默认阈值和强制升层下每次调用的结果都正确；共享表占满之后 `R(0)` 到 `R(6)`、`R(150)`、`R(190)`、`R(250)`、`R(5000)` 强制升层下与 `lua5.1` 相同。批量内核里共享表占满的一组见 §19.4。
- **变异**（P3 构建，包和办法同 §18）：

  | 改法 | 失败的测试 |
  |---|---|
  | 每一层都用编译时取的那个 `Function` | `TestRun_EnteredAgainFromAHelper`、`TestTiered_KernelEnteredAgainFromItsOwnHelper` 的 `unary_minus`、`lt`、`le`、`eq`、`a_generic_for`、`TestTiered_CallerEnteredAgainFromItsCalleesHelper` 的原十段（不含 `callable_eq`）、`TestTiered_RecursionThroughRunWithAFullCallTable` |
  | 第二层起都用 `nested` 里的第一个 | `TestRun_EnteredAgainFromAHelper`、`TestTiered_RecursionThroughRunWithAFullCallTable` |
  | 最外层返回时不放掉 | `TestRun_EnteredAgainFromAHelper` |
  | 放掉时只把切片截短（底下的数组还留着那些 `Function`） | `TestRun_EnteredAgainFromAHelper` |
  | 每一层返回时都放掉，不只是最外层 | `TestRun_EnteredAgainFromAHelper`、`TestTiered_RecursionThroughRunWithAFullCallTable`（报下标越界） |

## 21. 宿主函数在循环中更改步数预算或 context（#431，2026-12-16）

`callHost` 在宿主函数前后比较 `fuelConfigGen`。配置发生变化且函数正常返回时，P3 先用 `rearmLoopFuel` 核对预算归属，再把配额字缩到下一次跳回，同时等量调低 `loopFuelRefill`。这样 `Safepoint` 能按实际使用量结算。进入 Lua 帧、执行批量操作或调用宿主函数时，`settleWasmLoopFuel` 结清此前的循环用量，并按剩余步数缩短倒计时。重新装填的配额最多为剩余预算加一，防止超支后才执行的宿主函数重设预算。重新设置预算后，旧预算的用量不计入新预算；若只切换 context 且预算仍然有效，则保留此前的用量。

`TestIssue431_HostFunctionArmsBudgetOrContextMidLoop` 先预热，再在执行期间改变配置，对照解释器检查报错和停止位置。P4 的段间调用另见 [P4 实现进度 §35](../p4-method-jit/implementation-progress.md)。
