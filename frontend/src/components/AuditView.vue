<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import {
  ExportSessionAudit,
  ListAuditSessions,
  ListSessionCommands,
  SaveExportToFile,
} from '../../wailsjs/go/main/App';
import { audit } from '../../wailsjs/go/models';
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
}>();

const sessions = ref<audit.Session[]>([]);
const selectedSessionId = ref('');
const commands = ref<audit.CommandLog[]>([]);
const keyword = ref('');
const expandedIds = ref<Set<string>>(new Set());

const filteredCommands = computed(() => {
  const kw = keyword.value.trim().toLowerCase();
  if (!kw) return commands.value;
  return commands.value.filter(
    (c) =>
      c.command.toLowerCase().includes(kw) ||
      c.reason.toLowerCase().includes(kw) ||
      c.stdout.toLowerCase().includes(kw) ||
      c.stderr.toLowerCase().includes(kw)
  );
});

async function loadSessions() {
  try {
    sessions.value = (await ListAuditSessions(100)) || [];
    if (sessions.value.length > 0 && !selectedSessionId.value) {
      await selectSession(sessions.value[0].id);
    }
  } catch (err: any) {
    emit('notify', `加载审计记录失败: ${err?.message || err}`, 'err');
  }
}

async function selectSession(id: string) {
  selectedSessionId.value = id;
  try {
    commands.value = (await ListSessionCommands(id)) || [];
  } catch (err: any) {
    emit('notify', `加载命令明细失败: ${err?.message || err}`, 'err');
  }
}

function toggleExpand(id: string) {
  const next = new Set(expandedIds.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  expandedIds.value = next;
}

async function handleExport(format: 'markdown' | 'json') {
  if (!selectedSessionId.value) return;
  try {
    const content = await ExportSessionAudit(selectedSessionId.value, format);
    const ext = format === 'json' ? 'json' : 'md';
    const saved = await SaveExportToFile(`audit-${selectedSessionId.value}.${ext}`, content);
    if (saved) {
      emit('notify', `审计报告已导出至: ${saved}`, 'ok');
    }
  } catch (err: any) {
    emit('notify', `导出失败: ${err?.message || err}`, 'err');
  }
}

function statusBadge(status: string) {
  switch (status) {
    case 'active':
      return { text: '在线', cls: 'badge-green' };
    case 'killed':
      return { text: '已急停', cls: 'badge-red' };
    case 'expired':
      return { text: '已过期', cls: 'badge-yellow' };
    default:
      return { text: '已关闭', cls: 'badge-gray' };
  }
}

function decisionBadge(decision: string) {
  switch (decision) {
    case 'auto_allowed':
      return { text: '自动放行', cls: 'badge-green' };
    case 'approved':
      return { text: '人工同意', cls: 'badge-blue' };
    case 'modified_approved':
      return { text: '改后执行', cls: 'badge-yellow' };
    case 'blocked':
      return { text: '红名单拦截', cls: 'badge-red' };
    case 'rejected':
      return { text: '人工拒绝', cls: 'badge-red' };
    case 'timeout':
      return { text: '审批超时', cls: 'badge-gray' };
    default:
      return { text: decision, cls: 'badge-gray' };
  }
}

function fmtDate(v: any) {
  if (!v) return '-';
  return new Date(v).toLocaleString();
}

onMounted(() => {
  loadSessions();
  EventsOn('session:updated', () => loadSessions());
});

onUnmounted(() => {
  EventsOff('session:updated');
});
</script>

<template>
  <div class="audit-page">
    <div class="page-head">
      <div>
        <h2>会话审计与回放</h2>
        <p class="subtitle">完整记录每次 AI 会话执行的所有命令、AI 理由、风控判定及服务器返回结果，支持导出报告。</p>
      </div>
      <div style="display: flex; gap: 8px">
        <button class="btn" @click="loadSessions">刷新</button>
        <button class="btn" :disabled="!selectedSessionId" @click="handleExport('markdown')">导出 Markdown</button>
        <button class="btn" :disabled="!selectedSessionId" @click="handleExport('json')">导出 JSON</button>
      </div>
    </div>

    <div v-if="sessions.length === 0" class="empty-state">
      暂无历史会话记录。
    </div>

    <div v-else class="split-layout">
      <div class="session-list">
        <div
          v-for="s in sessions"
          :key="s.id"
          class="card session-item"
          :class="{ active: selectedSessionId === s.id }"
          @click="selectSession(s.id)"
        >
          <div class="session-top">
            <strong>{{ s.host_alias }}</strong>
            <span class="badge" :class="statusBadge(s.status).cls">{{ statusBadge(s.status).text }}</span>
          </div>
          <div class="mono session-id">{{ s.id }}</div>
          <div class="session-meta">
            <span>{{ fmtDate(s.created_at) }}</span>
          </div>
          <div class="session-meta" style="margin-top: 4px">
            <span>命令: {{ s.command_count }}</span>
            <span v-if="s.blocked_count > 0" style="color: #fca5a5">拦截/拒绝: {{ s.blocked_count }}</span>
          </div>
        </div>
      </div>

      <div class="card detail-panel">
        <div class="detail-head">
          <input v-model="keyword" class="input" placeholder="在当前会话中搜索命令、理由或输出内容..." />
        </div>

        <div v-if="filteredCommands.length === 0" class="empty-state" style="margin-top: 12px">
          没有匹配的命令记录。
        </div>

        <div v-else class="timeline">
          <div v-for="c in filteredCommands" :key="c.id" class="timeline-item">
            <div class="tl-top">
              <div style="display: flex; align-items: center; gap: 8px">
                <span class="mono" style="color: var(--text-muted)">#{{ c.seq }}</span>
                <span class="badge" :class="decisionBadge(c.decision).cls">{{ decisionBadge(c.decision).text }}</span>
                <span style="font-size: 12px; color: var(--text-muted)">{{ fmtDate(c.created_at) }}</span>
              </div>
              <div style="display: flex; align-items: center; gap: 8px">
                <span class="mono" style="font-size: 12px; color: var(--text-secondary)">
                  exit={{ c.exit_code }} · {{ c.duration_ms }}ms
                </span>
                <button v-if="c.stdout || c.stderr" class="btn btn-sm" @click="toggleExpand(c.id)">
                  {{ expandedIds.has(c.id) ? '收起输出' : '展开输出' }}
                </button>
              </div>
            </div>

            <div class="cmd-line mono">$ {{ c.command }}</div>
            <div v-if="c.effective_command && c.effective_command !== c.command" class="mod-line mono">
              实际执行: $ {{ c.effective_command }}
            </div>
            <div class="meta-line">AI 理由：{{ c.reason || '-' }} ｜ 命中规则：{{ c.matched_rule || '-' }}</div>
            <div v-if="c.reject_note" class="reject-line">说明：{{ c.reject_note }}</div>

            <div v-if="expandedIds.has(c.id)">
              <pre v-if="c.stdout" class="output-pre mono">{{ c.stdout }}</pre>
              <pre v-if="c.stderr" class="output-pre stderr mono">{{ c.stderr }}</pre>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 16px;
}

