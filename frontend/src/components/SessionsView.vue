<script lang="ts" setup>
import { onMounted, onUnmounted, ref } from 'vue';
import { KillSession, ListActiveSessions, ListSessionCommands } from '../../wailsjs/go/main/App';
import { audit, sshclient } from '../../wailsjs/go/models';
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
  (e: 'sessions-changed', count: number): void;
}>();

const sessions = ref<sshclient.ActiveSession[]>([]);
const selectedSessionId = ref('');
const commands = ref<audit.CommandLog[]>([]);

async function refreshSessions() {
  try {
    const list = await ListActiveSessions();
    sessions.value = list || [];
    emit('sessions-changed', sessions.value.length);
    if (sessions.value.length > 0 && !sessions.value.some((s) => s.session_id === selectedSessionId.value)) {
      selectedSessionId.value = sessions.value[0].session_id;
    }
    if (selectedSessionId.value) {
      await loadCommands(selectedSessionId.value);
    } else {
      commands.value = [];
    }
  } catch (err: any) {
    emit('notify', `刷新会话失败: ${err?.message || err}`, 'err');
  }
}

async function loadCommands(sessionId: string) {
  if (!sessionId) return;
  try {
    commands.value = (await ListSessionCommands(sessionId)) || [];
  } catch {
    commands.value = [];
  }
}

async function selectSession(id: string) {
  selectedSessionId.value = id;
  await loadCommands(id);
}

async function handleKill(sessionId: string) {
  if (!confirm(`确定立即断开并踢出活跃会话 ${sessionId} 吗？`)) return;
  try {
    await KillSession(sessionId);
    emit('notify', '已强制断开该 AI 会话', 'ok');
    await refreshSessions();
  } catch (err: any) {
    emit('notify', `断开失败: ${err?.message || err}`, 'err');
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

function fmtTime(v: any) {
  if (!v) return '-';
  return new Date(v).toLocaleTimeString();
}

onMounted(() => {
  refreshSessions();
  EventsOn('session:updated', () => refreshSessions());
  EventsOn('command:logged', (entry: audit.CommandLog) => {
    if (entry && entry.session_id === selectedSessionId.value) {
      loadCommands(selectedSessionId.value);
    }
    refreshSessions();
  });
});

onUnmounted(() => {
  EventsOff('session:updated');
  EventsOff('command:logged');
});
</script>

<template>
  <div class="sessions-page">
    <div class="page-head">
      <div>
        <h2>活跃会话监控</h2>
        <p class="subtitle">实时查看正在连接的 AI 会话及其命令执行流，可随时一键急停断开 SSH 连接。</p>
      </div>
      <button class="btn" @click="refreshSessions">刷新</button>
    </div>

    <div v-if="sessions.length === 0" class="empty-state">
      当前没有活跃的 AI SSH 会话。前往「主机与密钥库」生成一次性密钥并交给 AI 后，会话将在此处实时显示。
    </div>

    <div v-else class="split-layout">
      <div class="session-list">
        <div
          v-for="s in sessions"
          :key="s.session_id"
          class="card session-item"
          :class="{ active: selectedSessionId === s.session_id }"
          @click="selectSession(s.session_id)"
        >
          <div class="session-top">
            <strong>{{ s.host_alias }}</strong>
            <span class="badge badge-green">在线</span>
          </div>
          <div class="mono session-id">{{ s.session_id }}</div>
          <div class="session-meta">
            <span>{{ s.policy_name }}</span>
            <span>命令数: {{ s.command_count }}</span>
          </div>
          <div class="session-meta" style="margin-top: 4px">
            <span>到期: {{ fmtTime(s.expires_at) }}</span>
            <button class="btn btn-danger-solid btn-sm" @click.stop="handleKill(s.session_id)">一键急停</button>
          </div>
        </div>
      </div>

      <div class="card feed-panel">
        <div class="feed-header">
          <span>实时命令执行流</span>
          <span class="mono" style="font-size: 12px; color: var(--text-muted)">{{ selectedSessionId }}</span>
        </div>

        <div v-if="commands.length === 0" class="empty-state" style="margin-top: 12px">
          该会话暂未执行任何命令。
        </div>

        <div v-else class="feed-list">
          <div v-for="c in commands" :key="c.id" class="feed-item">
            <div class="feed-item-top">
              <div style="display: flex; align-items: center; gap: 8px">
                <span class="mono" style="color: var(--text-muted)">#{{ c.seq }}</span>
                <span class="badge" :class="decisionBadge(c.decision).cls">{{ decisionBadge(c.decision).text }}</span>
                <span style="font-size: 12px; color: var(--text-muted)">{{ fmtTime(c.created_at) }}</span>
              </div>
              <span class="mono" style="font-size: 12px; color: var(--text-secondary)">
                exit={{ c.exit_code }} · {{ c.duration_ms }}ms
              </span>
            </div>

            <div class="cmd-box mono">$ {{ c.command }}</div>
            <div v-if="c.effective_command && c.effective_command !== c.command" class="cmd-mod mono">
              实际执行: $ {{ c.effective_command }}
            </div>
            <div class="reason-line">AI 理由：{{ c.reason || '无' }}</div>
            <div v-if="c.reject_note" class="reject-line">拦截/拒绝说明：{{ c.reject_note }}</div>

            <pre v-if="c.stdout" class="output-pre mono">{{ c.stdout }}</pre>
            <pre v-if="c.stderr" class="output-pre stderr mono">{{ c.stderr }}</pre>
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
  transition: border-color 0.15s, background 0.15s;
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
  margin: 4px 0 8px;
}

.session-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 12px;
  color: var(--text-secondary);
}

.feed-panel {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.feed-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: 600;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border);
}

.feed-list {
  overflow-y: auto;
  padding-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.feed-item {
  background: #0b1222;
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 12px;
}

.feed-item-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.cmd-box {
  background: #020617;
  padding: 8px 10px;
  border-radius: 6px;
  color: #93c5fd;
  font-size: 13px;
  word-break: break-all;
}

.cmd-mod {
  margin-top: 6px;
  padding: 6px 10px;
  border-radius: 6px;
  background: rgba(245, 158, 11, 0.12);
  color: #fcd34d;
  font-size: 12px;
}

.reason-line {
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
  max-height: 220px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
  color: #cbd5e1;
}

.output-pre.stderr {
  color: #fca5a5;
  border-left: 3px solid var(--danger);
}
</style>
