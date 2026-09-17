# 音视频转文字

首页点击“音视频转文字”，选择文件、讲话语言和识别模型，再点击“开始提取文字”。完成后可编辑、复制或下载 UTF-8 TXT。

支持 MP3、MP4、WAV、M4A、AAC、FLAC、OGG、OPUS、WMA、MKV、MOV、AVI、WEBM、MPEG、MPG、M4V、WMV、3GP、AIFF、AIF。单文件最大 500 MB，实际解码取决于 FFmpeg 和文件是否包含有效音轨。

该功能识别音轨里的讲话，不提取视频画面上的文字，也不读取已有字幕轨。语言可自动识别，或指定中文、英语、日语、韩语；保留原语言，不翻译。

## 安装本地依赖

1. 安装 Python，在终端运行 `pip install -U openai-whisper`。
2. 安装 FFmpeg，将其可执行文件目录加入 PATH。
3. 在终端确认 `whisper --help` 和 `ffmpeg -version` 均可运行，然后重启本应用。

官方安装说明和模型信息：[OpenAI Whisper](https://github.com/openai/whisper)。无需 API Key；应用将上传文件保存到本机临时目录，使用本地 Whisper CLI 识别。

首次使用某个模型时，Whisper 会联网下载模型并缓存到用户目录；模型缓存完成后可以离线识别。默认 Base，可选 Tiny、Small、Medium；较大模型通常更准确，也需要更多内存和时间。当前使用 CPU 模式以兼容没有独立显卡的机器。

同时只运行一个转写任务，最长两小时；用户可取消转写。临时上传文件和结果在请求结束后清理，下载的模型缓存保留。正常结束、错误和取消均执行临时文件清理；强制关闭程序可能遗留临时目录。

## 接口

- `GET /api/media/status`：返回 `ready`、`missing`、`maxBytes`。
- `POST /api/media/transcribe`：multipart 表单，`file` 为音视频文件，`language` 默认为 `auto`，`model` 默认为 `base`。返回 `{ "text": "识别文字", "filename": "原文件名" }`。

环境缺失返回 503，已有转写任务返回 409，上传或参数无效返回 400，超出请求大小限制返回 413，解码或识别失败返回 422，超时返回 408。
