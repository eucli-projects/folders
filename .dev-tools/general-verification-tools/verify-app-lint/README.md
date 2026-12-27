> 归属：[应用验证插件](../README.md)

# verify-app-lint：前端与 Rust 桌面壳静态检查插槽

本插件原子负责 `folders` 除 Go 以外的静态检查与 Rust 单测（Go 模块静态门禁统一由 [`.dev-tools/cmd/verify-static-lint`](../../cmd/verify-static-lint/README.md) 覆盖 `.dev-tools`、`backend-go`、`cli` 与 `control`）。

## 覆盖范围

- 默认模式依次执行：
  1. `pnpm run typecheck`（`tsc --noEmit -p tsconfig.json`）
  2. `pnpm run lint`（`eslint .`，类型感知规则 + 禁空 `catch` + `@typescript-eslint/no-floating-promises` + 前端治理规则门禁）
  3. `cargo clippy --manifest-path src-tauri/Cargo.toml --all-targets -- -D warnings`（激活 `src-tauri/Cargo.toml` 中 `[lints.clippy]` 与 `src-tauri/clippy.toml`，附带受控 schema 快照恢复与临时占位自动清理）
- `--rust-test` 模式复用同一套 Rust 零污染保护与 Windows MAX_PATH 规避执行 `cargo test --manifest-path src-tauri/Cargo.toml`。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs --rust-test
node --test ".dev-tools/general-verification-tools/verify-app-lint/**/*.test.mjs"
```
