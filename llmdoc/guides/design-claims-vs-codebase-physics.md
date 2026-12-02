# Guide:设计稿主张须对本码库 physics 重新验证

> 适用:把设计稿热路径上的抽象记号(`(call $x)`)、固定 token(base/指针/句柄/视图)、或成本主张照搬到实现之前——尤其每指令必经的快路径、跨层/跨调用存活的值。**或处理「设计稿/task 描述/stub 注释承诺/外部依赖现状」类前序快照在事实变更后失效**(§5「时间维度」),**或主动去核一次外部依赖现状 / 判断某个上游修复是否随某版本发布**(§5.1)。**或脚本/工具链/包依赖在跨 OS / shell / runtime 版本物理环境间静默失败**(§6「空间维度」)。**或给一个新对象类型写分配路径时**(§4.1,同族分配器共有的每一步都是必须遵守的约定,漏一步的症状离原因很远)。P3 翻译全程复发,P2 编译层同理,P4 method-JIT 检查状态切换时同理,CI 矩阵扩平台时同理。
> 来源:`memory/reflections/2026-06-13-issue8-boundary-cost-round.md`(成本归类)+ `memory/reflections/2026-06-14-p3-pw5-table-ic-round.md`(边界成本预算)+ `memory/reflections/2026-06-14-p3-pw6-crosslayer-call-round.md`(段重定位 UAF,§2 第一实例)+ `2026-06-14-p3-pw7-pw4b-closure-tforloop-round.md`(难点过期)+ `2026-06-16-vs0e-varargs-stack-underflow-round.md`(调研先于实现)+ `2026-06-24-p4-doc-review-round.md`(外部依赖现状过期)+ `2026-06-30-pr27-f3-3b-darwin-arm64-execute-roundup.md`(sentinel 注释承诺与检查状态解耦)+ `2026-06-30-pr28-f3-3c-tri-platform-matrix-ci.md`(bash 3.2 vs 4+ / actions/cache symlink / homebrew 包政策 跨 OS 物理环境差异)+ `2026-07-08-pr83-forprep-stackgrow-fallout-round.md`(§2 第二实例:P4 native `base` 悬垂跨子系统复现)+ `2026-07-29-issue205-206-208-io-userdata-debug.md`(§4.1:file-handle userdata 漏 `LinkSweep`,收集器看不见对象,一次 `collectgarbage` 就以 arena 索引越界 panic)+ `2026-08-28-go127-upgrade-verification.md`(§5.1:确认 Go 1.27 是否含 golang/go#75804 修复,判据取工具链源码而非发布说明,并与 `go1.26.2` 对照区分「存在」与「引入」)——独立实例聚合为一个判断框架。

设计稿表达的是**语义意图**,用抽象记号写在纸上;它**不携带本码库的物理不变式**。三次了:把设计稿热路径上的一条主张/记号忠实誊写到加速层,本会产出一个 bug 或一处死优化——因为设计稿对某条 wangshu 专属的物理事实是盲的(边界成本、arena 段重定位、GC 根可达性……)。**热路径上的抽象记号在实现前,必须逐条对照本码库 physics 重新推导,而不是照抄伪码。** 这条横跨**性能**(誊写出死优化)与**正确性**(誊写出 UAF)两面,故单独成 guide,不并入 [[perf-optimization-workflow]]。

## 1. 边界成本预算——热路径上的 `(call $x)` 能否塌成 inline

设计稿 WAT 伪码里写成 `(call $helper ...)` 的快路径节点,是**记法不是承诺**:`$helper` 只表达「这里要做 X 语义」,不等于「这里要发一次真实跨层调用」。**PW0 spike 实测一次 gibbous→host imported 调用约 ~143ns**——若快路径上(尤其每指令必经的 IC 快路径)真的调用一次助手,「跳过哈希」省下的几个 ns 立刻被边界成本吞光,整个 inline 加速立项归零。

**实例(PW5)**:`02-translation.md` §3.4 把 `$ic_slot_load`/`$ic_key_match` 写成助手调用形式。正解是全 inline `i64.load`——table 活在 arena = wazero linear memory,`value.GCRefOf(v)`(低 48 位)**就是**字节偏移,`SNAP_INDEX` 是编译期立即数 ⟹ 所有槽 offset 都是常量,助手退化成几条 load。

**判据**:任何标在热路径的助手记号,实现前拿 ~143ns/次的边界成本预算重过一遍——它能不能塌成几条 inline load?能,就**必须** inline,否则该 opcode 的整个加速失去意义。

## 2. arena 段重定位——跨层/跨调用存活的 base/指针/视图,底层段会不会被 grow 搬走、谁能刷新

本码库的物理事实:**值栈与对象世界共享自管 arena,任意分配触发的 grow 会把段在 arena 里重定位**(改写底层基址)。设计稿把一个热路径值跨层画成「入口一次性收到、全程不变」的固定 token 时,这条不变式不在它视野里,却让那个「固定 token」在完成时变成悬垂指针。

**实例(PW6)**:`04-trampoline.md` §2.2 把 `$base`(linear memory 字节偏移)画成 gibbous wasm 函数入口锁定、全程不变。但 gibbous 帧经 `h_call` 调更深 Lua 帧时,嵌套 `growStack`(`internal/crescent/state.go`)把值栈段在 arena 重定位、改写 `th.stackBaseW`,返回后陈旧 `$base` 指向已 Free 旧段 = **UAF**。解法:`h_call`/`h_tailcall` 返回**重算后的新 base**(i64,负哨兵表错),CALL 翻译 `local.tee`→负则 `return 1` 冒泡/否则 `local.set $base` 刷新。

**判据**:这个 token 在它存活的窗口内,底层存储会不会被搬动/失效?谁有能力刷新它、在什么时机?「入口锁定、中途不能自刷新」的载体(wazero local)碰到任何「跨层调用后恢复」的点,都是潜在失效点,必须由被调侧返回时回传刷新后的值。⚠️ **解释器恰好因「每次访问经 `th.slot(i)` 现算地址」碰巧免疫,反而掩盖危险——照搬解释器「能跑」不等于加速层「能跑」**(见下「如何用」)。这是 `feedback_arena_view_aliasing`「形式 Y 别名」隐患的 gibbous 帧对偶。

**第二实例(PR #83,P4 native 层,跨子系统复现同一物理事实)**:`nativeCode.Run`(`internal/crescent/gibbous_host_p4.go`)在入口捕获 `base`(arena 绝对字节偏移),把它当固定 token 传给每次 `RefreshJitCtxAddrs`;但一次会 grow 值栈的 host 调用(`enterLuaFrame` → `growStack`)同样把值栈段在 arena 重定位并释放旧段,入口 `base` 变悬垂(issue #80)。**与 PW6 是同一条物理事实(arena 段可被 grow 重定位)在两个独立加速层(P3 wasm trampoline / P4 native codegen dispatcher)里各自被触发**——判据「谁有能力刷新它、在什么时机」在新子系统里必须重新逐条核对,不能假设「P3 已经修过,P4 就自动免疫」。解法同构:`RefreshJitCtxAddrs` 改为从活的线程状态重算 `vsBase`(`(stackBaseW + cur.base)*8`),不再信任入口捕获的参数。

### 2.1 table gen 约定——写下 invariant 的同时盘点全部 producer,不能只修 fuzz 撞到的那一格(2026-09-13,#260)

与 §2 同一类物理事实:一个被加速层固化成编译期立即数的量(这里是 IC 快照里的 **node slot index**),它的
有效性靠另一个字(`gen`)担保;解释器 `icGetTable` 每次命中都复验 `NodeKey`,gen 只是快速否决,而 P3 wasm
`emitGetGlobal` 与 P4 native GETGLOBAL/SETGLOBAL NodeHit 是 **gen-only**——**invariant 强度由最严 consumer
定义**,所以任何改变「哪个 key 占哪个 slot」的 producer 都必须 BumpGen。

`internal/crescent/rawtable.go` 的 producer 清单(约定已写进该文件头注):

| producer | 改变 key→slot 吗 | BumpGen | 备注 |
|---|---|---|---|
| `rehash`(含 array↔hash 迁移) | 是 | 有(原有) | |
| `insertNewKey` Brent 重定位 | 是 | 有(2026-07-02,seed `4b3d10ff`) | 第一实例 |
| `rawSet` 删键(val=Nil,节点从有值变成已删除) | 否:键留在节点里(#338 起),同键再写回到原节点 | 有 | 键→槽位没有变。现在的消费者都自己检查节点的值(见下表),没有哪一个要靠这次 bump;保留它是沿用 #338 之前的行为,见表后的说明。`TestRawTable_DeleteKeepsKeyAndNode` 断言;对已删除的键再赋 nil 不 bump |
| `insertNewKey` 新键接管主位置上已删除的节点 | 是：节点换了键 | 有（#338） | P3 wasm `emitSetGlobal` 内联写 Nil 时不经过 `rawSet`、不 bump，所以节点换键的这一刻必须 bump，否则读方的 gen-only 快照会把新键的值当成旧键的。`TestRawTable_DeadNodeTakeoverBumpsGen` 断言，`TestTiered_ClearWhileTraversing/deleted_global_node_taken_over` 在 P3 的内联路径上断言 |
| `gc/sweep.go` weak 表清项(哈希部分) | 只清值时否(键保留);键指向的对象已死、换成 `object.DeadKey` 时是 | 有 | `TestWeak_SweepClearBumpsGen`、`TestWeak_ClearedValueKeepsKeyForNext` 断言;只清了数组槽时不 bump(与 `rawSet` 在数组部分赋 nil 一样) |
| `gc/sweep.go` `clearDeadStringKeys`：弱表里回收器清掉值的节点，全部弱表走完之后字符串键仍然是死的，换成 `object.DeadKey` | 是：节点不再持有原来的键 | 有（#348） | 每张有键被换掉的表各 bump 一次，与清条目的那一次分开；`TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen` 断言 |
| `gc/sweep.go` `clearDeadKeys`：已删除节点里对象已死的键换成 `object.DeadKey` | 是：节点不再持有原来的键 | 有（#338） | `TestDeadKey_ObjectDiesAndKeyIsReplaced` 断言；没有键被替换的回收不 bump |
| `growArray`（`Table.Preallocate` 扩大数组部分；哈希部分里落进新范围的整数键把值搬进数组部分，原节点变成已删除，其余节点不动） | 是：数组块换了，被搬走的键的节点失去值 | 有（#363） | 没有扩大时直接返回、不 bump；`TestGrowArray_MovesHashIntegerKeys`、`TestGrowArray_KeepsArrayAndNeverShrinks` 断言 |
| `insertNewKey` 新键放入空闲节点(main position 空闲 / `findFreeNode` 给的节点) | Nil→key | 不需要 | IC 只在 `val != Nil` 时回填(`ic.go` 的 `rawGetWithLoc` 对已删除的节点返回 `locNone`),空闲节点不可能被快照 |
| `nodeSetVal` 改值、同一个键写回它已删除的节点 / `SetTableArrayAt` | 否 | 不需要 | IC「改值不 bump」正是靠它 |
| P3 wasm `emitSetGlobal` 命中时写 Nil(P4 的 SET 类内联路径都检查新值 != Nil,它不检查) | 否:键保留、值为 Nil,与 `rawSet` 删键得到的已删除节点相同 | 不需要(它自己不 bump) | 读方的内联路径都检查节点的值 != Nil,读到已删除的节点会退到 helper;节点之后被别的键接管时由上面「接管」一行 bump。与 P4 的守卫不对称 |

**为什么两个月才解决**:2026-07-02 修第一实例时反思已经写「已修一处不代表全表安全」、doc-gaps 记了
「producer 清单未落」,但排到了「P4 arm64 port / P5 前」这种里程碑之后,而实际工作量是一格 grep 加三处
判断。fuzz 碰到的正是清单上下一格。

**代价与备选**:删键 bump 让该表所有 IC 一起失效——解释器侧同表每个 pc 重新回填并累加 `Refill`
(会影响 P2 megamorphic 判定),native 侧写死在机器码里的 gen 一旦落后就永久退回 helper(本轮没有重快照
机制)。审查时的 P1 微基准(`t.a=nil t.a=i` 交替 20 万次,`-cpu=1`)慢约 5%~6%。另一条同样满足约定
的路线是给**所有** gen-only 消费者补 NodeKey 比对(键是常量,一条 `cmp`)之后再让删键与 Brent 重定位
不 bump——注意「所有」:不只是 P4 GETGLOBAL/SETGLOBAL NodeHit,还有 P3 wasm GETGLOBAL/SETGLOBAL
NodeHit;有 NodeKey 比对的是 P4 amd64/arm64 的 GETTABLE/SETTABLE NodeHit(amd64 Guard 5 / arm64 Guard 4)
和 P3 wasm 常量键 GETTABLE/SETTABLE/SELF NodeHit(`translate_table.go` 的 `emitSlotInTable`,#362 起)。漏掉
任何一个就把 #260 的别名缺陷重新引进那个后端。本轮取正确性优先;若 IC 抖动成为问题,先看这里。

#338 之后删除不再清键，同一个键删了再写会回到原节点，键→槽位的映射在删除时并没有变。删除仍然 bump，
但它不是任何消费者的正确性所依赖的：gen 没有变说明不了节点仍然有值（P3 的 `emitSetGlobal` 内联写 nil
不 bump），也说明不了拿到的还是原来那张表（不比对 TableRef 的消费者会遇到 gen 数值相同的另一张表，
用同一个构造函数建出来的对象 gen 本来就相同；比对 TableRef 的消费者也会遇到，原来那张表被回收之后，
新建的表可以分配在同一个地址上，gen 也相同，[#362](https://github.com/Liam0205/wangshu/issues/362)、
[#364](https://github.com/Liam0205/wangshu/issues/364)）。所以每个内联消费者都自己检查节点的值，下表的守卫列
每一行都有「slot != Nil」；固化了下标、访问的又不是全局表的消费者，还要检查下标在拿到的这张表之内。删除时不 bump 可以让同一张表的内联路径在删除之后继续有效，要不要这样改
记在 [[doc-gaps]]。

**内联 consumer 清单**(只靠 gen 的和另有校验的都列在这里;与上面 producer 表配对,改任何一侧都要对照另一侧。SET 类消费者里,P4 的
SETGLOBAL / SETTABLE NodeHit 和 P3 wasm 常量键 SETTABLE NodeHit 还会检查要写入的新值 != Nil,P3 wasm
`emitSetGlobal` **没有**这道检查——就是上表最后一行记的那个不对称;新值检查只与删除语义有关、与 gen 别名
无关,所以守卫列一律不列它):

| consumer | 守卫 | 位置 |
|---|---|---|
| P4 native GETGLOBAL / SETGLOBAL NodeHit | gen + slot != Nil | `peroptranslator/emit_ops_amd64.go` `emitInlineGetGlobalNodeHit` / `emitInlineSetGlobalNodeHit`;arm64 见 `emit_arm64.go` `emitInlineGetGlobalNodeHitArm64` / `emitInlineSetGlobalNodeHitArm64` |
| P4 native GETTABLE / SETTABLE NodeHit | gen + 下标在表内(`index <= hmask` 且 `nodeRef != 0`) + **NodeKey** + slot != Nil | `emit_ops_amd64.go` Guard 5;`emit_arm64.go` `emitInlineGetTableNodeHitArm64` / `emitInlineSetTableNodeHitArm64`(那里编号 Guard 4) |
| P3 wasm GETGLOBAL / SETGLOBAL NodeHit | gen + slot != Nil | `wasm/translate_table.go` `emitGetGlobal` / `emitSetGlobal` |
| P3 wasm GETTABLE / SETTABLE / SELF(常量键 NodeHit;ArrayHit 的常量键和寄存器键) | IsTable + TableRef + gen + 下标在表内 + **NodeKey** + slot != Nil(ArrayHit 没有 NodeKey 这一项,寄存器键另外比对键的数值) | `wasm/translate_table.go` `tableInlineable` → `emitTableGuard` + `emitSlotInTable` + `emitSlotBase`。TableRef 和 gen 都相同也不一定是原来那张表(地址被新表重用,#362),所以「下标在表内」和 NodeKey 不能省;`TestPW5_InlineSlotGuards`、`TestTiered_TableAtAReusedAddress` 断言 |
| 解释器 `icGetTable` / `icSetTable` | TableRef + gen + 下标在表内 + NodeKey 复验 + slot != Nil | `crescent/ic.go`(不是 gen-only,gen 只是快速否决)。哈希部分经 `object.NodeIfInside` 取键和值,缓存的下标不在拿到的这张表之内就当未命中(地址被新表重用,#364);`TestIC_NodeHitOnATableAtAReusedAddress`、`TestDiff_FieldOfATableAtAReusedAddress` 断言 |
| P4 单条 GETTABLE / SELF 的模板（整个函数只有一条表访问；SELF 的哈希模板还用作 SELF + CALL spec 模板的前半段） | gen + 下标在表内 + NodeKey + slot != Nil（数组部分的模板没有键，是 gen + 下标在表内 + slot != Nil） | `jit/amd64/pj4_template.go` `EmitGetTableNodeHit` / `EmitSelfNodeHit` / `EmitSelfNodeHitNoRet`，数组部分是 `EmitGetTableArrayHit` / `EmitSelfArrayHit`；arm64 对应 `jit/arm64/pj4_template.go` |
| P4 单条 SETTABLE 的模板 | gen + 下标在表内 + NodeKey + slot != Nil（数组部分的模板没有键，是 gen + 下标在表内 + slot != Nil） | `EmitSetTableNodeHit` / `EmitSetTableArrayHit`（arm64 同）。不比对 TableRef，所以「slot != Nil」这一项挡住的不只是同一张表上的删除，还有 gen 相同、这个字段已经删除的另一张表；`TestTiered_SingleStoreTemplate` 断言。「下标在表内」（本行和上一行）：数组部分是 `index < asize`，哈希部分是 `index <= hmask` 且 `nodeRef != 0`。不比对 TableRef 的消费者遇到的可以是 gen 相同但更小的表，少了这一项，后面几项读的就是表外的内存；`TestPJ4Templates_Execute`、`TestTiered_TemplateOnShorterTable` 断言 |

**判据**:约定成文那一刻就把 producer 列成表并逐条标「已 bump / 补 / 不需要(为什么)」,再写一个**直接
断言约定本身**的单元测试(`TestRawTable_SlotReuseAfterDeleteBumpsGen`、`TestRawTable_DeadNodeTakeoverBumpsGen`:槽位换主必伴随 gen 变化,gen 的基准要在删除之后取,因为删除自己也 bump;
`TestWeak_SweepClearBumpsGen`:weak 清项同样 bump;都不依赖任何 consumer)——**每个 producer 一条**,
不是有一条就算。清单不完整时,缺的每一格都是一个待发的 fuzz issue。反思
[[2026-09-13-issue260-nil-immediate-and-delete-gen]] 教训 3。

## 3. 成本归类:架构成本 vs 实现浪费——援引前提判否优化前先分类

[[design-premises]] 前提一明写「per-item 跨界被边界成本吃光收益」是设计预期。最危险的反应是直接援引前提把一个性能 issue 判为「已知限制、无需修」。**前提能判否一个优化提案,但不能拿来掩护实现浪费。** 先 profile 定位成本来源,再把成本拆成两类:

- **架构成本**:NaN-boxing/arena/边界拷贝纪律带来的、前提二四项税决定的固定开销——这是设计选择,不该为它违背前提去优化;
- **实现浪费**:与架构无关的纯实现冗余——无论形式是否被前提判为非主推,都该消除。

**实例(issue8)**:`Call` 的 72 B / 2 allocs 表面像「边界成本=架构给定」,实为返回值**双拷贝**(VM 栈→inner slice→public slice,与 nret/脚本复杂度无关)的可消除冗余;`CallInto` 直切活动区零拷贝即消除,不触碰任何前提。

**判据**:收到「在 X 形式下比对标对象慢」时,先问「这笔成本是架构选择的必然,还是可消除的实现冗余?」。只有架构成本才适用「这是已知设计权衡」的回应——尤其当该形式是**首个目标宿主的真实热路径**且对标场景是已承诺的 drop-in 卖点时。

### 3.1 优化建议本身也要先过成本分布,不只是先过前提分类

上面讲的是收到「慢」类归因时先分类;本节讲**主动提优化建议**时,同一个「先量后判」的顺序同样必须
遵守,否则会推荐一个建立在错误权重上的改动——这不是运行时热路径独有的问题,CI 配额 / 资源上限一类
工程配置同样适用同一物理事实:**没量过的地方,直觉给的权重经常是错的**。

**实例(nightly step timeout 与 budget 轮,2026-08-19)**:某 CI job 的预算里有五个步骤,直觉认为
「上限最大的那个」是压缩收益最大的目标,于是连续五轮建议把一个 150 分钟上限的步骤压到 90 分钟——
实测那个步骤只跑 2 分钟,那个 150 分钟上限是从没接近过的防卡死上限,压缩它省不下任何时间。真正占
job 87% 时长的是另一个从没被怀疑过的步骤,因为它的表面参数(每个目标 45 分钟)看起来「合理」,
直到乘上目标数量才现出原形——`per X` 类配置的真实成本永远是「显示值 × X 的实际数量」,而 X 的
实际数量是最容易被读错或读旧的那个因子(§5「时间维度」的又一形式:配置描述里的计数会过期)。

**判据**:提「压缩 X」类优化建议之前,先把同一预算里**每一项的实测耗时**列一遍,再看 X 占几成——
占比明显小的项,压缩它只会降低一个从未触达的上限,不会改变实际时长;真正的目标永远是占比最大的
那一项,而「占比最大」只能靠量,不能靠「哪个上限数字看起来最大」去猜。与 §3 主体的关系:那条讲
「先分类再判优化提案是否成立」,本条讲「先量分布再判优化目标选对了没有」,两者都拒绝在没有 profile
/ 实测数据时下判断,只是前者管**判否**,本条管**选目标**。

## 4. GC 根可达性——复用栈/共享 arena 返回的值,根还在不在

把内部缓冲区切片直接返回省分配、或让加速层持有指向共享 arena 的值时,**根可达性不能靠推理下结论,必须 stress 实测**。本码库的物理事实:值切片指向复用栈/arena,持有者复位后,槽位值只有在仍被某条根链覆盖时才可达。`Call` 返回后 `runningThread` 复位为 nil,**主线程的栈此时不是根**(根集合只扫 `runningThread` 和 resume 链),所以 `callOnStack` 返回的切片只在下次进入 VM 或宿主触发收集(`Collect()`,或越过阈值的 `MaybeCollectNow()`)之前有效。

**实例(issue8 教训 2)**:`CallInto` 零分配直切 `th.stack[:nret]`,用 `SetGCStressMode(true)`(每个安全点触发 GC)+ 复用 dst 循环 + string 返回值(经 arena)500 轮读出仍正确;配套覆写约定(返回值下次进 VM 前被覆写,godoc ⚠️ 标注)。门面层的 `CallInto` 在返回前就把值转换完，所以安全。但当时据此写下的「`mainTh` 仍是同级常驻根」是错的(#292 一轮订正):压力模式只在 VM 内部的安全点收集，覆盖不到「两次调用之间由宿主 `Collect()`」,这个错误说法因此一直没被测出来，#292 正是这条路径上的悬空引用。

**判据**:任何「返回内部缓冲区切片以省分配」或「加速层持有共享 arena 值」的优化,GC stress 实测 + 覆写约定测试是上线前必做项,不是可选;**另外要单独测宿主在两次调用之间 `Collect()` / `MaybeCollectNow()` 的情况**,压力模式测不到它。与 `feedback_arena_view_aliasing` 同物理基础。

### 4.1 新对象类型的分配路径必须照抄同族分配器的每一步

§4 讲「已有对象在优化之后还可不可达」,本节讲**另一侧**:一个**新**对象类型有没有进入收集器的视野。

**核心断言**:在本码库,一个对象类型的「分配」不是一个函数调用,是一组**必须一起做完**的登记动作——写头(颜色)、挂 sweep 链、记账。`internal/crescent/alloc.go` 里三个现成分配器(`allocLuaClosure` / `allocOpenUpvalue` / `allocTable`)每一个都写着 `AllocX` + `LinkSweep` + `AllocCharge` 这三步,**同族分配器里出现 N 次的动作就是必须遵守的约定,不是那几个函数各自的选择**。

**实例(2026-07-29,#205)**:io 三个标准流做成 file-handle userdata 时,原型直接调 `object.AllocUserdata`、跳过了 `LinkSweep`,于是对象 header 里既没有颜色也没有 sweep 链,收集器根本看不见它;创建句柄之后一个 `collectgarbage()` 就以 arena 索引越界 panic,而那些句柄仍然从 `io` 表可达。上一轮为此整段撤回并开 #205(见 [[prove-the-path-under-test]] §4.3b),这一轮加 `State.NewUserdata` 把三件套固定成唯一入口,`TestIOHandles_SurviveGC` 在反复收集与分配压力下防住它。

**为什么值得单列**:少任何一步的**症状离原因很远**——越界 panic 出现在 GC 里,而错误在分配处;而且它只在收集器真的跑起来时才暴露,所以「功能全对」与「会破坏 arena」可以同时成立(上一轮的原型就是这种情况:`:write` / `:close` / `getmetatable` 全对,一次 `collectgarbage` 就炸)。

**判据**:给一个新对象类型加分配路径时,先读同一文件里已有的分配器,把它们**共有的每一步**都照做,并把新入口做成**唯一入口**,让下一个人无法再跳过。反思实例 [[2026-07-29-issue205-206-208-io-userdata-debug]] 教训 1。

**记账要覆盖对象在头以外持有的内存(2026-10-04,#291)**:`AllocCharge` 只记对象本身的字节时，对象在 arena 里另外
分配、随它存亡的内存(协程的值栈段和 CallInfo 段)不进分配量，也不进存活字节。协程改成可回收的 Thread 对象后，
只记了头，结果只建协程的循环永远到不了阈值(峰值 53 MB / 115 MB)。修法照 lua5.1 把线程栈算进 `totalbytes`:
创建时连栈段一起记账，栈段增长经 `Collector.Account`(只记账、不收集)记增量,`Roots.ReleaseThreads` 返回存活线程的
栈段字节计入存活量。判据：新对象类型的「记账」一步，要把它拥有的所有外部段都算上;回归测试要有不调用
`collectgarbage()` 的用例断言内存峰值有界。反思实例 [[2026-10-04-issue290-292-coroutine-gc-and-run-collect]] 教训 4。

**恢复侧对偶(2026-08-04,#229)**:同一条元纪律——**同族里重复出现的动作是必须遵守的约定,不是那几个函数各自的
选择**——在**返回 / 退出路径**上的形式记在 [[cross-backend-semantic-fix-sweep]]「共享层恢复动作的兄弟
路径不对称」节:`doReturn` 的终止分支漏了「把 top 恢复成 caller 逻辑帧顶」这一步,而同一条调用约定
(PUC `lvm.c` `OP_RETURN` 的 `if (b) L->top = L->ci->top`)在另外三处兄弟路径上早就在做。两条的症状
都离原因很远:那边 panic 出现在 GC 里而错误在分配处,这边报错出现在 SETLIST 而错误在 RETURN。

## 5. 时间维度——设计稿/task/stub 注释承诺/外部依赖现状的前序快照在事实变更后失效

前 §1-§4 是**空间不变式**(边界成本/段重定位/成本归类/根可达性)——同一时间点对码库 physics 的判断。**时间维度**是不同时间点的快照失效:设计稿/task 描述/stub 注释承诺/外部依赖现状,在写下当时为真,但**后续事实变更(前序里程碑完成 / 检查状态切换 / 外部依赖升级)使快照过期**,照搬过期快照导致死优化或潜伏 bug。

**六个独立形式**(前四个在「前序事实变更」时间轴上——前序里程碑 / 前序调研 / 外部依赖 / 注释承诺;第五个在「运行期对象跨 Run 重建」这条更快、更贴近热路径的时间轴上;第六个不在时间轴上,而是「配置描述的计数」这个量本身从不自我核验):

| 形式 | 实例 | 快照内容 | 失效触发 |
|---|---|---|---|
| **难点过期** | PW7 CLOSURE/CLOSE 设计稿 §3.7 标核心难点是「open upvalue 存储协议」,实际 VS0-c 已解 | 设计稿对里程碑难点的判断 | 前序里程碑(VS0-c)回头消解了后续难点 |
| **task 描述失实** | VS0-e task #6 三项里两项已被 VS0-c + PW10 R2 隐性完成 | task 描述对工作量/范围的快照 | 延后 ≥6 个月的 task,中间隐性交付 |
| **外部依赖现状过期** | P4 doc-review:wazero internal/engine/compiler 已切 wazevo / darwin/arm64 MAP_JIT 实现不存在 / Go 1.22 已过保 | 设计文档对外部依赖现状的引用 | wazero / Go / 平台 API 升级 |
| **sentinel 注释承诺与检查状态解耦** | `arch_arm64.go::archSseOpForArith` stub 注释「当前 archSupportsSpec 返 false,本函数不会被调用——sentinel 返 (0, false) 保底」,但检查变为 true 时本函数真的被调用,stub 静默返 (0, false) 让所有 PJ2 spec 测试 0 命中 | stub 隐含承诺(「信本函数不会被调用」) | 检查/配置/上下文状态切换 |
| **promotion 写死快照 vs 运行期跨 Run 重建** | issue #67 / PR #82:GETTABLE/SETTABLE NodeHit inline 把编译期 IC 记录的表指针作身份 guard 写死进段,但 n-body `bodies[i]` 这类局部表每个 Run 都在新 arena 偏移重建,身份 guard 跨 Run 100% 落空、inline 从没真正生效 | 段里写死的运行期对象身份指针 | 运行期对象**跨 Run**在新 arena 偏移重建(不用等跨里程碑,下一个 Run 就失效) |
| **陈旧计数** | nightly workflow 的 `gofuzztime` description 写「per target(4 targets)」,实际源码可见的无 tag 目标是 6 个;`6 × 45m = 270 分钟` 与实测吻合,而这个「4」把这一步的预算低估了三分之一,长期没人怀疑 | 「per X」类配置描述里 X 的计数 | 目标数量随代码演进增减,而描述文本不会自动跟着改 |

**陈旧计数形式特征**:任何写成「per X」的配置项(超时、预算、并发度……),它的真实成本永远是
「单项显示值 × X 的实际数量」,而 X 本身是一个会随代码演进变化、却不会自动触发任何检查的量——加一个
新 fuzz target、加一个新并发 worker,这类计数配置的 description 完全可以继续写着旧数字,不会报错、
不会变红,直到有人拿实测耗时反推才发现「per X」乘出来的数远大于直觉预期。这是 §5 时间维度里**最难
被 §5 现有判据覆盖**的一格——它不依赖「前序里程碑」「外部依赖升级」这类明显的事件触发,纯粹靠时间
流逝(代码演进)让描述与事实之间的距离越拉越大,而没有任何显式的「切换」时刻可以安排审计动作。

**判据**:凡是「per X」的配置项,写下或读到它时都要核一遍 X 的**实际数量**(源码扫描出来的,不是
文档描述里写的);这类数字本身不会因为数量变化而报错,唯一能抓住它的动作是主动去数一遍。反思实例
[[2026-08-19-nightly-step-timeouts-and-budget]] 教训 4。

**sentinel 注释承诺形式特征**:「**当前 X 为 Y,所以本函数 Z**」——X 是检查/配置/上下文状态,Y 是当前值,Z 是基于 Y 的安全行为(stub / sentinel / no-op)。注释当时为真,X 切换时若未同步审计本函数,Z 行为变成**静默 bug**——没有 panic、没有 error、没有日志,只是性能数据上「投机路径 0 命中」或正确性上「fallback 永远走到」。

**判据**:
- **写 stub / sentinel 时,若注释含「当前 X 为 Y,所以本函数 Z」,在 X 切换的同一 commit 必须同步审计本函数**——`grep -rn "当前.*返 false\|当前.*不会被调用\|sentinel.*保底" <pkg>` 是检查变为 true 的同一 commit 里的标准动作;
- **stub 默认应 panic 而非保底**——「保底」是隐含承诺(信本函数不会被调用所以静默),panic 是显式约定(若被调用立刻报错);panic 让检查变为 true 时此类 bug 立刻可见,sentinel 让其潜伏;
- **「sentinel 静默」+「测试断言命中率」是配对纪律**——若性能敏感不能 panic 必须用 sentinel,配套测试必须断言「该路径被走到」(本会话 PJ2 spec 测试断言命中率 > 0 抓到了 bug),否则就是结构盲区;
- **接延后 ≥6 个月的 task 前必先重核每一项现状**(task 描述可能失实);**大文档发布/审查前对外部依赖现状做事实层 checklist**(外部依赖现状过期);**开始任何标注「难点」的里程碑前先核实难点是否仍在**(前序里程碑可能已解);
- **给 IC / inline 快路径写「把编译期运行期对象身份快照写死进段」的 guard 前,先问「这个身份会不会因跨 Run 重建而失效」**——若被测对象每 Run 在新 arena 偏移重建(promotion 只记录一次快照),身份 guard 会跨 Run 100% 落空、快路径从没真正生效,优先换成与对象地址无关的 key/shape 内容 guard(issue #67 换 hmask 边界 + `nodeRef != 0`);这条的度量侧对偶见 [[prove-the-path-under-test]] §8(读收益要按跨 Run 稳态 dispatch,别信单 Run 命中数)。
- **凡是「per X」的配置项,写下或读到它时都要核一遍 X 的实际数量**——这类数字不会因数量变化而报错,唯一能抓住它的动作是主动去数一遍(nightly `gofuzztime` description 的「4 targets」实际是 6 个,3 分之 1 的预算低估长期无人发觉)。
- **主动核一次外部依赖现状时,判据取那份源码而不是关于它的陈述,并且「存在」要配一次旧版本「不存在」的观察**——详见 §5.1(#180 确认 Go 1.27 是否含 golang/go#75804 修复:读 `$GOROOT` 里的 `internal/fuzz/fuzz.go` 看表达式变化 + 注释引用的 issue 号,再拿 `go1.26.2` 对照得 0 次 vs 1 次)。

这六个形式共享同一物理基础:**前序事实变更(或运行期对象跨 Run 重建,或配置描述与代码演进的距离)后,快照不会自更新,须显式审计**。§1-§4「四空间内部维度」+ §5「时间维度」+ §6「空间维度」(见下)构成六维判据。

### 5.1 判断外部依赖现状时,判据是那份源码,不是关于它的陈述(2026-08-27,#180)

§5 表里「外部依赖现状过期」讲的是**文档里写的**外部依赖现状会过期(P4 设计稿写 wazero 用
`internal/engine/compiler` 而它已切 wazevo)。本节讲**同一件事的另一侧**:当你主动去核一次外部
依赖现状时,该拿什么当判据。

**核心断言**:发布说明、issue 状态标记、CL 的 merge 状态,全都是**关于**某个修复的二手陈述,而且
各自在不同时点、以不同粒度滞后 —— 主线合入不等于回移,回移 CL 合入不等于进了哪个 tag,发布说明
只挑值得写的条目写,一个内部包的竞态修复完全可以不出现在里面。唯一能直接回答「我手上这份依赖有
没有这个修复」的东西,是**我手上这份依赖的源码**。

**实例(#180,Go 1.27 升级)**:阻塞条件是「Go 1.27 正式发布,**且确认包含** golang/go#75804
修复」。第一个条件查 tag 就完了,第二个条件的判据取自 `$GOROOT/src/internal/fuzz/fuzz.go` ——
抑制检查从 `err == fuzzCtx.Err()` 变成
`err == ctx.Err() || err == fuzzCtx.Err() || isInterruptError(err)`,**表达式变了**,而且**紧邻
注释逐字引用 `go.dev/issue/75804`** 并描述了竞态窗口(ctx 的 deadline 到期后 `ctx.Err()` 已置位
而子 context `fuzzCtx` 尚未被 cancel)。顺带确认了一件事:上游这段注释描述的窗口与本仓
`scripts/go-fuzz.sh` 注释里当年从症状反推的假设一致。

**「存在」不等于「引入」——必须配一次旧版本的观察**。只在新版本里看到那段代码,逻辑上只支持
「存在」;要支持「这一版引入了它」,需要的是一对观察:X 在版本 N 里存在,**且** X 在 N-1 里不
存在。少了后一半,「一直都在」这个解释没被排除 —— 而它一旦成立,整条推理就反过来:那段代码
如果一直都在,它显然没能防住本仓遇到的假失败,「升上去就好了」也就不成立。#180 这一轮拉 upstream
同一文件的两个 tag 数字符串出现次数:`go1.26.2` **0** 次、`go1.27.0` **1** 次,这才排除掉。
对照项选 `go1.26.2` 不是随便选的 —— 它正是本仓升级前 `go.mod` 里的版本,于是这次对照回答的是
「相对我们原来在用的东西,这是不是新增的」,恰好是决策需要的那个问题。

**判据**:

- 凡「某修复是否已发布 / 是否在我用的这个版本里」类问题,去被安装的那份源码里找**那个修复本身**
  的痕迹,不要去找关于它的陈述。手法三层按成本递增:① grep issue 号(Go 这类项目惯例是修 bug
  时在注释里留链接,常常一步定位)② 读那段逻辑,看被修的表达式 / 分支有没有变 ③ 写一个能触发
  原症状的最小程序实测。前两层通常够用;第三层只在症状**可稳定触发**时划算,低频竞态类修复上它
  反而是三层里最弱的证据(一次没触发什么都不能说明,见 [[prove-the-path-under-test]]「什么时候
  可以撤掉一个兜底机制」)。
- 任何「X 在版本 N 里存在」的观察,都要配一次「X 在版本 N-1 里不存在」的观察,否则证明的是
  「存在」而不是「引入」。对照项优先选**自己原来在用的那个版本**;计数式对照(同一字符串在两个
  tag 里各出现几次)比读 diff 便宜,作为第一步足够。

反思实例 [[2026-08-28-go127-upgrade-verification]] 教训 1 与教训 2。

#### 5.1a 自己从参照实现**行为**归纳出的口径,和别人对源码的陈述一样需要回到源码验证(2026-09-03,#252)

§5.1 讲的是**别人**对源码的陈述(发布说明 / issue 状态 / CL merge 状态)不可靠。本条是它的镜像,而且更
难自查:**自己**从参照实现的若干次观察里归纳出的规则,写进代码之后读起来像一手事实——它由自己验证过、
配了测试、还全绿。

**核心断言**:从 N 个都满足的样本里读出一条规则,与那条规则**就是参照实现内部的算法**,是两件不同的事。
两者的差别不在当时是否全绿(近似与真规则在采样区间上都全绿),而在**近似有失真区间,而写下来的规则不
携带这个信息**。下一个读者(以及下一个 fuzz seed)拿到的是一条看起来无条件的规则。

**实例(#252)**:#248 从若干个索引跨行的用例里归纳出「GETTABLE 归到索引**运算符**所在行」,并把它写进
字段名(`expDesc.opLine`)、注释和测试。真规则是 `luaK_codeABC`/`luaK_codeABx` **不接收行号参数**、一律
用发射那一刻的 `fs->ls->lastline`,「运算符行」只是它在「索引写完就地被消费」时的近似。判别输入
`local v = A.x<nl><nl>+1` 完全没有括号、运算符在第 1 行而 luac 报第 3 行——这个反例在 #248 那一轮**同样
可以构造出来**,缺的不是信息而是那一问。代价是同一个缺陷在四个语法位置各出现了一次。

**判据**:从参照实现的若干次输出里归纳出一条口径时,先问「参照实现**内部**是怎么算这个量的,我的口径与
它是同一个式子,还是只在我采的样本上恰好相等」。能读到源码就去读(本例 `luaK_codeABC` 五行就给出了
答案,而 `internal/oracle/_lua515/src/` 里就有);读不到就构造「让两个候选模型给出不同答案」的输入去
区分。归纳出的口径若无法证明与参照实现同式,注释里要写明**它是近似、以及已知会失真的形状**,而不是只写
它在做什么。测试侧的对偶(用例必须能区分两个模型)见 [[prove-the-path-under-test]] §2.1a。反思
[[2026-09-03-issue252-discharge-line-is-lastline]] 教训 1。

## 6. 空间维度——跨 OS / shell / runtime 版本物理环境差异

前 §1-§4 是**码库内部 physics**(边界成本/段重定位/成本归类/根可达性),§5 是**时间维度的事实漂移**(前序快照失效)。**空间维度**是同一时刻、不同部署/开发环境之间的**物理差异**——同一份脚本/工具链/依赖,在 OS A / shell 版本 X / runtime W 下跑得通,换到 OS B / shell 版本 Y / runtime Z 下静默失败或行为不同。设计稿写「Linux/bash 4+」假设,跑到 macOS/bash 3.2 上**没有 panic、没有 error**,只是 `mapfile` not found / `${arr[@]}` 在 `set -u` 下 unbound exit / `declare -A` 报错——dev 环境与 CI runner 的「单平台 / 单维度」掩护一旦撤掉(矩阵 CI 扩平台、新 OS 接入),笛卡尔积上的 latent 问题一次性暴露。

**触发场景**:写 shell 脚本要跨 OS 跑(`.githooks/pre-commit`、`scripts/*.sh`)、CI 矩阵加 `ubuntu-24.04-arm` / `macos-latest` 维度、加 `actions/cache` 缓特殊文件类型(symlink / 嵌套 dir)、brew/apt 包政策更迭(homebrew 2024 后撤 `lua@5.1`)、cross-arch / cross-OS 真机 runner 首次接入。

### 6.1 典型空间维度差异(三类物理环境分类例)

| 类别 | 维度 | 差异示例 |
|---|---|---|
| **OS** | linux / darwin / windows | 默认 `/bin/bash` 版本(linux 4+/darwin 3.2/windows 不带)、`tar` 行为(symlink 解引用)、coreutils GNU vs BSD(`sed -i ''` darwin 需空串、`stat` 字段不同) |
| **Shell 版本** | bash 3.2 / 4+ / 5+ / zsh | 数组语法、关联数组、`mapfile`、`${var,,}` 大小写转换 |
| **Runtime / 工具链** | Go 1.22 / 1.23+(`min`/`max` 内建)、wazero compiler→wazevo、libc glibc/musl、Lua 5.1.5 / luajit / lua@5.4 | 内建函数集、JIT 后端、动态链接行为、homebrew 包政策(`brew install lua@5.1` macOS 2024 后已撤) |
| **CI runner** | ubuntu-latest / ubuntu-24.04-arm / macos-latest(=M1+) | runner image 默认 PATH、可用 brew 包、`actions/cache` 对 symlink 的 tar 语义 |

### 6.2 bash 3.2 vs 4+ 兼容性 cheatsheet(macOS 默认 `/bin/bash` 至今 3.2.57,GPLv3 政策长期约束)

| 形式 | bash 3.2 行为 | bash 4+ 行为 | 跨版本兼容写法 |
|---|---|---|---|
| **空数组展开 + `set -u`** | `${arr[@]}` 在 `arr` 为空时视作 unbound → 触发 `set -u` exit | `${arr[@]}` 空数组安全展开为零参数 | `${arr[@]+"${arr[@]}"}`(参数扩展默认值语法,空数组时整个被替换为空) |
| **`mapfile`(数组从命令读)** | 不支持(bash 4.0+ 内建) | `mapfile -t arr < <(cmd)` 一行从 stdin 装数组 | `while IFS= read -r line; do arr+=("$line"); done < <(cmd)` 显式循环 push |
| **`declare -A`(关联数组)** | 不支持(bash 4.0+ 引入) | `declare -A m; m[key]=val` | `pairs+=("$key"$'\t'"$val")` 把 key/val 用 `\t` 拼成元组数组,然后 `printf '%s\n' "${pairs[@]}" \| sort -u \| while IFS=$'\t' read -r key val; do ...` 分组循环 |

**实例(PR #28 三处问题)**:本仓库 `.githooks/pre-commit` + `scripts/go-fuzz.sh` 写 Linux 默认 bash 4+ 风格,接 macOS dev 环境 + macos-latest CI runner 时三处各自出错,同 commit `61dadde` 改三处跨版本兼容惯用法。**`mapfile` not found / `declare -A` 报错** 是显式失败易抓;**`${arr[@]}` + `set -u`** 是隐式失败——空数组场景未到时静默,触发时直接 exit,**隐含承诺式 bug**(与 §5 sentinel 注释承诺同源:都是「当前 X 为 Y 所以本路径 Z」家族,X=bash 版本 / shell 平台)。

### 6.3 actions/cache 对 symlink 的物理语义

`actions/cache` 底层用 `tar` 打包路径,**默认 `tar` 把 symlink 当 symlink 存(只存指向字符串),不递归 symlink 目标**——cache hit restore 后 symlink 还在,目标不在(目标在另一个未缓的路径) ⟹ symlink broken。

**实例(PR #28 paper cut #2)**:macOS lua5.1 源码编译装到 `/usr/local/lib/lua-5.1.5/lua` + 在 `/usr/local/bin/lua5.1` 创 symlink,缓 `/usr/local/bin/lua5.1` 单点 → restore 后 symlink 指向已不存在的实际二进制。**正确做法**:缓**编译产物源目录**(`lua-5.1.5/`,已 `make` 出 `src/lua`/`src/luac`),restore 后必跑 `make install` 重新装+创 symlink(~1s restore + ~0.1s install,比从头编译 ~10s 快 10 倍且 symlink 一定正确)。

**判据**:任何 cache 路径在 cache save 前 `ls -la` 看是否 symlink,是则切「缓源目录 + restore 后重 install」模式。这是 POSIX `tar` 默认语义不是 `actions/cache` bug,但效果上等价于 cache 只恢复了一半。

### 6.4 判据与 grep checklist

- **写 bash 脚本要在 macOS dev 环境 / macos-latest CI 跑前**:`grep -nE 'mapfile|declare -A|\$\{[a-zA-Z_]+\[@\]\}' scripts/ .githooks/` 是提交前默认动作;`${arr[@]}` 命中且脚本含 `set -u` 时,改 `${arr[@]+"${arr[@]}"}`;`mapfile` / `declare -A` 命中时按 §6.2 改兼容写法;
- **CI 矩阵加 `ubuntu-24.04-arm` / `macos-latest` 维度前**:列「新维度上有哪些与原维度不同的物理环境差异」清单——OS / shell 默认版本 / 包管理器 / runner image 默认 PATH,**逐项预审**;
- **加 `actions/cache` 路径前**:cache save 前 `ls -la` 看路径是否 symlink,是则切「缓源目录」模式;
- **接 cross-arch / cross-OS 真机 runner 首次接入时**:[[prove-the-path-under-test]] §5「CI runner 形式盲配套」与本节合用——既要证「这台 runner 真在跑真机 execute」(prove-the-path),也要审「这台 runner 物理环境与本机有什么差异」(本节)。

§6 与 §5 的对偶:**§5 时间维度**(前序事实变更使快照失效,纵向)+ **§6 空间维度**(并行部署环境物理差异,横向)= 「设计稿假设的物理前提在实际世界变化」家族双面;两者共享「快照/默认假设不会自验证,须显式审计」的元纪律。

## 7. 信心维度——引用外部权威套件、以及用来汇总它的那个指标(2026-08-29)

前六维讲设计稿关于**物理**的主张要重核。本节讲一类关于**证据强度**的主张:
「我们已经被某个外部权威套件验证过」。它的失效方式与前六维同源(一句写下来为真、
读起来比实际强的陈述),但被引用的对象不是本码库的物理,而是**别人的测试套跑了多少**。

### 7.1 引用外部权威套件当信心来源,必须同时给出覆盖率

**核心断言**:**「官方套件通过」这类说法必须带上覆盖率,否则它传达的信心远超它的证据。**
一个外部权威套件的价值恰恰在于它不是自己写的,所以引用它时读者会默认「全套跑过了」——
这个默认不需要任何人明说就会成立,而纠正它需要显式给数。

**实例(2026-08-29)**:本仓平时说「官方 Lua 测试套件通过」。实际是 `test/luasuite/testdata/`
里 **14 个文件**(上游 `lua5.1-tests` 有 24 个),按行号算 **1856 / 3434 = 54.0%**,
**只有 3 个文件从头跑到尾**(`pm` / `sort` / `vararg`),其余都在某一行 `stopAt` 截断,
`events.lua` 只跑 **3 行**(第 5 行就用 `setfenv`)。截断都有登记的豁免理由、都是刻意
不实现的功能,所以这里没有隐瞒;问题纯粹在**同一件事的两种说法给人的信心差得很远**。

**判据**:凡引用一个外部权威套件作为信心来源,同时给出三个数 ——
**跑了多少 / 总共多少 / 有多少被截断以及为什么**。只说「通过」就是在暗示全跑了。
反向动作:审计既有文档里这类说法时,去数一遍那个套件的登记表(本仓是
`test/luasuite/luasuite_test.go` 的 `stopAt` 与 `resumeAt`:前者是截断点，后者是截断点之后另行运行的行区间，
只数前者会把 closure.lua 第 178–407 行算成没在跑)。

### 7.2 按行号算出来的覆盖量不是执行证据,换成绝对量也修不好它

**核心断言**:**一个覆盖类指标要能回答「这些行做了什么」,不只是「这些行被送进了解释器」。**
按行号算的量(占比、已跑行数)只回答后者。这一条是 §7.1 的下一格:给了数之后,
还要问那个数量的是什么。

**实例(2026-08-29)**:给套件加了 4 个上游文件之后,按行号算的「已跑行数」从 1856 涨到 2187
(占比 54.0% → 51.4%,因为分母涨得更多)。第一版结论是「占比是错的度量,应该给绝对量与
缺口位置」——**方向对,但提出的替代品踩了同一个坑**:已跑行数与占比是同一个量的两种写法,
都按 `stopAt` 与文件行数算,都不携带执行信息。换一个执行侧的量去测(把 `assert` 换成自增
转发的版本,按 `stopAt` 截断后读实际执行次数),四个新文件合计执行了 **1 次** 断言 ——
`code.lua` 与 `checktable.lua` 开头就是 `if T == nil then ... return end`(`T` 是官方 testC
调试库,本仓不提供),`verybig.lua` 的断言全在一个模板字符串里、要等被切掉的 `dofile` 才执行,
`db.lua` 的断言从第 25 行起而 `stopAt` 是 24。两个按行号的写法都读不出这件事。

**判据**:覆盖类指标要选一个**执行侧的计数**(实际执行的断言次数、命中计数器、dispatch 计数、
覆盖率工具的实测行),它对「一行代码存在但那条路径没走到」是敏感的。
自查办法:**给这个指标构造一个「数字明显变好而实际什么都没多测」的输入** ——
构造得出来就说明它测的不是执行(本仓的构造现成:加一个开头就 `if T == nil then return end`
的文件,已跑行数立刻涨一整个文件)。与 [[prove-the-path-under-test]] §2 是同一条元纪律
在**度量侧**的形式:那边讲一个测试绿了不证明路径被走到,本节讲一个覆盖数字涨了不证明代码被执行。

反思实例 [[2026-08-29-conformance-coverage-and-tiered-oracle-diff]] 教训 1 与教训 4。

## 如何用

- **设计稿记号是语义约定,不是物理承诺**:`(call $x)`、`$base`、「成本=架构给定」都只声明「这里要什么语义」,从不声明本码库 physics(边界成本/段重定位/根可达性)。实现前逐条过 §1-§4。
- **快照不会自更新,事实变更须显式审计**(§5):设计稿/task 描述/stub 注释承诺/外部依赖现状在写下当时为真,前序事实变更后必须显式重核——尤其检查变为 true 的同一 commit、延后 ≥6 个月的 task 接续前、大文档发布前。
- **核外部依赖现状时判据是源码,不是关于它的陈述**(§5.1):发布说明 / issue 状态 / CL merge 状态各自以不同粒度滞后,只有被安装的那份源码能回答「我这份里有没有」;而且「在新版本里看到」只证明存在,要证明「这一版引入」必须配一次旧版本不存在的观察。
- **跨部署环境差异不会自己暴露,矩阵扩大范围前须预审**(§6):同一份脚本/工具链/依赖在不同 OS / shell 版本 / runtime / runner 之间静默失败。CI 矩阵扩平台、加 `actions/cache` 缓特殊文件、cross-arch 真机 runner 首次接入前,逐维度过 §6.1-§6.3。
- **解释器「能跑」≠ 加速层「能跑」**:二者刷新地址/管理生命周期的能力不同——解释器每访问经 `th.slot()` 现算,gibbous 的 `$base` 入口锁定中途无法自刷新。设计稿往往因解释器碰巧免疫而对危险盲视,加速层照搬就出错。先问「谁有能力刷新、在什么时机」。
- **引用外部权威套件时同时给覆盖率,并且检查那个覆盖率量的是什么**(§7):「官方套件通过」不带数就是在暗示全跑了;而按行号算的量(占比 / 已跑行数)不携带执行信息,要选一个执行侧的计数,自查靠构造一个「数字变好而什么都没多测」的输入。
- **逐条对照,而非整体信任**:边界成本预算(§1)、段重定位(§2)、成本归类(§3)、根可达性(§4)、时间维度(§5)、空间维度(§6)、信心维度(§7)是七个独立维度;一条主张可能同时踩多个。

## 关联

[[issue8-boundary-cost-round]](家族奠基:实现浪费 vs 架构成本 + 零拷贝根可达性)· [[p3-pw5-table-ic-round]](边界成本维度:`$helper` 须按 ~143ns 预算重判)· [[p3-pw6-crosslayer-call-round]](内存物理维度:`$base` 须按 arena 段重定位重核,§2 第一实例)· [[pr83-forprep-stackgrow-fallout-round]](§2 第二实例:P4 native `base` 悬垂,同物理事实跨子系统复现)· [[p3-pw7-pw4b-closure-tforloop-round]](§5 时间维度:难点过期)· [[vs0e-varargs-stack-underflow-round]](§5 时间维度:调研先于实现)· [[p4-doc-review-round]](§5 时间维度:外部依赖现状过期)· [[pr27-f3-3b-darwin-arm64-execute-roundup]](§5 时间维度:sentinel 注释承诺与检查状态解耦)· [[pr28-f3-3c-tri-platform-matrix-ci]](§6 空间维度:bash 3.2 vs 4+ / actions/cache symlink / homebrew 包政策)· [[2026-08-28-go127-upgrade-verification]](§5.1:上游发布说明 vs 工具链源码,以及「存在」vs「引入」的版本对照)· [[2026-08-19-nightly-step-timeouts-and-budget]](§3.1 优化建议先量成本分布 + §5 陈旧计数:「4 targets」实为 6 个,3.1 提优化建议前 auto-mode 只占 job 2% 时长却被建议压五轮)· `feedback_arena_view_aliasing`(arena=linear memory 段可重定位 / 偏移现算寻址,§2/§4 物理基础)· [[design-premises]](前提一边界成本论证 / 前提二四项税,§1/§3 成本根据)· `docs/design/p3-wasm-tier/02-translation.md` §3.4 · `04-trampoline.md` §2-§4
