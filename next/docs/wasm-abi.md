# 宿主 ABI v0

模组可以有代码。代码跑在 WebAssembly 里，和宿主之间只有一小撮固定接口：**一个导入就是一项能力**，清单没声明就不会生效。

本规范与 `next/tooling/ankoo` 的参考实现（`abi.go` / `runtime.go`）一一对应；`ankoo wasmgen` 能直接写出符合它的模块，`examples/official.app.notes` 就是一个真实可装的例子。

## 1. 模块契约

清单里声明 `"runtime": "wasm"` 的模组，`entry` 必须是一个 `.wasm` 文件。内核装载后按下表校验导出。

| 导出 | 必需 | 签名 | 语义 |
| --- | --- | --- | --- |
| `memory` | 是 | — | 线性内存，宿主只通过它读写参数与结果 |
| `ankoo_abi` | 是 | `() -> i32` | 模块说话的 ABI 版本，当前必须是 `0` |
| `ankoo_alloc` | 是 | `(size i32) -> i32` | 由模块分配参数缓冲区，宿主不猜地址 |
| `ankoo_view` | 是 | `(idPtr i32, idLen i32) -> i64` | 返回视图 JSON，见第 5 节 |
| `ankoo_invoke` | 否 | `(actPtr i32, actLen i32) -> i64` | 处理一个动作，返回下一棵视图 |

一次取视图的完整时序：

```text
宿主  ankoo_alloc(len(viewID))        -> ptr
宿主  把 viewID 的 UTF-8 写进 ptr
宿主  ankoo_view(ptr, len(viewID))    -> packed
packed >> 32 = 结果地址，packed & 0xFFFFFFFF = 结果字节数
宿主  从结果地址读 JSON，解析成视图树
```

`packed` 的长度为 `0` 表示"这个视图我没有内容"，内核回落到清单里的降级视图。

限额（超限即拒绝，不截断）：

| 项目 | 上限 |
| --- | --- |
| 线性内存 | 256 页 = 16 MiB |
| 单次返回的视图 JSON | 2 MiB |
| 单条审计文本 | 512 字节 |
| ABI 版本 | `0`，版本不符直接拒绝装载 |

`ankoo_abi` 返回别的值时，内核**拒绝装载**而不是猜测兼容性：ABI 的每次破坏性变更都会推进这个数字。

## 2. 导入表

宿主实现的导入模块名固定为 `ankoo`。所有导入都会被链接（这样失败发生在调用点，而不是装载点），但只有清单 `capabilities` 里声明过对应能力的调用才会被执行。

| 导入 | 签名 | 需要的能力 |
| --- | --- | --- |
| `ankoo_fs_read` | `(path i32, pathLen i32, buf i32, bufCap i32) -> i32` | `fs.read` |
| `ankoo_fs_write` | `(path i32, pathLen i32, data i32, dataLen i32) -> i32` | `fs.write` |
| `ankoo_audit_append` | `(ptr i32, len i32) -> i32` | `audit.append` |
| `ankoo_approval_request` | `(ptr i32, len i32) -> i32` | `approval.request` |
| `ankoo_model_infer` | `(prompt i32, promptLen i32, out i32, outCap i32) -> i32` | `model.infer` |
| `ankoo_net_fetch` | `(url i32, urlLen i32, out i32, outCap i32) -> i32` | `net.fetch` |

语义：

- `ankoo_fs_*` 读写的是**模组自己的数据区**，`path` 是键而不是路径。v0 没有共享文件系统，所以 `..`、绝对路径这类逃逸在结构上不存在；
- `ankoo_audit_append` 往只追加的审计日志里写一行 `module.log`；
- `ankoo_approval_request` 生成一条待审批请求，归属该模组，用户裁决后写入审计；
- `ankoo_model_infer` 与 `ankoo_net_fetch` 由内核服务提供。v0 的参考宿主没有提供者，一律返回 `-4`（不可用），这是正常回答而不是崩溃：装了什么提供者由市场决定；
- 写入型导入（`buf` / `out`）在容量不足时返回 `-3`，绝不截断。

## 3. 返回码

