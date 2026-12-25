# Casebook 架构

## 分层

```text
main.go + internal/gui
        │
        ▼
internal/library
   ├── catalog.db
   ├── derived/search.db
   ├── scan / watcher / queue
   └── hidden worker process
             ├── internal/worker
             ├── mailparse
             └── internal/ocr
                   ├── macOS Vision
                   ├── Windows.Media.Ocr
                   └── 微信 OCR（Windows 可选，经 wcocr.dll 调用本机微信组件）
```

| 包 | 职责 |
|---|---|
| `internal/gui` | MyGo 原生桌面界面、标签与虚拟目录交互、整理队列 |
| `internal/library` | 资料库、跨平台锁、增量发现、SQLite 目录与派生索引、任务调度 |
| `internal/worker` | 同一可执行文件的隐藏 worker 入口；MSG 和图片二进制校验与提取 |
| `internal/ocr` | macOS Vision、Windows.Media.Ocr 与可选的微信 OCR 适配、目录探测和回退 |
| `internal/config` | 最近打开的资料库列表与全局 OCR 偏好；不包含索引内容 |
| `internal/applog` | 仅写启动/错误元数据的普通日志，不记录正文 |

## 数据目录

```text
Library/
├── 用户原文件（Casebook 只读）
└── .casebook/
    ├── library.json       格式版本与稳定 Library ID
    ├── lock               操作系统独占锁
    ├── catalog.db         Item、状态、标签、虚拟目录和关系
    ├── derived/search.db  正文、OCR 文本与 FTS5 索引
    └── tmp/jobs/          隔离 worker 的临时请求与结果
```

`catalog.db` 是人工元数据权威存储。删除 `derived/search.db` 不会丢失标签或虚拟目录，应用会在下次打开时重新排队生成派生索引。

## 身份与增量策略

- Item 使用随机稳定 ID，不依赖路径或 hash。
- 文件未变化时只比较大小和纳秒级修改时间，不重新哈希。
- 同路径内容变化时保留 Item ID、标签和虚拟位置，替换当前内容索引。
- 旧路径消失且新路径具有唯一相同 hash 时，视为移动并保留身份。
- 多个相同 hash 候选存在时不做任意匹配。
- 内容完全相同的两个现存文件仍是两个 Item，标签互不合并。

## 处理隔离

GUI 不加载解析器动态库。每个待处理项由主可执行文件以隐藏参数重新启动为 worker，通过 `.casebook/tmp/jobs/` 中的一次性 JSON 文件交换结果。worker 有 5 分钟超时；主进程终止后，未完成项在下次打开时回到 `queued`。

macOS 使用 Vision framework，Windows 默认使用系统 `Windows.Media.Ocr`。Windows 版本可选微信 OCR：发布包只附带轻量桥接 DLL `wcocr.dll`，识别时再调用用户本机已安装的微信 3.x 或 Weixin 4.x 组件。桥接调用放在独立短生命周期进程中，超时、崩溃或加载失败不会拖垮图片 worker，并可回退到 Windows 自带 OCR。发布包不包含腾讯的 OCR 引擎、模型或 `mmmojo` 运行库。

## OCR 来源与重新识别

- `items.content_hash` / `processed_hash` 继续表示文件内容和处理结果是否匹配。
- `ocr_engine`、`ocr_engine_version`、`ocr_signature` 记录实际识别引擎；自动回退时记录最终成功使用的引擎。
- 重新识别使用 `refresh_status` 附加状态，不把已完成的 `ready` Item 降级；已有 OCR 文本在新结果成功前继续有效，失败时保留已有文本并记录刷新错误。
- 切换设置不会自动重跑已有图片；设置页可批量重新识别由其他引擎处理的图片，详情页可单张重新识别。

## 离线边界

应用不导入或启动 HTTP 服务，不监听端口，不包含遥测、更新器、WebView 或在线资源。OCR 只调用本机系统能力或用户已安装的本地微信组件，不下载模型，也不上传图片。用户点击“打开原文件”后仍由操作系统接管。
