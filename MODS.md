# 源码修改快照

NovelAI 原生生图按实际交付的 PNG 或 WebP 像素结算。ZIP、JSON、SSE 和 MessagePack 共用图片解码逻辑。流式结算只计每个样本的第一张完整最终成图。
