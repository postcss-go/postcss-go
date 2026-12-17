# postcss-go 原生插件与 PostCSS 生态兼容改造规格

状态：M1 已交付；M2–M6 的主要入口与首批支持子集已实现，完整退出条件尚未全部验收。更新：2026-10-01。

当前已实现：Go CLI、有序通用消息、tracked node views 与 dirty journal、Node `native` / `staged` / `compat`、三个 loader 的 pipeline 配置、WASM native 入口、nested/import 子集、registry manifest 和独立 CLI 构建矩阵。详细用法、插件精确版本、差异和限制见 [native plugins](native-plugins.md)。

下面仍是完整目标规格，不能把阶段代码已接通等同于所有验收已通过。剩余验收包括全部声明平台的实际打包运行、完整 mutation/混合插件排列差分、完整 selector/value 语义解析设施和真实项目插件语料，以及性能噪声/边界计数基线。当前只显式 opt-in，不切换旧 JS 链默认行为，不声称通用加速。

## 1. 目标、术语与范围

### 1.1 核心目标

- **G1：纯 Go 执行。** CSS 解析、AST 修改、Go 插件、输出和 source map 可在不安装 Node.js 的环境中运行。
- **G2：npm 原生执行。** Node.js 用户可调用已编译的 Go 插件；全 Go 插件链不创建 JS AST，也不回调 JS 插件。
- **G3：保留 JS 生态入口。** 现有 JS PostCSS 插件继续在 Node.js 中执行，通过兼容层操作 Go AST。
- **G4：可控混用。** 提供语义明确的阶段模式，并逐步提供严格生命周期兼容的混合模式。
- **G5：可验证收益。** 用完整处理链的正确性、耗时和内存衡量改造，不能以 parser 性能代替整体收益。

### 1.2 术语

| 名称        | 定义                                                          |
| ----------- | ------------------------------------------------------------- |
| Go 原生插件 | 用 Go 编写，编译为机器码，与 Go 核心在同一进程执行的转换模块  |
| JS 插件     | 现有 PostCSS 插件或用户 JS 回调，由 Node.js 执行              |
| WASM 插件   | 同一 Go 插件源码编译到 WASM 的版本，不是 Go 编译成 JS         |
| registry    | 插件名称到描述信息、配置校验器、实例工厂的映射                |
| session     | 一棵 Go AST 及其句柄、修改版本、运行状态的生命周期单元        |
| facade      | JS 对象接口，提供 PostCSS 形状的属性和方法；Go AST 是权威状态 |
| stage       | 用户显式声明的完整处理阶段，具有独立插件生命周期              |
| compat      | Go/JS 插件共享 PostCSS 生命周期和事件顺序的执行模式           |

这里的插件不是 Go 标准库 `plugin` 动态库机制。首版采用静态链接和注册。JS 配置、JS 插件、JS resolver 都需要 JS 宿主；只有全 Go、声明式配置路径承诺无 Node 依赖。

### 1.3 非目标

- 首版不支持安装任意 Go 源码后在运行时自动编译、下载或加载动态库。
- 不嵌入新的 JS 引擎来模拟完整 Node.js/npm 环境。
- 不自动把 JS 插件翻译成 Go，也不根据 `postcssPlugin` 名称静默替换实现。
- 不在首版迁移全部 cssnano、Autoprefixer、preset-env 或 Tailwind 工具链。
- 不承诺任意 npm 包、PostCSS 私有字段、内部模块路径完全兼容。
- 不借此次改造默认放开当前不支持的自定义 parser、syntax、stringifier。

## 2. 当前实现基线

本节来自当前工作区代码审阅，不是本次重新运行测试后的结论。

