# 声纹模型与服务形态：可行性验证

日期：2026-12-27。标 **实测** 的数字是本次在开发机（Apple M4，有其他任务同时运行）上测的；标 **公布** 的是发布方给出的；标 **假设 / 估计** 的没有测过。

## 结论

- **模型**：3D-Speaker 的 CAM++ 中英文版（`speech_campplus_sv_zh_en_16k-common_advanced`），192 维，28 MB，ModelScope 标 Apache-2.0。在中文、英文、儿童三组数据和噪声、混响条件下最均衡，单线程算 2 秒语音约 12 毫秒（实测）。
- **形态**：一个独立的 Go 小程序，用 `sherpa-onnx` 的 Go 绑定，单独的 Go 模块和容器镜像；不放进 `aiiotd`。
- **起始阈值**（只适用于这个模型）：`Accept = 0.40`，`Margin = 0.05`，`MinSpeech = 1 s`；大人专用操作建议另设 0.50。**现在代码里的默认值 `Accept = 0.6` 对它过高**：2 秒以内的话会有三到五成认不出（实测）。
- **孩子认不准**：6–8 岁、1.5 秒语音的等错误率约 20%，13–16 岁约 7%（实测，冰岛语数据）。3–5 岁没有测到。“只回应登记过的人”的严格模式不适合给小孩子用。
- **只凭声音分不出大人和孩子**：音高上成年女性与 6–12 岁孩子大量重叠。只能靠认出登记过的大人，其余一律按孩子对待（现有代码就是这样）。

## 候选模型

错误率为等错误率（EER），均为 **公布** 值，测试集和训练方式不同，不能直接横向比较。

| 模型 | 语言 | 向量 | ONNX 大小 | 公布 EER | 权重许可 | 现成 ONNX |
| --- | --- | --- | --- | --- | --- | --- |
| 3D-Speaker CAM++ 中英 | 中、英 | 192 | 28 MB | CN-Celeb 5.98%，VoxCeleb-O 1.16% | Apache-2.0 | sherpa-onnx 转换 |
| 3D-Speaker CAM++ 中文（20 万人） | 中 | 192 | 28 MB | CN-Celeb 4.32% | Apache-2.0 | 同上 |
| 3D-Speaker ERes2NetV2 中文（20 万人） | 中 | 192 | 71 MB | CN-Celeb 3.81% | Apache-2.0 | 同上 |
| WeSpeaker ResNet34-LM | 英 | 256 | 27 MB | VoxCeleb-O 0.797% | CC BY 4.0（要署名） | 发布方提供 |
| WeSpeaker CAM++_LM | 英 | 512 | 29 MB | VoxCeleb-O 0.707% | 两处说法不一，见“许可” | 发布方提供 |
| NeMo TitaNet-S | 英 | 192 | 40 MB | 见“未能核实” | NGC 页：NeMo 工具包许可（Apache-2.0） | sherpa-onnx 转换 |
| NeMo TitaNet-L | 英 | 192 | 101 MB | VoxCeleb1 0.66% | CC BY 4.0（要署名） | sherpa-onnx 转换 |
| SpeechBrain ECAPA-TDNN | 英 | 192 | 检查点 83 MB | VoxCeleb1 0.80% | Apache-2.0 | 没有（只有 pickle 检查点，未测） |
| ReDimNet | 英等 | — | — | — | 代码 MIT | 仓库未直接提供，未测 |

用 VoxBlink2 训练的模型（如 WeSpeaker SimAM-ResNet）不考虑：发布方写明数据和模型为 CC BY-NC-SA 4.0，禁止商用。

## 耗时与内存（实测）

单线程，输入为 16 kHz 语音，含特征计算，30 次取中位数。

| 模型 | 1 s | 2 s | 4 s | 进程峰值内存 |
| --- | --- | --- | --- | --- |
| CAM++ 中英 | 7 ms | 12 ms | 23 ms | 172 MB |
| ResNet34-LM | 16 ms | 29 ms | 61 ms | 154 MB |
| WeSpeaker CAM++_LM | 7 ms | 12 ms | 23 ms | 170 MB |
| TitaNet-S | 5 ms | 9 ms | 17 ms | 231 MB |
| TitaNet-L | 11 ms | 17 ms | 30 ms | 299 MB |
| ERes2NetV2 | 29 ms | 59 ms | 121 ms | 366 MB |

两线程对小模型最多快三成左右，CPU 时间却多出四到六成，建议每个请求单线程、多请求并发。

150 毫秒的预算：除 ERes2NetV2 的 4 秒输入已接近上限外，都有余量。x86 服务器核心通常比 M4 慢，**估计** 慢 2–4 倍，CAM++ 仍在 100 毫秒内；上线前要在目标机器上量一次。

