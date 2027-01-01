# AnKoo（新世代）

全平台创意平台。平台本身只做四件事：**装载、鉴权、渲染、存储**；连外壳、IDE、Agent Team 都是可替换的 `.ankoo` 模组。

一个模组就是一个文件，装完即生效，不需要重新构建客户端。

## 目录

```text
docs/        格式、视图协议、宿主 ABI、内核服务、市场、宿主选型
examples/    官方模组源目录（可打包为 .ankoo），含一个真正跑 wasm 的模组
tooling/ankoo/  参考内核 + 打包/校验/装载/模拟 CLI（Go，唯一依赖 wazero）
```

## 文档

| 文档 | 内容 |
| --- | --- |
| [module-format.md](docs/module-format.md) | `.ankoo` 容器布局、清单字段、拼接规则 |
| [view-tree.md](docs/view-tree.md) | 视图树协议：节点、动作、槽、覆盖层、本地化 |
| [wasm-abi.md](docs/wasm-abi.md) | 宿主 ABI v0：导出、导入、能力映射、返回码 |
| [kernel-services.md](docs/kernel-services.md) | 审批、审计、模型凭证、实例权限 |
| [market.md](docs/market.md) | 信任等级、生命周期、审批裁决、审计 |
| [adr-001-host.md](docs/adr-001-host.md) | 宿主为何用 TypeScript + WebView |

## 命令

```sh
cd tooling/ankoo && go build -o ankoo .

./ankoo validate -dir ../../examples/official.app.music
./ankoo pack     -dir ../../examples/official.app.music -out music.ankoo
./ankoo inspect  music.ankoo
./ankoo plan     shell.ankoo music.ankoo
./ankoo frame    shell.ankoo music.ankoo -locale zh -click base.hamburger,music.menuEntry
./ankoo sim      -examples ../../examples -locale zh
./ankoo wasmgen  -view @view.json -imports ankoo_fs_read -out code.wasm
```

`ankoo sim` 回放完整用户旅程：安装、点击、审批、停用、卸载，最后打印只追加的审计日志。

`ankoo wasmgen` 把一棵视图树写成真正符合宿主 ABI v0 的 wasm 模组，让作者在装 SDK 之前就能验证宿主契约；`examples/official.app.notes` 的 `code.wasm` 就是这样生成的。

## 状态

已实现：单文件容器与签名、清单校验、装载计划、视图树渲染、点击路由、降级外壳、覆盖层、安装/停用/卸载、审批与审计、wasm 运行时（能力按清单授予，未声明即拒绝并写审计）、模组自行计算视图与处理动作。

未实现：TS 宿主、市场网络协议、差量渲染、模型与网络提供者（接口已就位，一律返回"无提供者"）。
