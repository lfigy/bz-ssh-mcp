<script lang="ts" setup>
import { onMounted, ref } from 'vue';
import { GetMCPInfo, UpdateMCPPort } from '../../wailsjs/go/main/App';
import { main } from '../../wailsjs/go/models';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
}>();

const info = ref<main.MCPInfo | null>(null);
const portInput = ref(28080);
const savingPort = ref(false);

async function loadInfo() {
  info.value = await GetMCPInfo();
  if (info.value?.port) {
    portInput.value = info.value.port;
  }
}

async function handleSavePort() {
  const port = Number(portInput.value);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    emit('notify', '请输入 1 到 65535 之间的有效端口号', 'err');
    return;
  }
  savingPort.value = true;
  try {
    const updated = await UpdateMCPPort(port);
    info.value = updated;
    portInput.value = updated.port;
    emit('notify', 'MCP 开放端口已保存并立即生效', 'ok');
  } catch (err: any) {
    emit('notify', `切换端口失败: ${err?.message || err}`, 'err');
  } finally {
    savingPort.value = false;
  }
}

async function copyText(text: string, label: string) {
  try {
    await navigator.clipboard.writeText(text);
    emit('notify', `${label} 已复制到剪贴板`, 'ok');
  } catch {
    emit('notify', '复制失败，请手动复制', 'err');
  }
}

onMounted(loadInfo);
</script>

<template>
  <div class="settings-page">
    <div class="page-head">
      <div>
        <h2>MCP 接入与系统设置</h2>
        <p class="subtitle">BzSSHMCP 以 Streamable HTTP 模式在本地回环地址运行，可直接接入主流 AI 客户端。</p>
      </div>
      <button class="btn" @click="loadInfo">刷新状态</button>
    </div>

    <div v-if="info" class="cards-stack">
      <div class="card">
        <div class="status-row">
          <div>
            <div style="font-weight: 600; margin-bottom: 4px">本地 MCP 服务状态</div>
            <div class="mono" style="color: #93c5fd">{{ info.endpoint_url }}</div>
          </div>
          <span class="badge" :class="info.running ? 'badge-green' : 'badge-red'">
            {{ info.running ? '运行中 (Streamable HTTP)' : `异常: ${info.error}` }}
          </span>
        </div>

        <div v-if="info.warning" class="warn-banner">
          {{ info.warning }}
        </div>

        <div class="port-row">
          <div class="port-meta">
            <label for="mcp-port-input" style="font-weight: 600; font-size: 13px">开放监听端口（1 - 65535）</label>
            <div style="font-size: 12px; color: var(--text-secondary)">
              保存后立即切换监听端口并写入配置文件，下方接入配置与提示词同步更新。
            </div>
          </div>
          <div class="port-controls">
            <input
              id="mcp-port-input"
              v-model.number="portInput"
              type="number"
              min="1"
              max="65535"
              class="input mono port-input"
              @keyup.enter="handleSavePort"
            />
            <button class="btn btn-primary btn-sm" :disabled="savingPort" @click="handleSavePort">
              {{ savingPort ? '切换中...' : '保存并切换端口' }}
            </button>
          </div>
        </div>

        <div class="db-line">
          <div>本地数据目录：<span class="mono">{{ info.data_dir || '-' }}</span></div>
          <div>配置文件：<span class="mono">{{ info.config_path || '-' }}</span></div>
          <div>SQLite 审计库：<span class="mono">{{ info.db_path }}</span></div>
        </div>
      </div>

      <div class="card prompt-card">
        <div class="snippet-head">
          <div>
            <strong>1. 自动添加 MCP 提示词（发给任意 AI 工具）</strong>
            <div class="prompt-hint">适合尚未配置本 MCP 的工具（Cursor / Claude Code / Antigravity / Codex 等），复制发给它让它自己完成注册。</div>
          </div>
          <button class="btn btn-primary btn-sm" @click="copyText(info.auto_install_prompt, '自动添加 MCP 提示词')">一键复制提示词</button>
        </div>
        <pre class="prompt-box">{{ info.auto_install_prompt }}</pre>
      </div>

      <div class="card prompt-card">
        <div class="snippet-head">
          <div>
            <strong>2. 已有 MCP 连接服务提示词（开始会话运维）</strong>
            <div class="prompt-hint">适合已经接好 BzSSHMCP 的 AI 工具，引导它检查会话、向你索取一次性密钥并规范执行命令。</div>
          </div>
          <button class="btn btn-success btn-sm" @click="copyText(info.connect_usage_prompt, '连接服务提示词')">一键复制提示词</button>
        </div>
        <pre class="prompt-box">{{ info.connect_usage_prompt }}</pre>
      </div>

      <div class="card">
        <div class="snippet-head">
          <strong>Antigravity / Cursor (`mcp_config.json`)</strong>
          <button class="btn btn-sm" @click="copyText(info.antigravity_config, 'MCP JSON 配置')">复制配置</button>
        </div>
        <pre class="code-box mono">{{ info.antigravity_config }}</pre>
      </div>

      <div class="card">
        <div class="snippet-head">
          <strong>Claude Code CLI 一键添加命令</strong>
          <button class="btn btn-sm" @click="copyText(info.claude_code_command, 'Claude Code 命令')">复制命令</button>
        </div>
        <pre class="code-box mono">{{ info.claude_code_command }}</pre>
      </div>

      <div class="card">
        <strong style="display: block; margin-bottom: 8px">暴露给 AI 的 MCP 工具清单</strong>
        <ul class="tool-list">
          <li><code class="mono">open_session(token)</code> — 兑换从桌面端复制的一次性随机密钥，建立受审计的 SSH 会话。</li>
          <li><code class="mono">execute_command(session_id, command, reason)</code> — 经过三级风控与弹窗人工审批后执行单条命令。</li>
          <li><code class="mono">get_session_status(session_id)</code> — 按会话 ID 检查当前会话是否仍然有效（严格会话隔离，防止其他 AI 获取正在使用的会话）。</li>
          <li><code class="mono">close_session(session_id)</code> — 主动断开会话并归档审计摘要。</li>
        </ul>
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

.cards-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
  overflow-y: auto;
  max-height: calc(100vh - 160px);
}

.status-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.db-line {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--border);
  font-size: 12px;
  color: var(--text-secondary);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.warn-banner {
  margin-top: 10px;
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 12.5px;
  background: rgba(245, 158, 11, 0.14);
  border: 1px solid rgba(245, 158, 11, 0.4);
  color: #fcd34d;
}

.port-row {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.port-meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.port-controls {
  display: flex;
  align-items: center;
  gap: 8px;
}

.port-input {
  width: 110px;
}

.snippet-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.code-box {
  margin: 0;
  padding: 12px;
  background: #020617;
  border-radius: 8px;
  font-size: 12px;
  color: #cbd5e1;
  overflow-x: auto;
}

.prompt-card {
  border-color: rgba(59, 130, 246, 0.35);
}

.prompt-hint {
  font-size: 12px;
  color: var(--text-secondary);
  margin-top: 2px;
}

.prompt-box {
  margin: 0;
  padding: 12px;
  background: #020617;
  border-radius: 8px;
  font-size: 12.5px;
  line-height: 1.6;
  color: #e2e8f0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
}

.tool-list {
  margin: 0;
  padding-left: 18px;
  color: var(--text-secondary);
  font-size: 13px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tool-list code {
  color: #93c5fd;
}
</style>
