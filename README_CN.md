# tokdust

**LLM 上下文空间的 `dust` / `ncdu`** —— 零依赖 Go 单二进制 CLI，毫秒级定位代码仓库中消耗 AI 上下文窗口的“令牌灰尘（Token Dust）”，自动生成 `.cursorignore` / `.claudeignore` / `.aiignore` 规则，并在 CI 中拦截 PR 上下文膨胀。

[English README](README.md)

## 核心特性

- **`dust` 风格上下文剖析**：按目录与文件输出水平柱状图、主流模型上下文占比（Claude Sonnet/Opus、GPT-5、Gemini 2.5 Pro、DeepSeek V3）与单次输入成本估算。
- **8 类内置膨胀检测规则（`DUST001`–`DUST008`）**：自动捕获锁文件、压缩/打包产物、自动生成代码、大体积 SVG 与 Base64 Data URI、超大测试夹具/快照、未忽略的构建/Vendor 目录、超长单行文件与超阈值大文件。
- **AI 忽略规则优化器（`tokdust ignore`）**：兼容 `.gitignore`、`.cursorignore`、`.claudeignore`、`.copilotignore`、`.aiignore`、`.repomixignore`，一键导出带精确节省 Token 注释的忽略文件。
- **PR Diff 令牌增量门禁（`tokdust diff`）**：计算工作区、`--staged` 或 `--base main` 的净增 Token 与新增灰尘文件，配合 `--max-delta` 拦截膨胀 PR。
- **多格式报告与零 CDN 离线 HTML 面板**：支持 `text`、`json`、`markdown`、`sarif`（SARIF 2.1.0）以及 `--html` 交互式本地仪表盘。

## 快速上手

```bash
go install github.com/zhaizhoux/tokdust/cmd/tokdust@latest

# 无需任何仓库配置，1 秒体验内置多语言演示
tokdust --demo

# 扫描当前仓库并生成离线交互式 HTML 报告
tokdust . --html tokdust-report.html

# CI 预算门禁与忽略规则生成
tokdust check . --budget 150k
tokdust diff --staged --max-delta 5k
tokdust ignore --target claude --write
```

## 开源协议

MIT © 2026 zhaizhoux