## 测试方法

**数据**（只用于本地评测，不分发，不进仓库）：

| 组 | 语料 | 许可 | 规模 | 局限 |
| --- | --- | --- | --- | --- |
| 中文大人 | AISHELL-3 | Apache-2.0 | 60 人 | 录音室，登记与测试大概率同一次录制；多为年轻女性，个别是少年 |
| 英文大人 | LibriSpeech dev/test-clean | CC BY 4.0 | 80 人 | 朗读；登记与测试尽量取自不同章节 |
| 儿童 | Samrómur Children 的 dev/test | CC BY 4.0 | 102 人登记，6–16 岁；另有只做“外人”的孩子 | **冰岛语**；众包录音，同一人多半同一次录制，说话人标注可能有错；没有 4–5 岁 |

没有找到许可可用的中文儿童语料：查到的 ChildMandarin 是 CC BY-NC-SA（非商用），AISHELL-3 只有 2 名儿童。没有注册账号，也没有接受任何协议。

**条件**：

- 登记：每人 3–4 句干净语音（中位数：中文 9.7 秒、英文 16 秒、儿童 6.6 秒），逐句算向量后取平均。
- 测试：按能量检测取 1 / 1.5 / 2 / 3 秒。
- Opus：用 libopus 按小智固件的设置编解码（16 kHz 单声道 60 ms、AUDIO 模式、复杂度 0、VBR、DTX、码率自动；中位 14.7 kbit/s）。
- 噪声（**合成**，代替真实环境）：粉红噪声 15 / 5 dB；4 个人声混合 10 dB（代替电视、旁人）；“远场” = 合成混响 RT60 0.4 秒加 15 dB 噪声。都在 Opus 编码之前加。

没有用真实玩具麦克风和手机录音。绝对数值要用真机录音复核，模型间的相对关系更可信。

## 准确率（实测）

### 模型对比：2 秒语音的 EER（中文 / 英文 / 儿童）

| 模型 | 仅 Opus | 远场 | 噪声 5 dB |
| --- | --- | --- | --- |
| **CAM++ 中英** | **0.5 / 1.6 / 4.9** | **1.9 / 2.8 / 10.4** | **2.8 / 3.6 / 12.0** |
| ERes2NetV2 中文 | 0.3 / 4.5 / 3.8 | 1.6 / 9.5 / 8.7 | 2.8 / 13.1 / 10.9 |
| ResNet34-LM | 1.2 / 1.6 / 5.5 | 6.9 / 3.2 / 10.4 | 10.5 / 6.3 / 17.5 |
| WeSpeaker CAM++_LM | 3.1 / 1.4 / 9.3 | 8.1 / 4.3 / 15.3 | 15.9 / 6.5 / 19.7 |
| TitaNet-S | 1.7 / 1.4 / 5.6 | 8.6 / 4.7 / 15.8 | 8.6 / 4.1 / 15.3 |
| TitaNet-L | 2.8 / 0.9 / 7.0 | 8.6 / 3.8 / 15.3 | 11.1 / 3.6 / 16.9 |

ERes2NetV2 在中文和儿童上略好，但英文差很多；它在干净中文上的 0.04% 好得可疑（训练数据未公开，可能含 AISHELL）。产品要中英双语，所以不选。

### CAM++ 中英：各时长的 EER（%）

| 组 | 条件 | 1 s | 1.5 s | 2 s | 3 s |
| --- | --- | --- | --- | --- | --- |
| 中文 | 干净 | 0.9 | 0.6 | 0.3 | 0.3 |
| 中文 | Opus | 1.4 | 0.8 | 0.5 | 0.6 |
| 中文 | 人声干扰 10 dB | 4.2 | 2.5 | 1.4 | 1.1 |
| 中文 | 远场 | 3.8 | 2.3 | 1.9 | 1.4 |
| 中文 | 噪声 5 dB | 5.6 | 3.1 | 2.8 | 1.9 |
| 英文 | 干净 | 1.7 | 1.5 | 1.1 | 1.3 |
| 英文 | Opus | 2.1 | 1.3 | 1.6 | 1.3 |
| 英文 | 人声干扰 10 dB | 4.4 | 2.2 | 1.8 | 1.6 |
| 英文 | 远场 | 5.2 | 3.8 | 2.8 | 2.4 |
| 英文 | 噪声 5 dB | 7.1 | 4.1 | 3.6 | 2.9 |
| 儿童 | 干净 | 6.9 | 5.0 | 3.3 | 2.9 |
| 儿童 | Opus | 8.8 | 6.4 | 4.9 | 3.1 |
| 儿童 | 人声干扰 10 dB | 16.0 | 12.8 | 9.8 | 8.8 |
| 儿童 | 远场 | 16.6 | 12.4 | 10.4 | 7.4 |
| 儿童 | 噪声 5 dB | 16.8 | 13.9 | 12.0 | 9.2 |

