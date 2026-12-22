> 归属：[长期验证原子](../README.md)

# verify-isolation：folders 完整自隔离自检器

零外部租约依赖、直接基于 `.dev-tools/common/localinst/` 验证 `folders` 的自隔离契约，适合在本地与 GitHub Actions `windows-latest` CI 中直接运行。

## 验收内容

1. **同机双实例并发隔离**：同时拉起两份 Go 侧车（及 Windows 下两份真实桌面客户端），核验动态端口不冲突、数据目录隔离、跨实例会话令牌返回 `401`、写操作互不串扰、静默桌面可见窗口为 `0`；
2. **数据目录锁冲突拒绝**：对运行中侧车的数据目录再启第二份实例，断言非零退出并报 `FOLDERS_DATA_DIR_IN_USE`，且不输出 ready 帧、不破坏原实例状态；
3. **端口冲突显式拒绝**：先占用一个本机回环端口，再用 `-port` 启动侧车，断言显式非零退出且不输出 ready 帧；
4. **参数覆盖优先级**：验证侧车与桌面壳均严格遵循 `CLI > Env > launch.local.json > 默认值`，被高优先级覆盖的目录绝不被创建；
5. **零越界与停机清零**：核验 `<dataDir>/webview2`、`<dataDir>/single-instance.json` 收口、毒化 `WEBVIEW2_USER_DATA_FOLDER` 未被创建、全部跟踪端口关闭、残留进程为 `0`、哨兵主目录全空、源码工作区零改动。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-isolation/run.mjs
node .dev-tools/general-verification-tools/verify-isolation/run.mjs --sidecar-only
node .dev-tools/general-verification-tools/verify-isolation/run.mjs --app-dir dist-app/v5-windows/package
```

`eucli-run.json` 入口：`atom-verify-isolation`（归属于 `verify-instances`）。