| 范围        | 已有实现                                                               | 差距                                           |
| ----------- | ---------------------------------------------------------------------- | ---------------------------------------------- |
| Go 核心     | tokenizer、parser、AST、stringifier、source map                        | 需要持续验证语义                               |
| Go 插件     | `internal/processor` 的 `Plugin`、`Visitor`、`Prepare`；`pkg/api` 暴露 | Go 遍历缺少与 JS 路径等价的完整 dirty 重访机制 |
| native bulk | `internal/nativebridge` 的 process/noWork                              | process 使用 `postcss.New()`，未装配原生插件   |
| JS 插件运行 | `plugin-runtime.ts`、`handle-facade.ts`                                | 与 Go 调度、原生插件注册尚未贯通               |
| AST bridge  | `internal/asthandle`、handle session、patch、snapshot                  | 原生插件修改后的增量同步和统一修改契约待定义   |
| JS 快照     | facade 初始化分批读取 JSON snapshots                                   | 全 Go 路径必须绕过；混合路径需测量与优化       |
| Go 消息     | `Result.Messages` 为 `[]Warning`                                       | 无通用依赖、资源消息模型                       |
| 生态验证    | 已有 upstream AST、import、nested 等测试                               | 不能外推为全生态验证通过                       |
| 产品入口    | Go API、npm、Node CLI、loaders、WASM                                   | 缺独立 Go CLI 和 npm 原生插件选择入口          |

参考文件：`internal/processor/processor.go`、`internal/nativebridge/nativebridge.go`、`internal/result/result.go`、`packages/postcss-go/src/dispatch.ts`、`packages/postcss-go/src/handle-facade.ts`、`packages/postcss-go/src/plugin-runtime.ts`。

## 3. 总体架构与职责

```mermaid
flowchart TD
    A[Go API / Go CLI] --> C[Go processor]
    B[npm API / Node CLI / loaders] --> P[执行计划与能力检查]
    P -->|native| N[Node-API bulk call]
    N --> C
    P -->|staged / compat| J[JS 宿主与生命周期适配]
    J <--> H[Handle session / patch / revision]
    H <--> C
    C --> R[Go 插件 registry]
    C <--> T[Go AST]
    T --> S[Go stringify / source map]
    S --> O[CSS / map / messages]
```

- Go 持有 AST、节点身份、格式元数据、来源位置和原生插件状态。
- Node 负责 npm 模块加载、动态 JS 配置、JS 回调和工具链接入。
- registry 只创建已编译插件，不负责网络安装。
- planner 在开始插件生命周期前校验执行模式、插件配置和后端能力。
- 一次处理只允许一个调度器推进同一 session；跨文件可以并行。
- 首版混合模式由现有 JS runtime 调度；全 Go 模式由 Go processor 调度。两个调度器必须通过同一套行为契约测试。
- 后续 Go 可暂停调度器是独立优化项目，不能成为首版交付的前提。

## 4. 三种执行模式

### 4.1 native：全 Go 插件链

`CSS → parse → Go lifecycle/plugins → stringify/map → output`。

要求：仅接受原生插件描述；配置必须可编码为 JSON；不允许 JS 函数。npm bulk 一次提交完整任务，返回 CSS、map、messages 和可选诊断。Go CLI 和 Go API 直接调用核心。

CSS-only 返回类型不包含 root。若需要 PostCSS-shaped result/root，必须走显式 AST/session 入口，返回原本的处理后 AST，不能通过重新解析输出 CSS 伪造 root。

### 4.2 staged：显式阶段

用户声明有序 stage，每个 stage 内执行完整生命周期。native stage 只包含原生插件，JS stage 只包含 JS 插件。阶段之间共享同一 AST，不经过 CSS 序列化再解析。

每个 stage 有独立 Prepare 状态、Once、遍历、OnceExit；messages 按实际产生顺序累计。默认仅在全部阶段结束时生成最终 CSS/map。阶段之间重建 visitor dirty 状态，以保证下一个阶段看到整棵树。

该模式不等价于把所有插件合并到一个 PostCSS 数组。API、文档和诊断必须暴露这种差异，不能自动把 compat 插件链拆分为 stages。

### 4.3 compat：共享生命周期

同一个有序插件列表可包含 Go 插件和 JS 插件。统一执行 Prepare、Once、节点事件、修改后重访和 OnceExit，严格保持目标 PostCSS 版本的事件顺序。

单个节点某一事件的 Go A → JS B → Go C 必须按注册顺序执行。不能为了减少跨语言调用，把 C 提前到 B 之前，也不能把 A/B/C 各自执行为整树 pass。

只有通过完整 mixed lifecycle 验收后才能发布此模式；此前请求该模式必须明确报不支持，不允许隐式降级为 staged。

