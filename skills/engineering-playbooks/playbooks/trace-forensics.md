# Trace forensics

**你负责从已有产物得出诊断。** 产物是固定数据集，只读，不重跑。实时观测走 [runtime-forensics](runtime-forensics.md)。

1. 记录产物来源（采集时间、版本、主机、命令）。来源不明的产物先标出，不当作当前版本的证据。
2. 识别格式（`cpuprofile`、trace `.json.gz`、spindump、heap snapshot、日志包），用对应工具加载。大产物交给子代理解析（[guard-the-context-window](../../engineering-principles/principles/guard-the-context-window.md)），主线程只留结论。
3. 先把原始产物转成可查询形态，例如每个采样、帧或节点一行导入 sqlite，再开始读。
4. 收敛到原因。查占时最多的帧并沿调用树走到热路径。泄漏沿保留链走到 GC root。spindump 找卡在 CPU 上或阻塞的线程及等待原因。
5. 用产物自带符号把热帧映射到文件、符号与行。没有源码映射的帧还不是诊断，要么解析符号，要么明说产物不含符号。
6. 有成对采集时对比前后产物确认结论。没有时把结论标为产物支持的最强假设，而不是已确认原因。
7. 产物含凭据或个人数据时，不复制进仓库、Issue 或 MR 评论。
8. 交回带出处的诊断，用户没要求就不修。原因明确后交给 [bug-fix](bug-fix.md) 或 [perf-issue](perf-issue.md)。吞吐检查点只记一行 `throughput checkpoint n/a, read-only forensics`。
9. 结论里区分产物直接显示的事实与你的推断，推断标 `[INFERENCE]`。

**回复内容。** 产物与格式、收敛后的发现、源码位置、产物路径、是否有成对采集确认。
