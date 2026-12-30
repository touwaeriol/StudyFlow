export interface SubjectVisualMeta {
  label: string
  color: string
  bg: string
  border: string
  gradient: string
  emoji: string
}

export const SUBJECT_META: Record<string, SubjectVisualMeta> = {
  物理: {
    label: '物理',
    color: '#4F46E5',
    bg: '#EEF2FF',
    border: '#C7D2FE',
    gradient: 'linear-gradient(135deg, #4F46E5 0%, #6366F1 100%)',
    emoji: '⚡',
  },
  数学: {
    label: '数学',
    color: '#0284C7',
    bg: '#E0F2FE',
    border: '#BAE6FD',
    gradient: 'linear-gradient(135deg, #0284C7 0%, #0EA5E9 100%)',
    emoji: '📐',
  },
  语文: {
    label: '语文',
    color: '#D97706',
    bg: '#FEF3C7',
    border: '#FDE68A',
    gradient: 'linear-gradient(135deg, #D97706 0%, #F59E0B 100%)',
    emoji: '📜',
  },
}

export function getSubjectMeta(subject?: string): SubjectVisualMeta {
  if (subject && SUBJECT_META[subject]) {
    return SUBJECT_META[subject]
  }
  return {
    label: subject || '综合',
    color: '#475569',
    bg: '#F1F5F9',
    border: '#CBD5E1',
    gradient: 'linear-gradient(135deg, #475569 0%, #64748B 100%)',
    emoji: '📘',
  }
}

export interface MemoryLevelVisualMeta {
  level: number
  code: string
  title: string
  short: string
  color: string
  bg: string
  border: string
  interval: string
  inPriorityQueue: boolean
  stage: string
  description: string
}

export const MEMORY_LEVEL_META: Record<number, MemoryLevelVisualMeta> = {
  0: {
    level: 0,
    code: 'L0',
    title: '易错警示期',
    short: 'L0 易错警示',
    color: '#EF4444',
    bg: '#FEF2F2',
    border: '#FECACA',
    interval: '立即 / 当天重练',
    inPriorityQueue: true,
    stage: '优先清单内 · 待首次突破',
    description: '刚暴露的薄弱点或复验未过，停留在优先练习清单顶部，建议当天拆解错因并定向推练。',
  },
  1: {
    level: 1,
    code: 'L1',
    title: '初步唤醒期',
    short: 'L1 初步唤醒',
    color: '#F97316',
    bg: '#FFF7ED',
    border: '#FED7AA',
    interval: '+1天 复验挑战',
    inPriorityQueue: true,
    stage: '优先清单内 · 差一步攻克',
    description: '首次答对唤醒工作记忆，仍在优先清单观察中；再完成变式连对复验即可正式攻克退出清单！',
  },
  2: {
    level: 2,
    code: 'L2',
    title: '复验达标期',
    short: 'L2 复验达标',
    color: '#CA8A04',
    bg: '#FEFCE8',
    border: '#FEF08A',
    interval: '+3天 首次巩固',
    inPriorityQueue: false,
    stage: '已退出优先清单 · 转入巩固',
    description: '恭喜通过复验正式攻克！已移出优先清单，将在第3天进行首次抗遗忘检索，跨越24h遗忘陡降区。',
  },
  3: {
    level: 3,
    code: 'L3',
    title: '中期稳固期',
    short: 'L3 中期稳固',
    color: '#0284C7',
    bg: '#F0F9FF',
    border: '#BAE6FD',
    interval: '+7天 中期巩固',
    inPriorityQueue: false,
    stage: '记忆巩固中 · 变式抗干扰',
    description: '海马体向大脑新皮层突触固结关键期，能够从容识别同类北京真题的设问变式与陷阱。',
  },
  4: {
    level: 4,
    code: 'L4',
    title: '深层内化期',
    short: 'L4 深层内化',
    color: '#059669',
    bg: '#ECFDF5',
    border: '#A7F3D0',
    interval: '+15天 深层巩固',
    inPriorityQueue: false,
    stage: '长效记忆形成 · 稳定提取',
    description: '解题逻辑已形成稳固长效记忆回路，期中/期末大考高压环境下提取留存率超过 92%。',
  },
  5: {
    level: 5,
    code: 'L5',
    title: '殿堂大师期',
    short: 'L5 殿堂大师',
    color: '#7C3AED',
    bg: '#F5F3FF',
    border: '#DDD6FE',
    interval: '+30天 考前巡检',
    inPriorityQueue: false,
    stage: '考场条件反射 · 满分底气',
    description: '读题瞬间即可触发条件反射级解题直觉与避坑本能，成为考场稳拿满分的压舱石！',
  },
}

