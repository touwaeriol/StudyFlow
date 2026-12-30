# StudyFlow 智学流 · 初中错题攻克与北京真题推练工作台

> 专为初二（八年级上册 · 物理 / 数学 / 语文）打造的全闭环错题归因、高频错因智能聚类、北京名校真题定向推练、复验攻克退出机制与 **艾宾浩斯 × FSRS 六级人类记忆巩固平台**，配备完整的伴学与教研数据管理后台。

---

## ✨ 核心产品闭环

1. **📝 结构化错题整理（记为什么错 + 错因标签 + 知识图谱关联）**
   - 支持**从北京初二真题库一键选入**、**练习答错自动回填收录**、**自主手动录入（支持 `$LaTeX$` 公式实时渲染）**。
   - 结构化记录「我的错解 vs 标准答案」、「为什么错（深度反思）」、**8 大认知错因标签**（概念混淆、审题不清、公式定理误用、计算粗心、思维卡壳/缺辅助线、步骤漏解/忘验根、记忆遗忘、答题表达欠规范）及 **64 个初二上细粒度知识点**。
2. **🔥 高频错因自动聚类 & 智能优先练习清单**
   - 按 `学科 × 知识点 × 错因标签` 自动多维聚类，基于错题频次、错因严重度权重、近期错误率、逾期衰减与当前连对进度计算 `PriorityScore (0~100)`，自动生成**优先练习清单**。
3. **🎯 北京初二真题库定向推练 & 温暖正向鼓励回填**
   - 内置纯 Go 编写的 DOCX（含 OOXML `<m:oMath>` 与 OLE2 MathType MTEF 二进制公式转 LaTeX 解析器、试卷插图提取）真题导入器，完整收录 **21 套北京初二真题与专项卷**（海淀、东城、西城、朝阳、十一学校、理工附分等），精选验证 **144 道结构化真题**（物理 52 题、数学 48 题、语文 44 题，含 23 张试卷原图与详尽解析）。
   - 支持按**优先突击簇**、**高频错因专项**、**错题举一反三**、**攻克复验挑战**、**今日记忆保鲜**、**名校套卷演练** 6 种模式智能推题。
   - 练完即时判分（单选/多选/填空自动判分 + 简答采分点对标自评），**自动回填错题状态与知识点掌握度**，并弹出**正向鼓励反馈卡片 + 30 秒核心公式/避坑口诀巩固微卡**。
4. **🧠 复验攻克退出机制 & L0–L5 人类六级记忆巩固引擎**
   - **复验攻克退出**：连续答对达标或通过复验挑战后，正式标记为**已攻克 (`conquered`)**，自动**退出优先练习清单**（保持优先清单聚焦不臃肿），无缝转入长效记忆巩固日程。
   - **L0–L5 人类六级记忆等级（艾宾浩斯遗忘曲线 × 主动提取效应）**：
     | 等级 | 阶段名称 | 清单状态 | 默认巩固间隔 | 认知科学目标 |
     | :--- | :--- | :--- | :--- | :--- |
     | **L0** | 易错警示期 | 在优先清单 | 立即 / 当天 (+12h) | 阻断错误编码固化 |
     | **L1** | 初步唤醒期 | 在优先清单 | **+1 天** | 跨越 24h 艾宾浩斯 66% 陡降断崖 |
     | **L2** | 复验达标期 | **退出优先清单** | **+3 天** | 首次攻克达标，转入间隔提取期 |
     | **L3** | 中期稳固期 | 记忆巩固中 | **+7 天** | 海马体短期痕迹向大脑新皮层迁移 |
     | **L4** | 深层内化期 | 稳固掌握 | **+15 天** | 强化跨情境变式检索通路 |
     | **L5** | 殿堂大师期 | 殿堂级掌握 🏆 | **+30 天** | 形成考场条件反射级提取能力 |
   - **防遗忘回潮保护（Relapse Guard）**：已攻克（L2–L5）知识点在后续巩固抽查中若答错，自动回退至 `L1` 并**重新进入优先练习清单**，严防考前假性掌握。
   - **AI 记忆规划顾问**：结合不同错因的认知特性（如「记忆遗忘」前 3 天高频加密、「概念混淆」强制变式题辨析、「计算粗心」拉长间隔限时验算）与个人留存率给出专属规划（支持配置 OpenAI/DeepSeek/通义千问等兼容大模型接口，未配置密钥时自动使用内置认知科学启发式引擎）。
5. **📊 伴学与教研管理后台 (`/admin`)**
   - **数据总览驾驶舱**：全站核心学习指标、近 14 天练习量与正确率双轴趋势、全站高频错因玫瑰图、三科薄弱度对比、L0–L5 记忆漏斗、学生活跃排行榜、PostgreSQL / Valkey / Casbin 实时健康监控。
   - **用户管理与 360° 学情透视**：查看每位学生的学科雷达、当前优先清单、近期错题与练习轨迹，支持**一键向学生工作台发送伴学鼓励寄语**。
   - **真题库与试卷中心**：21 套真题卷与 144 道真题全量 CRUD、LaTeX 实时预览、**一键扫描同步本地题库目录**。
   - **知识图谱与错因体系管理** + **AI / 记忆曲线参数调优 / Casbin RBAC 权限策略审计**。
