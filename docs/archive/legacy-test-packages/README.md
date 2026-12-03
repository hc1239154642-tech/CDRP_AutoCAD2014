# 历史 Windows 测试包归档清单

本轮从当前 R3 集成工作树移除了 8 个过期中间构建包，共 **41,746,886 bytes（39.81 MiB）**。这些包属于 v0.1.5/M04/M06 迭代测试，不是当前 R3 候选。为避免误下载，只在当前树保留三个较新的功能测试包。

| 已清理文件 | 字节数 | Git Blob SHA-1 |
| --- | ---: | --- |
| `CDRP_AutoCAD2014_M04_COMPACT_TEST.zip` | 5,533,661 | `a694531fcd1125ac7e836e5b4b595717daaddb43` |
| `CDRP_AutoCAD2014_M04_COPY_NAME_TEST.zip` | 5,531,767 | `e09fa521cfb217d1c2928376271a1a39ea9ba0d6` |
| `CDRP_AutoCAD2014_M04_ONE_SCAN_SETUP_TEST.exe` | 4,183,567 | `e1a6607e5a26fc6df745793ee789ef7b91c2f55f` |
| `CDRP_AutoCAD2014_M06_MODEL_SETUP_TEST.exe` | 4,329,647 | `5bffec35c37e78f48aeddd5fc7e8a77125c559d3` |
| `CDRP_AutoCAD2014_v0.1.5_M04_COMMAND_FIX_TEST.zip` | 5,529,844 | `dc1824bf9cc470130ce402c618e473100a2cea15` |
| `CDRP_AutoCAD2014_v0.1.5_M04_FUSION_TEST.zip` | 5,529,565 | `626ef29523d782279df359be1cb794bf95ead8f6` |
| `CDRP_AutoCAD2014_v0.1.5_M04_RETEST.zip` | 5,529,650 | `41a72882a53db607fee50d72b724c1c9d7b095e0` |
| `CDRP_AutoCAD2014_v0.1.5_M04_TEST.zip` | 5,579,185 | `8fb56ec3c21fa28acaac364c586c25100c220c2b` |

## 当前树中保留的历史功能包

- `CDRP_AutoCAD2014_M04_FRAME_SIZE_PORTABLE_TEST.zip`（6,250,794 bytes）
- `CDRP_AutoCAD2014_M06_MODEL_PORTABLE_TEST.zip`（6,244,991 bytes）
- `CDRP_AutoCAD2014_M06_PLOT_FUSION_TEST.zip`（5,993,444 bytes）

以上三个也只是历史功能测试包，不能作为当前 R3 实机测试候选或验收通过证据。

## 恢复已清理文件

本次没有重写 Git 历史；上述 blob 仍可从已有 Git 对象中恢复。例如：

```powershell
git cat-file blob a694531fcd1125ac7e836e5b4b595717daaddb43 > releases/CDRP_AutoCAD2014_M04_COMPACT_TEST.zip
```

其余文件使用表中对应 Blob SHA 和文件名恢复。清理当前树不会删除历史提交中的对象，也不会等同于 Git 历史瘦身。