export function getMemoryLevelMeta(level = 0): MemoryLevelVisualMeta {
  const clamped = Math.max(0, Math.min(5, Math.round(level || 0)))
  return MEMORY_LEVEL_META[clamped]
}

export const QUESTION_TYPE_LABELS: Record<string, string> = {
  single_choice: '单选题',
  multi_choice: '多选题',
  fill_blank: '填空题',
  short_answer: '综合解答题',
}

export function getQuestionTypeLabel(qType?: string): string {
  if (!qType) return '真题'
  return QUESTION_TYPE_LABELS[qType] || qType
}

export const PRACTICE_MODE_LABELS: Record<string, string> = {
  priority_cluster: '优先清单靶向突击',
  error_tag: '高频错因专项排雷',
  mistake_similar: '错题同类变式推练',
  reverify: '复验达标攻克挑战',
  memory_review: '艾宾浩斯记忆保鲜',
  paper_drill: '北京名校真题演练',
  agent_mission: 'AI Agent 定制靶向真题包',
}

export const AGENT_SCENE_LABELS: Record<string, { label: string; color: string; bg: string }> = {
  profile_audit: { label: '学情深度体检', color: '#4F46E5', bg: '#EEF2FF' },
  custom_mission: { label: 'AI 定制组卷', color: '#059669', bg: '#ECFDF5' },
  memory_plan: { label: '记忆曲线排期', color: '#0284C7', bg: '#E0F2FE' },
  mistake_diagnosis: { label: '单题深度拆解', color: '#DC2626', bg: '#FEF2F2' },
  coach_chat: { label: '苏格拉底答疑', color: '#D97706', bg: '#FEF3C7' },
}

export function getAgentSceneMeta(scene?: string) {
  if (scene && AGENT_SCENE_LABELS[scene]) {
    return AGENT_SCENE_LABELS[scene]
  }
  return { label: 'AI 伴学诊断', color: '#4F46E5', bg: '#EEF2FF' }
}

export function getProviderLabel(provider?: string): string {
  if (provider === 'anthropic') return 'Anthropic Claude'
  if (provider === 'openai') return 'OpenAI 引擎'
  return '内置认知规划引擎'
}

export function getPracticeModeLabel(mode?: string): string {
  if (!mode) return '定向推练'
  return PRACTICE_MODE_LABELS[mode] || mode
}

const OPTION_LETTERS = ['A', 'B', 'C', 'D', 'E', 'F']

export function extractOptionKey(optionText: string, index: number): string {
  const trimmed = (optionText || '').trim()
  const match = trimmed.match(/^([A-Fa-f])\s*[.、:：)）]/)
  if (match) {
    return match[1].toUpperCase()
  }
  return OPTION_LETTERS[index] || String.fromCharCode(65 + index)
}

export function stripOptionPrefix(optionText: string): string {
  const trimmed = (optionText || '').trim()
  return trimmed.replace(/^[A-Fa-f]\s*[.、:：)）]\s*/, '')
}

export function formatDateShort(iso?: string | null): string {
  if (!iso) return '暂无记录'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const month = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const hours = String(d.getHours()).padStart(2, '0')
  const mins = String(d.getMinutes()).padStart(2, '0')
  return `${month}-${day} ${hours}:${mins}`
}

export function formatReviewCountdown(iso?: string | null): { text: string; isDue: boolean } {
  if (!iso) return { text: '待排期', isDue: false }
  const target = new Date(iso).getTime()
  if (Number.isNaN(target)) return { text: iso, isDue: false }
  const diffMs = target - Date.now()
  if (diffMs <= 0) {
    const overdueHours = Math.max(1, Math.round(Math.abs(diffMs) / 3600000))
    if (overdueHours < 24) {
      return { text: `已到期 (${overdueHours}h)`, isDue: true }
    }
    return { text: `已到期 (${Math.round(overdueHours / 24)}天)`, isDue: true }
  }
  const hours = Math.round(diffMs / 3600000)
  if (hours < 24) {
    return { text: `${Math.max(1, hours)}小时后巩固`, isDue: false }
  }
  const days = Math.ceil(diffMs / 86400000)
  return { text: `${days}天后巩固`, isDue: false }
}

export function formatDurationSec(sec: number): string {
  const total = Math.max(0, Math.floor(sec || 0))
  const m = String(Math.floor(total / 60)).padStart(2, '0')
  const s = String(total % 60).padStart(2, '0')
  return `${m}:${s}`
}
