# 追光看图 v0.28.3｜选片与复制安全修正

本次是选片安全维护版，不改变此前证件照、批转、排版及抠图功能。

- 已完成选片之后，同名文件被换成不同内容时，不继承已选标记；明确重选新内容后可以复制。
- 等待验证选片时禁止提前冻结复制清单，防止漏片；实际复制再次核对文件身份。
- 独立真实 Windows 候选验收：301 张合成图，1205 张非连续选中合成图，36 个公开 NEF 文件（3 幅样本复用，共约 1.82 GB），核对每个目标文件与源文件 SHA-256，原图不变。参见 [同名替换、等待核对、301 张](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51338109252)、[36 NEF](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51342517891)、[1205 张](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51492674773)。非用户本机测试，不能推断千张 RAW 性能；PSD 全色彩配置和特殊层未承诺原样保留。
- 便携版请保留 codecs 和授权说明，完整解压后运行追光看图.exe。完整源码和 SHA256 校验表一同提供。

[CPAL 1.0](LICENSE) · 商业合作：zhang_906@outlook.com
