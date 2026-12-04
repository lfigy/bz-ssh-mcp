<script lang="ts" setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
import {
  DeleteHost,
  IssueSessionToken,
  ListHosts,
  ListPolicyProfiles,
  SaveHost,
  TestHostConnection,
} from '../../wailsjs/go/main/App';
import { audit, main, ticket } from '../../wailsjs/go/models';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
}>();

const hosts = ref<audit.Host[]>([]);
const profiles = ref<audit.PolicyProfile[]>([]);
const loading = ref(false);
const selectedGroup = ref('全部');

const showHostModal = ref(false);
const savingHost = ref(false);
const testingHost = ref(false);
const testResult = ref<{ ok: boolean; text: string } | null>(null);

const hostForm = reactive({
  id: '',
  alias: '',
  group_name: '生产环境',
  host: '',
  port: 22,
  username: 'root',
  auth_type: 'password',
  secret: '',
  passphrase: '',
  default_policy_id: '',
  has_secret: false,
});

// Token modal
const showTokenModal = ref(false);
const tokenTargetHost = ref<audit.Host | null>(null);
const tokenPolicyId = ref('');
const tokenTTLMin = ref(5);
const sessionTTLMin = ref(30);
const issuingToken = ref(false);
const issuedTicket = ref<ticket.IssuedTicket | null>(null);
const remainSec = ref(0);
let countdownTimer: number | null = null;

const groups = computed(() => {
  const set = new Set<string>(['全部']);
  for (const h of hosts.value) {
    set.add(h.group_name || '默认分组');
  }
  return Array.from(set);
});

const filteredHosts = computed(() => {
  if (selectedGroup.value === '全部') return hosts.value;
  return hosts.value.filter((h) => (h.group_name || '默认分组') === selectedGroup.value);
});

async function loadData() {
  loading.value = true;
  try {
    const [hList, pList] = await Promise.all([ListHosts(), ListPolicyProfiles()]);
    hosts.value = hList || [];
    profiles.value = pList || [];
  } catch (err: any) {
    emit('notify', `加载主机失败: ${err?.message || err}`, 'err');
  } finally {
    loading.value = false;
  }
}

function openCreateHost() {
  testResult.value = null;
  Object.assign(hostForm, {
    id: '',
    alias: '',
    group_name: '默认分组',
    host: '',
    port: 22,
    username: 'root',
    auth_type: 'password',
    secret: '',
    passphrase: '',
    default_policy_id: profiles.value[0]?.id || '',
    has_secret: false,
  });
  showHostModal.value = true;
}

function openEditHost(h: audit.Host) {
  testResult.value = null;
  Object.assign(hostForm, {
    id: h.id,
    alias: h.alias,
    group_name: h.group_name || '默认分组',
    host: h.host,
    port: h.port || 22,
    username: h.username,
    auth_type: h.auth_type || 'password',
    secret: '',
    passphrase: '',
    default_policy_id: h.default_policy_id || profiles.value[0]?.id || '',
    has_secret: h.has_secret,
  });
  showHostModal.value = true;
}

function buildSaveReq(): main.SaveHostRequest {
  return main.SaveHostRequest.createFrom({
    id: hostForm.id,
    alias: hostForm.alias,
    group_name: hostForm.group_name,
    host: hostForm.host,
    port: Number(hostForm.port) || 22,
    username: hostForm.username,
    auth_type: hostForm.auth_type,
    secret: hostForm.secret,
    passphrase: hostForm.passphrase,
    default_policy_id: hostForm.default_policy_id,
  });
}

async function handleTestConn() {
  testingHost.value = true;
  testResult.value = null;
  try {
    await TestHostConnection(buildSaveReq());
    testResult.value = { ok: true, text: 'SSH 握手与认证成功！' };
  } catch (err: any) {
    testResult.value = { ok: false, text: `连接失败: ${err?.message || err}` };
  } finally {
    testingHost.value = false;
  }
}

