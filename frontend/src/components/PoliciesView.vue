<script lang="ts" setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import {
  DeletePolicyRule,
  ListPolicyProfiles,
  ListPolicyRules,
  SavePolicyRule,
  TestPolicyCommand,
} from '../../wailsjs/go/main/App';
import { audit, policy } from '../../wailsjs/go/models';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
}>();

const profiles = ref<audit.PolicyProfile[]>([]);
const selectedProfileId = ref('');
const rules = ref<audit.PolicyRule[]>([]);

const testCommand = ref('');
const testResult = ref<policy.Result | null>(null);

const showAddRule = ref(false);
const newRule = reactive({
  level: 'block',
  match_type: 'prefix',
  pattern: '',
  description: '',
});

const selectedProfile = computed(() => profiles.value.find((p) => p.id === selectedProfileId.value));
const blockRules = computed(() => rules.value.filter((r) => r.level === 'block'));
const allowRules = computed(() => rules.value.filter((r) => r.level === 'allow'));

async function loadProfiles() {
  try {
    profiles.value = (await ListPolicyProfiles()) || [];
    if (profiles.value.length > 0 && !selectedProfileId.value) {
      selectedProfileId.value = profiles.value[0].id;
    }
  } catch (err: any) {
    emit('notify', `加载策略失败: ${err?.message || err}`, 'err');
  }
}

async function loadRules() {
  if (!selectedProfileId.value) return;
  try {
    rules.value = (await ListPolicyRules(selectedProfileId.value)) || [];
  } catch (err: any) {
    emit('notify', `加载规则失败: ${err?.message || err}`, 'err');
  }
}

watch(selectedProfileId, () => {
  testResult.value = null;
  loadRules();
});

async function runRuleTest() {
  if (!selectedProfileId.value || !testCommand.value.trim()) return;
  try {
    testResult.value = await TestPolicyCommand(selectedProfileId.value, testCommand.value);
  } catch (err: any) {
    emit('notify', `测试失败: ${err?.message || err}`, 'err');
  }
}

async function toggleRule(r: audit.PolicyRule) {
  try {
    await SavePolicyRule(
      audit.PolicyRule.createFrom({
        ...r,
        enabled: !r.enabled,
      })
    );
    await loadRules();
  } catch (err: any) {
    emit('notify', `更新规则失败: ${err?.message || err}`, 'err');
  }
}

async function removeRule(r: audit.PolicyRule) {
  if (!confirm(`确定删除规则「${r.pattern}」吗？`)) return;
  try {
    await DeletePolicyRule(r.id);
    emit('notify', '规则已删除', 'ok');
    await loadRules();
  } catch (err: any) {
    emit('notify', `删除失败: ${err?.message || err}`, 'err');
  }
}

async function handleCreateRule() {
  if (!newRule.pattern.trim()) {
    emit('notify', '请输入匹配模式', 'err');
    return;
  }
  try {
    await SavePolicyRule(
      audit.PolicyRule.createFrom({
        id: '',
        profile_id: selectedProfileId.value,
        level: newRule.level,
        match_type: newRule.match_type,
        pattern: newRule.pattern.trim(),
        description: newRule.description.trim(),
        enabled: true,
      })
    );
    showAddRule.value = false;
    newRule.pattern = '';
    newRule.description = '';
    emit('notify', '新风控规则已生效', 'ok');
    await loadRules();
  } catch (err: any) {
    emit('notify', `添加失败: ${err?.message || err}`, 'err');
  }
}

function levelBadge(level: string) {
  if (level === 'allow') return { text: '自动放行（绿名单）', cls: 'badge-green' };
  if (level === 'block') return { text: '直接拦截（红名单）', cls: 'badge-red' };
  return { text: '弹窗人工审批（黄名单）', cls: 'badge-yellow' };
}

onMounted(loadProfiles);
</script>

