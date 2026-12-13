# Framepick 部署与维护

站点入口为 [a2a-platform.com/tool/share/](https://a2a-platform.com/tool/share/)。前端资源和 API 都使用相对路径，Caddy 将无结尾斜线的请求重定向到目录，再将去掉前缀的请求转到 `127.0.0.1:8787`。服务只监听回环地址。

## 架构与数据

- [systemd 配置](../deploy/framepick.service)使用 `admin` 用户。目录为 `/home/admin/framepick`。`current` 指向 `releases/版本号`，服务使用该版本的二进制文件和 `web/` 静态目录。
- `data/framepick.db` 存储链接和分类、生成缓存、收藏、匿名身份哈希、配额、图标及定时任务记录。数据库备份请用 SQLite 在线备份功能或在停服后复制数据库和相关 WAL 文件。发布包不含数据库。升级前应保留可还原的备份。
- `private/deepseek.key` 是服务端私有文件，目录权限 700，文件权限 600。更换密钥后重启服务并测试模型，确认新密钥可用后撤销旧密钥。不把密钥写入命令行、Git、网页、截图、日志或测试数据。
- 公开模式必须设置 `PUBLIC_HOST` 和 DeepSeek 密钥。反向代理要保留 Host。`COOKIE_PATH=/tool/share/` 限定访客标识的发送路径。公开站禁止候选审核、手动触发检索及上传分析帧，用户仅能修改或删除自己的投稿。投稿即时公开，没有跨设备登录或账户找回功能。
- 新应用的图标按库中已存在的域名查询。后端只访问固定的图标索引地址，仅接受有限大小的常用位图和 ICO 格式，成功缓存七天，缺失时六小时后可重试。已随项目发布的品牌图标不会触发索引请求。

## 构建与发布

本机安装 Go 1.26+、Node.js 22.12+、C 编译器、rsync 和 Zig 0.14.1。可将 Zig 放在 `.tools/zig/ziglang/zig` 或设置 `ZIG` 为其可执行文件的绝对路径。以下过程在构建机执行。示例使用操作者已有的 SSH 配置，首次连接前先核实主机指纹。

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

## 视频封面

- 初始 38 条作品以平台作品 ID 的哈希、标题、画面描述和创作依据绑定[逐条核对的封面](video-covers.md)，包括 32 条内置精选和 6 条已在线上检索到的作品。全新数据库只会装入实际存在的作品。一般收录不会搜索这些文件。旧版的 `art` 引用在升级时移除。
- 后台在配置 DeepSeek 后默认启用。设置 `VIDEO_COVERS=off` 停止新请求，已有图片仍可访问。任务每 20 秒检查一次，有积压时每次间隔 2 秒。自动检索只采用能在同一条来源里核对引文的画面描述。手动收录可补充公开的 `subject`。仅已通过作品收录检查的记录参与处理。
- 首先请求去除分享参数的原站作品页，只认可对应作品的 Open Graph 视频元数据或匹配编号的 TikTok 详情、oEmbed。短链只允许转至同一平台的合法作品路径。只读可信平台图片域名的静态 JPEG、PNG 或 WebP，不跟随图片重定向。校验尺寸、像素数和单色占比后重编码。未登录、地区限制、需要 JavaScript 以及缺少字段时都可能取不到原封面。
- 取不到可用图片时，DeepSeek 根据标题、画面描述和创作依据单独设计矢量图。个人笔记、仿写选题、分类及其他视频不参与。主体引文须能在本条输入中找到，服务端只渲染经过限制的路径和颜色。没有自动观看原片，模型可能遗漏细节。图片版本按内容哈希计算，禁止不同作品复用完全相同的图片。封面按作品、版本对外提供，删除作品时级联移除。改标题、画面描述或创作依据会失效，收藏、热度或笔记变动不影响图片。
- `clip_covers` 表的 `kind` 分为原封面 `original`、预制的逐条生成图 `generated`、在线绘制 `illustration`、待重试 `pending` 和描述不足 `insufficient`。失败六小时后再试，资料不足七天后自动复查，修改内容可提前触发。每日最多 80 个封面任务，其中模型绘制最多 32 次，按北京时间计算，与应用分开计费和限额。服务关闭或在等待期间只显示状态。可用 `SELECT kind,count(*) FROM clip_covers GROUP BY kind;` 核对本机状态。

## 应用封面

初始封面以官网域名为键随 Go 二进制发布。首次启动会把已核对的首页截图和为指定应用单独绘制的矢量图写入 SQLite 的 `covers` 表。前端按内容哈希请求同源图片，卡片与大图共享缓存。视频封面和应用封面分开管理。

配置 DeepSeek 后，后台默认启用应用封面任务。设置 `APP_COVERS=off` 可关闭新请求，现有缓存继续使用。每日内容发现由 `DAILY_AT` 控制，封面处理另外运行，保证用户投稿无需等到次日。

1. 每次只处理一个待办，空闲时每 20 秒检查新应用，涵盖每天检索到的应用与用户投稿。普通浏览不会触发截图或生成。
2. 将目标首页的协议和主机名发送到 [Thum.io 截图服务](https://www.thum.io/documentation/api/url)，去掉用户路径、参数、片段，不带访客 Cookie、身份和模型密钥。只接受合规尺寸的 JPEG 或 PNG，限制文件大小并重新编码。
3. 将截图、域名与应用名称交给 [DeepSeek 视觉模型](https://api-docs.deepseek.com/guides/vision/) 检查页面内容。拒收验证码、登录墙、遮挡、空白、错误或不符页面。模型仍有可能误判。
4. 截图不可用时，模型根据应用名称、用途、分类和标签新生成矢量路径与配色。渲染器仅接受有限的几何指令和颜色，不执行模型提供的标记或代码。插画带有「AI 生成」标记，七天后自动重试截图，通过后替换。已有合格截图不按天重复抓取。
5. 模型或插画校验失败时六小时后重试。每个北京时间自然日最多发出 28 次截图请求、12 次插画请求，模型检查和生成另计调用费用。配额用完时未处理的条目留在队列中。若投稿人更改域名，原封面会失效。删除应用会级联移除缓存。

可用 `SELECT kind, COUNT(*) FROM covers GROUP BY kind;` 检查已处理条目。查看服务日志中的「应用封面」记录可确认任务执行情况。详见[首次收录图标和封面列表](brands.md)。