async function handleSaveHost() {
  savingHost.value = true;
  try {
    await SaveHost(buildSaveReq());
    showHostModal.value = false;
    emit('notify', '主机配置已加密保存（DPAPI）', 'ok');
    await loadData();
  } catch (err: any) {
    emit('notify', `保存失败: ${err?.message || err}`, 'err');
  } finally {
    savingHost.value = false;
  }
}

async function handleDeleteHost(h: audit.Host) {
  if (!confirm(`确定删除主机「${h.alias}」吗？`)) return;
  try {
    await DeleteHost(h.id);
    emit('notify', `已删除主机「${h.alias}」`, 'ok');
    await loadData();
  } catch (err: any) {
    emit('notify', `删除失败: ${err?.message || err}`, 'err');
  }
}

function openTokenModal(h: audit.Host) {
  tokenTargetHost.value = h;
  tokenPolicyId.value = h.default_policy_id || profiles.value[0]?.id || '';
  tokenTTLMin.value = 5;
  sessionTTLMin.value = 30;
  issuedTicket.value = null;
  stopCountdown();
  showTokenModal.value = true;
}

function stopCountdown() {
  if (countdownTimer !== null) {
    clearInterval(countdownTimer);
    countdownTimer = null;
  }
}

async function handleGenerateToken() {
  if (!tokenTargetHost.value) return;
  issuingToken.value = true;
  try {
    const t = await IssueSessionToken(
      tokenTargetHost.value.id,
      tokenPolicyId.value,
      Number(tokenTTLMin.value) || 5,
      Number(sessionTTLMin.value) || 30
    );
    issuedTicket.value = t;
    const expireMs = new Date(t.expires_at).getTime();
    const updateTick = () => {
      remainSec.value = Math.max(0, Math.floor((expireMs - Date.now()) / 1000));
      if (remainSec.value <= 0) stopCountdown();
    };
    updateTick();
    stopCountdown();
    countdownTimer = window.setInterval(updateTick, 1000);
  } catch (err: any) {
    emit('notify', `签发密钥失败: ${err?.message || err}`, 'err');
  } finally {
    issuingToken.value = false;
  }
}

async function copyToken(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    emit('notify', '一次性会话密钥已复制到剪贴板，请直接粘贴给 AI 工具', 'ok');
  } catch {
    emit('notify', '复制失败，请手动选中复制', 'err');
  }
}

function profileName(id: string) {
  return profiles.value.find((p) => p.id === id)?.name || '默认审批';
}

function profileModeDesc(p: audit.PolicyProfile) {
  if (p.auto_allow_all) return '（全部命令免弹窗自动放行）';
  if (p.strict_readonly) return '（只读拦截写操作）';
  return '（未知命令弹窗审批）';
}

onMounted(loadData);
onUnmounted(stopCountdown);
</script>