### 4.4 后端能力矩阵（目标）

| 能力              | 独立 Go        | Node native             | 浏览器 WASM              |
| ----------------- | -------------- | ----------------------- | ------------------------ |
| 全 Go 插件        | 是             | 是                      | 后续支持可移植子集       |
| JS 插件           | 否             | 是                      | 保留现有受限能力         |
| staged / compat   | 不适用 JS 阶段 | 分阶段交付              | 不自动承诺与 Node 等价   |
| 文件系统 import   | Go host        | Node/Go resolver 按配置 | 需显式宿主支持，否则拒绝 |
| JS 配置与函数选项 | 否             | JS 模式支持             | 按宿主能力               |
| 同步 CSS helpers  | Go API         | 保留现有 Node 能力      | 延续现有不支持边界       |

## 5. 公共 API 与配置

### 5.1 npm API（拟议）

新增显式入口，保留既有 PostCSS-shaped 调用，不改变其默认执行语义。

```ts
type Json = null | boolean | number | string | Json[] | { [key: string]: Json }

type NativePluginSpec = {
  kind: 'native'
  name: string
  version?: string // 精确版本断言；不触发安装或解析范围
  options?: Record<string, Json>
}

type CssOutput = {
  css: string
  map?: string
  mapFile?: string
  messages: ProcessingMessage[]
  diagnostics?: ExecutionDiagnostics
}

// 新 API；此处只展示主要字段。
processNative(css, { plugins: NativePluginSpec[], from?, to?, map? }): Promise<CssOutput>
processNativeSync(css, { plugins: NativePluginSpec[], from?, to?, map? }): CssOutput

processPipeline(css, {
  mode: 'staged',
  stages: [
    { kind: 'native', plugins: NativePluginSpec[] },
    { kind: 'js', plugins: AcceptedPlugin[] },
  ],
  from?, to?, map?,
}): Promise<CssOutput>

processPipeline(css, {
  mode: 'compat',
  plugins: (NativePluginSpec | AcceptedPlugin)[],
  from?, to?, map?,
}): Promise<CssOutput>
```

上述为接口示意，不是可直接复制的 TypeScript 声明文件。最终 exported types 必须通过仓库类型测试。

- `nativePlugin(name, options)` 创建带内部品牌标识的描述符；真实 JS 插件不能仅凭任意 `kind` 字段被错误分类。
- JSON 配置入口按 schema 识别 native 描述；JS API 使用品牌标识。两者归一化为同一内部执行计划。
- `version` 表示注册插件实现版本，与“对齐的上游版本”分开记录。
- native 不接受函数、undefined、BigInt、NaN/Infinity、循环对象；错误必须指出配置路径。
- CSS-only API 与 PostCSS `Result` 分开；不能让既有 `result.root` 在升级后消失。
- 全 Go 链无源码到 JS root 的隐式转换。空插件链保留既有 process/noWork 的选项语义，由共享策略选择路径。
- 现有 map 回调仅在 Node 宿主归一化；独立 Go 和声明式配置不接受函数。涉及 root 的回调必须走 AST/session 路径，不算纯 bulk 快速路径。

### 5.2 Go API 与扩展点

保留 `api.New(...Plugin).Process(...)`、`Parse`、`StringifyWithOptions`。新增能力以独立接口或可选字段提供：

- `ProcessContext(ctx, css, options)`：取消和超时传播。
- 处理已有 root 的入口：不重新解析、不丢失 input/source/raws；具体命名在 M0 冻结。
- `Registry`：注册描述信息和 factory，创建之后冻结或并发只读。
- `PluginSpec`：Name、Version、Options。
- `CompilePlan`：验证 registry、选项、宿主能力，得到可复用的不可变计划。
- 每次执行由计划创建独立插件实例或独立 Prepare 状态；禁止跨文件共享可变处理状态。
- Host 提供文件读取、解析路径、依赖记录等能力；只有确实需要这些能力的插件声明依赖。

第三方 Go 插件可由 Go 用户直接 import 并编译；要从 npm 调用第三方 Go 插件，需要构建包含该插件的自定义 native artifact。默认 npm 包只识别随包编译的 registry。

### 5.3 registry 描述

