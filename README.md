# Website-mapping-cli (mDNS 测绘)

基于 Go 的 mDNS 资产测绘 CLI：输入 **IP 网段** 与 **端口范围**，输出网段内符合端口条件的 mDNS 服务资产（IP、端口、主机名、深度 TXT banner）。

## 功能

- 支持 IPv4 CIDR（`192.168.1.0/24`）与 IP 段（`192.168.1.1-192.168.1.254`）
- 支持端口列表、区间或 `*`（全部）
- 组播 mDNS 浏览（`_services._dns-sd._udp`）+ 网段内单播 mDNS 探测（UDP 5353）
- 解析 PTR / SRV / TXT / A / AAAA，输出与示例一致的 `services:` / `answers:` 文本格式
- 可选 `-json` 结构化输出

## 构建

```bash
go build -o wmap ./cmd/wmap
```

## 用法

```bash
# 扫描局域网 /24，全部端口
./wmap -ip 192.168.1.0/24

# 指定端口范围
./wmap -ip 192.168.1.0/24 -port 9,445,5000,548

# 指定网卡
./wmap -ip 192.168.1.0/24 -iface en0

# JSON 输出
./wmap -ip 192.168.1.0/24 -json
```

## 输出示例

```text
services:
5000/tcp http:
Name=slw-nas
IPv4=192.168.1.10
IPv6=fe80::265e:beff:fe69:a313
Hostname=slw-nas.local
TTL=10
path=/
accessType=https,accessPort=86,model=TS-X64,...

answers:
PTR:
_http._tcp.local
...
```

## 测试

完整测试用例、结果与覆盖率见 [TEST_REPORT.md](./TEST_REPORT.md)。

## 说明

- mDNS 仅在**同一二层广播域**内可靠；跨路由网段需目标主机支持单播 mDNS 响应。
- 深度 banner 来自 mDNS **TXT 记录**（设备厂商、型号、固件、路径等），与 Avahi/Bonjour 解析深度一致。
- 大网段单播探测较慢，默认超过 1024 地址会提示；可用 `-allow-large-range` 强制执行。

## 许可

MIT
