# CFST 本地 Web 控制面板

这是一个内嵌在仓库里的本地 Web 面板，用来替代手动输入命令行参数：

- 测速参数配置：模式、端口/随机端口、线程、测速次数、下载数量/时间、测速地址
- 国家/地区多选过滤（中文名或代码）
- 数量限制：`-max`、`-cmax`、`-rmax`
- 实时日志与进度条
- 结果表格分页展示（IP、延迟、速度、地区码、国家、地区）
- 自动生成并预览/复制/下载 `result.csv`、`addressesapi.txt`
- 定时自动测速（间隔 N 分钟）
- 测速后自动把 `addressesapi.txt` 复制到指定 Git 仓库、提交并推送（也可手动点击上传）

## 编译

在仓库根目录执行（Windows 版，隐藏命令行窗口）：

```bat
go build -trimpath -ldflags "-s -w -H=windowsgui" -o cfst-panel.exe ./cmd/cfst-panel
```

Linux / macOS 编译时去掉 `-H=windowsgui`：

```bash
go build -trimpath -ldflags "-s -w" -o cfst-panel ./cmd/cfst-panel
```

## 使用

1. 把编译出的 `cfst-panel.exe` 放到升级版 `cfst.exe` 所在目录。
2. 双击 `cfst-panel.exe`，程序会启动本地服务并自动打开浏览器（默认 http://127.0.0.1:8787/）。
3. 在面板里设置参数、点击“开始测速”。
4. 测速完成后在“产物”里可以下载或复制 `result.csv` 和 `addressesapi.txt`。
5. 关闭所有打开了面板的浏览器标签页后，面板会在约 8 秒后自动退出进程；使用 `-no-exit` 可关闭该行为。

Windows 版面板以 GUI 模式编译，启动时不会显示命令行窗口；调用 `cfst.exe` 和 `git` 时也会自动隐藏子进程窗口。

命令行选项：

```text
-listen 127.0.0.1:8787   监听地址，端口被占用时自动尝试后续端口
-no-open                 启动后不自动打开浏览器
-no-exit                 不随浏览器页面关闭自动退出
-dir 目录                指定工作目录（默认是 cfst-panel.exe 所在目录，即 cfst.exe 所在目录）
```

面板默认只监听本机地址；不要在公网环境直接暴露它。

## Git 自动上传

“Git 仓库目录”填写**本机上已经克隆好的 Git 仓库目录**（不是 GitHub URL），例如：

```text
C:\Users\你的用户名\WorkerVless2sub
```

“仓库内目标文件”是相对该仓库的路径，默认 `addressesapi.txt`。面板会：

1. 把当前目录的 `addressesapi.txt` 复制过去；
2. 执行 `git add`；
3. 有变更时执行 `git commit -m "<提交信息>"`；
4. 执行 `git push`。

需要提前在该仓库里配置好 Git 用户名、邮箱和推送凭据（可以先在终端手动 `git push` 成功一次）。

## 定时任务

启用后，面板会按设定间隔自动运行测速；如果同时开启了“测速成功后自动上传”，完成后还会自动执行 Git 上传。

注意：定时任务只在 `cfst-panel.exe` 运行期间生效，面板关闭后不会触发。

## 配置持久化

面板设置会自动保存到同目录的 `panel_config.json`，下次启动时恢复。
