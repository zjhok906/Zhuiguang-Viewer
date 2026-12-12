# 追光看图 · Zhuiguang Viewer

经典看图 · 摄影爱好者专业版。Windows 64 位便携程序，解压整个安装包后运行 EXE，不需要安装。

- [Windows 下载与版本说明](https://github.com/zjhok906/Zhuiguang-Viewer/releases)
- [保留的原版 v0.25](https://github.com/zjhok906/Zhuiguang-Viewer/releases/tag/v0.25)
- [本次复原版源码](source) · [构建说明](BUILD.md)

本仓库的源码是按原版界面和功能复原后维护的代码，并不是找回来的原始 v0.25 工程。本次处理了 PSD 双击时误用列表缩略图、部分 16 位 PSD 原尺寸读取及批量复制选片的张数限制。PSD 没有可验证的合成画面、也不能可靠重建时，会明确标明只能预览或按单张报告转换失败。

云端回归包含 6909 × 13227 的 PSD 样本、100% 原尺寸及加减键、1,001 张选片复制、RGB/CMYK PSD 转 JPG 保留 300 DPI。Windows 版按同一源码交叉编译；云端验证不代表所有 Windows 环境或所有 PSD 文件均已实测。
