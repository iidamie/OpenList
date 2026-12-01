# ISP Alias v0.1.0

基于 OpenList v4.2.10 的只读原生驱动。选择 ISP Alias 添加存储，所有路径和数据库位置都可在 OpenList 存储编辑页配置。默认路径仅为示例，不包含实际网盘账号、凭据或服务器配置。

| 配置项 | 示例 |
| --- | --- |
| onedrive_path | /OneDrive（主目录及默认下载源） |
| mobile_path | /CMCC |
| telecom_path | /CTCC |
| unicom_path | /CUCC |
| ipv4_db | /opt/openlist/geoip/ip2region_v4.xdb |
| ipv6_db | /opt/openlist/geoip/ip2region_v6.xdb |
| require_common_hash | false |
| log_routes | false |

先创建底层网盘挂载；主目录与镜像使用一致的相对文件路径；分流存储的挂载路径不可与底层路径重叠。目录列表来自主存储。中国大陆移动、电信、联通 IP 分别使用对应镜像；其他、未知、查询失败、未配置或镜像无法生成可用链接时使用默认源。镜像必须大小相等且共同哈希相符；开启严格校验要求至少一个共同哈希。默认源不可用时返回错误。302 跳转之后及已开始的代理传输暂不支持故障切换。使用反向代理时正确配置可信代理，防止客户端伪造 IP。

数据库安装：bash isp-alias/download-db.sh /opt/openlist/geoip 。更新数据库后重新加载存储。数据库缺失时使用默认源。

构建：isp-alias 分支 push 触发 Build OpenList ISP Alias，Linux ARM64/AMD64 使用 GitHub 标准原生 runner。Actions 会先通过固定 ip2region revision 安装依赖，再获取标准前端、运行测试并编译；二进制和 SHA256 文件上传为 artifacts。首次真实网盘集成测试尚未完成。为避免意外发布，原上游 workflow 仅在此分支移到 .github/upstream-workflows/，其他分支历史不变。

本驱动源码采用 AGPL-3.0-or-later。上游和第三方依赖保留各自许可证。

CI: each push to this branch builds both Linux architectures; the artifacts are available on the run summary page.
