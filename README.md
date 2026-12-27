# VoiletBook

极轻盈的自托管私人电子书库。**Go + SQLite + WebDAV** 单文件二进制后端，内嵌 **Vue 3** 网页前端。网页使用浏览器原生渲染和系统自带中文字体，首屏只需下载约 40 KB（gzip），不再需要下载图形引擎和字体文件。

![VoiletBook](web/public/icon.svg)

## 核心特性

- **Vue 3 网页界面**：延续暖色书房风格，支持手机端自适应（侧边栏变为抽屉）。
- **可折叠左侧边栏**：左上角用户卡片（头像、昵称、随机用户名、管理员标识、登录），左下角**仅管理员可见**的「上传书籍」。
- **收藏夹（默认主页 · 书架样式）**：木质书架分层展示收藏书籍，封面按书名、作者、格式自动生成。
- **所有书籍**：按书名排序；每行有小封面、书名、格式/书架/大小，右侧星号收藏；管理员**长按**（或右键）删除。
- **书架分类**：管理员可新建、编辑、删除书架；上传时可选择目标书架。
- **用户管理（仅管理员）**：新建普通用户（自动分配随机用户名 `vb_xxxxxxxx`）、重置普通用户密码、删除普通用户。公开注册已关闭。支持用户名或邮箱登录。
- **WebDAV 图书存储（仅管理员可配置）**：地址、账号、密码（AES-256-GCM 加密）与目录保存在 SQLite；普通用户只需登录即可阅读。
- **在线阅读**：TXT/MD（UTF-8/GBK 自动识别、字号、纸张/护眼/夜间主题、进度保存）、EPUB（内置 epub.js，打开书籍时才加载）、PDF，并支持下载。
- **静态资源优化**：gzip 压缩、ETag、带哈希的资源长期缓存、`index.html` 协商缓存。
- **持久化**：数据库与头像存放在 `/app/db`。

## 快速开始（Docker）

```bash
docker run -d \
  --name voiletbook \
  -p 8080:8080 \
  -e ADMIN_USERNAME=admin \
  -e ADMIN_PASSWORD=your_strong_password \
  -e ADMIN_EMAIL=admin@example.com \
  -v /your/path/db:/app/db \
  git.linuxacme.com/liyepan/voiletbook:latest
```

或 `docker compose up -d`：

```yaml
services:
  voiletbook:
    image: git.linuxacme.com/liyepan/voiletbook:latest
    container_name: voiletbook
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      - PORT=8080
      - DB_DIR=/app/db
      - ADMIN_USERNAME=admin
      - ADMIN_PASSWORD=change_me_strong_password
      - ADMIN_EMAIL=admin@example.com
    volumes:
      - ./db:/app/db
```

从旧版本升级时保持原来的 `/app/db` 挂载即可，数据库会原样继续使用。

## 环境变量

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 监听端口 |
| `DB_DIR` | `/app/db` | SQLite 数据库与头像目录 |
| `ADMIN_USERNAME` | `admin` | 管理员用户名（每次启动同步） |
| `ADMIN_PASSWORD` | `admin123` | 管理员密码（每次启动同步） |
| `ADMIN_EMAIL` | `admin@voiletbook.local` | 管理员邮箱（可用于登录） |
| `JWT_SECRET` | 自动生成 | 未设置时生成并保存在 `DB_DIR/.jwt_secret` |

## 本地构建

```bash
cd web && npm ci && npm run build && cd ..   # 输出到 server/webdist
cd server && CGO_ENABLED=0 go build -ldflags="-s -w" -o ../voiletbook-server .
```