每个插件至少包含：唯一 namespaced name、实现版本、options schema/defaults、factory、支持模式、目标平台/宿主能力、是否支持同步执行、对齐的上游包与精确版本、已知差异。

重复名称、版本不匹配、未知插件、非法配置在 Prepare 前失败。一次任务的注册集和配置不可在执行中改变。配置默认值必须可查询，不能因 Node/Go 入口不同而改变。

## 6. 生命周期与遍历契约

### 6.1 生命周期

兼容目标以仓库锁定的上游 PostCSS 版本及其测试为准。M0 记录确切版本和提交/包校验信息，升级时重新运行差分测试。

| 阶段                 | 要求                                                        |
| -------------------- | ----------------------------------------------------------- |
| Normalize / validate | 完成插件展开、类型、options 和 capability 校验              |
| Prepare              | 每次处理创建独立状态；合并规则与上游一致                    |
| Once                 | 按插件顺序；Document 的子 root 行为以 reference oracle 为准 |
| Visitors             | enter、过滤事件、children、exit 的顺序与上游一致            |
| Revisit              | 对相关 dirty 节点再次遍历，直到达到同一稳定状态             |
| OnceExit             | 稳定遍历后按上游顺序执行；不自行发明额外重访轮次            |
| Finalize             | 生成 CSS/map，整理结果并释放临时资源                        |

过滤事件大小写、通配符和空 listener 的行为不可自行推断；需要和上游逐项对照。异步回调必须等待完成后才能推进依赖它的下一个事件。

### 6.2 必须保持的语义

- 插件修改 declaration 的属性和值后，后续 listener 读取到新值。
- 新增、删除、移动、替换、clone、detach 后的遍历符合上游行为。
- 修改另一节点或祖先同样参与 dirty 传播，不能只追踪当前回调节点。
- 对同值赋值不产生无限重访；真实修改按上游规则触发重访。
- 同一 session/node ID 返回同一个 JS wrapper；移动或修改不能替换 wrapper 身份。
- JS 自定义属性、Symbol 和插件闭包状态保留在 wrapper/JS 中；原生插件不假装能读取这些状态。
- JS 的 Promise 失败、Go error 和取消均停止后续生命周期，错误归属到实际插件和事件。
- 同步 API 遇到 thenable 必须报异步不支持，并处理其 rejection；不能只检查函数是否声明 async。
- 一次执行失败后不在另一个后端自动重试，避免重复文件访问、消息或插件副作用。

### 6.3 Go 直接赋值问题

已有 Go 插件可直接 `decl.Value = ...`，这种写法无法自动触发 setter 追踪。不能宣称当前 `Plugin` 接口天然满足 compat。

目标采用两层契约：

1. 保留旧 Go API 的直接字段访问兼容性，明确它属于 legacy 插件接口。
2. 新的可参与 staged/compat 的插件接口使用受控 node view 和 mutation context；修改必须通过 setter、结构方法或显式 `MarkDirty`，不暴露可绕过追踪的可写 AST 指针。

默认拒绝将未声明且未验证修改追踪能力的 legacy 插件放入 compat。需要适配时使用显式 adapter；其完整性和开销单独验证。不能默认通过每个回调前后全树扫描补偿，掩盖性能退化。

Node facade、Go 插件和 handle patch 最终必须共享 dirty/revision 底层实现，避免三套修改规则。对于无限修改，允许调用方设置取消或可选 visit budget；默认不得凭固定次数截断并返回成功结果。

## 7. AST 同步、所有权与 native 边界

### 7.1 同步协议

每个 session 记录递增 revision；结构/属性修改记录受影响节点和父节点。JS snapshot 标记其版本。Go hook 返回受影响 ID/新 revision，JS 在后续可观察读取前刷新相关数据。

进入 Go hook 前提交 JS pending patches；返回 JS 前应用失效信息。结构变化必须更新 parent/children 关系、相关缓存和 traversal 状态；删除节点仍需支持既有 detached wrapper 的合法行为。

跨 session 插入必须使用既有明确定义的迁移/clone 规则，不能拼接两个 arena 的裸句柄。持有游标时修改结构必须有一致的游标更新规则。

### 7.2 传输与能力协商