儿童 3 秒一列只有 68 次测试，波动大。儿童按年龄（1.5 秒，Opus 与远场合并）：6–8 岁 20.6%（36 人），9–12 岁 16.2%（33 人），13–16 岁 7.2%（33 人）。

**两个做法的效果**（2 秒）：

- 登记录音先过一遍 Opus：影响很小且方向不一（远场下中文 1.9→1.7，英文 2.8→2.8，儿童 10.4→11.4）。成本低，可以照方案做，但不要指望它解决麦克风差异。
- 用玩具端高把握语音校准（**近似**：加入 3 段远场语音，与原模板平均）：中文 2.8→1.1，英文 3.4→1.5（1.5 秒，Opus 与远场）。值得做。儿童语料每人录音太少，没有测。

## 家庭场景与阈值（实测，CAM++ 中英）

按 `speaker.match` 的规则模拟：从同一组里抽 2–6 人组成“家庭”，测试话语为 1.5–2 秒、Opus 与远场各半；“外人”是同组的另一个人。三个数依次是 **家人认不出 / 认成别的家人 / 外人被当成家人**（%），`Margin = 0.05`。

`Accept = 0.40`：

| 家庭 | 2 人 | 3 人 | 4 人 | 5 人 | 6 人 |
| --- | --- | --- | --- | --- | --- |
| 中文大人 | 2.4 / 0.0 / 3.3 | 2.3 / 0.0 / 5.1 | 2.3 / 0.0 / 6.1 | 2.6 / 0.0 / 7.0 | 2.4 / 0.0 / 8.5 |
| 英文大人 | 7.8 / 0.0 / 0.8 | 7.2 / 0.0 / 1.2 | 7.0 / 0.0 / 1.9 | 7.7 / 0.1 / 2.2 | 8.0 / 0.0 / 2.6 |
| 儿童，随机 | 7.5 / 0.4 / 23.7 | 9.8 / 0.7 / 26.2 | 11.9 / 0.9 / 26.6 | 13.3 / 1.0 / 26.1 | 15.1 / 1.1 / 26.6 |
| 儿童，近似兄弟姐妹 | 9.6 / 0.6 / 18.8 | 13.5 / 0.9 / 18.4 | 16.2 / 0.9 / 19.0 | 18.7 / 1.3 / 18.6 | 20.6 / 1.6 / 18.4 |
| 儿童，声音最像的几个 | 21.0 / 2.0 / 16.7 | 24.2 / 1.6 / 17.4 | 25.7 / 1.6 / 17.4 | 28.5 / 1.2 / 16.5 | 30.0 / 1.5 / 15.8 |

“近似兄弟姐妹” = 同性别、年龄差不超过 3 岁；真正的兄弟姐妹更像，没有数据。

换阈值（4 人家庭）：

| 家庭 | 0.35 | 0.40 | 0.50 |
| --- | --- | --- | --- |
| 中文大人 | 1.1 / 0.0 / 12.6 | 2.3 / 0.0 / 6.1 | 9.5 / 0.0 / 0.9 |
| 英文大人 | 4.0 / 0.0 / 4.7 | 7.0 / 0.0 / 1.9 | 22.0 / 0.0 / 0.0 |
| 儿童，随机 | 10.0 / 1.0 / 35.6 | 11.9 / 0.9 / 26.6 | 23.7 / 0.6 / 10.1 |

差值 `Margin`（近似兄弟姐妹，4 人，`Accept = 0.40`）：

| Margin | 认不出 | 认成别的家人 | 外人通过 |
| --- | --- | --- | --- |
| 0 | 3.6 | 4.8 | 33.1 |
| 0.05 | 14.8 | 1.0 | 19.0 |
| 0.10 | 27.4 | 0.2 | 8.3 |

话越短越难（4 人，`Accept = 0.40`，认不出 %，中文 / 英文 / 儿童）：远场 1 秒为 14 / 37 / 37，远场 2 秒为 3 / 8 / 16；仅 Opus 时 1 秒为 1 / 6 / 11。

### 建议的起点

