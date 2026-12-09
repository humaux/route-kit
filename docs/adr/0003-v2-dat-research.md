# R3-3a 调研：v2rayN / v2rayNG 自定义 dat 与 Xray protobuf 字段（2026-12-09）

关联：ADR-0002（客户端分发方式）、第三轮清单 R3-3a / R3-3b。

## 结论（可直接进入 R3-3b）

**无需替换用户默认的 `geosite.dat` / `geoip.dat`**。`v2rayN` 与 `v2rayNG` 均支持 `ext:<文件名>:<分类>` 语法引用独立的 `route-kit-geosite.dat` 与 `route-kit-geoip.dat`，不干扰用户既有规则。

## 1. v2rayN 自定义 dat 与路由规则 JSON 格式

- 源码核实：`2dust/v2rayN` @ `931f5efebd99b43469f5ce0f26a45a6c6eefff7a`
  - `ext:` 支持：[V2rayDnsService.cs](https://github.com/2dust/v2rayN/blob/931f5efebd99b43469f5ce0f26a45a6c6eefff7a/v2rayN/ServiceLib/Services/CoreConfig/V2ray/V2rayDnsService.cs)
  - 路由规则实体：[RulesItem.cs](https://github.com/2dust/v2rayN/blob/931f5efebd99b43469f5ce0f26a45a6c6eefff7a/v2rayN/ServiceLib/Models/Entities/RulesItem.cs)
- 导入格式为 JSON 数组，每条规则支持：
  - `port`（字符串，如 `"3478,5349,19302-19309"`）
  - `outboundTag`（`"proxy"` / `"direct"` / `"block"`，已核实：[SampleClientConfig](https://github.com/2dust/v2rayN/blob/931f5efebd99b43469f5ce0f26a45a6c6eefff7a/v2rayN/ServiceLib/Sample/SampleClientConfig) 出站 tag 为 `direct`/`block`，[custom_routing_white](https://github.com/2dust/v2rayN/blob/931f5efebd99b43469f5ce0f26a45a6c6eefff7a/v2rayN/ServiceLib/Sample/custom_routing_white) 使用 `proxy`/`direct`/`block` 三种 tag，并示范 `port`、`domain`（`geosite:`）、`ip`（`geoip:`）字段）
  - `domain`（字符串数组，如 `["ext:route-kit-geosite.dat:rk-ai"]`）
  - `ip`（字符串数组，如 `["ext:route-kit-geoip.dat:rk-cn-ip"]`）
  - `enabled`（布尔，默认 `true`）、`remarks`（字符串）

## 2. v2rayNG 对应能力

- 源码核实：`2dust/v2rayNG` @ `58fd13828409f916fee8508b7c8cb2f4b4255dbd`
  - `ext:` 支持：[CoreConfigManager.kt](https://github.com/2dust/v2rayNG/blob/58fd13828409f916fee8508b7c8cb2f4b4255dbd/V2rayNG/app/src/main/java/com/v2ray/ang/core/CoreConfigManager.kt)
- 支持在「设置 → 资产文件」导入自定义 `.dat`，并在自定义路由规则里用 `ext:route-kit-geosite.dat:rk-*` 与 `ext:route-kit-geoip.dat:rk-cn-ip` 引用，字段与 v2rayN 一致。

## 3. Protobuf 结构与字段号

- 源码核实：[v2fly/v2ray-core `app/router/routercommon/common.proto`](https://github.com/v2fly/v2ray-core/blob/master/app/router/routercommon/common.proto)（与 Xray-core 兼容）
- **GeoSite**：
  - `GeoSiteList`：`repeated GeoSite entry = 1`
  - `GeoSite`：`string country_code = 1`，`repeated Domain domain = 2`
  - `Domain`：`Type type = 1`，`string value = 2`
    - `enum Type`：`Plain = 0`（关键字）、`Regex = 1`、`RootDomain = 2`（域名后缀）、`Full = 3`（精确域名）
- **GeoIP**：
  - `GeoIPList`：`repeated GeoIP entry = 1`
  - `GeoIP`：`string country_code = 1`，`repeated CIDR cidr = 2`
  - `CIDR`：`bytes ip = 1`（4 字节 IPv4 或 16 字节 IPv6）、`uint32 prefix = 2`

仅需标准库实现 varint 与 length-delimited 两种 wire type 即可完成无依赖编码（满足 `go.mod` 零依赖与 `internal/domain` 零改动要求）。