.page-head h2 {
  margin: 0 0 4px 0;
  font-size: 20px;
}

.subtitle {
  margin: 0;
  color: var(--text-secondary);
  font-size: 13px;
}

.split-layout {
  display: grid;
  grid-template-columns: 310px 1fr;
  gap: 16px;
  height: calc(100vh - 165px);
}

.session-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow-y: auto;
}

.session-item {
  cursor: pointer;
}

.session-item.active {
  border-color: var(--accent);
  background: #162033;
}

.session-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.session-id {
  font-size: 12px;
  color: var(--text-muted);
  margin: 4px 0 6px;
}

.session-meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--text-secondary);
}

.detail-panel {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.detail-head {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border);
}

.timeline {
  overflow-y: auto;
  padding-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.timeline-item {
  padding: 12px;
  border-radius: 10px;
  background: #0b1222;
  border: 1px solid var(--border);
}

.tl-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.cmd-line {
  background: #020617;
  padding: 7px 10px;
  border-radius: 6px;
  color: #93c5fd;
  font-size: 13px;
  word-break: break-all;
}

.mod-line {
  margin-top: 6px;
  padding: 6px 10px;
  border-radius: 6px;
  background: rgba(245, 158, 11, 0.12);
  color: #fcd34d;
  font-size: 12px;
}

.meta-line {
  margin-top: 6px;
  font-size: 12px;
  color: var(--text-secondary);
}

.reject-line {
  margin-top: 4px;
  font-size: 12px;
  color: #fca5a5;
}

.output-pre {
  margin: 8px 0 0;
  padding: 10px;
  background: #020617;
  border-radius: 6px;
  font-size: 12px;
  max-height: 240px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}

.output-pre.stderr {
  color: #fca5a5;
  border-left: 3px solid var(--danger);
}
</style>