| 用途 | 设置 | 理由 |
| --- | --- | --- |
| 叫名字、个性化记忆 | Accept 0.40，Margin 0.05 | 记忆串到别人身上比认不出更糟 |
| 大人专用操作 | Accept 0.50，整句比对，且认出的是大人 | 大人组里外人通过的比例降到约 1%（儿童组的外人仍有约 10%）；认不出时让大人在 App 里操作 |
| 只回应登记过的人 | 默认关闭；宽松模式可用 0.35–0.40 | 这里只需判断“是不是家人”，不需要 Margin；但小孩子里误拒和放进外人的孩子都多 |
| 最短语音 | 1 s | 1.5 秒以上明显更好 |

`Recognizer` 现在只有一组 `Accept` / `Margin`；按用途分开设置是代码上的改动，本次没有做。阈值随模型走，换模型要重新定，建议按 `Model()` 配置。上线后用真实的玩具录音重定。

## 大人还是孩子

音高（F0）中位数，2 秒语音（实测，简单自相关法）：

| 组 | 10% | 50% | 90% |
| --- | --- | --- | --- |
| 成年男性（中 / 英） | 127 / 98 | 151 / 127 | 178 / 168 |
| 女性（中，14 岁以上 / 英） | 199 / 177 | 239 / 204 | 281 / 246 |
| 儿童 6–8 岁 | 232 | 271 | 320 |
| 儿童 9–12 岁 | 222 | 262 | 320 |
| 儿童 13–16 岁 | 125 | 229 | 281 |

以“高于 240 Hz 算孩子”为例：17% 的大人被当成孩子，24% 的 6–12 岁孩子被当成大人。大人和儿童数据语言也不同，这只说明重叠很大，不能当作分类器的成绩。本次没有测专门的年龄估计模型。

结论：**靠登记成员来判断**，认不出、太短、只比对了半句的一律按孩子。孩子被认成登记的大人的概率：拿冰岛语儿童比对中英文大人模板，在 0.40 时不超过 0.01%（实测），但这是跨语言、无血缘的对比，只是下限；**孩子与自己父母之间的混淆没有数据**，要上线前用真实家庭录音验证。

## 服务形态

| | Go 小程序 + sherpa-onnx | Python 服务 | 放进 `aiiotd` |
| --- | --- | --- | --- |
| 特征计算 | C++ 内置，与本文实测一致 | 用 sherpa-onnx 则一致 | 同 Go 小程序 |
| 产物 | 9.6 MB 程序 + 36–42 MB 动态库 + 28 MB 模型 | 解释器 + numpy（约 26 MB）+ sherpa-onnx（约 43 MB）+ 模型 | `aiiotd` 从此依赖两个动态库和模型文件 |
| 内存 | 启动后约 104 MB，请求后约 146 MB（实测） | 约 160–175 MB（实测进程峰值） | 每个节点多约 100 MB |
| 容器大小（**估计**，没有构建镜像） | 约 110 MB（distroless cc 一类基底） | 约 250 MB | — |
| 问题 | 需要 CGO | 多一套语言和依赖 | 破坏单一二进制；没开声纹也要带着库；与“独立小服务”的决定相反 |

**推荐 Go 小程序**：团队同一种语言，镜像小，特征计算不用自己写。实测本机 HTTP 往返（机器有负载）：1 / 2 / 4 秒语音 15 / 19 / 29 毫秒。

- 用单独的 `go.mod`（放在独立目录），`sherpa-onnx` 不进主模块；平台侧只写一个 HTTP 的 `speaker.Embedder` 驱动。没配地址就关闭声纹。
- 模块是 `github.com/k2-fsa/sherpa-onnx-go/v2`（本次用 v2.0.4）。**用 2.x**：2.0 起不再使用 espeak-ng（GPL-3.0）。
- 平台：模块自带 macOS arm64 / amd64 与 Linux amd64 / arm64 的预编译库。Linux 库最高要求 GLIBC 2.17，不能用 Alpine（musl）。本次只在 macOS arm64 上编译运行过。
- 也可以用 ONNX Runtime 的 Go 封装（`yalue/onnxruntime_go`，MIT）加自写 fbank：体积略小，但特征一旦有偏差，准确率会悄悄下降，不值得。

### HTTP 接口草案

```
POST /v1/embed?rate=16000
Authorization: Bearer <token>
Content-Type: application/octet-stream      # PCM 16 位小端单声道，0.5–30 s

200 {"model":"campplus-zh-en-16k@<模型文件 SHA-256 前 12 位>","dim":192,
     "vector":[...],"duration_ms":2000}      # 向量已归一化
400 参数错误   401 未授权   413 太长   422 太短   503 忙

GET /v1/model   -> {"model":"...","dim":192}
GET /healthz
```

