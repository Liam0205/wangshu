# 文档缺口

> recorder 维护。记录已知但当前无法稳定成文的缺口。随实现/设计推进收敛。
> 项目状态:**P1 完整交付(M0-M14 + 收尾轮 + 测试加固轮 + 完整性补全轮 + 长稳承诺轮 + 外部审查修复轮 + 官方测试套与性能轮),P2+ 未开始**。早期「源文档只给概念未给 spec」类缺口已大半被 `docs/design/` 详细设计填补;「无代码可验证」类缺口已随 P1 交付解决;原「已知简化」清单已在收尾轮全部完成。

## 当前缺口

- **【已完成 2026-11-30，#400】方法名的常量下标放不进 RK 操作数时，方法调用查不到方法** — 一个函数的常量超过 256 个之后，排在后面的方法名要先装进寄存器；
  前端把它装进了 `SELF` 先要写接收者的那个寄存器，调用报 `attempt to call method '?' (a nil value)`，三种构建都有。现在前端先占住那个寄存器再给方法名取操作数。
  记录在 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 的 2026-11-30 一节。

- **【已完成 2026-12-02，#415】内层函数用到的全局变量名被登记进外层函数的常量表** — 外层自己的常量因此更早排到第 257 个之后，报错里的字段名、方法名变成 `'?'`，#400 也更容易碰到。
  现在名字只登记进写它的那个函数（官方 `singlevar` 的做法）。记录在同一份文档的 2026-12-02 一节。

- **【已完成 2026-11-30，#396】P4（arm64）：`x and y` 在 `x` 为假时结果寄存器没有被赋值** — arm64 的 TESTSET 发射不看 `C`，总在「为真」的分支里赋值；`and` 需要在「为假」的分支里赋值。
  默认阈值下就出现，只影响 arm64。现在与 amd64 一样按 `C` 决定。原有的 `and` / `or` 白盒测试只在 amd64 上构建；新加的差分测试没有架构限制。
  它与 #406 的修复一起合入：#406 之后字面量 `false` 作 `and` 的左操作数也生成 `C` 为 0 的 TESTSET（字面量的这一条由 P4 控制流图的规则处理，不经过 TESTSET 的发射代码），见 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) #406 一节的「升层」一条。

- **【已完成 2026-11-30，#401、#402、#403】前端有三处把放不进指令字段的值直接写了进去** — 数值 for 的循环体正好 131071 条指令时 `FORLOOP` 的偏移回绕，编译通过、循环体不执行；
  同一条跳转链上两个节点相隔超过 131071 条指令时（同一个循环里的两个 `break`、`and` / `or` 的操作数、很长的 `if` 后面接 `break`），链内的链接回绕，回绕的链接之后被读出来接着用就在 `wangshu.Compile` 里出 Go panic；
  一个函数里的函数字面量超过 262144 个时 `CLOSURE` 的下标回绕，创建出来的是别的函数。官方分别报 `control structure too long` 和 `constant table overflow`，现在望舒也报。
  没有 `else` 的 `if` 语句链接跳转的顺序也改成与官方相同，中间有很长的分支时两边在同一个长度上报错。
  记录在 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 的 2026-11-30 一节。

- **【已完成 2026-11-30，#406】布尔字面量作 `and` / `or` 的左操作数时取值与官方不同** — `((1 or false) and true) or false` 官方是 `true`，望舒是 `1`；`if a then end` 后面的 `local x = true or 1` 官方是 `true`，望舒拿到 `a` 的值。
  `goIfTrue` / `goIfFalse` 对布尔字面量只发一条 `JMP`，是 5.1.4 的写法；5.1.5 改成先装进寄存器再测试，现在望舒也是。同样的表达式作条件时走的分支修改前后相同。
  记录在 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 的 2026-11-30 一节。

