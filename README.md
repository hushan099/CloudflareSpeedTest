# CloudflareSpeedTest 升级版

本地自用升级版 CloudflareSpeedTest（CFST）：在测速基础上增加了 **addressesapi 原生输出、国家/地区筛选、数量限制、CSV BOM、本地 Web 控制面板、定时测速和 Git 自动上传**。

> 本项目基于 [XIU2/CloudflareSpeedTest](https://github.com/XIU2/CloudflareSpeedTest) 修改，遵循 GPL-3.0 许可证，保留 `LICENSE` 和原项目历史提交。本仓库为独立维护版本，不自动跟踪上游更新。

![控制面板预览](docs/panel_preview.png)

## 功能特性

- 保留原版能力：TCPing / HTTPing 延迟测速、下载测速、IPv4 + IPv6、IP 段随机/全量测速
- 原生输出 addressesapi 格式：`IP:端口#国家-城市`
- 支持结果格式：`csv`、`json`、`ip`、`api`
- 按国家、地区（城市）过滤：`-country`、`-region`
- 数量限制：总数量 `-max`、每国家 `-cmax`、每地区 `-rmax`
- CSV 默认写入 UTF-8 BOM，Excel 打开中文表头不乱码
- 修复 `-tl` 跨丢包率分组误删 IP 的问题
- 下载速度相同时按丢包率、延迟排序，结果更稳定
- 本地 Web 控制面板：参数配置、实时日志、结果表格、定时任务、Git 上传
- 使用 Go 1.27.5 编译，包含单元测试

## 快速开始

### 使用编译好的程序（Windows）

将以下文件放在同一目录：

```text
cfst.exe            命令行测速程序
cfst-panel.exe      Web 控制面板（可选）
ip.txt              IPv4 IP 段数据
ipv6.txt            IPv6 IP 段数据
```

直接双击 `cfst-panel.exe`，控制面板会自动打开浏览器：

```text
http://127.0.0.1:8787/
```

命令行使用 `cfst.exe`：

```bat
cfst.exe -httping -tp 443 -o result.csv -oapi addressesapi.txt
```

### 从源码编译

需要 Go 1.18 或更高版本（本项目使用 Go 1.27.5 构建）。

```bash
# 命令行程序
go build -trimpath -ldflags "-s -w -X main.version=v2.3.5+api" -o cfst.exe .

# Web 控制面板（Windows，无命令行窗口）
go build -trimpath -ldflags "-s -w -H=windowsgui" -o cfst-panel.exe ./cmd/cfst-panel

# 运行测试
go test ./...
go vet ./...
```

`cfst-panel.exe` 需要和升级版 `cfst.exe` 放在同一目录，或在启动时通过 `-dir` 指定工作目录。

## 命令行参数

| 参数 | 默认值 | 说明 |
|---|---:|---|
| `-n` | `200` | 延迟测速线程数 |
| `-t` | `4` | 单个 IP 延迟测速次数 |
| `-dn` | `10` | 延迟测速后进入下载测速的 IP 数量 |
| `-dt` | `10` | 单个 IP 下载测速最长时间（秒） |
| `-tp` | `443` | 测速端口；`-oapi` 输出也使用该端口 |
| `-url` | `https://cf.xiu2.xyz/url` | HTTPing / 下载测速地址 |
| `-httping` | 关闭 | 使用 HTTPing 模式，可获取每个 IP 的地区码 |
| `-httping-code` | `0` | HTTPing 有效状态码；0 表示 200/301/302 |
| `-cfcolo` | 空 | 仅 HTTPing 模式，在测速阶段按地区码过滤，如 `HKG,LAX` |
| `-tl` | `9999` | 平均延迟上限（毫秒） |
| `-tll` | `0` | 平均延迟下限（毫秒） |
| `-tlr` | `1.00` | 丢包率上限（0~1） |
| `-sl` | `0` | 下载速度下限（MB/s） |
| `-p` | `10` | 命令行显示结果数量；0 表示不显示并直接退出 |
| `-f` | `ip.txt` | IP 段数据文件 |
| `-ip` | 空 | 命令行直接指定 IP 段，英文逗号分隔 |
| `-o` | 随 `-fmt` | 主结果文件路径；`-o ""` 表示不写文件 |
| `-fmt` | `csv` | 主结果格式：`csv` / `json` / `ip` / `api` |
| `-oapi` | 空 | 额外输出 addressesapi 格式文件，可与 `-o` 同时使用 |
| `-max` | `0` | 最终结果总数量上限；0 不限制 |
| `-cmax` | `0` | 每个国家最多保留数量；0 不限制 |
| `-rmax` | `0` | 每个地区（国家-城市别名）最多保留数量；0 不限制 |
| `-country` | 空 | 只保留指定国家，中文名或国家代码，英文逗号分隔 |
| `-region` | 空 | 只保留指定地区，中文地区名或地区码，英文逗号分隔 |
| `-dd` | 关闭 | 禁用下载测速 |
| `-allip` | 关闭 | 测速 IP 段中的全部 IP（仅 IPv4） |
| `-debug` | 关闭 | 输出更多调试信息 |
| `-v` | - | 打印版本并检查版本更新 |
| `-h` | - | 打印帮助 |

未显式指定 `-o` 时，默认文件名随 `-fmt` 变化：

| `-fmt` | 默认文件 |
|---|---|
| `csv` | `result.csv` |
| `json` | `result.json` |
| `ip` | `result.txt` |
| `api` | `addressesapi.txt` |

## 使用示例

### 生成 addressesapi.txt

```bat
cfst.exe -httping -tp 443 -o result.csv -oapi addressesapi.txt
```

输出示例：

```text
172.66.204.3:443#中国-香港
104.18.6.42:443#美国-西雅图
```

- 每行一条：`IP:端口#国家-城市`
- 无 BOM、无结尾逗号
- IPv6 输出为 `[IPv6地址]:端口#别名`
- 端口取 `-tp` 的值

### 按国家 / 地区过滤并限制数量

```bat
:: 只保留美国和日本，每个地区最多 10 条，每个国家最多 50 条，总量最多 100 条
cfst.exe -httping -tp 443 ^
  -country 美国,日本 ^
  -region 洛杉矶,东京 ^
  -max 100 -cmax 50 -rmax 10 ^
  -o result.csv -oapi addressesapi.txt
```

说明：

- `-country` 和 `-region` 都是**测速完成后的输出过滤**
- 同一参数内多个值之间是“或”关系
- 国家和地区的条件必须同时满足（“且”关系）
- 某一项不选表示该维度不限制；只填 `-country` 不填 `-region` 时，保留所选国家内的所有地区
- 先过滤，再执行 `-max` / `-cmax` / `-rmax` 限额
- 建议配合 `-httping` 使用；TCPing 模式下未下载测速的 IP 没有地区码，会被过滤掉
- `-cfcolo` 是在 HTTPing 测速阶段就按地区码过滤，可节省测速时间

### 其他输出格式

```bat
cfst.exe -fmt json -p 0
cfst.exe -fmt ip -p 0
cfst.exe -fmt api -p 0
```

JSON 示例：

```json
[
  {
    "ip": "104.18.6.42",
    "sent": 4,
    "received": 4,
    "loss_rate": 0,
    "latency_ms": 120.1,
    "download_speed_mbps": 0.8,
    "colo": "SEA",
    "colo_name": "美国-西雅图",
    "country": "美国",
    "region": "西雅图"
  }
]
```

## 地区码与别名说明

- 地区码来自测速地址响应头（例如 Cloudflare 的 `cf-ray`），表示本次访问落到的 CDN 边缘节点
- 例如 `HKG` → `中国-香港`、`LAX` → `美国-洛杉矶`
- 它不是 IP 注册地或 IP 归属地；同一个 Anycast IP 从不同网络访问可能落到不同节点
- 未收录的地区码会原样输出
- `-country` 支持中文国家名或国家代码，例如 `美国` / `US`、`日本` / `JP`
- `-region` 支持中文地区名或地区码，例如 `洛杉矶` / `LAX`、`香港` / `HKG`
- 同一城市对应多个地区码时（如 `NRT`、`HND` 都是东京），按中文城市名过滤会同时命中

## Web 控制面板

`cfst-panel.exe` 是一个内嵌在仓库中的本地 Web 应用，启动后自动打开浏览器。详细说明见 [cmd/cfst-panel/README.md](cmd/cfst-panel/README.md)。

主要能力：

- 测速参数配置：模式、端口/随机端口、线程、测速次数、下载数量/时间、URL、禁用下载
- 国家/地区多选（支持搜索，选择后会实时过滤已显示结果并自动保存）与 `-max` / `-cmax` / `-rmax` 限额
- 实时日志、进度条、停止测速
- 结果表格分页展示：IP、延迟、丢包率、速度、地区码、国家、地区、别名
- 预览 / 复制 / 下载 `result.csv` 和 `addressesapi.txt`
- 定时自动测速（间隔分钟）
- Git 上传：把 `addressesapi.txt` 复制到 Git 仓库并执行 `git add` / `commit` / `push`；可填写远程仓库地址（首次自动克隆到 `.repos`）或本地仓库目录
- 测速成功后自动上传到 Git
- 启动时不显示命令行窗口；关闭所有面板浏览器标签页后约 8 秒自动退出进程（`-no-exit` 可关闭该行为）

启动参数：

```text
-listen 127.0.0.1:8787   监听地址，端口被占用时自动尝试后续端口
-no-open                 启动后不自动打开浏览器
-no-exit                 不随浏览器页面关闭自动退出
-dir 目录                指定工作目录（默认是 cfst-panel.exe 所在目录）
```

注意：

- 面板默认只监听本机地址，不要直接暴露到公网
- 定时任务只在面板运行期间生效
- Git 上传要求“Git 仓库目录”是本机已克隆的仓库路径，并已配置好用户名、邮箱和推送凭据
- 面板设置保存在工作目录的 `panel_config.json`

## 内置脚本

仓库的 `script` 目录保留了原版的 Windows/Linux/macOS 辅助脚本：

| 脚本 | 用途 |
|---|---|
| `cfst_hosts.bat` / `cfst_hosts.sh` / `cfst_hosts_mac.sh` | 测速后替换 Hosts 中的 Cloudflare CDN IP |
| `cfst_3proxy.bat` | 测速后替换 3Proxy 配置中的 CDN IP |
| `cfst_ddns.bat` / `cfst_ddns.sh` | 通过 Cloudflare API 自动更新 DNS 解析 |
| `cfst_dnspod.sh` | 通过 DNSPod API 自动更新 DNS 解析 |
| `cfst_dnsmasq.sh` | 测速后替换 dnsmasq 配置中的 CDN IP |

具体用法和配置项见各脚本文件头部注释，以及 [script/README.md](script/README.md)。

## 仓库结构

```text
.
├── main.go                        命令行入口与参数解析
├── task/                          延迟测速、HTTPing、下载测速
├── utils/
│   ├── csv.go                     CSV 输出、过滤、排序、结果打印
│   ├── output.go                  csv/json/ip/api 输出与数量限制
│   ├── colo.go                    地区码 → 国家/地区别名映射
│   └── filter.go                  按国家/地区过滤
├── cmd/cfst-panel/                本地 Web 控制面板
│   ├── main.go
│   ├── app.go                     HTTP API、配置、状态、定时任务
│   ├── runner.go                  启动 cfst.exe、日志、结果解析、Git 上传
│   └── assets/                    内嵌 HTML/CSS/JS
├── script/                        原版辅助脚本
├── docs/panel_preview.png         面板预览图
├── ip.txt / ipv6.txt              IP 段数据
├── LICENSE                        GPL-3.0
└── README.md
```

## 测试

```bash
go test ./...
go vet ./...
```

已覆盖的测试包括：

- `-tl` 跨丢包率分组过滤
- 下载速度相同时的排序
- 国家/地区过滤与地区码解析
- `-max` / `-cmax` / `-rmax` 限额
- CSV BOM、JSON、IP、addressesapi 输出
- 面板参数构建、高级参数清理、结果 CSV 解析

## 许可证与致谢

本项目基于 [XIU2/CloudflareSpeedTest](https://github.com/XIU2/CloudflareSpeedTest)（GPL-3.0）修改。原项目的版权、历史提交和许可证均予以保留，详见 [LICENSE](LICENSE)。

本仓库的独立升级内容包括：addressesapi / JSON / IP 输出、国家地区过滤、数量限制、CSV BOM、`-tl` 过滤修复、本地 Web 控制面板、定时任务与 Git 上传。
