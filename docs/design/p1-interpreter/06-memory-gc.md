# P1:arena 分配器 + mark-sweep GC + shadow stack

> 状态:**设计阶段,可实现深度**。本文把 [01-value-object-model](./01-value-object-model.md) 定下的
> arena 寻址、GCHeader 布局、6 类可回收对象,落实为**可据此实现**的分配器与回收器:
> 线性内存组织、bump+freelist 分配、string interning、stop-the-world mark-sweep 三色、
> shadow stack 根管理、safepoint、写屏障接口占位、finalizer、GC pacing。
> 上游不变式一律以 [01](./01-value-object-model.md) 为准(本文不重定义位布局)。
> 战略动因(自写 GC 是 NaN-boxing 的必付代价;safepoint 限分配点与层边界;根放 shadow stack)见
> `docs/design/roadmap.md` (§3) 与 [design-premises](../../../llmdoc/must/design-premises.md) 前提四。

对应 Go 包:`internal/arena`(线性内存 + 分配器)、`internal/gc`(mark-sweep、shadow stack、safepoint、写屏障接口)。
依赖 `internal/value`(GCRef / Value 编解码)与 `internal/object`(对象布局读写 helper)。

---

## 0. 本文在依赖图中的位置

[architecture](../architecture.md) §3 的底座是 `arena`(物理内存)+ `value`(值编码);`object` 在其上定义布局;
**`gc` 管理 arena 内对象生命周期**。本文是「值世界地基」的最后一块(构建顺序第 5 步,见 [architecture](../architecture.md) §5),
必须在写解释器主循环([05-interpreter-loop](./05-interpreter-loop.md))前自洽——否则解释器无处分配对象。

三条铁律(贯穿本文,源 [architecture](../architecture.md) §4 / `docs/design/roadmap.md` (§2)):

1. **GCRef 不是 Go 指针**——arena 内对象互引用是 48-bit 字节偏移,对 Go GC 是普通整数。这正是绕开「写屏障税」的具体手段:Go GC 看不到也不需要管 arena 内部对象图。
2. **代码不参与 mark-sweep**——`Proto`/指令流/host 函数住 Go 堆,经整数 ID 引用([01](./01-value-object-model.md) §1)。GC 只回收 arena 内的 6 类动态对象。
3. **GC 不改变可观察行为**——回收是透明的;但字符串 intern 哈希与表 rehash 影响 `pairs` 遍历序,这是**唯一**可被差分测试观察到的 GC 相关行为,§11 单列。

---

## 1. arena 线性内存的组织

### 1.1 双视图 backing(承 [01](./01-value-object-model.md) §2)

arena 是一段连续内存,同一底层 backing 经 `unsafe` 别名出两个视图:

```go
// internal/arena
type Arena struct {
    bytes []byte    // 字节视图:字符串内容、userdata payload、变长数据
    words []uint64  // 字视图:GCHeader、Value 字段(8 字节对齐);len(words)==len(bytes)/8

    bump   uint32   // bump 指针:下一个未分配字节的偏移(始终 8 对齐)
    cap    uint32   // 当前容量(字节);== len(bytes)
    // freelist / size-class 表见 §1.4
    // sweep 链表头、GC 统计见 §4 / §8
}
```

两视图的别名建立(实现注意):用一个 `[]uint64` 作为**真实 backing**(保证 8 字节对齐与 GC 友好的零值),
再用 `unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), len(words)*8)` 派生 `bytes`。
**不要**反过来从 `[]byte` 派生 `[]uint64`——`[]byte` 不保证 8 对齐起始地址,在某些平台读 `uint64` 会触发非对齐访问。
backing 本身是 Go 堆上的 `[]uint64`,但**其元素是纯整数**(NaN-boxed Value 与偏移),不含 Go 指针,故 Go GC 扫描这块 slice 时不追踪任何内部引用——这是 arena 对 Go GC「不可见对象图」的兑现。

> **backing 来源抽象为注入点**(承 [../p3-wasm-tier](../p3-wasm-tier/03-memory-model.md) §1 回填请求):backing 的分配统一由一个可替换函数完成: `newBacking(minBytes uint32) []uint64`——P1 实现为 `make`;P3 替换为「收养 wazero linear memory 的 buffer」适配器(使 arena 与 Wasm 两层共见同一块内存)。§3 的 grow 同经此注入点。**P1 实现期就按此预留接口**,避免 P3 在已经定型的分配器里大改。

### 1.2 偏移 0 的保留(null GCRef)

`GCRef == 0` 约定为 **null 引用**(等价 C 的 `NULL`),语义上「无对象」(如空表的 `nodeRef=0`、sweep 链尾 `gcnext=0`、
关闭态 upvalue 不指栈)。因此 **arena 起始 8 字节(words[0])永久保留不分配**:`bump` 初值 = 8。
这样任何真实对象的 GCRef ≥ 8,与 null 无歧义;同时 GCRef 低 3 bit 恒 0 的不变式([01](./01-value-object-model.md) §2)对 null(0)也成立。

> 注意区分:`GCRef==0`(无对象) ≠ `value.Nil`(`0xFFF8_..`,是一个 NaN-boxed 的 nil **值**)。
> 表槽里存的是 Value(可能是 `Nil`);对象布局里的「子对象引用字段」存的是裸 GCRef(可能是 0)。两者不在同一层。

### 1.3 8 字节对齐与对象尺寸

所有 GC 对象按 8 字节对齐分配(GCHeader 是 1 字,Value 字段是字,字符串/payload 末尾按字对齐填充)。
对象**总字节数**由 otype + 变长部分决定,统一向上取整到 8 的倍数。各类对象的字数计算(承 [01](./01-value-object-model.md) §5):

| otype | 固定头部(字) | 变长部分 | 总字数公式 |
|---|---|---|---|
| String | 2(header + hash/len) | 内容字节 + 1 NUL,按字对齐 | `2 + ceil((len+1)/8)` |
| Table | 6(header..lastfree) | array/node 另行分配(见下) | `6`(表头固定) |
| Table 的 array | 0 | `Value[asize]` | `asize` |
| Table 的 node | 0 | `Node[nsize]`,每 Node 3 字 | `3*nsize` |
| Closure(Lua) | 2(header + proto/nup) | `upvalRef[nupvals]` | `2 + nupvals` |
| Closure(Host) | 2 | `upval[nupvals]`(Value) | `2 + nupvals` |
| Upvalue | 3(header + 定位 + value) | — | `3` |
| Userdata | 4(header..env) | payload 字节,按字对齐 | `4 + ceil(payloadLen/8)` |
| Thread | 9(header..resumeFrom) | valueStack/callInfo 另行分配 | `9`(thread 头固定) |
| Thread 的 valueStack | 0 | `Value[stackCap]` | `stackCap` |
| Thread 的 callInfo | 0 | `CallInfo[ciCap]`,每帧 k 字(见 [05](./05-interpreter-loop.md)) | `k*ciCap` |

**关键:Table 与 Thread 是「头 + 多个独立子分配」的复合结构。** 表头(6 字)、array 段、node 段是**三次独立 Alloc**,
各自有 GCRef,但 array/node 段**没有自己的 GCHeader**——它们是表头的私有附属物,不进 sweep 链、不被独立标记。
mark 阶段标记表头时,顺带遍历 array/node 内的 Value(见 §5.2)。sweep 回收表头时,array/node 段一并回收(其字节归还 freelist)。
Thread 的 valueStack/callInfo 同理。这是「逻辑对象」与「物理分配块」不是一一对应的体现,实现 Alloc/Free 时要分清:

- **带 GCHeader 的「头对象」**(String/Table/Closure/Upvalue/Userdata/Thread):进 sweep 链,被三色标记。
- **无 GCHeader 的「附属块」**(array/node/valueStack/callInfo):由头对象持有,跟随头对象的生命周期,**不**独立入链。

> 为什么不给 array/node 也加头?省一字开销 + 避免 sweep 链过长 + 它们永远只被唯一头对象引用(无共享),
> 跟随回收最简单。Lua 5.1 `ltable.c` 亦如此(array/node 是 Table 的内部 `luaM_*` 分配,不是独立 GCObject)。

---

## 2. 分配器:bump 指针 + size-class freelist

### 2.1 设计:bump 为主,freelist 复用

分配走两级:

1. **freelist 命中**:若请求字数落在某 size-class 且该 class 的 freelist 非空,弹出复用(O(1))。
2. **bump 分配**:freelist 落空,从 `bump` 处线性切走 `words*8` 字节,`bump += words*8`。
3. **bump 越界**:`bump + need > cap`,**grow arena**(§3)再分配。是否收集与 arena 够不够无关，看分配记账是否越过阈值(§7.1、§8.3)。

```go
// internal/arena —— 核心分配入口
//
// otype: 写入 GCHeader 的 OBJType(见 01 §4),用于 sweep 时堆遍历识别。
// words: 对象总字数(含 GCHeader,已按 §1.3 算好并 8 对齐)。
// 返回新对象的 GCRef(字节偏移);保证 words[ref>>3]..words[ref>>3+words-1] 可写。
//
// 关键约定:分配路径是主要的 safepoint 候选点(其余见 §7.1)。调用方必须保证到达 safepoint 时所有
// 活跃 Value 都从根可达(在 Lua 栈上,或已 push 进 shadow stack)。
func (a *Arena) Alloc(otype value.OBJType, words uint32) value.GCRef {
    need := words * 8
    sc := sizeClass(words)
    if ref := a.freelistPop(sc); ref != 0 {
        a.initHeader(ref, otype)        // 写 GCHeader:otype + 当前白 + 清 gcnext
        a.linkSweep(ref)                // 挂入 sweep 链
        return ref
    }
    if a.bump+need > a.cap {
        a.gc.maybeCollect(need)         // 触发 GC(STW);见 §7
        if a.bump+need > a.cap {        // GC 后仍不足
            a.grow(a.bump + need)       // realloc;偏移不失效,见 §3
        }
    }
    ref := value.GCRef(a.bump)
    a.bump += need
    a.initHeader(ref, otype)
    a.linkSweep(ref)
    return ref
}
```

> 上面是设计阶段的示意。实际实现里 `Arena.AllocBytes` 只做 freelist / bump / grow,不收集(`internal/arena/arena.go`);
> 对象头和 sweep 链由 `object.Alloc*` 与 `Collector.LinkSweep` 写入，分配量由 `Collector.AllocCharge` 记账，收集在
> §7.1 的检查点按阈值发生。`AllocCharge` 从不收集：多数分配助手先挂 sweep 链、再记账，之后才接根，在记账处收集会回收正在构造的对象。

`initHeader` 把新对象 color 置为**当前分配白**(allocator white,§4.3),并清 `gcnext`;`linkSweep` 把对象挂到 sweep 全链头部
(`obj.gcnext = sweepHead; sweepHead = ref; obj.hasGCNext=1`)。新生对象天然是白色(未标记),若本轮 GC 已过 mark 阶段(STW 下不会发生,见 §7),需特别处理——STW 模型里 mark 与 mutator 不交错,无此问题。

#### 2.1.1 `AllocX` + `LinkSweep` + `AllocCharge` 是一组必须一起做完的动作(#205,2026-07-29)

`internal/crescent/alloc.go` 里的每个分配器都把三件事绑在一起:`object.AllocX`(拿内存 + 写头)、
`st.gc.LinkSweep`(挂 sweep 链)、`st.gc.AllocCharge`(记账给 pacing,§8.3)。`allocLuaClosure` /
`allocOpenUpvalue` / `allocTable` 三个都是这个形状——**同类分配器里出现三次的动作是约定,不是那几个函数
各自的选择**;给一个新对象类型加分配路径时照抄这三步,并把新入口做成唯一入口。

**漏掉 `LinkSweep` 的症状离原因很远**,这是 #205 的实测教训:io 三个标准流做成 file-handle userdata 时,
原型直接调 `object.AllocUserdata`,于是对象 header 里既没有颜色也没有 sweep 链——**收集器根本看不见这个
对象**。症状是创建句柄之后一次 `collectgarbage("collect")` 以 **arena 索引越界 panic**:panic 出现在 GC
里而错误在分配处,而且那些句柄此时仍然从 `io` 表可达,所以第一眼像是收集器把可达对象清扫了(`mark.go`
一直会把 `OBJ_USERDATA` 追到它的 meta 与 env ref,问题在构造侧)。这也意味着「功能全对」与「会破坏
arena」可以同时成立:那个原型的 `:write`/`:close`/`getmetatable` 全对,一次收集就崩溃,上一轮为此整段撤回。

现在 userdata 的分配走 `State.NewUserdata`([10](./10-stdlib.md) §10.2.1),回归在
`io_handles_test.go::TestIOHandles_SurviveGC`(反复收集 + 一万个表的分配压力下句柄仍在)。判据见
`llmdoc/guides/design-claims-vs-codebase-physics.md` §4.1。

### 2.2 size-class 划分

回收频繁的小对象(String、Node 组、小 Table 头、Upvalue)用 size-class freelist 复用,减少 bump 区碎片。
size-class 按**字数**分桶(不是字节;字数已 8 对齐天然粒度):

```
sizeClass(words):
  words ∈ [1..8]     → class = words-1        (1..8 字,逐字一桶,共 8 桶)
  words ∈ [9..16]    → class = 8 + (words-9)/2 (步长 2 字)
  words ∈ [17..32]   → class = 12 + (words-17)/4
  words ∈ [33..64]   → class = 16 + (words-33)/8
  words > 64         → LARGE(不进 freelist,见 §2.4)
```

每个 size-class 维护一个 freelist 头(arena 内的侵入式单链:回收的对象 word0 复用为「下一个空闲块的 GCRef」)。
**freelist 复用 word0 作 next 指针**——回收对象已死,其 GCHeader 内容不再有意义,可被覆盖为 freelist 链指针;
`freelistPop` 弹出时再由 `initHeader` 重写 word0 为新 GCHeader。非满桶的 size-class 把请求向上取整到桶的代表字数
(略微浪费,但保证同桶对象尺寸兼容复用)——故 freelist 复用要求**桶内尺寸统一**,实现时按桶代表字数分配。

