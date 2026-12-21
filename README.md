# 本机 PAC 服务 · Windows x64

根据域名规则生成 PAC 脚本，让 Windows 将匹配的请求交给本机代理，其余请求直连。请另行启动支持 HTTP 的代理软件。

## 项目亮点

- **低内存占用设计**。使用 Go 标准库实现，常驻服务结构简单，没有运行时依赖。
- **启动方便**。双击 `PAC_Server.exe` 即可启动服务，不需要安装 Go、Python 或 PowerShell。
- **后台无窗口运行**。服务启动后不会弹出命令行窗口，重复双击程序可以打开管理窗口。
- **按域名分流**。支持精确域名和 `*.example.com` 泛域名规则，未匹配域名自动直连。
- **配置简单**。只需要编辑一个 `proxy_domains.json` 文件，配置错误时保留上一次有效规则。
- **本机安全监听**。PAC 服务只监听 `127.0.0.1`，不会对局域网开放。
- **轻量管理窗口**。可以复制 PAC 地址、编辑配置、刷新规则、重启服务或停止服务。
- **适合便携使用**。程序不修改系统代理设置，也不写入开机启动项，文件放在可写目录即可运行。

## 首次使用

1. 从 [Releases](https://github.com/HR-Leo/PAC_server/releases) 下载 Windows x64 压缩包并解压。若尚未发布，请按[从源码构建](#从源码构建)生成 `PAC_Server.exe`。
2. 在 EXE 所在目录复制 `proxy_domains.example.json`，将副本命名为 `proxy_domains.json`。已有配置时跳过这一步。
3. 将 `proxy_port` 改成本机代理的监听端口，将 `domains` 中的示例替换为自己的域名。
4. 双击 `PAC_Server.exe`。然后在 Windows 的「设置 → 网络和 Internet → 代理 → 使用设置脚本」中填入管理窗口显示的 PAC 地址。

## 启动和管理

双击 `PAC_Server.exe` 会在后台启动服务，不弹出命令行窗口。再次双击同一个程序会打开管理窗口，查看当前 PAC 地址、服务运行时间、代理端口连通性、精确规则和泛域名规则数量。

| 操作 | 作用 |
| --- | --- |
| 复制地址 | 复制实际生效的脚本地址，可直接粘贴到 Windows 设置 |
| 打开配置 | 用记事本打开同目录的 `proxy_domains.json` |
| 刷新 | 重新读取配置，显示生效的规则数量、端口状态或错误提示 |
| 重启服务 | 重新加载配置并重置运行计时。端口不变时复用原监听，端口变化时先尝试新端口，成功后再切换 |
| 停止服务 | 需要再次确认，默认选“否” |
| 关闭窗口 | 退出临时管理进程，后台服务继续运行。右上角的 × 和 Esc 效果相同 |

程序不会自动修改 Windows 系统代理设置或开机启动设置。如果长期停用 PAC，请同时关闭 Windows 的“使用设置脚本”。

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

- `pac_url` 由程序生成。启动或重启时如发现缺失或过期，程序会在端口绑定成功后更新这个字段。
- `pac_port` 是本机 PAC 服务端口。修改后先保存，在管理窗口点“重启服务”，然后复制新地址更新 Windows 设置。
- `proxy_port` 是本机代理软件提供的 HTTP 或支持 HTTP 的混合端口。两个端口必须是 1 到 65535 之间不同的整数。
- `domains` 是走代理的规则，其他域名直连。填 `[]` 表示全部直连。代理端口和域名在下次请求 PAC 或点“刷新”时更新。

| 规则 | 会匹配 | 不会匹配 |
| --- | --- | --- |
| `example.com` | `example.com` | `www.example.com` |
| `*.example.com` | `www.example.com`、`a.b.example.com` | `example.com`、`badexample.com`、`example.com.org` |

根域名和所有子域名都走代理时需同时填写两条。匹配忽略大小写和末尾的点，重复规则自动去重。省略协议、路径和端口。通配符只能位于开头，写作 `*.`，后面至少要有两段域名。不能使用单独的 `*` 或 `*.com`。

## 排错与维护

- 配置损坏、缺失或端口修改尚未生效时，服务保留上次有效规则。
- 新端口被占用时重启会失败，原地址仍可使用。
- 程序只监听 `127.0.0.1`，不会接受来自其他设备的连接。
- 可以使用 `PAC_Server.exe --quiet` 静默启动。已运行时直接返回，出错时返回非零退出码。
- 可以使用 `PAC_Server.exe --stop` 请求停止当前目录的实例。

## 从源码构建

在 Windows x64 上安装 Go 1.22 或更高版本。项目只依赖标准库。若要覆盖已有的 EXE，请先停止运行中的服务。从项目根目录打开 PowerShell，执行以下命令。

```powershell
Set-Location .\src
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o ..\PAC_Server.exe .
```

## 按版本标签自动发布

推送到 `main` 时，[GitHub Actions](https://github.com/HR-Leo/PAC_server/actions/workflows/release.yml) 会在 Windows 上运行测试和 `go vet`，再编译、打包。构建产物保留 7 天，普通提交不会创建 Release。

发布时，先确认本地 `main` 已同步到准备发布的提交，再推送一个新的 `v主版本.次版本.修订号` 标签。以下命令以 `v1.0.0` 为例。

```powershell
git tag v1.0.0 main
git push origin refs/tags/v1.0.0
```

工作流会重新测试并构建标签对应的提交。校验通过后，GitHub 自动创建 Release，附上 Windows x64 ZIP 和 `SHA256SUMS.txt`。ZIP 包含 `PAC_Server.exe`、`proxy_domains.example.json`、`README.md` 和 `LICENSE`。升级时请保留本机的 `proxy_domains.json`。

---

# Local PAC Service · Windows x64

This project generates a PAC script from domain rules. Windows sends matching requests to a local proxy and connects directly for all other domains. A separate HTTP-capable proxy application is required.

## Highlights

- **Designed for low memory usage**. It uses the Go standard library with a small resident service and no runtime dependencies.
- **Convenient startup**. Double-click `PAC_Server.exe` to start the service without installing Go, Python, or PowerShell.
- **Windowless background operation**. The service starts without opening a command prompt. Double-click the executable again to open the management window.
- **Domain-based routing**. Supports exact domain rules and wildcard rules such as `*.example.com`. Unmatched domains use a direct connection.
- **Simple configuration**. Edit one `proxy_domains.json` file. If the configuration becomes invalid, the service keeps using the last valid rules.
- **Local-only listener**. The PAC service listens on `127.0.0.1` and does not expose a service to the local network.
- **Lightweight management window**. Copy the PAC address, edit the configuration, refresh rules, restart the service, or stop the service.
- **Portable operation**. The program does not change Windows proxy settings or configure startup items. Put the files in any writable directory and run them.

## Getting started

1. Download and extract the Windows x64 archive from [Releases](https://github.com/HR-Leo/PAC_server/releases). If no release is available yet, [build `PAC_Server.exe` from source](#build-from-source).
2. Copy `proxy_domains.example.json` next to the executable and rename the copy to `proxy_domains.json`. Skip this step if the configuration already exists.
3. Set `proxy_port` to the listening port of your local proxy and replace the example entries in `domains`.
4. Double-click `PAC_Server.exe`. Then enter the PAC address shown by the management window in Windows **Settings → Network & Internet → Proxy → Use setup script**.

## Startup and management

Double-click `PAC_Server.exe` to start the service in the background without opening a command prompt. Double-click the same executable again to open the management window. The window shows the PAC address, service uptime, proxy port connectivity, exact-match rule count, and wildcard rule count.

| Action | Description |
| --- | --- |
| Copy address | Copies the active PAC address for use in Windows settings |
| Open configuration | Opens `proxy_domains.json` in Notepad |
| Refresh | Reloads the configuration and shows active rule and port information |
| Restart service | Reloads the configuration and resets the uptime. The current listener is reused when the port is unchanged |
| Stop service | Asks for confirmation before stopping the service |
| Close window | Closes the temporary management process while the background service keeps running |

The program does not change Windows proxy settings or startup items. If you stop using PAC, also disable **Use setup script** in Windows.

## Configuration file

Edit only `proxy_domains.json` and save it as UTF-8. Git ignores this local configuration file.

```json
{
  "pac_url": "http://127.0.0.1:18799/translate.pac",
  "pac_port": 18799,
  "proxy_port": 7899,
  "domains": ["example.com", "*.example.com", "api.example.org"]
}
```

- `pac_url` is generated by the program. If it is missing or outdated, startup or restart updates it after the PAC port is bound successfully.
- `pac_port` is the local PAC service port. Save the file, click **Restart service**, and copy the new address into Windows settings after changing it.
- `proxy_port` is the HTTP or HTTP-capable mixed port provided by the local proxy application. The two ports must be different integers from 1 through 65535.
- `domains` contains the rules that use the proxy. All other domains connect directly. Use `[]` for direct connections to all domains.

| Rule | Matches | Does not match |
| --- | --- | --- |
| `example.com` | `example.com` | `www.example.com` |
| `*.example.com` | `www.example.com`, `a.b.example.com` | `example.com`, `badexample.com`, `example.com.org` |

To proxy both a root domain and all of its subdomains, add both rules. Matching ignores case and a trailing dot. Duplicate rules are removed automatically. Omit protocols, paths, and ports. A wildcard is allowed only as the leading `*.` prefix and must contain at least two domain labels after the prefix. A standalone `*` and `*.com` are invalid.

## Troubleshooting and maintenance

- If the configuration is missing, invalid, or has an unapplied port change, the service keeps the last valid rules.
- If the new port is already in use, restart fails and the previous PAC address remains available.
- The program listens only on `127.0.0.1` and does not accept connections from other devices.
- Use `PAC_Server.exe --quiet` for silent startup. It returns immediately when the service is already running and returns a non-zero exit code on failure.
- Use `PAC_Server.exe --stop` to request a stop for the instance in the current directory.

## Build from source

Install Go 1.22 or later on Windows x64. The project uses only the standard library. Stop an existing service before replacing its executable. From PowerShell in the project root, run:

```powershell
Set-Location .\src
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o ..\PAC_Server.exe .
```

## Automatic releases with version tags

On each push to `main`, [GitHub Actions](https://github.com/HR-Leo/PAC_server/actions/workflows/release.yml) runs tests and `go vet` on Windows, then builds and packages the executable. The build artifacts are available for 7 days. Branch pushes do not create releases.

To publish a release, make sure your local `main` points to the commit you want to ship. Create and push a new `vMAJOR.MINOR.PATCH` tag, such as `v1.0.0`.

```powershell
git tag v1.0.0 main
git push origin refs/tags/v1.0.0
```

The workflow tests and builds the tagged commit again. Once verification passes, it publishes a GitHub Release with the Windows x64 ZIP and `SHA256SUMS.txt`. The ZIP contains `PAC_Server.exe`, `proxy_domains.example.json`, `README.md`, and `LICENSE`. Keep your existing `proxy_domains.json` when upgrading.
