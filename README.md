# BoothSelect

工作室员工在现场 Windows 电脑上浏览 dslrBooth 照片，手动排除不交付的文件，将余下图片复制到新目录。所有页面与图片处理均在本机运行。默认保留全部图片，不做 AI 判断、不自动联动拼版与原片。

[选片方案](PLAN.md) · [开发任务](https://github.com/polaris-cloud/booth-select/issues) · [Windows 构建](https://github.com/polaris-cloud/booth-select/actions)

## 在现场使用

1. 在已通过的 Windows 工作流中下载 `BoothSelect-Windows-x64` 压缩包并解压。将 `BoothSelect.exe` 复制到现场电脑。运行时无需安装 Go、Node.js 或连接互联网。使用系统的 PowerShell、Windows Forms 选择器和默认浏览器，推荐 Edge 或 Chrome。
2. 双击程序并保留终端窗口。点击「选择活动文件夹」，选择包含 `Prints` 或 `Originals` 的上一级目录。扫描时会读取全部图片计算内容摘要，大活动请等待清单载入。
3. 分别浏览两个目录。只收录直属 JPG、JPEG 和 PNG，忽略子目录、链接、动图、视频以及以点号或波浪号开头的临时文件。单图上限为 8000 万像素。目录中每张图都有拍摄时间时按时间排列，否则按文件名排列。
4. 点击图片看大图，点击「排除」或「恢复」改变交付状态。多选模式可点按或按住 Shift 连选。批量操作前核对已选数量。切换目录或筛选条件会清空临时选择。保留数量包括尚未查看的图片。
5. 等待「已保存」后点击「核对并导出」，选择活动目录以外的保存位置，检查将新建的完整路径，再确认。工具会检查可读性、复制原始字节并核对内容。已有同名目录时提供带序号的新路径。
6. 核实「交付文件已生成」后再使用副本。点击右上角电源图标退出本机服务。单独关闭浏览器标签页不会退出，重新双击程序可返回当前实例。

| 快捷键 | 操作 |
| --- | --- |
| ← / → | 在打开大图时的照片列表中翻页 |
| 空格 | 排除或恢复当前大图 |
| Esc | 关闭大图 |
| Ctrl + Z | 撤销最近一次单张或批量决定 |

## 恢复与异常

- 关闭再启动后，选择同一活动目录即可读取已保存的决定。撤销历史仅在本次打开的活动中有效。请在一张浏览器标签页中操作，避免多个页面提交冲突。
- 新增、缺失或替换照片后，点击「重新扫描」。请在导出前重新核对变化。图片损坏时可修复后重扫，或人工排除。系统不会主动删除源文件。
- 导出失败时检查剩余空间和目录权限。保持选择和目标不变并重试，已核验的副本可复用。目标下的 `.boothselect-*` 是未完成任务的临时目录，可能包含照片，不要将它作为交付目录。只有最终生成的活动交付目录才可交付。
- 本机进度记录、缩略图和任务索引在 Windows 的 `%APPDATA%\BoothSelect`（Mac 为 `~/Library/Application Support/BoothSelect`）。它们含有私密信息，按工作室保留要求管理。交付不是原始素材备份。
- 使用本机回环端口 42761。若被其他程序占用，可运行 `BoothSelect.exe -port 42762`。不要分享含本机会话信息的启动网址。

## 开发与检查

使用 go.mod 指定的 Go 工具链。在仓库根目录运行以下命令。程序内嵌 web 目录，更改页面后需要重新构建。

```sh
go run .
go vet ./...
go test ./...
go build -trimpath -ldflags="-s -w" -o BoothSelect.exe .
```

最后一条命令用于 Windows。在 macOS 或 Linux 上交叉构建时，在命令前加 `GOOS=windows GOARCH=amd64`。

浏览器测试需要 Node.js 20+ 和本机 Chrome。测试以临时生成的 3 张拼版、6 张原片和 1 段占位视频运行，模拟文件夹选择，验证键盘、撤销、续选和 7 张交付结果。它不覆盖系统原生选择框或现场硬件。

```sh
npm ci --prefix checks --ignore-scripts
go test -c -o browser.test.exe
node checks/browser.cjs
```

在目标 Windows 设备上按 [现场验收任务](https://github.com/polaris-cloud/booth-select/issues/10) 断网验证原生启动、实际选择器、操作、关闭重开、中断恢复和交付目录。仅使用虚构测试素材，不向 Git 或 Issues 上传客户照片、路径清单、选片记录或凭据。
