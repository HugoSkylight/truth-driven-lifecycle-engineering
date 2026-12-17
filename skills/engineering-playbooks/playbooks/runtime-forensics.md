# Runtime forensics

**你负责诊断。** 对运行中的进程做观测，不凭源码推理。交付物是带证据的诊断，不是代码修复。已有采集产物时改走 [trace-forensics](trace-forensics.md)。

1. 写清目标表面（进程、版本、构建、主机）与采集命令，让别人能复现这次观测。
2. 在匹配表面采集实时信号。进程空转采 CPU profile，泄漏采 heap snapshot，界面异常采 CDP trace 或截图序列。要真实产物，不要猜测。
3. 把产物收敛到关键证据，如热路径上的函数、从泄漏对象到 GC root 的保留链、没有输入仍在触发的循环。大产物交给子代理解析（[guard-the-context-window](../../engineering-principles/principles/guard-the-context-window.md)），主线程只留结论。
4. 先证明机制再相信它。用注入观测或运行中热修低成本验证假设，验证完撤掉，不留在工作树里。
5. 把发现映射回源码的文件、符号，以及分配或调度所在的行。
6. 没有实测的目标表面记 `NOT_RUN`。
7. 只读取证，不改仓库，不开 MR。吞吐检查点只记一行 `throughput checkpoint n/a, read-only forensics`。
8. 原因明确后交回 [bug-fix](bug-fix.md) 或 [perf-issue](perf-issue.md)。用户没要求就不修。
9. 全程只认运行时证据。多个假设并存时二分排除，修复方向指向根因而不是症状（[fix-root-causes](../../engineering-principles/principles/fix-root-causes.md)）。

**回复内容。** 采集的信号、收敛后的发现、证明机制的方法、源码位置、产物路径。
