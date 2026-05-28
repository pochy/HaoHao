<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleHelp } from 'lucide-vue-next'

import { getIamHelpTopic, type IamHelpTopicKey } from '../iam/help'
import { isAppLocale } from '../i18n/locales'
import IamHelpDialog from './IamHelpDialog.vue'

const props = withDefaults(defineProps<{
  topicKey: IamHelpTopicKey
  label?: string
}>(), {
  label: '',
})

const { locale, t } = useI18n()
const open = ref(false)

const appLocale = computed(() => isAppLocale(locale.value) ? locale.value : 'en')
const topic = computed(() => getIamHelpTopic(appLocale.value, props.topicKey))
const buttonLabel = computed(() => props.label || topic.value.title)

function show() {
  open.value = true
}

function close() {
  open.value = false
}
</script>

<template>
  <button
    class="iam-help-icon-button"
    type="button"
    :aria-label="buttonLabel"
    :title="buttonLabel"
    @click="show"
  >
    <CircleHelp :size="15" aria-hidden="true" />
  </button>
  <IamHelpDialog v-if="open" :open="open" :topic="topic" :close-label="t('common.close')" @close="close" />
</template>
