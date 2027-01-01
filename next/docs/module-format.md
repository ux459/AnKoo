# `.ankoo` 模组格式 v0

一个模组（module）就是一个文件。清单、代码、资源、签名全部装在这一个文件里，因此已经发到用户手机上的客户端可以在**不重新构建**的前提下装载它。

本规范与 `next/tooling/ankoo` 的参考实现一一对应：`ankoo pack` / `inspect` / `verify` / `plan` / `validate` / `keygen`。

## 1. 容器布局

格式版本 1，所有整数小端：

```text
magic      8 字节   "ANKOOPKG"
version    2 字节   格式版本，当前为 1
manifest   4 + N    UTF-8 JSON 清单，上限 1 MiB
payload    4 + M    tar 归档，存放代码与资源，上限 256 MiB
signature  4 + S    Ed25519 签名，上限 1 KiB；长度 0 表示未签名
```

约束：

- 拒绝任何尾部多余字节；
- 长度字段必须小于上限，且不得超出剩余字节；
- payload 内只允许普通文件，路径不得为绝对路径、不得包含 `.` 或 `..` 段；
- `manifest.entry` 声明的文件必须存在于 payload 中；
- `manifest.json` 只作为清单段落存在，不会重复进入 payload。

摘要 `digest = SHA-256(len(manifest) ‖ manifest ‖ len(payload) ‖ payload)`，签名作用在摘要上，因此修改代码、修改资源、修改清单三者任一都会导致验签失败。

## 2. 清单字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `id` | 是 | 反向域名，例如 `official.shell.base`、`official.app.music` |
| `name` | 否 | 展示名 |
| `version` | 是 | 语义化版本 `MAJOR.MINOR.PATCH` |
| `abi` | 是 | 宿主 ABI 版本，当前只接受 `>= 1` |
| `publisher` | 否 | 发布者 |
| `license` | 是 | SPDX 标识，例如 `MPL-2.0`；市场必须展示 |
| `entry` | 否 | payload 内的入口代码路径，例如 `code.wasm` |
| `runtime` | 否 | 入口的引擎，`none`（默认）或 `wasm`；只有 `wasm` 才会执行 `entry` |
| `dynamicViews` | 否 | 由代码绘制、清单只提供降级版的视图 id 列表，需要 `runtime: wasm` |
| `provides.slots` | 否 | 本模组创建的界面区域 |
| `provides.services` | 否 | 本模组导出的能力，供其他模组调用 |
| `requires` | 否 | 装载前必须存在的槽或服务（`slot` / `service` 二选一） |
| `contributes` | 否 | 向已存在区域投放的条目 |
| `capabilities` | 否 | 需要宿主授权的系统能力 |
| `views` | 否 | 视图 id → 视图树，协议见 [view-tree.md](view-tree.md)；`contributes` 引用的视图必须在这里定义 |

`contributes` 条目字段：`slot`（必填）、`view`、`order`（同槽排序，越小越靠前）、`icon`、`label`（BCP-47 语言标签 → 文案）。

### 命名与校验

- `id`、槽、服务：小写字母开头，仅 `a-z 0-9 -`，至少两段点分；
- `view`：标识符，例如 `music.menuEntry`；
- `capabilities`：`domain.verb` 或 `domain.verb:scope`，例如 `fs.read`、`fs.read:music-library`；
- 同一清单内不得重复声明同一个槽、同一个服务、同一个 `(slot, view)`；
- 允许贡献但禁止提供 `kernel.*`，见下一节；
- 至少声明 `provides`、`requires`、`contributes` 之一，空模组被拒绝。

## 3. 保留槽

内核独占以下区域，任何模组**只能贡献、不能提供**：

```text
kernel.root      根界面：谁占据它，谁就是当前外壳
kernel.boot      启动序列：可插入启动步骤
kernel.overlay   全局覆盖层：面板、悬浮窗
kernel.locale    文案与语言覆盖
kernel.theme     主题令牌
```

这条规则是"外壳也是插件"的落点：`official.shell.base` 往 `kernel.root` 投放 `base.shell`，因此它决定三横线菜单与大厅；换成第三方外壳时，只需另一个模组投放 `kernel.root`，`kernel.overlay` 上的悬浮面板不受影响。

## 4. 拼接规则

