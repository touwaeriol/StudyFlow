<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowDown, ArrowRight, CircleCheck, Warning, Loading } from '@element-plus/icons-vue'
import type { AgentToolCallStepDTO } from '@/types/api'
import { getProviderLabel } from './uiHelpers'

export interface TraceStepView extends AgentToolCallStepDTO {
  running?: boolean
}

const props = withDefaults(
  defineProps<{
    steps: TraceStepView[]
    defaultCollapsed?: boolean
    provider?: string
    model?: string
  }>(),
  {
    defaultCollapsed: false,
    provider: '',
    model: '',
  }
)

const collapsed = ref(props.defaultCollapsed)
const expandedStepIds = ref<Record<string, boolean>>({})

const hasRunningStep = computed(() =>
  props.steps.some((s) => s.running || (!s.summary && s.duration_ms === 0 && !s.is_error))
)

const totalDurationMs = computed(() =>
  props.steps.reduce((acc, cur) => acc + (cur.duration_ms || 0), 0)
)

function isStepRunning(step: TraceStepView): boolean {
  return Boolean(step.running || (!step.summary && step.duration_ms === 0 && !step.is_error))
}

function toggleStepDetail(callId: string) {
  expandedStepIds.value[callId] = !expandedStepIds.value[callId]
}

function formatJsonBlock(val: unknown): string {
  if (val === undefined || val === null) return '{}'
  if (typeof val === 'string') {
    const trimmed = val.trim()
    if (!trimmed) return '（无返回预览）'
    try {
      return JSON.stringify(JSON.parse(trimmed), null, 2)
    } catch {
      return trimmed
    }
  }
  try {
    return JSON.stringify(val, null, 2)
  } catch {
    return String(val)
  }
}
</script>

<template>
  <div v-if="steps.length > 0" class="agent-trace">
    <!-- Header Bar -->
    <div class="trace-header" @click="collapsed = !collapsed">
      <div class="trace-header__left">
        <span v-if="hasRunningStep" class="pulse-dot" />
        <el-icon v-else class="done-icon" color="#10B981"><CircleCheck /></el-icon>

        <span class="trace-title">
          {{
            hasRunningStep
              ? `🛠️ Agent 正在自主调用领域工具链 (${steps.length} 步)...`
              : `🛠️ 已完成 ${steps.length} 步领域工具自主调用`
          }}
        </span>

        <span v-if="!hasRunningStep && totalDurationMs >= 0" class="trace-total-ms">
          耗时 {{ totalDurationMs }} ms
        </span>

        <span v-if="provider" class="trace-engine-chip">
          {{ getProviderLabel(provider) }}{{ model ? ` · ${model}` : '' }}
        </span>
      </div>

      <div class="trace-header__right">
        <span class="toggle-lbl">{{ collapsed ? '展开轨迹' : '收起轨迹' }}</span>
        <el-icon>
          <ArrowRight v-if="collapsed" />
          <ArrowDown v-else />
        </el-icon>
      </div>
    </div>

    <!-- Multi-Step Trajectory List -->
    <div v-show="!collapsed" class="trace-steps">
      <div
        v-for="step in steps"
        :key="step.call_id || step.step"
        class="trace-step"
        :class="{
          'trace-step--running': isStepRunning(step),
          'trace-step--error': step.is_error,
        }"
      >
        <div class="trace-step__row" @click="toggleStepDetail(step.call_id || String(step.step))">
          <span class="step-num">#{{ step.step }}</span>

          <el-icon v-if="isStepRunning(step)" class="spin-icon" color="#4F46E5">
            <Loading />
          </el-icon>
          <el-icon v-else-if="step.is_error" color="#EF4444">
            <Warning />
          </el-icon>
          <el-icon v-else color="#10B981">
            <CircleCheck />
          </el-icon>

          <span class="step-display-name">{{ step.display_name || step.tool_name }}</span>
          <code class="step-fn-code">{{ step.tool_name }}</code>

          <span class="step-summary">
            {{
              isStepRunning(step)
                ? '正在检索学情数据库与执行推理...'
                : step.summary || '执行完成'
            }}
          </span>

          <div class="step-right">
            <span v-if="!isStepRunning(step)" class="step-ms-pill">
              {{ step.duration_ms }} ms
            </span>
            <span class="inspect-btn">
              {{ expandedStepIds[step.call_id || String(step.step)] ? '收起JSON' : '参数/结果' }}
            </span>
          </div>
        </div>

        <!-- Expandable JSON Arguments & Result Preview -->
        <div
          v-if="expandedStepIds[step.call_id || String(step.step)]"
          class="trace-step__inspector"
        >
          <div class="inspector-col">
            <div class="inspector-label">📥 调用参数 (arguments)</div>
            <pre class="inspector-pre">{{ formatJsonBlock(step.arguments) }}</pre>
          </div>
          <div v-if="step.result_preview || step.summary" class="inspector-col">
            <div class="inspector-label">📤 工具返回预览 (result_preview)</div>
            <pre class="inspector-pre">{{
              formatJsonBlock(step.result_preview || step.summary)
            }}</pre>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.agent-trace {
  border-radius: 13px;
  background: #f8fafc;
  border: 1px solid #cbd5e1;
  overflow: hidden;
  margin-bottom: 12px;
}

