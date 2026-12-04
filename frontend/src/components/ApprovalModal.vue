<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { ListPendingApprovals, ResolveApproval } from '../../wailsjs/go/main/App';
import { approval } from '../../wailsjs/go/models';
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime';

const emit = defineEmits<{
  (e: 'notify', msg: string, kind?: 'ok' | 'err'): void;
  (e: 'pending-changed', count: number): void;
}>();

const queue = ref<approval.ApprovalRequest[]>([]);
const editedCommand = ref('');
const rejectNote = ref('');
const submitting = ref(false);
const remainSec = ref(0);
let timer: number | null = null;

const current = computed(() => queue.value[0] || null);
const isModified = computed(
  () => current.value !== null && editedCommand.value.trim() !== current.value.command.trim()
);

watch(current, (req) => {
  if (req) {
    editedCommand.value = req.command;
    rejectNote.value = '';
    updateCountdown();
  } else {
    remainSec.value = 0;
  }
  emit('pending-changed', queue.value.length);
});

function updateCountdown() {
  if (!current.value) {
    remainSec.value = 0;
    return;
  }
  const exp = new Date(current.value.expires_at).getTime();
  remainSec.value = Math.max(0, Math.floor((exp - Date.now()) / 1000));
}

async function syncPending() {
  try {
    queue.value = (await ListPendingApprovals()) || [];
    emit('pending-changed', queue.value.length);
  } catch {
    // ignore startup race
  }
}

async function decide(approved: boolean) {
  if (!current.value) return;
  submitting.value = true;
  const id = current.value.id;
  try {
    await ResolveApproval(id, approved, editedCommand.value, rejectNote.value.trim());
    queue.value = queue.value.filter((q) => q.id !== id);
    emit('pending-changed', queue.value.length);
  } catch (err: any) {
    emit('notify', `提交审批失败: ${err?.message || err}`, 'err');
  } finally {
    submitting.value = false;
  }
}

onMounted(() => {
  syncPending();
  EventsOn('approval:requested', (req: approval.ApprovalRequest) => {
    if (req && !queue.value.some((q) => q.id === req.id)) {
      queue.value = [...queue.value, req];
      emit('pending-changed', queue.value.length);
    }
  });
  EventsOn('approval:resolved', (payload: any) => {
    const id = payload?.id;
    if (id) {
      queue.value = queue.value.filter((q) => q.id !== id);
      emit('pending-changed', queue.value.length);
    }
  });
  timer = window.setInterval(updateCountdown, 1000);
});

onUnmounted(() => {
  EventsOff('approval:requested');
  EventsOff('approval:resolved');
  if (timer !== null) clearInterval(timer);
});
</script>

<template>
  <div v-if="current" class="modal-backdrop">
    <div class="modal-box approval-box">
      <div class="approval-head">
        <div style="display: flex; align-items: center; gap: 8px">
          <span class="badge badge-yellow">人工审批拦截</span>
          <strong style="font-size: 16px">主机：{{ current.host_alias }}</strong>
          <span v-if="queue.length > 1" class="badge badge-blue">还有 {{ queue.length - 1 }} 条排队</span>
        </div>
        <span class="mono countdown" :class="{ urgent: remainSec <= 15 }">剩余 {{ remainSec }}s</span>
      </div>

      <div class="reason-box">
        <div class="lbl">AI 给出的执行理由</div>
        <div>{{ current.reason || '未说明理由' }}</div>
      </div>

      <div class="field" style="margin-top: 12px">
        <label>即将执行的命令（可直接微调修改后再放行）</label>
        <textarea v-model="editedCommand" rows="4" class="textarea mono cmd-edit"></textarea>
      </div>

      <div class="field" style="margin-top: 10px">
        <label>审批备注 / 拒绝原因（可选，拒绝时会原样反馈给 AI）</label>
        <input v-model="rejectNote" class="input" placeholder="例如：请改用 reload，不要 restart" />
      </div>

      <div class="approval-footer">
        <button class="btn btn-danger-solid" :disabled="submitting" @click="decide(false)">拒绝执行</button>
        <button class="btn btn-success" :disabled="submitting" @click="decide(true)">
          {{ isModified ? '修改后允许执行' : '允许执行' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.approval-box {
  max-width: 640px;
  border-color: rgba(245, 158, 11, 0.55);
}

.approval-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}

.countdown {
  font-size: 13px;
  color: #fcd34d;
}

.countdown.urgent {
  color: #fca5a5;
  font-weight: 700;
}

.reason-box {
  background: #0b1222;
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 12px;
  font-size: 13px;
}

.reason-box .lbl {
  font-size: 11px;
  color: var(--text-muted);
  margin-bottom: 4px;
}

.cmd-edit {
  background: #020617;
  color: #93c5fd;
  font-size: 13px;
}

.approval-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--border);
}
</style>
