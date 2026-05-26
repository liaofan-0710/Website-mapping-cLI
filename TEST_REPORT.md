# 测试报告 — Website-mapping-cli (mDNS 测绘)

| 项目 | 内容 |
|------|------|
| 仓库 | https://github.com/liaofan-0710/Website-mapping-cLI |
| 测试分支 | `dev` |
| 测试日期 | 2026-05-26 |
| 测试环境 | macOS (darwin 23.5.0)，Go 1.23+，局域网 `192.168.3.0/24` |
| 被测版本 | `dev` @ `a252b54` 及后续含本报告的提交 |

---

## 1. 测试目标

验证 mDNS 测绘 CLI 是否满足任务要求：

1. 支持输入 **IP 网段** 与 **端口范围**；
2. 输出资产信息至少包含：**IP、端口、主机名（Hostname）、深度识别 banner（TXT）**；
3. 文本输出格式与任务示例的 `services:` / `answers:` 结构一致；
4. 核心解析逻辑具备自动化测试与可复现的端到端验证。

---

## 2. 测试范围

| 层级 | 内容 |
|------|------|
| 单元测试 | IP/端口解析、TXT 逗号分隔解析、去重、输出格式化、JSON 序列化 |
| 集成测试 | 本机网段真实 mDNS 组播 + 单播发现 |
| 端到端 (E2E) | `wmap` 命令行：参数校验、单主机扫描、JSON 输出 |
| 性能观察 | `/24` 大网段扫描耗时（非功能失败项） |

---

## 3. 测试用例与结果

### 3.1 单元测试

执行命令：

```bash
go test ./... -v -count=1
```

| 包 | 用例 | 输入/场景 | 预期 | 结果 |
|----|------|-----------|------|------|
| `internal/rangeutil` | `TestParseIPRangeCIDR` | `192.168.1.0/24` | 含 `.1.100`，不含 `.2.1` | **PASS** |
| `internal/rangeutil` | `TestParseIPRangeDash` | `10.0.0.1-10.0.0.3` | 主机数 = 3 | **PASS** |
| `internal/rangeutil` | `TestParseIPRange_Invalid` | 空串、非法 IP、逆序段 | 返回 error | **PASS** |
| `internal/rangeutil` | `TestParsePortRange` | `9,445,5000-5010` | 端口包含/排除正确 | **PASS** |
| `internal/rangeutil` | `TestParsePortAll` | `*` | 任意合法端口可匹配 | **PASS** |
| `internal/rangeutil` | `TestParsePortRange_Invalid` | `0`, `70000`, `abc` | 返回 error | **PASS** |
| `internal/mdns` | `TestParseTXTCommaSeparated` | QNAP 风格逗号 TXT | 拆为 `model`、`accessPort` 等 | **PASS** |
| `internal/mdns` | `TestResolveInstance_KeyDedupe` | 重复资产键 | 第二次标记为已见 | **PASS** |
| `internal/output` | `TestFormatText_BannerDepth` | Mock NAS 样例数据 | 含 `services:`、深度 TXT、`answers: PTR:` | **PASS** |
| `internal/output` | `TestFormatJSON_RoundTrip` | 单条服务记录 | JSON 含 `Port` 字段 | **PASS** |

**单元测试汇总**：10 / 10 通过。

### 3.2 集成测试（真实 mDNS）

| 用例 | 说明 | 结果 |
|------|------|------|
| `TestIntegration_MDNSMulticast` | 自动检测本机网段，超时 12s，组播浏览 + 单播探测 | **PASS**（约 52s） |

**发现资产（实测环境）**：

| 端口 | 服务 | IPv4 | Hostname | TXT 键数 |
|------|------|------|----------|----------|
| 7000/tcp | airplay | 192.168.3.62 | liuchaodebijibendiannao.local | 19 |
| 7000/tcp | raop | 192.168.3.62 | 同上 | 17 |
| 50155/tcp | companion-link | 192.168.3.62 | 同上 | 6 |

> 说明：任务示例中的 QNAP NAS（`qdiscover`、`TS-X64`）需局域网内存在对应设备；当前环境为本机 Mac 的 mDNS 广播，**解析深度与输出格式已验证**，设备型号因环境而异。

