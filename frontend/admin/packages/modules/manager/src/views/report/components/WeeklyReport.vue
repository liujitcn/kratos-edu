<template>
  <el-button type="primary" :icon="MagicStick" :loading="loading" @click="open">
    {{ t("manager.report.weekly") }}
  </el-button>
  <el-dialog v-model="visible" :title="t('manager.report.weekly')" width="min(560px,94%)" destroy-on-close @close="close">
    <div class="weekly-report">
      <div class="weekly-heading">
        <strong>{{ roomName }}</strong>
        <el-tag>{{ t("manager.report.weeklyPeriod") }}</el-tag>
      </div>
      <el-skeleton v-if="loading" :rows="4" animated />
      <template v-else-if="weekly">
        <div class="weekly-summary">{{ weekly.narrative }}</div>
        <template v-if="followUp.length">
          <strong>{{ t("manager.report.weeklyFollowUp") }}</strong>
          <el-scrollbar max-height="140px">
            <el-space wrap>
              <el-tag v-for="item in followUp" :key="item.roster_id" type="warning">
                {{ item.display_name }} · {{ t("manager.report.weeklyMissing", { count: item.missing_count }) }}
              </el-tag>
            </el-space>
          </el-scrollbar>
        </template>
      </template>
      <el-empty v-else :description="t('manager.report.failed')" />
      <el-alert type="info" :closable="false" show-icon :title="t('manager.report.weeklyNote')" />
    </div>
    <template #footer>
      <el-button type="primary" :icon="Check" @click="close">{{ t("manager.report.weeklyClose") }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref } from "vue";
import { Check, MagicStick } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { defReportClassSummaryService } from "@manager/admin-module/api/manager/admin/v1/report_class_summary";
import type { GetClassReportResponse } from "@manager/admin-module/rpc/manager/admin/v1/report_class_summary";

const props = defineProps<{ roomId: string; roomName: string }>();
const visible = ref(false);
const loading = ref(false);
const weekly = ref<GetClassReportResponse>();
const followUp = computed(() => weekly.value?.learners.filter(item => item.missing_count > 0) ?? []);

/** 仅响应班主任点击，周报与页面筛选的普通报告各自保存。 */
async function open() {
  if (loading.value) return;
  loading.value = visible.value = true;
  try {
    const result = await defReportClassSummaryService.GetClassReport({
      id: props.roomId,
      ai_weekly: true,
      start_date: "",
      end_date: ""
    });
    if (visible.value) weekly.value = result;
  } catch {
    weekly.value = undefined;
  } finally {
    loading.value = false;
  }
}

/** 关闭或离开时清除本次名单，重新查看需重新核权。 */
function close() {
  visible.value = false;
  weekly.value = undefined;
}

onDeactivated(close);
onBeforeUnmount(close);
</script>

<style scoped lang="scss">
.weekly-report {
  display: grid;
  gap: 14px;
}
.weekly-heading {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  justify-content: space-between;
  color: var(--el-text-color-primary);
}
.weekly-summary {
  line-height: 1.85;
  overflow-wrap: anywhere;
  white-space: pre-line;
}
</style>