- **【未定，要决定】条件整个就是字面量 `false` 的语句多两条指令，短循环量得到变慢** — #406 的修复之后 `repeat … until false`、`while false do`、`if false then` 与 `luac5.1` 一样先装进寄存器再测试；
  循环体最短的 `repeat … until false` 在解释器上慢 63%，P4 上慢 7%；循环体多两条加法的同一种循环在 P3 上慢 10%。见 [#413](https://github.com/Liam0205/wangshu/issues/413)。

- **【未定，要决定】很大的表构造式后面紧跟一条补出来的跳转时少一批元素，官方 5.1.5 有同样的缺陷** — 见 [#408](https://github.com/Liam0205/wangshu/issues/408)。

- **【未做，执行结果相同】前端生成的指令与 `luac5.1` 的几处不同** — 见 [#407](https://github.com/Liam0205/wangshu/issues/407)。看得见的后果有两种：个别上限差一两条指令（或者一项常量）；
  `not` 作用在常量上时不折叠，`((not true) or c) .. 'x'` 这类写法的报错文字里少了变量名（官方是 `attempt to concatenate local 'c'`，望舒不带名字）。
  多重赋值的最后一个值先进临时寄存器、for 循环体与循环变量同在一层块（`CLOSE` 的操作数不同）也登记在这个 issue 里。

- **【未做，测试】随机脚本生成器不生成方法调用，也不生成常量超过 256 个的函数** — `test/difftest/generator.go` 的 `generateScript` 里没有 `obj:name(...)` 这种写法，
  生成的函数用到的常量远少于 256 个，所以每晚的差分测试看不到「操作数放不进 RK」之后的字节码（#400 因此五个多月没有被发现）。给生成器加写法会改变每个种子生成的脚本，
  要与已有种子的重放办法一起考虑；现在这个维度只有 `TestDiff_MethodNameBeyondRKRange`、`TestSetListBatchOverflow` 和 `TestDiff_OperandLimits`（跳转偏移、常量和内层函数的个数在上限处）三个固定的测试在看。

- **【未做，优化】删除键时的 `BumpGen` 现在没有消费者依赖** — #338 之后删除不清键，键→槽位的映射在删除时不变；每个内联消费者都自己
  检查节点的值（[[design-claims-vs-codebase-physics]] §2.1 的消费者表）。保留这一次 bump 只是沿用以前的行为，代价是同一张表上所有
  内联缓存在每次删除之后失效一次。去掉它之前要把消费者表逐行重新核对一遍，并且用变异确认每一行的「slot != Nil」都有测试在看。

- **【已完成 2026-11-29，#348】弱表会清掉字符串键和字符串值** — `clearWeakTables` 判断条目时把弱侧的字符串标活、不算死
  （照官方 `cleartable` 的判断：每个有值条目的键；键没死再看值），字符串不再被清掉。记录在
  [P1 implementation-progress 的 2026-11-29 一节](../../docs/design/p1-interpreter/implementation-progress.md)，机制在
  [06 §8.4](../../docs/design/p1-interpreter/06-memory-gc.md) 第 2 点。

- **【未定，要决定】回收被 Go panic 打断之后，下一次回收会释放仍然可达的对象** — 要先有别的缺陷让回收中途 panic；被打断的一轮留下的对象颜色让下一轮把它们当成已经处理过。
  与「内部 panic 之后 State 还能不能用」是同一件事。见 [#409](https://github.com/Liam0205/wangshu/issues/409)。

- **【未做，登记】回收器的三个工作列表（`gray`、`weakList`、`deadKeyList`）的底层数组从不释放** — 只有记节点的列表有释放规则（06 §8.4）；其余三个留在历史最高点。
  见 [#414](https://github.com/Liam0205/wangshu/issues/414)。

- **【未做，登记】终结器里新建的对象下一轮回收不被扫描** — 现在没有入口能登记终结器，脚本走不到；接上 userdata 的 `__gc` 之前要先修。
  见 [#385](https://github.com/Liam0205/wangshu/issues/385)。

- **【未做，登记】`io` 表不再引用标准输入输出的句柄之后，句柄和它们的元表在官方还活着，望舒没有了** — 官方把两个句柄另存在 io 函数共用的环境表里、把句柄的元表存在注册表里，望舒各只有一份引用。
  脚本给 `io` 表设弱值或者把句柄从 `io` 表里拿掉、再用弱引用去看时看得到。见 [#426](https://github.com/Liam0205/wangshu/issues/426)。

- **【未修，产品缺陷】`Program.Call` 挂载的 `arena` 全局丢掉之后，同一个 `Arena` 不再挂载** — `ResetGlobalsToBaseline`、脚本写 `arena = nil`、弱的全局表加回收都会让它丢掉；两个 `Arena` 交替使用时读到另一个的数据。
  见 [#428](https://github.com/Liam0205/wangshu/issues/428)。

- **【已完成 2026-11-29，#367】弱表模式在 `setmetatable` 时缓存** — 回收器每轮回收读一次元表的 `__mode`，不再在 `setmetatable` 时记进表自己的表头。
  记录在 [P1 implementation-progress 的 2026-11-29 一节](../../docs/design/p1-interpreter/implementation-progress.md)，机制在 06 §8.4 第 1 点。`__mode` 里带 `\0` 时与官方的差别没有动，仍在 [#355](https://github.com/Liam0205/wangshu/issues/355) 里。

- **【未做，不影响结果】过时的注释、由过时说法而来的保守限制，和一处走不到内联路径的常量键** —
  `internal/gibbous/jit` 下 arm64 和 amd64 两边都有注释把已经启用的路径写成尚未启用，或者列出实际没有发出的检查（`arch_arm64.go`、`arm64/pj4_template.go`、
  `amd64/emitter_pj4.go`、`compiler.go`、`peroptranslator` 的两个 emit 文件）；`peroptranslator/emit_arm64.go` 里有两项检查都叫 Guard 4，
  而 [[design-claims-vs-codebase-physics]] §2.1 引用了这个编号；
  另有一条让 arm64 编码函数在偏移放不下时 panic 的加固建议。位置清单在
  [#361](https://github.com/Liam0205/wangshu/issues/361) 的正文和评论里。P3 里「字符串常量在编译期是 Nil 占位」的说法已经不成立，由它而来的两处限制
  （函数里有装载字符串常量的 LOADK 就不升层、SETTABLE 写入字符串常量时走助手）可以去掉（[#365](https://github.com/Liam0205/wangshu/issues/365)）。
  P4 取常量键时不把 -0 换成 +0，常量键是 -0 的哈希访问永远走慢路径，结果正确（[#366](https://github.com/Liam0205/wangshu/issues/366)）。

- **【未修，过时的说明和测试】「逐个 `SetIndex` 建表是 O(N²)」** — `NewArrayTable` 的 godoc、`embedding-contract.md` 和 `test/api/table_preallocate_test.go` 里的这个说法与实测不符，
  两个 `FixesQuadraticBuild` 测试在预留失效时也通过。见 [#374](https://github.com/Liam0205/wangshu/issues/374)。

- **【已完成 2026-11-28，#363】`Table.Preallocate` 扩大数组部分时不迁移哈希部分里的整数键** — 扩大数组部分改走 `growArray`（`internal/crescent/rawtable.go`）：换一块更大的数组，
  哈希部分里落进新范围的整数键把值搬进数组部分，原节点变成已删除，其余节点不动，正在进行的遍历不报错、会结束（会看到什么写在 `Table.Preallocate` 的 godoc 里）。`test/api` 的 `TestPreallocate_*` 和
  `internal/crescent` 的 `TestGrowArray_*` 固定。复盘 [[2026-11-28-issue363-preallocate-in-place]]。

- **【已完成 2026-11-28，#362 / #364】表被回收、地址被新表重用之后，内联路径认错表** — P3 的 GETTABLE / SETTABLE / SELF 内联路径和解释器的内联缓存按「地址相同、gen 相同」认表，
  原来那张表被回收之后，新建的表可以落在同一个地址上、gen 也相同。P3 的三条内联路径现在检查固化的下标在拿到的这张表之内，哈希部分还比对节点里的键；
  解释器命中哈希部分之前确认下标在表内。记录在 [P3 implementation-progress §15](../../docs/design/p3-wasm-tier/implementation-progress.md) 和
  [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 的 #364 一节。

- **【已完成 2026-11-29，#372、#380、#381】P4：调用点把一个值认成另一个函数** — 三处：内联的数学内建函数按闭包的地址认函数，闭包被回收、
  地址被重用之后仍然执行原来的内建函数（现在闭包被释放时通知调用点忘掉它）；普通调用的快路径比较原型编号，编号相同的宿主函数被当成那个 Lua 函数，
  报内部错误或者进程崩溃（现在先看闭包头的宿主标志位）；函数体只有一条方法调用的模板不看方法是什么，宿主函数、带 `__call` 的表和不能调用的值都出错
  （现在这几种走通用调用）。记录在 [P4 implementation-progress §31](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【已完成 2026-12-02，#418】P4：调用点成功调用过带 `__call` 的值之后被登记成 0 号原型** — 宿主对不是函数的被调用者给不出描述（返回 0），调用成功之后这个 0 被当成
  「0 号原型、0 个形参」登记；之后不带实参调用 0 号原型的函数时经段间直接调用进入它，形参读到调用方栈上的旧值，默认阈值下出现。现在收到 0 不登记。记录在同一节 §31.4。

- **【已完成 2026-12-02，#419】P4：函数体只有一条「返回方法调用」的函数升层后，这次调用不是尾调用** — 专用模板的编译产物没有带上尾调用标记，执行时按普通调用加返回处理；
  返回值正确，`error(msg, 2)` 的位置、栈回溯、`debug.getinfo` 与官方不同，默认阈值下出现。记录在同一节 §31.5。
  带上标记之后这次调用经宿主的 `TailCall`，它原来把被调函数一律交给解释器（master 上升层函数里的每一种 Lua 尾调用都是这样）；现在被调函数有原生翻译器的编译产物、函数体里有循环、
  Go 的嵌套深度在再进入水位之下时，直接在换好的帧上执行它的原生代码。量过的七段「被调函数是一个几千圈或者 20 圈的循环」的脚本里，四段比 master 快到 1.9 到 4.6 倍，三段与 master 相同；循环只转两圈、两个这样的方法互相尾调用成链的一段比 master 慢 4% 到 5%（转 4 圈快 4%，转 8 圈快 21%）；
  被调函数很短、不由原生翻译器编译的三段比只带上标记时高 0.4% 到 3.8%（六次测量，范围每次都重叠）。表在 §31.5。
  没有循环的被调函数照旧由解释器执行：只有一个分支的短函数改由原生代码执行会比 master 慢 3.5% 到 30%（§31.5 量过的五段）。代价是函数体很长而没有循环的被调函数得不到原生代码
  （量过的一组里，函数体 21 条指令以上时由原生代码执行会快 11% 到 22%），记在 [#425](https://github.com/Liam0205/wangshu/issues/425) 的评论里。

- **【已完成 2026-12-06，#427】P4：函数尾调用自己时编译后的循环不记尾调用层数** — 原生翻译器把自身尾调用编译成段内的循环，不经宿主，帧里记的「换掉过几帧」和尾调用标记没有人更新；
  函数里调用到的东西往上看，`debug.getinfo` 的尾调用层比官方少，`error(msg, level)` 多出位置，master 上就有。现在循环自己给这一帧记层数（到 31 为止）并置标记，两个架构都改了。记录在同一节 §31.5。

- **【未做，优化】P4：只有一两条指令的短函数、函数体只有一次调用的包装函数升层之后比不升层慢** — 量过的七段脚本慢 16% 到 91%，master 上就有。
  短函数被免除了长度下限，却由形状模板编译，成不了段间直接调用的目标，每次调用都经宿主；包装函数每执行一次是一次进入加一次经宿主的调用。
  登记在 [#425](https://github.com/Liam0205/wangshu/issues/425)。

- **【未做，等维护者决定】尾调用链超过 31 层之后 `debug.getinfo` 数到的层数不再增长** — `callInfo` 的 `tailDepth` 是 5 位、饱和；官方每次尾调用多一层。解释器和 P3、P4 相同。
  登记在 [#424](https://github.com/Liam0205/wangshu/issues/424)。

- **【已完成 2026-11-29，#384】P4：帧建立内联的模板写到 CallInfo 段外** — 函数体只有一条方法调用的函数在帧深度等于 CallInfo 段容量（初始 64 帧）时执行，
  升层代码往段外写五个字，写坏 arena 里排在段后面的对象；默认阈值、只用公开 API 就能碰到（方法递归调用回这个函数 33 层时报内部 panic）。
  现在 `enterLuaFrame` 始终在新帧上面再留出一帧。记录在 [P4 implementation-progress §32](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【未做，优化】P4：#380 的检查让每个调用点的生成代码长 12 字节，量过的脚本里一部分慢 0.3% 到 3.6%** — 先量的十二段脚本里六段修改前后的范围分开，慢 1.6% 到 3.6%
  （递归 150 层的三段，三个参数的二叉递归两段，多带一个参数的 fib），另外六段重叠。后来量的循环里的调用：每圈一次内联的 `math.sqrt(i)` 慢 0.8%（范围分开），每圈经段间直接调用一个 Lua 函数的慢 0.3%，每圈调一次普通宿主函数（`math.sin`、`math.cos`、`math.fmod`）的三段中位数高 0.4% 到 0.7%、范围与修改前重叠，没有那 12 字节的对照上也高 0.3% 到 0.5%。先量的那六段递归脚本上把检查换成同样长度的空指令一样慢，代价跟着代码长度走，不是检查本身（循环的几段里，`math.sqrt` 一段空指令更慢，段间直接调用一段的代价是检查本身的）；
  四个参数的二叉递归两段和三个参数的另一种二叉递归一段慢 0.7% 到 1.2%，换成同样长度的空指令之后两段不慢、一段慢 0.5%（范围与修改前后都重叠），差出来的那一部分是检查本身的代价。具体机制没有查，arm64 上没有量。登记在 [#398](https://github.com/Liam0205/wangshu/issues/398)，数字在 [P4 implementation-progress §31.1](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【未做，不影响结果】P4：帧建立内联的模板里写帧和帧深度加减已经没有使用者** — #381 的修复之后宿主一侧不读模板写的那个帧，
  模板的写帧、加一、减一和宿主一侧配平的两步可以一起去掉。见 [#386](https://github.com/Liam0205/wangshu/issues/386)。

- **【已完成 2026-11-30，#388】P4：原生的 `==` / `~=` 对两张表、两个 userdata 不查 `__eq`** — 两个架构的内联 EQ 按位比较，位不同就判为不相等；
  升层之后的函数里比较两个带 `__eq` 的不同对象，结果是不相等，默认阈值下就出现。现在两个操作数都是表或都是 userdata、两个都有元表时交给宿主的比较函数。
  记录在 [P4 implementation-progress §33](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【已完成 2026-11-30，#389、#390、#391】元方法的三处查找和调用与官方不同** — `==` 对两个 userdata 不查 `__eq`、`__eq` 不是函数时被当成没有；
  算术元方法的处理器是带 `__call` 的表时报错；`#userdata` 不调用 `__len`。三处在默认构建中都能出现。解释器和 P3、P4 的宿主助手共用 `__eq` 和算术元方法的相关实现。`__len` 的类型判断分别在解释器和宿主助手中实现，两处都用 `metaFieldOfValue` 查找处理器，再用 `callMetaHandler` 调用。
  规则在 [07](../../docs/design/p1-interpreter/07-metatables-metamethods.md) §2.4、§7、§9.1，记录在 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 2026-11-30 一节。

- **【已完成 2026-11-30，#410】字符串的元表没有 `__index` 时取下标返回 nil** — `getmetatable("").__index = nil` 之后 `s.y` 返回 nil，官方报 `attempt to index`。
  `indexWithMeta` 字符串那一支查不到处理器时现在报错，与 userdata 一支相同。三种构建都有，master 上就有。
  记录在 [P1 implementation-progress](../../docs/design/p1-interpreter/implementation-progress.md) 2026-11-30 一节。

- **【已完成 2026-11-30，#396】P4（arm64）：`x and y` 在 `x` 为假时结果寄存器没有被赋值** — arm64 的 TESTSET 发射不看 `C`，总在「为真」的分支里赋值；`and` 需要在「为假」的分支里赋值。
  默认阈值下就出现，只影响 arm64。现在与 amd64 一样按 `C` 决定。原有的 `and` / `or` 白盒测试只在 amd64 上构建；新加的差分测试没有架构限制。
  记录在 [P4 implementation-progress §34](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【未做，只影响耗时】P4：同类型对象的元方法比较开销** — 比较两张不同的表或两个不同的 userdata 时，如果双方都有元表，原生代码每次执行 `==` 都要回到宿主查询 `__eq`，
  元表里没有 `__eq` 时也是。比较直接写在循环里时，量过的三段里两段比解释器慢一成上下（循环体只有这一个比较的内核 200 万次 11 ms 变成 111 ms，解释器 100 ms），一段（在 64 个实例里线性查找）比解释器低 10%；写在被循环调用的小函数里时每次还要把整个调用退回去重做，比解释器慢四成（200 万次 23 ms 变成 323 ms，解释器 228 ms）。只有一个操作数有元表的比较留在原生代码里。
  要留在原生代码里，需要一个随元表的写入失效的「没有 `__eq`」标记。
  见 [#392](https://github.com/Liam0205/wangshu/issues/392)。

- **【未做，只影响耗时】P4：原生 `==` 比较两张不同的表要读对象头** — #388 的修复之后，两张不同的表（或两个 userdata）之间的 `==` 先读第一个操作数的对象头看有没有元表，两张都没有元表时也要读。
  对象在缓存里时，量过的六段脚本里五段每次比较多 0.16 到 0.9 纳秒（另一段，八个值两两比较，是 0.03 纳秒），这不是上限（独立审查另写的一段，300 张表、循环体是三次读表加两次比较，量到 1.07 纳秒，比等长对照高 23%）；对象多到不在缓存里、循环自己又不读它们时每次是一次缓存未命中：100 万张表打乱顺序之后按身份查找，1500 万次比较从 50 ms 变成 325 ms（解释器 2090 ms）；
  同样的列表按分配顺序排是 50 ms 变成 56 ms，3 万张打乱是 50 ms 变成 65 ms。量的只有这一段脚本。#392 的标记管不到它。
  见 [#432](https://github.com/Liam0205/wangshu/issues/432)。

- **【未改，只是文档】07 §11、09 的错误表和 10 §3.3 对 `__tostring` 返回非字符串、`string.format` 的 `%s` 的说法与代码和 `lua5.1` 不符** — 代码与官方相同，见 [#433](https://github.com/Liam0205/wangshu/issues/433)。

- **【未修，产品缺陷】`loadstring` 得到的函数丢掉之后，它的字符串常量不回收** — 每个 State 把加载过的每个代码块的字符串常量作为回收器的根
  （06 §5.1 的 R6），函数全部不可达之后这一项也不摘掉。常量各不相同的代码块反复加载时，占用随加载次数增长。脚本能观察到的差别
  （弱表里以这种字符串作键的条目被清掉之后 `next` 仍然成功）随 #338 登记在 README 的差异表里；同一行还登记了另一种望舒独有的引用
  （别的表里赋 nil 删掉的键由节点保活，来自 #352 的取舍），修掉 #359 不会让那一种消失。见
  [#359](https://github.com/Liam0205/wangshu/issues/359)。

- **【未定，要决定】PW10 留下的原型字段缓存和 `fastCallHits` 镜像字没有读它们的代码** — 两处都是为「在 Wasm 里建被调函数的帧」准备的，翻译器从来没有发射过读它们的代码；
  原型字段缓存每次加载都要维护（#420 出在这里）。留着还是去掉见 [#421](https://github.com/Liam0205/wangshu/issues/421)。

- **【未做，等维护者决定】每个升层的函数在 Go 堆上留几十 KB** — P4 约 67 KB（每个 `JITContext` 一块 64 KiB 的 spill stack），P3 约 30 KB（没有拆开量），
  都不在 `MaxArenaBytes` 和 `collectgarbage("count")` 里。量的是一种带小循环的函数。见 [#430](https://github.com/Liam0205/wangshu/issues/430)。

- **【未做，等维护者决定】已删除的字符串键被保活到节点被接管或者表 rehash** — #338 的修复让删除的键留在节点里，回收器对赋 nil 留下的字符串键照常标记（回收器清掉的弱表条目不保活，弱值缓存不受影响），
  换来的是回收本身不改变已删除的字符串键能不能找回它的节点（`next(t, k)`、「删除、回收、再写回」）；放过对象键的表不在此列（不论对象键是在删除之前还是之后插入的、后来有没有删掉），
  对象键按地址取哈希，布局本来就随回收时机变化；回收器清掉过条目的表也不在此列（弱表，以及后来变成强表的），被清掉的条目成了已删除的节点，
  之后插入的键落在哪里随回收时机变化（官方也一样）。代价是内存：原地清空之后闲置的表不释放它放过
  的字符串键（10 万个约 105 字节的键，官方清空后剩 5402KB，望舒仍是 15584KB）。三种做法（保持现状、与官方一致不保活、保活但更积极地
  rehash）的利弊写在 [#352](https://github.com/Liam0205/wangshu/issues/352)。

- **【未做，等维护者决定】哈希部分的遍历顺序与官方不同，键集合确定的表也是** — 12 §4.1 定的口径是键集合确定时逐字节比较，理由是 node
  布局应当与官方一致；实测 20 个字符串键、6 个非整数键、混合键三种表的顺序都不同。已经看到的实现差别有两处（rehash 取的哈希部分大小比
  官方多留一个空位；重新插入的顺序相反），各自贡献多少没有验证。差分 fuzz 用排序遍历，看不到。#338 之后布局还决定另一件事：
  删除一个键、又插入了别的键之后，`next(t, 已删除的键)` 报不报错（节点被接管或被 rehash 丢掉就报错），两边可能不同，两个方向都有；
  `test/difftest` 的 `TestDiff_NextOnRemovedKeyAfterStores` 的前三段固定了这一点。同一个 issue 里还记着一处与 `ltable.c` 的不同：官方的
  `luaH_set` 给「赋 nil 的不存在的键」和「被 `__newindex` 接走的赋值」也建节点（之后 `next` 认得这个键，建节点还可能引起 rehash），
  望舒不建；同一个测试的后三段固定了它。布局还决定数组部分的大小，所以有空洞的表的 `#t`、对落在数组部分范围内的整数键调用 `next`
  的结果也可能与官方不同（例子在 issue 的评论里）。见
  [#349](https://github.com/Liam0205/wangshu/issues/349)。

- **【未修，产品缺陷】多值展开构造的表里有 nil 时，`#t` 和 `unpack(t)` 可能与官方不同** — 表构造式以多值展开结尾
  （`{...}`、`{f()}`、`{1, f()}`），展开出来的值里有 nil 时（不论最后一个值是不是 nil），`#t`、`table.getn(t)` 和
  `unpack(t)` 给出的个数可能与官方不同：多数情况比官方小，也有比官方大的，还有一部分输入两侧恰好相同（例如
  `1, nil, nil`、`1, 2, nil, 4`）。最后一个值不是 nil 时，官方的结果是值的总个数。`local args = {...}` 之后
  `f(unpack(args))` 传出去的参数个数因此可能不对。值里没有 nil 时两侧相同；写死个数的字面量实测不受影响。
  原因是 `doSetList` 逐个写入，没有像官方 `OP_SETLIST` 那样先把数组段一次开到最终大小；个数取到栈顶为止的写法里，
  值中间可以有 nil，nil 之后的值可能落进哈希段，两侧求长度时找到的边界就不一样。差分 fuzz 能直接看到。见
  [#342](https://github.com/Liam0205/wangshu/issues/342)。
  修复已经写好（照官方移植 `OP_SETLIST` 先开数组部分、`unbound_search`、`lastlistfield`），没有合入：带空洞的表里有一部分原来碰巧与官方相同、改完之后不同
  （6000 段随机脚本里与官方不同的从 2161 段降到 642 段，其中 79 段是修改前相同的），要不要接受等维护者决定，三个选择和数字在 issue 的评论里。

- **【未修，产品缺陷】表构造式预分配的哈希部分第一次冲突就 rehash** — `object.AllocTable` 把 `lastfree` 初始化成 0，`findFreeNode` 一个节点也不看，
  `NEWTABLE` 预分配的哈希部分只放得下各自落在主位置上的键。带整数键记录字段的构造式因此在构造期间 rehash，数组部分的大小与官方不同，`#t` 也就可能不同。
  单独改这一行不行：与官方不同的构造式总数变少，但有一部分原来相同的变得不同，要排在 #342 的修复之后（两个都改之后，量过的两组构造式的 `#t` 与官方全部相同，第二组的 `unpack` 个数也相同；遍历顺序仍然不同，那是 #349）。
  测量在 issue 的评论里。见 [#358](https://github.com/Liam0205/wangshu/issues/358)。

- **【已完成 2026-11-29，#357】P3 升层后，循环里步数预算用完或 context 取消时报错的行号不同** — 跳回开头处的检查交给宿主的 pc 改成
  解释器检查预算的那条指令：数值 for 取 FORLOOP，泛型 for 取 TFORLOOP 后面的 JMP，`while` / `repeat` 取向后的 JMP。泛型 for 的循环体以 if 语句
  结尾时原来也不同，一并修了。修好的是「每次迭代只有一个检查位置」的循环，升层代码在这种循环里停下时报错与解释器逐字相同（循环在预算用完之后不久就结束时，升层代码到下一次检查才停，那时已经离开这个循环）；循环里有多个检查位置时
  （嵌套循环、分支逐次交替的 `while`、循环体里有 Lua 调用、迭代器是 Lua 函数的泛型 for），升层代码每用完一批配额才检查一次，可能与解释器停在不同的检查位置、报不同的行，
  P3、P4 都是这样，属于配额粒度的范围。记录在 [P3 implementation-progress §16](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-29，#382】P3 升层后，闭包的伪指令被当成指令执行，0 号寄存器被改掉** — `CLOSURE` 后面描述捕获的那几个字是数据。
  两种情况下翻译器把这些字当成指令发射，执行了 `R(0) := R(B)` 或 `R(0) := Upval[B]`：伪指令正好落在基本块末尾，这时只有最后一个字被执行（例如闭包赋给局部变量、是 `if` 最后一个分支或 for 循环体的最后一条语句，
  闭包是 `and` / `or` 表达式的最后一个操作数、跳过它的短路跳转直接落在它后面，把闭包赋给局部变量的语句后面紧跟 `while` 循环或者会跳回的 `repeat` 循环；一种写法符不符合要看前端生成的指令）；`CLOSURE` 前面紧挨着一条不跳过下一条指令的 `LOADBOOL`，这时这些字逐个被执行（`local done = false` 后面接一个捕获了变量的局部函数；两种情况同时出现时也是逐个执行）。
  翻译器不报错，被改掉的 0 号寄存器（第一个参数；没有参数时是第一个局部变量或者数值 for 的内部下标）后面用到时，结果或者报错与解释器不同；默认阈值下就会出现。现在以伪指令结尾的块直接走到后继，不跳过的 `LOADBOOL` 不再结束基本块，
  基本块边界落在伪指令中间的函数不翻译。记录在 [P3 implementation-progress §17](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-30，#387】P3 升层调用返回之后，宿主回调把帧建在调用方的寄存器中间** — 升层的被调函数在 Wasm 里撤销自己的帧，调用方把栈顶写回线性内存里的栈顶字，
  Go 一侧的 `th.top` 没有跟着变；之后元方法或者泛型 for 的迭代器调用从 `th.top` 起建帧，盖掉调用方还活着的局部变量，默认阈值下就出现。
  调用方接下来的调用要扩大值栈时，`th.top` 以上的寄存器也不被复制到新的栈段。
  现在 P3 构建里宿主助手入口的同步（`syncCurFromSeg`）每次都把栈顶从栈顶字读回来。记录在 [P3 implementation-progress §18](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-30，#393】P3 升层的被调函数以 Lua 尾调用结束之后，调用方的寄存器全部错位** — 调用方经 `call_indirect` 进入被调函数，返回之后从中转字读回自己的寄存器基址；
  尾调用链由解释器执行完，解释器的返回不写中转字，调用方读到的是被调函数的基址，默认阈值下就出现。现在 `TailCall` 助手在链执行完之后写中转字。
  记录在 [P3 implementation-progress §19.1](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-30，#394】P3 升层代码里的元方法让值栈搬了位置之后，升层代码继续按旧位置读写寄存器** — Wasm 一侧把寄存器基址放在局部变量里，只有 `CALL` 和继续循环的 `TFORLOOP` 在助手返回之后刷新它；
  算术、取负、连接、比较、表读写、全局变量读写、方法查找的助手调用的元方法让值栈换了栈段之后，升层代码用的还是旧地址，默认阈值下就出现；泛型 for 的迭代器在结束循环的那一次调用里让值栈搬位置也一样。
  现在这些助手把这一帧寄存器现在的地址作为返回值交给 Wasm 一侧，Wasm 一侧每次都用它作基址；泛型 for 结束时经中转字读。记录在 [P3 implementation-progress §19.2](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-30，#395】P3 循环跳回处的检查点助手不先同步 Go 一侧的帧深度和栈顶** — 它触发的回收如果执行 Lua 写的终结器，终结器的帧会建在调用方的寄存器中间。
  现在没有入口能登记终结器，脚本走不到；助手已经改成先同步。`NewTable`、`SetList`、`Closure` 三个助手末尾的回收执行的终结器让值栈搬位置时，升层代码同样从助手的返回值拿到新的基址。
  记录在 [P3 implementation-progress §19.3](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **【已完成 2026-11-30，#399】P3 升层函数在自己的助手返回之前被再次进入时结果错误或报内部错误** — 元方法的处理函数、泛型 for 的迭代器里又调用同一个升层函数，
  或者共享表（8192 个槽位）占满之后没有槽位的函数直接递归，默认阈值下就出现。原因是 `p3Code.Run` 每次都用同一个 wazero `Function`，它在上一次调用返回之前不能再被调用。
  现在每一层嵌套各用一个，最外层返回时只留 64 个。记录在 [P3 implementation-progress §20](../../docs/design/p3-wasm-tier/implementation-progress.md)。

- **P3 共享表占满之后，没有槽位的函数递归时每一层都嵌套一次 `Run`，再进入的水位管不到** — 结果正确，19000 层约 110 ms（解释器 5 ms），每层一个各占一段栈的 wazero `Function`。
  登记在 [#417](https://github.com/Liam0205/wangshu/issues/417)。

- **【未修，产品缺陷】P3 升层的循环执行当中，宿主函数启用步数预算或者换上已取消的 context，这个循环看不到** — 循环配额字只在进入升层代码和配额用完时装填，
  `SetStepBudget`、`SetContext` 不动它；循环开始之前就启用的预算和 context 不受影响。登记在 [#431](https://github.com/Liam0205/wangshu/issues/431)。

- **【未改，待决定】接近调用深度上限时与官方的层数不同** — 望舒的 Lua 调用深度上限是固定的 20000；官方在一个从没有溢出过的 State 上第一次溢出发生在 CallInfo 用到 16384 个的时候（数组翻倍会超过 20000），溢出过一次之后才是 20000 上下。
  所以递归 16380 到 19990 层的脚本在官方上第一次报 `stack overflow`，望舒各种构建都成功。见 [#397](https://github.com/Liam0205/wangshu/issues/397)。

- **【未修】P4 不原生翻译「`LOADBOOL` 后面紧跟捕获了变量的闭包」的函数** — P4 划分基本块时对每条 `LOADBOOL` 都把后面两个字记成块的开头，
  `local done = false` 后面接闭包时有一个块从伪指令开始，`AnalyzeNative` 拒绝这样的函数。结果正确；arm64 上这类函数留在解释器里，amd64 上其中一部分经逐指令重放执行（`local done = false` 这种），其余留在解释器里（`local less = a < b` 这种）。
  见 [#383](https://github.com/Liam0205/wangshu/issues/383)。

- **【未修】`make test-trace` 在 master 上不能通过** — trace 构建（`-tags wangshu_trace`）的全仓测试有两个包共 16 个测试失败：
  `test/language` 的零分配断言在这种构建下不成立；`test/regression` 里抓取脚本标准输出的测试抓到了跟踪行。CI 和 `make all`
  都不执行这个目标。全仓跑一次的输出约 10 GB，不要重定向到空间有限的地方。见
  [#341](https://github.com/Liam0205/wangshu/issues/341)。

- **【未做，等维护者决定】lint 只在默认构建标签下执行** — `make lint` 和 CI 的 lint 任务不带构建标签，带 `wangshu_p3` /
  `wangshu_p4` 约束的文件没有被检查过；只在 arm64 下编译的文件在 amd64 上带标签也检查不到。带标签、关掉条数上限各跑一遍
  的结果（golangci-lint 默认每个 linter 只报 50 条，不关上限看到的数偏小）和需要决定的事，见
  [#340](https://github.com/Liam0205/wangshu/issues/340)。

- **【未做，等维护者决定】标准库提供面没有达到「对齐 gopher-lua」的设计目标，三层开关没有实现** — 2026-06-11 评审决定
  「默认面 = gopher-lua 的 OpenLibs 提供面（os 默认完整，含 execute / exit）+ LibsSafe / Libs / Exclude 三层开关」
  （`decisions/2026-06-11-design-review-decisions.md` 第 6 项）。现状（2026-11-25 逐个名字核对，#329）：
  `require` / `module` / `package`、`os.execute` / `exit` / `remove` / `rename` / `tmpname` / `setlocale`、
  `io.open` / `popen` / `tmpfile` / `close` / `flush` / `input` / `output` / `type` 都没有注册；三层开关没有实现，
  宿主能用的开关只有 `Options.AllowFileLoad` 和 `Options.HideFileLoaders`。README、设计文档 10 / 11 / 12 和
  [[embedding-contract]] 写的都是这个现状。逐个名字的清单是 `test/difftest/corners_test.go` 的 `stdlibAbsent`
  （`TestDiff_StdlibNames` 对着 lua5.1 检查，`TestStdlibAbsentIsInREADME` 检查 README）。差分 fuzz 的 prelude 不裁剪文件句柄的
  元表，所以 `io.stdout:setvbuf(...)`、`io.stdout.seek`、句柄元表的 `__gc` 在 `FuzzOracleDiff` 里两侧不同（现有语料里没有
  `io.stdout`，nightly 还没有报过；见该 issue 2026-11-26 的评论）。哪些要补、`os.exit` 取什么语义、开关要不要做，见
  [#330](https://github.com/Liam0205/wangshu/issues/330)。

- **【未做，等维护者决定】`engineering.md` §1 的 Makefile 片段与真实的 Makefile 不一致** — 片段里 `all:` 的依赖是
  `test fuzz conformance difftest bench-test`，真实的是 `build-all test-all fuzz-all conformance difftest-all`；片段只有 12 个
  目标的规则，真实的有 46 个，按构建分的目标和 `check-readme` 的规则都不在片段里；`.PHONY` 里还留着已经不存在的 `race`；
  下面的说明写「七件套」，`all:` 实际有 9 个依赖。片段是逐行保持一致还是只作示意，见
  [#344](https://github.com/Liam0205/wangshu/issues/344)。

- **【未做，等维护者决定】`10-stdlib.md` 的逐函数表格和 §14 总表没有常驻检查** — 它们是「望舒提供哪些函数」的手工副本。
  有测试约束的是实际注册的名字（`TestDiff_StdlibNames`）、README 的「不提供」表（`TestStdlibAbsentIsInREADME`）和登记
  理由（`TestStdlibAbsentReasonsResolve`）；设计文档的表格不在其中。2026-11-26 用临时脚本机械核对过一次，当时不一致为 0。
  要不要加检查或者删掉总表，见 [#332](https://github.com/Liam0205/wangshu/issues/332)。

- **【未做】`p4Corpus` 有 12 个出错路径用例升了层却从未进入原生码** — 内核直接放在 `pcall` 下面，而被宿主函数调用的
  Lua 函数固定由解释器执行。2026-11-26 用 `State.GibbousEntries()` 扫出来的；把它们临时改写成经包装函数调用之后结果与
  解释器、与 lua5.1 一致，没有发现缺陷。语料的修改和给 `TestP4_Tiered` / `TestP3_Tiered` 加执行侧断言，见
  [#333](https://github.com/Liam0205/wangshu/issues/333)。`test/fuzz` 的 `TestTieredOracleDiffActuallyPromotes` 是同一类：payload 里的
  函数只调用一次，`GibbousEntries` 不增长，它证明的是编译而不是执行（记在同一个 issue 的评论里）。规则见 [[prove-the-path-under-test]] §2.2c。

- **【未做】`TestIssue177_StringLimitContextCanceled` 依赖 5 毫秒定时器的时序** — 只在 P4 构建里编译。master `8d8253c` 上
  默认并行度 400 次失败 5 次，`GOMAXPROCS=1` 每次都失败；被测脚本不设 context 时 3.4 到 4.9 毫秒就跑完，比超时短。是测试
  的问题，不是 #177 的修复失效。见 [#334](https://github.com/Liam0205/wangshu/issues/334)。全量 P4 测试偶尔红一次时先看是不是它。

- **【未做，等维护者决定】`debug.getinfo` 与官方的几处差异** — 接受 `>` 选项（官方在函数参数形式下、以及栈层级形式下 `>` 不在首位时报
  `invalid option`）；一部分查询形式下缺 `func` / `lastlinedefined` / `activelines`；主代码块最后那条隐含的 `RETURN` 行号是 0，最后一个 token 独占一行时 `activelines` 少这一行；负的栈层级返回 nil；第一个参数不能是协程。按查询形式
  列出的字段清单在 09 §13.4，那里写的是实际行为。`name` / `namewhat` / `nups` 是有意不返回的，但差分 fuzz 的 prelude 没有处理，
  读这些字段的脚本在 `FuzzOracleDiff` 里两侧不同。另外 `debug.getinfo(1, ">S")` 会让官方实现段错误，在差分 fuzz 里是整个测试进程
  崩溃，nightly 撞到会报成一次崩溃而不是差异。见
  [#335](https://github.com/Liam0205/wangshu/issues/335)。

- **【未做，等维护者决定】`table` 和 `math` 两个库表的 `pairs` 遍历顺序与官方不同** — 键集合相同，建表时的预留大小和写入顺序与
  `luaL_register` 不同。名字比对测试先排序再比，差分 fuzz 用排序遍历，都看不到。见
  [#336](https://github.com/Liam0205/wangshu/issues/336)。

- **【未做，等维护者决定】`ResetGlobalsToBaseline` 只恢复 `_G` 这一层** — 脚本改过的库表字段（`math.floor = nil`）重置后仍是改过的
  值，godoc 和 [[embedding-contract]] 没有写明。见 [#337](https://github.com/Liam0205/wangshu/issues/337)。

- **【未做，等维护者决定】主块之下的 C 帧在两处取了相反的答案** — 栈回溯和 `debug.getinfo` 按独立的 `lua5.1`（末尾有
  `[C]: ?`，#279），C 调用深度按内嵌用法（下面 #281-#288 一条里登记的已知限制）。`FuzzOracleDiff` 的参照实现是内嵌用法，
  所以含 `debug.traceback` / `debug.getinfo(2)` 的脚本在那里两侧输出不同；现有语料里没有这两个名字，nightly 还没有报过。
  见 [#331](https://github.com/Liam0205/wangshu/issues/331)。

- **【未做，等维护者决定】arm64 上望舒的 `%` 被编译成 FMA** — 与 amd64 结果不同，P3 与 P1/P4 之间也可能不同
  （后一条是从编译产物推出来的，没有在 arm64 机器上跑过）。见
  [#323](https://github.com/Liam0205/wangshu/issues/323)。改它会让 v0.3.0 的 30 天计时重新开始。

- **【已完成 2026-11-27，#339】P4 升层后的报错里变量名和行号不对** — 五处把错误的指令位置传给了宿主的慢路径函数：多结果调用的
  CALL 位置少减了中间的 MOVE；旧式逐指令路径重放表访问和全局变量访问时位置写成了 0；同一条路径把另外几种指令的位置存在 8 位的字段里，
  pc 256 以后被截断；同一条路径的数值 for 检查步数预算和取消时传的是 FORPREP 的位置，循环头跨行时报错的行号差一行；同一条路径的泛型 for 做这项检查时
  传的是 TFORLOOP 的位置，解释器用的是它后面那条回跳指令的，循环体与循环头不在同一行时行号不同。原生翻译另外加了
  指令条数的上限（位置放在 22 位里）。当时 P3 在数值 for 的步数预算报错上行号与解释器不同（泛型 for 的循环体以 if 语句结尾时也不同），没有在那次修，后来在
  [#357](https://github.com/Liam0205/wangshu/issues/357) 修了。记录在
  [P4 过程记录 §29](../../docs/design/p4-method-jit/implementation-progress.md)。

- **【已完成 2026-11-27，#343】文件句柄的 `close` 不传句柄时报错文字不同** — `io.stdout.close()` 现在与官方一样检查全局表的原始字段
  `[2]`（通常是 nil，报 `FILE* expected, got nil`）；其余句柄方法不带参数时仍然报 `got no value`，也与官方相同。说明在
  [10 §10.3](../../docs/design/p1-interpreter/10-stdlib.md) 的「IO 错误转 Lua 错误」一条里。

- **【已完成 2026-11-27，#345】`collectgarbage("setpause")` / `("setstepmul")` 固定返回 0** — 两个选项现在都返回设置之前的值；
  `setpause` 接到了回收器的 pause 比例上，`setstepmul` 只存值。比例的含义与官方差 100（见下面「GC 的 pause 比例与官方差 100 个百分点」一条，[#353](https://github.com/Liam0205/wangshu/issues/353)）。`step` 仍然是做一次完整回收并返回 `true`，
  这是登记过的差异。说明在 [10 §4.6](../../docs/design/p1-interpreter/10-stdlib.md)。

- **【已完成 2026-11-29，#354】`collectgarbage("stop")` 之后的 `collectgarbage()` / `("step")` 不恢复自动回收** — 回收器在每次回收的结尾
  清掉停止标志，脚本的 `collect` / `step` 和宿主的 `State.Collect()` 都会结束停止状态，与官方相同。`restart` 之后官方下一次分配就开始回收、
  望舒按原阈值继续，这个时机上的差别保留。记录在
  [P1 implementation-progress 的 2026-11-29 一节](../../docs/design/p1-interpreter/implementation-progress.md)，说明在
  [06 §8.2](../../docs/design/p1-interpreter/06-memory-gc.md) 和 [10 §4.6](../../docs/design/p1-interpreter/10-stdlib.md)。

- **【未修，产品缺陷】选项和格式字符串里带 `\0` 时与官方不同** — 官方把这些参数当 C 字符串，在第一个 `\0` 处结束；望舒按完整的字节串
  处理。`collectgarbage("count\0x")`、`os.date("*t\0x")`、`os.getenv`、`debug.getinfo` 的选项、`__mode` 两边结果不同；
  `string.format("%5s", "c\0d")` 输出截断了、补的空格数却按没截断的长度算，宽度是错的。`tonumber`（#147）、`loadfile` 的文件名、`print`
  已经分别处理或登记。见 [#355](https://github.com/Liam0205/wangshu/issues/355)。

- **【未修，产品缺陷】`Options` 的 `GCPause`、`MaxCallDepth`、`MaxCCalls` 没有被读取** — `NewState` 只读 arena 的两个容量和两个文件加载
  开关，这三个字段设了不起作用：回收比例固定从 200 开始，两个深度上限是编译期常量（20000、200）。已知的宿主 pineapple 设了
  `MaxCallDepth: 256` 和 `MaxCCalls: 64`，把它们当作 VM 强制执行的上限。godoc 和 11 §1.2 已经如实写明，`TestOptions_FieldsNotRead`
  固定现状。接上去要先定 #353（比例的口径），并核对升层代码里按常量写的深度检查。见
  [#356](https://github.com/Liam0205/wangshu/issues/356)。

- **【未做，等维护者决定】arena 到达 `MaxArenaBytes` 时脚本接不住；arena 被占满之后这个 State 上要分配的执行大多失败** — `Program.Run` 返回
  `internal VM panic: arena: …`，外面套 `pcall` 没有用（官方内存不足时 `pcall` 返回 `not enough memory`）。分两种情况。
  只是一次分配请求放不下时，失败的请求不占用 arena，这次失败不影响 State 之后的执行（反复执行会分配的脚本另有 #378 的条目说的情况）。arena 被循环占满之后，同一个 State 上的执行成不成功，
  取决于它要不要新分配、空闲链表里有没有它要的那种大小的块：出错之前执行过、自己不分配的程序照常成功，要新分配的执行大多失败
  （第一次执行一个程序要加载，加载也要分配）；宿主调用 `Collect()` 只能让其中一部分恢复，哪些能恢复没有保证。
  两种情况的报错可以是同一段文字（`cannot grow to … bytes`），凭报错文字分不出来。README 只写了「超阈 fail-fast」，
  09 §11.2 的「收到 panic 转成的错误要丢弃 State」说的是代码缺陷，没有把到达容量上限算进去，同一节写的「Thread 标损坏、后续调用直接拒绝」
  与实测也不符（出错之后同一个 State 上的调用照常进入执行）；`llmdoc/reference/glossary.md` 的「嵌入式 hardening 阈值」
  一行写的是「返 Lua 错误（可被 pcall 兜住）」，arena 的容量上限不是这样。改成可以 `pcall` 的错误还是把文档写清楚，等维护者决定。
  以上都是在主线程上量的。分配失败发生在协程里时（脚本自己在协程里分配，或者协程里的宿主函数分配），这个协程收不回，见 #377 的条目：
  单次请求放不下时每失败一次多占一份，循环在协程里占满 arena 时 `Collect()` 降不下占用。
  每种情况的实测结果在 issue 的表里。见 [#376](https://github.com/Liam0205/wangshu/issues/376)。

- **【未做，等维护者决定】回收器不会在 arena 到达上限之前先回收** — 回收的时机按上次回收以来新分配的字节数定（阈值是上次回收时的存活量乘以 pause 比例，
  不低于 arena 当前容量的 1/16，新建的 State 第一次用容量的 1/4，见 06 §8.3；默认下总量预计涨到那个存活量的 3 倍，见 #353），不看 arena 的上限；分配放不下时直接 panic，不回收。回收发生在脚本执行中途时，
  算进存活量的是 State 上常驻的数据加上脚本正在用的数据；这个和够大时，反复执行一段会分配的脚本，可以回收的垃圾还在 arena 里就报到达上限，
  之后的执行接着失败，直到宿主调用 `Collect()`（量过的 29 种失败的情况里，28 种从第一次失败起每次都失败，一种先交替几次）。常驻的数据很少的 State 也会碰到：4 MiB 上限下，每次执行建 30000 张小表的脚本
  （单独执行一次，结束时占用 1909 KB，不到上限的一半）在新建的 State 上第 3 次就开始失败。issue 里有五种脚本大小乘十种常驻量的实测表，那张表里这个和到上限的四成左右时开始失败，
  不超过上限的三分之一时没有失败的格子。量过的两段脚本里，宿主每次执行之后调用 `Collect()`、或者脚本开头先 `collectgarbage()`，就不再失败；
  打开 `SetHostTriggeredCollect` 没有用（它检查的是同一个阈值）。官方 5.1.5 分配失败时同样不先回收（`lmem.c` 的 `luaM_realloc_` 直接抛 `LUA_ERRMEM`）。
  阈值要不要按上限封顶、还是在文档里写明上限相对于「常驻的数据加上脚本执行中途的存活量」要留多少余量，等维护者决定。
  见 [#378](https://github.com/Liam0205/wangshu/issues/378)。

- **【未做，等维护者决定】arena 不搬移对象，空闲的小块散在中间时占用的范围降不下来** — 回收空出来的块，64 个字以内的各自回到按大小分类的
  空闲链表、互不合并；更大的块与相邻的空闲大块合并，合并后正好在 `bump` 下面时 `bump` 才后退。存活量已经降下来的 State，只要顶上还有一个存活的对象、
  或者空出来的都是小块，`bump` 就停在高处，需要一块链表里没有的大小时只能继续往上长。`Arena.Compact` 只在 `cap` 比需要的大很多时换一块小的底层内存，
  不搬对象。要做的是带搬移的整理（搬对象、改写 GCRef）。#376 的条目里 `Collect()` 之后仍有一部分执行不能恢复，与它是同一件事。
  见 [#12](https://github.com/Liam0205/wangshu/issues/12)。

- **【未做，等维护者决定】P4 构建下 State 被回收后，它升层产生的可执行代码页不释放** — 已编译代码挂在每个 State 自己的 `Bridge` 上，
  释放代码页的 `Dispose` 只有单元测试调用；State 没有公开的 `Close`，也没有 finalizer。长期复用 State 时没有影响，
  反复创建并丢弃 State 的宿主每个 State 泄漏「升层的函数个数 × 至少一页」。`p2-bridge/05-p3-p4-interface.md` §6.4 写的「由 Program 持有、
  Program 销毁时自动 Dispose」和 `p4-method-jit/05-system-pipeline.md` §2.1.3 的三个释放时机都没有实现。加公开的 `Close()`、
  用 `runtime.AddCleanup` 自动释放、还是改成由 Program 持有，等维护者决定。见 [#328](https://github.com/Liam0205/wangshu/issues/328)。

- **【未做，等维护者决定】Go panic 穿过协程之后，这个协程一直是 running，回收不掉** — `Resume` 进入协程之前把状态设成 running，
  改回去的那一步不在 defer 里；Go panic 穿过之后，`coroutine.status` 一直报 `running`，不能再 resume，`Collect()` 收不回它和它栈上引用的对象
  （空协程每次约 3.1 KB）。arena 没有被占满时，别的协程照常工作。panic 有两类来源。一类是宿主函数自己 panic。另一类是 arena 到达上限（#376），
  不需要宿主函数参与：脚本在协程里 `string.rep` 一个比上限大的字符串，或者在协程里循环把 arena 占满，协程都停在 running；
  后一种写法下循环建的表一直被它保着，`Collect()` 之后占用是 3583 KB（同一个循环在主线程上是 12 KB）。
  对第一类，09 §11.2 的约定是 panic 之后丢弃 State，协程留在 running 不算缺陷，但同一节写的「后续调用直接拒绝」没有实现，宿主接着用不会得到提示。
  第二类 09 §11.2 没有覆盖（见 #376 的条目），它算不算缺陷取决于 #376 的决定。
  是照约定补上拒绝、还是让 `Resume` 在 panic 穿过时把协程标成 dead，等维护者决定。见 [#377](https://github.com/Liam0205/wangshu/issues/377)。

- **【未做，等维护者决定】GC 的 pause 比例与官方差 100 个百分点；池化复用时回收器的设置不恢复** — 望舒按上次回收以来新分配的字节数
  算阈值，官方按总字节数算，比例 `p` 大约相当于官方的 `p + 100`。
  `ResetGlobalsToBaseline` 不恢复脚本改过的比例和 `stop` 状态（`stop` 状态在宿主调用 `State.Collect()` 之后结束），也不恢复全局表的非字符串键（脚本 `rawset(_G, 2, x)` 之后，下一个
  借用者不带参数的 `io.stdout.close()` 会按 `x` 检查）。两件事的可选做法写在
  [#353](https://github.com/Liam0205/wangshu/issues/353)；现状登记在 README 的差异表、`exemptions` 和
  [10 §4.6](../../docs/design/p1-interpreter/10-stdlib.md)。

- **【已完成 2026-11-28，#350 / #351】P4：单条表访问的模板不检查下标是否在表内；arm64 的同一组模板在下标较大时访问到错误的槽位** —
  两个架构的七个模板在 gen 检查之后检查固化的下标在拿到的表之内，arm64 取槽位改成把字节偏移装进寄存器再相加，分析阶段不接受超过
  `maxTemplateSlotIndex` 的下标。记录在 [P4 implementation-progress §30](../../docs/design/p4-method-jit/implementation-progress.md)，
  `internal/gibbous/jit` 的 `TestPJ4Templates_Execute` 和 `test/difftest` 的 `TestTiered_TemplateOnShorterTable`、`TestTiered_TemplateFarSlot` 固定。
- **【已完成 2026-11-27，#347】P4：单条 SETTABLE 的函数升层后，对不存在的字段赋值会跳过 `__newindex`** — 四个模板
  （哈希部分、数组部分，amd64、arm64）补上「槽位现有的值不是 nil」和「要写入的值不是 nil」两项检查，与 #338 在同一个 PR 里。
  `test/difftest` 的 `TestTiered_SingleStoreTemplate` 固定。
- **【已完成 2026-11-27，#338】遍历过程中把当前字段赋成 `nil` 会报 `invalid key to 'next'`** — 删除改为只清值、键留在节点里
  （[01 §5.2](../../docs/design/p1-interpreter/01-value-object-model.md) 节点的三种状态），回收器负责不让留下的键使对象存活（脚本赋 nil 删掉的字符串键除外，它由节点保活，#352）
  （[06 §8.4](../../docs/design/p1-interpreter/06-memory-gc.md)）。过程见
  [[2026-11-27-issue338-deleted-key-stays-in-node]]。

- **【已完成 2026-10-05,#296 / #297】#290-#292 本地审查发现的两处存量差异** — 对账见
  `docs/design/p1-interpreter/implementation-progress.md` 的 #296 / #297 条目:LARGE 空闲块合并、顶部块退回 bump、
  `Compact` 按 GC 水位留余量;宿主函数返回后检查一次 GC。

- **【已完成 2026-10-03,#281-#288】#276-#279 本地审查登记的存量差异** — 原缺口(2026-10-02 记)的八个 issue
  在一个分支里修完，对账见 `docs/design/p1-interpreter/implementation-progress.md` 的 #281-#288 条目，反思
  [[2026-10-03-issue281-288-stock-divergences]]。#282 用户决定按 `llex.c` / `lparser.c` 全部对齐，以下两项用户决定
  作为已知限制不处理，详见 `docs/design/p1-interpreter/04-frontend-parser-codegen.md` §9:
  - codegen 阶段的 `function or expression too complex` / `control structure too long` 不带 `near`,行号不是扫描器所在行;
  - 常量 / 局部变量调试表超出 `luaM_growvector` 上限时，lua5.1 报运行期错误，望舒报编译错误。

  C 调用深度与语法层数的起点与嵌入式 PUC 一致，比 lua5.1 独立解释器少算 lua.c 自己的 `lua_cpcall(pmain)` 一层,
  登记为已知限制，见同一对账表。同轮另开:#290(P4 构建 `go vet` 的 `unsafe.Pointer` 警告)、#291(没有引用的挂起
  协程不被回收)、#292(顶层 Run 出错后、下一次 Run 之前 `Collect()`,逃逸闭包读到已回收的对象),三个都已在
  2026-10-04 修好，见 `docs/design/p1-interpreter/implementation-progress.md` 同名条目。

- **【已完成 2026-10-02,#276-#279】宿主调用边界的错误位置与 yield 存量差异** — 原缺口(2026-10-01 #271 轮记)列了六项:
  ①② yield 越过元方法边界由 #272 修好;③ 宿主函数触发的元方法处理函数里 `error(m, 2)` 差一层(#277)、④ C 函数内部
  抛出的错误多了位置前缀(#278)、⑤ 未捕获错误的 traceback 缺帧(#279,连带 traceback 格式整体对齐 `db_errorfb`)、
  ⑥ `coroutine.wrap` 少一层调用方位置(#276)在 #276-#279 一轮修好。按原缺口的提示先扫了同类写法，实际范围比六项大，
  本地审查第一轮又补了同类的 `__newindex` nil / NaN 键、`print` 的 `tostring` 层、非常量键的错误后缀、
  `xpcall` 的 handler 时机与 `debug.traceback(co)`。对账见 `docs/design/p1-interpreter/implementation-progress.md`
  的 #276-#279 条目，反思
  [[2026-10-02-issue276-279-host-boundary-positions-and-traceback]]。


- **【已完成 2026-09-13,#260】table gen 不变量约定** — 原缺口(2026-07-02 记)要求 (a) 约定成文 (b) producer 全表审计 (c) 设计稿 consumer 分类条款。(a)(b) 已由 #260 轮完成:约定写进 `internal/crescent/rawtable.go` 头注,producer 表见 [[design-claims-vs-codebase-physics]] §2.1,`rawSet` 删键与 weak sweep 清项两处补 BumpGen,`TestRawTable_*BumpsGen`(rawSet 删键 / 重插换槽)与 `TestWeak_SweepClearBumpsGen`(weak 清项)分别直接断言约定。(c) `docs/design/p1-interpreter/05-interpreter-loop.md` §6.3 的 consumer 分类条款仍未回填,保留为设计稿回填项。反思 [[2026-09-13-issue260-nil-immediate-and-delete-gen]]。
- **设计文档回填待办(P2 开工前,recorder 执行,十项合一轮)** — 六轮反思的 promotion 候选合并清单,均为 `docs/design/` 回填(非 llmdoc):
  - 源自 `reflections/2026-06-12-p1-implementation-sprint.md`:
    1. `04-frontend-parser-codegen.md` 补「lcode.c 同构必须到 helper 层」纪律 + 五个实例坑(goIfTrue 对 eJmp 须 invertJmp、luaK_infix 时机的左操作数提前物化、patchListAux 让无主 TESTSET 退化为 TEST、fixJump 不得硬编码 JMP opcode;加固轮追加:「末位多值源 A 处理」即 luaK_setreturns 对应物在 stmtReturn/compileArgList/exprTable 三调用点同族踩坑——eCall 不动 A、eVararg 回填 A,须由一个 helper 统一处理)。官方套轮追加第三维度「**快路径家族审计**」:同形式快路径在代码库多处分布,修一处时 grep 全家族——eNonReloc 直用快路径漏 `hasJumps()` 检查,exp2AnyReg 有正确写法而 stmtReturn 漏,悬空 JMP 非确定性卡死(`cbaae3f` 反例);与 helper 层(本项)、时序层(第 9 项)并列为同构纪律三维度;
    2. `05-interpreter-loop.md` 补 ci 指针刷新不变式(所有可能重入的 opcode 之后 `ci = currentCI(th)`,根因是 Go slice append 搬迁使 C 式指针稳定性假设失效);
    3. `engineering.md` oracle 供给节补源码编译实操路径(brew 无 lua@5.1,源码编 lua-5.1.5 `make posix` 装 `~/.local/bin/lua5.1`;difftest 在 oracle 缺失时 skip 不挡 CI)。
  - 源自 `reflections/2026-06-12-p1-closeout-round.md`:
    4. `05-interpreter-loop.md` §6.3 增补 IC 命中**同键校验**条款(动态 key 指令 array 命中验 `arrayIndex(key)==Index`、node 命中验 `NodeKey==key`,附 `t[i]` 轮换反例;P2 编译层实现 IC 以回填后版本为准);
    5. `11-embedding-arena-abi.md` §1.3 增补「Program 上运行期可写字段一律随 State 私有浅拷贝」一般规则(IC/Consts 实例;共享只读 Code/StringLits/LineInfo);
    6. `12-testing-difftest.md` §3.2 增补随机生成器「类型封闭」纪律(局部变量池按 num/str 分型,产生式输出落回同型池)。
  - 源自 `reflections/2026-06-12-test-hardening-round.md`:
    7. ~~`05-interpreter-loop.md` §7.6 增补 callHost「top 恢复纪律」条款~~ — **2026-08-04 已回填**(#229 那一轮顺手完成):§7.6 现在写明「定长结果路径必须把 top 恢复到当前帧的逻辑顶(`ci.base + MaxStack`,对齐 5.1 `L->top = ci->top`)」并附那个反例——前一条多值 CALL(C=0)留下低 top 使后续 callLuaFromHost 脚手架覆写活跃寄存器,TFORLOOP 迭代器三槽被毁、`pairs` 收到 number,症状离根因极远(修复在 `internal/crescent/host.go::callHost`)。**同轮还发现这条纪律有第四处漏做**:`doReturn` 的**终止分支**在嵌套 `executeFrom`(gibbous 的 `TailCall` 等 helper 以 `entryDepth = ciDepth-1` 驱动普通 Lua→Lua 调用)之下也欠这笔恢复,漏做使 GC 把 caller 的活寄存器清成 nil、SETLIST 报 `not a table`;新增 §7.2.1 记四个站点与 grep 判据,§7.3 加了「入口帧在 P3/P4 路径上不是 host→Lua 边界」的例外说明。方法论写进 `llmdoc/guides/cross-backend-semantic-fix-sweep.md`「共享层恢复动作的兄弟路径不对称」节。
  - 源自 `reflections/2026-06-12-completeness-gap-round.md`:
    8. `12-testing-difftest.md` §3 增补「特性探测 corpus」机制:差分 fuzz 两轴正交模型(随机生成器=已实现行为的正确性,文法跟实现走对缺特性结构性失明;probe corpus=按**官方手册**逐节写,测特性面完整性)、probe 先过 oracle 纪律(每项须是 oracle 可执行的合法且确定性 5.1 程序)、新特性「probe 转绿 → 编入生成器文法」护栏闭环。完成见 `test/difftest/probes_test.go` (`featureProbes`);动因:probe 上线在 570+ 随机脚本全绿状态下一次扫出 25 个完整性缺口。**与第 9-10 项同源,回填时应写成完整的四轴防线模型**:① fuzz=已实现行为自洽 ② probe=特性面完整性 ③ 外部审查=规范同构+形式组合(见 `reflections/2026-06-12-longevity-review-fix-round.md`)④ **官方测试套**=作者写的语义断言(`test/luasuite/`,见 `reflections/2026-06-12-official-suite-perf-round.md`)——第四轴独有**负断言**能力:正向差分测试只能验「该给的给了」,不能验「不该给的没给」(实证:describeReg 启发式误命名多轮正向差分测试全绿,被 errors.lua 负断言抓出);移植即在前三轴全绿下扫出 20 项分歧。须一并注明**棘轮机制是常驻 CI 资产**:未登记 stopAt 的文件 fatal、豁免线只许前移、testdata 与官方逐字节一致,P2+ 换执行层时同批重跑且不得新增豁免。避免四轴内容在多处各写一半。
  - 源自 `reflections/2026-06-12-longevity-review-fix-round.md`:
    9. `04-frontend-parser-codegen.md` 增补「同构到时序层」条款,与第 1 项「helper 层同构」并列为两个维度:移植 C 代码时**操作顺序本身就是规范**——constFold 必须在 exp2RK(跳转链合流)之后,提前折叠制造「eKNum 带未决跳转链」非法中间态,TESTSET A=255 占位永不回填,`(true and 7 or -1) + 1` 一行脚本 Go panic(`4467881` 反例);改变语句顺序须证明交换律成立,否则按原序。
    10. `06-memory-gc.md` 增补「内存复用类变更配套清单」条款:资源复用会把潜伏的根管理 bug 从良性(死对象躺 arena)升级为致命(UAF/串台执行),复用类变更前先列「哪些 bug 此前良性、之后变致命」清单逐项加固——GC 根全量审计 / top 恢复纪律 / 对象尺寸单一事实源(`internal/object/size.go`)/ debugFreelist 类排障设施与特性同批完成。长稳轮(`62d4bb3`/`2eb44fb`)已实战走通一遍。官方套轮追加池化条目:「**资源池化的 API 约定必须出现在公共类型文档**」——callHost 实参池上线后「args 仅本次调用有效」的约定一度只在实现侧注释,第三方宿主注册 HostFn 看不到,违约症状(返回值被覆写)离根因极远;完成 `e5b72ab`(约定写入 `internal/crescent/host.go` (`HostFn`) 类型文档 + wangshu_trace 构建毒值防护)。约定写在哪里决定使用者能否看见,与「注释承诺审计」呼应。**对账**:本条款的对偶面——「公共 first-class GCRef-bearing value 必须接 GC 根」——已在 issue234 反思轮升为 [[embedding-contract]] 中必须遵守的不变式条款(两次样本 kFunction/kTable 共用同一个 pin 表、零额外接根工作);**llmdoc 侧的 GCRef 根机制条款已完成**(覆盖公共 API 暴露面),**`docs/design/p1-interpreter/06-memory-gc.md` 侧的内部复用配套清单回填仍待办**(覆盖 VM 内部 freelist 面),两面同根但分别写进 reference 与设计文档。

- **值栈/CallInfo arena 化属 P3** — 收尾轮对账确认:值栈/CallInfo 仍是 Go slice(05 §1.2 设计形式是住 arena),开放 upvalue 链/arena Thread 对象同批;**接口等价、迁移点已留**(`arena.Options.NewBacking` 注入点就位),物理搬迁是 P3 wazero memory 收养时的工作。唯一对账位置:`docs/design/p1-interpreter/implementation-progress.md`「与设计文档的对账」表。

- **校准测量原始数据未入库** — roadmap §附注称原始数据与方法留存于发起方仓库工作区。`benchmarks/baseline/` 目录已随 P1 建立(三档 wangshu vs gopher-lua 基准),但**最初的跨栈校准测量原始数据(gopher-lua/LuaJ/LuaJIT Horner 对照)仍未入库**。入库后可在 [[design-premises]] / [[glossary]] 增加可追溯链接。

- **倍率两套坐标系** — 流水线图倍率(P3「4-8x」、P4「trace 收益 ~70%」)与阶段正文验收门槛(P3「相对 P1 再 ≥2x」、P4「≥ LuaJ-luajc 档」)不在同一坐标系。已在 [[evolution-roadmap]] 分列两栏并加坐标系警告;若后续源文档统一口径,应回收此提示。

- **人力估算口径不统一** — P1/P2/P3 用「人月」,P4/P5 用「人年」且 P5 标「开放式」;无团队规模或日历时间换算。如实保留。

- **P1 各文档的开放缺口分散在各篇 §缺口节** — 13 篇 P1 文档各自带「风险与缺口」节,汇总入口是 `docs/design/p1-interpreter/00-overview.md` §6;12 中标「待差分核对」的措辞已在 M14 + 收尾轮兑现(语义偏差被 difftest 捕获修复,见 implementation-progress.md),余项随上面「设计文档回填待办」收敛。

- **P3 开工前置确认(待办)** — P3 开工前须向首个宿主确认「列内核是否跑在协程里」,决定协程不升层是否成立(决策第 7 项;`docs/design/p3-wasm-tier/07-coroutine-thread-rule.md` §3.2)。依赖宿主,设计期无法定下来。

- **engineering.md 的脚本协议待定稿** — 测试加固轮已完成其中一项:nightly 长时间运行 + INFRA/DIVERGENCE 分流自动开 issue 已由 `.github/workflows/nightly-diff-fuzz.yml` 实现(triage 判据内联在 workflow 而非独立 `fuzz-triage.sh`);审查修复轮区间内的 `a8bdca3` 把分流判据改为**机器可读 DIVERGENCE 标记**——测试侧输出 `seed=`/`kind=` 三类标记,workflow 只 grep 该标记,不再靠 grep "byte-diff" 文本启发式;**该新判据仍未经真实失败检验**,首次真实告警时需验证。仍待定:非 Ubuntu runner 的 oracle 源码编译缓存、bench-gate 回退阈值、agentic workflows 接入时机(见 `docs/design/engineering.md` §7);engineering.md §3.2 文本与完成形式(内联 vs 独立脚本、标记协议)的差异待回填轮顺手对账(2026-07-10 部分回填:调度频率 + 小时级 epoch 种子已同步进 §3.2,伪码里的 fuzz-triage.sh / fuzztime 形式差异仍待对账)。nightly-benchmark 待办现已有现成基础:`benchmarks/realworld/` 五脚本 + `benchmarks/baseline/` 三档可直接作为夜跑基准面。

- **【v0.1.0 → v0.1.3 累积偏移审计】P2+ 工作时处理的四项负债** — 2026-06-12 累积偏移审计(详见 [[issue234-api-gap-round-2]] 与 issue #5/#6 round-3 反思)在三轮 pineapple 接入后扫出 4 处不算直接违反设计、但应在 P2+ 工作触达对应代码时顺手处理的负债:

  1. **A2 drop-in 绑定漂移监控** — 三轮共 7 个公共 API 改动(`Options.HideFileLoaders` / `SetContext` / `MarkGlobalsBaseline` / `ForEach` / `Register` / `SetGlobal` / `GetGlobal`)都明确写「对位 gopher-lua」,但若再加 5 个「pineapple 要、gopher-lua 有、PUC 5.1 没有」的开关,wangshu 就会从「Lua VM with drop-in option」漂移到「gopher-lua-clone with 9x perf」。**处理动作**:在 [[embedding-contract]] §宿主绑定与 drop-in 节加一行「单一驱动源接入轮数上限」纪律——同一宿主驱动的累积 issue 超 N 轮(暂记 N=4)时应暂停接入需求,做 「reverse drop-in」审计:把已加的对位开关回写进 [[evolution-roadmap]] 的 drop-in 定位段验证。P2+ 接入第二个宿主时是检验本纪律的时机。

  2. **B3 host closure 公共面对称缺口** — `Value.IsFunction() == true` 当前**不**蕴含「`state.Call(v)` 可调」:Lua closure 可,host closure(`Register` 注册的 Go fn)报错 "host closure cannot be called from Go end"(`031ec06`)。godoc 已写,但公共 API 表面不对称。**处理选项**(P2+ 二选一):① 实现 host closure 从 Go 端 Call,需在 `internal/crescent.State.Call` 入口对 host closure 加临时栈帧脚手架(callHost 已有,补 Go 端入口即可);② 公共面分裂 `IsLuaFunction()` / `IsHostFunction()`,让用户能预判。在 `docs/design/p1-interpreter/11-embedding-arena-abi.md` §1.5 `Program.Call` 与 §10 host function 注册节回填一段「Go 端 Call host closure 的支持现状」决策。

  3. **B4 baseline 非字符串 key 静默跳过** — `MarkGlobalsBaseline` 仅快照字符串 key 全局,这是基于「stdlib 与宿主自己的全局都是字符串 key」的事实但**没有强制**——若未来 stdlib 或宿主 `Register` 加 number/table key 全局(Lua 合法但罕见),baseline 静默漏记,Reset 后泄漏。**处理动作**(P2+):① conformance 测试集加一条「stdlib `OpenAll` 后 _G 中不含非字符串 key」作为固定检查;② godoc 补 panic 路径——若 Mark 时遇到非字符串 key,fail-fast(让漏洞显形而非静默)。改动位置 `internal/crescent/host.go` `MarkGlobalsBaseline` + `internal/stdlib/` 任何后续新增。

  4. **B7 State 字段并发模型分级** — `ctx atomic.Pointer[ctxHolder]` 是 `*State` 上第一个跨 goroutine 字段([[embedding-contract]] §8.1 并发约定整体仍是「单 goroutine」),其余字段(arena/globals/cis/runningThread)都假设单生产单消费。实际无 bug 但语义不一致——以后再加跨 goroutine 字段(e.g., 跨 goroutine 状态查询、外部 trace hook)若不分级会让 State 字段并发模型混乱。**处理动作**:在 `internal/crescent/state.go State struct` 顶部把字段按并发等级分组(`// goroutine-local:`/`// cross-goroutine (atomic):`)注释;[[embedding-contract]] §8.1 表里加一行注明 `ctx` 字段是显式例外。改动只涉及文档+注释,P2+ 加新跨 goroutine 字段时强制对账。

  以上四项**不阻塞 v0.1.3 发布**,审计判定为「中-轻偏差」;P2 接 wazero 编译层时大概率触达 §1/§10/§8 三段设计文档,触达即顺手回填。

- **【P3 difftest 错误路径覆盖缺口,部分已补待通用化】** — 2026-06-15 P3 PW10 R3 轮(详见 [[p3-pw10-r3-call-indirect-round]] 教训 4)暴露:P3 层间差分套(`test/difftest/p3_test.go` 的 V1-V13 + 71 种子)的 harness `runWangshuTiered` 在脚本出错时直接 `t.Fatalf`——即**整个差分测试语料都是「成功执行」的脚本,无一例的黄金输出本身是一条错误**(带特定行号/traceback/变量名)。于是「错误信息(行号、traceback、变量名)在 gibbous vs 解释器 vs oracle 三方逐字节一致」这一整个维度**在结构上从未被差分测试覆盖**——R3c 的错误行号回归正是只在错误路径浮现、被全成功语料全绿放过,靠本轮一个合成 3 层嵌套错误测试(`internal/crescent/gibbous_r3_indirect_test.go` 的 ErrorByteEqual)才抓到。**现状**:该合成测试只点状覆盖 gibbous→gibbous 一种错误形式,**通用化仍未做**——差分套本身仍缺「预期结果就是一条错误」的差分测试用例类。**处理动作**(P3 后续 / R4-R5 或 difftest 轮顺手):给 `test/difftest/p3_test.go` 显式补一类「黄金输出本身是错误」的层间差分测试用例(harness 不再对错误 `Fatalf`,而是断言三方产出逐字节相同的错误消息);回填位置 `docs/design/p3-wasm-tier/08-testing-strategy.md`(V1-V13 错误路径口径)。**与第 8 项「特性探测 corpus」同家族**(测试套在其语料形状之外结构性失明,全绿对盲区零信号),强化 `prove-the-path-under-test`「错误路径也要被差分测试语料覆盖」维度。

- **【P2 文档扩展轮 promotion 候选,首次样本暂留观察】** — 2026-06-13 P2 文档扩展轮(详见 [[p2-doc-expansion-round]])新发现两条工作流纪律,首次样本不立即 promote,等下一轮大型起草任务(可能是 P3 详细设计扩展)再次遇到后正式入 [[multi-doc-drafting]] guide:

  1. **子代理工具卡死的 Bash heredoc 兜底协议** — 子代理在某些累积状态下 Write/Edit 工具会卡死不响应,但 Bash 工具仍可用。本轮 04-try-compile-fallback 子代理通过自救协议「`cat >> file <<'EOF' ... EOF` 续写」绕过卡点;主助理「停子代理 + 派新子代理续写(只追加不重写)」是合法救援动作,介于「子代理重写一次」与「主助理亲自写」之间的中间档。**候选促成位置**:[[multi-doc-drafting]] guide §「子代理失败恢复纪律」补一段「Write/Edit 卡死的 Bash heredoc 兜底」+「停子代理 + 派新子代理续写」中间档。

  2. **拆子目录前必须做章节映射表** — 单文件设计稿 → 子目录拆分时,带 §X 章节号的引用不能批量指向总览(章节不存在 = 断链),必须按章节映射表迁移到对应子文档(本轮 §3 IC→02-ic-feedback / §4 可编译性→03-compilability / §5/§6 状态机→04-try-compile-fallback / §7 接口→05-p3-p4-interface / §8/§9→00-overview §9)。**候选促成位置**:[[multi-doc-drafting]] guide 新增「文档拆分纪律」节(目前 guide 只覆盖起草,不覆盖拆分);若 P3 详细设计扩展时再次遇到,此时正式立节。

- **【macOS 本机跑 difftest 的 oracle 供给未文档化】** — 2026-07-03 issue #40 arm64 P4 止血轮(详见 [[2026-07-03-issue40-arm64-stopbleed-round]] §其它)暴露:`scripts/check-oracle.sh` 的失败提示只给 `sudo apt-get install -y lua5.1`(Linux/CI 向),macOS 本机(homebrew 已废弃 `lua@5.1` formula)跑该脚本或 `make difftest-*` 会直接卡在这条提示上,无本机路径指引。**实际做法**:从源码编 `curl -fsSL https://www.lua.org/ftp/lua-5.1.5.tar.gz | tar xz && cd lua-5.1.5 && make macosx CC=cc && sudo make install ...`,再 `ln -sf` 出 `lua5.1` 入口名(或 `PATH` override 指到编译产物目录,不改全局符号链接)。**CI 已有一样的做法但本机开发流程未成文**——`.github/workflows/ci.yml` L82-L102(`cache-lua51-test` 步骤)已实现「macOS cache miss 时 `curl`+`make macosx CC=cc`+`make install`+`ln -sf lua5.1`」这套流程,`.github/workflows/ci.yml` L179-L212(difftest 变体的镜像步骤)重复同一套;`docs/design/engineering.md` 当前 §4 只写 ubuntu apt 路径,§7「不变式与文档缺口」清单里「非 Ubuntu runner 的 oracle 源码编译 + 缓存方案待实测」一句已预留此缺口但仍未回填(与本条同一件事,且与「设计文档回填待办」第 1 项第 3 小项——`engineering.md` 补 `make posix` 装法——是同一节待办,注意 macOS 正确命令是 `make macosx CC=cc` 不是 `make posix`)。**候选修法**(二选一或都做):① `scripts/check-oracle.sh` 的失败提示里补一行 macOS 分支(`uname -s == Darwin` 判断,给出上面的 `curl`+`make macosx`+`ln -sf` 命令);② `docs/design/engineering.md` §4 oracle 供给节补 macOS 源码编译子节(一并解决本条与「设计文档回填待办」第 3 小项 + §7 遗留句),写清 `make macosx CC=cc`(非 `make posix`),并指向 CI workflow 已有实现作参照。

- **【已完成 2026-09-18,#262】前端行号记账模型与 PUC 不同构,同族缺陷四格 → 全部对齐** — 2026-09-03 issue #252 轮(详见 [[2026-09-03-issue252-discharge-line-is-lastline]])暴露:**PUC 与 wangshu 用的是两套行号记账模型**。PUC 的 `luaK_codeABC`/`luaK_codeABx` **不接收行号参数**,一律用发射那一刻的 `fs->ls->lastline`(词法器逐 token 推进的全局量),只有 `luaK_fixline` 事后改写个别指令;wangshu 是**每个 emit 点显式传一个行参数**(`funcstate.go` 的 `emit`/`emitABC`/`emitABx`,共约 60 处调用点),行号从 AST 节点上就近取。于是「PUC 那条指令是几行」这个问题在 wangshu 侧变成「哪个 AST 节点该提供这个行、谁传下来」,两者**没有结构对应关系**,只能逐点比对。**后果**:同一个缺陷(延迟物化的指令拿到起始行而非 discharge 点的 lastline)至今已在**四个语法位置**各出现一次——① 括号 / 调用参数(#252 主 case)② 赋值右侧 + `return` + 泛型 for(`ends` 参数接线时传了 `nil`,靠自查清单查出)③ 单目标赋值快速路径(`storeVar` 用**同一个** `line` 参数同时干「物化 RHS」与「发射 store」两件事,靠 PR #253 远端评审查出);而 #248 那一轮曾把这类 bug 误读为「GETTABLE 归到索引运算符所在行」并加了 `expDesc.opLine`,该字段与该口径已随 #252 删除。**2026-09-18 更新(#262,详见 [[2026-09-18-issue262-operator-line-is-posfix-lastline]]):本条目关闭,处理动作 (a)(b) 完成,(c) 以四张 LineInfo 表代替独立文档**。同族第五格——**运算符**:PUC 对一个二元运算有 infix / posfix 两个发射点,右操作数与运算指令落在右操作数末 token 的行,我们全用运算符行;`BinExpr`/`UnExpr` 加 `EndLine` 修掉。随后用 `luac5.1 -p -l` 与望舒 `LineInfo` 逐指令比对,扫描面三次放大(手挑 90 个 → 31 模板 1875 个 → 第二轮独立审阅 170 个按 `lparser.c` 非终结符列的模板 19538 个、含嵌套 proto),每次都有新发现:原先记的三项「不会 raise 所以不可见」残留里**两项判错**(`storeVar` 的 store 行——SETTABLE **会** raise;数值 for 表头——FORPREP **会** raise);泛型 for 的 TFORLOOP、构造器 `[k]=v` 的 SETTABLE、方括号键 `A[B<nl>.c]` 的键 discharge 行,三处会 raise;CLOSURE 及伪指令(`pushclosure` 在 `end` 后)、块退出 CLOSE(`leaveblock` 在闭合关键字前)、repeat 带 upvalue 的 CLOSE/JMP、`local<nl>a` 的 LOADNIL,四族不会 raise。**全部修掉**,连同构造器各字段行、NEWTABLE 行、泛型 for 三条跳转、方法调用接收者(在方法名行 discharge,与 `.` 索引相反)、RETURN、VARARG、条件 TEST+JMP、`if`/`while` 跳转、糖式参数、`Parser.next` 消费 lookahead 时 lastline 跟随扫描器。对齐 while 体 CLOSE 位置时**发现并修了一个语义 bug**:while 只有一层 block,CLOSE 发在循环回跳(back edge)JMP 之后从未执行,循环体内每次迭代建的闭包共享同一个 upvalue(`test/regression/fuzz_262_test.go::TestWhileBodyClosesUpvaluesEveryIteration`)。第三轮独立审阅在方括号键带 `and`/`or` 短路链的位置再抓一格(`yindex` 用的是 `exp2val` 不是 `dischargevars`),改用 `exp2Val` 修掉。全范围终审再抓一格:多目标赋值里**局部变量目标**的 MOVE 仍用语句首行——模板里没有局部变量作多目标赋值目标的形状,而且比对脚本对 opcode 序列不同的形状不比行号(我们多发一条 LOADNIL 使这类形状都掉进那个桶);MOVE 不会 raise 但经 `debug.getinfo(f, "L").activelines` 可见,修掉并让脚本对 OPSEQ 桶按 opcode 比行号多重集。**最终 21019 形状(含嵌套 proto、含短路键与局部目标赋值模板)逐指令行号 0 差异,OPSEQ 桶按 opcode 比行也 0 差异**;望舒自身的 opcode 序列相对基线只在 while 两层 block 与 `{ f<nl>(3) }` 接受两族上不同(其余 opcode 序列差异如 `not (a<b)` 多一条 NOT、`local a` 多一条 LOADNIL、`a.b == nil` 多一条 LOADNIL 等基线上就有,与行号无关)。**下次改前端行号或 codegen 发射顺序时,先按反思 §5 ④⑥ 的做法跑 dump 比对(模板按非终结符列、含嵌套 proto、OPSEQ 桶也比行)再动手;四张 LineInfo 表(`internal/frontend/compile/issue262_operator_line_test.go`)是可执行的行号规范。**

## 已完成(留作审计)

- ~~多目标赋值缺 PUC 的 `check_conflict`~~ — 2026-09-18 #262 终审顺带发现、开 #264,2026-09-19 修掉(修复 PR 关联 issue #264):`stmtAssign` 解析到局部变量目标时回头检查此前索引目标的表 / 键寄存器,命中就发一条 `MOVE` 拷进新寄存器并让那些目标改用拷贝,与 `lparser.c` `check_conflict` 逐字对应;编译期 pin(`internal/frontend/compile/issue264_check_conflict_test.go`,一条拷贝、SETTABLE 读拷贝、局部目标在前不拷贝)+ 10 条 e2e 与 `lua5.1` 比对(`test/regression/issue264_check_conflict_test.go`)。#262 的 dump 比对脚本加了六条冲突模板,剩余 opcode 序列差异只有基线就有的末常量处理差异(局部目标收尾多一条 MOVE、索引目标收尾多一条 LOADK;分类见反思)。反思见 [[2026-09-19-issue264-check-conflict]]。
- ~~CI runner Node 20→24 迁移期~~ — 原计划 2026-09 前升 action 主版本,完整性补全轮顺手提前完成(`1379319`):ci.yml 与 nightly-diff-fuzz.yml 全部升至 Node 24 线(`actions/checkout@v6` / `actions/setup-go@v6` / `actions/upload-artifact@v7`),弃用警告消除(2026-06-12)。
- ~~差分 fuzz 随机生成器跟实现走的结构性盲区~~ — 用户指出「官方有而我们没有的功能,diff-fuzz 测不出来;若不修,diff-fuzz 是假的」。完整性补全轮完成特性探测 corpus(`test/difftest/probes_test.go`,按官方 5.1 手册逐节,100 项全绿常驻差分测试),上线即在 570+ 随机脚本全绿状态下扫出 25 个完整性缺口(元方法面/loadstring/select 负索引等),全部修复;新特性同步编入生成器文法(三期 15→19 类)形成「probe 转绿 → 进文法」护栏闭环。两轴正交模型的设计文档回填见当前缺口第 8 项(2026-06-12)。

- ~~P1 已知简化清单~~ — 收尾轮全部完成(提交区间 `1ab4beb..5ad59fc`):arena 原生表存储、IC 命中路径、协程、pattern matcher、stdlib 补全、错误前缀+traceback、弱表/finalizer、arena ABI 列接口、difftest 随机生成器。实现形式与设计文档的差异(均接口等价)见 `implementation-progress.md`「与设计文档的对账」表;P3 迁移预留的接口另立当前缺口条目(2026-06-12)。
- ~~差分 fuzz 随机生成器未接~~ — 收尾轮完成(`e1ddf2f`):受控文法随机脚本生成器 + 200 确定性种子,差分测试官方 5.1.5 全部逐字节一致;12 §3.2 的「持续 fuzz」语义已兑现。生成器「类型封闭」纪律的设计文档回填见当前缺口第 6 项(2026-06-12)。

- ~~无任何代码可交叉验证~~ — P1 已交付(M0-M14):`internal/` + `wangshu.go` + conformance 28 用例 + difftest 33 用例 + 三档基准全部完成,验收通过。各 llmdoc 状态措辞已同步为「P1 已完成,P2+ 未开始」;原条目预告的「构建/测试 guides」暂未立(`make all` 单入口 + engineering.md 已覆盖,第二次实现冲刺时再评估是否成文,见 2026-06-12 反思 promotion 节)(2026-06-12)。
- ~~go.sum 缺失警告(CI cache restore 失败)~~ — M14 引入 gopher-lua v1.1.2(差分基准)后 go.sum 已产出,警告自然消解(2026-06-12)。
- ~~arena ABI 字段级 spec 缺失~~ — 已由 `docs/design/p1-interpreter/11-embedding-arena-abi.md` §3-§6 定稿(列描述符/字符串区 offset 表+字节池/presence bitmap/args 与 arena 关系/句柄表/per-item API)。[[embedding-contract]] 的缺口标注已同步为指针(2026-06-11)。
- ~~P2 无独立量化验收门槛~~ — `docs/design/p2-bridge/00-overview.md` §0 已正面定调:P2 是分层决策基建、不在执行热路径发力,「无量化门槛」是定位而非疏漏。[[evolution-roadmap]] 标注保持一致,不再算缺口(2026-06-11)。