只监听内网；不写盘，日志里不出现音频和向量。比对用的语音超过约 5 秒时由平台截取。手机登记录音的格式转换和 Opus 往返在平台做（已有 `internal/audio`）。

## 许可

| 项 | 情况 |
| --- | --- |
| CAM++ 中英权重 | ModelScope 标 Apache-2.0。**训练数据只写“大规模中英文说话人数据集”，没有列出**，无法核对其许可 |
| CN-Celeb | OpenSLR 标 CC BY-SA 4.0，官网却写“禁止商业使用”。是否在 CAM++ 中英版的训练数据里：不知道 |
| 3D-Speaker 数据集 | CC BY-SA 4.0（推荐的模型未说明是否用到） |
| WeSpeaker | 文档：权重随训练数据的许可，VoxCeleb 模型为 CC BY 4.0。CAM++_LM 的 Hugging Face 页却标 Apache-2.0 |
| VoxCeleb | 发布方：“available to download for research purposes under CC BY 4.0”，视频版权仍归原作者 |
| TitaNet | L：Hugging Face 标 CC BY 4.0，NGC 页写 NeMo 工具包许可。训练数据含 Fisher、Switchboard、SRE（收费授权语料） |
| sherpa-onnx 转换的 ONNX | 发布页写明各模型按各自的许可 |
| 软件 | sherpa-onnx Apache-2.0，ONNX Runtime MIT。预编译库里静态链接的其他组件没有逐一审查 |

上线前要做的：

1. 请法务看 CAM++ 中英版“训练数据未公开”这一点能否接受。不能接受时的后备是 WeSpeaker ResNet34-LM（CC BY 4.0，来源清楚，需署名），代价是噪声和远场下明显更差，且 VoxCeleb 的“research purposes”措辞同样要看。
2. 随镜像分发模型时带上 Apache-2.0 许可文本，并在 `NOTICE` 里记来源。
3. 审查 sherpa-onnx 预编译库的第三方清单，或自己编译一个只含说话人向量的版本。

## 未能核实

- 真实玩具麦克风、手机录音、真实房间噪声下的表现。
- 3–5 岁儿童；中文儿童；真正的兄弟姐妹、父母与子女。
- x86 / Linux arm64 上的耗时；容器实际大小。
- CAM++ 中英版的训练数据；TitaNet-S 的公布错误率（NGC 页写成“TitaNet-L …… 1.08%”，像是笔误）。
- 固件的 Opus 设置读自 `78/xiaozhi-esp32` 主分支，不是仓库里锁定的那个提交。

## 来源（2026-12-27 读取）

- 3D-Speaker：<https://github.com/modelscope/3D-Speaker>
- CAM++ 中英：<https://www.modelscope.cn/models/iic/speech_campplus_sv_zh_en_16k-common_advanced>
- CAM++ 中文：<https://www.modelscope.cn/models/iic/speech_campplus_sv_zh-cn_16k-common>
- ERes2NetV2：<https://www.modelscope.cn/models/iic/speech_eres2netv2_sv_zh-cn_16k-common>
- WeSpeaker 模型与许可：<https://github.com/wenet-e2e/wespeaker/blob/master/docs/pretrained.md>；VoxCeleb 结果：<https://github.com/wenet-e2e/wespeaker/blob/master/examples/voxceleb/v2/README.md>
- WeSpeaker CAM++_LM：<https://huggingface.co/Wespeaker/wespeaker-voxceleb-campplus-LM>
- TitaNet：<https://huggingface.co/nvidia/speakerverification_en_titanet_large>、<https://catalog.ngc.nvidia.com/orgs/nvidia/teams/nemo/models/titanet_small>
- ECAPA：<https://huggingface.co/speechbrain/spkrec-ecapa-voxceleb>
- ReDimNet：<https://github.com/IDRnD/ReDimNet>
- ONNX 文件：<https://github.com/k2-fsa/sherpa-onnx/releases/tag/speaker-recongition-models>
- Go 绑定：<https://github.com/k2-fsa/sherpa-onnx-go>
- 固件编码设置：<https://github.com/78/xiaozhi-esp32/blob/main/main/audio/audio_service.h>
- VoxCeleb：<https://mm.kaist.ac.kr/datasets/voxceleb/>；VoxBlink2：<https://voxblink2.github.io/>
- CN-Celeb：<http://cnceleb.org/>、<https://openslr.org/82/>；3D-Speaker 数据集：<https://3dspeaker.github.io/>
- LibriSpeech：<https://openslr.org/12/>；AISHELL-3：<https://openslr.org/93/>；Samrómur Children：<https://openslr.org/117/>
- ChildMandarin：<https://huggingface.co/datasets/BAAI/ChildMandarin>