- bulk process 扩展插件描述和通用 messages，不传递 JS 函数和完整 AST。
- handle 协议增加原生插件实例、hook 调用、revision/失效通知所需操作。
- 使用现有协议生成源生成 Go/TS 常量，不手工编辑 generated 文件。
- 新增 capability 表示原生插件、mixed hooks、mutation revisions、通用消息等；兼容变更增加 minor，破坏性变更增加 major。
- JS 包和 addon 能力不匹配时，在插件执行前失败并提示版本信息；不能降级改变结果。
- 首版可保留现有 snapshot JSON 编码。二进制快照、分页预取等优化必须由 profile 支持。

### 7.3 生命周期和线程

- native async worker 只访问 Go/native 数据，不访问 `napi_value` 或调用 JS。
- JS 回调在所属 Node environment 执行；同一 session 不允许 worker 和主线程同时修改。
- 等待 JS Promise 时持有 session，但不持有会阻塞重入读取的 Go mutex。
- CSS-only 成功、失败和取消都必须确定性释放临时 session；不能依赖 GC 回收这类任务。
- 已返回公共 root 的生命周期继续遵循现有 retained-session/finalizer 契约。
- Worker 终止、panic、Promise rejection、重复 close 不得产生悬挂任务或重复释放。
- Go panic 在 C ABI 边界转成结构化失败，不得穿过 Node-API。
- 取消采用协作式传播；无法强制中断任意阻塞 JS/Go 用户代码，文档必须说明这一限制。

## 8. Result、消息、错误和 source map

### 8.1 通用消息

拟议 `ProcessingMessage` 使用可扩展 type 和 plugin 字段，定义 warning、dependency、dir-dependency、asset 四类标准 payload。资源内容跨 JSON 时使用明确编码，避免字符串/字节混淆。

Go 增加有序通用消息流和 emission API，原有 `Warn` 与 `Warnings()` 保持可用。为避免静默破坏 `[]Warning` 用户，首版新增消息访问器和字段；旧 `Messages` 的迁移须在版本说明中明确，不能直接改类型。

旧 warning 与通用流之间需要单一写入适配，避免重复消息；legacy 插件直接 append warning 的合并顺序必须有测试。标准消息在桥接中不得丢字段；JS 自定义消息在 JS 宿主保留，只有需要跨 bulk 边界时才要求可序列化。

loaders 必须将依赖加入 watch，将资源转交构建工具，将 warning 转成工具链诊断。Go CLI 没有 bundler 时，asset 通过显式输出策略处理，不默默忽略。

### 8.2 错误模型

至少定义以下稳定 code：`UNKNOWN_NATIVE_PLUGIN`、`PLUGIN_VERSION_MISMATCH`、`INVALID_PLUGIN_OPTIONS`、`UNSUPPORTED_EXECUTION_MODE`、`UNSUPPORTED_CAPABILITY`、`UNTRACKED_NATIVE_MUTATION`、`ASYNC_PLUGIN_IN_SYNC_PROCESS`、`PLUGIN_EXECUTION_FAILED`、`PROCESS_CANCELLED`、`NATIVE_PANIC`。

错误携带 plugin、stage（若适用）、event、source location 和 cause（可用时）。已有 CSS syntax error 类型和原始输入定位保持不变。配置错误不得伪装为 CSS 语法错误。插件级失败不保证回滚 AST 或文件副作用，但不得返回成功 CSS；调用方持有的失败 AST 不可作为成功结果复用。

### 8.3 source map

- parse 时保留后续最终映射需要的来源；import 节点保留各自输入文件来源。
- staged 各阶段共享 source 信息，不生成中间 CSS/map 再拼接。
- clone/插入节点遵循明确来源继承规则；人工创建且无来源的节点不得伪造精确原始位置。
- previous map 合成、sourcesContent、inline/external、annotation 和 mapFile 继续由 Go 最终输出处理。
- map 回调的物化次数与现有入口一致，不因 stages 数量重复执行。
- 验收同时检查映射查询结果、文件路径和源内容；不只比较 map JSON 文本。

## 9. 原生插件迁移规格

### 9.1 每个插件必须提交的内容

独立包、registry descriptor、options schema、Go/TS 使用样例、目标上游版本、差异清单、fixture/differential tests、耗时与内存结果、许可证和必要归属信息。