`ankoo plan` 计算的就是这些规则，内核渲染一帧之前跑的就是同一个函数：

1. **内核优先**：`kernel.*` 始终由内核提供；
2. **唯一提供者**：同一个槽或服务被两个模组提供时判定为冲突，拒绝装载；
3. **悬空即等待**：贡献指向无人提供的槽时进入 `pending`，不报错、不丢失，提供者出现后自动挂载；
4. **依赖决定顺序**：`requires` 建立有向边，提供者一定先于消费者装载；出现环则整体失败；
5. **没有外壳就降级**：无人占据 `kernel.root` 时，内核用内置的最小降级外壳渲染，保证用户至少还能打开市场。

`pending` 与降级外壳共同保证了一件事：**用户安装顺序任意，平台都不会白屏或丢条目**。

## 5. 信任与签名

签名只回答"这是谁发布的"，不回答"这是否安全"。

```text
bundled  随客户端打包，官方签名，不可删除但可停用、可被市场新版本覆盖
market   下载安装，官方或第三方签名，可卸载（用户数据按声明保留或清理）
```

未签名包只允许在开发模式装载。市场必须校验签名并把 `license`、`publisher`、`capabilities` 在安装前展示给用户。

## 6. ABI 协商

装载顺序固定为：验签 → 读清单 → 校验 `abi` → 展示能力 → 用户授权 → 加入待挂载队列。

`abi` 高于宿主支持版本时**必须拒绝**并给出明确原因，不允许"尽量跑"。

## 7. 生命周期

```text
downloaded → verified → authorised → pending → mounted → running
                    ↘ rejected                 ↘ disabled → unmounted
```

- `pending`：清单已接受，但所需槽或服务尚未出现；
- `disabled`：用户停用，贡献整体隐藏，用户数据不动；
- `unmounted`：卸载后贡献退回 `pending` 或彻底移除，取决于该槽是否仍存在。

安装、停用、卸载与审批裁决的平台行为见 [market.md](market.md)。

## 8. 参考实现用法

```sh
# 校验一个模组目录（manifest.json + 代码 + 资源）
ankoo validate -dir next/examples/official.app.music

# 生成发布密钥
ankoo keygen -out publisher

# 打包成单文件并签名
ankoo pack -dir next/examples/official.app.music -out music.ankoo -key publisher.key

# 检查内容与摘要
ankoo inspect music.ankoo

# 校验签名
ankoo verify -pub publisher.pub music.ankoo

# 计算装载计划（这就是内核决定"菜单里有哪些条目"的地方）
ankoo plan official.shell.base.ankoo official.app.music.ankoo

# 渲染第一帧，并按顺序回放点击
ankoo frame official.shell.base.ankoo official.app.music.ankoo -locale zh -click base.hamburger,music.menuEntry
```

`plan` 的实测输出：

```text
Load order: official.shell.base -> official.app.music

kernel.root
  - base.shell          order=0   by official.shell.base

shell.menu.items
  - music.menuEntry     order=20  by official.app.music  (音乐)

shell.hall
  - music.hallCard      order=30  by official.app.music
```

只装音乐、不装外壳时：

```text
pending (waiting for a provider):
  - official.app.music wants to fill "shell.menu.items" (no module provides it yet)

shell: no module claims kernel.root, the built-in fallback shell renders
```

## 9. 代码与视图的关系

`runtime` 未声明时，`entry` 只是随包文件，不会被装入任何引擎；纯声明式模组（`official.shell.base` 等）不声明 `entry`。

`runtime: "wasm"` 时，内核装载 `entry` 指向的模块，并按 [wasm-abi.md](wasm-abi.md) 调用它。视图来源的优先级：

1. 视图 id 出现在 `dynamicViews` 里，且代码返回了有效视图 → 用代码的；
2. 否则用 `views` 里声明的降级视图；
3. 都没有 → 该区域显示 `missing view` 文本，不影响其他模组。

降级视图不是"错误路径"：模组可以按自身状态返回空（长度 0），让内核回落到清单版本；代码装载失败时同样回落到清单版本，并写一条 `runtime.failed` 审计，界面继续可用。

## 10. v0 尚未实现

- 差量渲染、虚拟列表、手势与动画描述；
- 市场服务与密钥信任列表；
- 内置模组清单（`bundled` 通道的打包与签名流水线）。
