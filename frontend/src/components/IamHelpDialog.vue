<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'

import type { IamHelpTopic } from '../iam/help'

const props = defineProps<{
  open: boolean
  topic: IamHelpTopic
  closeLabel: string
}>()

const emit = defineEmits<{
  close: []
}>()

const dialogRef = ref<HTMLDialogElement | null>(null)

watch(
  () => props.open,
  async (open) => {
    await nextTick()
    const dialog = dialogRef.value
    if (!dialog) {
      return
    }

    if (open && !dialog.open) {
      dialog.showModal()
      return
    }

    if (!open && dialog.open) {
      dialog.close()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (dialogRef.value?.open) {
    dialogRef.value.close()
  }
})

function close() {
  emit('close')
}

function handleClose() {
  if (props.open) {
    emit('close')
  }
}
</script>

<template>
  <dialog ref="dialogRef" class="iam-help-dialog" @close="handleClose" @cancel.prevent="close">
    <div class="iam-help-dialog-panel">
      <header class="iam-help-dialog-header">
        <div>
          <span class="status-pill">{{ topic.key }}</span>
          <h2>{{ topic.title }}</h2>
        </div>
        <button class="icon-button" type="button" :aria-label="closeLabel" @click="close">
          <X :size="16" aria-hidden="true" />
        </button>
      </header>

      <div class="iam-help-dialog-body">
        <p v-for="paragraph in topic.body" :key="paragraph">
          {{ paragraph }}
        </p>
      </div>

      <footer class="iam-help-dialog-actions">
        <RouterLink v-if="topic.actionTo && topic.actionLabel" class="secondary-button link-button" :to="topic.actionTo" @click="close">
          {{ topic.actionLabel }}
        </RouterLink>
        <button class="primary-button" type="button" autofocus @click="close">
          {{ closeLabel }}
        </button>
      </footer>
    </div>
  </dialog>
</template>