<template>
  <div class="hosts-page">
    <div class="page-head">
      <div>
        <h2>主机与密钥库</h2>
        <p class="subtitle">凭据经 Windows DPAPI 本地加密保存，AI 永远无法直接读取密码或私钥，必须由你按次签发随机密钥授权。</p>
      </div>
      <button class="btn btn-primary" @click="openCreateHost">+ 新增主机</button>
    </div>

    <div class="group-tabs">
      <button
        v-for="g in groups"
        :key="g"
        class="tab-pill"
        :class="{ active: selectedGroup === g }"
        @click="selectedGroup = g"
      >
        {{ g }}
      </button>
    </div>

    <div v-if="loading" class="empty-state">加载中...</div>
    <div v-else-if="filteredHosts.length === 0" class="empty-state">
      暂无主机配置，点击右上角「+ 新增主机」添加第一台服务器。
    </div>

    <div v-else class="host-grid">
      <div v-for="h in filteredHosts" :key="h.id" class="card host-card">
        <div class="host-top">
          <div>
            <div class="host-title-row">
              <span class="host-alias">{{ h.alias }}</span>
              <span class="badge badge-blue">{{ h.group_name || '默认分组' }}</span>
            </div>
            <div class="host-endpoint mono">{{ h.username }}@{{ h.host }}:{{ h.port }}</div>
          </div>
          <span class="badge badge-gray">{{ h.auth_type === 'key' ? '私钥认证' : '密码认证' }}</span>
        </div>

        <div class="host-meta">
          <span>默认策略：<strong>{{ profileName(h.default_policy_id) }}</strong></span>
        </div>

        <div class="host-actions">
          <button class="btn btn-success btn-sm" @click="openTokenModal(h)">生成一次性密钥</button>
          <div class="host-actions-right">
            <button class="btn btn-sm" @click="openEditHost(h)">编辑</button>
            <button class="btn btn-danger btn-sm" @click="handleDeleteHost(h)">删除</button>
          </div>
        </div>
      </div>
    </div>

    <!-- Add / Edit Host Modal -->
    <div v-if="showHostModal" class="modal-backdrop" @click.self="showHostModal = false">
      <div class="modal-box">
        <h3 style="margin-top: 0">{{ hostForm.id ? '编辑主机' : '新增主机' }}</h3>
        <div class="form-grid">
          <div class="form-row-2">
            <div class="field">
              <label>主机别名（唯一，展示给 AI）</label>
              <input v-model="hostForm.alias" class="input" placeholder="例如 prod-api-01" />
            </div>
            <div class="field">
              <label>分组</label>
              <input v-model="hostForm.group_name" class="input" placeholder="生产环境 / 测试环境" />
            </div>
          </div>

          <div class="form-row-2">
            <div class="field">
              <label>IP / 域名</label>
              <input v-model="hostForm.host" class="input mono" placeholder="192.168.1.100" />
            </div>
            <div class="field">
              <label>SSH 端口</label>
              <input v-model.number="hostForm.port" type="number" class="input mono" />
            </div>
          </div>

          <div class="form-row-2">
            <div class="field">
              <label>登录用户名</label>
              <input v-model="hostForm.username" class="input mono" placeholder="root / ops" />
            </div>
            <div class="field">
              <label>认证方式</label>
              <select v-model="hostForm.auth_type" class="select">
                <option value="password">密码认证</option>
                <option value="key">SSH 私钥</option>
              </select>
            </div>
          </div>

          <div v-if="hostForm.auth_type === 'password'" class="field">
            <label>SSH 密码 {{ hostForm.has_secret ? '（留空表示保持原密码不变）' : '' }}</label>
            <input v-model="hostForm.secret" type="password" class="input" placeholder="输入服务器登录密码" />
          </div>

          <template v-else>
            <div class="field">
              <label>私钥内容（PEM / OpenSSH）{{ hostForm.has_secret ? '（留空表示保持原私钥不变）' : '' }}</label>
              <textarea
                v-model="hostForm.secret"
                rows="4"
                class="textarea mono"
                placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
              ></textarea>
            </div>
            <div class="field">
              <label>私钥保护密码 Passphrase（可选）</label>
              <input v-model="hostForm.passphrase" type="password" class="input" placeholder="无密码则留空" />
            </div>
          </template>

          <div class="field">
            <label>默认风控策略模板</label>
            <select v-model="hostForm.default_policy_id" class="select">
              <option v-for="p in profiles" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </div>

          <div v-if="testResult" class="test-banner" :class="testResult.ok ? 'ok' : 'err'">
            {{ testResult.text }}
          </div>
        </div>

        <div class="modal-footer">
          <button class="btn" :disabled="testingHost" @click="handleTestConn">
            {{ testingHost ? '测试中...' : '测试连通性' }}
          </button>
          <div style="display: flex; gap: 8px">
            <button class="btn" @click="showHostModal = false">取消</button>
            <button class="btn btn-primary" :disabled="savingHost" @click="handleSaveHost">
              {{ savingHost ? '加密保存中...' : '保存主机' }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- One-Time Token Modal -->
    <div v-if="showTokenModal && tokenTargetHost" class="modal-backdrop" @click.self="showTokenModal = false">
      <div class="modal-box">
        <h3 style="margin-top: 0">签发一次性会话密钥 — {{ tokenTargetHost.alias }}</h3>
        <p class="subtitle" style="margin-top: -6px">
          Token 仅在内存中保存、单次兑换后立即作废。AI 拿到此密钥后，才能通过 MCP 的 <code class="mono">open_session</code> 建立连接。
        </p>

        <div class="form-grid">
          <div class="field">
            <label>本次会话风控策略</label>
            <select v-model="tokenPolicyId" class="select">
              <option v-for="p in profiles" :key="p.id" :value="p.id">
                {{ p.name }} {{ profileModeDesc(p) }}
              </option>
            </select>
          </div>
          <div class="form-row-2">
            <div class="field">
              <label>密钥兑换有效期（分钟）</label>
              <input v-model.number="tokenTTLMin" type="number" min="1" max="60" class="input" />
            </div>
            <div class="field">
              <label>会话最大存活时长（分钟）</label>
              <input v-model.number="sessionTTLMin" type="number" min="5" max="480" class="input" />
            </div>
          </div>
        </div>

        <div v-if="issuedTicket" class="token-result">
          <div class="token-header">
            <span class="badge badge-green">已签发（单次有效）</span>
            <span class="mono" style="font-size: 12px; color: #fcd34d">
              {{ remainSec > 0 ? `剩余 ${remainSec}s 失效` : '已过期' }}
            </span>
          </div>
          <div class="token-value mono">{{ issuedTicket.token }}</div>
          <div style="display: flex; gap: 8px; margin-top: 10px">
            <button class="btn btn-success btn-sm" @click="copyToken(issuedTicket.token)">一键复制密钥</button>
            <button
              class="btn btn-sm"
              @click="copyToken(`请使用 BzSSHMCP 的 open_session 工具连接服务器，一次性会话密钥为：${issuedTicket.token}`)"
            >
              复制给 AI 的完整指令
            </button>
          </div>
        </div>

        <div class="modal-footer">
          <button class="btn" @click="showTokenModal = false">关闭</button>
          <button class="btn btn-primary" :disabled="issuingToken" @click="handleGenerateToken">
            {{ issuedTicket ? '重新生成新密钥' : '立即生成随机密钥' }}
          </button>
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
  gap: 16px;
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

.group-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 16px;
}

