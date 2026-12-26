# 验证手册

[开发入口](../AGENTS.md) · [架构与约束](architecture.md) · [现场操作](../README.md)

## 本地复现

按 [go.mod](../go.mod) 准备 Go，另需 Git、Node.js 20+ 和 Chrome。首次或依赖变化时安装锁定版本。以下命令从仓库根目录执行。

```sh
npm ci --prefix checks --ignore-scripts
node checks/verify.cjs
```

想看浏览器实际操作时，改用下方命令。它会打开独立的 Chrome 窗口，放慢点击，完成后自动退出。不要在窗口内手动干预。

```sh
node checks/verify.cjs --headed
```

[验证入口](../checks/verify.cjs) 顺序执行像素算法测试、[前端契约与逻辑测试](../checks/frontend.test.cjs)、[发布与更新配置检查](../checks/release.test.cjs)、本机及 Windows x64 交叉静态检查与 GUI 编译、Go 测试（含架构规则与 [HTTP API 契约测试](../api_contract_test.go)），再编译临时测试程序，运行性能和 [Chrome 场景](../checks/browser.cjs)。每次使用新的端口、活动、交付目录和浏览器上下文。测试只驱动内置虚构样例，文件夹选择由脚本替代。无需启动正式程序。默认无头模式没有桌面窗口；如本机浏览器不在默认路径，可通过环境变量 `BOOTH_CHROME` 指定可执行文件。

## 如何读结果

- 任何一步退出非零，整体验证失败。命令行标明步骤。浏览器开始后，会在 `checks/results/` 的本次子目录生成 `report.html`，可离线查看各步截图、运行环境和结果。报告仅记录浏览器部分，完整结果以命令退出码为准。
- [Windows CI](../.github/workflows/windows.yml) 使用同一入口。Artifacts 中的 `BoothSelect-UI` 保存报告及三张候选图，`BoothSelect-Performance` 保存本轮性能数据，保留 14 天。性能超限后仍会尝试浏览器检查，最终退出非零。若前置检查已失败，先看工作流日志。
- 浏览器异常时对照最后成功步骤和失败页面，使用可见模式重跑。修复后补可重复断言。报告仅用于虚构样例，不录制带本机会话凭据的网络跟踪。另行分享命令行日志前，检查并遮挡本机路径。
- 文档入口和本地链接由 [仓库检查](../harness_test.go) 校验。变更后先运行 `go test -run TestRepositoryGuide .`，再跑完整验证。外部链接需要另行核对。

## 回归检查和维护

### 性能

[性能测试](../performance_test.go) 在临时目录生成样例，每项预热一次，单独计时三次取中位数。打开同一轮的 `performance.json` 查看平台、架构、Go 版本、CPU 数、每轮毫秒数、基线、上限和判定。缺失指标基线或中位数超过[对应系统基线](../checks/baselines/performance.json)的 1.75 倍会失败。容差为共享机器的调度和磁盘波动留出空间，主要识别明显退化。

| 指标 | 每轮工作 |
| --- | --- |
| scan1000 | 扫描 Prints、Originals 中 1,000 个小文件，含 991 份几何图案副本，读取摘要并排序 |
| thumbnail8 | 8 次解码 1600×1000 JPEG、缩放、旋转、编码，排除磁盘缓存和网络 |
| export9 | 9 张虚构图片交付到新的目录，含来源复查、复制、核验和发布 |

单跑可用 `go test -count=1 -run '^TestPerformanceRegression$' -v . -args -performance-report=checks/results/sample.json`，先创建 results 目录且文件须不存在。普通 `go test ./...` 只检查阈值算法，统一入口另行执行计时。

macOS 初始基线取本机三次完整运行的中位数上界向上取整。[首轮 Windows x64 CI](https://github.com/polaris-cloud/booth-select/actions/runs/49304474976) 使用 2 个逻辑 CPU，三项中位数分别为 97.666、398.658 和 162.213 毫秒，向上取整作为初始基线。Linux 预算暂估。超限时先在同类空闲机器上复测，比较改动前后至少三轮，排查环境和真实退化。只有负载或运行环境有意变化时才调整基线，在 PR 附数据和理由。可在临时副本将当前平台 scan1000 改为 0.01，验证非零退出及 JSON 中的失败结果。

### 视觉

固定 Chrome 视口 1240×800、设备像素比 1，等待字体及目标图片加载，禁用截图动画。自动比较首页、三张拼版网格和首张大图。其余步骤包含动态路径、时间或交互状态，继续人工看报告。初始参考来自 ac2b154 的 macOS Chrome 159 和[同一版的 Windows Chrome 158 报告](https://github.com/polaris-cloud/booth-select/actions/runs/49116713325)，仅含虚构图形界面。

[比较器](../checks/visual.cjs) 对不透明截图逐像素检查 RGB。任一通道差值超过 24 记为一个差异，超过画面 0.2%（1,984 像素）、尺寸变化、缺图或场景未执行都失败。已有参考图时，超限报告内含实测图、参考图和红色差异图。可在临时副本给页眉加红色背景后运行统一入口验证。字体、Chrome 升级和机器配置也可能引入差异，先在原环境复核。

普通检查只在新的运行目录生成候选 PNG。需要更新时，逐张核对页面文字、按钮位置、虚构图片和脱敏情况。确认设计变更后，手动将对应的 `welcome.png`、`prints.png` 或 `viewer.png` 从本轮结果复制到 `checks/baselines/<平台>/` 的同名位置。Windows 用 win32，macOS 用 darwin。其他平台首次会报告缺图，按同一流程审核后才能增加。禁止跨平台复制或批量接受。重新运行验证，在 PR 记录参考提交、平台、Chrome 版本和变更理由。

### 架构

执行 `go test -count=1 -run TestArchitecture .`。正反例包括本地读取、导入别名、修改原件、监听所有网卡、错误的更新目标和外部资源。规则范围、修复原则及限制见[架构说明](architecture.md)。

## 验证边界

| 证据 | 可以证明 | 仍需验证 |
| --- | --- | --- |
| [文件测试](../workflow_test.go) 和 [保护措施测试](../safety_test.go) | 临时目录过滤、摘要、恢复、重试与防覆盖 | 外接盘实际中断及现场工作站权限 |
| [设置测试](../settings_test.go) | 本机日期、路径冲突、模拟发布响应与校验替换 | 真实 GitHub 发布与网络环境 |
| 浏览器操作与截图 | 脚本断言对应的操作、清单和布局样本 | 真实触屏、系统选择器、完整视觉与员工易用性 |
| [Windows 资源检查](../checks/pe/main.go) | GUI 子系统和图标资源 | 双击启动外观和多种显示缩放 |

[现场验收单 #10](https://github.com/polaris-cloud/booth-select/issues/10) 记录每项实测状态。未关闭的范围包括真实 Windows 离线启动、触摸屏、dslrBooth 实际输出、千张级性能、分辨率和缩放、长时间运行、完整视觉走查及真实版本检查。报告需附提交、环境、步骤与脱敏证据。只在实测后勾选相应项。

## 设计依据

借鉴 [OpenAI Harness Engineering](https://openai.com/index/harness-engineering/) 的做法，使用简短导航、仓库内的边界说明、可重复运行的环境和可检查的反馈。这里的检查范围以实际脚本为准。
