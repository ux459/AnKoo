# 内核服务契约 v0

内核只做四件事：**装载、鉴权、渲染、存储**。另外有四个服务必须留在内核里，因为它们的存在意义就是"插件无法绕过"。

任何模组——包括官方 Agent Team 与 IDE——都只能通过这些契约访问系统。

## 1. 为什么必须放在内核

| 服务 | 若下放给插件会发生什么 |
| --- | --- |
| `approval` | Agent 自己实现审批，等于自行决定是否拦截自己，审批形同虚设 |
| `audit` | 并发写入互相覆盖，日志可被篡改，事后无法复盘 |
| `model.infer` | 模型密钥随插件分发即公开，配额无法限制，成本失控 |
| `permission` | 权限绑定在 `.ankoo` 文件上，同一插件的只读实例与可写实例无法区分 |

## 2. `approval`：危险动作的人工闸门

模组不能直接执行危险动作，只能提交申请：

```json
POST approval.request
{
  "action": "proc.spawn",
  "summary": "run: npm test",
  "detail": { "command": "npm test", "cwd": "/workspace/ankoo" },
  "requestedBy": "official.agent.team",
  "sessionId": "s-7f2a",
  "ttlSeconds": 600
}
```

```json
{
  "approvalId": "ap-2c91",
  "state": "pending",
  "expiresAt": "2026-12-31T04:10:00Z"
}
```

裁决：

```json
POST approval.decide
{ "approvalId": "ap-2c91", "approve": true, "note": "reviewed" }
```

规则：

- 默认全部拒绝，只有显式批准才执行；
- 过期即失效，不允许"批准一次、永久生效"；
- 每次裁决都写入审计，包括拒绝；
- 审批界面本身由外壳模组渲染，但**裁决权在内核**，外壳只能调用，不能代替。

## 3. `audit`：只能追加的记录

```json
POST audit.append
{
  "sessionId": "s-7f2a",
  "module": "official.agent.team",
  "action": "proc.spawn",
  "decision": "approved",
  "approvalId": "ap-2c91",
  "exitCode": 0,
  "durationMs": 4210,
  "outputBytes": 1832
}
```

规则：

- 单写者，内核串行追加，模组之间不共享写句柄；
- 只追加，不提供修改与删除接口；
- 记录包含决策、退出码、耗时、输出大小，便于事后复盘；
- 导出能力属于内核设置页，不属于任何模组。

## 4. `model.infer`：凭证与配额的唯一出口

```json
POST model.infer
{
  "sessionId": "s-7f2a",
  "model": "default",
  "messages": [ ... ],
  "maxTokens": 2048
}
```

规则：

- 密钥只存在于内核，模组拿到的是调用结果，不是凭证；
- 按会话实例分配配额（tokens / 时长 / 并发），超限返回可识别的错误码；
- 调用与用量进入审计（内容可按用户设置脱敏，用量必须记录）。

## 5. `permission`：绑定实例，不绑定文件

权限下发到**会话实例**，而不是 `.ankoo` 文件：

```json
{
  "sessionId": "s-7f2a",
  "module": "official.agent.team",
  "profile": "reviewer",
  "granted": ["fs.read:workspace", "editor.diff"],
  "denied": ["proc.spawn", "fs.write"]
}
```

同一个 Agent Team 模组可以同时存在多个实例：`reviewer` 只读、`builder` 可写可跑测试、`planner` 只能读任务板。这样"多个智能体协作"才是可控的，而不是所有成员共享同一把钥匙。

## 6. 模组之间怎么互相调用

模组导出服务，其他模组通过能力总线调用，**不允许直接引用彼此代码**：

```json
// official.ide 导出
{ "provides": { "services": ["workspace.files", "editor.buffer", "tasks.run"] } }

// official.agent.team 消费
{ "requires": [ { "service": "workspace.files", "reason": "agents read project files" } ] }
```

加载器按 `requires` 建立拓扑序，保证 `official.ide` 先于 `official.agent.team` 挂载；出现环直接失败，不做部分装载。

## 7. 与 `.ankoo` 格式的关系

- `capabilities` 声明的是"我要用哪些内核服务"，不是"我拥有这些权限"；
- 首次安装时一次性展示并授权，危险能力仍需逐次审批；
- 未声明的能力在调用时被内核直接拒绝，并记入审计。

代码模组访问这四个服务的唯一通道是宿主导入，一个导入对应一项能力，形状见 [wasm-abi.md](wasm-abi.md)。格式细节见 [module-format.md](module-format.md)。

## 8. v0 未实现

- `model.infer` 与 `net.fetch` 的提供者（接口与拒绝路径已在运行时里，参考宿主一律返回"无提供者"）；
- 配额与限流的存储后端；
- 审计的签名与轮转；
- 多实例权限模板的持久化。