.tab-pill {
  padding: 5px 12px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--bg-surface);
  color: var(--text-secondary);
  cursor: pointer;
  font-size: 13px;
}

.tab-pill.active {
  background: rgba(59, 130, 246, 0.16);
  border-color: var(--accent);
  color: #93c5fd;
}

.host-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
  gap: 14px;
}

.host-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.host-top {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}

.host-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}

.host-alias {
  font-size: 16px;
  font-weight: 600;
}

.host-endpoint {
  font-size: 12px;
  color: var(--text-secondary);
}

.host-meta {
  font-size: 12px;
  color: var(--text-secondary);
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.host-actions {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.host-actions-right {
  display: flex;
  gap: 6px;
}

.modal-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border);
}

.test-banner {
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 13px;
}

.test-banner.ok {
  background: rgba(16, 185, 129, 0.15);
  color: #6ee7b7;
  border: 1px solid rgba(16, 185, 129, 0.35);
}

.test-banner.err {
  background: rgba(239, 68, 68, 0.15);
  color: #fca5a5;
  border: 1px solid rgba(239, 68, 68, 0.35);
}

.token-result {
  margin-top: 14px;
  padding: 14px;
  border-radius: 10px;
  background: #0f172a;
  border: 1px solid rgba(16, 185, 129, 0.4);
}

.token-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.token-value {
  padding: 10px;
  border-radius: 8px;
  background: #020617;
  color: #34d399;
  font-size: 13px;
  word-break: break-all;
  user-select: all;
}
</style>
