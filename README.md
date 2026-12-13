# BoothSelect

在现场 Windows 照片亭电脑上离线浏览 dslrBooth 照片，手动排除不交付的文件，将保留的图片复制到新目录。

**当前阶段为方案与任务规划。** 仓库暂未提供可运行程序。

[阅读完整方案](PLAN.md) · [查看开发任务](https://github.com/polaris-cloud/booth-select/issues) · [查看里程碑](https://github.com/polaris-cloud/booth-select/milestones)

## 首版工作流程

1. 选择活动目录，读取 `Prints` 和 `Originals` 中的 JPG、JPEG、PNG。
2. 在网格或大图中逐张浏览，手动排除、恢复或撤销，进度保存在本机。
3. 核对两个目录的交付数量，导出保留文件的副本。

默认全部保留。两个目录独立操作，所有排除由员工决定。源文件保持只读，不进行 AI 检测或云端上传。

## 计划

| 里程碑 | 目标 |
| --- | --- |
| M1 本地浏览 | 在断网环境中打开活动并浏览照片 |
| M2 人工筛选 | 完成可撤销的排除操作，关闭后可续选 |
| M3 交付导出 | 准确复制保留文件，在 Windows 设备验证完整流程 |

请使用虚构素材复现问题。不要向仓库或 Issues 上传客户照片、本地路径清单、选片记录或凭据。