使用 namespaced 原生名称，例如 `@postcss-go/discard-empty`。声称 drop-in 时必须列出完整支持的选项；子集实现明确使用子集说明，不复用上游包名制造完全兼容印象。

### 9.2 迁移顺序

| 批次    | 插件/设施                           | 交付边界                                                          |
| ------- | ----------------------------------- | ----------------------------------------------------------------- |
| P1      | discard-empty                       | 覆盖规则、at-rule 与嵌套删除；精确行为对齐固定上游 fixture        |
| P1      | discard-comments                    | 默认保留重要注释，明确删除策略，验证 raws/map                     |
| P1 后续 | normalize-whitespace                | 不改字符串、转义或依赖空白的语法；通过专门 fixture 后开放         |
| P2 基础 | selector parser、value parser       | 结构化 AST、位置、转义、注释、round-trip；不以正则替代语法解析    |
| P2      | nested 或 nesting                   | 首先只选一个语义目标；Sass 风格与标准 nesting 分开命名、测试      |
| P2      | import                              | resolver、依赖图、循环处理、顺序、多输入 source map 和条件 import |
| P3      | CSS Modules、选定压缩规则           | 复用公共 parser，补齐导出数据、组合依赖和冲突规则                 |
| P4      | Autoprefixer / cssnano / preset-env | 独立扩展项目，明确数据更新、版本与兼容成本                        |

### 9.3 import 特殊要求

定义文件和包解析顺序、相对路径基准、扩展名、去重与循环语义；对固定上游行为做差分。media、supports、layer 条件不能在合并时丢失或重排。

Go host 默认提供文件系统 resolver。Node 自定义 JS resolver 仅在支持回调的宿主模式启用；不得潜入 native bulk worker。浏览器无 resolver 时提前拒绝插件能力要求。

依赖消息覆盖直接和间接输入；读取/解析缓存以内容或可靠文件版本及解析选项为键，watch 变更可失效。首版可不做跨任务缓存，但不能返回陈旧结果。

### 9.4 浏览器目标与大型插件

迁移 Autoprefixer 时需另行冻结 browsers target schema、数据来源、数据版本和更新流程。Node 可解析目标表达式后传标准化目标；纯 Go CLI 必须有明确的等价来源或受限输入格式。不能只实现几个 prefix 就宣称等价。

## 10. CLI、loaders、WASM 与发布

### 10.1 Go CLI

拟议 `cmd/postcss-go` 生成独立二进制，默认使用显式 JSON 配置，首版不执行 `postcss.config.js`。支持输入文件/stdin、输出文件/stdout、from/to、map、原生插件列表和结构化错误。诊断写 stderr，不污染 CSS stdout。

Node CLI 保留现有名称和配置行为；Go 二进制在发行文档中明确区分。纯 Go 配置与 Node 配置中相同的原生选项共用 schema/defaults。

### 10.2 Node 与工具链

Webpack/Rspack/Vite 入口复用同一个 planner，不各自实现插件排序。新增配置显式选择 native/staged/compat，默认保持旧 JS 链行为。检查 previous map、warning、dependency watch、asset emission 和 AST metadata。

### 10.3 WASM

优先移植不需要文件系统和 Node 的 P1 插件。能力矩阵必须随 artifact 发布。Worker bulk 与主线程 handle 路径继续区分；不能因为 Go 插件可编译 WASM，就声称浏览器支持全部 Node 插件和同步 helpers。

### 10.4 构建与版本

沿用现有已声明 native 平台与打包验证矩阵，不由本规格隐式增加平台承诺。每个 artifact 包含 registry manifest、插件实现版本、协议能力和构建版本。

发布 smoke test 在干净项目安装实际打包产物，分别运行 sync/async 原生插件、JS 插件、Worker 和各已发布执行模式。独立 Go 二进制需在无 Node 环境运行。WASM 仅发布经过能力检查的插件集合。

## 11. 性能与诊断

### 11.1 对照组

1. 固定版本 upstream PostCSS + 原 JS 插件。
2. 当前 postcss-go + 相同 JS 插件。
3. 新版 postcss-go + 等价 Go 插件。
4. staged / compat 的代表性混合链，分别解释其语义。

