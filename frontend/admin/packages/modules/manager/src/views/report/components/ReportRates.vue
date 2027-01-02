<template>
  <section class="report-rates" :aria-label="t('manager.report.rates')">
    <el-card v-for="(item, index) in rates" :key="item.title" class="admin-page-card">
      <template #header>
        <strong>{{ t(item.title) }}</strong>
      </template>
      <template v-if="item.rate != null && item.total > 0">
        <ReportDonut
          :values="item.values"
          :colors="[colors[index % colors.length], remainderColor]"
          :summary="item.rate / 100 + '%'"
          :caption="item.values[0].value + ' / ' + item.total"
        />
        <dl class="report-rate-counts">
          <div v-for="(slice, sliceIndex) in item.values" :key="slice.name">
            <dt>
              <span
                class="report-rate-dot"
                :style="{ backgroundColor: sliceIndex === 0 ? colors[index % colors.length] : remainderColor }"
                aria-hidden="true"
              />
              {{ slice.name }}
            </dt>
            <dd>{{ slice.value }}</dd>
          </div>
        </dl>
      </template>
      <el-empty v-else :image-size="74" :description="t('manager.report.noSamples')" />
    </el-card>
  </section>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { Metrics } from "@manager/admin-module/rpc/manager/admin/v1/report_class_summary";
import ReportDonut from "./ReportDonut.vue";

const props = defineProps<{ metrics?: Metrics; colors: string[]; remainderColor: string }>();

/** 使用服务端的比率与分子、分母，保留零正确与无样本的差异。 */
const rates = computed(() => {
  const row = props.metrics;
  return [
    {
      title: "manager.report.firstAccuracy",
      rate: row?.rate_bp,
      total: row?.sample_count ?? 0,
      count: row?.correct_count ?? 0,
      success: "manager.report.correctItems",
      remaining: "manager.report.incorrectItems"
    },
    {
      title: "manager.report.correctionRate",
      rate: row?.correction_rate_bp,
      total: row?.correction_assigned_count ?? 0,
      count: row?.correction_completed_count ?? 0,
      success: "manager.report.correctionsAccepted",
      remaining: "manager.report.correctionsPending"
    },
    {
      title: "manager.report.similarAccuracy",
      rate: row?.similar_rate_bp,
      total: row?.similar_count ?? 0,
      count: row?.similar_correct_count ?? 0,
      success: "manager.report.correctItems",
      remaining: "manager.report.incorrectItems"
    }
  ].map(({ count, success, remaining, ...item }) => ({
    ...item,
    values: [
      { name: t(success), value: count },
      { name: t(remaining), value: Math.max(0, item.total - count) }
    ]
  }));
});
</script>

<style scoped lang="scss">
.report-rates {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  gap: 10px;
  min-width: 0;
}
.report-rate-counts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  margin: 0;
  text-align: center;

  dt {
    color: var(--el-text-color-secondary);
  }
  dd {
    margin: 4px 0 0;
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
}
.report-rate-dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-inline-end: 4px;
  border-radius: 50%;
}
</style>
