# 视图树协议 v0

宿主只认一种输入：视图树（view tree）。模组不碰 DOM、不碰原生控件、不碰像素，只描述一棵树；内核负责把它画出来。这就是同一份 `.ankoo` 能在所有平台长得一样的原因。

同一棵树有两个来源：清单里的 `views`（声明式），或模组代码通过 `ankoo_view` 返回（见 [wasm-abi.md](wasm-abi.md)）。内核按同样的规则校验、展开、渲染，两者没有区别。

参考实现：`next/tooling/ankoo/kernel.go` 与 `view.go`；用 `ankoo frame` 可以直接看到任何一组模组最终渲染出的树。

## 1. 节点

```json
{
  "id": "music.menuEntry",
  "kind": "button",
  "icon": "assets/music.svg",
  "text": { "en": "Music", "zh": "音乐" },
  "action": { "type": "navigate", "target": "music.main" },
  "collapsed": false,
  "slot": "",
  "children": []
}
```

| 字段 | 说明 |
| --- | --- |
| `id` | 可点击节点的唯一标识；内核按它派发事件，测试与 CLI 也按它操作 |
| `kind` | 见下表 |
| `text` | 语言标签 → 文案，内核按当前语言取，缺失回落 `en` |
| `icon` | 资源路径，由内核解析，模组不给字节 |
| `action` | 用户激活时发生什么 |
| `collapsed` | 初始是否折叠（仅对有子节点的容器有意义） |
| `slot` | 仅 `slot` 节点使用：此处插入别人贡献的内容 |
| `children` | 子节点 |

### 节点类型

```text
shell   stack   row    column  grid
card    list    text   icon    button
divider spacer  image  slot
```

`slot` 是唯一的"动态"节点：它不属于本模组，而属于内核的拼接机制。

## 2. 动作

| 类型 | 目标 | 行为 |
| --- | --- | --- |
| `navigate` | 视图 id | 压栈并打开该视图，优先在当前所属模组里找，再全平台查找 |
| `toggle` | 节点 id | 切换该容器的折叠状态，配套 `collapsed` 使用 |
| `back` | 无 | 弹栈，回到上一个界面 |
| `approval` | 动作描述 | **不执行**，生成一条待审批请求 |
| `invoke` | 内核服务名 | 调用内核服务，例如 `market.open` |

`approval` 是安全边界：模组永远不能"顺手执行"危险动作，只能申请。

## 3. 槽（slot）与拼接

模组在视图里放一个 `slot` 节点，内核就把所有贡献到该槽的视图按 `order` 展开进去：

```json
{ "id": "base.menu", "kind": "column", "collapsed": true,
  "children": [ { "kind": "slot", "slot": "shell.menu.items" } ] }
```

于是 `official.app.music` 只要贡献 `shell.menu.items`，音乐就会出现在菜单里——它不需要知道菜单怎么画、排序如何、其他插件有哪些。

规则：

- 槽的内容完全由其他模组的 `contributes` 决定，提供者自己不放东西；
- 无人提供的槽不渲染，但贡献会留在 `pending`；
- 槽节点的子节点必须为空，否则视为清单错误。

## 4. 覆盖层

`kernel.overlay` 不属于任何界面，内核在**每一帧**把它叠在当前界面之上：

```text
shell #kernel.frame
  shell #base.shell        ← 当前界面
  stack #kernel.overlay    ← 永远在最上层
    card #team.panel
```

这就是 Agent Team 能在用户浏览音乐、写代码时始终显示状态的原因。

## 5. 归属与导航

每个节点在解析时被盖上 `owner`（所属模组）。这意味着：

- `navigate` 先在该节点的 owner 里找目标视图，找不到再全平台查找；
- 谁触发的动作、谁申请的审批，都能追溯到具体模组，审计才有意义；
- 模组无法通过伪造视图 id 去劫持别人的界面。

导航栈保存在内核，`back` 只能回到本会话确实到过的地方。

## 6. 本地化

文案是数据，不是代码：

```json
{ "text": { "en": "Menu", "zh": "菜单" } }
```

内核按当前语言取值，缺失回落 `en`，再缺失取字典序第一个。外壳模组可以向 `kernel.locale` 贡献语言项，因此"界面语言"本身也是可插拔的。

## 7. 降级外壳

没有任何模组占据 `kernel.root` 时，内核渲染内置的最小外壳：一句提示 + 一个"打开市场"按钮。它存在的唯一目的是避免空白屏幕，不是产品形态。

## 8. 渲染输出

`ankoo frame` 打印的就是渲染器应当绘制的内容：

```text
shell #kernel.frame
  shell #base.shell
    row #base.topbar
      button #base.hamburger "菜单" icon=menu [toggle base.menu]
    column #base.menu
    stack #base.hall
      slot ->shell.hall
        card #music.hallCard
          text "音乐库"
```

`column #base.menu` 没有子节点，表示菜单当前是收起的。

## 9. 宿主必须遵守的约定

1. 只接受视图树，不接受模组提供的任何代码片段、样式或 DOM；
2. `slot` 的展开顺序由内核按 `order` 决定，模组不可干预；
3. `approval` 一律入队，不允许宿主"顺手执行"；
4. 语言、主题令牌只从内核取，模组只引用名字；
5. 参考实现（Go）是行为基准，TS 宿主必须逐条对齐，见 [adr-001-host.md](adr-001-host.md)。

## 10. v0 未实现

- 差量更新（目前每帧重建整棵树）；
- 虚拟列表与超长内容裁剪；
- 手势、拖拽、动画描述；
- WASM 模组在运行时计算视图（当前视图来自清单声明）。