.trace-header {
  padding: 9px 14px;
  background: linear-gradient(90deg, #f1f5f9 0%, #eef2ff 100%);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  cursor: pointer;
  user-select: none;
}

.trace-header__left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.pulse-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: #4f46e5;
  box-shadow: 0 0 0 0 rgba(79, 70, 229, 0.6);
  animation: sf-pulse 1.4s infinite;
}

@keyframes sf-pulse {
  0% {
    box-shadow: 0 0 0 0 rgba(79, 70, 229, 0.65);
  }
  70% {
    box-shadow: 0 0 0 7px rgba(79, 70, 229, 0);
  }
  100% {
    box-shadow: 0 0 0 0 rgba(79, 70, 229, 0);
  }
}

.done-icon {
  font-size: 15px;
}

.trace-title {
  font-size: 12.5px;
  font-weight: 800;
  color: #1e293b;
}

.trace-total-ms {
  font-size: 11.5px;
  font-weight: 700;
  color: #059669;
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
  padding: 1px 7px;
  border-radius: 999px;
}

.trace-engine-chip {
  font-size: 11px;
  font-weight: 600;
  color: #4338ca;
  background: #ffffff;
  border: 1px solid #c7d2fe;
  padding: 1px 8px;
  border-radius: 999px;
}

.trace-header__right {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  font-weight: 700;
  color: #4f46e5;
}

.trace-steps {
  padding: 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-top: 1px solid #e2e8f0;
}

.trace-step {
  border-radius: 9px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  transition: border-color 0.16s ease;
}

.trace-step--running {
  border-color: #818cf8;
  background: #f5f7ff;
}

.trace-step--error {
  border-color: #fca5a5;
  background: #fef2f2;
}

.trace-step__row {
  padding: 7px 11px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  cursor: pointer;
  font-size: 12.5px;
}

.step-num {
  font-size: 11px;
  font-weight: 800;
  color: #475569;
  background: #f1f5f9;
  padding: 1px 6px;
  border-radius: 5px;
}

.spin-icon {
  animation: sf-spin 1.1s linear infinite;
}

@keyframes sf-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.step-display-name {
  font-weight: 750;
  color: #0f172a;
}

.step-fn-code {
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 11px;
  color: #4f46e5;
  background: #eef2ff;
  padding: 1px 6px;
  border-radius: 5px;
}

.step-summary {
  flex: 1;
  min-width: 140px;
  color: #64748b;
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.step-right {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-left: auto;
}

.step-ms-pill {
  font-size: 11px;
  font-weight: 700;
  color: #047857;
  background: #ecfdf5;
  padding: 1px 6px;
  border-radius: 999px;
}

.inspect-btn {
  font-size: 11px;
  font-weight: 700;
  color: #6366f1;
}

.trace-step__inspector {
  padding: 8px 11px 10px;
  border-top: 1px dashed #e2e8f0;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 8px;
  background: #f8fafc;
}

.inspector-label {
  font-size: 11px;
  font-weight: 700;
  color: #475569;
  margin-bottom: 4px;
}

.inspector-pre {
  margin: 0;
  padding: 8px 10px;
  border-radius: 7px;
  background: #0f172a;
  color: #e2e8f0;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 11.5px;
  line-height: 1.45;
  max-height: 170px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