输入覆盖小文件、多文件批处理、大 CSS、频繁 AST 修改、import，以及 maps 开关。分开报告冷启动和预热后运行；记录平台、Go/Node 版本、插件版本和参数。

### 11.2 指标

端到端 p50/p95、CPU、峰值 RSS、Go allocation、GC、native 边界调用数、snapshot 字节数、访问/重访次数和 map 成本。跨 JS/Go 的内存不能只统计其中一侧。

诊断默认关闭。native CSS-only 路径必须证明 JS AST wrapper 数、AST snapshot 传输量、JS 插件回调数均为零；这不禁止 CSS/options/messages 的传输。

### 11.3 性能门槛

M0 先记录可复现基线和噪声，再固定代表性 fixture 及容差。默认提案：不受影响的 JS 链 p50 退化超过 5% 且超出噪声时阻止默认切换；受益链必须报告端到端改善及内存代价。

5% 是待基线验证的发布策略，不是当前实测结论。功能发布可保持 opt-in，但不能在未达标时自动替代旧路径或宣传普遍加速。

## 12. 验证与验收用例

每条验收用例在实现 PR 中关联测试名称和命令；本规格阶段不新增实现测试。

| ID  | 验收内容                                                              |
| --- | --------------------------------------------------------------------- |
| A01 | Go CLI 在无 Node 环境运行 P1 链，输出 CSS/map/messages 正确           |
| A02 | npm native P1 链与 Go API 结果一致，无 JS AST/snapshot/callback       |
| A03 | 未知插件、非法配置、版本/能力不匹配在 Prepare 前失败                  |
| A04 | native/staged/compat 的 mode 和实际计划可检查，不静默改变模式         |
| A05 | 多插件 Prepare/Once/enter/filtered/exit/OnceExit trace 与上游一致     |
| A06 | 插入、删除、移动、替换、clone、跨节点修改和同值赋值重访一致           |
| A07 | Go → JS → Go 修改立即可见，wrapper 身份与 JS 自定义属性保留           |
| A08 | legacy 未追踪修改不能被标记为兼容；受控修改正确传播 revision          |
| A09 | Promise resolve/reject、同步 thenable 错误、重入和取消处理正确        |
| A10 | CSS 语法错误、插件错误和 panic 的归属与资源清理正确                   |
| A11 | previous map、Unicode 位置、多文件 import 和 inline/external map 正确 |
| A12 | warning、依赖、目录依赖、asset 顺序与内容正确，无重复 warning         |
| A13 | stages 无中间 stringify/parse，阶段隔离和最终 map 正确                |
| A14 | 多次/并发执行不泄漏 Prepare 状态；同 session 不发生并发写             |
| A15 | Worker 终止、重复 close、失败循环执行后 session 数无增长              |
| A16 | 打包产物在已声明平台通过 registry、sync/async 与 Worker smoke         |
| A17 | webpack/rspack/vite watch、maps、资源和旧配置不回归                   |
| A18 | WASM 支持子集与 manifest 一致，不支持宿主能力提前拒绝                 |
| A19 | 每个迁移插件对固定上游版本完成选项、边界与真实项目差分                |
| A20 | 四类性能对照、冷/热、RSS、边界和 snapshot 数据可复现                  |

字符串保持类插件比较精确 CSS；语义规范化类插件使用声明过的输出契约，不能通过忽略空白掩盖语法改变。source map 比较解码后位置语义。随机测试重点验证 AST parent/children 一致性、句柄有效性和 mutation 序列。

## 13. 实施阶段与退出条件