6. **🤖 自建双协议（OpenAI + Anthropic）ReAct AI Agent 与 10 大领域工具箱**
   - **纯 Go 原生自研多步 Tool-Calling Agent 循环**（`backend/internal/agent`），同时支持：
     - **OpenAI 协议 (`/v1/chat/completions`)**：支持 OpenAI GPT-4o/4.1、DeepSeek-V3/R1、通义千问 Qwen、OpenRouter、New-API 等 `tools` + `tool_calls` 多轮推理。
     - **Anthropic 原生协议 (`/v1/messages`)**：支持官方 Claude Sonnet 4.5 / 3.7 / Opus 4 及各类 Claude 代理网关（支持 `x-api-key` 与 `Bearer` 双鉴权模式），完整实现 `input_schema` + `tool_use` / `tool_result` 多轮推理。
     - **零配置内置认知规划器**：未填写外部 API Key 时自动通过真实 `ToolRegistry` 调度领域工具输出完整工具调用轨迹与诊断报告；配置密钥后可在后台一键测试 **连通性与 Tool-Calling 协议握手**。
   - **10 大注册领域工具（8 个学生与通用工具 + 2 个教研管理专属工具）**：
     `get_student_learning_profile`、`query_error_cause_clusters`、`list_student_mistakes`、`inspect_mistake_deep_context`、`search_beijing_exam_questions`、`inspect_memory_consolidation_curve`、`enrich_mistake_diagnosis_note`（写入 AI 错因批注）、`create_agent_practice_mission`（**自动组装北京真题靶向训练包并生成一键开练卡片**）、`get_cohort_teaching_overview`（全站教研诊断）、`send_companion_encouragement`（自动撰写并推送伴学寄语）。
   - **全场景 SSE 流式透明交互**：配备专属 `/ai-coach` **AI 伴学诊断工作台**、错题本与训练场 **单题 AI 深度拆解抽屉**、管理端 **AI 教研督学与学情周报抽屉**，实时展示每一步工具调用耗时、入参、摘要及 Markdown+KaTeX 分析报告。

---

## 🛠️ 技术栈

- **后端**：Go 1.26+ · **Gin** · **GORM** · **PostgreSQL**（生产主驱动，支持本地零配置自动回退纯 Go SQLite）· **Valkey**（官方 `valkey-go` 客户端，支持本地零配置自动启动进程内嵌入式 RESP 服务）· **Casbin v2**（`gorm-adapter/v3` RBAC 权限控制）· JWT
- **前端**：**Vue 3** · TypeScript · Vite · Pinia · Vue Router · **Element Plus** · **ECharts 5** · **KaTeX**
- **工程化**：Docker Compose（`postgres:17-alpine` + `valkey:8-alpine` + `backend` + `frontend` Nginx）+ PostgreSQL 初始化 SQL + 纯 Go 真题解析导入器 (`tools/importer`)

---

## 🚀 快速启动

### 方式一：Windows 本地零配置一键启动（推荐本地直接体验）

后端内置 `DB_DRIVER=auto` 与 `VALKEY_MODE=auto`：若本机已启动 PostgreSQL (`:5432`) 与 Valkey (`:6379`) 则自动直连；若本机未安装数据库服务，将自动启用纯 Go 持久化存储与嵌入式 RESP 协议 Valkey 服务，开箱即用。

双击运行根目录下的 **`start.bat`**，或分别在两个终端执行：

```powershell
# 终端 1：启动 Go 后端 (:8080，首次启动自动导入 21 套试卷、144 道真题与演示学情数据)
cd backend
go run ./cmd/server

# 终端 2：启动 Vue 3 前端 (:5173)
cd frontend
npm.cmd run dev
```

访问地址：**http://localhost:5173**（此外前端已完成生产构建时，直接访问 `http://localhost:8080` 亦可单进程体验完整界面）。

### 方式二：Docker Compose 生产级全栈部署（PostgreSQL 17 + Valkey 8）

```bash
cp .env.example .env
docker compose up --build -d
```

- 学生端与管理端入口：`http://localhost:5173`
- 后端 API 健康检查：`http://localhost:8080/healthz`

---

## 🔑 预置体验账号

| 角色 | 用户名 | 密码 | 说明 |
| :--- | :--- | :--- | :--- |
| **学生端（弟弟主账号）** | `xiaohang` | `student123` | 预置 12 道真实错题（7 道待攻克 + 5 道已攻克含今日待巩固项）、14 天练习曲线与姐姐寄语 |
| **学生端（同伴账号）** | `student` | `student123` | 林宇轩 · 初二(上) 对比学情账号 |
| **管理员 / 伴学后台** | `admin` | `admin123` | 拥有 `/admin/*` 全量数据看板、360° 学情透视、寄语发送、题库管理与 Casbin 权限配置 |

---

## 📂 目录结构

```text
StudyFlow/
├── backend/                  # Go + Gin + GORM + Valkey + Casbin 后端服务
│   ├── cmd/server/           # 服务启动入口
│   ├── data/seed/            # 21套真题卷、144道真题、64个知识点、8类错因 JSON 种子
│   ├── uploads/exam_media/   # 从 DOCX 真题卷自动提取的物理/数学几何与实验原图
│   └── internal/             # config / model / infra / middleware / service / handler / router / seed
├── frontend/                 # Vue 3 + TS + Element Plus + ECharts + KaTeX 前端工程
│   └── src/
│       ├── views/student/    # 学生端 6 大核心模块（工作台/错题本/错因聚类/推题训练场/AI记忆中心/真题馆）
│       └── views/admin/      # 管理后台 5 大核心模块（驾驶舱/用户360°学情/题库管理/知识图谱/AI与Casbin）
├── tools/importer/           # 纯 Go 真题解析器（支持 OOXML oMath + MathType MTEF 公式转 LaTeX）
├── migrations/               # PostgreSQL 建表与索引迁移脚本
├── docs/ARCHITECTURE.md      # 架构设计与 API 契约文档
├── docker-compose.yml        # Postgres 17 + Valkey 8 + Backend + Frontend 容器编排
└── start.bat                 # Windows 一键启动脚本
```
