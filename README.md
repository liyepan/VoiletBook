# VoiletBook

## v0.1.1 更新

- 新增管理员专属「用户管理」：列出用户、新建普通用户（自动分配随机用户名 vb_xxxxxxxx）、重置普通用户密码、删除普通用户。管理员账号由 Docker 环境变量管理，不能在此修改或删除。
- 关闭公开注册：登录界面不再提供注册入口，POST /api/auth/register 返回 403。已有账号不受影响。
- 普通用户看不到 WebDAV 配置和上传按钮；相关接口对非管理员返回 403。

极轻盈的自托管私人电子书库。**JetBrains Compose Multiplatform**（Web + Android 共享架构）前端 + **Go / SQLite / WebDAV** 单二进制后端，内存占用仅 ~27 MB，彻底告别笨重的 Calibre-Web。

## 核心特性

- **JetBrains Compose Multiplatform UI**：基于 `commonMain` 共享界面与业务逻辑，当前编译为 Web 端，并预留 `androidMain` 目录结构方便后续直接构建 Android 客户端；内置子集化 **Noto Sans CJK SC** 字体，中文渲染清晰无乱码。
- **书架式主页（收藏夹）**：默认主页以温暖木质书架样式展示用户收藏的书籍，封面按书名、作者、格式自动生成。
- **所有书籍（按书名排序）**：每行展示小封面、书名、格式/书架标签与体积，最右侧一键星号收藏，管理员支持**长按删除**。
- **书架分类管理**：按分类整理书库，管理员可新建、重命名、删除书架，上传书籍时可指定放入任意书架。
- **WebDAV 图书存储**：管理员在「设置」中配置 WebDAV 地址、账号、密码与目录并支持一键测试连接；凭据经 AES-256-GCM 加密保存在 SQLite 数据库中，普通用户仅需登录 VoiletBook 账号即可阅读。
- **账号体系**：
  - 管理员账号、密码与邮箱通过 Docker 环境变量写死并自动同步；**仅管理员可上传和删除书籍**。
  - 普通用户注册时自动分配随机用户名（`vb_xxxxxxxx`），绑定邮箱，支持**用户名或邮箱**登录，并可自定义头像与昵称。
- **多格式在线阅读**：内置 TXT/MD（支持 UTF-8 / GBK 自动识别、字号与纸张/护眼/夜间主题）、EPUB（本地内置 epub.js，离线可用，支持目录与进度保存）、PDF 在线阅读，并支持原文件下载。
- **极简持久化**：所有元数据、用户头像与 SQLite 数据库全部存放在 `/app/db`，Docker 映射该目录即可完成持久化。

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

或使用 `docker-compose.yml`：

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

## 环境变量说明

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 监听端口 |
| `DB_DIR` | `/app/db` | SQLite 数据库与用户头像持久化目录 |
| `ADMIN_USERNAME` | `admin` | 管理员用户名（每次启动同步） |
| `ADMIN_PASSWORD` | `admin123` | 管理员密码（每次启动同步） |
| `ADMIN_EMAIL` | `admin@voiletbook.local` | 管理员邮箱（可用于登录） |
| `JWT_SECRET` | 自动生成 | 可选，未设置时自动生成并持久化在 `DB_DIR/.jwt_secret` |

## 本地开发构建

```bash
# 1. 构建 Compose Multiplatform Web 前端
./gradlew :composeApp:jsBrowserDistribution

# 2. 复制前端产物并构建 Go 后端
cp -r composeApp/build/dist/js/productionExecutable/* server/webdist/
rm -f server/webdist/*.map
cd server && go build -o ../voiletbook-server .
```
