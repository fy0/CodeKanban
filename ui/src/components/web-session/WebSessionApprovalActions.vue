<template>
  <div class="approval-actions question-card-footer">
    <button type="button" class="question-card-later" :disabled="submitting" @click="emit('stop')">
      {{ t('webSession.stop') }}
    </button>
    <button
      type="button"
      class="question-card-later"
      :disabled="disabled || submitting"
      @click="emit('decide', 'reject')"
    >
      {{ t('webSession.approvalReject') }}
    </button>
    <button
      v-if="canApproveWithYolo"
      type="button"
      class="question-card-later"
      :disabled="disabled || submitting"
      :title="t('webSession.approvalApproveYoloHint')"
      @click="emit('decide', 'approve_yolo')"
    >
      {{ t('webSession.approvalApproveYolo') }}
    </button>
    <button
      type="button"
      class="question-card-submit"
      :disabled="disabled || submitting"
      @click="emit('decide', 'approve')"
    >
      {{ t('webSession.approvalApprove') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';

defineProps<{ submitting: boolean; disabled: boolean; canApproveWithYolo: boolean }>();
const emit = defineEmits<{
  decide: [action: 'approve' | 'reject' | 'approve_yolo'];
  stop: [];
}>();
const { t } = useI18n();
</script>

<style scoped src="./styles/webSessionQuestionCard.css"></style>
<style scoped>
.approval-actions {
  justify-content: flex-end;
  flex-wrap: wrap;
}
</style>