| 值 | 含义 |
| --- | --- |
| `>= 0` | 成功；正数是写入的字节数 |
| `-1` | 能力未声明，已拒绝并写审计 |
| `-2` | 指针或长度越出线性内存 |
| `-3` | 调用方给的缓冲区太小 |
| `-4` | 宿主没有该服务的提供者 |
| `-5` | 数据区里没有这个键 |
| `-6` | 提供者出错 |

模组必须处理负值；宿主永远不 panic、不静默截断。

## 4. 能力判定

- 清单 `capabilities` 是白名单，判定在**调用时**做：链接不会失败，越权调用返回 `-1`；
- 声明可以带作用域，`net.fetch:api.example.com` 满足 `net.fetch`，反之不成立；
- 每次会话里，同一模组对同一导入的拒绝只写一条审计（`capability.deny`），既不刷屏也不丢证；
- 拒绝之后模组照常运行：界面还在，只是那件事没做成。平台不会因为一次越权就把整个模组摘掉。

## 5. 返回的视图

`ankoo_view` / `ankoo_invoke` 返回的是 [view-tree.md](view-tree.md) 里定义的单棵视图树，UTF-8 JSON，例如：

```json
{
  "id": "notes.main",
  "kind": "shell",
  "children": [
    { "id": "notes.back", "kind": "button", "text": { "zh": "返回" }, "action": { "type": "back" } },
    { "id": "notes.add", "kind": "button", "text": { "zh": "新建便签" },
      "action": { "type": "invoke", "target": "notes.add" } }
  ]
}
```

内核按同一套规则校验（节点种类、动作、槽、文案），不合格的树会被拒绝、回落到降级视图，并写一条 `view.rejected` 审计：模组不能靠返回怪东西绕过渲染约定，也不能悄悄坏掉。

节点里的 `slot` 由内核展开；模组不需要知道谁填进来。

### 动作

`action.type = "invoke"` 且触发节点属于当前模组时，内核调用它的 `ankoo_invoke`：

- 返回非空视图 → 该视图**立刻成为当前屏幕**，不压栈，因此"返回"仍然离开这个模组；
- 返回空（长度 0）或模块没有导出 `ankoo_invoke` → 只记录一次调用，界面不变。

`navigate`、`toggle`、`back`、`approval` 由内核处理，见 [view-tree.md](view-tree.md)。

## 6. 宿主不提供什么

v0 的运行时里没有文件系统、没有环境变量、没有网络、没有进程与线程，也没有其他模组的句柄。能被感知的外部世界只有第 2 节那六个导入。这是"能力即导入"的全部含义：想加一项能力，就加一个导入并推进 ABI 版本，而不是给沙箱开个方便的口子。

## 7. 版本与兼容

- ABI 版本只增不减；加减导入、改变参数形状、改变返回码含义都算破坏性变更；
- 内核拒绝自己不认识的版本，市场负责在安装前提示"这个模组需要更新的客户端"；
- 清单里的 `abi` 是**模组格式**版本（当前 `>= 1`），和这里的**宿主 ABI 版本**是两件事，不要混用。

## 8. 参考工具与示例

```sh
# 把一棵视图树写成真正符合 ABI v0 的模块
ankoo wasmgen -view @view.json -invoke @after.json \
  -imports ankoo_fs_read,ankoo_fs_write -out code.wasm
```

- `examples/official.app.notes`：`dynamicViews: ["notes.main"]`，界面由 `code.wasm` 返回，"新建便签"走 `ankoo_invoke`；
- `examples/dev.capability.probe`：故意调用没声明的 `ankoo_audit_append` 与 `ankoo_net_fetch`，用来验证拒绝路径与审计（`ankoo sim` 会打印这两条 `capability.deny`）。

`wasmgen` 只是参考实现：真正的模组用任何能编译到 wasm 的语言写，只要满足第 1 节的导出与第 2 节的导入形状。

## 9. 与 TS 宿主的关系

浏览器与 WebView 自带 WebAssembly，TS 宿主用同一个 ABI、同一批导入名、同一套返回码，把导入实现成 JS 函数即可；差别只在引擎（WebKit 的 wasm 而非 wazero），不在契约。参考实现（Go + wazero）因此既是可执行规范，也是行为基准：任何宿主跑出的帧、拒绝与审计都应当与它一致。
