# 辅助脚本

这里保留了一些调用 `cfst` 测速结果并自动执行后续操作的脚本。它们不是程序运行的必需文件，按需使用即可。

| 脚本 | 平台 | 用途 |
|---|---|---|
| `cfst_hosts.bat` | Windows | 测速后把 Hosts 文件中的旧 Cloudflare CDN IP 替换为最快 IP |
| `cfst_hosts.sh` | Linux / macOS | 同上，适用于类 Unix 系统 |
| `cfst_hosts_mac.sh` | macOS | 适配 macOS 的 Hosts 更新脚本 |
| `cfst_3proxy.bat` | Windows | 测速后替换 3Proxy 配置文件中的 CDN IP |
| `cfst_ddns.bat` / `cfst_ddns.sh` | Windows / Linux / macOS | 调用 Cloudflare API 自动更新 DNS 解析记录 |
| `cfst_dnspod.sh` | Linux / macOS | 调用 DNSPod API 自动更新 DNS 解析记录 |
| `cfst_dnsmasq.sh` | Linux | 测速后替换 dnsmasq 配置中的 CDN IP |

## 使用前注意

- 脚本默认调用当前目录下的 `cfst` 或 `cfst.exe`，请先确保测速程序可用。
- 脚本中的路径、API 密钥/令牌、域名等信息需要按自己的环境修改。
- 修改系统 Hosts 通常需要管理员/root 权限；修改 DNS 记录需要提前配置好对应平台的 API 凭据。
- 各脚本的详细参数与原始作者信息见脚本文件头部的注释。
- 定时运行脚本时，请注意不要与面板的定时任务重复触发测速。
