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

[验证入口](../checks/verify.cjs) 顺序执行 Go 静态检查、测试、编译本次专用的临时测试程序和 [Chrome 场景](../checks/browser.cjs)。每次使用新的端口、活动、交付目录和浏览器上下文。测试只驱动内置虚构样例，文件夹选择由脚本替代。无需启动正式程序。默认无头模式没有桌面窗口。

## 如何读结果

- 任何一步退出非零，整体验证失败。命令行标明步骤。浏览器开始后，会在 `checks/results/` 的本次子目录生成 `report.html`，可离线查看各步截图、运行环境和结果。报告仅记录浏览器部分，完整结果以命令退出码为准。
- [Windows CI](../.github/workflows/windows.yml) 使用同一入口。打开对应运行的 Artifacts，下载 `BoothSelect-UI` 并打开报告。若编译或浏览器启动前已失败，先看工作流日志。安装包和 UI 证据分开保存。
- 浏览器异常时对照最后成功步骤和失败页面，使用可见模式重跑。修复后补可重复断言。报告仅用于虚构样例，不录制带本机会话凭据的网络跟踪。另行分享命令行日志前，检查并遮挡本机路径。
- 文档入口和本地链接由 [仓库检查](../harness_test.go) 校验。变更后先运行 `go test -run TestRepositoryGuide .`，再跑完整验证。外部链接需要另行核对。

## 验证边界

| 证据 | 可以证明 | 仍需验证 |
| --- | --- | --- |
| [文件测试](../workflow_test.go) 和 [保护措施测试](../safety_test.go) | 临时目录过滤、摘要、恢复、重试与防覆盖 | 外接盘实际中断及现场工作站权限 |
| [设置测试](../settings_test.go) | 本机日期、路径冲突和模拟发布响应 | 真实私库发布和权限 |
| 浏览器操作与截图 | 脚本断言对应的操作、清单和布局样本 | 真实触屏、系统选择器、完整视觉与员工易用性 |
| [Windows 资源检查](../checks/pe/main.go) | GUI 子系统和图标资源 | 双击启动外观和多种显示缩放 |

[现场验收单 #10](https://github.com/polaris-cloud/booth-select/issues/10) 记录每项实测状态。未关闭的范围包括真实 Windows 离线启动、触摸屏、dslrBooth 实际输出、千张级性能、分辨率和缩放、长时间运行、完整视觉走查及真实版本检查。报告需附提交、环境、步骤与脱敏证据。只在实测后勾选相应项。

## 设计依据

借鉴 [OpenAI Harness Engineering](https://openai.com/index/harness-engineering/) 的做法，使用简短导航、仓库内的边界说明、可重复运行的环境和可检查的反馈。这里的检查范围以实际脚本为准。