> 小对象桶不合并相邻空闲块，也不跨 class 切分:同一桶里的块大小一样，复用不会留碎片。会合并的只有 LARGE 块(§2.4)。

### 2.3 freelist 与 bump 的协同

一个 size-class 的内存来源有二:sweep 回填的死对象、bump 区从未分配过的空间。分配优先 freelist(复用,热缓存友好),
落空才 bump。**sweep 后** freelist 被各 size-class 的死对象填满,后续分配大量命中 freelist,bump 增长放缓——
这是「回收后复用」的兑现:稳态下 arena 不必无限 grow,死对象空间被 freelist 循环利用。

### 2.4 大对象(LARGE)

字数 > 64(512 字节)的对象(大字符串、大 table 的 array/node 段、大 userdata payload、协程值栈与 CallInfo 段)
**不进 size-class 定长桶**,走 LARGE freelist(`internal/arena/freelist.go`):

- **分桶 + 首次适配**:按字数分进 24 个 2 的幂桶(桶 i 装 `(2^(6+i), 2^(7+i)]` 字),分配从所需字数对应的桶开始逐桶往上找，
  桶内首次适配。取到的块比请求大时切开：余量超过 64 字就作为新的 LARGE 块放回;不超过 64 字就向下取整放进小对象桶。
- **合并相邻空闲块**(#296):空闲 LARGE 块在桶里是双向链(word0 = next,word1 = 字数,word2 = prev),另外在 Go 侧按
  起始偏移和结束偏移各建一张索引。归还 LARGE 块时，先查有没有正好在它前面结束、或正好在它后面开始的空闲 LARGE 块，
  有就从各自的桶里摘下来合成一块。已分配的块不带边界标记，所以只合并 LARGE 与 LARGE,小对象块不参与。
- **顶部块退回 bump**:合并后的块如果正好结束在 bump,就不放回 freelist,而是把 bump 退到它的起点(dlmalloc 的 top
  chunk 做法)。bump 之上的内存分配时不再清零，所以退回前把这段清零。这样 bump 跟着最高的存活块走，不再只增不减。

不合并之前，大块尺寸随时间略微增长的负载(循环里反复拼接变长的字符串、协程值栈逐次翻倍)每次都找不到够大的空闲块，
全部从 bump 新切，arena 容量只增不减(#296 的探针里存活数据约 160 KB,arena 涨到几百 MB)。

> 决策记录:P1 不做 compaction(对象搬迁需重写所有指向它的 GCRef,等于实现「栈移动税」的 arena 版,P1 不付)。
> 偏移寻址使 compaction **未来可行**(搬迁后批量重写偏移,无需 Go 指针修正),留给 P3+ 增量 GC 评估。见 §12 缺口。
> 合并与 bump 回退不搬迁对象，只改空闲块的记账，所以不受这条限制。

---

## 3. arena 扩容(grow):偏移寻址的额外红利

bump 越界时整体扩容(实际实现里 grow 前不收集，见 §2.1 示意下的说明):

```go
func (a *Arena) grow(minBytes uint32) {
    newCap := a.cap * 2
    for newCap < minBytes { newCap *= 2 }   // 翻倍直到够用
    newWords := make([]uint64, newCap/8)
    copy(newWords, a.words)                   // 复制既有内容
    a.words = newWords
    a.bytes = unsafe.Slice((*byte)(unsafe.Pointer(&newWords[0])), len(newWords)*8)
    a.cap = newCap
    // freelist 头、sweep 链头、bump 全是「偏移」,无需修正!
}
```

**这是选偏移寻址(而非 Go 指针)的额外好处,点明:** grow 是 `make + copy` 的 realloc,新 backing 在 Go 堆的**新地址**。
若 arena 内对象用 **Go 指针**互引用,realloc 后全部指针失效,必须遍历整个对象图重写——这正是「栈移动税」的内存版灾难。
但望舒用 **48-bit 字节偏移**:对象 A 引用对象 B 存的是「B 距 arena 起点的字节数」,与 backing 的绝对地址无关。
realloc 后偏移语义不变(`words[ref>>3]` 自动指向新 backing 的同一逻辑位置),**所有 GCRef、freelist 链、sweep 链、bump 指针一字不改**。
这把「整体扩容」从 O(对象数) 的指针修正降为 O(字节数) 的一次 memcpy,且无正确性风险。

> 呼应 [01](./01-value-object-model.md) §2「GCRef 不是 Go 指针……这正是绕开写屏障税的物理手段」——
> 偏移寻址的设计初衷是规避写屏障税,grow 免修正是顺带得到的第二个好处。

扩容策略:**翻倍**(`cap *= 2`),摊还 O(1)。初始容量可配(默认如 64 KiB);上限受 GCRef 48-bit 与 `bump uint32`(本设计 4 GiB)约束——
单 arena 最大 4 GiB(`bump`/`cap` 用 uint32)。超 4 GiB 需求(罕见)留待把 bump/cap 升 uint64 + GCRef 用满 48-bit(256 TiB),P1 不做。
实现里 `Options.MaxArenaBytes` 不设时的上限是 2 GiB（`arena.MaxBytes`），留一半余量防 uint32 计算溢出。
底层数组按 8 字节的字分配，所以上限不是 8 的倍数时向下取到 8 的倍数，初始容量向上取到 8 的倍数、但不超过取整之后的上限（`arena.Options.Sizes`，`arena.New` 和 P3 构建建线性内存之前都用它）；初始容量大于给定的上限、或者上限不足 8 字节时 panic。容量字段和底层数组在同一步里一起换（`setBacking`），换不成时两者都不变。

**缩容(`Arena.Compact`,#11 / #296)**:每次收集结束时，收集器按 GC 水位算出下次收集前堆预计要用到的大小
`target = (live + live × GCPAUSE / 100) × 1.25`(live 是本轮清扫后的存活字节,GCPAUSE 默认 200,即 3.75 × live),
传给 `Compact`。脚本把比例设成负数时不再自动回收([10](./10-stdlib.md) §4.6),这里按最大值算,不缩;括号里的和以 4 GiB 为上限。新容量取 `max(target, bump, 64 KiB)`;只有当前容量超过它的两倍时才换成这个大小的新 slab,拷贝 `[0, bump)`。
比例挂在 GC 水位上，而不是挂在 bump 上：只缩到 bump 时，下一轮分配一涨就要翻倍扩容，扩容和缩容每轮各拷一次整块
slab(#296 里 frag 探针每轮都这样来回);两倍的余量与翻倍扩容对应，稳态下容量不会来回变。P3 构建收养 wazero 线性内存，
无法缩小,`Compact` 什么都不做，这时控制内存靠 §2.4 的合并和 bump 回退。

---

## 4. GCHeader 与三色 / 双白机制(承 [01](./01-value-object-model.md) §4)

### 4.1 GCHeader 位布局回顾(不重定义,仅引用)

[01](./01-value-object-model.md) §4 已定 word0:
`[7:0] otype | [9:8] color | [10] fixed | [11] hasGCNext | [15:12] flags | [63:16] gcnext(48-bit 偏移)`。
本文据此实现标记与清扫。访问 helper(`internal/gc` 或 `internal/object`):

```go
func headerOf(a *Arena, ref value.GCRef) uint64        { return a.words[ref>>3] }
func setHeader(a *Arena, ref value.GCRef, h uint64)    { a.words[ref>>3] = h }
func colorOf(h uint64) uint8                            { return uint8(h>>8) & 0x3 }
func setColor(h uint64, c uint8) uint64                 { return h&^(0x3<<8) | uint64(c)<<8 }
func isFixed(h uint64) bool                             { return h&(1<<10) != 0 }
func gcnextOf(h uint64) value.GCRef                     { return value.GCRef(h >> 16) }
```

### 4.2 三色定义([01](./01-value-object-model.md) §4 的 color 编码)

color 2 bit,4 值:`0=white0, 1=white1, 2=gray, 3=black`。三色不变式标准语义:

- **白(white0/white1)**:未被本轮标记触达;mark 结束仍为白 ⇒ 不可达 ⇒ sweep 回收。
- **灰(gray)**:已触达但其子引用尚未全部扫描(在 mark 工作集 / gray stack 中)。
- **黑(black)**:已触达且子引用已全部扫描(存活,本轮不再处理)。

### 4.3 双白(white0/white1)为什么需要——为未来增量 GC 预留

P1 是 stop-the-world(§6),**理论上单白就够**(一轮 mark-sweep 内,白=死、非白=活)。但 [01](./01-value-object-model.md) §4 预留了双白,本文沿用,理由是**演进友好**(`docs/design/roadmap.md` (§4) 倍率演进):

未来增量 / 分代 GC 中,mark 与 mutator **交错**运行。设想单白:一轮 GC 进行中,mutator 新分配的对象若标白,
会被本轮 sweep 误回收(它根本没机会被标记)。**双白机制**解决之:

- 维护一个全局 `currentWhite ∈ {white0, white1}`,每轮 GC 结束时**翻转**(white0↔white1)。
- **本轮的「死白」= 上一轮的 currentWhite**(即翻转前的白,称 *otherWhite*);**新生对象标当前白(currentWhite)**。
- sweep 只回收 *otherWhite* 颜色的对象;当前白对象(本轮新生的、或上轮存活翻色的)被跳过、留到下轮。
- 这样 mutator 在 mark 进行中新分配的对象(标 currentWhite)**不会被本轮 sweep 误杀**——它颜色不等于死白。

P1 STW 下无交错,但仍实现翻转逻辑:每轮 GC 后 `currentWhite ^= 1`。这让 P1 的 sweep 代码与未来增量 sweep **同构**,
切换到增量时只需补写屏障(§9)与 mark 增量化,sweep 逻辑不动。代码层面:

```go
// internal/gc
type Collector struct {
    arena        *Arena
    currentWhite uint8   // 0 或 1;新分配对象的白色
    grayStack    []value.GCRef  // mark 工作集(P1 用显式栈,见 §5)
    // 根、shadow stack、finalize 队列、pacing 见后续节
}

func (c *Collector) allocWhite() uint8  { return c.currentWhite }            // initHeader 用
func (c *Collector) deadWhite() uint8   { return c.currentWhite ^ 1 }        // sweep 回收此色
func (c *Collector) flipWhite()         { c.currentWhite ^= 1 }              // 每轮 GC 末
func isDead(c *Collector, h uint64) bool { return colorOf(h) == c.deadWhite() } // 仅未标记的旧白
```

> **fixed 位**([01](./01-value-object-model.md) §4 bit10):标 `fixed` 的对象**永不回收**,sweep 把它留在链上,颜色照常换成当前白色。
> 用于被 Proto 常量永久引用的字符串(可选优化:与其每轮当根扫,不如 intern 时标 fixed,sweep 不释放它)。
> P1 是否启用 fixed 见 §5.1 决策。

---

## 5. mark 阶段:从根三色标记

### 5.1 根集合的完整枚举(本文定稿,05/12 引用)

GC 根 = **不经其它对象就能被程序直接触达的 arena 对象**。漏掉任一类 ⇒ 误回收存活对象(灾难)。完整枚举:

| # | 根来源 | 持有处 | 标记什么 | 备注 |
|---|---|---|---|---|
| R1 | **全局表**(globals / `_ENV`) | `State.globals GCRef` | 该 Table | Lua 5.1 全局环境;经 registry 或 State 字段持有 |
| R2 | **registry 表** | `State.registry GCRef` | 该 Table | C/host 侧存放引用的特殊表(`LUA_REGISTRYINDEX`);本身是强根 |
| R3 | **主线程**(main thread) | `State.mainThread GCRef` | 该 Thread(连带其栈/CallInfo,见 §5.2) | 主协程 |
| R4 | **所有活跃 thread** | 由 R3 经 resume 链 / 被引用可达,**或** 显式 running-thread 寄存器 | 各 Thread | 当前 running thread 必须当根(见下) |
| R5 | **当前 running thread 的值栈与 CallInfo** | running Thread 的 valueStackRef / callInfoRef | 栈上 `[0,top)` 的所有 Value + 各 CallInfo 引用的 closure/Value | **解释器执行现场**;§5.2 详述 |
| R6 | **Program 字符串常量在该 State 的 intern 表** | `State.programStringRefs[*Proto]` —— 每张表是该 Program 中所有字符串字面量在本 State arena intern 后的 GCRef(承 [01](./01-value-object-model.md) §5.7 字符串惰性 intern 决策) | 各字符串常量的 String GCRef | M8 起 `Proto.Consts` 不直接持字符串 GCRef(那样跨 State 无法共享 Program);本表是 State 私有的字符串解析缓存,字符串字面量的 GC 根在此 |
| R7 | **shadow stack** | `Collector.shadowStack`(host fn 执行期临时持有的 arena 引用) | 各登记的 GCRef / Value | §6 详述;host 在 Go 栈上持有的引用,GC 看不见,靠此登记 |
| R8 | **临时根 / 构造中的对象** | 解释器在多步构造(如 CONCAT 中间串、表构造中途)持有的尚未挂入任何对象的引用 | 这些临时 GCRef | 见 §7 safepoint 一致性;多数情况落在 R5(已在栈上)或 R7 |
| R9 | **per-type 元表槽** | `State.typeMetatables[9]`([07](./07-metatables-metamethods.md) §1.2:string 公共元表、debug.setmetatable 设的各类型元表) | 各槽指向的 metatable Table(非 0 槽) | 承 07 回填请求:不当根则 string 元表(挂着 string 库)会被误回收 |

> **实现现状(#292 一轮订正)**:R3 在实现里不是常驻根。主线程是 Go 侧的 `*thread`(`State.mainTh`),根集合
> (`internal/crescent/state.go::visitExtraValues` / `visitExtraRefs`)只扫 `runningThread` 和 resume 链(`threadChain`)。
> 所以主线程的栈和开放 upvalue 只在 Run / Call 进行中(它是 `runningThread`)或在 resume 链上时被扫;两次 Run 之间
> 不是根，`callOnStack` 返回的切片只在下次进入 VM 或宿主触发收集(`Collect()`,或越过阈值的 `MaybeCollectNow()`)之前有效，出错返回前要先关闭 upvalue
> ([05](./05-interpreter-loop.md) §9.3)。协程的 R4 见 [08](./08-coroutines.md) §6.1。
>
> R2 在实现里没有对应的表。官方靠注册表保着的东西里，库表是登记成根的一种（`luaL_register` 把每张库表存进注册表的 `_LOADED`，全局表不再引用它时它还在）：
> 标准库的每张库表登记在 `State.libTables` 里（`KeepLibTable`），由 `visitExtraRefs` 当根扫，所以把全局表设成弱值表、或者把 `math` 这样的全局名字赋成 nil 之后，库表都不会被回收。
> 宿主用 `RegisterModule` 注册的模块表不在其列：宿主没有在注册之后调用 `MarkGlobalsBaseline` 时，它只有全局表这一份引用，全局表是弱值表时，下一轮回收之后这个名字是 nil
> （官方的宿主用 `luaL_register` 注册的模块表存在 `_LOADED` 里，回收之后还在）；注册之后取过基线的，基线记下的值是回收的根，模块表和 `Register` 注册的函数都还在。
> `Program.Call` 挂在全局名 `arena` 下的表同样只有全局名这一份引用（[#428](https://github.com/Liam0205/wangshu/issues/428)）。
> 官方的注册表里还有文件句柄的元表，望舒的这张元表只经句柄可达，脚本把三个句柄都从 `io` 表里拿掉之后看得出差别（[#426](https://github.com/Liam0205/wangshu/issues/426)）。

**为什么 R5「值栈/CallInfo 本身在 arena 且被 GC 直接当根扫描」而 R7 shadow stack 另设——澄清(任务点名):**

- Thread 的 valueStack/callInfo **物理上住 arena**([01](./01-value-object-model.md) §5.6)。解释器执行 Lua 代码时,
  所有活跃寄存器值 = `valueStack[base..top)` 的槽,**它们已经在 arena 里**。GC 标记 Thread(R3/R4)时,
  顺着 valueStackRef 遍历栈槽(§5.2),自然覆盖所有活跃寄存器——**无需 shadow stack**。
  这是「Lua 栈即根」:解释器的工作集天然在被扫描的 arena 栈里。
  扫描范围是 `[0, top)`,top 之上清成 nil(`internal/crescent/state.go::visitThreadValues`,对齐 `lgc.c`
  `traversestack`)。Lua 帧执行时 top 是帧逻辑顶;host 函数运行时 top 降到它最后一个参数之后,和 5.1 的
  C 函数一样,所以调用方寄存器里位于调用之上的旧值不算根(#285,[05](./05-interpreter-loop.md) §7.6)。
- **shadow stack(R7)只为一种情况存在**:**host function(Go 写的 stdlib / 宿主回调)执行期间**,
  host 代码可能把某个 arena 对象的 GCRef 暂存在 **Go 局部变量**(Go 栈上)。此时若该对象不在任何 Lua 栈槽 / 表 / 全局里,
  它对 GC **不可达**(GC 不扫 Go 栈里的 arena 引用——GCRef 是整数,Go 精确栈扫描只认 Go 指针,看不出这是 arena 引用)。
  若此刻触发 GC,该对象会被误回收,host 代码随后用悬垂 GCRef 访问到已回收/已复用的内存 ⇒ 崩溃或脏读。
  **shadow stack 让 host 代码显式登记「我正持有这个 arena 引用」**,把它纳入根集合,防误杀。详见 §6。

> 一句话区分:**Lua 代码的活跃值靠「栈在 arena」被自动当根;host(Go)代码的活跃值靠「显式 push 进 shadow stack」当根。**
> 这是 `docs/design/roadmap.md` (§3)「根放 shadow stack」的精确含义——shadow stack 补的是 GC 精确栈扫描**看不见 arena 引用**的盲区
> (四项税的「GC 精确栈扫描」税在我们这儿的具体形式:Go 能精确扫 Go 栈,但 arena 引用是整数,Go 扫不出,VM 自己补)。

**fixed 串决策(R6 的优化):** R6 要求每轮 GC 都遍历每个 State 的 `programStringRefs` 标记字符串常量。两种实现:

- **(A)纯根扫描**:每轮 mark 时遍历 `state.programStringRefs`,标记每个 GCRef。简单,但 Program 多时每轮 O(字符串总数)。
- **(B)intern 时标 fixed**:字符串首次为某 Program 常量 intern 时,在其 GCHeader 标 `fixed`(§4.4),sweep 永久跳过,**无需每轮根扫**。
  代价:Proto 卸载(P1 无此操作,Proto 与 State 同生命周期)时这些串不随之回收——P1 可接受(Proto 不卸载)。

**P1 定稿:走 (A) 纯根扫描**(简单、与「Proto 不卸载」假设解耦、未来支持 Proto 卸载时无需改 sweep)。`fixed` 位**P1 保留但不使用**
(留给 §10 评估:若 Program 字符串常量很多导致根扫描成 mark 热点,再切 (B))。这与 [01](./01-value-object-model.md) §4「Proto 引用的常量串可标 fixed」是**可选**优化的措辞一致(「可标」非「必标」)。

### 5.2 各对象类型要扫的 GCRef 字段(本文定稿,逐类给出)

mark 的核心是「从一个对象出发,找出它引用的所有子 arena 对象,把它们标灰」。下表对 [01](./01-value-object-model.md) §5 的每类对象,
列出**要遍历的子引用字段**(只列指向 arena 对象的 GCRef / 含 GCRef 的 Value;整数 ID / 标量字段不扫):

| otype | 要扫的字段(承 [01](./01-value-object-model.md) §5 布局) | 说明 |
|---|---|---|
| **String** | **无** | 字符串是叶子,内容是字节,不引用任何对象。标黑即止 |
| **Table** | ① array 段 `Value[asize]` 每槽(若 `IsCollectable`)② node 段每 Node 的 `key`、`val`(若 `IsCollectable`);已删除的节点(val 为 Nil,[01](./01-value-object-model.md) §5.2)只标记赋 nil 留下的字符串键,其他可回收的键、回收器清掉的条目的键都不标记;有不标记的可回收键时把强表登记进 deadKeyList(§8.4)③ `metaRef`(若非 0)。**弱表例外**:先读元表的 `__mode`(`Collector.markMetatable`),弱侧不标记并登记 weakList(§8.4,承 07 §13) | array/node 是附属块(§1.3),由表头顺带遍历;遍历 node 全部 `nsize` 槽(含空槽,空槽 key/val 为 Nil 不可回收,跳过) |
| **Closure(Lua)** | `upvalRef[nupvals]` 每个(指向 Upvalue 对象) | flags bit0=0;protoID 是整数 ID,**不扫** |
| **Closure(Host)** | `upval[nupvals]` 每个(是 Value,若 `IsCollectable`) | flags bit0=1;hostFnID 是整数 ID,**不扫**;host upvalue 是直接 Value 非 Upvalue 对象 |
| **Upvalue** | ① `value`(word2,关闭态存值;若 `IsCollectable`)② 开放态:标记所属线程栈槽 `thread.stack[idx]` 里的值(经 `Roots.OpenUpvalue`;槽在所属线程 top 之上时不标记) | 所属线程可能是没有引用的挂起协程，它的栈不会被扫，而共享这个 upvalue 的闭包还活着，所以在 upvalue 处标记(同 `lgc.c` `reallymarkobject`,#291);该协程回收前先关闭这些 upvalue,见 [08](./08-coroutines.md) §6.1 |
| **Userdata** | ① `metaRef`(若非 0)② `envRef`(若非 0) | payload 是不透明字节,**不扫**(宿主若在 payload 藏 GCRef,须自行经句柄表,不走 GC) |
| **Thread** | ① 值栈 `valueStack[0..top)` 每槽(若 `IsCollectable`)② CallInfo 数组 `[0..ciTop)` 每帧引用的 closure GCRef + 帧内保存的 Value ③ openUpvalRef 链(每个开放 Upvalue 对象)④ `resumeFrom`/caller thread ref(若非 0) | **最复杂**;栈只扫 `[0,top)`(top 之上是垃圾槽,不扫);CallInfo 帧结构见 [05](./05-interpreter-loop.md),含被调 closure 引用。协程的 Thread 对象只有头，栈在 runtime 的段里，由 `Roots.ScanThread` 扫;没被标记的协程在清扫前由 `Roots.ReleaseThreads` 关闭 upvalue、归还栈段([08](./08-coroutines.md) §6.1) |

**遍历原则:**
- 只对 `value.IsCollectable(v)`(tag ∈ `[0xFFFB,0xFFFF]`,[01](./01-value-object-model.md) §3.3)的 Value 取其 GCRef 并标灰;
  number / nil / bool / lightuserdata **不是对象,跳过**(`isCollectable` 区间判定是 mark 的快速过滤,[01](./01-value-object-model.md) §7 不变式 6)。
- 子引用字段是裸 GCRef(如 metaRef)时,`!=0` 即标灰(0 是 null)。
- **String 是唯一的叶子类型**(无出边),标黑后无需入 gray stack 再处理——可优化为标记即黑(见 §5.3)。

### 5.3 mark 的工作算法(STW 下的简化三色)

P1 STW 用**显式 gray stack**(`Collector.grayStack []GCRef`)做迭代式标记(非递归,避免深对象图爆 Go 栈):

```
mark():
  grayStack 清空
  // 1. 标记所有根为灰(入 gray stack)
  for each root r in {R1..R9}:        // §5.1 枚举
      markValue(r)                     // 若可回收且当前是死白,置灰入栈
  // 2. 处理 gray stack 至空
  for len(grayStack) > 0:
      ref := grayStack.pop()
      h := headerOf(ref)
      setColor(h, BLACK); setHeader(ref, h)   // 出栈即黑
      scanObject(ref)                  // 按 §5.2 表遍历子引用,对每个子 markValue

markValue(v Value or GCRef):
  if 不可回收: return                  // number/nil/bool/light 或 null GCRef(0)
  ref := GCRefOf(v)
  h := headerOf(ref)
  if isFixed(h): return                // fixed 对象不参与(若启用)
  if colorOf(h) != deadWhite(): return // 已灰/黑/或当前白(已处理或新生),跳过
  setColor(h, GRAY); setHeader(ref, h)
  grayStack.push(ref)

scanObject(ref):
  按 otype 查 §5.2 表,对每个子引用字段调 markValue
  // String 无子引用,scanObject 是 no-op(可在入栈前直接标黑跳过,省一次入栈)
```

**标记起点的「死白」判定**:`markValue` 只对 `colorOf == deadWhite()`(§4.3,= 上轮 currentWhite,即本轮回收色)的对象置灰。
当前白(currentWhite,本轮新生对象的色)被视为「已知存活」直接跳过——STW 下 mark 前无新生对象,此分支不触发,但保持与增量同构。
mark 结束:存活对象全黑,死对象全保持 deadWhite,gray stack 空。

> **gray stack 溢出**:对象图极深(如长链表)时 gray stack 可能很大。P1 用 Go slice 自动扩容,可接受;
> 极端内存压力下(标记自身要分配 gray stack)是隐患,见 §12 缺口(未来可用「对象内 gray 链」复用 gcnext 位避免额外分配,Lua 5.1 即如此)。

---

## 6. shadow stack:GC 根管理(任务点名定稿)

### 6.1 形式定稿:Lua 栈即根 + host 显式 handle

承 §5.1 的澄清,shadow stack 的**最终形式**定为**二元**:

1. **Lua 执行现场不用 shadow stack**——解释器跑 Lua 字节码时,活跃值在 arena 内的 thread 值栈(R5),GC 顺着 Thread 根扫到,
   **零登记开销**。这是性能关键路径,绝不能让每条产生对象的指令都去 push/pop shadow stack(那会让 NaN-boxing 的零分配优势打折)。
2. **host function 执行期用显式 push/pop handle**——host(Go)代码在 Go 栈持有 arena 引用的窗口期,显式登记到 shadow stack。

为什么不统一用「显式 handle」(像某些 C 扩展的 `lua_pushvalue` 风格全程登记)?因为 Lua 解释器的活跃值**已经在被扫描的栈里**,
再登记是冗余 + 拖慢热路径。为什么不统一用「栈即根」(让 host 也把临时值塞进 Lua 栈)?host 代码是任意 Go 逻辑,
不总有现成 Lua 栈槽可塞(且塞了要管理 top,易错);显式 handle 更贴合 Go 代码的 `defer pop` 习惯。**二元形式是性能与易用性之间最好的划分。**

### 6.2 shadow stack 数据结构与接口

```go
// internal/gc —— shadow stack:host 执行期临时根
//
// 仅在 host function / 宿主回调执行期间有非空内容;Lua 解释器循环内通常为空。
// 元素是 Value(含其 tag),mark 时对每个元素 markValue。
type ShadowStack struct {
    refs []value.Value
}

// Push 登记一个临时持有的 arena 引用为根,返回 handle(其实是栈深度,用于校验配对)。
// host 代码模式:ref := arena.NewString(...); h := ss.Push(ref); defer ss.Pop(h); ...用 ref...
func (s *ShadowStack) Push(v value.Value) int { s.refs = append(s.refs, v); return len(s.refs) }

// Pop 弹出到指定深度(配对校验:popTo 必须等于 Push 返回的 handle,防漏配对)。
func (s *ShadowStack) Pop(handle int) { s.refs = s.refs[:handle-1] }

// 供 mark 阶段遍历(§5.3 R7)。
func (s *ShadowStack) forEachRoot(fn func(value.Value)) {
    for _, v := range s.refs { fn(v) }
}
```

### 6.3 host function 的使用约定(写进 stdlib 调用约定,[10-stdlib](./10-stdlib.md) 引用)

host function 签名(见 [10-stdlib](./10-stdlib.md))拿到一个执行上下文,其中含 arena 与 shadow stack。约定:

- **host 从 Lua 栈读参数 → 操作 → 写返回值回 Lua 栈**,这个过程中**新分配**的中间对象(如 `string.format` 拼出的新串、
  `table.create` 新建的表)在「写回 Lua 栈之前」处于 Go 栈持有窗口,**必须 `Push`/`defer Pop`**。
- 一旦中间对象**写回到 Lua 栈槽 / 已存活的表 / 全局**,它就经 R5/R1 等可达,可从 shadow stack `Pop`(此后栈/表当根)。
- **多步分配**:host 连续分配 A 再分配 B(纪律上按分配 B 时可能触发 GC 来写),A 必须先 Push,否则这中间发生的 GC 会回收 A。
  分配本身只记账、不在分配处收集(§7.1)。host function 执行期间会收集的地方有三种:它调用了另一个 host function(作回调、作元方法都算,如 `string.gsub(s, ".", string.upper)`、
  `pcall(string.rep, s, n)`;每次 host function 调用返回之后检查一次,`collectgarbage("collect")` 自己还直接回收;`print` 遇到内置的 `tostring`、参数又没有 `__tostring` 时自己格式化,不发生这样的调用)或调用了会收集的公开 API(`State.Collect`、`State.MaybeCollectNow`;其余会分配的公开 API 只在 `SetHostTriggeredCollect` 打开并且越过阈值时在结尾回收,这一处检查不看压力模式);
  它回调的 Lua 函数(含元方法)自己执行到了安全点,即执行了 SETGLOBAL、SETTABLE、NEWTABLE、CONCAT、SETLIST、CLOSURE 之一,
  或者在里面又调用了 host function(那次调用返回之后检查一次);`coroutine.create` / `coroutine.wrap` 在分配新协程之前检查一次。
  只做比较和算术的 Lua 回调(如 `function(a, b) return a < b end`)里没有安全点。被 host function 调用的 Lua 回调自己那一帧总是由解释器执行;回调里再调用的 Lua 函数已经升层时,
  那个函数里只有回到宿主助手的操作才有安全点:SETGLOBAL、SETTABLE 命中内联缓存时由编译代码直接写槽,P4 内联的 `math` 函数不调用 host function,
  这几种都不检查;另外 P3 编译出的循环在跳回处有一次检查,P4 的没有。写 host function 时仍按「可能触发」来写。
  规则简记:**「下一次可能触发 GC 的分配之前,所有已持有但未上 Lua 栈/表的 arena 引用都要在 shadow stack 上」**。

> 这条约定是 stdlib 实现的**纪律**(类似写 C 扩展时管理 `lua_State` 栈的纪律)。差分测试不直接测它,
> 但漏 Push 会导致偶发崩溃(GC 时机依赖分配量,非确定),属最难调的 bug 类——[12](./12-testing-difftest.md) 的 GC 压力 fuzz(强制高频 GC)是主要捕获手段(见 §11)。

---

## 7. safepoint 与 GC 触发时机

### 7.1 safepoint 限定(`docs/design/roadmap.md` (§3))

GC 只在两类受控位置介入(safepoint),**绝不异步打断**:

1. **分配点**:会分配的 opcode 结束时(`safepoint`),以及 `coroutine.create` / `coroutine.wrap` 分配新协程之前,检查分配记账是否越过阈值(§8.3),
   越过就 STW 收集。arena 容量不够只会 grow(§3),不触发 GC。这是主要的主动 GC 入口;另见第 2 条宿主函数返回后的检查点(#297)。
2. **层边界**:解释器 ↔ 编译层(P3+)、VM ↔ host 的边界。P1 只有解释器层,层边界退化为「VM ↔ host 调用边界」——
   可作为 GC 检查点(host 调用前后栈一致,适合 GC)。宿主函数返回、结果写进栈槽之后有一个检查点(`callHost` 末尾
   调 `MaybeCollect`,#297):宿主函数自己分配时只记账、不收集，只靠宿主函数分配的循环(反复 `string.rep`、`string.format`,
   或嵌入方注册的函数)原来碰不到任何检查点,GC 从不触发，直到撞上 arena 上限。lua5.1 在每个会分配的 API 里调
   `luaC_checkGC`,效果相同。

**不在任意 PC 抢占 GC**(对比 `docs/design/roadmap.md` (§2) 的「异步抢占税」):望舒自管 GC 是协作式的,
GC 只在 mutator 主动到达检查点(分配 opcode 结束时的 `safepoint`、宿主函数返回后等)时发生,故 GC 触发时 mutator 一定处于**已知的、值一致的状态**。

### 7.2 哪些 opcode 可能触发 GC(承 [02-bytecode-isa](./02-bytecode-isa.md))

解释器循环里,**会分配 arena 对象的 opcode** 是 GC 触发点(它们分配并记账，结束时调 `safepoint` 按阈值检查):

| opcode([02](./02-bytecode-isa.md) §4) | 分配什么 | GC 触发点 |
|---|---|---|
| `NEWTABLE` | Table 头 + array 段 + node 段(3 次 Alloc) | 是,执行完检查一次 |
| `CLOSURE` | Lua Closure 对象(+ 可能新建 Upvalue) | 是,执行完检查一次 |
| `CONCAT` | 拼接结果新字符串(可能多个中间串;数字操作数转成的字符串也在这里分配) | 是,执行完检查一次 |
| `SETLIST` | 可能触发表 array 段扩容(rehash → 新 array 段) | 是,执行完检查一次(这一次有没有扩容都检查) |
| `SETTABLE`/`SETGLOBAL` | 插入新键时可能 rehash(新 array/node 段) | 是,执行完检查一次(这一次有没有 rehash 都检查) |
| `CALL`/`TAILCALL`/`TFORLOOP`(被调的是 host function) | host 内部可能分配(见 §6) | 是(host 返回后,§7.1) |

其余 opcode 都不检查。Lua 函数之间的调用和返回(`CALL`/`TAILCALL`/`RETURN`)不是触发点;`VARARG` 和建帧时的值栈扩容只经 `Collector.Account` 记账,
也不是。`GETTABLE`、算术、比较这些 opcode 自己不检查,它们走元方法时,元方法是 host function 就在它返回之后检查一次,是 Lua 函数就看它自己
执行到哪些触发点。`tostring` 这类转换是 host function,归在上表最后一行。包括 `coroutine.create` / `coroutine.wrap` 和升层代码在内的完整清单见 §6.3。

**关键不变式:GC 触发时,解释器寄存器/栈必须处于一致状态(所有活跃 Value 可达)。** 实现约束:

- 调用 Alloc **之前**,把所有「即将放入新对象、但暂存在 Go 局部的活跃 Value」要么已在 thread 栈槽(R5 自动可达),
  要么不存在这种情况。Lua opcode 的操作数都是寄存器(栈槽),天然在 R5 覆盖内——所以**多数 opcode 的 GC 安全是自动的**。
- **例外:多步构造的中间结果**。如 `CONCAT R(B)..R(C)` 右结合逐对拼接,中间串 `tmp = R(C-1)..R(C)` 在拼下一对前是临时值。
  实现选择:① 把中间串**写回某个寄存器槽**(在 R5 覆盖内,GC 安全),或 ② 用 shadow stack 临时登记。
  **P1 定稿:中间结果一律写进寄存器槽**(CONCAT 把累积串写回 `R(A)` 或临时槽,逐步推进),不依赖 shadow stack——
  这样解释器主循环**完全不碰 shadow stack**(§6.1 形式 1),热路径零登记开销。详见 [05](./05-interpreter-loop.md) 的 CONCAT 实现。

### 7.3 STW 下的简单性

stop-the-world = GC 触发时**暂停 mutator,完整跑完 mark+sweep,再恢复**。在 P1 单 goroutine 解释器里,
「暂停 mutator」是**天然的**:检查点(`safepoint` / 宿主调用返回后)是普通函数调用,GC 在其内同步执行,执行 GC 时根本没有其它代码在跑——
无需真实的 stop-the-world 协调(无并发线程要停)。这是 P1 选 STW 的最大红利:

- **mark 看到的对象图是静止的**——遍历期间无 mutator 修改,无需写屏障(§9)维持三色不变式。
- **根集合是静止的**——R1..R9 在 GC 期间不变,枚举一次即可。
- **sweep 是静止的**——无并发分配干扰 sweep 链遍历。

整个 GC 是解释器调用栈里的一段同步代码,**正确性推理退化为单线程顺序逻辑**。代价是 GC 暂停时间 = 全堆 mark+sweep
(对 P1 的「更好的 gopher-lua」目标可接受;增量化是 P3+ 的事,届时双白+写屏障+gray 链已就位,见 §4.3/§9)。

---

## 8. sweep 阶段与 GC 主流程

### 8.1 sweep:遍历 gcnext 链,回收死白

mark 后,沿 **sweep 全对象链**(`gcnext` 串起的所有带 GCHeader 对象,[01](./01-value-object-model.md) §4 bit11/gcnext)逐个判定:

```
sweep():
  prev := nil
  ref := sweepHead
  for ref != 0:
      h := headerOf(ref)
      next := gcnextOf(h)
      if colorOf(h) == deadWhite():        // 未被标记的旧白 ⇒ 死
          unlinkSweep(prev, ref)           // 从 sweep 链摘除
          freeObject(ref, otypeOf(h))      // 归还 freelist(§2),特殊处理 String/Userdata
      else:                                 // 灰不可能(mark 已清空 gray);黑或 fixed 或当前白 ⇒ 活
          h = setColor(h, currentWhite())  // 存活对象翻为「当前白」,准备下一轮
          h = clearScratchFlags(h)         // flags 第 1–3 位(回收器专用,§8.4 第 1 点)清零
          setHeader(ref, h)
          prev = ref
      ref = next
  flipWhite()                               // §4.3:currentWhite ^= 1,下轮死白 = 本轮存活的当前白
```

**存活对象翻白**:本轮存活对象(黑)在 sweep 时翻成 `currentWhite`(翻转**前**的当前白);随后 `flipWhite` 翻转,
使下一轮的 `deadWhite` = 本轮的存活色——即「上轮存活、本轮再没被标记到」的对象成为下轮回收候选。这样双白翻转就构成一个完整的循环(§4.3)。

`freeObject` 按 otype 分派:
- **String**:从 string table 摘除(§9.2 的特殊处理),再归还字节到 size-class/LARGE freelist。
- **Table**:先回收 array 段、node 段(附属块,§1.3),再回收表头。
- **Thread**:先回收 valueStack、callInfo 段,再回收 thread 头(注意:dead thread 的开放 upvalue 应已关闭)。
- **Userdata**:若有 `__gc` 且尚未终结,**不在此回收**——转入 finalize 队列(§10),否则直接回收 payload + 头。
- 其余(Closure/Upvalue):直接归还。

### 8.2 GC 主流程(STW 单趟)

```go
// internal/gc
func (c *Collector) collect() {              // STW full GC,一趟跑完
    c.markRoots()                            // §5.1:枚举 R1..R9 入 gray
    c.markAll()                              // §5.3:gray stack 跑空,存活全黑;弱表弱侧不标记并登记 weakList(§8.4)
    c.separateFinalizers()                   // §10:把待终结 userdata 从死白中分出,标记其可达图(复活)
    c.clearWeakTables()                      // §8.4:遍历 weakList,移除弱侧已死的 entry;弱侧的字符串标活,不移除(承 07 §13 弱表语义)
    c.clearDeadKeys()                        // §8.4:遍历 deadKeyList,替换已删除节点里对象已死的键
    c.sweep()                                // §8.1:回收死白,存活翻当前白,flipWhite
    c.runFinalizers()                        // §10:在安全点逐个调 __gc(创建逆序)
    c.updatePacing()                         // §8.3:据本轮存活量设下次触发阈值
    c.stopped = false                        // collectgarbage("stop") 到此为止,见下面 MaybeCollect 之后的说明
}
```

> **阶段顺序定稿(承 [07](./07-metatables-metamethods.md) §13.4)**:`mark → separateFinalizers(复活)→ clearWeakTables → clearDeadKeys → sweep → runFinalizers`。cleartable 在 separateFinalizers **之后**——finalizer 复活的对象已被重新标活,不会被弱表误清;在 sweep **之前**——entry 移除必须发生在弱侧对象内存被回收前(清的是「本轮判死」的引用)。

```go
// 检查点的触发判断(Collector.MaybeCollect,在 §7.1 的检查点调用,不在 Arena 分配函数里):
func (c *Collector) MaybeCollect() {
    if c.stopped { return }
    if c.stressMode || c.bytesAllocSince >= c.threshold {   // 分配量驱动(§8.3),非「容量满才回收」
        c.Collect()
    }
}
```

注意触发条件是 **自上次收集以来记账的分配量 ≥ threshold**(分配量驱动 pacing,§8.3),不是「bump 触及 cap」——
后者(触及 cap)是 grow 的条件(§3),分配时立刻 grow,不先收集。两个阈值分工:**threshold 控制 GC 频率,cap 控制物理扩容**。
打开 `SetHostTriggeredCollect(true)` 后，会分配的公开 API 在返回前也调一次同样的阈值检查(`Collector.HostSafepoint`,此时它产生的对象都已 pin 或写进表里);默认关闭。

**`stopped` 何时置位、何时清掉**：`collectgarbage("stop")` 置位（`SetStopped(true)`），此后两个检查点都不回收，分配量照常记账。
清掉它的有两处：`collectgarbage("restart")`，以及任何一次回收的结尾（上面 `collect()` 的最后一步）。停止期间检查点不会发起回收，
所以这时走到 `collect()` 的只有明确要求的回收：脚本的 `collectgarbage("collect")` / `("step")` 和宿主的 `State.Collect()`。
官方没有「停止」这个状态：`lua_gc(L, LUA_GCSTOP)` 只是把 `GCthreshold` 设成最大值，一轮回收结束时 `setthreshold` 把它重新算成正常值，
`LUA_GCSTEP` 也先改写它，所以官方的 `collectgarbage()` 和 `collectgarbage("step")` 之后自动回收就恢复了，宿主调 `lua_gc(L, LUA_GCCOLLECT, 0)` 也一样。
`setpause`、`setstepmul`、`count` 不碰阈值，两边都保持停止。`test/difftest` 的 `TestDiff_GCStopEndedByCollectOrStep` 把 `stop` 之后可以跟的七种调用和「后面什么都不跟」的对照
逐个与 `lua5.1` 比较，`TestTiered_GCStopEndedByCollectOrStep` 让分配的循环在 P3 / P4 的升层代码里执行，`test/api` 的 `TestCollect_EndsAScriptsStop` 断言宿主的 `Collect()`，
`TestCollect_EndsAScriptsStopCompiled` 是它在升层代码里的版本。
P3 的循环在跳回开头时不调 `MaybeCollect`，读的是 gcPending 标志字，这个字要跟着 `stopped` 变；断言它的是 `internal/gc` 的 `TestCollect_EndsAStopInTheGCPendingWord`。
`TestTiered_GCStopEndedByCollectOrStep` 和 `TestCollect_EndsAScriptsStopCompiled` 这两个升层测试看不到这个字：它们的循环每一圈都建表，建表的助手自己调 `MaybeCollect`，回收是从那里发起的。
`restart` 之后官方把阈值设成当前总量，下一次分配检查就开始一轮回收；望舒只清标志，按原来的阈值继续。这只是回收时机的差别，谁先谁后取决于 `stop` 之前阈值还剩多少。
实测，每个进程量一次，脚本文件原样执行（官方是 `lua5.1 文件名`），脚本是（`live` 是存活数据的个数，第三行的回收按表里第一列做或者不做）：

```lua
local keepLive = {}
for i = 1, live do keepLive[i] = {i} end
collectgarbage()                         -- 「先做一次完整回收」的两行才有这一句
collectgarbage("stop")
local w = setmetatable({}, {__mode = "v"})
w[1] = {}
collectgarbage("restart")
local keep = {}
for i = 1, n do keep[i % 50 + 1] = {i} end
print(w[1] == nil and "gone" or "alive")
```

n 取 5、50、500、5000、50000、500000，表里写的是结果变化的那两格。最后一个循环换成 `local t = {}` 或者 `keep[i] = {}`，这 24 格的结果相同；
分界在哪个 n 取决于 `restart` 时阈值还剩多少，脚本在这之前多分配或少分配一点（哪怕只是多解析一个参数），分界附近的那一格就可能不同。

| `stop` 之前 | 存活数据 | 官方 | 望舒 |
|---|---|---|---|
| 先做一次完整回收 | 没有 | n = 50 还在，n = 500 已回收 | 同官方 |
| 先做一次完整回收 | 5 万个小表 | n = 5000 还在，n = 50000 已回收 | n = 50000 还在，n = 500000 已回收 |
| 不做 | 没有 | n = 50 还在，n = 500 已回收 | n = 5 还在，n = 50 已回收 |
| 不做 | 5 万个小表 | n = 5000 还在，n = 50000 已回收 | 同官方 |

官方在 `restart` 之后的第一次分配检查就开始一轮增量回收，弱表要等这一轮的标记做完才清，要逐个遍历的对象（这里是 5 万个小表）越多，做完得越晚；
把存活数据换成挂在一张表上的 5 万个字符串（`keepLive[i] = "s" .. i`），官方的两行都与「没有存活数据」的两行相同（n = 50 还在，n = 500 已回收）。望舒要等分配量到阈值，到了就一次做完。
刚做过完整回收时望舒的阈值是存活量的两倍，要再分配这么多才回收，所以第二行比官方晚。没有做过回收的新 State，初始阈值是 16KB，到脚本调用 `stop` 时已经分配了约 14KB（主要是标准库），
再分配 2KB 多就回收，所以第三行比官方早：结果第一次变成 `gone` 的 n，望舒是 23，官方是 79。
第一行两边落在同一格里，细看分界也不同（官方 131，望舒 301）；第四行建存活数据期间望舒已经回收过几次，阈值还剩 1.4MB，与官方做完一轮标记所需的分配量落在同一格（官方 37776，望舒 25370）。
这几个分界是用上面的脚本原样、每个进程取一个 n 二分出来的（望舒一侧由一个临时测试经公开 API 编译并执行脚本文件的内容）。
换一种量法，只执行一次：把循环的上界写成 600000，循环体改成 `keep[i % 50 + 1] = {i} if w[1] == nil then print(i) break end`，去掉最后一行的 `print`。官方打印出来的 i 与二分出来的相同（131、79、37776）；
望舒是 299、24、25290，与二分出来的差 1 到 80：这是另一段脚本，它自己的常量和指令占的内存不同，分界跟着移动。同一段脚本在执行之前由宿主先设一个全局变量（`State.SetGlobal`），望舒的三个数跟着宿主多分配的那几十个字节再变：值是空字符串时（名字用 `SHAPE` 或 `x`）是 301、23、25370，
值是数字 1 时（名字用 `x`、`SHAPE`、`probe_n`）是 300、24、25330，值是数字 1、名字换成 39 个字符的又是 301、23、25370。
把判断挪到赋值前面，两边都多 1。所以望舒这三个数只对量它的那一段脚本、那一种 State 成立，上表按格子比较不受影响。

### 8.3 GC pacing / 触发阈值(分配量驱动)

承任务要求「分配达到上次存活量的某倍数触发 full GC」,对齐 Lua 的 `gcpause` 思路:

```
updatePacing():
  live := liveBytesAfterSweep          // 本轮 sweep 累加出来的存活字节(精确值,见下面「存活量估计」)
  threshold = live * GCPAUSE / 100     // 与「上次回收以来新分配的字节数」比较;GCPAUSE 默认 200 ⇒ 再分配 2*live 字节时 GC
```

- `GCPAUSE`(默认 **200**):存活 `live` 字节后,再分配 `2*live` 字节(总量到 `3*live`)触发下次 GC。
  默认值与 Lua 5.1 `LUAI_GCPAUSE` 相同,**含义不同**:官方拿 `estimate/100 * gcpause` 与总字节数比较,200 是总量到 `2*live` 时回收。
  所以这里的比例 `p` 大约相当于官方的 `p + 100`。脚本的 `collectgarbage("setpause")` 设置的是这个量([10](./10-stdlib.md) §4.6);公开的 `Options.GCPause` 目前没有接到回收器上,设了不起作用([#356](https://github.com/Liam0205/wangshu/issues/356));
  要不要改成官方的口径见 [#353](https://github.com/Liam0205/wangshu/issues/353)。
- **首次触发**:`threshold` 初值 = 创建 collector 时 arena 容量的 1/4(既不过早 GC,也不拖到太晚)。
- **下限**：每轮回收之后算出的 `threshold` 不低于 arena 容量的 1/16。所以比例再小（包括 0），两次自动回收之间也要分配这么多字节；
  要让每个安全点都回收，用的是压力模式（`Collector.SetStressMode`，公开入口 `State.SetGCStressMode`，§11），不是把比例调小。
  脚本执行过 `collectgarbage("stop")` 之后压力模式也不回收（`MaybeCollect` 先看 `stopped`），直到 `restart` 或者下一次明确要求的回收。
- P1 **只做 full GC**(无增量步长 `GCstepmul`);threshold 是「下次 full GC 的分配水位」。增量步长是 P3+ 的事。
- **存活量估计**:精确 live = sweep 时累加存活对象字节;或近似 = `bump - sum(freelist 空闲块)`。P1 用 sweep 时精确累加(简单准确)。
  协程的值栈和 CallInfo 段不属于任何对象的大小:存活协程的段字节由 `Roots.ReleaseThreads` 报给 pacing,在 sweep 之后
  加进 live;分配量上，创建协程时按段大小计入，扩容时经 `Collector.Account` 计入增量(只记账、不收集),与 lua5.1 把线程栈
  算进 `totalbytes` 一样，详见 [08](./08-coroutines.md) §6.1。

> pacing 影响 GC **频率**,不影响**正确性**(§11):无论何时 GC,存活对象不变、`pairs` 序不变。脚本能看到回收时机的地方是弱表条目何时被清、终结器何时执行、`collectgarbage("count")` / `gcinfo()` 的数值,以及新对象的 `tostring` 地址(回收释放的块会被复用,[12](./12-testing-difftest.md) §3.1)。
> 但 GC 频率影响**性能**与**捕获 bug 的概率**——[12](./12-testing-difftest.md) 的「高频 GC 模式」(collector 的压力模式,
> 每个安全点都做一次 full GC;只把 GCPAUSE 调小做不到,阈值有上面说的下限)是逼出「漏 push shadow stack / mark 漏字段」类 bug 的压力测试手段(§11)。

### 8.4 弱表(`__mode`)的 GC 协作(承 [07](./07-metatables-metamethods.md) §13 回填请求)

弱表**语义**由 [07](./07-metatables-metamethods.md) §13 定义(weak k/v/kv、cleartable、弱键表的值无条件标活),本节落实 GC 侧协作:

```go
// internal/gc —— Collector 增字段(类比 Lua 5.1 g->weak 链)
type Collector struct {
    // ...(§4.3 字段)
    weakList []weakTable     // 本轮 mark 中发现的弱表,连同标记时读到的模式(每轮 GC 重建)
    deadKeyList []value.GCRef // 本轮 mark 中发现的、含有「已删除且键可回收」节点的强表(每轮 GC 重建)
}
```

1. **mark 阶段登记**(修改 §5.2 Table 扫描行):`scanObject(Table)` 先经 `Collector.markMetatable` 标记元表并读它的 `__mode`(值是字符串时解析 `'k'`/`'v'`)判定——非弱表照旧全扫;弱表**弱侧不标记**(weak value 不扫 val、weak key 不扫 key;weak key 表的 val 无条件标活,与官方 5.1 的 `traversetable` 相同,07 §13.5),并把该表 GCRef 连同读到的模式登记进 `weakList`。metaRef 恒扫(元表自身是强引用)。
   模式每轮回收都重新读，不存在表自己身上（07 §13.2）：元表的 `__mode` 在 `setmetatable` 之后才设置、之后改掉或去掉、用 `rawset` 改，都以这一轮标记时元表里的值为准，
   共用这个元表的表一起变；`clearWeakTables` 用登记的模式，不再读一遍。官方的 `traversetable` 也是每次标记时读，把两位存进 `h->marked` 给 `cleartable` 用。
   读的办法：gc 包不能用 crescent 的表查找，`object.TableGetStr` 是放在 object 包里的按字符串键的原始查找（从键的主位置沿冲突链比较键的位模式，不分配）。
   键 `"__mode"` 的字符串对象每轮回收开始时在驻留表里找一次（`findInterned`，不创建）；找不到说明整个 State 里没有这个字符串，也就没有哪个元表有这个字段，
   所有表直接按强表处理，元表只标记、不查。找得到时，每个元表一轮回收里只查一次，结果写在**元表自己的表头**里：GCHeader 的 flags 字段的第 1 到 3 位
   是回收器在一轮回收期间专用的（`object.FlagScratchMask`，[01](./01-value-object-model.md) §4），表对象上的含义是「这一轮读过 `__mode` 了」
   （`TableFlagModeKnown`）、键弱（`TableFlagWeakKey`）、值弱（`TableFlagWeakVal`）。标记元表本来就要读它的表头看颜色，这三位在同一个字里，
   所以元表查过之后，后面每张用它的表不多一次内存访问，不同的元表有多少个都一样。sweep 给每个留下来的对象换颜色时顺手把这三位清零
   （`object.ClearScratchFlags`，不分对象类型，没有分支）；元表在这里被标记过，一定留下来，所以每一轮回收都走到 sweep 时，脚本执行期间这三位恒为 0，下一轮回收重新读（没有走完的一轮见第 2 点末尾）。
   这里有一个前提：sweep 只走它自己的链，能作元表的表必须挂在这条链上。现在每张表在分配时都挂上去（`allocTable` 和建全局表两处）；以后如果有不上链的表又拿来作元表，它头上这三位会留到下一轮。
   这三位不能给任何对象类型放长期的标志。量过的堆和耗时在 [implementation-progress](./implementation-progress.md) 的 2026-11-29 一节。
   `TestWeakMode_*`（`internal/crescent`）、`TestMarkMetatable_LooksOncePerCollection`（`internal/gc`）和 `TestDiff_WeakTables` 的 `mode_*` 各段断言。
2. **clearWeakTables 阶段**(§8.2 主流程,位于 separateFinalizers 之后、sweep 之前):遍历 `weakList`,对每表遍历全部 entry,移除「弱侧对象为本轮死白」的 entry(key 或 val 是 collectable 且 `colorOf == deadWhite()`;字符串不在此列,见本点末尾)。移除即把值置 Nil(数组槽置 Nil;node 只清 val,key 和 next 保留,节点成为已删除状态,并在 word2 的第 32 位记下「值是回收器清掉的」,[01](./01-value-object-model.md) §5.2),**不**触发 rehash(GC 内不分配)。键本身指向本轮死白对象时,把键换成 `object.DeadKey`(这种节点第 32 位不置位:`SetNode` 写键时把高 32 位清掉,`DeadKey` 不可回收,标记时不看这一位;置位的只是键还活着、值被清掉的节点)。该表的哈希部分有条目被清或有键被替换时 `BumpGen` 一次;等全部弱表走完再回看的那些节点(本点末尾)里有键被换成 `DeadKey` 时,所在的表另外 `BumpGen` 一次,所以同一轮里两样都发生的表加两次,消费者只比较 gen 是否相等(只清了数组槽时不 bump,与 `rawSet` 在数组部分赋 nil 一样;数组部分的内联消费者各自检查槽位的值)。
   保留键是为了让正停在这个条目上的遍历能继续：`for k, v in pairs(weak) do ... collectgarbage() end` 里，回收清掉了当前条目的值，
   下一步 `next(weak, k)` 仍然要能找到 `k`。官方的 `cleartable` 清值之后用 `removeentry` 把可回收的键改成 `LUA_TDEADKEY`，键指向的对象还活着也一样；
   它的 `next` 按地址认得 dead key，遍历同样可以继续。望舒只在键指向的对象已死时才替换键，由此带来的差异见第 3 点末尾。
   **字符串从不被清掉**（07 §13.1）。mark 阶段没有标记弱侧，所以只被弱表的弱侧引用的字符串这时还是死白；`clearWeakTables` 判断一个条目时
   照官方 `cleartable` 的 `iscleared(key) || iscleared(value)` 走（`deadOnWeakSide`）：弱侧的键是字符串就标活、不算死；键没有死，再看弱侧的值，
   值是字符串也标活。键是已死的对象时不看值，这个条目反正要清掉，它的字符串值不因此存活。字符串没有子对象，直接改颜色即可。
   标活是边清边做的，一张表只走一遍，所以一个字符串活没活要等全部弱表走完才定。只有一种节点的处理依赖这个最终结果：
   回收器以前清掉的条目留下的节点，它还拿一个字符串当键、又不让它存活（第 3 点）。走到这种节点而它的字符串键还没被标活时，先不动它，
   把这个节点记下来（表和节点下标），全部弱表走完之后再回来把其中仍然死白的键换成 `object.DeadKey`（`clearDeadStringKeys`）；这样结果与表在 `weakList` 里的先后无关。
   回看的只是记下来的节点，不重走它们所在的表；从记下到回看之间，记录数组可以在 Go 堆上扩容，但表不会重新构建哈希部分，节点下标一直有效。记录用的数组在两次回收之间留着；它的容量超过 1024 项、并且连续 8 轮回收都用不到四分之一时释放。一轮「用到」的项数是它记下的节点数和它清掉的字符串键条目数里较大的一个：本轮刚清掉的条目留下的节点，下一轮才可能需要记录。如果字符串键还有别的强引用，或者下一轮回收前表已 rehash，下一轮就不必记录这些节点。即使如此，只要每隔不到 8 轮空闲回收就有一轮清掉的字符串键条目数达到数组容量的四分之一，空闲轮数就会重新从零开始，数组便不会释放。没有弱表的回收也算一轮（用了 0 项），所以脚本丢掉一张大的缓存之后数组不会一直占着，再回收 8 轮就释放（之后不再触发回收的 State 会一直留着它）；两批清理之间隔着 8 轮以上别的回收的脚本，每一批都要重新长一次数组。这个数组在 Go 堆上，不在 arena 里，所以不计入 `Options.MaxArenaBytes` 的上限，`collectgarbage("count")` 也读不到它；每项 16 字节（一个哈希节点在 arena 里是 24 字节），一轮里清掉 20 万个条目之后的那一轮，数组的容量是 231424 项，约 3.7 MB。灰色栈、`weakList`、`deadKeyList` 同样在 Go 堆上（[#414](https://github.com/Liam0205/wangshu/issues/414)）。
   例如，一批字符串键没有其他引用，清掉条目后表也没有变化。下一轮回收要记下这批节点，再往后就不必重复记录。等连续几轮都很少用到数组才释放，可以让相邻几批清理共用同一个数组。
   一轮回收正常结束时 `weakList`、这份记录和 `clearDeadKeys` 用的列表都是空的；`markRoots` 在开头再清空一次，因为内部缺陷而没有走完的一轮
   （公开 API 把它变成错误返回）留下的表和节点下标属于已经变了的堆，不带进下一轮。那样的一轮写进元表表头的三位要到下一次 sweep 才清，下一轮沿用它读到的模式。
   清空列表只去掉这一种隐患，不等于没有走完的一轮之后这个堆还可靠：它留下的对象颜色还在，下一轮会把那些对象当成已经处理过，它们引用的对象可能被释放
   （[#409](https://github.com/Liam0205/wangshu/issues/409)；收到这类错误之后 State 还能不能用是那里要决定的事）。
   变成强表之后留下的这种节点由 `clearDeadKeys` 处理，它排在 `clearWeakTables` 之后。`TestWeak_StringsAreNotCleared`、
   `TestWeak_StringKeyOfAnEntryClearedForItsValue`、`TestWeak_StringValueOfAnEntryClearedForItsKey`、`TestWeak_KeptStringStaysTheKeyOfAClearedNode`（两种先后顺序）、
   `TestWeak_KeptStringStaysTheKeyOfAClearedNodeInAStrongTable` 和 `TestDiff_WeakTables` 的前三段断言；官方测试套件 `gc.lua` 的弱表一段
   （第 150–200 行，其中第 166 行的断言旁边写着 `strings are *values*`）经 `resumeAt` 运行。
3. **已删除节点里的键（clearDeadKeys）**：脚本用 `t[k] = nil` 删除的键留在节点里（[01](./01-value-object-model.md) §5.2），但节点不该让键指向的
   对象一直存活。mark 阶段遇到已删除的节点时不标记它的键（赋 nil 留下的字符串除外，见下），并把表登记进 `deadKeyList`；`clearDeadKeys` 在 sweep 之前遍历
   这些表，把指向死白对象的键换成 `object.DeadKey` 并 `BumpGen`。弱表里已删除的节点由 `clearWeakTables` 用同样的办法处理。
   换成占位值而不是清成空闲节点，是因为空闲节点可以分给任何新键：那样一来新键落在哪个节点（也就是遍历顺序）会取决于回收发生的时机。
   赋 nil 留下的字符串键照常标记，强表弱表都一样，原因是内容相同的字符串在原对象被回收之后还能重新创建，它应该找回原来的节点，而不是
   因为中间发生过一次回收就被当成新键插到别处。
   回收器清掉条目留下的节点（第 2 点）不做这个例外，它的字符串键和其他对象一样不标记。这种节点什么时候出现本来就由回收决定，上面的理由
   在它身上不成立；照常标记的话，字符串作键、对象作值的弱值缓存会把用过的每一个键都留到节点被接管或者表 rehash 为止。两种来源靠节点
   word2 的第 32 位区分：`clearWeakTables` 只清值、键还活着时置位（`object.ClearNodeValue`），之后任何一次写这个节点的键或值都清掉它（`SetNode`），只改
   链接不清（`SetNodeNext`）。对已经是已删除状态的键再赋 nil 不写节点，标记保持原样：回收器清掉的条目，脚本再执行一次 `t[k] = nil`，
   它的字符串键也不会因此被保活。条目被清掉的那一轮，它的字符串键在三种弱表模式下都是活的：弱值表（`__mode = "v"`）里它是作为有值条目的强键标记的，
   键也是弱引用的两种模式里它由 `deadOnWeakSide` 标活（第 2 点末尾，判断条目时先看键）。所以它至少活过这一轮，
   从下一轮起只看它有没有别的引用（正停在这个条目上的遍历不靠这一点：循环变量自己引用着键）。实测 10 万个约 105 字节的键、值全部死亡之后回收三次，
   `"v"` 和 `"kv"` 两种模式都从 21296KB 降到 3084KB（官方从 28079KB 降到 5402KB；脚本是
   `local w = setmetatable({}, {__mode = "v"})  local hold = {}  local pad = string.rep("k", 99)`、
   `for i = 1, 100000 do local o = {} hold[i] = o w[pad .. i] = o end`，回收两次之后读 `collectgarbage("count")`，再 `hold = nil`、回收三次之后读一次）。`TestWeak_DeletedStringKeyIsKept`、`TestWeak_ClearedEntryDoesNotKeepItsStringKey`、
   `TestWeak_ClearedEntryStoredAgainIsAnOrdinaryNode`、`TestWeak_ClearedEntryAssignedNilKeepsItsMark`、`TestWeak_ClearedEntryKeepsItsMarkWhenRelinked`、
   `TestWeak_ClearedEntryInATableMadeStrong` 和 `weak_valued_cache_releases_its_string_keys` 断言。
   保活脚本删掉的字符串键与官方不同，是有意保留的差异，有两面：
   - **`next` 的结果**：官方的 `removeentry` 不让已删除节点里的字符串键存活，这个字符串没有别的引用时就被回收，回收之后 `next` 只按对象地址
     认这个键（另有引用时，比如它是某个函数的常量，它还活着，两边相同；官方永远不回收的那几种字符串也一直活着，两边相同，见下）。所以 `t[k] = nil`、
     回收、再用重新拼出来的同内容字符串调用 `next(t, k)`，望舒从原位置继续；官方在新字符串没有正好分配到原对象的地址上时报
     `invalid key to 'next'`，分配到原地址上时成功（实测 216 种键长、键个数、回收次数的组合里成功 46 次、报错 170 次）。没有发生回收时
     两边相同。官方的结果取决于回收有没有在中间发生，与「普通回收和每个安全点都回收两种方式下结果相同」的测试要求不能同时满足。
     望舒做到的是：回收本身不改变已删除的字符串键能不能找回它的节点。节点还可能被后来插入的键接管，或者在 rehash 时被丢掉；
     回收器从来没有清掉过条目的表里，这两件事在表从来没有放过对象键时与回收时机无关；放过对象键时有关：对象键按地址取哈希，
     它占哪个节点随回收时机变化，不论它是在删除之前还是之后插入的、后来有没有删掉（删掉之后它的节点还在）。
     回收器清掉过条目的表（弱表，或者后来用 `setmetatable` 变成强表的）还有一种：被清掉的条目也成了已删除的节点，之后插入的键是
     接管这样的节点、用掉空闲节点还是引起 rehash，取决于插入之前回收有没有发生，键全是字符串时也一样，官方也一样
     （`TestDiff_InsertionsAfterClearedEntries`）。见 [01](./01-value-object-model.md) §5.2。
   - **内存**：被删除的字符串键要等它的节点被接管或者所在的表 rehash 才能回收。表被原地清空（`for k in pairs(t) do t[k] = nil end`）之后，它放过的
     全部字符串键都还活着；下一次 rehash 要等到插入新键时找不到空闲节点，表闲置时不会发生。实测 10 万个约 105 字节的字符串键，清空并
     回收之后官方从 19878KB 降到 5402KB，望舒保持 15584KB 不变。主位置落在已删除节点上的新键会接管节点、释放那一个字符串。
     这个代价要不要接受、换成哪种做法，记在 [#352](https://github.com/Liam0205/wangshu/issues/352)。

   登记在 `test/difftest/corners_test.go` 的 `exemptions` 和 README 的差异表里，`TestDiff_NextFromCollectedStringKey` 固定望舒一侧的结果
   （官方一侧取决于分配器，只记录、不断言）。回收器清掉的条目，两边都不让它的字符串键存活，键在两边都没有别的引用时，对这种键调用 `next` 剩下的差别只在官方按地址认已回收的键（把还活着的键写回去时的差别见本点末尾）：
   重新拼出来的字符串正好分配在原地址上时官方的 `next` 成功，望舒一律报错，`TestDiff_NextFromKeysOfClearedEntries` 固定望舒一侧的结果（值是弱引用的两种模式 `"v"` 和 `"kv"`，清掉条目之后再回收两次）。
   清掉条目的那一轮键还活着（本点前面讲标记位的一段），所以只回收一次就调用 `next` 时望舒成功，中间又发生过一次回收就报错：这一种结果随回收时机变化，两种模式都一样。
   官方有一类永远不回收的字符串：保留字、`ltm.c` 列的 17 个元方法名（没有 `__tostring` 和 `__metatable`）和 `"not enough memory"`（`llex.c`、`ltm.c`、`lstate.c` 里的 `luaS_fix`）。它们作键时，被清掉的条目的 dead key 一直指向
   还活着的对象，官方的 `next` 每次都成功；望舒不固定任何字符串：键没有别的引用时照常被回收，`next` 报错；另有引用时（`__index` 是字符串元表的键，`__mode` 是弱表自己元表的键）两边都成功。这一种两边的结果都是确定的，
   `TestDiff_NextFromFixedKeysOfClearedEntries` 固定两边各自的结果。一个字符串在两边是否另有引用不一定相同，效果相同，
   而且两个方向都有：官方的库表、`package` 表和注册表引用着 `execute`、`tmpname`、`path`、`_LOADED`、`FILE*` 这类名字，官方的函数原型还
   引用着自己的源名、局部变量名和 upvalue 名（调试信息；望舒的这些名字是 Go 字符串，不在 arena 里，[01](./01-value-object-model.md) §5.7），
   望舒没有这些引用，这些字符串作键的条目被清掉之后官方的 `next` 成功、望舒报错（`TestDiff_NextFromRuntimeHeldKeysOfClearedEntries`、
   `TestDiff_NextFromDebugNamesOfClearedEntries`）。另一张弱表引用着的字符串两边相同：不论它在那张表的弱侧（弱键表里条目的键、弱值表里条目的值，弱表从不清字符串）
   还是强侧，它都活着，两边的 `next` 都成功（`TestDiff_NextFromKeysHeldByWeakTables`）。反过来，望舒有两种官方没有的引用。一是加载过的每个代码块的字符串常量一直存活（§5.1 的 R6，函数丢掉之后也是，
   [#359](https://github.com/Liam0205/wangshu/issues/359)），官方随函数一起回收（`TestDiff_NextFromConstantsOfDroppedChunks`）。
   二是上面说的保活本身：别的表里用赋 nil 删掉的键由那张表的节点保活，官方的已删除节点不算引用，所以同一个字符串在别的表里被这样删过、
   那个节点还没有被接管或者 rehash 掉时，它在望舒里一直活着（`TestDiff_NextFromKeysRemovedFromAnotherTable`，30 轮里望舒成功 30 次；
   `lua5.1` 按地址认，本机成功 1 次）。这两种字符串作键的条目被清掉之后望舒的 `next` 成功。脚本用 `t[k] = nil` 删掉的键是官方永远不回收的那几种字符串时，官方不回收它、望舒由节点保活，
   两边的 `next` 都成功，`TestDiff_NextFromRemovedFixedKeys` 固定。
   同一个原则还带来一处差异：官方标记一张表时（`traversetable`；键和值都弱的表整张跳过，不在此列）对**每个**键可回收的已删除节点都执行
   `removeentry`，键指向的对象还活着也一样，键被改成 `LUA_TDEADKEY`
   之后，同一个键再次写入时找不到原节点、按新键插入（可能引起 rehash，丢掉其他已删除的键）。望舒只替换对象已死的键，活着的键不管
   隔了几次回收都写回原节点。`TestDiff_NextOnRemovedKeyAfterStores` 的 `same_keys_stored_again_after_a_collection` 固定两边各自的结果，
   `…_weak_keys_and_values` 固定键和值都弱的表上、键另有引用时两边相同（删掉的字符串键没有别的引用、又不是官方永远不回收的那几种时，官方把它回收，写回去的新字符串不在原地址上就按新键插入）。
   回收器清掉的弱表条目没有这个例外：官方的 `cleartable` 清值之后接着执行 `removeentry`，三种弱表模式都一样（键和值都弱的表在标记阶段被跳过，
   `cleartable` 照样处理它），所以被清掉的条目的键即使另有引用，写回去在官方也是新键，可能接管别的已删除节点或者引起 rehash；望舒写回原节点。
   `keys_of_cleared_entries_stored_again_weak_values` 和 `…_weak_keys_and_values` 固定两边各自的结果。
   遍历过程中继续使用某个键的调用方（`next` 的调用者、`table.foreach`、公开 API 的 `Table.ForEach`）自己保证这个键可达。
4. **可观察性**:cleartable 移除 entry 影响后续 `pairs`/`next` 产出,与 `pairs` 序、`tostring` 地址同类,纳入 §11 / [12](./12-testing-difftest.md) 的差分口径。

> mark 期间读元表是安全的:STW 下对象图静止;按字符串键的原始查找(`object.TableGetStr`)放在 `internal/object`,避免 gc 包反向依赖 crescent(07 §13.4 第 3 项)。

---

## 9. string interning + 写屏障接口

### 9.1 string table 的组织

所有字符串 intern(短串长串都 intern,[01](./01-value-object-model.md) §5.1 已定),相等串共享唯一 GCRef,`rawequal` 退化为 GCRef 比较。
string table 是**开放在 GC 之外的索引结构**(Go 侧持有,但索引项是 arena GCRef):

```go
// internal/gc(或 internal/object)—— 字符串 intern 表
//
// 链式哈希(separate chaining):buckets[hash & mask] 是一条冲突链;
// 链用「String 对象内的 gcnext 之外的链字段」串接 —— 但 §1 String 布局没留 intern 链字段。
// 决策:intern 链复用 sweep 的 gcnext?不行(gcnext 是 sweep 链,语义冲突)。
// 故 string table 的冲突链放在 **Go 侧**:每个 bucket 是 []GCRef(Go slice),不侵入 String 对象。
type StringTable struct {
    buckets [][]value.GCRef  // buckets[h & mask];链式;元素是已 intern 串的 GCRef
    mask    uint32           // len(buckets)-1,2 的幂
    count   uint32           // 已 intern 串数,用于扩容判断(装填率 > 1 时 rehash buckets)
    arena   *Arena
}

// Intern:查表;命中返回既有 GCRef(0 拷贝);未命中则 Alloc 新 String、写内容、入表。
func (st *StringTable) Intern(b []byte) value.GCRef {
    h := hashString(b)                         // §9.3 定稿算法
    bk := h & st.mask
    for _, ref := range st.buckets[bk] {       // 遍历冲突链
        if st.equalContent(ref, h, b) {        // 比 hash + len + memcmp 内容
            return ref                          // 命中:复用
        }
    }
    ref := st.arena.allocString(h, b)          // 未命中:分配(可能触发 GC!见下)
    st.buckets[bk] = append(st.buckets[bk], ref)
    st.count++
    if st.count > st.mask { st.rehash() }      // 装填率控制
    return ref
}
```

**Intern 内分配触发 GC 的隐患**:`allocString` 可能触发 GC;若此刻 `b` 对应的新串尚未入任何根,
而 GC 又恰好…… 实则**安全**:新串还没分配出来,GC 回收的是别的死对象;新串分配成功后立即 `append` 入 bucket。
但若 `b` 是从某个**即将被回收的源串**借来的字节切片,需保证源在 Intern 期间存活——调用方责任(通常 `b` 来自 Lua 栈槽,R5 可达)。
现在的实现里 `allocString` 只记账、不在分配处收集（§7.1），这一段说的情况不会发生；上面的分析保证分配处将来若增加回收时仍然安全。

### 9.2 string table 是 GC 根还是弱表?——定稿(任务点名,纠正二选一)

任务问「intern 表本身是 GC 根还是弱表」。核对 Lua 5.1 `lgc.c`/`lstring.c` 后定稿:**两者都不是,是「特殊 sweep」**。

- **不是强根**:若把 string table 当强根(标记所有 bucket 里的串),则任何曾被 intern 的串永不回收 ⇒ 字符串内存只增不减 ⇒ 泄漏。错误。
- **不是 Lua 概念的弱表**:Lua 的弱表(`__mode`)是用户可见的、`mark` 时跳过弱引用、原子阶段 `cleartable` 清死键值的机制;
  string table 不走这套(它不是一个 Lua Table,是 VM 内部索引)。
- **正确语义(Lua 5.1 `GCSsweepstring` 阶段)**:**字符串靠「其它根可达性」存活**——被某个活表的键/值、某个活栈槽、某个 Proto 常量引用的串,
  在 mark 阶段经 R1..R9 被正常标黑;**没有任何引用的串**在 mark 后保持死白。**sweep 时,遍历 string table 的每个 bucket,
  把死白的串从 bucket 链里摘除并回收**(Lua 的 `sweepwholelist(strt.hash[i])` + `freeobj` 递减 `strt.nuse`)。

**对应到望舒实现:**

- string table **不参与 mark 的根枚举**(R1..R9 不含它)。串的存活完全由「是否被其它根可达」决定。
- string table **参与 sweep**:sweep 不仅走 gcnext 全链(§8.1),对 String 类对象,回收时**额外**从其所在 bucket 摘除。
  实现上,§8.1 的 `freeObject(String)` 调 `StringTable.remove(ref)`:算 `h & mask` 定位 bucket,从 `[]GCRef` 里删该元素。
- **等价性**:gcnext 全链已包含所有 String(它们都带 GCHeader、都 linkSweep),故沿 gcnext sweep 时自然遍历到每个死串,
  逐个从 bucket 摘除即可——**无需单独遍历 string table 的所有 bucket**(Lua 5.1 单独遍历 strt 是因其 GC 分阶段;
  望舒 STW 单趟 sweep 顺着 gcnext 一次处理所有对象含 String,更简单)。

> 一句话:**string table 是「弱可达索引」——不延长串的生命期，只在串死时负责把它从索引里摘掉。** 这是 Lua 5.1 字符串 GC 的精确语义。

### 9.3 hash 算法定稿:Lua 5.1 JSHash 分段采样(否决 FNV-1a)

[01](./01-value-object-model.md) §5.1 把算法选择留给本文(FNV-1a vs Lua 分段采样)。**定稿:采用 Lua 5.1 的 JSHash 分段采样。**

```go
// internal/object —— 与 Lua 5.1 lstring.c luaS_newlstr 的 hash 逐位一致
func hashString(b []byte) uint32 {
    l := uint32(len(b))
    h := l                                   // 种子 = 长度(不同长度起点不同)
    step := (l >> 5) + 1                      // 采样步长:≤31 字节全采样,更长则跳采
    for i := l; i >= step; i -= step {
        h ^= (h << 5) + (h >> 2) + uint32(b[i-1])  // JSHash 混合,反向遍历
    }
    return h
}
```

**算法事实(核对 Lua 5.1.5 `lstring.c`):** 种子 `h=len`;`step=(len>>5)+1`;反向 `h ^= (h<<5)+(h>>2)+byte`。
短串(≤31 字节)逐字节,长串最多采样 ~32 字节(`step` 增大跳采)。这是 Justin Sobel 哈希(JSHash)。32-bit 结果,正好填 [01](./01-value-object-model.md) §5.1 的 `hash32` 字段。

**为什么选它而不是 FNV-1a —— 差分一致性的可观察性分析(任务点名):**

`pairs` 遍历序由 table 的 node 段布局决定,node 主位置 = `hash(key) & hmask`([01](./01-value-object-model.md) §5.2)。
**字符串键的哈希值直接决定它落在 node 段哪个槽,从而决定 `pairs` 的产出顺序。** 这是 GC/内存层**唯一**泄漏到可观察行为的口子(§11):

- **若选 FNV-1a**:望舒字符串键的哈希分布与 Lua 5.1 / gopher-lua **不同** ⇒ 同一组字符串键插入同一个表,
  node 段槽位分布不同 ⇒ `pairs(t)` 的遍历顺序**与官方/gopher-lua 不一致**。Lua 语义允许 `pairs` 序未定义,
  但 [12-testing-difftest](./12-testing-difftest.md) 的逐字节差分若把「`pairs` 输出顺序」纳入对比口径,FNV-1a 会**天然差分失败**
  (输出顺序不同 ⇒ 非 byte-equal),逼迫差分 harness 对 `pairs` 输出做「排序后比较」的特殊豁免。
- **若选 Lua 5.1 JSHash**:望舒字符串键哈希**与官方逐位一致**(同种子同混合同采样)⇒ 在**相同 hmask** 下槽位分布一致 ⇒
  `pairs` 序更可能与官方一致 ⇒ 差分 harness 可对更多用例做**严格逐字节比较**,减少豁免面,更强地兑现 `docs/design/roadmap.md` (§5) 原则 2
  「层间逐字节差分是防投机错误静默错果的主防线」。

> **重要限定:hash 一致 ≠ `pairs` 序必然一致。** `pairs` 序还取决于 ① `hmask`(表的 node 段大小,由 rehash 算法 `luaH_resize` 决定)
> ② 冲突链顺序(Brent 变体的让位策略)③ 数组段与哈希段的遍历拼接顺序。**仅哈希算法一致不足以保证 `pairs` 全等**——
> 还需 rehash 算法、Brent 变体、遍历顺序都与 Lua 5.1 对齐(这些在 [01](./01-value-object-model.md) §5.2 已声明「对照 `ltable.c`,与差分基准逐字节一致」)。
> **选 JSHash 是「让 `pairs` 序可能一致」的必要不充分条件**;它把哈希这一环锁死与官方一致,把差分不一致的风险面缩小到 rehash/Brent/遍历这几环
> (那几环也都承诺对齐 Lua 5.1)。选 FNV-1a 则连哈希环都偏离,差分一致**几无可能**。故定稿 JSHash。

> **`pairs` 序是否要求逐字节一致是验收口径问题**(承 [01](./01-value-object-model.md) §8 与 [02](./02-bytecode-isa.md) 缺口):
> 最终由 [12-testing-difftest](./12-testing-difftest.md) 定。本文的职责是**把哈希环锁成与官方一致**,为「严格口径」留可能;
> 若 [12](./12-testing-difftest.md) 最终选「宽松口径」(`pairs` 输出排序后比较),JSHash 也无害(仍是良好分布的哈希)。**JSHash 是两种口径下的占优选择。**

**hash flooding 注意**:Lua 5.2+ 给 hash 加随机 seed 防 DoS([01](./01-value-object-model.md) 锁定 5.1,不引入)。望舒沿用 5.1 无 seed
(差分一致优先;嵌入式宿主负载非对抗性,DoS 风险低)。若未来宿主面对不可信脚本,可加 seed——但那会破坏与官方的哈希一致性(差分豁免),属权衡,记 §12 缺口。

### 9.4 写屏障接口(P1 空实现,为增量 GC 预留)

P1 STW **不需要写屏障**(§7.3:mark 期间 mutator 暂停,三色不变式自动成立)。但 [01](./01-value-object-model.md) §4 的 color 位、
`isCollectable` 区间([01](./01-value-object-model.md) §3.3/§7 不变式 6)**本就是为屏障设计的**。本文给出**接口占位**,P1 空实现,P3+ 增量/分代 GC 填充:

```go
// internal/gc —— 写屏障接口占位
//
// 语义(未来增量 GC):当把一个引用 child 写入已是 BLACK 的对象 parent 的某字段时,
// 三色不变式「黑对象不得指向白对象」可能被破坏(parent 已扫完不会再看 child,
// child 若是白会被误回收)。屏障修复之:或把 parent 重新标灰(back barrier),
// 或把 child 标灰(forward barrier)。
//
// P1:STW 无并发标记,parent 写入时要么 GC 没在跑(mutator 全程独占),
// 要么 GC 是同步原子的(在检查点一次跑完),不存在「黑指白且 mark 已略过」窗口 ⇒ 空实现。
func (c *Collector) writeBarrier(parent value.GCRef, child value.Value) {
    // P1: no-op.
    // P3+: if isBlack(parent) && isWhite(child) && c.incrementalMarking {
    //          c.markValue(child)            // forward barrier:把 child 标灰,纳入本轮
    //          // 或 makeGray(parent) 重扫
    //      }
}

// 屏障插桩点(P1 不调用,P3+ 在这些写操作后调 writeBarrier):
//   - SETTABLE / SETLIST:表槽写入(parent=table, child=value)
//   - SETUPVAL / upvalue 关闭:upvalue.value 写入
//   - SETGLOBAL:全局表槽写入
//   - setmetatable:metaRef 写入
//   凡「把一个可回收 child 存入一个 arena 对象 parent」的写,都是潜在屏障点。
```

**呼应 `docs/design/roadmap.md` (§2)「写屏障税」:** 四项税里的「裸指针写破坏并发 GC 三色不变式」指的是 **Go runtime 的** `gcWriteBarrier`
(写 Go 堆指针时编译器自动插的屏障)。望舒的 `writeBarrier` 是**我们自己的、arena 内的、逻辑层屏障**——
它操作的是 arena 内对象的 color 位,**完全不碰 Go 的 `runtime.gcWriteBarrier`**(那是 `docs/design/roadmap.md` (§6) 非目标:
「绝不 inline 复刻 `runtime.gcWriteBarrier`/`runtime.mallocgc` 等内部符号」)。因为 arena 内引用是 GCRef 整数(非 Go 指针),
写它们时 Go 编译器**根本不会**插 `gcWriteBarrier`(Go 只对 Go 指针写插屏障)——这正是 NaN-boxing + 偏移寻址绕开「写屏障税」的兑现:
**Go 的屏障税我们一分不付(没有 Go 指针写),自己的屏障(增量 GC 才需要)在 arena 内逻辑层自管。**

---

## 10. finalizer(`__gc`):full userdata 终结器

### 10.1 Lua 5.1 语义(核对参考实现)

只有 **full userdata** 可设 `__gc` 终结器([01](./01-value-object-model.md) §5.5;Lua 5.1 中 table 不支持 `__gc`,那是 5.2+,`docs/design/roadmap.md` (§6) 已排除)。语义:

- 带 `__gc` 的 userdata 不可达时**不立即回收**,而是放入**终结队列**;
- GC 周期**末尾**,对队列里每个 userdata 调其 `__gc(ud)`;
- **调用顺序 = 创建逆序**(Lua 5.1:后创建的先终结);
- 终结期间**停 GC 步**(防递归重入,保证顺序;Lua 的 `g->gcrunning=0`);
- **复活(resurrection)**:`__gc` 收到的 ud 及其可达对象在本轮被「复活」(必须存活以供终结器使用),
  内存通常下轮回收;若终结器把 ud 存到全局,则永久复活。

### 10.2 望舒实现

```go
// internal/gc —— 终结器支持
type Collector struct {
    // ...(§4.3 字段)
    finalizeList []value.GCRef  // 待终结 userdata(按需保持创建序;终结时逆序遍历)
    hasFinalizer map[value.GCRef]bool  // 已登记终结的 userdata;不能放进 GCHeader 的 flags(第 0 位各类型自用,第 1 到 3 位归回收器,§8.4 第 1 点)
}

// 登记:setmetatable(ud, mt) 且 mt.__gc 存在时,把 ud 标「需终结」并记入创建序。
func (c *Collector) markForFinalize(ud value.GCRef) { c.finalizeList = append(c.finalizeList, ud) }
```

GC 主流程(§8.2)的两个终结相关步骤:

1. **`separateFinalizers()`(mark 后、sweep 前)**:遍历 `finalizeList`,对其中 **mark 后仍是死白**(不可达)的 userdata:
   - 把它**从死白救出**——标记它**及其经 `__gc` 终结器可达的对象图**为存活(复活,防 sweep 回收它和它要用的数据);
   - 移入一个「本轮待运行终结器」子列表 `toRunFinalizers`(保持创建序);
   - 从 `finalizeList` 移除(已终结的不再二次终结——除非终结器把它再次 `setmetatable` 带 `__gc`,见 Lua 多次终结语义,P1 可选不支持重复登记)。
   仍可达的(未死)userdata 留在 `finalizeList` 等以后几轮。
2. **`runFinalizers()`(sweep 后)**:**逆序**遍历 `toRunFinalizers`,对每个调 `__gc(ud)`:
   - 在**安全点**调用(此刻 GC 已完成 mark+sweep,处于一致状态);
   - 调用期间**禁止再触发 GC**(置 `c.gcRunning=true` 或等价标志;实现里是 `Collector.collecting`,`Collect` 开头检查它直接返回,`MaybeCollect` 经 `Collect` 间接跳过,`SetHostTriggeredCollect` 打开时公开 API 返回前的 `HostSafepoint` 也检查它)——
     防终结器执行期间的安全点触发嵌套 GC 破坏顺序(对齐 Lua `GCTM` 停步语义);
   - 终结器是 host function(`__gc` 通常宿主用 C/Go 写),经 host 调用约定执行(§6.3);
   - 终结器抛错:Lua 5.1 用 `luaD_pcall` 保护,望舒同样**保护调用**(终结器错误不应崩 VM;记日志,见 [09-errors-pcall](./09-errors-pcall.md))。
   - 终结后该 userdata 的实际内存回收:**下一轮 GC**(本轮已复活;若终结器未永久持有,下轮成死白被回收)。

> **创建逆序的实现**:`finalizeList`/`toRunFinalizers` 按 `append` 顺序 = 创建/登记顺序;`runFinalizers` 从尾到头遍历即逆序。
> Lua 5.1 是创建逆序(5.3+ 改标记逆序,`docs/design/roadmap.md` (§6) 锁 5.1,用创建逆序)。

> **P1 范围裁剪**:full userdata + `__gc` 是嵌入 API 的能力,P1 stdlib 本身极少用(主要给宿主)。
> P1 可先实现「队列 + 逆序 + 停步 + 保护调用」骨架,**复活的可达图标记**(`separateFinalizers` 里标 ud 可达对象)
> 是正确性关键(否则终结器访问已回收数据),必须实现。多次终结(终结器复活后再登记)P1 可不支持(记 §11 缺口)。

> **stdlib 自己也开始建 userdata 了**(#205,2026-07-29):io 的三个标准流是**第一批在 `__gc` finalizer
> 之外创建的 userdata**——它们不带 `__gc`(标准流不需要关),但它们和别的对象一样必须进 sweep 链、必须被
> 记账。分配约定见 §2.1.1 与 [10](./10-stdlib.md) §10.2.1;它们没有登记进 `finalizeList`,所以本节这套
> 终结机制对它们不适用。

---

## 11. arena/对象布局与差分测试的关系

**核心论断:GC 不应改变可观察行为。** Lua 程序无法直接观察「对象在 arena 的哪个偏移」「何时被回收」「freelist 复用了哪块」——
这些是 VM 内部状态。同一程序在「频繁 GC」与「从不 GC」下,**可观察输出必须 byte-equal**(这本身是差分测试的一个维度:
同一 Proto 在不同 GC pacing 下输出一致)。但有**两个**内存层行为泄漏到可观察面,[12-testing-difftest](./12-testing-difftest.md) 必须处理:

1. **字符串 intern 哈希 → `pairs` 序**(§9.3 已详析):字符串键哈希值决定其在 node 段槽位,影响 `pairs`/`next` 遍历序。
   选 JSHash(§9.3)把哈希环锁死与官方一致,是为「`pairs` 序与官方/gopher-lua 一致」创造必要条件。
2. **表 rehash → `pairs` 序**:插入/删除触发 `luaH_resize`,重算 asize/hmask,键重新散布,`pairs` 序随之变([01](./01-value-object-model.md) §5.2)。
   rehash **时机**由插入历史决定(与 GC 无关),但 rehash **结果布局**须与 Lua 5.1 `ltable.c` 一致(已在 [01](./01-value-object-model.md) §5.2 声明对齐)。

**对 [12-testing-difftest](./12-testing-difftest.md) 的接口要求(本文提出,12 定稿):**

- **`pairs`/`next` 序的口径**:逐字节严格 vs 排序后比较。本文(§9.3)已把哈希环对齐官方,使「严格口径」有可能;
  最终口径由 12 在跑通差分后定。**无论哪种口径,JSHash + 对齐的 rehash/Brent 都是占优选择**。
- **GC 压力 fuzz**:打开 collector 的压力模式(每个安全点都 full GC,§8.3),反复跑同一程序,验证:
  ① 输出与「正常 pacing」byte-equal(GC 透明性);② 不崩溃(捕获「漏 push shadow stack(§6.3)/mark 漏扫字段(§5.2)」类 bug)。
  这是 §6.3 纪律、§5.2 完整性的**主要自动化防线**——这类 bug 在正常 pacing 下偶发难复现,高频 GC 下必现(漏 push 要求持有窗口里有安全点,
  §6.3 列了 host function 执行期间会收集的地方:调用了另一个 host function(返回之后检查一次,`collectgarbage` 是其中一种)或 `State.Collect` / `State.MaybeCollectNow`,回调的 Lua 函数自己执行到了安全点;
  它自己的分配只记账,`coroutine.create` / `coroutine.wrap` 除外,它在分配新协程之前检查一次,§7.1。回调是 Lua 函数、里面只有比较和算术时窗口里没有安全点,压力模式碰不到)。
- **finalizer 顺序**:`__gc` 调用序(创建逆序,§10)若被测试观察(终结器打印),须与 Lua 5.1 一致——属差分用例。

> 与 [01](./01-value-object-model.md) §8 / [02](./02-bytecode-isa.md) §10 的缺口呼应:`pairs` 是否逐字节一致是验收口径问题,
> 本文把「哈希算法」这一可控变量锁成与官方一致(§9.3 定稿 JSHash),把口径决策的剩余变量缩到 rehash/Brent/遍历顺序(均已声明对齐),交 [12](./12-testing-difftest.md) 最终决定。

---

## 12. 文档缺口 / 待决(记入 memory/doc-gaps)

- **compaction(对象搬迁)未做**:P1 不做堆压缩(§2.4/§3),大对象死后空间靠 LARGE freelist 合并相邻空闲块、首次适配复用。
  偏移寻址使 compaction 未来可行(搬迁后批量重写偏移),但**搬迁需更新所有 GCRef**(含开放 upvalue 定位、IC slot 缓存的槽索引)——
  代价与收益待 P3+ 增量 GC 一并评估。存活的大块夹在中间时，两侧的空闲块仍无法合并;#296 的两个探针在合并后 arena 都在
  几 MB 以内，更一般负载下的碎片程度还没有数据。
- **gray stack 在内存压力下的分配**:mark 用 Go slice gray stack(§5.3),极端内存压力(GC 自身要扩 gray stack)是隐患。
  Lua 5.1 用「对象内 gray 链」(复用对象字段串灰对象,零额外分配)规避。望舒 P1 用 slice 简单,但**未定**是否在 OOM 边界稳健;
  未来可切「gcnext 兼作 gray 链」(sweep 链与 gray 链分时复用同一字段)。记缺口。
- **多次终结(finalizer resurrection 再登记)**:§10 P1 可不支持「终结器复活对象后再次 `__gc`」。Lua 5.1 支持(可多次终结)。
  与差分一致性的关系:若测试用例依赖多次终结,P1 会差分失败——需评估真实负载是否触及(嵌入式宿主罕见),记缺口。
- **hash seed(防 hash flooding)与差分一致的冲突**:§9.3 沿用 Lua 5.1 无 seed 哈希(差分一致优先)。若未来宿主面对不可信脚本需防 DoS,
  加 seed 会破坏与官方哈希一致性(`pairs` 序偏离,差分需豁免)。这是「安全 vs 差分严格口径」的权衡,当前定「无 seed」,记决策待重估。
- **string table 冲突链放 Go 侧的内存账**:§9.1 决策 bucket 用 Go slice(`[][]GCRef`)而非侵入 String 对象。
  好处:不占 String 对象字段、不与 sweep 链冲突;代价:这部分索引内存在 Go 堆(随串数增长),且 rehash buckets 是 Go 侧操作。
  **未定**:超大字符串集(百万串)下 Go 侧 bucket 内存与 rehash 开销是否需改「侵入式 + arena 内链」。记缺口。
- **层边界 safepoint 的具体形式**:P1 只有解释器层，层边界退化为 VM↔host 边界，这一处已定：宿主函数返回后检查一次 GC
  (§7.1,#297)。「长时间纯计算不分配的循环如何周期 GC」——P1 靠分配点，无分配的死循环不会 GC(也无需，因没产生垃圾)。
  P3+ 跨层时 safepoint 形式(循环回跳(back edge)检查点 vs 调用边界,对齐 `docs/design/roadmap.md` (§2) 异步抢占税解法)在 [p3-wasm-tier](../p3-wasm-tier/03-memory-model.md) 定。
- **与 [05-interpreter-loop](./05-interpreter-loop.md) 的接口**:本文假设 05 提供「running thread 寄存器」「CallInfo 帧布局(mark 需知帧内哪些字是 Value)」
  「CONCAT/多步构造把中间结果写进寄存器槽(§7.2)」。05 尚未创建,这些接口**待 05 定稿后回填校验**。

---

## 13. 本文定稿速查(供 05/12 引用)

| 决策 | 定稿 | 依据 |
|---|---|---|
| **hash 算法** | **Lua 5.1 JSHash 分段采样**(§9.3),否决 FNV-1a | 差分一致性:把哈希环锁成与官方逐位一致,为 `pairs` 序严格口径创造必要条件 |
| **shadow stack 形式** | **二元**:Lua 执行现场「栈即根」(零登记)+ host 执行期「显式 push/pop handle」(§6.1) | 性能(热路径零开销)+ 易用性(host 的 `defer pop`);补 Go 精确栈扫描看不见 arena 引用的盲区 |
| **根集合** | **R1..R9**(§5.1):全局表 / registry / 主线程 / 活跃 thread / running 线程的栈+CallInfo / Proto 常量+源名 GCRef / shadow stack / 临时根 | 漏一类即误回收;R5 自动可达,R7 显式登记 |
| **STW 决策** | **P1 stop-the-world full GC**(§7.3),双白+三色+写屏障接口为 P3+ 增量预留(§4.3/§9.4) | 单 goroutine 解释器下 STW 天然无需停顿协调,正确性退化为单线程顺序逻辑 |
| **string table 性质** | **弱可达索引**(§9.2):不延长串的生命期,串死时从索引摘除(Lua 5.1 `GCSsweepstring` 语义);**非强根、非 Lua 弱表** | 核对 Lua 5.1 `lgc.c`/`lstring.c` |
| **GC pacing** | 分配量驱动,`threshold = live * 200%`(§8.3),P1 仅 full GC | 默认值与 Lua `LUAI_GCPAUSE=200` 相同,含义差 100(§8.3:这里与新分配量比较,官方与总量比较) |
| **写屏障** | P1 空实现占位(§9.4);不碰 Go `gcWriteBarrier`(`docs/design/roadmap.md` (§6) 非目标) | 我们自己的 arena 内逻辑屏障,增量 GC 才填充 |

---

相关:[01-value-object-model](./01-value-object-model.md)(脊柱:位布局/对象布局) ·
[02-bytecode-isa](./02-bytecode-isa.md)(分配类 opcode) ·
[05-interpreter-loop](./05-interpreter-loop.md)(safepoint 在循环何处 / CallInfo 帧布局 / CONCAT 中间结果写进寄存器槽) ·
[07-metatables-metamethods](./07-metatables-metamethods.md)(`__gc`/`__index` 等) ·
[09-errors-pcall](./09-errors-pcall.md)(终结器错误保护) ·
[10-stdlib](./10-stdlib.md)(host function 调用约定 + shadow stack 使用纪律) ·
[12-testing-difftest](./12-testing-difftest.md)(`pairs` 序口径 / GC 压力 fuzz) ·
[architecture](../architecture.md) · [value-representation](../../../llmdoc/architecture/value-representation.md) ·
[design-premises](../../../llmdoc/must/design-premises.md)
