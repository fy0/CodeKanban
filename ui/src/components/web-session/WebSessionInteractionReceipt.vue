<template>
  <p v-if="prompt && !questions.length" class="interaction-prompt">{{ prompt }}</p>
  <pre v-if="command" class="interaction-command"><code>{{ command }}</code></pre>
  <div v-if="questions.length || answers.length" class="interaction-receipt">
    <section v-for="question in questions" :key="question.id" class="receipt-question">
      <h4>{{ question.header || question.question || t('webSession.historyQuestionLabel') }}</h4>
      <p v-if="question.header && question.question && question.header !== question.question">
        {{ question.question }}
      </p>
      <ol v-if="question.options.length" class="receipt-options">
        <li
          v-for="(option, index) in question.options"
          :key="index"
          :class="{ selected: isSelected(question, option.label) }"
        >
          <span class="receipt-option-number" aria-hidden="true">{{ index + 1 }}</span>
          <span>
            <strong>{{ option.label }}</strong>
            <span v-if="option.description" class="receipt-option-description">{{
              option.description
            }}</span>
          </span>
        </li>
      </ol>
      <p v-if="question.isOther || !question.options.length" class="receipt-option-description">
        {{
          t(question.isSecret ? 'webSession.historySecretInput' : 'webSession.historyFreeformInput')
        }}
      </p>
      <p v-if="answerById.has(question.id)" class="receipt-answer">
        <strong>{{ t('webSession.interactionAnswer') }}</strong>
        <span>{{ answerText(answerById.get(question.id)!, question.isSecret) }}</span>
      </p>
    </section>
    <section v-for="answer in extraAnswers" :key="answer.id" class="receipt-question">
      <h4>
        {{
          answer.label && answer.label !== answer.id
            ? answer.label
            : t('webSession.historyQuestionLabel')
        }}
      </h4>
      <p class="receipt-answer">
        <span>{{ answerText(answer) }}</span>
      </p>
    </section>
  </div>
  <p v-if="note" class="interaction-receipt-note">{{ note }}</p>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import type {
  WebSessionHistoryAnswerEntry,
  WebSessionUserInputQuestion,
} from '@/stores/webSession';

const props = withDefaults(
  defineProps<{
    prompt?: string;
    command?: string;
    note?: string;
    questions?: WebSessionUserInputQuestion[];
    answers?: WebSessionHistoryAnswerEntry[];
  }>(),
  { questions: () => [], answers: () => [] }
);
const { t } = useI18n();
const answerById = computed(() => new Map(props.answers.map(answer => [answer.id, answer])));
const extraAnswers = computed(() => {
  const knownIds = new Set(props.questions.map(question => question.id));
  return props.answers.filter(answer => !knownIds.has(answer.id));
});

function isSelected(question: WebSessionUserInputQuestion, option: string) {
  const answer = answerById.value.get(question.id);
  return !question.isSecret && !answer?.masked && answer?.values.includes(option);
}

function answerText(answer: WebSessionHistoryAnswerEntry, secret = false) {
  return secret || answer.masked ? t('webSession.historyMaskedAnswer') : answer.values.join('\n');
}
</script>

<style scoped>
.interaction-prompt,
.interaction-receipt-note {
  margin: 0;
  white-space: pre-wrap;
}
.interaction-command {
  max-width: 100%;
  max-height: 24rem;
  overflow: auto;
  margin: 0;
  padding: 8px 10px;
  background: var(--app-surface-sunken, #f3f3f3);
  border-radius: var(--web-session-interaction-control-radius, 8px);
  font-size: 12px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.interaction-prompt + .interaction-command,
.interaction-receipt-note:not(:first-child) {
  margin-top: 8px;
}
.interaction-receipt {
  display: grid;
  gap: 12px;
}
.receipt-question + .receipt-question {
  padding-top: 10px;
  border-top: 1px solid var(--app-border, #e3e3e3);
}
.receipt-question h4,
.receipt-question p {
  margin: 0 0 4px;
}
.receipt-options {
  display: grid;
  gap: 2px;
  margin: 4px 0;
  padding: 0;
  list-style: none;
}
.receipt-options li {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 5px 7px;
  border-radius: var(--web-session-interaction-control-radius, 8px);
}
.receipt-options .selected {
  background: var(--app-surface-sunken, #f3f3f3);
}
.receipt-option-number {
  font-size: 11px;
  color: var(--app-text-muted, #666);
}
.receipt-option-description {
  display: block;
  font-size: 12px;
  color: var(--app-text-muted, #666);
}
.receipt-answer {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  padding: 6px 8px;
  border-inline-start: 2px solid var(--app-border, #e3e3e3);
  white-space: pre-wrap;
}
</style>
