<script lang="ts" setup>
import { onMounted, onUnmounted, ref } from 'vue';
import { GetMCPInfo, ListActiveSessions } from '../wailsjs/go/main/App';
import { main } from '../wailsjs/go/models';
import { EventsOff, EventsOn } from '../wailsjs/runtime/runtime';
import ApprovalModal from './components/ApprovalModal.vue';
import AuditView from './components/AuditView.vue';
import HostsView from './components/HostsView.vue';
import PoliciesView from './components/PoliciesView.vue';
import SessionsView from './components/SessionsView.vue';
import SettingsView from './components/SettingsView.vue';

type TabKey = 'hosts' | 'sessions' | 'policies' | 'audit' | 'settings';

const activeTab = ref<TabKey>('hosts');
const mcpInfo = ref<main.MCPInfo | null>(null);
const activeSessionCount = ref(0);
const pendingApprovalCount = ref(0);

const toast = ref<{ text: string; kind: 'ok' | 'err' } | null>(null);
let toastTimer: number | null = null;

function notify(msg: string, kind: 'ok' | 'err' = 'ok') {
  toast.value = { text: msg, kind };
  if (toastTimer !== null) clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    toast.value = null;
  }, 3500);
}

onMounted(async () => {
  EventsOn('mcp:updated', (info: main.MCPInfo) => {
    if (info) {
      mcpInfo.value = info;
    }
  });
  try {
    mcpInfo.value = await GetMCPInfo();
    const active = await ListActiveSessions();
    activeSessionCount.value = (active || []).length;
  } catch {
    // ignore
  }
});

onUnmounted(() => {
  EventsOff('mcp:updated');
});
</script>

<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-logo">Bz</div>
        <div>
          <div class="brand-name">BzSSHMCP</div>
          <div class="brand-sub">AI SSH 安全堡垒机</div>
        </div>
      </div>

      <nav class="nav">
        <button class="nav-item" :class="{ active: activeTab === 'hosts' }" @click="activeTab = 'hosts'">
          <span>主机与密钥库</span>
        </button>
        <button class="nav-item" :class="{ active: activeTab === 'sessions' }" @click="activeTab = 'sessions'">
          <span>活跃会话监控</span>
          <span v-if="activeSessionCount > 0" class="badge badge-green">{{ activeSessionCount }}</span>
        </button>
        <button class="nav-item" :class="{ active: activeTab === 'policies' }" @click="activeTab = 'policies'">
          <span>风控规则</span>
        </button>
        <button class="nav-item" :class="{ active: activeTab === 'audit' }" @click="activeTab = 'audit'">
          <span>审计回放</span>
        </button>
        <button class="nav-item" :class="{ active: activeTab === 'settings' }" @click="activeTab = 'settings'">
          <span>MCP 接入</span>
        </button>
      </nav>

      <div class="sidebar-foot">
        <div class="mcp-pill" @click="activeTab = 'settings'">
          <span class="dot" :class="mcpInfo?.running ? 'on' : 'off'"></span>
          <div class="mcp-text">
            <div style="font-size: 12px; font-weight: 600">MCP {{ mcpInfo?.running ? '监听中' : '未就绪' }}</div>
            <div class="mono" style="font-size: 11px; color: var(--text-muted)">
              {{ mcpInfo?.endpoint_url || '127.0.0.1:28080/mcp' }}
            </div>
          </div>
        </div>
      </div>
    </aside>

    <main class="content">
      <HostsView v-if="activeTab === 'hosts'" @notify="notify" />
      <SessionsView
        v-else-if="activeTab === 'sessions'"
        @notify="notify"
        @sessions-changed="(n) => (activeSessionCount = n)"
      />
      <PoliciesView v-else-if="activeTab === 'policies'" @notify="notify" />
      <AuditView v-else-if="activeTab === 'audit'" @notify="notify" />
      <SettingsView v-else-if="activeTab === 'settings'" @notify="notify" />
    </main>

    <ApprovalModal
      @notify="notify"
      @pending-changed="(n) => (pendingApprovalCount = n)"
    />

    <div v-if="pendingApprovalCount > 0" class="pending-banner">
      待人工审批命令：{{ pendingApprovalCount }}
    </div>

    <div v-if="toast" class="toast" :class="toast.kind">
      {{ toast.text }}
    </div>
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  height: 100vh;
  background: var(--bg-base);
}

.sidebar {
  width: 228px;
  flex-shrink: 0;
  background: #080d1a;
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  padding: 16px 12px;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 8px 18px;
  border-bottom: 1px solid var(--border);
  margin-bottom: 14px;
}

.brand-logo {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  background: linear-gradient(135deg, #2563eb, #06b6d4);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 800;
  color: #fff;
  font-size: 14px;
}

.brand-name {
  font-weight: 700;
  font-size: 15px;
}

.brand-sub {
  font-size: 11px;
  color: var(--text-muted);
}

.nav {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
}

.nav-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  text-align: left;
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
  font-weight: 500;
  transition: background 0.15s, color 0.15s;
}

.nav-item:hover {
  background: #111a2e;
  color: var(--text-primary);
}

.nav-item.active {
  background: rgba(59, 130, 246, 0.16);
  border-color: rgba(59, 130, 246, 0.35);
  color: #93c5fd;
}

.sidebar-foot {
  padding-top: 12px;
  border-top: 1px solid var(--border);
}

.mcp-pill {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 9px;
  background: #111827;
  border: 1px solid var(--border);
  cursor: pointer;
}

.dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex-shrink: 0;
}

.dot.on {
  background: var(--success);
  box-shadow: 0 0 8px var(--success);
}

.dot.off {
  background: var(--danger);
}

.mcp-text {
  min-width: 0;
  overflow: hidden;
}

.content {
  flex: 1;
  min-width: 0;
  padding: 22px 24px;
  overflow: hidden;
}

.pending-banner {
  position: fixed;
  top: 14px;
  right: 24px;
  background: rgba(245, 158, 11, 0.2);
  border: 1px solid rgba(245, 158, 11, 0.5);
  color: #fcd34d;
  padding: 5px 12px;
  border-radius: 999px;
  font-size: 12px;
  z-index: 900;
}

.toast {
  position: fixed;
  bottom: 20px;
  right: 24px;
  padding: 10px 16px;
  border-radius: 10px;
  font-size: 13px;
  font-weight: 500;
  z-index: 1200;
  box-shadow: 0 12px 30px rgba(0, 0, 0, 0.45);
}

.toast.ok {
  background: #065f46;
  border: 1px solid #10b981;
  color: #ecfdf5;
}

.toast.err {
  background: #7f1d1d;
  border: 1px solid #ef4444;
  color: #fef2f2;
}
</style>
