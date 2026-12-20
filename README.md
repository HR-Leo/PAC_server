# 本机 PAC 服务 · Windows x64

根据域名规则生成 PAC 脚本，让 Windows 将匹配的请求交给本机代理，其余请求直连。请另行启动支持 HTTP 的代理软件。

## 首次使用

1. 从 [Releases](https://github.com/HR-Leo/PAC_server/releases) 下载 `PAC_Server-v版本号-windows-x64.zip` 并解压。若尚无发布版本，可按[构建说明](#从源码构建)生成 `PAC_Server.exe`。
2. 在 EXE 所在目录复制 `proxy_domains.example.json`，将副本命名为 `proxy_domains.json`。已有配置时跳过这一步。
3. 将 `proxy_port` 改成本机代理的监听端口，将 `domains` 中的示例替换为自己的域名。

## 启动和管理

双击 `PAC_Server.exe` 即可在后台运行。再次双击同一个文件打开管理窗口，查看当前 PAC 地址、服务运行时间、代理端口连通性、精确规则和泛域名规则数量。只在打开窗口、刷新或重启时检查代理端口。端口能连接仅表示有程序在监听，不能保证代理能访问外网。

| 操作 | 作用 |
| --- | --- |
| 复制地址 | 复制实际生效的脚本地址，可直接粘贴到 Windows 设置 |
| 打开配置 | 用记事本打开同目录的 `proxy_domains.json` |
| 刷新 | 重新读取配置，显示生效的规则数量、端口状态或错误提示 |
| 重启服务 | 重新加载配置并重置运行计时。端口不变时复用原监听，端口变化时先尝试新端口，成功后再切换 |
| 停止服务 | 需要再次确认，默认选“否” |
| 关闭窗口 | 退出临时管理进程，后台服务继续运行。右上角的 × 和 Esc 效果相同 |

在 Windows 的「设置 → 网络和 Internet → 代理 → 使用设置脚本」中粘贴脚本地址并保存。当前为 `http://127.0.0.1:18799/translate.pac`。原来已经填了相同地址就无需修改。如果长期停用 PAC，请同时关闭 Windows 的“使用设置脚本”。程序不会更改系统代理或开机启动设置。

## 唯一配置文件

只编辑 `proxy_domains.json`，用 UTF-8 保存。Git 会忽略这份本机配置。

```json
{
  "pac_url": "http://127.0.0.1:18799/translate.pac",
  "pac_port": 18799,
  "proxy_port": 7899,
  "domains": ["example.com", "*.example.com", "api.example.org"]
}
```

- `pac_url` 由程序生成，可直接复制双引号内的内容。启动或重启时如发现缺失或过期，程序会在端口绑定成功后更新这个字段。以后无需 `pac_address.json`。
- `pac_port` 是本机 PAC 服务端口。修改后先保存，在管理窗口点“重启服务”，然后复制新地址更新 Windows 设置。重启前整份配置沿用旧值。
- `proxy_port` 是本机代理软件提供的 HTTP 或支持 HTTP 的混合端口。两个端口必须是 1 到 65535 之间不同的整数。
- `domains` 是走代理的规则，其他域名直连。填 `[]` 表示全部直连。代理端口和域名在下次请求 PAC 或点“刷新”时更新。浏览器可能缓存旧规则，必要时完全退出后重新打开。

| 规则 | 会匹配 | 不会匹配 |
| --- | --- | --- |
| `example.com` | `example.com` | `www.example.com` |
| `*.example.com` | `www.example.com`、`a.b.example.com` | `example.com`、`badexample.com`、`example.com.org` |

根域名和所有子域名都走代理时需同时填写两条。匹配忽略大小写和末尾的点，重复规则自动去重。省略协议、路径和端口。通配符只能位于开头，写作 `*.`，后面至少要有两段域名。不能使用单独的 `*` 或 `*.com`。

## 排错与维护

- 配置损坏、缺失或端口修改尚未生效时，服务保留上次有效规则。在管理窗口点“刷新”可查看原因。新端口被占用时重启会失败，原地址仍可使用。首次启动若有错误，修正后再次双击程序。
- 运行仅需 `PAC_Server.exe` 和 `proxy_domains.json`。将它们放在同一可写目录即可。程序仅监听 `127.0.0.1`，无需安装 Go、Python 或 PowerShell。
- 脚本调用时可用 `PAC_Server.exe --quiet` 静默启动，已运行时直接返回，出错时返回非零退出码。`PAC_Server.exe --stop` 请求停止当前目录的实例。

## 从源码构建

在 Windows x64 上安装 Go 1.22 或更高版本。项目只依赖标准库。若要覆盖已有的 EXE，请先停止运行中的服务。从项目根目录打开 PowerShell，执行以下命令。

```powershell
Set-Location .\src
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o ..\PAC_Server.exe .
```

## 自动发布

推送到 `main` 时，[GitHub Actions](https://github.com/HR-Leo/PAC_server/actions/workflows/release.yml) 会在 Windows 上运行测试、`go vet`、编译和打包。构建产物 `windows-x64` 保留 7 天，普通提交不会创建 Release。

要发布正式版，请在项目根目录确认 `main` 已提交并同步，再给目标提交打一个新的 `v主版本.次版本.修订号` 标签。以下命令以 `v1.0.0` 为例。

```powershell
git tag v1.0.0 main
git push origin refs/tags/v1.0.0
```

每次发布换用新版本号。标签推送后，工作流会重新检查并构建对应提交，成功后自动创建 [Release](https://github.com/HR-Leo/PAC_server/releases)，附上 Windows x64 压缩包和 `SHA256SUMS.txt`。压缩包只附示例配置，升级时请保留本机的 `proxy_domains.json`。
