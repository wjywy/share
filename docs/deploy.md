# Framepick 部署与维护

站点入口为 [a2a-platform.com/tool/share/](https://a2a-platform.com/tool/share/)。前端资源和 API 都使用相对路径，Caddy 将无结尾斜线的请求重定向到目录，再将去掉前缀的请求转到 `127.0.0.1:8787`。服务只监听回环地址。

## 架构与数据

- [systemd 配置](../deploy/framepick.service)使用 `admin` 用户。目录为 `/home/admin/framepick`。`current` 指向 `releases/版本号`，服务使用该版本的二进制文件和 `web/` 静态目录。
- `data/framepick.db` 存储链接和分类、生成缓存、收藏、匿名身份哈希、配额、图标及定时任务记录。数据库备份请用 SQLite 在线备份功能或在停服后复制数据库和相关 WAL 文件。发布包不含数据库。升级前应保留可还原的备份。
- `private/deepseek.key` 是服务端私有文件，目录权限 700，文件权限 600。更换密钥后重启服务并测试模型，确认新密钥可用后撤销旧密钥。不把密钥写入命令行、Git、网页、截图、日志或测试数据。
- 公开模式必须设置 `PUBLIC_HOST` 和 DeepSeek 密钥。反向代理要保留 Host。`COOKIE_PATH=/tool/share/` 限定访客标识的发送路径。公开站禁止候选审核、手动触发检索及上传分析帧，用户仅能修改或删除自己的投稿。投稿即时公开，没有跨设备登录或账户找回功能。
- 新应用的图标按库中已存在的域名查询。后端只访问固定的图标索引地址，仅接受有限大小的常用位图和 ICO 格式，成功缓存七天，缺失时六小时后可重试。已随项目发布的品牌图标不会触发索引请求。

## 构建与发布

本机安装 Go 1.25+、Node.js 22.12+、C 编译器、rsync 和 Zig 0.14.1。可将 Zig 放在 `.tools/zig/ziglang/zig` 或设置 `ZIG` 为其可执行文件的绝对路径。以下过程在构建机执行。示例使用操作者已有的 SSH 配置，首次连接前先核实主机指纹。

```sh
./scripts/check.sh
./scripts/package.sh
pkg=.tools/framepick-linux.tar.gz
sha=$(shasum -a 256 "$pkg" | cut -d ' ' -f 1)
release=/home/admin/framepick/releases/$(printf %.12s "$sha")
ssh admin@a2a-platform.com "set -eu; umask 077; mkdir '$release'; cd '$release'; cat > release.tar.gz; echo '$sha  release.tar.gz' | sha256sum -c -; tar -xzf release.tar.gz; bash activate.sh" < "$pkg"
```

首次部署需要先建立 `private`、`data`、`backup` 和 `releases` 四个私有目录并安全配置密钥。[激活脚本](../deploy/activate.sh)切换版本并检查本机健康端点。若启动失败且有前一版本，会尝试恢复。不要在当前版本覆盖写入文件。回退时可以在主机上运行目标旧版本的 `bash activate.sh`，需要先核对数据库结构兼容性。

[路由脚本](../deploy/route.sh)只适用于当前主机首次接入，已上线时不重复运行。首次接入会备份 Caddyfile，验证新配置，原位更新绑定文件并平滑重载，随后检查首页、音乐服务和 Framepick，检查失败会尝试恢复原文件。备份目录仅限服务器管理员读取。

## 运行与检查

```sh
sudo systemctl is-enabled framepick.service
sudo systemctl is-active framepick.service
sudo journalctl -u framepick.service --since today --no-pager
curl -fsS https://a2a-platform.com/tool/share/api/health
curl -fsS https://a2a-platform.com/tool/share/api/status
```

北京时间每天 08:00 启动一次，进程每分钟核对日期。运行前在 SQLite 用唯一日期登记，当天晚启动补跑，重启不重复扣费检索。执行被中断时保留已写入的结果，当天不会自动重跑。运行中尽量避免重启。`DAILY_AT=off` 关闭调度。直接运行二进制的 `sync` 子命令会额外执行一轮，使用者应先检查当前任务与 API 费用。

文字推演和分镜调用默认全站每天限制 300 次，包含重试。已有分析缓存可复用。定时检索与分页核对另计，按搜索和页面抓取次数、模型请求产生费用。未取得平台授权时仅使用公开索引。来源可访问性、搜索结果和模型判断会影响收录，详情见[来源说明](sources.md)。