| 阶段                | 工作与交付物                                                                                               | 退出条件                                        |
| ------------------- | ---------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| M0 基线与设计冻结   | 固定上游版本；记录现有测试/性能；冻结 API、tracked mutation、messages 迁移方案                             | 行为边界、基线 fixture、性能容差有记录          |
| M1 全 Go 最小闭环   | registry、process 已有 AST 内部入口、bulk plugin specs、CSS-only npm API；两个 P1 插件；测试用统一调度语义 | A02/A03/A10 及 P1 的 A19/A20；不宣称 mixed 可用 |
| M2 Go 产品入口      | 独立 Go CLI、通用 messages、完整生命周期/dirty 契约、声明式配置和发布 manifest                             | A01/A05/A06/A08/A11/A12/A14/A16                 |
| M3 显式阶段         | session 复用、native/JS stage、revision 同步、依赖/资源 loaders 接入                                       | A04/A07/A09/A13/A15/A17；staged 明确 opt-in     |
| M4 严格混合         | 原生 hook 适配统一事件计划、Go/JS 差分、实例生命周期                                                       | A05–A10 在混合插件排列下通过；无阶段化替代      |
| M5 实用插件扩展     | selector/value parser、一个 nesting 目标、import                                                           | 完成各插件 A11/A12/A19/A20 和版本差异文档       |
| M6 发布与可移植子集 | 完整平台打包、WASM P1、兼容矩阵和迁移文档                                                                  | A16–A18；支持模式的完整验收集通过               |
| M7 可选优化/扩展    | 分页快照、二进制传输、Go 可暂停调度器、大型插件                                                            | profile 证明收益；各自独立规格和兼容验收        |

M1 的两个 P1 插件必须通过自己所需的生命周期契约；M2 才是全面契约验收。M5 可在 M2 的 Go 核心稳定后开展，不必等 M4。任何阶段都不能把后续目标写成已支持能力。

## 14. 代码划分与迁移策略

建议新增位置：

```text
internal/pluginregistry/       注册、配置校验、manifest
internal/execution/            计划、模式、capability 校验
internal/processor/            生命周期、已有 AST 处理入口
internal/ast/                  统一 mutation/dirty/revision 基础
internal/asthandle/            session 同步与原生 hook bridge
internal/result/               通用消息和 legacy warning 适配
pkg/plugins/                  原生内置插件及公开 constructors
cmd/postcss-go/                独立 Go CLI
packages/postcss-go/src/       native descriptors、planner、宿主适配
```

具体目录可在实现时按依赖关系调整；`pkg/api` 与公开插件包不能要求外部用户 import `internal` 包。底层 AST/processor 不依赖 Node、CLI 或 npm 配置代码。

迁移采用 opt-in：先新增 `processNative`，保留既有 JS API；再引入 staged，最后开放 compat。旧 Go Plugin、Result 和 root 生命周期的破坏性调整须有迁移文档与明确版本公告。可以通过入口/配置撤回新路径，失败任务本身不得自动回退重跑。

## 15. 决策记录与完成定义

### 15.1 已选定的方向

- 使用 Go 编写、原生编译的插件，静态注册；Node 兼容层可选。
- Go 是 AST 权威状态；全 Go CSS-only 路径不创建 JS AST。
- native、staged、compat 明确分开；不自动分阶段或替换插件。
- 首批迁移 discard-empty 和 discard-comments；复杂插件按公共基础成熟度推进。
- 首版保留 JS 混合调度，之后再依据 profile 决定是否迁移调度器。
- 自定义语法和 browser 同步 helpers 沿用当前支持边界。

### 15.2 M0 必须落定的实现细节

| 决策                         | 默认方向                             | 阻塞范围                       |
| ---------------------------- | ------------------------------------ | ------------------------------ |
| 上游语义版本                 | 使用仓库锁定版本并记录精确标识       | 所有兼容声明                   |
| tracked node view 的 Go 类型 | 新增接口，保留 legacy structs        | M1 插件实现 / M2 / mixed       |
| Go 通用消息公开命名          | 新增有序消息流，保留旧 warning 入口  | M2 和 import                   |
| 公共 AST 返回入口            | 复用 session，不重新 parse 输出      | PostCSS-shaped native API 扩展 |
| nesting 第一个目标           | 优先评估现有 nested fixture 对齐成本 | M5，不阻塞 M1                  |
| 发布性能容差                 | 基线噪声验证后确认 5% 提案           | 默认启用，不阻塞 opt-in        |

项目完成本轮改造的定义：M1–M6 已发布范围的验收通过；文档列清插件版本、选项、模式、后端和差异；纯 Go 使用不依赖 Node；Node 用户可显式选择原生插件并继续使用已验证 JS 生态；性能报告支持实际发布声明。M7 和完整大型插件迁移不属于本轮必需完成项。