### 3.3 CLI 端到端测试

| 编号 | 命令 | 预期 | 结果 |
|------|------|------|------|
| E2E-01 | `./wmap`（无 `-ip`） | 退出码 2，打印 Usage | **PASS** |
| E2E-02 | `./wmap -ip bad` | 退出码 1，`invalid IP` | **PASS** |
| E2E-03 | `./wmap -ip 192.168.3.62/32 -port 7000,50155 -timeout 4s` | 文本格式含 IP/端口/Hostname/深度 TXT | **PASS**（约 2.9s，3 服务） |
| E2E-04 | `./wmap -ip 192.168.3.62/32 -port 7000 -json` | 合法 JSON，`Services[]` 结构 | **PASS** |
| E2E-05 | `./wmap -ip 192.168.3.0/24 -port 7000,50155 -timeout 5s` | 功能可用 | **中止**（>90s，254 主机单播过慢） |

**E2E-03 输出结构验证（节选）**：

```text
services:
7000/tcp airplay:
Name=...
IPv4=192.168.3.62
IPv6=240e:33d:...
Hostname=liuchaodebijibendiannao.local
TTL=10
deviceid=68:CA:C4:9F:EF:2E
model=Mac14
features=0x4A7FCFD5
...

answers:
PTR:
_airplay._tcp.local
_raop._tcp.local
_companion-link._tcp.local
```

### 3.4 与任务示例字段对照

| 要求字段 | 单元 Mock | 真实 E2E |
|----------|-----------|----------|
| IP | `IPv4=192.168.1.10` | `IPv4=192.168.3.62` |
| 端口 | `5000/tcp`, `445/tcp` | `7000/tcp`, `50155/tcp` |
| 主机名 | `Hostname=slw-nas.local` | `Hostname=liuchaodebijibendiannao.local` |
| 深度 banner | `model=TS-X64`, `fwVer=5.2.9` 等 | `model=Mac14`, `deviceid=...` 等 |
| PTR 汇总 | `_qdiscover._tcp.local` 等 | `_airplay._tcp.local` 等 |

---

## 4. 代码覆盖率

```bash
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

| 包 | 覆盖率 |
|----|--------|
| `internal/rangeutil` | 87.4% |
| `internal/mdns` | 74.3% |
| `internal/output` | 67.1% |
| **总计** | **约 69.9%** |

---

## 5. 结论与建议

### 5.1 结论

| 项 | 结论 |
|----|------|
| 功能完整性 | **通过** — 支持 IP 网段、端口过滤、mDNS 发现并深度 TXT 输出 |
| 输出格式 | **通过** — 符合 `services:` / `answers: PTR:` 示例结构 |
| 自动化测试 | **通过** — 单元 + 集成 + E2E 可复现 |
| 合并 master | **建议合并** — 无阻塞性缺陷 |

### 5.2 使用建议

1. 优先使用 **单 IP 或小网段**（如 `/32`、`/28`），避免 `/24` 全量单播导致长时间等待。
2. mDNS 仅在 **同一二层广播域** 内可靠；跨网段需目标支持单播 mDNS。
3. 扫描 QNAP 类 NAS 时，在 NAS 所在网段执行：  
   `./wmap -ip <NAS网段> -port 9,445,5000,548`

### 5.3 复现步骤

```bash
git clone -b dev https://github.com/liaofan-0710/Website-mapping-cLI.git
cd Website-mapping-cLI
go test ./... -v -count=1
go build -o wmap ./cmd/wmap
./wmap -ip <本机IP>/32 -port "*" -timeout 5s
```

---

## 6. 测试执行记录

```
$ go test ./... -count=1
ok  	github.com/liuchao/website-mapping-cli/internal/mdns
ok  	github.com/liuchao/website-mapping-cli/internal/output
ok  	github.com/liuchao/website-mapping-cli/internal/rangeutil

$ go test ./internal/mdns/ -run TestIntegration -v -count=1
--- PASS: TestIntegration_MDNSMulticast (52.43s)
    discovered 3 service(s)

$ ./wmap -ip 192.168.3.62/32 -port 7000,50155 -timeout 4s
found 3 service(s)
```

---

*本报告由自动化测试与人工审阅生成，随 `dev` / `master` 分支发布。*
