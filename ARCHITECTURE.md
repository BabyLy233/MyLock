# MyLock 架构

MyLock 是 Deadlock 的模组管理器。它是一个单进程的 Go 程序：窗口由
[Mygo](https://github.com/egoist/mygo) 在 GPU 上直接绘制，界面是 Go 代码，
不加载网页，也没有 WebView。

这份文档说明代码怎么分层、各部分如何协作，以及哪些约束不能破坏。功能说明和
使用方式见 [README.md](README.md)，待办见 [`TODO/`](TODO/)。

## 目录与分层

```text
main.go                  命令入口，只调用 app.Run
internal/
  app/                   窗口、页面、应用状态与后台任务的编排
  addons/                已安装模组的清单、VPK 命名、启停、配置档
  archive/               zip / rar / 7z 解包
  config/                设置、库、配置档的持久化
  download/              模组压缩包下载（断点续传、校验）
  game/                  游戏安装检测、Steam、gameinfo.gi、启动、进程
  gb/                    GameBanana API 客户端
  heroart/               英雄头像地址（Deadlock 资产 API）
  heroes/                角色名归一化、别名表与分类 / 名字解析
  imagecache/            图片的磁盘缓存
  proxy/                 代理设置与每个请求走的代理函数
  vdf/                   Valve KeyValues 解析
  about/                 版本号与 User-Agent
```

依赖只有一个方向：`app` 依赖所有领域包，领域包之间只有下面这些依赖，其余
互不相识。

```text
main ──> app ──> addons, archive, config, download, game, gb, heroart, imagecache, proxy

领域包之间：
download ──> about, proxy
gb       ──> about, proxy
heroart  ──> about, proxy
game     ──> vdf
config   ──> proxy
proxy    ──> about
```

| 包 | 职责 | 不做什么 |
| --- | --- | --- |
| `app` | 页面、路由、用户操作、应用状态、后台任务编排 | 不实现文件格式和网络协议 |
| `addons` | `.dmm.json`、VPK 命名、启用/禁用、按文件选择、配置档目录 | 不启动游戏，不联网 |
| `archive` | 安全解包 | 不认识 VPK，不决定装到哪 |
| `config` | 三个 JSON 文件的读写与原子替换 | 不持有运行时状态 |
| `download` | 下载、续传、大小 / MD5 校验 | 不解包，不安装 |
| `game` | 找游戏、读 Steam VDF、改 `gameinfo.gi`、交给 Steam 启动、查进程 | 不读写模组清单 |
| `gb` | 目录、搜索、分类、详情、批量更新查询、文件服务器列表 | 不下载文件正文，不画界面 |
| `heroart` | 从 Deadlock 资产 API 读英雄名字和头像地址 | 不解码图片，不画界面 |
| `heroes` | 把名字、别名和 Skins 分类归一成角色 | 不读 API，不决定有哪些角色 |
| `imagecache` | 图片字节的磁盘 LRU | 不解码图片 |
| `proxy` | 代理设置的校验、`NoProxy` 匹配和每个请求的代理函数 | 不发起业务请求 |
| `vdf` | KeyValues 文本解析 | 不解释 Steam 的语义 |
| `about` | 版本、提交号、UA | — |

`app` 是唯一接触 Mygo UI、操作系统对话框和窗口的包。领域包是普通 Go 代码，
可以单独测试，也可以被将来的其它前端复用。

## 进程生命周期

`main.go` 只有入口。真正的工作在 `app.Run()`（`internal/app/app.go`）：

1. 从构建信息取版本号，写入 `about.Version`。
2. 注册原生更新插件（`plugins/updater/native`），把它的检查和偏好接到
   设置页的 `updaterHooks`。
3. 读取设置（`config.Path` / `config.Load`），必要时从改名前的目录迁移。
4. 打开图片磁盘缓存（`imagecache.Path` / `imagecache.Open`，预算 128 MiB）。
   没有缓存目录时只用内存缓存。
5. 在窗口出现前确定外观（浅色 / 深色 / 跟随系统），保证第一帧就是用户选的
   主题。
6. `mygo.App.WhenReady` 创建窗口，把 `ui.View(a.view)` 设为内容。
7. `a.start` 读取配置档与库文件，然后在后台定位游戏并读取当前配置档。
8. 启动 `watchGame` 协程，每 2 秒看一次游戏是否在运行。

窗口关闭后 `mygo.App.Run()` 返回。

## 线程模型

Mygo 的界面在主线程上构建，`app.view` 会在每次需要新帧时、每个事件之后重建
整棵 UI 树。由此得到两条硬性规则：

- **只有主线程读写界面状态和控件绑定。** `pathInput`、`list`、`modsGrid`、
  `deleteAsk`、`store` 的查询条件、分页、选中项等，都只属于主线程。
- **耗时工作一律在协程里做。** 找游戏、读配置档、请求 GameBanana、下载、
  解包、安装、更新、图片抓取、进程轮询，都在后台协程。

后台协程不能直接改界面。结果通过 `app.publish` 交回主线程，再调用
`app.invalidate` 请求重绘。窗口尚未创建时（测试就是这样跑的），`publish`
直接同步执行。

视图读取共享状态时使用**快照**：`state()`、`modsState()`、`updatesState()`、
`store.shown` 等在一次加锁中把需要的字段复制出来，界面只在快照上作判断。
这样一帧内看到的是同一个时间点，也避免渲染过程中持有锁。

### 锁

| 锁 | 保护什么 |
| --- | --- |
| `app.mu` | 后台写入、视图读取的所有应用状态 |
| `app.settingsMu` | `config.json` 的整文件替换 |
| `app.profilesMu` | `profiles.json` 的整文件替换 |
| `app.libraryMu` | `library.json` 的整文件替换 |
| `app.gameinfoMu` | 「读当前配置档 + 写 `gameinfo.gi`」作为一个事务 |
| `game.writeMu` | `gameinfo.gi` 的读-改-写本身 |
| `app.profileWriteMu` | 一次只让一个安装 / 更新 / 启停 / 删除写配置档的文件和 `.dmm.json` |
| `transferManager.mu` / `transfer.mu` | 下载任务列表，以及每个任务的进度、状态和暂停 / 取消通道（先取 manager，再取 task） |
| `store.mu` | 目录请求带回的数据；`seq` 用来丢弃过期回复 |
| `imagecache` / `images` 内部锁 | 图片缓存与并发抓取 |

`gameinfoMu` 和 `game.writeMu` 是两层：前者保证写进文件的搜索路径属于同一个
配置档，后者保证两个补丁不会互相覆盖。任何一个被删掉，都会留下游戏加载的
路径与配置档不一致的窗口。

## 页面与路由

`app.router` 有四个页面，左侧栏负责切换：

| 路由 | 页面 | 主要状态 |
| --- | --- | --- |
| `/mods` | 模组管理 | 模组列表 / 网格、标题栏的配置档下拉、固定的状态条（开关与启动 + 状态标签）、本地搜索与只看已启用过滤、选择模式批量启停与全部停用、视图 / 更多菜单、按文件选择、角色指定、在商店中查看、配置档、删除确认 |
| `/store` | 模组商店 | 目录、搜索、分类、详情、分享链接、文件选择、这个模组的下载进度、皮肤冲突确认 |
| `/skins` | 角色皮肤 | 角色列表、搜索、选中角色、皮肤网格、删除确认 |
| `/settings` | 设置 | 游戏目录、检测、主题、下载路由、网络代理、图片缓存、应用更新、版本信息 |

商店页内部还有一层状态：条目种类（模组 / 音效 / 制作中）、排序、分类与英雄
筛选、页码、搜索词、隐藏 NSFW、详情面板、截图查看器。它们都在 `store` 结构
里，只有主线程修改；请求结果由 `store.mu` 保护并用序号对齐。

详情页的分享按钮把条目的 GameBanana 页面地址写进剪贴板。这个地址（以及
`snd-` / `wip-` 前缀的 slug、单独的数字）粘贴进搜索框时，`parseShare` 认出它，
`openSubmission` 切到对应种类的标签、在后台重读该种类的列表，并直接请求这个条目的
ProfilePage；列表里没有它也能打开详情。详情面板因此还可能显示一个不在
`items` 里的条目，`store.shared` 保存它，`shown` 用 `opened` / `mod` 把两种情况
统一交给 `detail`。角色皮肤页皮肤卡片上的「原帖」也走这条路：它用同样的
`parseShare` 认出模组，切到 `/store` 打开详情，而不是把用户送去浏览器。

## 核心流程

### 定位游戏

`game.Resolve(pinned)`：

- 用户手动指定过目录时，`Validate` 只检查它是否包含
  `game/citadel/gameinfo.gi`，不悄悄替换。
- 否则 `Detect` → `FindSteam`（按平台列出 Steam 根目录，包括 Flatpak、Snap
  和 Debian 包）→ 读 `libraryfolders.vdf` → 在每个库里找
  `steamapps/common/Deadlock` → 从 `appmanifest_1422450.acf` 读 build id。

`look` 协程在同一次读取里同时得到：游戏位置、当前配置档的模组、`gameinfo.gi`
状态、磁盘上的配置档列表。这样切换目录时，界面不会先显示旧目录的模组。读完后
`fillModInfo` 再在后台补齐商店里才有的名字和缩略图。

### 安装模组

1. 用户在商店详情页勾选一个或多个下载文件（同一模组的变体和附加包可以一起
   安装）。
2. `a.downloadURL` 把 API 给的地址换成用户选的 GameBanana 文件服务器地址
   （默认不换，见下面的「下载路由」）。
3. `download.Client.Get` 把每个文件下载到临时位置：先写 `.partial`，断点
   续传，校验 API 给出的大小与 MD5，完整后才改名到目标路径。重定向逐跳检查
   域名。
4. `archive.Extract` 把每个压缩包解到自己的临时目录。解包按不可信输入处理：
   拒绝绝对路径、`..` 穿越、链接和不可用的文件名，权限固定为 0644 / 0755。
5. `addons.FindArchives` 找出所有 VPK，并按压缩包名、目录、文件名生成统一
   的安装名。同一个包里多个 `pak01_dir.vpk` 不会互相覆盖，命名结果与原版
   Tauri 应用一致。
6. `addons.Profile.Install` 复制文件进配置档目录并写 `.dmm.json`。清单最后
   写；中途失败会把已复制的文件撤掉。
7. 安装成功后写 `library.json`：模组的名字、作者、分类、缩略图、页面地址、
   安装时间，以及**安装时选中的文件 ID**。后者是更新检查的依据。
8. 如果是启用安装，再走一遍「启用」并把搜索路径写进 `gameinfo.gi`。

下载和更新在后台协程里跑，用户可能已经离开开始它的页面。所有下载任务由
`app.transfers`（`transfers.go`）统一管理：每个任务有自己的状态、每个文件
的进度、速度和暂停 / 取消控制，不同模组的任务可以同时进行。侧边栏底部始终有
进入「下载管理」窗口的入口，有任务时还列出正在进行的进度；窗口按文件列出进度，
也可以在那里清除已经结束的任务。
详情页和更新行也会显示自己那个任务的进度和控制。

暂停通过取消当前这次 HTTP 请求实现，已下载的部分留在 `.partial` 文件里；
继续时重新调用 `download.Client.Get`，它按文件大小续传。安装 / 更新下载完
之后的解压可以并行，真正写配置档（`profile.Install` / `Replace`、启停、
删除）由 `app.profileWriteMu` 串行化，所以多个任务同时结束时不会互相覆盖
`.dmm.json`。

### 下载路由

设置页的「下载路由」决定从哪台 GameBanana 文件服务器取文件：

- `gb.Fileservers` 读 `Util/Fileservers`，按原版规则丢掉不是纯主机名的
  `_sDomain`，并在 `gb.Client` 里缓存 6 小时；刷新按钮强制重读。
- `gb.PickFileserver` 按偏好挑：`default` 用 API 给的地址；`auto` 取最近
  一小时吞吐最高的 `up` 服务器；其余值当作服务器 id，存在的就用（`down` 也
  用，`terminated` 不用）。
- `a.downloadURL` 拼 `https://<domain>/<mods|sounds|wips>/<文件名>`，文件名是
  API 的 `_sFile`。挑不到、列表读失败、或者服务器已不在列表里时，回到 API
  给的地址，安装不会因此失败。
- 安装和更新两条下载路径都经过它；偏好和延迟记在 `config.json`。

### 网络代理

设置页的「网络代理」是全局的：商店请求（`gb`）、图片（`app.images`）和模组
下载（`download`）都用同一个设置，因为能连上 GameBanana 的代理才让这三者都
能用。

- 每个客户端持有一个 `proxy.Source`，它把当前代理函数存在原子指针里；
  `http.Transport.Proxy` 指向 `Source.Proxy`，所以保存设置后下一个请求就生效，
  不必重建客户端。正在进行的请求保持原来的连接。
- `proxy.Config` 支持 HTTP、HTTPS、SOCKS5，可选用户名 / 密码和 `NoProxy`
  列表。`NoProxy` 用 `golang.org/x/net/http/httpproxy` 的匹配规则，域名、IP
  和 CIDR 都认。
- 关闭代理时用 `http.ProxyFromEnvironment`，跟随系统的环境变量；配置无效时
  保留上一个能用的设置，并在设置页说明原因。
- 「测试连接」用草稿里的设置在后台请求 GameBanana，不保存设置；应用自带的
  更新器使用 Mygo 自己的网络栈，不经过这里。

### 启用、禁用与 shard

模组的启用状态不是另一份文件，而是文件本身的位置和名字：

- 禁用：文件带模组 ID 前缀，留在配置档目录里，例如
  `12345_pak01_dir.vpk`。
- 启用：文件被移动到 shard 目录并改名为 `pakNN_dir.vpk`，`NN` 决定加载
  顺序。
- 每个 shard 最多 99 个 VPK，一个配置档最多 10 个 shard（`addons2` 到
  `addons10`）。一个模组的所有文件始终在同一个 shard 里。
- 游戏只认 `gameinfo.gi` 的 `SearchPaths`：`addons` 里放着 VPK 并不足以
  让游戏加载，必须把对应目录写进去。`addons.Profile.SearchPaths` 计算当前
  需要搜索的 shard 目录，`game.PatchGameInfo` 写入带标记的段落。

因此启用/禁用是一组文件移动加一次 `gameinfo.gi` 更新，不复制大文件。游戏
运行期间禁止装卸和启停：进程每 2 秒检查一次，真正移动文件前还会再问一次。

模组管理页可以多选模组一次启停（`setEnabledMany`）：勾选集合在同一把
`profileWriteMu` 内全部改完，最后统一回读并走一次守卫过的 `patchGameInfo`，
单个失败不影响其余、原因汇总显示。批量启用会先按角色归属校验：不允许同角色
多套皮肤时，若启用后同一角色会生效多套（包括与当前已启用冲突、或选中集内部
冲突），整批拦下并列出冲突，不自动替换已启用的那套；停用不校验。选择模式下
整行/整卡即勾选热区、模组自身控件停用并忽略输入，Ctrl+A 只勾选过滤后可见项、
Esc 退出并清空；「全部停用」确认后对全部已启用 id 走同一路径，没有对应的
「全部启用」。页头的搜索与「只看已启用」是纯本地过滤（`filterMods`），只影响
显示：健康/更新检查仍全量，隐藏不取消勾选。

页面的提示只有一处：`launchControls` 旁边的固定状态条，`modsStatusChips`
按「错误 > 游戏运行中 > 进行中 > 可更新 > 刚发生的事 > 主动关掉 > 常态计数」
取一条，加常态摘要，一行彩色标签（`chip`）。它高度固定，所以提示来去不会让
列表上下跳；原来散在各处的那些文字（启动结果、检查更新、未加载路径、游戏运行）
都并进这里，不再单独画。批量条用 `Attach` 浮在内容区底部，不占列表高度。
卡片与列表行的健康状态、更新提醒也用 `chip`，完整文字在 Tooltip 里。

#### 按文件选择

一个模组可以有多个 VPK，游戏不必全部加载。清单用同一组字段表达这个子集：
启用时 `currentVpks` 只列被选中的文件，其余文件以 `<模组 ID>_<原名>` 留在
配置档目录里；停用时 `disabledVpks` 记录下次启用要加载的那部分，未选中的
文件同样留在目录里但不在清单中。`addons.Profile.Files` 把启用中的文件和
目录里带前缀的文件合在一起，`SetFiles` 先把这个模组启用的文件全部移回前缀
名，再只把勾选的那些按 `pakNN_dir.vpk` 放进 shard（shard 不够时按既有规则
换一个并创建目录）；停用的模组只改清单，等下次启用生效。至少保留一个文件，
全部关闭是模组自己的开关。这与 Tauri 原版的 `swap_mod_options` 写出的是
同一份格式。

### 配置档

- 默认配置档就是 `game/citadel/addons` 目录本身，没有独立文件夹。
- 具名配置档是 `addons/<folder>` 子目录，各自有独立的 `.dmm.json`、VPK 和
  shard。
- `profiles.json` 只记录名字、描述和时间；目录存在于磁盘但没有记录时，扫描
  会把它补录进来；记录还在但目录没了，界面显示为缺失而不是直接删掉。
- 切换配置档会切换当前目录、重新读取模组，并重写 `gameinfo.gi` 的搜索路径。

### 角色归属与皮肤互斥

- 角色名来自 `library.json` 里的手动覆盖、Skins 分类的子分类，或模组标题里的
  英雄别名（`heroes` 包）。分类树仍是角色列表的来源，内置名单只在读不到
  API 时兜底、以及给没有分类的标题猜角色时使用。
- 「角色皮肤」页把当前 profile 里属于 Skins / Model Replacement 的模组按角色
  分组；没有元数据的模组归到「通用/其他」，可以在「模组管理」每行的「角色…」
  里指定，覆盖写回 `library.json`。
- 一个角色默认只穿一套皮肤：穿上新的会先停用同角色的其它皮肤（文件保留），
  再点当前这套就是脱下。设置里打开「允许同一角色同时启用多套皮肤」后变成
  逐套开关；多于一套时角色列表标冲突，但不会自动改动。
- 从商店安装皮肤时，如果该角色已有启用中的皮肤，先弹「取消 / 两者都留 /
  交换」。交换在下载、解包完成后、安装新文件前重新读取 profile，停用旧的再
  安装；「安装时提醒角色冲突」可以在设置里关掉。

### 检查更新

- 第一次打开「模组管理」时自动检查一次；之后只在点「检查更新」时检查。切换
  配置档或游戏目录后会再自动检查一次，因为那换了一套已安装的模组。
- `gb.Updates` 通过旧 API 一次最多询问 50 个投稿，返回页面修改时间和全部
  文件（包括归档文件）。
- 判断规则：
  - 应用安装的模组只比较安装时选中的那些文件。作者只改说明不会误报；某个
    被选中的文件消失（被替换）也算更新。
  - 没有文件记录、由原版或用户手动安装的模组，退回到比较磁盘文件时间和
    页面时间。
- 点「更新」时，多文件模组先弹「选择更新文件」：默认勾选安装时选中的那些
  文件，没有能对上的时候默认最新一个。确认后重新读取页面，用选中的 ID 匹配
  当前文件；选中的文件已经不在了就中止并要求重新检查，不会悄悄换成别的文件。
- 这个窗口也是用户唯一能看清更新是什么的地方，所以它带着日期与文件详情：
  顶部是「作者最近更新」（页面修改时间与最新文件的较晚者，`latestUpload`）与
  「本机安装于」，作者替换过已安装文件时说明一句；每个文件两行，第一行是
  文件名与 `已安装` 标记（按 `library.json` 的 `FileIDs`），第二行由
  `updateFileLine` 给出上传日期、大小、下载次数、作者备注、扫描结果与是否
  旧版本。商店页共用的 `describeFile` 不动。网格卡的更新徽章也带日期
  （`updateBadgeText`，同年省年份），列表行保留完整日期。
- 更新用 `addons.Profile.Replace` 先移开旧文件再放新文件，失败回滚；完成后
  恢复原来的启用状态，并把这次选中的文件记为新的安装记录。

### 应用更新

- 应用本身用 Mygo 自带的签名更新：`mygo.json` 的 `updates` 给出公钥和
  GitHub 仓库，`mygo build` 为每个平台生成签名包、delta 和
  `update-<target>.json`，发布在 `v<版本>` 的 GitHub Release 里。
- 运行时注册 `plugins/updater/native`：它启动后自动检查、每天一次，发现新
  版本时打开一个同样由 Mygo 绘制的更新窗口，显示更新说明和下载进度。
- 设置页的「应用更新」一节通过 `updaterHooks`（`appupdate.go`）读插件的
  偏好和上次检查时间，提供手动检查与两个自动更新开关。`updaterHooks` 的零值
  表示这个构建没有更新器（测试、未启动的窗口），此时只说明不能更新的原因，
  不调用插件的任何函数。
- 版本号只有 `mygo.json` 一个来源：`Run` 把它写进 `about.Version`，界面和
  User-Agent 都读这一个值。

### 启动游戏

两种启动都只改 `gameinfo.gi`，启动请求交给 Steam（`steam://run/1422450//`）。是
哪一种由「模组管理」页的「启用模组」总开关决定（`config.json` 的
`modsDisabled`，旧文件没有这个字段时默认启用）：

- **开关开**：写入当前配置档的搜索路径，然后交给 Steam。
- **开关关**：写入游戏自带的搜索路径并移除本应用的标记。`setModsEnabled`
  写盘成功后才把开关状态落盘，失败则回滚并在启动行显示原因。此后从 Steam
  启动、重启应用都是无模组状态，直到把开关打开；开关关着时所有经
  `a.patchGameInfo` 的写入（启停、装卸、更新、切配置档、兼容性修复、设置页的
  「应用模组路径」）都不写模组路径，只改清单和文件，设置页的按钮也禁用。
- 启动器只等待约 8 秒，等它交出请求或报告失败；游戏进程归 Steam 管理，应用
  不等待它。
- 旧版本的一次性原版启动不再有入口；只有升级时配置里残留的
  `vanillaPending` / `vanillaSeen`（默认启用时）会在游戏从运行变为退出时由
  `restoreMods` 把当前配置档的搜索路径写回去一次，之后即失效。开关为关时
  这两个标记在加载时就被清掉。

### 图片

商店的缩略图和截图是同一个地址的两个尺寸。`images` 以「URL + 目标尺寸」为
键，在后台抓取并按目标尺寸解码；原始字节同时交给 `imagecache` 写到磁盘。
磁盘缓存上限 128 MiB、最多 20000 张，按文件的修改时间做 LRU（这样重启后
顺序仍然有效），键是 URL 的哈希。图片超过 4 MiB 不缓存。设置页可以查看用量
并清空。

## 持久化

### 应用数据

| 文件 | 位置 | 内容 |
| --- | --- | --- |
| `config.json` | 平台配置目录下的 `mylock/` | 游戏目录、当前配置档、主题、下载路由、网络代理、模组总开关（`modsDisabled`）与旧版一次性原版启动状态 |
| `profiles.json` | 同上 | 具名配置档的列表 |
| `library.json` | 同上 | 按模组 ID 记录的商店信息、安装时间、安装文件与手动角色覆盖 |
| `images/` | 平台缓存目录下的 `mylock/` | 图片字节，可随时删除 |
| `vdata-history.bin` | 平台缓存目录下的 `mylock/compatibility/<citadel 路径的 SHA-256>/` | 学到的游戏数据表历史，按安装目录区分 |

所有 JSON 文件都通过「写临时文件再 rename」原子替换，不会留下半个文件。

### 游戏目录

```text
<游戏目录>/game/citadel/
├── gameinfo.gi                 搜索路径；本应用只改标记段
├── gameinfo.gi.bak             第一次改动前保留的原文件
├── addons/                     默认配置档
│   ├── .dmm.json               该配置档的清单
│   ├── pak01_dir.vpk …         已启用的模组文件
│   ├── <modid>_*.vpk           已禁用（带前缀）
│   └── <profile>/              具名配置档
│       ├── .dmm.json
│       └── …
├── addons2/<profile>/…         同一配置档启用文件超过 99 个时的溢出 shard
├── addons3 … addons10
└── dmm_localization_<后缀>/    兼容性修复包（不修改原模组文件）
    ├── pak01_dir.vpk
    └── compatibility.json      输入指纹、修复记录与包哈希
```

应用只写 `addons`、`addonsN`、`dmm_localization_<后缀>` 和 `gameinfo.gi`
（含 `.bak`），不碰游戏本体。

## 兼容性检查与修复

`internal/modhealth` 保存模组健康状态：`works` / `fixable` / `partlyFixable` /
`fixed` / `originalFiles` / `needsUpdate` / `notCovered`，症状分为
`cameraAim`、`animations`、`appearance`、`model`、`gameData`、`crashRisk`
六类。状态分支顺序照原版：先看可修复项，再看未解决的警告，最后才看覆盖范围；
只检查了相机时不把「没有发现问题」当成完全正常。

缓存写在配置目录的 `mod-health.json`，独立于 `config.json`。键由模组 VPK 的
大小与修改时间（按清单顺序，不按文件名）、游戏版本（`steam.inf` 的
`ClientVersion=`）、修复规则版本和状态规则版本组成。分析期间不持锁；分析结束
后重新取一次键，不相等的结果不发布也不缓存。损坏或未知 `schemaVersion` 的
缓存当作空缓存。

`internal/modcompat` 把一个模组的 VPK 与 `internal/source2` 的游戏索引对照，
只读地产生 `Repairs` / `Warnings` / `AssetWarnings` / `Fixed`。结构检查覆盖
模型骨架、骨骼重映射、网格挂点与碰撞盒、动画接口字段、资源引用和材质接口；有安全修复
的项进入 `Repairs`，其余进入 `AssetWarnings` 并映射到对应症状。音效绑定按原版
`model_sounds` 处理：旧名 `CitadelTaggedSoundSettings_t` 就地改名为
`TaggedSoundSettings_t`，缺失时从当前游戏模型复制绑定，保留模组自带的
`scripts/tagged_sounds/*.vdata` 音效表，并把表路径以 `RERL` 引用（MurmurHash64B
资源 ID）写进模型；表类型不是 `CTaggedSound_t`、表无法解析或与游戏 ID 冲突时放弃
修复。材质除了接口比较，还会逐条解析 `RERL` 引用，缺失的依赖报为崩溃风险。
旧版蜡烛兵四个蜡质材质角色齐全且来自同一个 VPK 时，`port/material` 会运行原版的
`minion-static-glow-v1` 配方：以游戏当前材质为底，生成私有命名空间下的默认材质与
四个角色变体，再按 `scripts/npc_units.vdata` 的当前模型路径把角色绑定写进模型；
蓝宝石目标只隔离面部网格的绘制调用并替换自发光遮罩。生成文件全部进入同一个
overlay，原模组文件不改。依赖、模板、角色或命名空间校验失败时只产生
`MaterialMapping` 警告，不发布半个修复。
英雄模型路径变化时，`port/relocation` 用随包归档的 `hero-model-bindings.json`
把旧模型路径对到当前 `scripts/heroes.vdata` 中该英雄的模型；`port/animation`
在迁移前复核两边动画图、采样骨骼、骨骼层级与参考姿态（允许整条采样链一致的小幅
缩放），并拒绝模组自带的动画覆盖或游戏资源被覆盖的情况。旧模型缺少动画绑定时，
只有在采样骨架对得上的前提下才会按当前模型补齐绑定、退役已不可用的旧版动画图
选择器，并追加缺失的、直接挂在根骨骼下的采样控制骨；已有的变形骨骼与网格不动。
迁移判断先查随包的学习历史索引（`port/history`），再查归档的
`hero-model-bindings.json`；采样骨骼层级不同时，`port/animation` 的
`model_animation/rig_rebase` 路径会以当前游戏模型为底补齐控制骨、重算局部
变换，并用原模型空间绑定帧、网格 `inverseBindPose`、相机挂点和碰撞盒逐项
复核；任何一步无法证明就不迁移。迁移补全动画绑定或重排骨架后，相机修复会收到
这份动画证据（`camera.ModelOptions.AllowScaled/SampledBones`）：相机点依赖链
由当前动画骨架按名字提供时不再要求姿态证明，整体等比缩放的骨架也可通过
`port/rig` 的一致缩放检查。
动画依赖契约（`internal/modcompat/animation_contract.go`）从每个模型声明的
骨骼和动画图出发，遍历 `m_resources`、片段绑定和 `m_skeleton`，检查资源是否
存在/可读、骨骼是否有效、片段轨道数是否等于骨骼数；无法确定的布局只记为未
检查，不当作错误。其它已启用模组提供的动画资源不参与本模组的读取，相关依赖
会被标为未检查而不是缺失。模组自带采样骨架若与当前游戏语义相同（忽略骨骼与
蒙版顺序、元数据一致、参考姿态在漂移范围内），`port/animation` 会直接用当前
游戏骨架替换编译布局差异；只允许游戏新增保留关节下的叶子/分支和删除已知的
末端、扭转、瞄准或膝盖辅助骨。需要重排时以当前骨架为底，保留模组的主蒙版权重
和参考姿态，游戏新增骨骼的权重从当前骨架继承；带次级权重列表或自定义蒙版
元数据、或者布局无法证明时拒绝重排。动画依赖证明
（`internal/modcompat/animation_inputs.go`）会按有效加载顺序读取其它模组的
动画图与片段：相机接口和绑定恢复要求所有覆盖都落在模型动画图闭包与该骨架之外，
骨架刷新只有在没有覆盖可能采样该骨架时才直接进行。`ModelEvidence` 对新增或
删除骨骼的接受尚未移植，骨骼名列表不同时只产生 `UnverifiedSkeleton` 警告。
旧版 NM 片段的轨道数少于当前骨架时，`internal/modcompat/clips.go` 用命名
姿态锚点、模型骨架和 `port/animation` 的布局求解器还原作者轨道顺序，插入
缺失骨骼的静态轨道并重排压缩帧；带次级动画或骨索引通道、顺序无法唯一确定、
或片段由其它模组提供时只产生 `AnimationMapping` 警告。
游戏数据兼容（`port/vdata` 与 `internal/modcompat/data.go`）覆盖每个启用的
`scripts/*.vdata_c`：以当前游戏表为底，按加载顺序合并各模组的改动，用随包的
`port/history` 基线匹配区分作者改动与编译噪声，再按原版规则迁移枚举别名、
退役的升级项键、继承定义、英雄可见性字段和新增英雄编号。缺定义、竞争定义、
继承环、未知类或枚举都只产生 gameData 警告，不保留半条依赖链。合并结果以
整个配置档为单位生成，同一张表只写一份；单模组分析通过 `Scope.ProfileData`
只报告发现，`modcompat.FixData` 负责跨模组合并与编码，overlay 用
`BuildWithData` 把这份共享表和其他修复一起打包。每次分析或构建兼容包时，
读到的当前游戏表都会记入按安装目录区分的本机学习历史（平台缓存目录下的
`vdata-history.bin`）：模组作者的表会先匹配随包索引，再匹配本机学到的更新
版本，因此游戏更新后仍能判断旧表是按哪一版写的。检查若学到新内容会报告
`HistoryChanged`，并重建当前配置档的兼容包。本地化 `.txt` 走同一套
配置档级合并（`port/localization` 与 `modcompat.FixLocalization`）：按加载
顺序合并每个词条，模组对游戏文件的副本会先用当前游戏文本打底，因此模组
文件漏掉的词条不会消失；两个受保护的英雄名文件会丢弃随包历史索引里出现过
的旧词条。合并结果按规范 BOM/CRLF 格式输出。HUD 布局按 LaCo 块逐个面板比较：模组丢失了
当前游戏仍有的面板时，会列出面板名并附上 `console.log` 中相关的加载错误。HUD
结果只是提示，不改变模组状态，也不写进兼容包。本地化词条与
数据表定义出现多个候选时，兼容包会暂停写入并在兼容性窗口里列出冲突：玩家可以
选择游戏原值、任一候选模组的版本，或沿用加载顺序。选择写进包旁的
`compatibility-review.json`，并立即重建兼容包；只有冲突集合、相关模组的文件
戳、游戏文件和本机学习历史的摘要都与保存时一致，保存的选择才会被复用，否则
重新询问。没有评审过的冲突不会被默认候选静默写入。数据表的竞争定义仍会作为
gameData 警告出现在健康检查里。
迁移后的模型仍会经过相机与音效修复和结构
检查，任何无法证明的差异都只产生 `ModelMapping` 警告。`internal/modcompat` 的修复范围（`RepairScope`）保护没有加入兼容包的已安装
模组：本地化文本和游戏数据表只要还有别的副本就不改写，二进制资源只在对方是
加载顺序赢家时保护。手动放进 shard 目录、清单里没有的 `pakNN_dir.vpk` 也会
被扫描到并参与保护。后台重建兼容包会跳过这些文件，显式修复则直接报错并点名
冲突的模组，避免写出一份没有该修复的包却仍显示可修复。检查编排层也用同一套
范围判断已开启兼容性的模组是否有文件被他人保护，有则标记为无法单独修复。
跨模组的同一
模型路径在检查编排层统一检测，只进入报告而不写缓存（是否冲突取决于当前安装
的其它模组），并禁止对冲突模组做单模组修复。对加载顺序赢家，检查编排层还会沿
模型的动画图、片段、骨骼和 included model 引用走一遍闭包；如果其中某个文件按
当前加载顺序来自别的模组、且字节不同，就在重叠提示里点名该模组和文件，说明
模型可能混入别人的动画。这段文字是来源证据，不改变修复状态。检查编排层还会把其它已启用模组的
模型路径和英雄注册表覆盖传给分析器，迁移目标被别的模组占用时放弃迁移。
分析器还会区分未加载模型与道具模型：只有被游戏资源或已重定位模组资源
引用（`RERL` 或 `vdata` 字符串）的模组模型才参与健康判定，孤立模型既不计数
也不产生症状；不在英雄注册表、也不是迁移目标的模型按道具处理，其镜头接口、
挂点、动画接口与映射警告仍计入警告数，但不产生「相机」「动画」「模型」症状。
`internal/overlay` 把修复后的资源打包成独立 VPK。包与回执的命名、默认与配置档后缀、`pak01_dir.vpk` 文件名
都照原版：

- 后缀：默认配置档 `default`，其它配置档是 `hex(SHA-256(folder)[:8])`。
- 回执 `compatibility.json` 带 `generator: "mylock"` 和独立 revision；不信任
  原版回执，原版也不信任这里的，双方都会重建。
- 写包顺序 fail closed：临时文件写 VPK → 回读逐条目校验 → rename → 写回执；
  回执失败删除新 VPK；没有修复内容时删除旧 VPK，并写一份“无需修复”的回执；
  撤掉修复时 VPK 与回执一并删除。
- `gameinfo.gi` 里兼容包目录排在模组目录之前；包不存在时不写该路径。

锁顺序固定为 `profileWriteMu -> gameinfoMu -> game.writeMu`。修复开始前和提交前
各查一次游戏是否在运行；先删旧包、再原子写清单、然后重建包并应用搜索路径。
任何保持性校验失败都放弃修复、只留下警告，不写盘。

## 兼容性约束

以下内容与 Tauri 原版或已发布的数据格式绑定，改动会破坏互操作：

- `.dmm.json` 的字段、版本号 3、固定临时文件名 `.dmm.json.tmp`，以及
  `Load` 在崩溃后从临时文件恢复的行为。
- VPK 命名规则：`pakNN_dir.vpk` 的顺序、禁用时的模组 ID 前缀、多压缩包时的
  变体限定名。两边必须对同一个文件得出同一个名字。
- `gameinfo.gi` 的开始 / 结束标记，以及原版搜索路径的内容。
- 只改游戏目录中上面列出的文件。

新增字段应遵守现有格式的读写方式（未知字段的保留策略以原版为准），不要
「顺手整理」JSON 的键顺序或空值。

## 安全与失败处理

- **压缩包是不可信输入**：解包前检查每个路径，只写入指定目录；拒绝链接；
  不信任权限位。
- **下载地址受限**：只从 `gamebanana.com` 和 `deadlockmods.app`（含跳转）
  取文件；跳转逐跳检查。文件服务器的子域名来自 API，但只有字母、数字和 `-`
  的记录会被采用，再固定拼上 `.gamebanana.com`，所以列表本身指不到别处。
  用户配置的代理只改变连接怎么走，不改变允许的地址。
- **完整性校验**：API 给了大小和 MD5 就校验；不符会删除半成品，续传也救不
  回来。
- **可回滚的文件操作**：安装和更新先记录已写文件，任何一步失败都撤掉；清单
  最后写。`gameinfo.gi` 改动前保留 `.bak`，并拒绝写入自己校验不通过的内容。
- **界面不崩溃**：错误以字符串状态进入快照，显示在对应位置；后台协程失败
  不会 panic 主线程。
- **游戏运行保护**：运行期间不允许移动任何 VPK；移动前再检查一次，而不是
  相信上一次轮询。

## 构建与测试

```bash
make build   # 当前平台
make         # 全部平台安装包
make check   # go vet + mygo vet + 全部测试
make dev     # 热重载开发
```

Mygo 的版本固定在 `go.mod` 的 tool 指令里，通过 `go tool mygo` 调用。
`make vet` 对 `internal/app` 运行 `mygo vet`，因为界面代码现在都在那里；
根包只剩入口。

测试按层组织：

- 领域包（`addons`、`archive`、`config`、`download`、`game`、`gb`、
  `imagecache`、`vdf`）是普通单元测试。网络用 `httptest`，文件用临时目录，
  `download` 还能在测试中缩短重试间隔。
- `app` 包测试在同一个包内，直接构造 `app`，在没有窗口的情况下运行视图
  （`ui` 的测试视图允许像用户一样点击），用 `waitFor` 等后台协程发布结果。
  `launch_test.go` 用一个假的 Steam 启动脚本来读回 `steam://` 地址。
  `game.running` 是字段而不是直接调用，测试可以替换进程检测的结果。
- `internal/modcompat/corpus_test.go` 默认跳过。设置 `MYLOCK_TEST_CITADEL`
  指向游戏的 `citadel` 目录后，会在真实安装上解码并学习英雄/技能数据表；
  再加 `MYLOCK_TEST_MOD_VPK` 指向一个模组 VPK，会对它跑完整的兼容性分析，
  并确认每个修复后的文件仍是可解析的资源。`MYLOCK_TEST_CORPUS` 可以指向
  一份与原版相同格式的本地语料清单（id、name、url、archive、sha256、vpks）：
  每个案例先核对归档摘要，再跑分析与修复，并检查修复后的资源块数不变；
  `MYLOCK_TEST_CORPUS_ID` 只跑其中一个案例。游戏资产与下载的模组都不进入仓库。
- `internal/modcompat/benchmark_test.go` 提供开发者基准：合成词条表的配置档
  合并默认可直接运行；设置前述两个环境变量后，`BenchmarkAnalyzeRealMod` 会
  在真实安装上测量完整的单模组分析。

## 扩展指引

- 新的**领域能力**（新的 API、新的文件格式、新的平台适配）放进
  `internal/<name>`，不要放进 `app`；`app` 只负责把它接到界面上。
- 新的**页面**加在 `app` 的 router 和左侧栏；页面状态放进 `app` 或对应子
  结构，遵循「主线程改，后台结果经 `publish` 回来」。
- 新的**持久化字段**要同时考虑旧文件缺字段时的行为，以及是否属于上面列出的
  兼容格式。
- 任何会移动 VPK、改 `gameinfo.gi` 或替换清单的操作，都要先确认游戏没在
  运行，并为中途失败准备回滚。
