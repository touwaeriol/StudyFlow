<script setup lang="ts">
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import * as echarts from 'echarts'
import type { ECharts, EChartsCoreOption } from 'echarts'

const props = withDefaults(
  defineProps<{
    option: EChartsCoreOption
    height?: string
    loading?: boolean
    empty?: boolean
    emptyText?: string
  }>(),
  {
    height: '300px',
    loading: false,
    empty: false,
    emptyText: '暂无可视化统计数据',
  }
)

const containerRef = ref<HTMLDivElement | null>(null)
let chartInstance: ECharts | null = null
let resizeObserver: ResizeObserver | null = null

function initOrUpdateChart() {
  if (props.empty) {
    if (chartInstance) {
      chartInstance.dispose()
      chartInstance = null
    }
    return
  }
  const el = containerRef.value
  if (!el) return
  if (!chartInstance) {
    chartInstance = echarts.init(el)
  }
  chartInstance.setOption(props.option, { notMerge: true })
  if (props.loading) {
    chartInstance.showLoading({
      text: '加载图表中...',
      color: '#4f46e5',
      textColor: '#475569',
      maskColor: 'rgba(255, 255, 255, 0.72)',
    })
  } else {
    chartInstance.hideLoading()
  }
}

function handleResize() {
  if (chartInstance) {
    chartInstance.resize()
  }
}

watch(
  () => [props.option, props.empty, props.loading],
  async () => {
    await nextTick()
    initOrUpdateChart()
  },
  { deep: true }
)

onMounted(async () => {
  await nextTick()
  initOrUpdateChart()
  window.addEventListener('resize', handleResize)
  if (typeof ResizeObserver !== 'undefined' && containerRef.value) {
    resizeObserver = new ResizeObserver(() => {
      handleResize()
    })
    resizeObserver.observe(containerRef.value)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  if (chartInstance) {
    chartInstance.dispose()
    chartInstance = null
  }
})
</script>

<template>
  <div class="echart-panel-wrap" :style="{ height }">
    <div v-if="empty && !loading" class="echart-empty">
      <div class="echart-empty-icon">📊</div>
      <div class="echart-empty-text">{{ emptyText }}</div>
    </div>
    <div v-show="!empty || loading" ref="containerRef" class="echart-canvas" />
  </div>
</template>

<style scoped>
.echart-panel-wrap {
  position: relative;
  width: 100%;
}

.echart-canvas {
  width: 100%;
  height: 100%;
}

.echart-empty {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  background: linear-gradient(180deg, #f8fafc 0%, #f1f5f9 100%);
  border-radius: 12px;
  border: 1px dashed #cbd5e1;
  color: #64748b;
}

.echart-empty-icon {
  font-size: 26px;
  opacity: 0.75;
}

.echart-empty-text {
  font-size: 13px;
}
</style>