<template>
  <div class="policies-page">
    <div class="page-head">
      <div>
        <h2>风控策略与拦截规则</h2>
        <p class="subtitle">支持三种风控模式：常规审批（白名单自动放行、未知命令弹窗）、生产严格只读（非白名单直接拦截）、全部自动放行（免弹窗直接放行，仅启用红名单生效）。</p>
      </div>
      <div style="display: flex; gap: 10px; align-items: center">
        <select v-model="selectedProfileId" class="select" style="width: 220px">
          <option v-for="p in profiles" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <button class="btn btn-primary" @click="showAddRule = true">+ 新增规则</button>
      </div>
    </div>

    <!-- Profile info & live tester -->
    <div class="card tester-card">
      <div class="tester-top">
        <div style="display: flex; align-items: center; gap: 10px">
          <strong>规则沙箱测试</strong>
          <span
            v-if="selectedProfile"
            class="badge"
            :class="selectedProfile.auto_allow_all ? 'badge-green' : selectedProfile.strict_readonly ? 'badge-red' : 'badge-yellow'"
          >
            {{
              selectedProfile.auto_allow_all
                ? '全部自动放行：免弹窗直接执行（仅启用红名单生效）'
                : selectedProfile.strict_readonly
                  ? '严格只读：非白名单直接拦截'
                  : `常规模式：未知命令弹窗（超时 ${selectedProfile.approval_timeout_sec}s）`
            }}
          </span>
        </div>
      </div>
      <div class="tester-row">
        <input
          v-model="testCommand"
          class="input mono"
          placeholder="输入任意 Shell 命令测试判定结果，例如：ps aux | grep nginx 或 rm -rf /tmp/a"
          @keyup.enter="runRuleTest"
        />
        <button class="btn btn-primary" @click="runRuleTest">测试判定</button>
      </div>
      <div v-if="testResult" class="tester-result">
        <span class="badge" :class="levelBadge(testResult.level).cls">{{ levelBadge(testResult.level).text }}</span>
        <span style="font-size: 13px">{{ testResult.reason }}</span>
        <span class="mono" style="font-size: 12px; color: var(--text-muted)">命中: {{ testResult.matched_rule }}</span>
      </div>
    </div>

    <div class="rules-columns">
      <!-- Red list -->
      <div class="card rule-col">
        <div class="col-head">
          <span class="badge badge-red">红名单 · 硬拦截 ({{ blockRules.length }})</span>
        </div>
        <div class="rule-list">
          <div v-if="blockRules.length === 0" class="rule-empty">
            暂无红名单拦截规则（可点击右上角「+ 新增规则」补充自定义高危拦截）。
          </div>
          <div v-for="r in blockRules" :key="r.id" class="rule-item" :class="{ disabled: !r.enabled }">
            <div class="rule-main">
              <div class="rule-top">
                <span class="badge badge-gray">{{ r.match_type }}</span>
                <code class="mono rule-pattern">{{ r.pattern }}</code>
              </div>
              <div class="rule-desc">{{ r.description || '无说明' }}</div>
            </div>
            <div class="rule-ops">
              <button class="btn btn-sm" @click="toggleRule(r)">{{ r.enabled ? '停用' : '启用' }}</button>
              <button class="btn btn-danger btn-sm" @click="removeRule(r)">删</button>
            </div>
          </div>
        </div>
      </div>

      <!-- Green list -->
      <div class="card rule-col">
        <div class="col-head">
          <span class="badge badge-green">绿名单 · 只读自动放行 ({{ allowRules.length }})</span>
        </div>
        <div class="rule-list">
          <div v-if="allowRules.length === 0" class="rule-empty">
            {{
              selectedProfile?.auto_allow_all
                ? '当前策略为【全部自动放行】，未命中红名单的命令将全部自动放行，无需维护绿名单。'
                : '暂无绿名单自动放行规则。'
            }}
          </div>
          <div v-for="r in allowRules" :key="r.id" class="rule-item" :class="{ disabled: !r.enabled }">
            <div class="rule-main">
              <div class="rule-top">
                <span class="badge badge-gray">{{ r.match_type }}</span>
                <code class="mono rule-pattern">{{ r.pattern }}</code>
              </div>
              <div class="rule-desc">{{ r.description || '无说明' }}</div>
            </div>
            <div class="rule-ops">
              <button class="btn btn-sm" @click="toggleRule(r)">{{ r.enabled ? '停用' : '启用' }}</button>
              <button class="btn btn-danger btn-sm" @click="removeRule(r)">删</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="showAddRule" class="modal-backdrop" @click.self="showAddRule = false">
      <div class="modal-box">
        <h3 style="margin-top: 0">新增风控规则</h3>
        <div class="form-grid">
          <div class="form-row-2">
            <div class="field">
              <label>规则级别</label>
              <select v-model="newRule.level" class="select">
                <option value="block">红名单（直接硬拦截）</option>
                <option value="allow">绿名单（只读自动放行）</option>
              </select>
            </div>
            <div class="field">
              <label>匹配方式</label>
              <select v-model="newRule.match_type" class="select">
                <option value="prefix">命令前缀（prefix）</option>
                <option value="regex">正则表达式（regex）</option>
              </select>
            </div>
          </div>
          <div class="field">
            <label>匹配模式（Pattern）</label>
            <input v-model="newRule.pattern" class="input mono" placeholder="例如 docker inspect 或 (?i)\bkill\s+-9\b" />
          </div>
          <div class="field">
            <label>规则说明</label>
            <input v-model="newRule.description" class="input" placeholder="简述拦截原因或放行用途" />
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="showAddRule = false">取消</button>
          <button class="btn btn-primary" @click="handleCreateRule">保存规则</button>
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

.tester-card {
  margin-bottom: 16px;
}

.tester-top {
  margin-bottom: 10px;
}

.tester-row {
  display: flex;
  gap: 10px;
}

.tester-result {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 10px;
  padding: 10px 12px;
  background: #0b1222;
  border-radius: 8px;
  border: 1px solid var(--border);
}

.rules-columns {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
  height: calc(100vh - 305px);
}

.rule-col {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.col-head {
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border);
}

.rule-list {
  overflow-y: auto;
  padding-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.rule-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding: 10px;
  border-radius: 8px;
  background: #0b1222;
  border: 1px solid var(--border);
}

.rule-item.disabled {
  opacity: 0.45;
}

.rule-main {
  min-width: 0;
  flex: 1;
}

.rule-top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.rule-pattern {
  color: #e2e8f0;
  font-size: 12px;
  word-break: break-all;
}

.rule-desc {
  margin-top: 4px;
  font-size: 12px;
  color: var(--text-secondary);
}

.rule-ops {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}

.rule-empty {
  padding: 18px 12px;
  text-align: center;
  font-size: 12.5px;
  color: var(--text-muted);
  border: 1px dashed var(--border);
  border-radius: 8px;
}

.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border);
}
</style>
