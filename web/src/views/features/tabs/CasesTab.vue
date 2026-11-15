<script setup lang="ts">
// Cases tab (C2, batch3 task E step 4): test-case rows with the inline result
// select — inject-based tab (FeatureDetailKey): artifacts + canTestCase +
// caseDeniedText ride the ctx. saveCaseResult (updateTestCaseResult) and the
// TestCaseDialog child moved in from the shell; the dialog's saved → ctx.load()
// refetches the page payload (the entries table's case_count rides it). The
// tab-toolbar create entry stays in the shell and forwards through openCreate
// (exposed below; the tab is mounted exactly when the button is visible).
import { inject, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { updateTestCaseResult } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import TestCaseDialog from '../../../ui/TestCaseDialog.vue'
import DeniedButton from '../../../ui/DeniedButton.vue'
import { testResultName } from '../../../ui/labels'
import { FeatureDetailKey } from '../useFeatureDetail'

const { t } = useI18n()
const { fid, artifacts, canTestCase, caseDeniedText, load } = inject(FeatureDetailKey)!

// C2: test-case dialog
const caseDlg = ref(false)
const editingCaseId = ref<number | null>(null)

// openCreate carries no canTestCase guard: its only entry is the shell toolbar's
// DeniedButton, which intercepts a denied click with an explaining toast first.
// saveCaseResult keeps its guard — its entry is the inline result select (native state disable).
function openCreate() {
  editingCaseId.value = null
  caseDlg.value = true
}
defineExpose({ openCreate })

function onCaseSaved() {
  caseDlg.value = false
  load()
}

async function saveCaseResult(row: any) {
  if (!canTestCase.value) return
  try {
    await updateTestCaseResult(row.id, row)
    toast(t('fd.savedToast'), 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>

<template>
  <!-- cases tab: "edit" on rows; the dialog is TestCaseDialog -->
  <div>
    <table class="table table-zebra table-sm">
      <thead><tr><th>{{ t('fd.colCase') }}</th><th class="w-28">{{ t('fd.colResult') }}</th><th class="w-16"></th></tr></thead>
      <tbody>
        <tr v-for="c in artifacts.test_cases || []" :key="c.id">
          <td class="text-xs">{{ c.title }}</td>
          <td>
            <select v-model="c.result" class="select select-bordered select-xs w-full" :disabled="!canTestCase" @change="saveCaseResult(c)">
              <option value="">{{ testResultName('') }}</option><option value="pass">{{ testResultName('pass') }}</option><option value="fail">{{ testResultName('fail') }}</option>
            </select>
          </td>
          <td class="text-right">
            <DeniedButton
              class="btn btn-xs btn-ghost"
              :denied="!canTestCase"
              :denied-reason="caseDeniedText"
              @click="editingCaseId = c.id; caseDlg = true"
            >{{ t('fd.edit') }}</DeniedButton>
          </td>
        </tr>
      </tbody>
    </table>
    <!-- C2: test-case edit dialog (presetFeatureId=current feature) -->
    <TestCaseDialog :open="caseDlg" :case-id="editingCaseId" :preset-feature-id="Number(fid)" @close="caseDlg = false" @saved="onCaseSaved" />
  </div>
</template>
